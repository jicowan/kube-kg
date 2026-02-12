package neptune

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"
	"strings"
	"sync"
)

// Transaction represents a Neptune transaction.
// Neptune transactions are implemented by batching multiple operations
// into a single Gremlin query that executes atomically.
type Transaction struct {
	client     *Client
	ctx        context.Context
	conn       Connection
	mutex      sync.Mutex
	committed  bool
	rolledBack bool
	operations []string
	maxOps     int // Maximum operations per transaction (Neptune limit)
}

// BeginTx starts a new transaction.
// Neptune transactions are implemented by batching operations into a single query.
// The transaction respects Neptune's transaction size limits.
func (c *Client) BeginTx(ctx context.Context) (graph.Transaction, error) {
	// Get a connection from the pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection for transaction: %w", err)
	}

	// Create transaction
	tx := &Transaction{
		client:     c,
		ctx:        ctx,
		conn:       conn,
		committed:  false,
		rolledBack: false,
		operations: make([]string, 0),
		maxOps:     40, // Neptune transaction size limit (conservative estimate)
	}

	return tx, nil
}

// MergeNode adds a node merge operation to the transaction.
func (tx *Transaction) MergeNode(ctx context.Context, node *graph.Node) error {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()

	if tx.committed {
		return fmt.Errorf("transaction already committed")
	}
	if tx.rolledBack {
		return fmt.Errorf("transaction already rolled back")
	}
	if node == nil {
		return fmt.Errorf("node cannot be nil")
	}

	// Check transaction size limit
	if len(tx.operations) >= tx.maxOps {
		return fmt.Errorf("transaction size limit exceeded (%d operations)", tx.maxOps)
	}

	// Build the merge node query
	query := tx.client.buildMergeNodeQuery(node)
	tx.operations = append(tx.operations, query)

	return nil
}

// MergeRelationship adds a relationship merge operation to the transaction.
func (tx *Transaction) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()

	if tx.committed {
		return fmt.Errorf("transaction already committed")
	}
	if tx.rolledBack {
		return fmt.Errorf("transaction already rolled back")
	}
	if rel.SourceID == "" {
		return fmt.Errorf("relationship source ID cannot be empty")
	}
	if rel.TargetID == "" {
		return fmt.Errorf("relationship target ID cannot be empty")
	}
	if rel.Type == "" {
		return fmt.Errorf("relationship type cannot be empty")
	}

	// Check transaction size limit
	if len(tx.operations) >= tx.maxOps {
		return fmt.Errorf("transaction size limit exceeded (%d operations)", tx.maxOps)
	}

	// Build the merge relationship query
	query := tx.client.buildMergeRelationshipQuery(rel)
	tx.operations = append(tx.operations, query)

	return nil
}

// Commit commits the transaction by executing all batched operations atomically.
// If any operation fails, the entire transaction is rolled back automatically by Neptune.
func (tx *Transaction) Commit(ctx context.Context) error {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()

	if tx.committed {
		return fmt.Errorf("transaction already committed")
	}
	if tx.rolledBack {
		return fmt.Errorf("transaction already rolled back")
	}

	// Mark as committed to prevent further operations
	tx.committed = true

	// Return connection to pool after commit
	defer tx.client.pool.Put(tx.conn)

	// If no operations, nothing to commit
	if len(tx.operations) == 0 {
		return nil
	}

	// Build combined query with all operations
	// Neptune executes this atomically - if any operation fails, all are rolled back
	combinedQuery := tx.buildCombinedQuery()

	// Execute with retry logic
	err := tx.client.executeWithRetry(ctx, func() error {
		_, execErr := tx.conn.Execute(ctx, combinedQuery)
		return execErr
	})

	if err != nil {
		// Transaction failed - Neptune automatically rolled back
		return fmt.Errorf("transaction commit failed (automatically rolled back): %w", err)
	}

	return nil
}

// Rollback rolls back the transaction by discarding all batched operations.
// The connection is returned to the pool without executing any operations.
func (tx *Transaction) Rollback(ctx context.Context) error {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()

	if tx.committed {
		return fmt.Errorf("cannot rollback: transaction already committed")
	}
	if tx.rolledBack {
		return nil // Already rolled back, idempotent
	}

	// Mark as rolled back
	tx.rolledBack = true

	// Clear operations
	tx.operations = nil

	// Return connection to pool
	tx.client.pool.Put(tx.conn)

	return nil
}

// Close closes the transaction (should be called in defer).
// If the transaction hasn't been committed or rolled back, it will be rolled back.
func (tx *Transaction) Close(ctx context.Context) error {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()

	// If already committed or rolled back, nothing to do
	if tx.committed || tx.rolledBack {
		return nil
	}

	// Rollback if not committed
	tx.rolledBack = true
	tx.operations = nil
	tx.client.pool.Put(tx.conn)

	return nil
}

// buildCombinedQuery builds a single Gremlin query from all operations.
// The operations are chained together so they execute atomically.
func (tx *Transaction) buildCombinedQuery() string {
	if len(tx.operations) == 0 {
		return ""
	}

	// Chain operations together
	// Each operation returns a result, and we use iterate() to consume it
	// This ensures all operations execute in sequence
	var builder strings.Builder
	for i, op := range tx.operations {
		if i > 0 {
			builder.WriteString(".")
		}
		// Wrap each operation in inject() to chain them
		builder.WriteString(op)
		builder.WriteString(".iterate()")
	}

	return builder.String()
}

// OperationCount returns the number of operations in the transaction.
func (tx *Transaction) OperationCount() int {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()
	return len(tx.operations)
}

// IsCommitted returns true if the transaction has been committed.
func (tx *Transaction) IsCommitted() bool {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()
	return tx.committed
}

// IsRolledBack returns true if the transaction has been rolled back.
func (tx *Transaction) IsRolledBack() bool {
	tx.mutex.Lock()
	defer tx.mutex.Unlock()
	return tx.rolledBack
}
