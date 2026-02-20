package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"kube-kg/internal/api"
	"kube-kg/internal/config"
	"kube-kg/internal/graph"
	"kube-kg/internal/k8sloader"
	"kube-kg/internal/kubeview"
	"kube-kg/internal/neo4j"
	"kube-kg/internal/neptune"
	"kube-kg/internal/observability"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func main() {
	// Setup structured logging
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Create a main context that can be cancelled to signal shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Load configuration
	cfg := config.LoadConfig()
	slog.Info("Configuration loaded successfully", "graph_db_type", cfg.GraphDBType)

	// Initialize OpenTelemetry (conditionally)
	if cfg.OtelEnabled {
		tracerProvider, err := observability.InitTracerProvider(ctx, cfg.OtelExporterEndpoint)
		if err != nil {
			slog.Error("failed to initialize tracer provider", "error", err)
			os.Exit(1)
		}
		defer func() {
			// Use a background context for shutdown to ensure it completes
			if err := tracerProvider.Shutdown(context.Background()); err != nil {
				slog.Error("failed to shutdown tracer provider", "error", err)
			}
		}()
		slog.Info("OpenTelemetry tracing enabled", "endpoint", cfg.OtelExporterEndpoint)
	} else {
		slog.Info("OpenTelemetry tracing disabled")
	}

	// Initialize graph database client based on configuration
	var graphClient graph.GraphClient
	var err error
	switch cfg.GraphDBType {
	case "neptune":
		graphClient, err = initializeNeptuneClient(ctx, cfg)
		if err != nil {
			slog.Error("failed to initialize Neptune client", "error", err)
			os.Exit(1)
		}
		slog.Info("Neptune client initialized successfully", "endpoint", cfg.NeptuneEndpoint)
	case "neo4j":
		graphClient, err = initializeNeo4jClient(ctx, cfg)
		if err != nil {
			slog.Error("failed to initialize Neo4j client", "error", err, "url", cfg.Neo4jURI)
			os.Exit(1)
		}
		slog.Info("Neo4j client initialized successfully", "uri", cfg.Neo4jURI)
	default:
		slog.Error("invalid graph database type", "type", cfg.GraphDBType)
		os.Exit(1)
	}

	// Initialize Kubernetes client
	k8sClient, err := k8sloader.NewK8sClient(ctx)
	if err != nil {
		slog.Error("failed to initialize Kubernetes client", "error", err)
		os.Exit(1)
	}
	slog.Info("Kubernetes client initialized successfully")

	// Initialize resource discovery
	discovery, err := k8sloader.NewResourceDiscovery(k8sClient)
	if err != nil {
		slog.Error("failed to initialize resource discovery", "error", err)
		os.Exit(1)
	}
	slog.Info("Resource discovery initialized successfully")

	// Initialize config manager
	configManager, err := k8sloader.NewConfigManager("/config/config.yaml")
	if err != nil {
		slog.Error("failed to initialize config manager", "error", err)
		os.Exit(1)
	}
	slog.Info("Config manager initialized successfully")

	// Initialize tracer
	tracer := observability.GetTracer()

	// Initialize resource loader (enricher is nil for now - optional feature)
	resourceLoader, err := k8sloader.NewResourceLoader(
		k8sClient.DynamicClient(),
		discovery,
		configManager,
		graphClient,
		nil, // enricher - optional feature not yet implemented
		tracer,
	)
	if err != nil {
		slog.Error("failed to initialize resource loader", "error", err)
		os.Exit(1)
	}
	slog.Info("Resource loader initialized successfully")

	// Start initial synchronization in a background goroutine
	go func() {
		slog.Info("Starting initial cluster synchronization")
		if err := resourceLoader.InitialSync(ctx); err != nil {
			slog.Error("initial sync failed", "error", err)
			// Don't exit on initial sync failure, allow retries
		} else {
			slog.Info("Initial cluster synchronization completed successfully")
		}
	}()

	// Initialize resource watcher for real-time updates
	resourceWatcher := k8sloader.NewResourceWatcher(
		k8sClient.DynamicClient(),
		discovery,
		graphClient,
		nil, // enricher - optional feature not yet implemented
		tracer,
	)
	slog.Info("Resource watcher initialized successfully")

	// Get resource configuration and start watching
	resourceConfig, err := configManager.GetResourceConfig()
	if err != nil {
		slog.Error("failed to get resource configuration", "error", err)
		os.Exit(1)
	}

	go func() {
		slog.Info("Starting resource watcher for real-time updates")
		if err := resourceWatcher.StartWatching(ctx, resourceConfig.Resources); err != nil {
			slog.Error("resource watcher failed to start", "error", err)
		}
	}()
	slog.Info("Started real-time event processor")

	// Create adapters for API server
	// The API server still uses the old interfaces, so we create simple adapters
	kubeviewAdapter := &kubeviewClientAdapter{k8sClient: k8sClient}
	processorAdapter := &processorAdapter{loader: resourceLoader}

	// Setup and start HTTP server
	server := api.NewServer(kubeviewAdapter, graphClient, processorAdapter)
	httpServer := &http.Server{
		Addr:    ":8080",
		Handler: server,
	}

	go func() {
		slog.Info("Starting HTTP server", "address", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server failed", "error", err)
			os.Exit(1)
		}
	}()

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	// Initiate graceful shutdown
	slog.Info("Shutting down server...")

	// Create a context with a timeout for shutdown
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	// Shutdown HTTP server
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown failed", "error", err)
	}

	// Close graph database client connection
	if err := graphClient.Close(shutdownCtx); err != nil {
		slog.Error("Failed to close graph database client", "error", err)
	}

	// Stop resource watcher
	if resourceWatcher != nil {
		resourceWatcher.StopWatching()
		slog.Info("stopped resource watcher")
	}

	// Cancel the main context to signal background processes to stop
	cancel()

	slog.Info("Server gracefully stopped")
}

