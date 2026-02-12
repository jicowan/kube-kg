# Error Handling and Retry Logic Enhancements

## Overview

This document describes the comprehensive error handling and retry logic enhancements implemented for the Neptune client as part of Task 5 of the Neptune migration.

## Requirements Addressed

- **Requirement 3.3.1**: Transient error handling with retry and exponential backoff
- **Requirement 3.3.2**: Transaction error handling with automatic rollback and clear error logging

## Key Enhancements

### 1. Enhanced Error Categorization

**File**: `internal/neptune/errors.go`

#### Error Categories
- **Transient**: Temporary failures that should be retried (connection issues, timeouts, network errors)
- **Permanent**: Errors that won't be fixed by retrying (invalid queries, authorization failures)
- **Throttle**: Rate limiting errors that need aggressive backoff

#### New Error Patterns Detected

**Transient Errors**:
- Connection issues: `connection refused`, `connection reset`, `broken pipe`, `EOF`
- Network issues: `network is unreachable`, `no route to host`, `i/o timeout`
- Service issues: `service unavailable`, `bad gateway`, `gateway timeout`
- Temporary failures: `temporary failure`, `connection closed`, `connection lost`

**Throttle Errors**:
- `ThrottlingException`, `TooManyRequestsException`
- `rate limit`, `rate exceeded`, `too many requests`
- `request rate exceeded`, `quota exceeded`

**Permanent Errors**:
- Query errors: `invalid query`, `syntax error`, `malformed`
- Authorization: `unauthorized`, `forbidden`, `not found`
- Invalid parameters: `invalid argument`, `invalid parameter`, `bad request`
- Unsupported operations: `method not allowed`, `unsupported`

#### Context Cancellation Handling
- Properly detects `context.Canceled` and `context.DeadlineExceeded`
- Treats context cancellation as permanent (no retry)

### 2. OperationError Type

**New structured error type** that wraps errors with rich context:

```go
type OperationError struct {
    Operation string                 // e.g., "MergeNode", "DeleteNode"
    Category  ErrorCategory          // Error category for retry logic
    Attempt   int                    // Attempt number (0-indexed)
    Duration  time.Duration          // Duration of the operation
    Err       error                  // Underlying error
    Context   map[string]interface{} // Additional context (node_id, query, etc.)
}
```

**Benefits**:
- Comprehensive error logging with full context
- Easy error unwrapping with `errors.Unwrap()`
- Structured error information for debugging
- Includes operation timing for performance analysis

### 3. Enhanced Retry Logic

**File**: `internal/neptune/client.go`

#### executeWithRetryContext Method

Replaces the basic `executeWithRetry` with a context-aware version:

```go
func (c *Client) executeWithRetryContext(
    ctx context.Context,
    operationName string,
    operation func() error,
    opContext map[string]interface{},
) error
```

**Features**:
- **Operation naming**: Clear identification of what operation failed
- **Rich context**: Additional metadata (node IDs, query details, etc.)
- **Timing**: Records duration of each attempt
- **Smart backoff**: Different strategies for transient vs throttle errors
- **Context cancellation**: Respects context cancellation immediately
- **Comprehensive logging**: Logs all retry attempts with full context

#### Backoff Strategy

**Transient Errors**:
- Initial backoff: Configurable (default 1s)
- Multiplier: 2x per attempt
- Max backoff: 30 seconds

**Throttle Errors**:
- Initial backoff: Configurable (default 1s)
- Multiplier: 3x per attempt (more aggressive)
- Max backoff: 30 seconds

**Example backoff sequence for transient errors**:
- Attempt 1: 1s
- Attempt 2: 2s
- Attempt 3: 4s
- Attempt 4: 8s

**Example backoff sequence for throttle errors**:
- Attempt 1: 1s
- Attempt 2: 3s
- Attempt 3: 9s
- Attempt 4: 27s

### 4. Enhanced Connection Recovery

**File**: `internal/neptune/client.go`

#### ensureConnection Method

Improved connection health checking and recovery:

```go
func (c *Client) ensureConnection(ctx context.Context) error
```

**Features**:
- Checks connection health before operations
- Attempts recovery with retry logic
- Gets fresh connection from pool during recovery
- Verifies connection works with test query
- Logs recovery attempts and success
- Includes pool size in error context

### 5. Enhanced Query Execution

**File**: `internal/neptune/client.go`

#### executeQueryWithContext Method

Replaces basic `executeQuery` with context-aware version:

```go
func (c *Client) executeQueryWithContext(
    ctx context.Context,
    query string,
    opContext map[string]interface{},
) (interface{}, error)
```

