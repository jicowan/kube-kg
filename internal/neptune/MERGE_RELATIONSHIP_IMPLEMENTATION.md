# MergeRelationship Implementation

## Overview

This document describes the implementation of the `MergeRelationship` method for the Neptune client, which creates or updates edges (relationships) in the Neptune graph database using the Gremlin `mergeE` pattern.

## Implementation Details

### Method Signature

```go
func (c *Client) MergeRelationship(ctx context.Context, rel graph.Relationship) error
```

### Parameters

- `ctx`: Context for cancellation and timeout control
- `rel`: Relationship structure containing:
  - `SourceID`: UID of the source vertex
  - `TargetID`: UID of the target vertex
  - `Type`: Relationship type (e.g., OWNS, SELECTS, MOUNTS)

### Supported Relationship Types

The implementation supports all relationship types specified in the requirements:

1. **OWNS** - Owner reference relationships (Deployment → ReplicaSet → Pod)
2. **SELECTS** - Service selector relationships (Service → Pod)
3. **MOUNTS** - Volume mount relationships (Pod → ConfigMap/Secret)
4. **REFERENCES** - Generic reference relationships (Certificate → Secret)
5. **TARGETS** - Targeting relationships (HPA → Deployment)
6. **PROTECTS** - Protection relationships (PDB → Deployment)
7. **ROUTES_TO** - Routing relationships (Ingress → Service)
8. **SECURES** - Security relationships (NetworkPolicy → Pod)
9. **INSTANCE_OF** - CR to CRD relationships (Certificate → CRD)

### Gremlin Query Pattern

The implementation uses the modern `mergeE` pattern for idempotent edge creation:

```gremlin
g.mergeE([
    (Direction.OUT): 'source-uid',
    (Direction.IN): 'target-uid',
    (T.label): 'RELATIONSHIP_TYPE'
  ])
  .option(onCreate, [:])
  .option(onMatch, [:])
```

#### Why mergeE?

- **Idempotent**: Creating the same edge multiple times has no effect
- **Atomic**: The operation is atomic - either succeeds completely or fails
- **Efficient**: Neptune optimizes mergeE operations internally
- **Modern**: Uses TinkerPop 3.6+ features supported by Neptune 1.2.1.0+

### Query Building

The `buildMergeRelationshipQuery` method constructs the Gremlin query:

1. **Escape special characters** in UIDs (single quotes, backslashes)
2. **Build merge identifier** using Direction.OUT, Direction.IN, and T.label
3. **Add onCreate/onMatch options** (empty maps since we don't have edge properties)

### Error Handling

The method validates inputs and returns descriptive errors:

- Empty source ID: `"relationship source ID cannot be empty"`
- Empty target ID: `"relationship target ID cannot be empty"`
- Empty relationship type: `"relationship type cannot be empty"`

### Retry Logic

The implementation uses the client's `executeWithRetry` mechanism:

- Retries transient errors (connection issues, timeouts)
- Uses exponential backoff for throttling errors
- Respects context cancellation
- Logs retry attempts

### Connection Management

- Gets connection from pool
- Returns connection to pool after use
- Ensures connection health before execution
- Recovers from connection failures

## Testing

### Unit Tests

The implementation includes comprehensive unit tests:

1. **Input Validation Tests**
   - Empty source ID
   - Empty target ID
   - Empty relationship type

2. **Query Building Tests**
   - All relationship types (OWNS, SELECTS, MOUNTS, etc.)
   - Special character escaping
   - Query format verification

3. **Idempotency Tests**
   - Verifies identical queries for same relationship
   - Confirms mergeE usage

4. **Relationship Type Tests**
   - Tests all 9 supported relationship types
   - Verifies correct type in query

### Test Coverage

All tests pass successfully:
- ✅ Input validation
- ✅ Query building
- ✅ Special character escaping
- ✅ All relationship types
- ✅ Idempotency
- ✅ Query format

## Usage Example

```go
// Create a Neptune client
client, err := neptune.NewClient(ctx, config)
if err != nil {
    return err
}
defer client.Close()

// Create an OWNS relationship (Deployment → ReplicaSet)
rel := graph.Relationship{
    SourceID: "deployment-uid-123",
    TargetID: "replicaset-uid-456",
    Type:     "OWNS",
}

err = client.MergeRelationship(ctx, rel)
if err != nil {
    return fmt.Errorf("failed to create relationship: %w", err)
}
```

## Performance Considerations

1. **Connection Pooling**: Uses connection pool to avoid connection overhead
2. **Retry Logic**: Automatically retries transient failures
3. **Idempotency**: Safe to call multiple times without side effects
4. **Batching**: For bulk operations, consider batching multiple relationships in a transaction

## Requirements Satisfied

This implementation satisfies the following requirements:

- **2.1.3.1**: Can create edges between vertices using resource UIDs ✅
- **2.1.3.2**: Relationship types (OWNS, SELECTS, MOUNTS) are preserved ✅
- **2.1.3.6**: Relationships are idempotent (can be safely retried) ✅
- **3.1.3**: Edge creation using mergeE pattern ✅

## Future Enhancements

Potential future improvements:

1. **Edge Properties**: Support for additional edge properties (metadata, timestamps)
2. **Batch Operations**: Optimize bulk relationship creation
3. **Relationship Queries**: Add methods to query relationships
4. **Relationship Deletion**: Add method to delete specific relationships

## References

- [Neptune Gremlin Documentation](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [TinkerPop mergeE Documentation](https://tinkerpop.apache.org/docs/current/reference/#mergee-step)
- [Design Document](../../.kiro/specs/neptune-migration/design.md)
- [Requirements Document](../../.kiro/specs/neptune-migration/requirements.md)
