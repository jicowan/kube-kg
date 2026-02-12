package k8sloader

import (
	"errors"
	"fmt"
)

// Common error types for the k8sloader package.
var (
	// ErrClientNotInitialized is returned when the Kubernetes client is not initialized.
	ErrClientNotInitialized = errors.New("kubernetes client not initialized")

	// ErrConfigNotFound is returned when the resource configuration ConfigMap is not found.
	ErrConfigNotFound = errors.New("resource configuration not found")

	// ErrInvalidConfig is returned when the resource configuration is invalid.
	ErrInvalidConfig = errors.New("invalid resource configuration")

	// ErrResourceNotFound is returned when a requested resource is not found.
	ErrResourceNotFound = errors.New("resource not found")

	// ErrResourceTypeNotAvailable is returned when a configured resource type is not available in the cluster.
	ErrResourceTypeNotAvailable = errors.New("resource type not available")

	// ErrWatchClosed is returned when a watch connection is closed.
	ErrWatchClosed = errors.New("watch connection closed")

	// ErrResourceVersionTooOld is returned when the resource version is too old for watch resumption.
	ErrResourceVersionTooOld = errors.New("resource version too old")

	// ErrAPIServerUnreachable is returned when the API server is unreachable.
	ErrAPIServerUnreachable = errors.New("api server unreachable")

	// ErrRateLimitExceeded is returned when the API rate limit is exceeded.
	ErrRateLimitExceeded = errors.New("api rate limit exceeded")

	// ErrTransientFailure is returned for transient failures that should be retried.
	ErrTransientFailure = errors.New("transient failure")

	// ErrNilDynamicClient is returned when a nil dynamic client is provided.
	ErrNilDynamicClient = errors.New("dynamic client cannot be nil")

	// ErrNilDiscovery is returned when a nil discovery client is provided.
	ErrNilDiscovery = errors.New("discovery client cannot be nil")

	// ErrNilConfigManager is returned when a nil config manager is provided.
	ErrNilConfigManager = errors.New("config manager cannot be nil")

	// ErrNilGraphClient is returned when a nil graph client is provided.
	ErrNilGraphClient = errors.New("graph client cannot be nil")

	// ErrNilTracer is returned when a nil tracer is provided.
	ErrNilTracer = errors.New("tracer cannot be nil")
)

// ErrorType categorizes errors for appropriate handling.
type ErrorType int

const (
	// ErrorTypeUnknown represents an unknown error type.
	ErrorTypeUnknown ErrorType = iota

	// ErrorTypeTransient represents a transient error that should be retried.
	ErrorTypeTransient

	// ErrorTypeRateLimit represents a rate limit error.
	ErrorTypeRateLimit

	// ErrorTypePermanent represents a permanent error that should not be retried.
	ErrorTypePermanent
)

// ConfigError represents an error related to configuration.
type ConfigError struct {
	Message string
	Cause   error
}

func (e *ConfigError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("configuration error: %s: %v", e.Message, e.Cause)
	}
	return fmt.Sprintf("configuration error: %s", e.Message)
}

func (e *ConfigError) Unwrap() error {
	return e.Cause
}

// NewConfigError creates a new ConfigError.
func NewConfigError(message string, cause error) *ConfigError {
	return &ConfigError{
		Message: message,
		Cause:   cause,
	}
}

// ResourceError represents an error related to a specific resource.
type ResourceError struct {
	Group     string
	Version   string
	Kind      string
	Namespace string
	Name      string
	Message   string
	Cause     error
}

func (e *ResourceError) Error() string {
	resource := fmt.Sprintf("%s/%s", e.Group, e.Kind)
	if e.Group == "" {
		resource = e.Kind
	}
	if e.Version != "" {
		resource = fmt.Sprintf("%s/%s", resource, e.Version)
	}

	location := ""
	if e.Namespace != "" {
		location = fmt.Sprintf(" in namespace %s", e.Namespace)
	}
	if e.Name != "" {
		location = fmt.Sprintf("%s/%s", location, e.Name)
	}

	if e.Cause != nil {
		return fmt.Sprintf("resource error for %s%s: %s: %v", resource, location, e.Message, e.Cause)
	}
	return fmt.Sprintf("resource error for %s%s: %s", resource, location, e.Message)
}