**Features**:
- Ensures connection health before execution
- Adds query details to error context
- Uses enhanced retry logic
- Comprehensive error logging

### 6. Operation-Specific Error Context

All graph operations now include rich context in errors:

**MergeNode**:
```go
opContext := map[string]interface{}{
    "operation": "MergeNode",
    "node_id":   node.ID,
    "node_label": node.Label,
}
```

**DeleteNode**:
```go
opContext := map[string]interface{}{
    "operation": "DeleteNode",
    "node_uid":  uid,
}
```

**MergeRelationship**:
```go
opContext := map[string]interface{}{
    "operation":         "MergeRelationship",
    "source_id":         rel.SourceID,
    "target_id":         rel.TargetID,
    "relationship_type": rel.Type,
}
```

### 7. Helper Functions

**File**: `internal/neptune/errors.go`

New utility functions for error checking:

```go
func IsRetryable(err error) bool    // Returns true for transient or throttle errors
func IsTransient(err error) bool    // Returns true for transient errors
func IsThrottle(err error) bool     // Returns true for throttle errors
func IsPermanent(err error) bool    // Returns true for permanent errors
```

### 8. Error Constants

**File**: `internal/neptune/errors.go`

New error constants for common scenarios:

```go
var (
    ErrConnectionClosed    = errors.New("connection closed")
    ErrInvalidQuery        = errors.New("invalid query")
    ErrTimeout             = errors.New("operation timeout")
    ErrMaxRetriesExceeded  = errors.New("maximum retry attempts exceeded")
    ErrConnectionUnhealthy = errors.New("connection is unhealthy")
    ErrContextCanceled     = errors.New("context canceled")
)
```

## Logging Enhancements

### Retry Logging

**Before**:
```
Operation failed (attempt 1/3): connection refused. Retrying...
```

**After**:
```
Operation MergeNode failed (attempt 1/4, category: transient, duration: 45ms): connection refused. Retrying in 1s...
```

### Success After Retry

**New**:
```
Operation MergeNode succeeded after 3 attempts (duration: 23ms)
```

### Permanent Error Logging

**New**:
```
Operation MergeNode failed with permanent error: operation failed (attempt 1, duration 12ms, category permanent): invalid query syntax
```

### Connection Recovery Logging

**New**:
```
Connection unhealthy, attempting recovery...
Connection recovery successful
```

## Configuration

All retry behavior is configurable via environment variables:

```bash
# Retry configuration
RETRY_ATTEMPTS=3          # Number of retry attempts (default: 3)
RETRY_BACKOFF=1s          # Initial backoff duration (default: 1s)
```

## Testing

### Test Coverage

**File**: `internal/neptune/errors_test.go`

Comprehensive test coverage for:
- Error categorization (25 test cases)
- Error constants
- ErrorCategory string representation
- OperationError creation and formatting
- Error unwrapping
- Helper functions (IsRetryable, IsTransient, IsThrottle, IsPermanent)

**File**: `internal/neptune/client_test.go`

Integration tests for:
- Retry logic with transient errors
- No retry for permanent errors
- Respecting max retry attempts
- Context cancellation handling
- Exponential backoff for throttle errors

### Test Results

All tests pass:
```
ok      kube-kg/internal/neptune        6.734s
```

## Benefits

1. **Improved Reliability**: Automatic recovery from transient failures
2. **Better Observability**: Rich error context and comprehensive logging
3. **Smarter Retries**: Different strategies for different error types
4. **Resource Protection**: Aggressive backoff for throttling errors
5. **Debugging**: Detailed error information with operation context
6. **Performance Insights**: Operation timing in error messages
7. **Maintainability**: Clean error handling patterns throughout codebase

## Best Practices Followed

1. **Error Wrapping**: Uses `fmt.Errorf` with `%w` for error chains
2. **Context Propagation**: Respects context cancellation
3. **Structured Errors**: OperationError provides rich context
4. **Logging**: Comprehensive logging at appropriate levels
5. **Testing**: Extensive test coverage for all error scenarios
6. **Configuration**: Retry behavior is configurable
7. **Documentation**: Clear error messages and documentation

## Future Enhancements

Potential future improvements:
1. **Circuit Breaker**: Prevent cascading failures
2. **Metrics**: Expose retry metrics via Prometheus
3. **Adaptive Backoff**: Adjust backoff based on error patterns
4. **Error Budget**: Track error rates and alert on thresholds
5. **Distributed Tracing**: Add trace IDs to error context
