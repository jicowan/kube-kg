# MergeNode Implementation

## Overview

This document describes the implementation of vertex creation using the `mergeV` pattern for AWS Neptune, completing task 2.1 of the Neptune migration spec.

## Implementation Details

### Core Method: `MergeNode`

The `MergeNode` method implements the GraphClient interface for Neptune, providing idempotent vertex creation and updates using the Gremlin `mergeV` pattern.

```go
func (c *Client) MergeNode(ctx context.Context, node *graph.Node) error
```

### Gremlin Query Pattern

The implementation uses the modern `mergeV` pattern (TinkerPop 3.6+) which provides:
- **Idempotent operations**: Safe to retry without creating duplicates
- **Atomic upsert**: Creates or updates in a single operation
- **Efficient**: Optimized for Neptune's query engine

Example generated query:
```gremlin
g.mergeV([(T.id): 'pod-uid-123'])
  .option(onCreate, [
    (T.label): 'Pod',
    'uid': 'pod-uid-123',
    'kind': 'Pod',
    'name': 'nginx-pod',
    'namespace': 'default',
    'label.app': 'nginx'
  ])
  .option(onMatch, [
    'uid': 'pod-uid-123',
    'kind': 'Pod',
    'name': 'nginx-pod',
    'namespace': 'default',
    'label.app': 'nginx'
  ])
```

### Property Mapping Conventions

The implementation follows the design specification for property mapping:

1. **UID as Vertex ID**: The Kubernetes resource UID is used as the Neptune vertex ID
2. **Label as Vertex Label**: The Kubernetes resource Kind is used as the vertex label
3. **Kind Property**: Stored separately for querying convenience
4. **Label Prefix**: Kubernetes labels are stored with `label.` prefix (e.g., `label.app`)
5. **Annotation Prefix**: Kubernetes annotations are stored with `annotation.` prefix (e.g., `annotation.key`)

### Type Handling

The implementation correctly handles various Go types:
- **Strings**: Quoted and escaped
- **Integers** (int, int8, int16, int32, int64, uint, etc.): Numeric format
- **Floats** (float32, float64): Numeric format
- **Booleans**: `true` or `false`
- **Nil**: `null`
- **Complex types**: Converted to string representation

### String Escaping

Special characters are properly escaped for Gremlin queries:
- **Single quotes**: Doubled (`'` → `''`)
- **Backslashes**: Doubled (`\` → `\\`)

This ensures query safety and prevents injection issues.

## Requirements Satisfied

This implementation satisfies the following requirements from the spec:

- **2.1.2.1**: Can create new vertices with labels and properties
- **2.1.2.2**: Can update existing vertices using upsert pattern
- **2.1.2.3**: Node UIDs are used as unique identifiers
- **2.1.2.4**: All Kubernetes resource properties are correctly stored
- **2.1.2.5**: Labels and annotations are properly mapped with prefixes
- **3.1.1**: Vertex creation with proper properties
- **3.1.2**: Vertex update using upsert pattern

## Testing

Comprehensive unit tests cover:

1. **Query Building**: Verifies correct Gremlin query generation
2. **Property Mapping**: Ensures label.* and annotation.* prefixes are preserved
3. **Type Handling**: Tests all supported Go types
4. **String Escaping**: Validates special character handling
5. **Idempotency**: Confirms identical queries for repeated operations
6. **Error Handling**: Tests nil node rejection

All tests pass successfully:
```bash
go test ./internal/neptune -run "Test.*MergeNode"
```

## Usage Example

```go
// Create Neptune client
client, err := neptune.NewClient(ctx, cfg)
if err != nil {
    return err
}
defer client.Close()

// Create a node from Kubernetes resource
node := graph.KubernetesResourceToNode(resource)

// Merge the node (create or update)
err = client.MergeNode(ctx, &node)
if err != nil {
    return fmt.Errorf("failed to merge node: %w", err)
}
```

## Performance Considerations

- **Connection Pooling**: Uses connection pool for efficient resource management
- **Retry Logic**: Automatic retry with exponential backoff for transient errors
- **Query Optimization**: Generates efficient Gremlin queries
- **Batch Support**: Can be extended for batch operations (future task)

## Next Steps

The following tasks build on this implementation:

- **Task 2.6**: Implement vertex deletion
- **Task 3.1**: Implement edge creation using mergeE pattern
- **Task 4**: Implement transaction support for atomic operations
- **Task 6**: Implement batch operations for performance

## References

- Design Document: `.kiro/specs/neptune-migration/design.md`
- Requirements: `.kiro/specs/neptune-migration/requirements.md`
- Tasks: `.kiro/specs/neptune-migration/tasks.md`
- Neptune Gremlin Documentation: https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html
- TinkerPop Gremlin Reference: https://tinkerpop.apache.org/docs/current/reference/
