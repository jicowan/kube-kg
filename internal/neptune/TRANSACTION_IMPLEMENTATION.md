# Neptune Transaction Implementation

## Overview

This document describes the implementation of transaction support for the Neptune client. Transactions allow multiple graph operations to be executed atomically - either all operations succeed or all fail together.

## Design

### Transaction Model

Neptune transactions are implemented by batching multiple Gremlin operations into a single query that executes atomically. This approach:

1. **Batches operations** - Operations are collected in memory until commit
2. **Executes atomically** - All operations are sent as a single Gremlin query
3. **Automatic rollback** - If any operation fails, Neptune automatically rolls back all changes
4. **Respects limits** - Transaction size is limited to 40 operations (Neptune's conservative limit)

### Key Components

#### Transaction Struct

```go
type Transaction struct {
    client     *Client           // Reference to Neptune client
    ctx        context.Context   // Context for the transaction
    conn       Connection        // Dedicated connection from pool
    mutex      sync.Mutex        // Thread-safe operation batching
    committed  bool              // Tracks if transaction is committed
    rolledBack bool              // Tracks if transaction is rolled back
    operations []string          // Batched Gremlin queries
    maxOps     int               // Maximum operations (40 for Neptune)
}
```

#### Interface Implementation

The transaction implements the `Transaction` interface from the design document:

```go
type Transaction interface {
    Commit() error
    Rollback() error
    MergeNode(ctx context.Context, node *Node) error
    MergeRelationship(ctx context.Context, rel *Relationship) error
}
```

## Usage

### Basic Transaction

```go
// Begin transaction
tx, err := client.BeginTx(ctx)
if err != nil {
    return err
}
defer tx.Rollback() // Rollback if not committed

// Add operations
node := &graph.Node{
    ID:    "pod-uid-123",
    Label: "Pod",
    Properties: map[string]interface{}{
        "name":      "my-pod",
        "namespace": "default",
    },
}
if err := tx.MergeNode(ctx, node); err != nil {
    return err
}

rel := graph.Relationship{
    SourceID: "deployment-uid",
    TargetID: "pod-uid-123",
    Type:     "OWNS",
}
if err := tx.MergeRelationship(ctx, rel); err != nil {
    return err
}

// Commit transaction
if err := tx.Commit(); err != nil {
    return err
}
```

### Batch Processing with Transactions

```go
func processBatch(ctx context.Context, client *Client, nodes []*graph.Node) error {
    const batchSize = 40 // Neptune transaction limit
    
    for i := 0; i < len(nodes); i += batchSize {
        end := min(i+batchSize, len(nodes))
        batch := nodes[i:end]
        
        // Process batch in transaction
        tx, err := client.BeginTx(ctx)
        if err != nil {
            return err
        }
        
        for _, node := range batch {
            if err := tx.MergeNode(ctx, node); err != nil {
                tx.Rollback()
                return err
            }
        }
        
        if err := tx.Commit(); err != nil {
            return err
        }
    }
    
    return nil
}
```

### Error Handling with Automatic Rollback

```go
func syncResource(ctx context.Context, client *Client, resource Resource) error {
    tx, err := client.BeginTx(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback() // Automatic rollback if commit not called
    
    // Create node
    node := resourceToNode(resource)
    if err := tx.MergeNode(ctx, node); err != nil {
        return err // Rollback happens automatically
    }
    
    // Create relationships
    for _, rel := range extractRelationships(resource) {
        if err := tx.MergeRelationship(ctx, rel); err != nil {
            return err // Rollback happens automatically
        }
    }
    
    // Commit - if this succeeds, rollback is not called
    return tx.Commit()
}
```

## Implementation Details

### Operation Batching

Operations are batched in memory as Gremlin query strings:

```go
func (tx *Transaction) MergeNode(ctx context.Context, node *graph.Node) error {
    // Build Gremlin query
    query := tx.client.buildMergeNodeQuery(node)
    
    // Add to batch
    tx.operations = append(tx.operations, query)
    
    return nil
}
```

### Combined Query Execution

On commit, all operations are combined into a single Gremlin query:

```go
func (tx *Transaction) buildCombinedQuery() string {
    var builder strings.Builder
    for i, op := range tx.operations {
        if i > 0 {
            builder.WriteString(".")
        }
        builder.WriteString(op)
        builder.WriteString(".iterate()")
    }
    return builder.String()
}
```

Example combined query:
```gremlin
g.mergeV([(T.id): 'uid-1']).iterate().
g.mergeV([(T.id): 'uid-2']).iterate().
g.mergeE([(Direction.OUT): 'uid-1', (Direction.IN): 'uid-2']).iterate()
```

### Atomic Execution

Neptune executes the combined query atomically:
- If all operations succeed, changes are committed
- If any operation fails, all changes are rolled back automatically
- No partial state is visible to other clients

### Connection Management

Each transaction gets a dedicated connection from the pool:

```go
func (c *Client) BeginTx(ctx context.Context) (*Transaction, error) {
    // Get connection from pool
    conn, err := c.pool.Get(ctx)
    if err != nil {
        return nil, err
    }
    
    // Create transaction with dedicated connection
    tx := &Transaction{
        client: c,
        conn:   conn,
        // ...
    }
    
    return tx, nil
}
```

The connection is returned to the pool on commit or rollback:

```go
func (tx *Transaction) Commit() error {
    defer tx.client.pool.Put(tx.conn) // Return connection
    
    // Execute combined query
    // ...
}

func (tx *Transaction) Rollback() error {
    tx.client.pool.Put(tx.conn) // Return connection
    return nil
}
```

## Transaction Size Limits

### Neptune Limits

Neptune has transaction size limits based on:
- Number of operations
- Total data size
- Query complexity

### Conservative Limit

We use a conservative limit of **40 operations** per transaction:
- Based on Neptune's documented limits
- Accounts for ~200 records / 5 properties per vertex
- Provides safety margin for complex operations

### Handling Large Batches

For large batches, split into multiple transactions:

```go
const maxOpsPerTx = 40

for i := 0; i < len(operations); i += maxOpsPerTx {
    end := min(i+maxOpsPerTx, len(operations))
    batch := operations[i:end]
    
    tx, _ := client.BeginTx(ctx)
    for _, op := range batch {
        tx.MergeNode(ctx, op)
    }
    tx.Commit()
}
```

## Error Handling

### Transaction State Validation

Operations validate transaction state:

```go
func (tx *Transaction) MergeNode(ctx context.Context, node *graph.Node) error {
    if tx.committed {
        return fmt.Errorf("transaction already committed")
    }
    if tx.rolledBack {
        return fmt.Errorf("transaction already rolled back")
    }
    // ...
}
```

### Size Limit Validation

Operations check transaction size:

```go
if len(tx.operations) >= tx.maxOps {
    return fmt.Errorf("transaction size limit exceeded (%d operations)", tx.maxOps)
}
```

### Commit Failures

If commit fails, Neptune automatically rolls back:

```go
func (tx *Transaction) Commit() error {
    // Execute combined query
    err := tx.conn.Execute(tx.ctx, combinedQuery)
    if err != nil {
        return fmt.Errorf("transaction commit failed (automatically rolled back): %w", err)
    }
    return nil
}
```

### Retry Logic

Commit uses the client's retry logic for transient errors:

```go
err := tx.client.executeWithRetry(tx.ctx, func() error {
    _, execErr := tx.conn.Execute(tx.ctx, combinedQuery)
    return execErr
})
```

## Thread Safety

### Mutex Protection

All transaction operations are protected by a mutex:

```go
func (tx *Transaction) MergeNode(ctx context.Context, node *graph.Node) error {
    tx.mutex.Lock()
    defer tx.mutex.Unlock()
    
    // Safe to modify tx.operations
    tx.operations = append(tx.operations, query)
    return nil
}
```

### Concurrent Operations

Multiple goroutines can safely add operations to the same transaction:

```go
tx, _ := client.BeginTx(ctx)

var wg sync.WaitGroup
for _, node := range nodes {
    wg.Add(1)
    go func(n *graph.Node) {
        defer wg.Done()
        tx.MergeNode(ctx, n) // Thread-safe
    }(node)
}
wg.Wait()

tx.Commit()
```

## Testing

### Unit Tests

Comprehensive unit tests cover:
- Transaction creation
- Operation batching
- Commit/rollback behavior
- Error conditions
- Size limits
- Thread safety

Run tests:
```bash
go test -v ./internal/neptune/transaction_test.go
```

### Test Coverage

- `TestBeginTx` - Transaction creation
- `TestTransaction_MergeNode` - Node operations
- `TestTransaction_MergeRelationship` - Relationship operations
- `TestTransaction_Commit` - Commit behavior
- `TestTransaction_Rollback` - Rollback behavior
- `TestTransaction_buildCombinedQuery` - Query building
- `TestTransaction_OperationCount` - Operation counting
- `TestTransaction_ConcurrentOperations` - Thread safety

## Best Practices

### 1. Always Use Defer for Rollback

```go
tx, err := client.BeginTx(ctx)
if err != nil {
    return err
}
defer tx.Rollback() // Ensures cleanup on error

// ... operations ...

return tx.Commit() // Prevents rollback if successful
```

### 2. Respect Size Limits

```go
const maxOpsPerTx = 40

if len(operations) > maxOpsPerTx {
    // Split into multiple transactions
    for i := 0; i < len(operations); i += maxOpsPerTx {
        // Process batch
    }
}
```

### 3. Handle Errors Properly

```go
if err := tx.MergeNode(ctx, node); err != nil {
    // Transaction will be rolled back by defer
    return fmt.Errorf("failed to add node: %w", err)
}
```

### 4. Use Transactions for Related Operations

```go
// Good: Related operations in one transaction
tx, _ := client.BeginTx(ctx)
tx.MergeNode(ctx, deployment)
tx.MergeNode(ctx, replicaSet)
tx.MergeRelationship(ctx, ownsRel)
tx.Commit()

// Avoid: Separate transactions for related operations
client.MergeNode(ctx, deployment)
client.MergeNode(ctx, replicaSet)
client.MergeRelationship(ctx, ownsRel)
```

### 5. Monitor Transaction Size

```go
tx, _ := client.BeginTx(ctx)

for _, node := range nodes {
    if tx.OperationCount() >= 35 { // Leave margin
        tx.Commit()
        tx, _ = client.BeginTx(ctx)
    }
    tx.MergeNode(ctx, node)
}

tx.Commit()
```

## Performance Considerations

### Batching Benefits

Transactions provide significant performance benefits:
- **Reduced network round-trips** - One query instead of many
- **Atomic execution** - No intermediate states
- **Better throughput** - Neptune optimizes batch execution

### Optimal Batch Size

For best performance:
- Use batches of 20-40 operations
- Larger batches reduce overhead
- Smaller batches reduce memory usage
- Balance based on workload

### Connection Pooling

Transactions use pooled connections:
- No connection overhead per transaction
- Connections reused across transactions
- Pool size configurable via `MAX_CONNECTIONS`

## Troubleshooting

### Transaction Size Exceeded

**Error**: `transaction size limit exceeded (40 operations)`

**Solution**: Split operations into multiple transactions

```go
for i := 0; i < len(ops); i += 40 {
    batch := ops[i:min(i+40, len(ops))]
    tx, _ := client.BeginTx(ctx)
    for _, op := range batch {
        tx.MergeNode(ctx, op)
    }
    tx.Commit()
}
```

### Transaction Already Committed

**Error**: `transaction already committed`

**Solution**: Don't reuse transactions after commit

```go
// Wrong
tx, _ := client.BeginTx(ctx)
tx.Commit()
tx.MergeNode(ctx, node) // Error!

// Right
tx1, _ := client.BeginTx(ctx)
tx1.Commit()

tx2, _ := client.BeginTx(ctx)
tx2.MergeNode(ctx, node)
tx2.Commit()
```

### Connection Pool Exhausted

**Error**: `failed to get connection for transaction`

**Solution**: Increase pool size or ensure transactions are closed

```go
// Increase pool size
cfg.MaxConnections = 100

// Ensure cleanup
tx, _ := client.BeginTx(ctx)
defer tx.Rollback() // Always cleanup
```

## Requirements Mapping

This implementation satisfies the following requirements:

- **2.1.5.1**: BeginTx method returning Transaction interface ✓
- **2.1.5.2**: Transaction Commit with automatic rollback on error ✓
- **2.1.5.3**: Transaction Rollback with cleanup ✓
- **2.1.5.4**: Transaction error handling and retry logic ✓
- **2.1.5.5**: Respect Neptune transaction size limits ✓

## Future Enhancements

Potential improvements for future iterations:

1. **Dynamic batch sizing** - Adjust batch size based on operation complexity
2. **Transaction metrics** - Track transaction success/failure rates
3. **Savepoints** - Partial rollback within transactions
4. **Read operations** - Support read queries in transactions
5. **Nested transactions** - Support for sub-transactions

## References

- [Neptune Gremlin Documentation](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [Neptune Best Practices](https://docs.aws.amazon.com/neptune/latest/userguide/best-practices.html)
- [TinkerPop Gremlin Reference](https://tinkerpop.apache.org/docs/current/reference/)
- Design Document: `.kiro/specs/neptune-migration/design.md`
- Requirements: `.kiro/specs/neptune-migration/requirements.md`
