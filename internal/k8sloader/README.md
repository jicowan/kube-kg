# k8sloader Package

The `k8sloader` package provides direct Kubernetes API access for loading and watching resources, replacing the dependency on the external KubeView service.

## Overview

This package enables kube-kg to:
- Fetch any Kubernetes resource type directly from the API server
- Configure resource selection via ConfigMap
- Perform initial synchronization of all configured resources
- Maintain real-time updates through Kubernetes watch APIs
- Enrich graph nodes with field descriptions from OpenAPI schemas (optional)

## Architecture

The package is organized into several key components:

### Core Interfaces

- **ConfigManager**: Manages resource configuration from ConfigMap and notifies of changes
- **ResourceLoader**: Loads Kubernetes resources and converts them to graph nodes
- **ResourceWatcher**: Watches Kubernetes resources for real-time updates
- **ResourceDiscovery**: Discovers available resource types and resolves kind names to GVR

### Data Structures

- **ResourceConfig**: Configuration for resource loading
- **ResourceSpec**: Specification for a Kubernetes resource type

### Error Handling

The package provides comprehensive error types:
- **ConfigError**: Configuration-related errors
- **ResourceError**: Resource-specific errors with context
- **WatchError**: Watch-related errors

Error categorization helps determine appropriate handling:
- **Transient errors**: Retry with exponential backoff
- **Rate limit errors**: Respect rate limits and backoff
- **Permanent errors**: Log and skip without retry

## Usage

### Basic Configuration

```go
// Create default configuration
config := k8sloader.DefaultResourceConfig()

// Or create custom configuration
config := &k8sloader.ResourceConfig{
    Resources: []k8sloader.ResourceSpec{
        {Group: "", Kind: "Pod"},
        {Group: "apps", Kind: "Deployment"},
        {Group: "cert-manager.io", Kind: "Certificate"},
    },
    EnableFieldDescriptions: false,
    SchemaCacheTTL: time.Hour,
}
```

### Resource Specification

```go
// Core resource (empty group)
spec := k8sloader.ResourceSpec{
    Group: "",
    Kind:  "Pod",
}

// Apps resource with specific version
spec := k8sloader.ResourceSpec{
    Group:   "apps",
    Version: "v1",
    Kind:    "Deployment",
}

// Custom resource (uses preferred version)
spec := k8sloader.ResourceSpec{
    Group: "cert-manager.io",
    Kind:  "Certificate",
}

// Explicitly specify namespace scope
namespaced := true
spec := k8sloader.ResourceSpec{
    Group:      "apps",
    Kind:       "Deployment",
    Namespaced: &namespaced,
}
```

## Constants

The package provides constants for:
- Default configuration values (page size, batch size, timeouts)
- Common API groups and versions
- Standard resource kinds

## Error Handling

```go
// Check error type
if k8sloader.IsTransientError(err) {
    // Retry with backoff
}

if k8sloader.IsRateLimitError(err) {
    // Respect rate limit
}

// Categorize error
switch k8sloader.CategorizeError(err) {
case k8sloader.ErrorTypeTransient:
    // Retry
case k8sloader.ErrorTypeRateLimit:
    // Backoff
case k8sloader.ErrorTypePermanent:
    // Log and skip
}
```

## Design Principles

1. **Backward Compatibility**: Maintains compatibility with existing graph processing logic
2. **Configurability**: All resource types are configurable via ConfigMap
3. **Resilience**: Comprehensive error handling with retry logic
4. **Performance**: Batching, pagination, and concurrent processing
5. **Observability**: Structured logging and OpenTelemetry instrumentation

## Requirements

This package implements requirements from the k8s-direct-resource-loading specification:
- Requirement 1.1: Direct Kubernetes API client integration
- Requirement 2.1: Configurable resource selection via ConfigMap
- Requirement 7.1-7.2: Backward compatibility with existing structures

## Testing

The package includes:
- Unit tests for specific examples and edge cases
- Property-based tests for universal correctness properties
- Integration tests with real Kubernetes clusters

## Future Enhancements

- Schema fetching and field description enrichment
- Dynamic configuration updates
- Advanced relationship extraction
- Performance optimizations

## Related Packages

- `internal/kubeview`: Defines the KubernetesResource structure
- `internal/graph`: Graph processing and relationship extraction
- `internal/neptune`: Neptune database client
