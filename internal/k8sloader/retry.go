package k8sloader

import (
	"context"
	"fmt"
	"math"
	"time"
)

// RetryConfig holds configuration for retry behavior with exponential backoff.
type RetryConfig struct {
	// MaxAttempts is the maximum number of retry attempts.
	MaxAttempts int

	// InitialBackoff is the initial backoff duration before the first retry.
	InitialBackoff time.Duration

	// MaxBackoff is the maximum backoff duration between retries.
	MaxBackoff time.Duration

	// Multiplier is the factor by which the backoff increases after each retry.
	// Default is 2.0 for exponential backoff.
	Multiplier float64
}

// DefaultRetryConfig returns a RetryConfig with default values.
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts:    DefaultRetryAttempts,
		InitialBackoff: DefaultInitialBackoff,
		MaxBackoff:     DefaultMaxBackoff,
		Multiplier:     2.0,
	}
}

// RetryableFunc is a function that can be retried.
// It returns an error if the operation fails.
type RetryableFunc func() error

// RetryWithBackoff executes a function with exponential backoff retry logic.
//
// The function will be retried if it returns a transient error (connection refused,
// timeouts, 429 rate limits, 5xx errors). Permanent errors will not be retried.
//
// The backoff duration increases exponentially after each retry:
//   - Attempt 1: initialBackoff
//   - Attempt 2: initialBackoff * multiplier
//   - Attempt 3: initialBackoff * multiplier^2
//   - ...
//   - Up to maxBackoff
//
// Parameters:
//   - ctx: Context for cancellation
//   - config: Retry configuration
//   - fn: The function to execute with retry logic
//
// Returns:
//   - error: The last error encountered, or nil if successful
//
// Example:
//
//	err := RetryWithBackoff(ctx, DefaultRetryConfig(), func() error {
//	    return client.Ping(ctx)
//	})
func RetryWithBackoff(ctx context.Context, config RetryConfig, fn RetryableFunc) error {
	var lastErr error
	backoff := config.InitialBackoff

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		// Execute the function
		err := fn()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Categorize the error
		errType := CategorizeError(err)

		// Don't retry permanent errors
		if errType == ErrorTypePermanent {
			return fmt.Errorf("permanent error, not retrying: %w", err)
		}

		// Check if we've exhausted all attempts
		if attempt >= config.MaxAttempts {
			return fmt.Errorf("max retry attempts (%d) exceeded: %w", config.MaxAttempts, lastErr)
		}

		// For rate limit errors, check if we should use a different backoff
		if errType == ErrorTypeRateLimit {
			// In a production system, we would check for Retry-After header here
			// For now, we'll use the standard exponential backoff
		}

		// Wait before retrying (unless context is cancelled)
		select {
		case <-ctx.Done():
			return fmt.Errorf("retry cancelled: %w", ctx.Err())
		case <-time.After(backoff):
			// Calculate next backoff duration
			backoff = calculateNextBackoff(backoff, config.Multiplier, config.MaxBackoff)
		}
	}

	return fmt.Errorf("max retry attempts exceeded: %w", lastErr)
}

// RetryWithBackoffContext is similar to RetryWithBackoff but the retryable function
// accepts a context parameter. This is useful when the function needs to respect
// context cancellation.
//
// Example:
//
//	err := RetryWithBackoffContext(ctx, DefaultRetryConfig(), func(ctx context.Context) error {
//	    return client.PingWithContext(ctx)
//	})
func RetryWithBackoffContext(ctx context.Context, config RetryConfig, fn func(context.Context) error) error {
	return RetryWithBackoff(ctx, config, func() error {
		return fn(ctx)
	})
}

// calculateNextBackoff calculates the next backoff duration using exponential backoff.
func calculateNextBackoff(current time.Duration, multiplier float64, max time.Duration) time.Duration {
	next := time.Duration(float64(current) * multiplier)
	if next > max {
		return max
	}
	if next < current {
		// Overflow protection
		return max
	}
	return next
}

// ShouldRetry determines if an error should be retried based on its type.
func ShouldRetry(err error) bool {
	if err == nil {
		return false
	}

	errType := CategorizeError(err)
	return errType == ErrorTypeTransient || errType == ErrorTypeRateLimit
}

// CalculateBackoffDuration calculates the backoff duration for a given attempt number.
// This is useful for testing or when you need to know the backoff duration in advance.
//
// Parameters:
//   - attempt: The attempt number (1-indexed)
//   - config: Retry configuration
//
// Returns:
//   - time.Duration: The backoff duration for the given attempt
//
// Example:
//
//	duration := CalculateBackoffDuration(3, DefaultRetryConfig())
//	// Returns: 4 seconds (1s * 2^2)
func CalculateBackoffDuration(attempt int, config RetryConfig) time.Duration {
	if attempt <= 0 {
		return 0
	}

	// Calculate exponential backoff: initialBackoff * multiplier^(attempt-1)
	exponent := float64(attempt - 1)
	backoff := float64(config.InitialBackoff) * math.Pow(config.Multiplier, exponent)

	// Cap at max backoff
	if backoff > float64(config.MaxBackoff) {
		return config.MaxBackoff
	}

	return time.Duration(backoff)
}

// RetryWithBackoffAndCallback executes a function with exponential backoff retry logic
// and calls a callback function after each failed attempt.
//
// This is useful for logging or metrics collection during retries.
//
// Parameters:
//   - ctx: Context for cancellation
//   - config: Retry configuration
//   - fn: The function to execute with retry logic
//   - onRetry: Callback function called after each failed attempt (before backoff)
//
// Example:
//
//	err := RetryWithBackoffAndCallback(ctx, config, fn, func(attempt int, err error, backoff time.Duration) {
//	    log.Printf("Retry attempt %d failed: %v, backing off for %v", attempt, err, backoff)
//	})
func RetryWithBackoffAndCallback(
	ctx context.Context,
	config RetryConfig,
	fn RetryableFunc,
	onRetry func(attempt int, err error, backoff time.Duration),
) error {
	var lastErr error
	backoff := config.InitialBackoff

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		// Execute the function
		err := fn()
		if err == nil {
			return nil // Success
		}

		lastErr = err

		// Categorize the error
		errType := CategorizeError(err)

		// Don't retry permanent errors
		if errType == ErrorTypePermanent {
			return fmt.Errorf("permanent error, not retrying: %w", err)
		}

		// Check if we've exhausted all attempts
		if attempt >= config.MaxAttempts {
			return fmt.Errorf("max retry attempts (%d) exceeded: %w", config.MaxAttempts, lastErr)
		}

		// Call the retry callback
		if onRetry != nil {
			onRetry(attempt, err, backoff)
		}

		// Wait before retrying (unless context is cancelled)
		select {
		case <-ctx.Done():
			return fmt.Errorf("retry cancelled: %w", ctx.Err())
		case <-time.After(backoff):
			// Calculate next backoff duration
			backoff = calculateNextBackoff(backoff, config.Multiplier, config.MaxBackoff)
		}
	}

	return fmt.Errorf("max retry attempts exceeded: %w", lastErr)
}
