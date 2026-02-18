package neo4j

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// Ensure Client implements graph.GraphClient interface
var _ graph.GraphClient = (*Client)(nil)

// Ensure neo4jTransaction implements graph.Transaction interface
var _ graph.Transaction = (*neo4jTransaction)(nil)

// neo4jTransaction wraps a Neo4j transaction to implement the graph.Transaction interface.
type neo4jTransaction struct {
	tx      neo4j.ExplicitTransaction
	session neo4j.SessionWithContext
	client  *Client
}

// Connect is a no-op for Neo4j as connection is established in NewClient.
func (c *Client) Connect(ctx context.Context) error {
	return c.VerifyConnectivity(ctx)
}

// Ping checks if the Neo4j connection is healthy.
func (c *Client) Ping(ctx context.Context) error {
	return c.VerifyConnectivity(ctx)
}

// MergeNode creates or updates a node in Neo4j (without transaction).
// This is a convenience method that creates a single-operation transaction.
func (c *Client) MergeNode(ctx context.Context, node *graph.Node) error {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	defer session.Close(ctx)

	tx, err := session.BeginTransaction(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Close(ctx)

	if err := c.mergeNodeInTx(ctx, tx, *node); err != nil {
		tx.Rollback(ctx)
		return err
	}

	return tx.Commit(ctx)
}

// MergeRelationship creates or updates a relationship in Neo4j (without transaction).
// This is a convenience method that creates a single-operation transaction.
func (c *Client) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	defer session.Close(ctx)

	tx, err := session.BeginTransaction(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Close(ctx)

	if err := c.mergeRelationshipInTx(ctx, tx, rel); err != nil {
		tx.Rollback(ctx)
		return err
	}

	return tx.Commit(ctx)
}

// BatchMergeNodesAndRelationships merges nodes and relationships in batches.
// For Neo4j, we can use larger batches since it doesn't have the same transaction size limits as Neptune.
func (c *Client) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	// Start a transaction for all operations
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	defer session.Close(ctx)

	tx, err := session.BeginTransaction(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Close(ctx)

	// Merge all nodes
	for _, node := range nodes {
		if err := c.mergeNodeInTx(ctx, tx, *node); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to merge node: %w", err)
		}
	}

	// Merge all relationships
	for _, rel := range relationships {
		if err := c.mergeRelationshipInTx(ctx, tx, rel); err != nil {
			tx.Rollback(ctx)
			return fmt.Errorf("failed to merge relationship: %w", err)
		}
	}

	return tx.Commit(ctx)
}

// RetryDeferredRelationships is a no-op for Neo4j since it doesn't have the same
// constraint issues as Neptune with missing vertices.
func (c *Client) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

// BeginTx starts a new transaction that implements the graph.Transaction interface.
func (c *Client) BeginTx(ctx context.Context) (graph.Transaction, error) {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	tx, err := session.BeginTransaction(ctx)
	if err != nil {
		session.Close(ctx)
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	return &neo4jTransaction{
		tx:      tx,
		session: session,
		client:  c,
	}, nil
}

// mergeNodeInTx merges a node within an existing transaction.
func (c *Client) mergeNodeInTx(ctx context.Context, tx neo4j.ExplicitTransaction, node graph.Node) error {
	query := `
	MERGE (n:%s {uid: $uid})
	SET n += $props
	`
	query = fmt.Sprintf(query, node.Label)

	params := map[string]interface{}{
		"uid":   node.ID,
		"props": node.Properties,
	}

	_, err := tx.Run(ctx, query, params)
	return err
}

// mergeRelationshipInTx merges a relationship within an existing transaction.
func (c *Client) mergeRelationshipInTx(ctx context.Context, tx neo4j.ExplicitTransaction, rel graph.Relationship) error {
	query := `
	MATCH (source {uid: $sourceId})
	MATCH (target {uid: $targetId})
	MERGE (source)-[:%s]->(target)
	`
	query = fmt.Sprintf(query, rel.Type)

	params := map[string]interface{}{
		"sourceId": rel.SourceID,
		"targetId": rel.TargetID,
	}

	_, err := tx.Run(ctx, query, params)
	return err
}

// Commit commits the Neo4j transaction.
func (t *neo4jTransaction) Commit(ctx context.Context) error {
	defer t.session.Close(ctx)
	return t.tx.Commit(ctx)
}

// Rollback rolls back the Neo4j transaction.
func (t *neo4jTransaction) Rollback(ctx context.Context) error {
	defer t.session.Close(ctx)
	return t.tx.Rollback(ctx)
}

// Close closes the Neo4j transaction.
func (t *neo4jTransaction) Close(ctx context.Context) error {
	defer t.session.Close(ctx)
	return t.tx.Close(ctx)
}

// MergeNode creates or updates a node within the transaction.
func (t *neo4jTransaction) MergeNode(ctx context.Context, node *graph.Node) error {
	return t.client.mergeNodeInTx(ctx, t.tx, *node)
}

// MergeRelationship creates or updates a relationship within the transaction.
func (t *neo4jTransaction) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	return t.client.mergeRelationshipInTx(ctx, t.tx, rel)
}
