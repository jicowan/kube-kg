package k8sloader_test

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"kube-kg/internal/k8sloader"
)

// Example_retryWithBackoff demonstrates basic usage of RetryWithBackoff.
func Example_retryWithBackoff() {
	ctx := context.Background()
	config := k8sloader.DefaultRetryConfig()

	// Simulate an operation that might fail transiently
	attemptCount := 0
	err := k8sloader.RetryWithBackoff(ctx, config, func() error {
		attemptCount++
		if attemptCount < 3 {
			return errors.New("connection refused") // Transient error
		}
		return nil // Success on 3rd attempt
	})

	if err != nil {
		log.Printf("Operation failed: %v", err)
	} else {
		fmt.Printf("Operation succeeded after %d attempts\n", attemptCount)
	}
	// Output: Operation succeeded after 3 attempts
}

// Example_retryWithBackoffContext demonstrates using RetryWithBackoffContext
// for operations that need context.
func Example_retryWithBackoffContext() {
	ctx := context.Background()
	config := k8sloader.RetryConfig{
		MaxAttempts:    5,
		InitialBackoff: 100 * time.Millisecond,
		MaxBackoff:     5 * time.Second,
		Multiplier:     2.0,
	}

	err := k8sloader.RetryWithBackoffContext(ctx, config, func(ctx context.Context) error {
		// Simulate an API call that respects context
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			// Perform operation
			return nil
		}
	})

	if err != nil {
		log.Printf("Operation failed: %v", err)
	} else {
		fmt.Println("Operation succeeded")
	}
	// Output: Operation succeeded
}

// Example_retryWithBackoffAndCallback demonstrates using callbacks for logging.
func Example_retryWithBackoffAndCallback() {
	ctx := context.Background()
	config := k8sloader.RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 50 * time.Millisecond,
		MaxBackoff:     500 * time.Millisecond,
		Multiplier:     2.0,
	}

	attemptCount := 0
	err := k8sloader.RetryWithBackoffAndCallback(
		ctx,
		config,
		func() error {
			attemptCount++
			if attemptCount < 2 {
				return errors.New("timeout")
			}
			return nil
		},
		func(attempt int, err error, backoff time.Duration) {
			fmt.Printf("Attempt %d failed: %v, backing off for %v\n", attempt, err, backoff)
		},
	)

	if err != nil {
		log.Printf("Operation failed: %v", err)
	} else {
		fmt.Println("Operation succeeded")
	}
	// Output:
	// Attempt 1 failed: timeout, backing off for 50ms
	// Operation succeeded
}

// Example_customRetryConfig demonstrates using a custom retry configuration.
func Example_customRetryConfig() {
	ctx := context.Background()

	// Custom configuration for aggressive retries
	config := k8sloader.RetryConfig{
		MaxAttempts:    10,                     // More attempts
		InitialBackoff: 500 * time.Millisecond, // Longer initial backoff
		MaxBackoff:     30 * time.Second,       // Higher max backoff
		Multiplier:     1.5,                    // Slower exponential growth
	}

	err := k8sloader.RetryWithBackoff(ctx, config, func() error {
		// Simulate operation
		return nil
	})

	if err != nil {
		log.Printf("Operation failed: %v", err)
	} else {
		fmt.Println("Operation succeeded with custom config")
	}
	// Output: Operation succeeded with custom config
}

// Example_shouldRetry demonstrates checking if an error should be retried.
func Example_shouldRetry() {
	errors := []error{
		errors.New("connection refused"),
		errors.New("timeout"),
		k8sloader.ErrRateLimitExceeded,
		errors.New("invalid configuration"),
		errors.New("not found"),
	}

	for _, err := range errors {
		shouldRetry := k8sloader.ShouldRetry(err)
		fmt.Printf("Error: %v, Should retry: %v\n", err, shouldRetry)
	}
	// Output:
	// Error: connection refused, Should retry: true
	// Error: timeout, Should retry: true
	// Error: api rate limit exceeded, Should retry: true
	// Error: invalid configuration, Should retry: false
	// Error: not found, Should retry: false
}

// Example_calculateBackoffDuration demonstrates calculating backoff durations.
func Example_calculateBackoffDuration() {
	config := k8sloader.DefaultRetryConfig()

	for attempt := 1; attempt <= 5; attempt++ {
		duration := k8sloader.CalculateBackoffDuration(attempt, config)
		fmt.Printf("Attempt %d: backoff %v\n", attempt, duration)
	}
	// Output:
	// Attempt 1: backoff 1s
	// Attempt 2: backoff 2s
	// Attempt 3: backoff 4s
	// Attempt 4: backoff 8s
	// Attempt 5: backoff 16s
}

// Example_contextCancellation demonstrates handling context cancellation.
func Example_contextCancellation() {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	config := k8sloader.RetryConfig{
		MaxAttempts:    10,
		InitialBackoff: 50 * time.Millisecond,
		MaxBackoff:     1 * time.Second,
		Multiplier:     2.0,
	}

	err := k8sloader.RetryWithBackoff(ctx, config, func() error {
		return errors.New("timeout") // Always fail
	})

	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Println("Operation cancelled due to context timeout")
		} else {
			fmt.Printf("Operation failed: %v\n", err)
		}
	}
	// Output: Operation cancelled due to context timeout
}

// Example_permanentError demonstrates that permanent errors are not retried.
func Example_permanentError() {
	ctx := context.Background()
	config := k8sloader.DefaultRetryConfig()

	attemptCount := 0
	err := k8sloader.RetryWithBackoff(ctx, config, func() error {
		attemptCount++
		return errors.New("invalid configuration") // Permanent error
	})

	fmt.Printf("Attempts: %d, Error: %v\n", attemptCount, err != nil)
	// Output: Attempts: 1, Error: true
}

// Example_rateLimitHandling demonstrates handling rate limit errors.
func Example_rateLimitHandling() {
	ctx := context.Background()
	config := k8sloader.RetryConfig{
		MaxAttempts:    5,
		InitialBackoff: 100 * time.Millisecond,
		MaxBackoff:     2 * time.Second,
		Multiplier:     2.0,
	}

	attemptCount := 0
	err := k8sloader.RetryWithBackoff(ctx, config, func() error {
		attemptCount++
		if attemptCount < 3 {
			return k8sloader.ErrRateLimitExceeded
		}
		return nil
	})

	if err != nil {
		log.Printf("Operation failed: %v", err)
	} else {
		fmt.Printf("Operation succeeded after %d attempts (rate limit handled)\n", attemptCount)
	}
	// Output: Operation succeeded after 3 attempts (rate limit handled)
}
