# Neptune Integration Tests

## Overview

This directory contains comprehensive unit tests for the Neptune client that verify functionality without requiring a real Neptune database instance. All tests use mocks and test the query building, error handling, and client logic.

## Prerequisites

No special prerequisites are required. Tests run locally without external dependencies.

## Running the Tests

### Run All Tests

```bash
# From project root
go test -v ./internal/neptune/

# With coverage
go test -v -cover ./internal/neptune/
```

### Run Specific Test

```bash
go test -v -run TestClient_MergeNode ./internal/neptune/
```

### Run from CI/CD

```bash
# Example GitHub Actions workflow
- name: Run Neptune Tests
  run: |
    go test -v -cover ./internal/neptune/
```

## Test Coverage

The test suite covers:

### 1. Client Creation and Configuration (`client_test.go`)
- Client initialization with valid/invalid config
- Connection management (Connect, Close, Ping)
- Retry logic with exponential backoff
- Error categorization (transient, permanent, throttle)
- Context cancellation handling
- Connection pool size management

### 2. Node Operations (`merge_node_test.go`)
- MergeNode query building
- Property mapping and escaping
- Label and annotation handling
- Special character escaping
- Idempotent operations
- Various property types (string, int, bool, float, nil)

### 3. Relationship Operations (`merge_relationship_test.go`)
- MergeRelationship query building
- All relationship types (OWNS, SELECTS, MOUNTS, etc.)
- Special character escaping in UIDs
- Idempotent edge creation
- Query format validation

### 4. Deletion Operations (`delete_node_test.go`)
- DeleteNode query building
- Idempotent deletion (fold/coalesce pattern)
- Special character handling
- Cascade edge deletion behavior

### 5. Batch Operations (`batch_test.go`)
- Batch node merging
- Batch relationship merging
- Batch size calculation
- Query optimization
- Batch config validation

### 6. Transaction Management (`transaction_test.go`)
- Transaction creation
- Node and relationship operations in transactions
- Commit and rollback
- Transaction size limits
- Concurrent operations
- Idempotent rollback

### 7. Error Handling (`errors_test.go`)
- Error categorization
- Retry logic
- Operation errors with context
- Error unwrapping

### 8. IAM Authentication (`iam_auth_test.go`)
- Token generation
- Token caching and expiry
- Token invalidation
- Concurrent token requests

### 9. Connection Pooling (`pool_test.go`)
- Pool creation and initialization
- Connection get/put operations
- Pool size management
- Connection health checks
- Pool closure and cleanup

## Test Data

All tests use mock data and don't require cleanup. Tests are isolated and don't affect each other.

## Troubleshooting

### Test Failures

**Problem**: Tests fail unexpectedly

**Solution**:
1. Run tests with verbose output: `go test -v ./internal/neptune/`
2. Check for compilation errors: `go build ./internal/neptune/`
3. Verify all dependencies are installed: `go mod tidy`
4. Run specific failing test: `go test -v -run TestName ./internal/neptune/`

## Performance

Unit tests run very quickly:

- **Total test suite**: < 10 seconds
- **Individual tests**: < 1 second each
- **Query building tests**: < 1ms each

## Best Practices

1. **Test Isolation**: Each test should be independent
2. **Use Table-Driven Tests**: Use subtests for multiple test cases
3. **Test Edge Cases**: Include tests for empty inputs, special characters, etc.
4. **Verify Query Format**: Check that generated queries are correct
5. **Test Error Conditions**: Verify error handling for invalid inputs

## Adding New Tests

When adding new tests:

1. Create test file with `_test.go` suffix
2. Use table-driven tests for multiple cases
3. Test both success and error cases
4. Verify query format and content
5. Document test purpose
6. Update this README with new test coverage

Example:

```go
func TestClient_MyNewFeature(t *testing.T) {
    tests := []struct {
        name         string
        input        string
        wantContains []string
        wantError    bool
    }{
        {
            name:         "valid input",
            input:        "test",
            wantContains: []string{"expected", "output"},
            wantError:    false,
        },
        {
            name:      "invalid input",
            input:     "",
            wantError: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            client := &Client{}
            result, err := client.MyNewFeature(tt.input)
            
            if tt.wantError {
                require.Error(t, err)
                return
            }
            
            require.NoError(t, err)
            for _, want := range tt.wantContains {
                assert.Contains(t, result, want)
            }
        })
    }
}
```

## References

- [Neptune Gremlin Documentation](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [Neptune Best Practices](https://docs.aws.amazon.com/neptune/latest/userguide/best-practices.html)
- [Go Testing Package](https://pkg.go.dev/testing)
- [Testify Suite](https://pkg.go.dev/github.com/stretchr/testify/suite)
