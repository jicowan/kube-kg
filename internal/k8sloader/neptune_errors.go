package k8sloader

import (
	"strings"
)

// isTransientError determines if an error is transient and should be retried.
// Transient errors include connection issues, timeouts, and throttling.
//
// Parameters:
//   - err: The error to check
//
// Returns:
//   - bool: true if the error is transient and should be retried
func isTransientError(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())

	// Connection errors - retry
	if strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "connection closed") ||
		strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "no such host") ||
		strings.Contains(errStr, "network is unreachable") {
		return true
	}

	// Timeout errors - retry
	if strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "deadline exceeded") ||
		strings.Contains(errStr, "context deadline exceeded") {
		return true
	}

	// Temporary failure - retry
	if strings.Contains(errStr, "temporary failure") ||
		strings.Contains(errStr, "try again") {
		return true
	}

	// Throttling errors - retry
	if strings.Contains(errStr, "throttlingexception") ||
		strings.Contains(errStr, "rate exceeded") ||
		strings.Contains(errStr, "too many requests") ||
		strings.Contains(errStr, "429") {
		return true
	}

	// Neptune-specific transient errors
	if strings.Contains(errStr, "neptune unavailable") ||
		strings.Contains(errStr, "service unavailable") ||
		strings.Contains(errStr, "503") {
		return true
	}

	// Server errors (5xx) - retry
	if strings.Contains(errStr, "internal server error") ||
		strings.Contains(errStr, "bad gateway") ||
		strings.Contains(errStr, "502") ||
		strings.Contains(errStr, "504") {
		return true
	}

	// Default to not retrying
	return false
}

// isNeptuneUnavailable checks if an error indicates Neptune is unavailable.
// This is used to determine when to start queuing operations.
//
// Parameters:
//   - err: The error to check
//
// Returns:
//   - bool: true if Neptune is unavailable
func isNeptuneUnavailable(err error) bool {
	if err == nil {
		return false
	}

	errStr := strings.ToLower(err.Error())

	// Connection errors indicate unavailability
	if strings.Contains(errStr, "connection refused") ||
		strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "connection closed") ||
		strings.Contains(errStr, "no such host") ||
		strings.Contains(errStr, "network is unreachable") {
		return true
	}

	// Service unavailable
	if strings.Contains(errStr, "neptune unavailable") ||
		strings.Contains(errStr, "service unavailable") ||
		strings.Contains(errStr, "503") {
		return true
	}

	// Timeout might indicate unavailability
	if strings.Contains(errStr, "timeout") ||
		strings.Contains(errStr, "deadline exceeded") {
		return true
	}

	return false
}
