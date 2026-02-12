package neptune

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"
	"strings"
)

// BatchConfig holds configuration for batch operations.
type BatchConfig struct {
	// MaxVerticesPerBatch is the maximum number of vertices to merge in a single batch.
	// Neptune recommendation: ~40 vertices per batch (200 records / 5 properties per vertex).
	MaxVerticesPerBatch int

	// MaxEdgesPerBatch is the maximum number of edges to create in a single batch.
	// Neptune recommendation: ~50 edges per batch.
	MaxEdgesPerBatch int
}

// DefaultBatchConfig returns the default batch configuration.
func DefaultBatchConfig() *BatchConfig {
	return &BatchConfig{
		MaxVerticesPerBatch: 40,
		MaxEdgesPerBatch:    50,
	}
}

// MergeNodesBatch merges multiple nodes in batches for better performance.
// This method automatically splits the nodes into batches based on the configured batch size.
// Each batch is executed as a single atomic operation.
func (c *Client) MergeNodesBatch(ctx context.Context, nodes []*graph.Node) error {
	if len(nodes) == 0 {
		return nil
	}

	batchSize := c.config.BatchConfig.MaxVerticesPerBatch
	if batchSize <= 0 {
		batchSize = 40 // Default batch size
	}

	// Process nodes in batches
	for i := 0; i < len(nodes); i += batchSize {
		end := i + batchSize
		if end > len(nodes) {
			end = len(nodes)
		}
		batch := nodes[i:end]

		// Execute batch with retry
		batchNum := (i / batchSize) + 1
		totalBatches := (len(nodes) + batchSize - 1) / batchSize

		err := c.executeWithRetryContext(ctx, "batch-merge-nodes", func() error {
			return c.executeMergeNodesBatch(ctx, batch)
		}, map[string]interface{}{
			"batch_number":  batchNum,
			"total_batches": totalBatches,
			"batch_size":    len(batch),
			"total_nodes":   len(nodes),
		})

		if err != nil {
			return fmt.Errorf("failed to merge nodes batch %d/%d: %w", batchNum, totalBatches, err)
		}
	}

	return nil
}

// executeMergeNodesBatch executes a single batch of node merges.
func (c *Client) executeMergeNodesBatch(ctx context.Context, nodes []*graph.Node) error {
	if len(nodes) == 0 {
		return nil
	}

	// Build batch query
	query := c.buildBatchMergeNodesQuery(nodes)

	// Get connection from pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	// Execute batch query
	_, err = conn.Execute(ctx, query)
	if err != nil {
		return fmt.Errorf("batch merge nodes query failed: %w", err)
	}

	return nil
}

// buildBatchMergeNodesQuery builds a Gremlin query to merge multiple nodes in a single operation.
// The query chains multiple mergeV operations together for atomic execution.
func (c *Client) buildBatchMergeNodesQuery(nodes []*graph.Node) string {
	if len(nodes) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString("g")

	for _, node := range nodes {
		// Build the merge identifier
		mergeID := fmt.Sprintf("[(T.id): '%s']", escapeString(node.ID))

		// Build onCreate properties
		onCreateProps := c.buildPropertiesMap(node, true)

		// Build onMatch properties
		onMatchProps := c.buildPropertiesMap(node, false)

		// Append mergeV operation
		builder.WriteString(fmt.Sprintf(
			".mergeV(%s).option(onCreate, %s).option(onMatch, %s)",
			mergeID,
			onCreateProps,
			onMatchProps,
		))
	}

	// Add iterate() to consume the results and ensure all operations execute
	builder.WriteString(".iterate()")

	return builder.String()
}

// MergeRelationshipsBatch merges multiple relationships in batches for better performance.
// This method automatically splits the relationships into batches based on the configured batch size.
// Each batch is executed as a single atomic operation.
func (c *Client) MergeRelationshipsBatch(ctx context.Context, relationships []graph.Relationship) error {
	if len(relationships) == 0 {
		return nil
	}

	batchSize := c.config.BatchConfig.MaxEdgesPerBatch
	if batchSize <= 0 {
		batchSize = 50 // Default batch size
	}

	// Process relationships in batches
	for i := 0; i < len(relationships); i += batchSize {
		end := i + batchSize
		if end > len(relationships) {
			end = len(relationships)
		}
		batch := relationships[i:end]

		// Execute batch with retry
		batchNum := (i / batchSize) + 1
		totalBatches := (len(relationships) + batchSize - 1) / batchSize

		err := c.executeWithRetryContext(ctx, "batch-merge-relationships", func() error {
			return c.executeMergeRelationshipsBatch(ctx, batch)
		}, map[string]interface{}{
			"batch_number":        batchNum,
			"total_batches":       totalBatches,
			"batch_size":          len(batch),
			"total_relationships": len(relationships),
		})

		if err != nil {
			return fmt.Errorf("failed to merge relationships batch %d/%d: %w", batchNum, totalBatches, err)
		}
	}

	return nil
}

// executeMergeRelationshipsBatch executes a single batch of relationship merges.
func (c *Client) executeMergeRelationshipsBatch(ctx context.Context, relationships []graph.Relationship) error {
	if len(relationships) == 0 {
		return nil
	}

	// Build batch query
	query := c.buildBatchMergeRelationshipsQuery(relationships)

	// Get connection from pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	// Execute batch query
	_, err = conn.Execute(ctx, query)
	if err != nil {
		return fmt.Errorf("batch merge relationships query failed: %w", err)
	}

	return nil
}

// buildBatchMergeRelationshipsQuery builds a Gremlin query to merge multiple relationships in a single operation.
// The query chains multiple mergeE operations together for atomic execution.
func (c *Client) buildBatchMergeRelationshipsQuery(relationships []graph.Relationship) string {
	if len(relationships) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString("g")

	for _, rel := range relationships {
		// Build the merge identifier
		mergeID := fmt.Sprintf(
			"[(Direction.OUT): '%s', (Direction.IN): '%s', (T.label): '%s']",
			escapeString(rel.SourceID),
			escapeString(rel.TargetID),
			escapeString(rel.Type),
		)

		// Append mergeE operation
		builder.WriteString(fmt.Sprintf(
			".mergeE(%s).option(onCreate, [:]).option(onMatch, [:])",
			mergeID,
		))
	}

	// Add iterate() to consume the results and ensure all operations execute
	builder.WriteString(".iterate()")

	return builder.String()
}

// BatchMergeNodesAndRelationships merges nodes and their relationships in optimized batches.
// This is useful for initial sync or bulk operations where you have both nodes and relationships.
// Nodes are merged first, then relationships, all in batches.
func (c *Client) BatchMergeNodesAndRelationships(
	ctx context.Context,
	nodes []*graph.Node,
	relationships []graph.Relationship,
) error {
	// First, merge all nodes in batches
	if err := c.MergeNodesBatch(ctx, nodes); err != nil {
		return fmt.Errorf("failed to merge nodes: %w", err)
	}

	// Then, merge all relationships in batches
	if err := c.MergeRelationshipsBatch(ctx, relationships); err != nil {
		return fmt.Errorf("failed to merge relationships: %w", err)
	}

	return nil
}