// initializeNeptuneClient initializes a Neptune client with the given configuration.
func initializeNeptuneClient(ctx context.Context, cfg *config.Config) (graph.GraphClient, error) {
	if cfg.NeptuneEndpoint == "" {
		return nil, fmt.Errorf("NEPTUNE_ENDPOINT environment variable is required")
	}
	if cfg.NeptuneRegion == "" {
		return nil, fmt.Errorf("AWS_REGION environment variable is required")
	}

	neptuneConfig := &neptune.Config{
		Endpoint:          cfg.NeptuneEndpoint,
		Port:              cfg.NeptunePort,
		Region:            cfg.NeptuneRegion,
		MaxConnections:    cfg.NeptuneMaxConnections,
		ConnectionTimeout: cfg.NeptuneConnTimeout,
		QueryTimeout:      cfg.NeptuneQueryTimeout,
		EnableIAMAuth:     cfg.NeptuneEnableIAMAuth,
		RetryAttempts:     cfg.NeptuneRetryAttempts,
		RetryBackoff:      cfg.NeptuneRetryBackoff,
		BatchConfig:       neptune.DefaultBatchConfig(),
	}

	client, err := neptune.NewClient(ctx, neptuneConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create Neptune client: %w", err)
	}

	return client, nil
}

// initializeNeo4jClient initializes a Neo4j client with the given configuration.
func initializeNeo4jClient(ctx context.Context, cfg *config.Config) (graph.GraphClient, error) {
	if cfg.Neo4jURI == "" {
		return nil, fmt.Errorf("NEO4J_URI environment variable is required")
	}

	client, err := neo4j.NewClient(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create Neo4j client: %w", err)
	}

	return client, nil
}

// kubeviewClientAdapter adapts K8sClient to the KubeviewClient interface for the API server
type kubeviewClientAdapter struct {
	k8sClient *k8sloader.K8sClient
}

func (a *kubeviewClientAdapter) ListNamespaces(ctx context.Context) (*kubeview.NamespaceListResult, error) {
	// Use the Kubernetes client to list namespaces
	namespaces, err := a.k8sClient.Clientset().CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Convert to kubeview format
	nsNames := make([]string, 0, len(namespaces.Items))
	for _, ns := range namespaces.Items {
		nsNames = append(nsNames, ns.Name)
	}

	return &kubeview.NamespaceListResult{
		Namespaces: nsNames,
	}, nil
}

// processorAdapter adapts ResourceLoader to the Processor interface for the API server
type processorAdapter struct {
	loader k8sloader.ResourceLoader
}

func (a *processorAdapter) InitialSync(ctx context.Context) error {
	return a.loader.InitialSync(ctx)
}
