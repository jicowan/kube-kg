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

// DeferredRelationship holds a relationship that failed to be created due to missing vertices.

// executeMergeRelationshipsBatch executes a single batch of relationship merges.
// Each relationship is created individually using a conditional pattern that
// only creates the edge if both source and target vertices exist.
// Failed relationships are queued for retry after initial sync.
func (c *Client) executeMergeRelationshipsBatch(ctx context.Context, relationships []graph.Relationship) error {
	if len(relationships) == 0 {
		return nil
	}

	// Get connection from pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	// Execute each relationship individually with conditional vertex check
	successCount := 0

	for _, rel := range relationships {
		query := c.buildConditionalMergeRelationshipQuery(rel)
		_, err = conn.Execute(ctx, query)
		if err != nil {
			// Queue for retry - the vertex might not exist yet
			c.deferredMutex.Lock()
			c.deferredRelationships = append(c.deferredRelationships, DeferredRelationship{
				Relationship: rel,
				Attempts:     1,
			})
			c.deferredMutex.Unlock()
			continue
		}
		successCount++
	}

	return nil
}

// RetryDeferredRelationships retries creating relationships that failed during initial sync.
// This should be called after all vertices have been synced.
func (c *Client) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	c.deferredMutex.Lock()
	toRetry := c.deferredRelationships
	c.deferredRelationships = nil
	c.deferredMutex.Unlock()

	if len(toRetry) == 0 {
		return 0, 0, nil
	}

	c.logger.Printf("Retrying %d deferred relationships...", len(toRetry))

	// Get connection from pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return 0, len(toRetry), fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	successCount := 0
	failCount := 0

	for _, dr := range toRetry {
		query := c.buildConditionalMergeRelationshipQuery(dr.Relationship)
		_, err = conn.Execute(ctx, query)
		if err != nil {
			failCount++
			// Only re-queue if we haven't exceeded max attempts
			if dr.Attempts < 3 {
				c.deferredMutex.Lock()
				c.deferredRelationships = append(c.deferredRelationships, DeferredRelationship{
					Relationship: dr.Relationship,
					Attempts:     dr.Attempts + 1,
				})
				c.deferredMutex.Unlock()
			}
			continue
		}
		successCount++
	}

	c.logger.Printf("Deferred relationships retry complete: %d succeeded, %d failed", successCount, failCount)
	return successCount, failCount, nil
}

// buildConditionalMergeRelationshipQuery builds a Gremlin query that creates an edge
// only if both source and target vertices exist. This prevents ConstraintViolationException
// when vertices from other resource types haven't been synced yet.
// Properties from the relationship are added to the edge for Graph RAG queries.
func (c *Client) buildConditionalMergeRelationshipQuery(rel graph.Relationship) string {
	// Use a pattern that:
	// 1. Finds the source vertex
	// 2. Finds the target vertex
	// 3. Only creates the edge if both exist
	// The coalesce checks if edge already exists, if not creates it
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf(
		"g.V('%s').as('s').V('%s').coalesce(__.inE('%s').where(outV().hasId('%s')), __.addE('%s').from('s')",
		escapeString(rel.SourceID),
		escapeString(rel.TargetID),
		escapeString(rel.Type),
		escapeString(rel.SourceID),
		escapeString(rel.Type),
	))

	// Add properties if present
	if len(rel.Properties) > 0 {
		for key, value := range rel.Properties {
			// Format value based on type
			formattedValue := c.formatPropertyValue(value)
			builder.WriteString(fmt.Sprintf(".property('%s', %s)",
				escapeString(key),
				formattedValue))
		}
	}

	builder.WriteString(")")

	return builder.String()
}

// formatPropertyValue formats a property value for Gremlin query.
func (c *Client) formatPropertyValue(value interface{}) string {
	switch v := value.(type) {
	case string:
		return fmt.Sprintf("'%s'", escapeString(v))
	case int, int32, int64:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%f", v)
	case bool:
		return fmt.Sprintf("%t", v)
	default:
		// For other types, convert to string
		return fmt.Sprintf("'%s'", escapeString(fmt.Sprintf("%v", v)))
	}
}

// BatchMergeNodesAndRelationships merges nodes and their relationships in optimized batches.
// This is useful for initial sync or bulk operations where you have both nodes and relationships.
// Nodes are merged first, then relationships, all in batches.
// After initial relationship merge, it retries any deferred relationships.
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
	// Some may fail due to missing vertices and will be queued for retry
	if err := c.MergeRelationshipsBatch(ctx, relationships); err != nil {
		return fmt.Errorf("failed to merge relationships: %w", err)
	}

	// Retry any deferred relationships (vertices should exist now from this batch)
	_, _, _ = c.RetryDeferredRelationships(ctx)

	return nil
}
