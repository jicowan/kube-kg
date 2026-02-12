# DeleteNode Implementation

## Overview

This document describes the implementation of the `DeleteNode` method for the Neptune client, which provides vertex deletion functionality for the Neptune graph database.

## Implementation Details

### Method Signature

```go
func (c *Client) DeleteNode(ctx context.Context, uid string) error
```

### Key Features

1. **Idempotent Deletion**: The implementation uses the `fold().coalesce()` pattern to ensure that deleting a non-existent vertex does not cause an error.

2. **Automatic Edge Cascade**: Neptune automatically removes all connected edges when a vertex is deleted, so no explicit edge handling is required.

3. **Special Character Handling**: The implementation properly escapes special characters (single quotes and backslashes) in UIDs using the existing `escapeString` function.

4. **Error Handling**: The method includes proper error handling with retry logic through the existing `executeWithRetry` mechanism.

### Gremlin Query Pattern

The delete operation uses the following Gremlin query pattern:

```gremlin
g.V('uid').fold().coalesce(unfold().drop(), constant(null))
```

**How it works:**
- `g.V('uid')` - Find the vertex by UID
- `.fold()` - Wrap the result in a list (empty list if vertex doesn't exist)
- `.coalesce()` - Choose between two alternatives:
  - `unfold().drop()` - If vertex exists, unfold and drop it
  - `constant(null)` - If vertex doesn't exist, return null (no error)

This pattern ensures idempotency - the operation succeeds whether the vertex exists or not.

### Requirements Satisfied

The implementation satisfies the following requirements from the spec:

- **2.1.4.1**: Can delete vertices by UID
- **2.1.4.2**: All connected edges are automatically removed (Neptune feature)
- **2.1.4.4**: Non-existent nodes don't cause errors (idempotent)
- **3.1.4**: Vertex deletion with cascade to edges

## Testing

### Unit Tests

The implementation includes comprehensive unit tests in `delete_node_test.go`:

1. **TestClient_DeleteNode_EmptyUID**: Verifies that empty UID returns an error
2. **TestClient_buildDeleteNodeQuery**: Tests query building for various UID formats
3. **TestDeleteNodeQueryIdempotency**: Verifies the fold/coalesce pattern is used
4. **TestDeleteNodeQueryFormat**: Tests exact query format for different UIDs
5. **TestDeleteNodeCascadeEdges**: Documents Neptune's automatic edge deletion

### Test Coverage

- Empty UID validation
- Simple UIDs
- UIDs with single quotes
- UIDs with backslashes
- UIDs with mixed special characters
- Query format verification
- Idempotency pattern verification

## Usage Example

```go
// Create a Neptune client
client, err := NewClient(ctx, config)
if err != nil {
    return err
}
defer client.Close()

// Delete a node by UID
err = client.DeleteNode(ctx, "pod-uid-123")
if err != nil {
    return fmt.Errorf("failed to delete node: %w", err)
}

// Deleting the same node again is safe (idempotent)
err = client.DeleteNode(ctx, "pod-uid-123")
// No error - operation succeeds
```

## Design Decisions

### Why fold/coalesce instead of simple drop()?

Using `g.V('uid').drop()` would fail with an error if the vertex doesn't exist. The `fold().coalesce()` pattern makes the operation idempotent, which is essential for:

1. **Retry Safety**: If a delete operation is retried due to transient errors, it won't fail on subsequent attempts
2. **Event Processing**: When processing Kubernetes delete events, the resource might already be deleted
3. **Consistency**: Matches the behavior of other operations (MergeNode is also idempotent)

### Why not explicitly handle edges?

Neptune automatically removes all edges connected to a vertex when the vertex is deleted. This is a built-in feature of Neptune (and most graph databases), so we don't need to:

1. Query for connected edges
2. Explicitly delete edges
3. Handle edge deletion errors

This simplifies the implementation and improves performance.

## Integration with GraphClient Interface

The `DeleteNode` method implements part of the `GraphClient` interface, which is used by the processor to interact with the graph database. This allows the processor to work with either Neo4j or Neptune without code changes.

## Performance Considerations

1. **Single Query**: The delete operation uses a single Gremlin query, minimizing network round-trips
2. **No Edge Queries**: We don't need to query for edges before deletion, as Neptune handles this automatically
3. **Retry Logic**: The existing retry mechanism handles transient failures without additional overhead

## Future Enhancements

Potential future improvements:

1. **Batch Deletion**: Support deleting multiple vertices in a single transaction
2. **Soft Delete**: Option to mark vertices as deleted instead of removing them
3. **Deletion Hooks**: Callbacks before/after deletion for custom logic
4. **Metrics**: Track deletion counts and latencies

## References

- [Neptune Gremlin Documentation](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [TinkerPop Gremlin Reference](https://tinkerpop.apache.org/docs/current/reference/)
- [Neptune Best Practices](https://docs.aws.amazon.com/neptune/latest/userguide/best-practices.html)
- Neptune Migration Steering Guide: `.kiro/steering/neptune-migration-guide.md`
