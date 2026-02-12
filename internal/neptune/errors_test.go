package neptune

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCategorizeError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected ErrorCategory
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "context canceled - permanent",
			err:      context.Canceled,
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "context deadline exceeded - permanent",
			err:      context.DeadlineExceeded,
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "connection refused - transient",
			err:      errors.New("connection refused"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "timeout - transient",
			err:      errors.New("operation timeout"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "temporary failure - transient",
			err:      errors.New("temporary failure in name resolution"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "connection reset - transient",
			err:      errors.New("connection reset by peer"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "broken pipe - transient",
			err:      errors.New("broken pipe"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "EOF - transient",
			err:      errors.New("EOF"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "connection closed - transient",
			err:      errors.New("connection closed"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "network unreachable - transient",
			err:      errors.New("network is unreachable"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "i/o timeout - transient",
			err:      errors.New("i/o timeout"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "service unavailable - transient",
			err:      errors.New("service unavailable"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "throttling exception - throttle",
			err:      errors.New("ThrottlingException: rate exceeded"),
			expected: ErrorCategoryThrottle,
		},
		{
			name:     "too many requests - throttle",
			err:      errors.New("TooManyRequestsException"),
			expected: ErrorCategoryThrottle,
		},
		{
			name:     "rate limit - throttle",
			err:      errors.New("rate limit exceeded"),
			expected: ErrorCategoryThrottle,
		},
		{
			name:     "quota exceeded - throttle",
			err:      errors.New("quota exceeded"),
			expected: ErrorCategoryThrottle,
		},
		{
			name:     "concurrent modification - transient",
			err:      errors.New("ConcurrentModificationException"),
			expected: ErrorCategoryTransient,
		},
		{
			name:     "invalid query - permanent",
			err:      errors.New("invalid query syntax"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "syntax error - permanent",
			err:      errors.New("syntax error in query"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "malformed request - permanent",
			err:      errors.New("malformed request"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "unauthorized - permanent",
			err:      errors.New("unauthorized access"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "forbidden - permanent",
			err:      errors.New("forbidden resource"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "not found - permanent",
			err:      errors.New("resource not found"),
			expected: ErrorCategoryPermanent,
		},
		{
			name:     "unknown error - permanent",
			err:      errors.New("some unknown error"),
			expected: ErrorCategoryPermanent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := categorizeError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestErrorConstants(t *testing.T) {
	t.Run("error constants are defined", func(t *testing.T) {
		assert.NotNil(t, ErrConnectionClosed)
		assert.NotNil(t, ErrInvalidQuery)
		assert.NotNil(t, ErrTimeout)
		assert.NotNil(t, ErrMaxRetriesExceeded)
		assert.NotNil(t, ErrConnectionUnhealthy)
		assert.NotNil(t, ErrContextCanceled)
	})

	t.Run("error messages are meaningful", func(t *testing.T) {
		assert.Contains(t, ErrConnectionClosed.Error(), "connection closed")
		assert.Contains(t, ErrInvalidQuery.Error(), "invalid query")
		assert.Contains(t, ErrTimeout.Error(), "timeout")
		assert.Contains(t, ErrMaxRetriesExceeded.Error(), "retry")
		assert.Contains(t, ErrConnectionUnhealthy.Error(), "unhealthy")
		assert.Contains(t, ErrContextCanceled.Error(), "canceled")
	})
}

func TestErrorCategoryString(t *testing.T) {
	tests := []struct {
		category ErrorCategory
		expected string
	}{
		{ErrorCategoryTransient, "transient"},
		{ErrorCategoryPermanent, "permanent"},
		{ErrorCategoryThrottle, "throttle"},
		{ErrorCategory(999), "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.category.String())
		})
	}
}

func TestOperationError(t *testing.T) {
	t.Run("creates operation error with context", func(t *testing.T) {
		baseErr := errors.New("connection timeout")
		opErr := NewOperationError(
			"MergeNode",
			2,
			100*time.Millisecond,
			baseErr,
			map[string]interface{}{
				"node_id": "test-123",
				"label":   "Pod",
			},
		)

		assert.NotNil(t, opErr)
		assert.Equal(t, "MergeNode", opErr.Operation)
		assert.Equal(t, 2, opErr.Attempt)
		assert.Equal(t, 100*time.Millisecond, opErr.Duration)
		assert.Equal(t, ErrorCategoryTransient, opErr.Category)
		assert.Equal(t, baseErr, opErr.Err)
		assert.Equal(t, "test-123", opErr.Context["node_id"])
		assert.Equal(t, "Pod", opErr.Context["label"])
	})

	t.Run("error message includes all context", func(t *testing.T) {
		baseErr := errors.New("connection timeout")
		opErr := NewOperationError(
			"MergeNode",
			2,
			100*time.Millisecond,
			baseErr,
			nil,
		)

		errMsg := opErr.Error()
		assert.Contains(t, errMsg, "MergeNode")
		assert.Contains(t, errMsg, "attempt 3") // 0-indexed, so attempt 2 = 3rd attempt
		assert.Contains(t, errMsg, "100ms")
		assert.Contains(t, errMsg, "transient")
		assert.Contains(t, errMsg, "connection timeout")
	})

	t.Run("unwrap returns underlying error", func(t *testing.T) {
		baseErr := errors.New("connection timeout")
		opErr := NewOperationError("MergeNode", 0, 100*time.Millisecond, baseErr, nil)

		assert.Equal(t, baseErr, errors.Unwrap(opErr))
	})
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "transient error is retryable",
			err:      errors.New("connection timeout"),
			expected: true,
		},
		{
			name:     "throttle error is retryable",
			err:      errors.New("rate limit exceeded"),
			expected: true,
		},
		{
			name:     "permanent error is not retryable",
			err:      errors.New("invalid query"),
			expected: false,
		},
		{
			name:     "nil error is not retryable",
			err:      nil,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsRetryable(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsTransient(t *testing.T) {
	assert.True(t, IsTransient(errors.New("connection timeout")))
	assert.False(t, IsTransient(errors.New("invalid query")))
	assert.False(t, IsTransient(errors.New("rate limit exceeded")))
}

func TestIsThrottle(t *testing.T) {
	assert.True(t, IsThrottle(errors.New("rate limit exceeded")))
	assert.False(t, IsThrottle(errors.New("connection timeout")))
	assert.False(t, IsThrottle(errors.New("invalid query")))
}

func TestIsPermanent(t *testing.T) {
	assert.True(t, IsPermanent(errors.New("invalid query")))
	assert.False(t, IsPermanent(errors.New("connection timeout")))
	assert.False(t, IsPermanent(errors.New("rate limit exceeded")))
}
