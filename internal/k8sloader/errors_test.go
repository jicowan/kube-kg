package k8sloader

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConfigError(t *testing.T) {
	t.Run("with cause", func(t *testing.T) {
		cause := errors.New("underlying error")
		err := NewConfigError("invalid format", cause)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "configuration error")
		assert.Contains(t, err.Error(), "invalid format")
		assert.Contains(t, err.Error(), "underlying error")
		assert.Equal(t, cause, errors.Unwrap(err))
	})

	t.Run("without cause", func(t *testing.T) {
		err := NewConfigError("missing required field", nil)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "configuration error")
		assert.Contains(t, err.Error(), "missing required field")
		assert.Nil(t, errors.Unwrap(err))
	})
}

func TestResourceError(t *testing.T) {
	t.Run("with all fields", func(t *testing.T) {
		cause := errors.New("api error")
		err := NewResourceError("apps", "v1", "Deployment", "default", "my-app", "failed to fetch", cause)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "apps/Deployment")
		assert.Contains(t, err.Error(), "default")
		assert.Contains(t, err.Error(), "my-app")
		assert.Contains(t, err.Error(), "failed to fetch")
		assert.Equal(t, cause, errors.Unwrap(err))
	})

	t.Run("core resource", func(t *testing.T) {
		err := NewResourceError("", "v1", "Pod", "kube-system", "coredns", "not found", nil)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "Pod")
		assert.NotContains(t, err.Error(), "//") // Should not have empty group prefix
		assert.Contains(t, err.Error(), "kube-system")
		assert.Contains(t, err.Error(), "coredns")
	})

	t.Run("cluster-scoped resource", func(t *testing.T) {
		err := NewResourceError("", "v1", "Node", "", "worker-1", "unreachable", nil)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "Node")
		assert.Contains(t, err.Error(), "worker-1")
		assert.NotContains(t, err.Error(), "namespace") // Cluster-scoped has no namespace
	})
}

func TestWatchError(t *testing.T) {
	t.Run("with cause", func(t *testing.T) {
		cause := errors.New("connection closed")
		err := NewWatchError("apps/v1/Deployment", "watch failed", cause)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "watch error")
		assert.Contains(t, err.Error(), "apps/v1/Deployment")
		assert.Contains(t, err.Error(), "watch failed")
		assert.Equal(t, cause, errors.Unwrap(err))
	})

	t.Run("without cause", func(t *testing.T) {
		err := NewWatchError("v1/Pod", "timeout", nil)

		assert.NotNil(t, err)
		assert.Contains(t, err.Error(), "v1/Pod")
		assert.Contains(t, err.Error(), "timeout")
	})
}

func TestIsTransientError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "known transient error",
			err:      ErrAPIServerUnreachable,
			expected: true,
		},
		{
			name:     "connection refused",
			err:      errors.New("connection refused"),
			expected: true,
		},
		{
			name:     "timeout",
			err:      errors.New("request timeout"),
			expected: true,
		},
		{
			name:     "i/o timeout",
			err:      errors.New("i/o timeout"),
			expected: true,
		},
		{
			name:     "EOF",
			err:      errors.New("unexpected EOF"),
			expected: true,
		},
		{
			name:     "permanent error",
			err:      errors.New("invalid syntax"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsTransientError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsRateLimitError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "known rate limit error",
			err:      ErrRateLimitExceeded,
			expected: true,
		},
		{
			name:     "rate limit message",
			err:      errors.New("rate limit exceeded"),
			expected: true,
		},
		{
			name:     "too many requests",
			err:      errors.New("too many requests"),
			expected: true,
		},
		{
			name:     "throttling",
			err:      errors.New("throttling exception"),
			expected: true,
		},
		{
			name:     "429 status",
			err:      errors.New("status code 429"),
			expected: true,
		},
		{
			name:     "non-rate-limit error",
			err:      errors.New("not found"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsRateLimitError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestIsResourceVersionTooOldError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "known resource version error",
			err:      ErrResourceVersionTooOld,
			expected: true,
		},
		{
			name:     "too old resource version",
			err:      errors.New("too old resource version"),
			expected: true,
		},
		{
			name:     "resource version too old",
			err:      errors.New("resource version too old"),
			expected: true,
		},
		{
			name:     "expired",
			err:      errors.New("resource version expired"),
			expected: true,
		},
		{
			name:     "other error",
			err:      errors.New("connection failed"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsResourceVersionTooOldError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCategorizeError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected ErrorType
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: ErrorTypeUnknown,
		},
		{
			name:     "rate limit error",
			err:      errors.New("rate limit exceeded"),
			expected: ErrorTypeRateLimit,
		},
		{
			name:     "transient error",
			err:      errors.New("connection timeout"),
			expected: ErrorTypeTransient,
		},
		{
			name:     "permanent error - not found",
			err:      errors.New("resource not found"),
			expected: ErrorTypePermanent,
		},
		{
			name:     "permanent error - invalid",
			err:      errors.New("invalid configuration"),
			expected: ErrorTypePermanent,
		},
		{
			name:     "permanent error - forbidden",
			err:      errors.New("forbidden access"),
			expected: ErrorTypePermanent,
		},
		{
			name:     "unknown error",
			err:      errors.New("something went wrong"),
			expected: ErrorTypeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CategorizeError(tt.err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestErrorWrapping(t *testing.T) {
	t.Run("ConfigError wrapping", func(t *testing.T) {
		cause := errors.New("yaml parse error")
		err := NewConfigError("failed to parse", cause)

		assert.True(t, errors.Is(err, cause))
		unwrapped := errors.Unwrap(err)
		assert.Equal(t, cause, unwrapped)
	})

	t.Run("ResourceError wrapping", func(t *testing.T) {
		cause := errors.New("api error")
		err := NewResourceError("apps", "v1", "Deployment", "default", "app", "failed", cause)

		assert.True(t, errors.Is(err, cause))
		unwrapped := errors.Unwrap(err)
		assert.Equal(t, cause, unwrapped)
	})

	t.Run("WatchError wrapping", func(t *testing.T) {
		cause := errors.New("connection lost")
		err := NewWatchError("v1/Pod", "watch failed", cause)

		assert.True(t, errors.Is(err, cause))
		unwrapped := errors.Unwrap(err)
		assert.Equal(t, cause, unwrapped)
	})
}
