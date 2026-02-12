# Task 2.3 Implementation Summary: Retry Logic with Exponential Backoff

## Overview

This task implements comprehensive retry logic with exponential backoff for handling transient errors when communicating with the Kubernetes API server. The implementation follows the Neptune Migration best practices and integrates with the existing error categorization utilities.

## Implementation Details

### Files Created/Modified

1. **`retry.go`** (NEW)
   - Core retry logic implementation
   - Exponential backoff calculation
   - Context-aware retry handling
   - Callback support for logging/metrics

2. **`retry_test.go`** (NEW)
   - Comprehensive unit tests
   - Edge case testing
   - Timing verification tests
   - Server error handling tests

3. **`retry_example_test.go`** (NEW)
   - Example usage patterns
   - Documentation through examples
   - Common use case demonstrations

4. **`errors.go`** (MODIFIED)
   - Enhanced error categorization
   - Added 5xx server errors as transient
   - Added 4xx client errors as permanent

5. **`client.go`** (MODIFIED)
   - Integrated retry logic into `NewK8sClient()`
   - API server connection now retries on transient errors

## Key Features

### 1. Configurable Retry Behavior

```go
type RetryConfig struct {
    MaxAttempts    int           // Maximum number of retry attempts
    InitialBackoff time.Duration // Initial backoff duration
    MaxBackoff     time.Duration // Maximum backoff duration
    Multiplier     float64       // Exponential multiplier (default: 2.0)
}
```

**Default Configuration:**
- Max Attempts: 3
- Initial Backoff: 1 second
- Max Backoff: 5 minutes
- Multiplier: 2.0 (exponential)

### 2. Error Categorization

The retry logic uses the existing error categorization system:

- **Transient Errors** (RETRY):
  - Connection refused
  - Timeouts (i/o timeout, timeout)
  - Network errors (EOF, broken pipe)
  - 5xx server errors (500, 502, 503, 504)
  - Rate limit errors (429)

- **Permanent Errors** (NO RETRY):
  - Invalid configuration
  - Not found (404)
  - Unauthorized (401)
  - Forbidden (403)
  - Bad request (400)

### 3. Exponential Backoff

The backoff duration increases exponentially after each retry:

```
Attempt 1: 1s
Attempt 2: 2s  (1s × 2)
Attempt 3: 4s  (2s × 2)
Attempt 4: 8s  (4s × 2)
...
Up to MaxBackoff (5 minutes)
```

### 4. Context Support

All retry functions respect context cancellation:

```go
ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
defer cancel()

err := RetryWithBackoffContext(ctx, config, func(ctx context.Context) error {
    return client.Ping(ctx)
})
```

### 5. Callback Support

Optional callbacks for logging and metrics:

```go
err := RetryWithBackoffAndCallback(ctx, config, fn, 
    func(attempt int, err error, backoff time.Duration) {
        log.Printf("Retry attempt %d failed: %v, backing off for %v", 
            attempt, err, backoff)
    })
```

## API Functions

### Core Functions

1. **`RetryWithBackoff(ctx, config, fn)`**
   - Basic retry with exponential backoff
   - Automatically categorizes errors
   - Respects context cancellation

2. **`RetryWithBackoffContext(ctx, config, fn)`**
   - Context-aware version
   - Function receives context parameter

3. **`RetryWithBackoffAndCallback(ctx, config, fn, onRetry)`**
   - Includes callback for each retry attempt
   - Useful for logging and metrics

### Helper Functions

1. **`ShouldRetry(err)`**
   - Checks if an error should be retried
   - Returns boolean

2. **`CalculateBackoffDuration(attempt, config)`**
   - Calculates backoff for a given attempt
   - Useful for testing and planning

3. **`DefaultRetryConfig()`**
   - Returns default retry configuration
   - Recommended starting point

## Usage Examples

### Basic Usage

```go
ctx := context.Background()
config := k8sloader.DefaultRetryConfig()

err := k8sloader.RetryWithBackoff(ctx, config, func() error {
    return client.Ping(ctx)
})
```

### Custom Configuration

```go
config := k8sloader.RetryConfig{
    MaxAttempts:    5,
    InitialBackoff: 500 * time.Millisecond,
    MaxBackoff:     30 * time.Second,
    Multiplier:     1.5,
}

err := k8sloader.RetryWithBackoff(ctx, config, fn)
```

### With Logging

```go
err := k8sloader.RetryWithBackoffAndCallback(ctx, config, fn,
    func(attempt int, err error, backoff time.Duration) {
        log.Printf("Attempt %d failed: %v, retrying in %v", 
            attempt, err, backoff)
    })
```

## Integration with K8s Client

The retry logic is integrated into `NewK8sClient()`:

```go
func NewK8sClient(ctx context.Context) (*K8sClient, error) {
    // ... client initialization ...
    
    // Validate connection with retry logic
    retryConfig := DefaultRetryConfig()
    err = RetryWithBackoffContext(ctx, retryConfig, func(ctx context.Context) error {
        return client.Ping(ctx)
    })
    
    return client, err
}
```

This ensures that:
- Initial connection attempts retry on transient errors
- Connection failures don't immediately fail the application
- Temporary network issues are handled gracefully

## Testing

### Test Coverage

- ✅ Success on first attempt
- ✅ Success after retries
- ✅ Permanent error (no retry)
- ✅ Max attempts exceeded
- ✅ Context cancellation
- ✅ Rate limit errors
- ✅ Various transient errors
- ✅ Exponential backoff timing
- ✅ Server error handling (5xx vs 4xx)
- ✅ Callback functionality
- ✅ Helper functions

### Running Tests

```bash
# Run all retry tests
go test ./internal/k8sloader -v -run TestRetry

# Run specific test
go test ./internal/k8sloader -v -run TestRetryWithBackoff_Success

# Run all k8sloader tests
go test ./internal/k8sloader -v
```

## Requirements Satisfied

This implementation satisfies the following requirements:

- **Requirement 1.3**: K8s API client retries with exponential backoff when API is unreachable
- **Requirement 9.1**: API server 429 rate limit errors are retried with exponential backoff
- **Requirement 9.2**: API server 5xx errors are retried up to 3 times (configurable)

## Design Alignment

The implementation follows the design document specifications:

1. **Exponential Backoff**: Implements the specified backoff pattern (1s, 2s, 4s, 8s, 16s, max 5 minutes)
2. **Error Categorization**: Uses the error categorization utilities from Task 1
3. **Configurable Parameters**: Supports customization of max attempts, backoff durations, and multiplier
4. **Context Support**: Respects context cancellation for graceful shutdown
5. **Neptune Best Practices**: Follows the patterns from the Neptune migration guide

## Future Enhancements

Potential improvements for future iterations:

1. **Retry-After Header Support**: Parse and respect HTTP Retry-After headers for rate limits
2. **Jitter**: Add random jitter to backoff durations to prevent thundering herd
3. **Circuit Breaker**: Implement circuit breaker pattern for repeated failures
4. **Metrics**: Add built-in metrics collection for retry attempts and success rates
5. **Adaptive Backoff**: Adjust backoff based on error patterns

## References

- Design Document: `.kiro/specs/k8s-direct-resource-loading/design.md`
- Requirements: `.kiro/specs/k8s-direct-resource-loading/requirements.md`
- Neptune Migration Guide: `neptune-migration-guide.md`
- Error Categorization: `internal/k8sloader/errors.go`
