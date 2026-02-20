package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all configuration for the service.
type Config struct {
	// Common configuration
	KubeviewURL          string
	ClientID             string
	OtelEnabled          bool
	OtelExporterEndpoint string

	// Graph database type selection
	GraphDBType string // "neo4j" or "neptune"

	// Neo4j configuration
	Neo4jURI  string
	Neo4JAuth string // formatted as: user/password

	// Neptune configuration
	NeptuneEndpoint       string
	NeptunePort           int
	NeptuneRegion         string
	NeptuneMaxConnections int
	NeptuneConnTimeout    time.Duration
	NeptuneQueryTimeout   time.Duration
	NeptuneEnableIAMAuth  bool
	NeptuneRetryAttempts  int
	NeptuneRetryBackoff   time.Duration
}

// LoadConfig loads configuration from environment variables.
func LoadConfig() *Config {
	otelEnabled := true
	if otelStr := os.Getenv("OTEL_ENABLED"); otelStr != "" {
		if enabled, err := strconv.ParseBool(otelStr); err == nil {
			otelEnabled = enabled
		}
	}

	otelEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if otelEndpoint == "" {
		otelEndpoint = "localhost:4317"
	}
	clientId := os.Getenv("CLIENT_ID")
	if clientId == "" {
		clientId = fmt.Sprintf("Client-%d", os.Getpid())
	}

	neo4jAuth := os.Getenv("NEO4J_AUTH")

	// Graph database type (default to neo4j for backward compatibility)
	graphDBType := os.Getenv("GRAPH_DB_TYPE")
	if graphDBType == "" {
		graphDBType = "neo4j"
	}

	// Neptune configuration
	neptunePort := 8182
	if portStr := os.Getenv("NEPTUNE_PORT"); portStr != "" {
		if p, err := strconv.Atoi(portStr); err == nil {
			neptunePort = p
		}
	}

	neptuneMaxConns := 10
	if maxConnsStr := os.Getenv("NEPTUNE_MAX_CONNECTIONS"); maxConnsStr != "" {
		if mc, err := strconv.Atoi(maxConnsStr); err == nil {
			neptuneMaxConns = mc
		}
	}

	neptuneRetryAttempts := 3
	if retriesStr := os.Getenv("NEPTUNE_RETRY_ATTEMPTS"); retriesStr != "" {
		if r, err := strconv.Atoi(retriesStr); err == nil {
			neptuneRetryAttempts = r
		}
	}

	neptuneEnableIAM := true
	if iamStr := os.Getenv("NEPTUNE_ENABLE_IAM_AUTH"); iamStr != "" {
		if iam, err := strconv.ParseBool(iamStr); err == nil {
			neptuneEnableIAM = iam
		}
	}

	return &Config{
		KubeviewURL:          os.Getenv("KUBEVIEW_URL"),
		ClientID:             clientId,
		OtelEnabled:          otelEnabled,
		OtelExporterEndpoint: otelEndpoint,

		GraphDBType: graphDBType,

		Neo4jURI:  os.Getenv("NEO4J_URI"),
		Neo4JAuth: neo4jAuth,

		NeptuneEndpoint:       os.Getenv("NEPTUNE_ENDPOINT"),
		NeptunePort:           neptunePort,
		NeptuneRegion:         os.Getenv("AWS_REGION"),
		NeptuneMaxConnections: neptuneMaxConns,
		NeptuneConnTimeout:    30 * time.Second,
		NeptuneQueryTimeout:   30 * time.Second,
		NeptuneEnableIAMAuth:  neptuneEnableIAM,
		NeptuneRetryAttempts:  neptuneRetryAttempts,
		NeptuneRetryBackoff:   1 * time.Second,
	}
}
