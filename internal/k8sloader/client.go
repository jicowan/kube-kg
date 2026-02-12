package k8sloader

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

// K8sClient wraps Kubernetes clients for resource loading.
type K8sClient struct {
	// clientset is the standard Kubernetes clientset
	clientset kubernetes.Interface

	// dynamicClient is the dynamic client for flexible resource access
	dynamicClient dynamic.Interface

	// discoveryClient is the discovery client for API resource discovery
	discoveryClient discovery.DiscoveryInterface

	// config is the REST config used to create the clients
	config *rest.Config
}

// NewK8sClient creates a new Kubernetes client with in-cluster config as primary
// and kubeconfig file fallback when in-cluster config is unavailable.
//
// The function attempts to initialize the client in the following order:
// 1. In-cluster configuration (when running inside a Kubernetes pod)
// 2. Kubeconfig file from KUBECONFIG environment variable
// 3. Kubeconfig file from default location (~/.kube/config)
//
// After successful initialization, the function validates the connection by
// pinging the API server with retry logic for transient errors.
//
// Returns:
//   - *K8sClient: The initialized Kubernetes client
//   - error: An error if client initialization or validation fails
func NewK8sClient(ctx context.Context) (*K8sClient, error) {
	config, err := getK8sConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to get kubernetes config: %w", err)
	}

	// Create clientset
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create kubernetes clientset: %w", err)
	}

	// Create dynamic client
	dynamicClient, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create dynamic client: %w", err)
	}

	// Create discovery client
	discoveryClient, err := discovery.NewDiscoveryClientForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("failed to create discovery client: %w", err)
	}

	client := &K8sClient{
		clientset:       clientset,
		dynamicClient:   dynamicClient,
		discoveryClient: discoveryClient,
		config:          config,
	}

	// Validate connection by pinging the API server with retry logic
	retryConfig := DefaultRetryConfig()
	err = RetryWithBackoffContext(ctx, retryConfig, func(ctx context.Context) error {
		return client.Ping(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("failed to validate connection to API server: %w", err)
	}

	return client, nil
}

// getK8sConfig attempts to get Kubernetes configuration in the following order:
// 1. In-cluster configuration
// 2. Kubeconfig from KUBECONFIG environment variable
// 3. Kubeconfig from default location (~/.kube/config)
func getK8sConfig() (*rest.Config, error) {
	// Try in-cluster config first
	config, err := rest.InClusterConfig()
	if err == nil {
		return config, nil
	}

	// In-cluster config failed, try kubeconfig file
	kubeconfigPath := getKubeconfigPath()
	if kubeconfigPath == "" {
		return nil, fmt.Errorf("no kubeconfig found: in-cluster config failed (%v) and no kubeconfig file available", err)
	}

	// Load kubeconfig file
	config, err = clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig from %s: %w", kubeconfigPath, err)
	}

	return config, nil
}

// getKubeconfigPath returns the path to the kubeconfig file.
// It checks the KUBECONFIG environment variable first, then falls back to
// the default location (~/.kube/config).
func getKubeconfigPath() string {
	// Check KUBECONFIG environment variable
	if kubeconfig := os.Getenv("KUBECONFIG"); kubeconfig != "" {
		if _, err := os.Stat(kubeconfig); err == nil {
			return kubeconfig
		}
	}

	// Check default location
	if home := homedir.HomeDir(); home != "" {
		kubeconfigPath := filepath.Join(home, ".kube", "config")
		if _, err := os.Stat(kubeconfigPath); err == nil {
			return kubeconfigPath
		}
	}

	return ""
}

// Ping validates the connection to the Kubernetes API server by making a simple request.
func (c *K8sClient) Ping(ctx context.Context) error {
	// Create a context with timeout for the ping operation
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	// Try to get server version as a simple connectivity check
	_, err := c.discoveryClient.ServerVersion()
	if err != nil {
		return fmt.Errorf("failed to ping API server: %w", err)
	}

	// Check if context was cancelled during the operation
	select {
	case <-pingCtx.Done():
		return fmt.Errorf("ping operation timed out: %w", pingCtx.Err())
	default:
		return nil
	}
}

// Clientset returns the standard Kubernetes clientset.
func (c *K8sClient) Clientset() kubernetes.Interface {
	return c.clientset
}

// DynamicClient returns the dynamic client for flexible resource access.
func (c *K8sClient) DynamicClient() dynamic.Interface {
	return c.dynamicClient
}

// DiscoveryClient returns the discovery client for API resource discovery.
func (c *K8sClient) DiscoveryClient() discovery.DiscoveryInterface {
	return c.discoveryClient
}

// Config returns the REST config used to create the clients.
func (c *K8sClient) Config() *rest.Config {
	return c.config
}