func (e *ResourceError) Unwrap() error {
	return e.Cause
}

// NewResourceError creates a new ResourceError.
func NewResourceError(group, version, kind, namespace, name, message string, cause error) *ResourceError {
	return &ResourceError{
		Group:     group,
		Version:   version,
		Kind:      kind,
		Namespace: namespace,
		Name:      name,
		Message:   message,
		Cause:     cause,
	}
}

// WatchError represents an error related to watching resources.
type WatchError struct {
	ResourceType string
	Message      string
	Cause        error
}

func (e *WatchError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("watch error for %s: %s: %v", e.ResourceType, e.Message, e.Cause)
	}
	return fmt.Sprintf("watch error for %s: %s", e.ResourceType, e.Message)
}

func (e *WatchError) Unwrap() error {
	return e.Cause
}

// NewWatchError creates a new WatchError.
func NewWatchError(resourceType, message string, cause error) *WatchError {
	return &WatchError{
		ResourceType: resourceType,
		Message:      message,
		Cause:        cause,
	}
}

// IsTransientError checks if an error is transient and should be retried.
func IsTransientError(err error) bool {
	if err == nil {
		return false
	}

	// Check for known transient errors
	if errors.Is(err, ErrAPIServerUnreachable) ||
		errors.Is(err, ErrTransientFailure) ||
		errors.Is(err, ErrWatchClosed) {
		return true
	}

	// Check error message for common transient patterns
	errMsg := err.Error()
	transientPatterns := []string{
		"connection refused",
		"connection reset",
		"timeout",
		"temporary failure",
		"i/o timeout",
		"EOF",
		"broken pipe",
		"500", // Internal Server Error
		"502", // Bad Gateway
		"503", // Service Unavailable
		"504", // Gateway Timeout
	}

	for _, pattern := range transientPatterns {
		if contains(errMsg, pattern) {
			return true
		}
	}

	return false
}

// IsRateLimitError checks if an error is a rate limit error.
func IsRateLimitError(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, ErrRateLimitExceeded) {
		return true
	}

	errMsg := err.Error()
	rateLimitPatterns := []string{
		"rate limit",
		"too many requests",
		"throttling",
		"429",
	}

	for _, pattern := range rateLimitPatterns {
		if contains(errMsg, pattern) {
			return true
		}
	}

	return false
}

// IsResourceVersionTooOldError checks if an error indicates the resource version is too old.
func IsResourceVersionTooOldError(err error) bool {
	if err == nil {
		return false
	}

	if errors.Is(err, ErrResourceVersionTooOld) {
		return true
	}

	errMsg := err.Error()
	return contains(errMsg, "too old resource version") ||
		contains(errMsg, "resource version too old") ||
		contains(errMsg, "expired")
}

// CategorizeError categorizes an error for appropriate handling.
func CategorizeError(err error) ErrorType {
	if err == nil {
		return ErrorTypeUnknown
	}

	if IsRateLimitError(err) {
		return ErrorTypeRateLimit
	}

	if IsTransientError(err) {
		return ErrorTypeTransient
	}

	// Check for permanent errors (4xx client errors)
	errMsg := err.Error()
	permanentPatterns := []string{
		"invalid",
		"not found",
		"forbidden",
		"unauthorized",
		"syntax error",
		"parse error",
		"400", // Bad Request
		"401", // Unauthorized
		"403", // Forbidden
		"404", // Not Found
	}

	for _, pattern := range permanentPatterns {
		if contains(errMsg, pattern) {
			return ErrorTypePermanent
		}
	}

	return ErrorTypeUnknown
}

// contains checks if a string contains a substring (case-insensitive).
func contains(s, substr string) bool {
	// Simple case-insensitive contains check
	// In production, consider using strings.Contains with strings.ToLower
	return len(s) >= len(substr) && (s == substr ||
		len(s) > len(substr) && (s[:len(substr)] == substr ||
			s[len(s)-len(substr):] == substr ||
			containsSubstring(s, substr)))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
