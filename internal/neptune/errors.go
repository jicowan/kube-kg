package neptune

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrorCategory represents the category of an error for retry logic.
type ErrorCategory int

const (
	// ErrorCategoryTransient represents transient errors that should be retried.
	ErrorCategoryTransient ErrorCategory = iota
	// ErrorCategoryPermanent represents permanent errors that should not be retried.
	ErrorCategoryPermanent
	// ErrorCategoryThrottle represents throttling errors that need backoff.
	ErrorCategoryThrottle
)

// String returns the string representation of the error category.
func (e ErrorCategory) String() string {
	switch e {
	case ErrorCategoryTransient:
		return "transient"
	case ErrorCategoryPermanent:
		return "permanent"
	case ErrorCategoryThrottle:
		return "throttle"
	default:
		return "unknown"
	}
}

// Common errors
var (
	ErrConnectionClosed    = errors.New("connection closed")
	ErrConnectionFailed    = errors.New("connection failed")
	ErrInvalidQuery        = errors.New("invalid query")
	ErrTimeout             = errors.New("operation timeout")
	ErrMaxRetriesExceeded  = errors.New("maximum retry attempts exceeded")
	ErrConnectionUnhealthy = errors.New("connection is unhealthy")
	ErrContextCanceled     = errors.New("context canceled")
	ErrAuthenticationFailed = errors.New("authentication failed")
	ErrThrottling          = errors.New("request throttled")
)

// OperationError wraps an error with additional context about the operation.
type OperationError struct {
	Operation string                 // Operation being performed (e.g., "MergeNode", "DeleteNode")
	Category  ErrorCategory          // Error category for retry logic
	Attempt   int                    // Attempt number (0-indexed)
	Duration  time.Duration          // Duration of the operation
	Err       error                  // Underlying error
	Context   map[string]interface{} // Additional context
}

// Error implements the error interface.
func (e *OperationError) Error() string {
	return fmt.Sprintf("%s failed (attempt %d, duration %v, category %s): %v",
		e.Operation, e.Attempt+1, e.Duration, e.Category, e.Err)
}

// Unwrap returns the underlying error.
func (e *OperationError) Unwrap() error {
	return e.Err
}

// NewOperationError creates a new OperationError with context.
func NewOperationError(operation string, attempt int, duration time.Duration, err error, context map[string]interface{}) *OperationError {
	return &OperationError{
		Operation: operation,
		Category:  categorizeError(err),
		Attempt:   attempt,
		Duration:  duration,
		Err:       err,
		Context:   context,
	}
}

// categorizeError categorizes an error for retry logic.
func categorizeError(err error) ErrorCategory {
	if err == nil {
		return ErrorCategoryPermanent
	}

	// Check for context cancellation
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ErrorCategoryPermanent // Don't retry canceled operations
	}

	errStr := strings.ToLower(err.Error())

	// Transient errors - should retry
	transientPatterns := []string{
		"connection refused",
		"timeout",
		"temporary failure",
		"connection reset",
		"broken pipe",
		"eof",
		"connection closed",
		"connection lost",
		"network is unreachable",
		"no route to host",
		"connection timed out",
		"i/o timeout",
		"service unavailable",
		"bad gateway",
		"gateway timeout",
	}

	for _, pattern := range transientPatterns {
		if strings.Contains(errStr, pattern) {
			return ErrorCategoryTransient
		}
	}

	// Throttling errors - should backoff and retry
	throttlePatterns := []string{
		"throttlingexception",
		"toomanyrequestsexception",
		"rate limit",
		"rate exceeded",
		"too many requests",
		"request rate exceeded",
		"quota exceeded",
	}

	for _, pattern := range throttlePatterns {
		if strings.Contains(errStr, pattern) {
			return ErrorCategoryThrottle
		}
	}

	// Concurrent modification - retry with backoff
	if strings.Contains(errStr, "concurrentmodificationexception") ||
		strings.Contains(errStr, "concurrent modification") {
		return ErrorCategoryTransient
	}

	// Permanent errors - don't retry
	permanentPatterns := []string{
		"invalid query",
		"syntax error",
		"malformed",
		"invalid argument",
		"invalid parameter",
		"bad request",
		"unauthorized",
		"forbidden",
		"not found",
		"method not allowed",
		"unsupported",
	}

	for _, pattern := range permanentPatterns {
		if strings.Contains(errStr, pattern) {
			return ErrorCategoryPermanent
		}
	}

	// Default to permanent to avoid infinite retries
	return ErrorCategoryPermanent
}

// IsRetryable returns true if the error should be retried.
func IsRetryable(err error) bool {
	category := categorizeError(err)
	return category == ErrorCategoryTransient || category == ErrorCategoryThrottle
}

// IsTransient returns true if the error is transient.
func IsTransient(err error) bool {
	return categorizeError(err) == ErrorCategoryTransient
}

// IsThrottle returns true if the error is a throttling error.
func IsThrottle(err error) bool {
	return categorizeError(err) == ErrorCategoryThrottle
}

// IsPermanent returns true if the error is permanent.
func IsPermanent(err error) bool {
	return categorizeError(err) == ErrorCategoryPermanent
}
