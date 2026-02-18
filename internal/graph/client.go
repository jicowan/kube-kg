package graph

import (
	"context"
)

// GraphClient defines the interface for graph database operations.
// This interface is implemented by both Neo4j and Neptune clients,
// allowing the processor to work with either database transparently.
type GraphClient interface {
	// Connect establishes connection to the graph database
	Connect(ctx context.Context) error

	// Close closes the connection to the graph database
	Close(ctx context.Context) error

	// Ping checks if the connection is healthy
	Ping(ctx context.Context) error

	// MergeNode creates or updates a node in the graph
	MergeNode(ctx context.Context, node *Node) error

	// MergeRelationship creates or updates a relationship in the graph
	MergeRelationship(ctx context.Context, rel Relationship) error

	// DeleteNode deletes a node from the graph
	DeleteNode(ctx context.Context, uid string) error

	// BeginTx starts a new transaction
	BeginTx(ctx context.Context) (Transaction, error)

	// BatchMergeNodesAndRelationships merges nodes and relationships in optimized batches
	// This is useful for initial sync or bulk operations
	BatchMergeNodesAndRelationships(ctx context.Context, nodes []*Node, relationships []Relationship) error

	// RetryDeferredRelationships retries creating relationships that failed during initial sync
	// Returns (successCount, failCount, error)
	RetryDeferredRelationships(ctx context.Context) (int, int, error)
}

// Transaction defines the interface for graph database transactions.
type Transaction interface {
	// Commit commits the transaction
	Commit(ctx context.Context) error

	// Rollback rolls back the transaction
	Rollback(ctx context.Context) error

	// Close closes the transaction (should be called in defer)
	Close(ctx context.Context) error

	// MergeNode creates or updates a node within the transaction
	MergeNode(ctx context.Context, node *Node) error

	// MergeRelationship creates or updates a relationship within the transaction
	MergeRelationship(ctx context.Context, rel Relationship) error
}
