package k8sloader

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestRetryWithBackoff_Success(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func() error {
		callCount++
		return nil // Success on first attempt
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}

	if callCount != 1 {
		t.Errorf("expected 1 call, got %d", callCount)
	}
}

func TestRetryWithBackoff_SuccessAfterRetries(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func() error {
		callCount++
		if callCount < 3 {
			return ErrTransientFailure // Fail first 2 attempts
		}
		return nil // Success on 3rd attempt
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

func TestRetryWithBackoff_PermanentError(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	permanentErr := errors.New("invalid configuration")
	fn := func() error {
		callCount++
		return permanentErr
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err == nil {
		t.Error("expected error, got nil")
	}

	// Should not retry permanent errors
	if callCount != 1 {
		t.Errorf("expected 1 call (no retries for permanent error), got %d", callCount)
	}

	if !errors.Is(err, permanentErr) {
		t.Errorf("expected error to wrap permanent error, got: %v", err)
	}
}

func TestRetryWithBackoff_MaxAttemptsExceeded(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func() error {
		callCount++
		return ErrTransientFailure // Always fail
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err == nil {
		t.Error("expected error, got nil")
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}

	if !errors.Is(err, ErrTransientFailure) {
		t.Errorf("expected error to wrap transient failure, got: %v", err)
	}
}

func TestRetryWithBackoff_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	config := RetryConfig{
		MaxAttempts:    5,
		InitialBackoff: 100 * time.Millisecond,
		MaxBackoff:     1 * time.Second,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func() error {
		callCount++
		if callCount == 2 {
			cancel() // Cancel context after 2nd attempt
		}
		return ErrTransientFailure
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err == nil {
		t.Error("expected error, got nil")
	}

	// Should stop retrying after context cancellation
	if callCount > 3 {
		t.Errorf("expected at most 3 calls, got %d", callCount)
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled error, got: %v", err)
	}
}

func TestRetryWithBackoff_RateLimitError(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func() error {
		callCount++
		if callCount < 3 {
			return ErrRateLimitExceeded
		}
		return nil
	}

	err := RetryWithBackoff(ctx, config, fn)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}
}

func TestRetryWithBackoff_TransientErrors(t *testing.T) {
	tests := []struct {
		name  string
		error error
	}{
		{"connection refused", errors.New("connection refused")},
		{"timeout", errors.New("i/o timeout")},
		{"EOF", errors.New("unexpected EOF")},
		{"broken pipe", errors.New("broken pipe")},
		{"API server unreachable", ErrAPIServerUnreachable},
		{"transient failure", ErrTransientFailure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			config := RetryConfig{
				MaxAttempts:    3,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				Multiplier:     2.0,
			}

			callCount := 0
			fn := func() error {
				callCount++
				if callCount < 2 {
					return tt.error
				}
				return nil
			}

			err := RetryWithBackoff(ctx, config, fn)
			if err != nil {
				t.Errorf("expected no error, got: %v", err)
			}

			if callCount != 2 {
				t.Errorf("expected 2 calls, got %d", callCount)
			}
		})
	}
}

func TestRetryWithBackoffContext(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	fn := func(ctx context.Context) error {
		callCount++
		if callCount < 2 {
			return ErrTransientFailure
		}
		return nil
	}

	err := RetryWithBackoffContext(ctx, config, fn)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}

	if callCount != 2 {
		t.Errorf("expected 2 calls, got %d", callCount)
	}
}

func TestCalculateNextBackoff(t *testing.T) {
	tests := []struct {
		name       string
		current    time.Duration
		multiplier float64
		max        time.Duration
		expected   time.Duration
	}{
		{
			name:       "normal exponential increase",
			current:    1 * time.Second,
			multiplier: 2.0,
			max:        10 * time.Second,
			expected:   2 * time.Second,
		},
		{
			name:       "capped at max",
			current:    8 * time.Second,
			multiplier: 2.0,
			max:        10 * time.Second,
			expected:   10 * time.Second,
		},
		{
			name:       "already at max",
			current:    10 * time.Second,
			multiplier: 2.0,
			max:        10 * time.Second,
			expected:   10 * time.Second,
		},
		{
			name:       "small multiplier",
			current:    1 * time.Second,
			multiplier: 1.5,
			max:        10 * time.Second,
			expected:   1500 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := calculateNextBackoff(tt.current, tt.multiplier, tt.max)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestCalculateBackoffDuration(t *testing.T) {
	config := RetryConfig{
		InitialBackoff: 1 * time.Second,
		MaxBackoff:     10 * time.Second,
		Multiplier:     2.0,
	}

	tests := []struct {
		attempt  int
		expected time.Duration
	}{
		{0, 0},
		{1, 1 * time.Second},  // 1 * 2^0
		{2, 2 * time.Second},  // 1 * 2^1
		{3, 4 * time.Second},  // 1 * 2^2
		{4, 8 * time.Second},  // 1 * 2^3
		{5, 10 * time.Second}, // Capped at max
		{6, 10 * time.Second}, // Capped at max
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("attempt_%d", tt.attempt), func(t *testing.T) {
			result := CalculateBackoffDuration(tt.attempt, config)
			if result != tt.expected {
				t.Errorf("attempt %d: expected %v, got %v", tt.attempt, tt.expected, result)
			}
		})
	}
}

func TestShouldRetry(t *testing.T) {
	tests := []struct {
		name     string
		error    error
		expected bool
	}{
		{"nil error", nil, false},
		{"transient error", ErrTransientFailure, true},
		{"rate limit error", ErrRateLimitExceeded, true},
		{"connection refused", errors.New("connection refused"), true},
		{"timeout", errors.New("timeout"), true},
		{"permanent error", errors.New("invalid configuration"), false},
		{"not found error", errors.New("resource not found"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ShouldRetry(tt.error)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestRetryWithBackoffAndCallback(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	retryCallbacks := 0
	var capturedAttempts []int
	var capturedBackoffs []time.Duration

	fn := func() error {
		callCount++
		if callCount < 3 {
			return ErrTransientFailure
		}
		return nil
	}

	onRetry := func(attempt int, err error, backoff time.Duration) {
		retryCallbacks++
		capturedAttempts = append(capturedAttempts, attempt)
		capturedBackoffs = append(capturedBackoffs, backoff)
	}

	err := RetryWithBackoffAndCallback(ctx, config, fn, onRetry)
	if err != nil {
		t.Errorf("expected no error, got: %v", err)
	}

	if callCount != 3 {
		t.Errorf("expected 3 calls, got %d", callCount)
	}

	if retryCallbacks != 2 {
		t.Errorf("expected 2 retry callbacks, got %d", retryCallbacks)
	}

	if len(capturedAttempts) != 2 {
		t.Errorf("expected 2 captured attempts, got %d", len(capturedAttempts))
	}

	// Verify attempts are sequential
	if len(capturedAttempts) >= 2 {
		if capturedAttempts[0] != 1 || capturedAttempts[1] != 2 {
			t.Errorf("expected attempts [1, 2], got %v", capturedAttempts)
		}
	}

	// Verify backoffs are increasing
	if len(capturedBackoffs) >= 2 {
		if capturedBackoffs[1] <= capturedBackoffs[0] {
			t.Errorf("expected increasing backoffs, got %v", capturedBackoffs)
		}
	}
}

func TestDefaultRetryConfig(t *testing.T) {
	config := DefaultRetryConfig()

	if config.MaxAttempts != DefaultRetryAttempts {
		t.Errorf("expected MaxAttempts=%d, got %d", DefaultRetryAttempts, config.MaxAttempts)
	}

	if config.InitialBackoff != DefaultInitialBackoff {
		t.Errorf("expected InitialBackoff=%v, got %v", DefaultInitialBackoff, config.InitialBackoff)
	}

	if config.MaxBackoff != DefaultMaxBackoff {
		t.Errorf("expected MaxBackoff=%v, got %v", DefaultMaxBackoff, config.MaxBackoff)
	}

	if config.Multiplier != 2.0 {
		t.Errorf("expected Multiplier=2.0, got %f", config.Multiplier)
	}
}

func TestRetryWithBackoff_ExponentialBackoffTiming(t *testing.T) {
	ctx := context.Background()
	config := RetryConfig{
		MaxAttempts:    4,
		InitialBackoff: 50 * time.Millisecond,
		MaxBackoff:     500 * time.Millisecond,
		Multiplier:     2.0,
	}

	callCount := 0
	startTime := time.Now()
	var callTimes []time.Duration

	fn := func() error {
		callCount++
		callTimes = append(callTimes, time.Since(startTime))
		return ErrTransientFailure // Always fail to test all retries
	}

	_ = RetryWithBackoff(ctx, config, fn)

	if callCount != 4 {
		t.Errorf("expected 4 calls, got %d", callCount)
	}

	// Verify timing between calls follows exponential backoff
	// Call 1: immediate
	// Call 2: after ~50ms
	// Call 3: after ~50ms + 100ms = 150ms
	// Call 4: after ~150ms + 200ms = 350ms

	if len(callTimes) >= 2 {
		delay1 := callTimes[1] - callTimes[0]
		if delay1 < 40*time.Millisecond || delay1 > 70*time.Millisecond {
			t.Logf("Warning: first retry delay %v outside expected range [40ms, 70ms]", delay1)
		}
	}

	if len(callTimes) >= 3 {
		delay2 := callTimes[2] - callTimes[1]
		if delay2 < 80*time.Millisecond || delay2 > 130*time.Millisecond {
			t.Logf("Warning: second retry delay %v outside expected range [80ms, 130ms]", delay2)
		}
	}
}

func TestRetryWithBackoff_ServerErrors(t *testing.T) {
	tests := []struct {
		name        string
		error       error
		shouldRetry bool
	}{
		{"500 Internal Server Error", errors.New("500 Internal Server Error"), true},
		{"502 Bad Gateway", errors.New("502 Bad Gateway"), true},
		{"503 Service Unavailable", errors.New("503 Service Unavailable"), true},
		{"504 Gateway Timeout", errors.New("504 Gateway Timeout"), true},
		{"429 Too Many Requests", errors.New("429 Too Many Requests"), true},
		{"400 Bad Request", errors.New("400 Bad Request"), false},
		{"401 Unauthorized", errors.New("401 Unauthorized"), false},
		{"403 Forbidden", errors.New("403 Forbidden"), false},
		{"404 Not Found", errors.New("404 Not Found"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			config := RetryConfig{
				MaxAttempts:    3,
				InitialBackoff: 10 * time.Millisecond,
				MaxBackoff:     100 * time.Millisecond,
				Multiplier:     2.0,
			}

			callCount := 0
			fn := func() error {
				callCount++
				return tt.error
			}

			_ = RetryWithBackoff(ctx, config, fn)

			if tt.shouldRetry {
				// Should retry transient errors
				if callCount != 3 {
					t.Errorf("expected 3 calls for retryable error, got %d", callCount)
				}
			} else {
				// Should not retry permanent errors
				if callCount != 1 {
					t.Errorf("expected 1 call for non-retryable error, got %d", callCount)
				}
			}
		})
	}
}
