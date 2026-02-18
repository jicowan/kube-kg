package neptune

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

// Ensure Client implements graph.GraphClient interface
var _ graph.GraphClient = (*Client)(nil)

// DeferredRelationship represents a relationship that couldn't be created due to missing vertices.
type DeferredRelationship struct {
	Relationship graph.Relationship
	Attempts     int
}

// Client is the Neptune graph database client.
type Client struct {
	config                *Config
	pool                  *ConnectionPool
	logger                *log.Logger
	deferredRelationships []DeferredRelationship
	deferredMutex         sync.Mutex
}

// NewClient creates a new Neptune client.
func NewClient(ctx context.Context, cfg *Config) (*Client, error) {
	if cfg == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Create connection pool with full configuration
	pool, err := NewConnectionPoolWithConfig(ConnectionPoolConfig{
		Endpoint:      cfg.Endpoint,
		Port:          cfg.Port,
		Region:        cfg.Region,
		EnableIAMAuth: cfg.EnableIAMAuth,
		MaxSize:       cfg.MaxConnections,
		Timeout:       cfg.ConnectionTimeout,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	client := &Client{
		config: cfg,
		pool:   pool,
		logger: log.Default(),
	}

	// Verify connectivity
	if err := client.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to verify Neptune connectivity: %w", err)
	}

	return client, nil
}

// Connect establishes connection to Neptune (called automatically by NewClient).
func (c *Client) Connect(ctx context.Context) error {
	// Connection is established through the pool
	// This method is here for interface compatibility
	return c.Ping(ctx)
}

// Close closes the Neptune client and all connections.
func (c *Client) Close(ctx context.Context) error {
	if c.pool != nil {
		return c.pool.Close()
	}
	return nil
}

// Ping checks if the Neptune connection is healthy.
func (c *Client) Ping(ctx context.Context) error {
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	// Execute simple query to verify connectivity
	query := "g.V().limit(1)"
	_, err = conn.Execute(ctx, query)
	if err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	return nil
}

// executeWithRetry executes an operation with retry logic.
func (c *Client) executeWithRetry(ctx context.Context, operation func() error) error {
	return c.executeWithRetryContext(ctx, "operation", operation, nil)
}

// executeWithRetryContext executes an operation with retry logic and additional context.
func (c *Client) executeWithRetryContext(
	ctx context.Context,
	operationName string,
	operation func() error,
	opContext map[string]interface{},
) error {
	var lastErr error
	backoff := c.config.RetryBackoff
	maxBackoff := 30 * time.Second

	for attempt := 0; attempt <= c.config.RetryAttempts; attempt++ {
		// Record start time
		startTime := time.Now()

		// Execute operation
		err := operation()
		duration := time.Since(startTime)

		if err == nil {
			// Success - log if this was a retry
			if attempt > 0 {
				c.logger.Printf("Operation %s succeeded after %d attempts (duration: %v)",
					operationName, attempt+1, duration)
			}
			return nil
		}

		// Wrap error with context
		opErr := NewOperationError(operationName, attempt, duration, err, opContext)
		lastErr = opErr

		// Check if context is canceled
		if ctx.Err() != nil {
			c.logger.Printf("Operation %s canceled: %v", operationName, ctx.Err())
			return fmt.Errorf("%s: %w", operationName, ctx.Err())
		}

		// Categorize error
		category := categorizeError(err)

		// Don't retry permanent errors
		if category == ErrorCategoryPermanent {
			c.logger.Printf("Operation %s failed with permanent error: %v", operationName, opErr)
			return opErr
		}

		// Last attempt - return error
		if attempt == c.config.RetryAttempts {
			c.logger.Printf("Operation %s failed after %d attempts: %v",
				operationName, attempt+1, opErr)
			break
		}

		// Log retry with full context
		c.logger.Printf("Operation %s failed (attempt %d/%d, category: %s, duration: %v): %v. Retrying in %v...",
			operationName, attempt+1, c.config.RetryAttempts+1, category, duration, err, backoff)

		// Calculate backoff based on error category
		if category == ErrorCategoryThrottle {
			// More aggressive backoff for throttling
			backoff = backoff * 3
		} else {
			// Standard exponential backoff for transient errors
			backoff = backoff * 2
		}

		// Cap backoff at maximum
		if backoff > maxBackoff {
			backoff = maxBackoff
		}

		// Wait before retry
		select {
		case <-ctx.Done():
			return fmt.Errorf("%s: %w", operationName, ctx.Err())
		case <-time.After(backoff):
			// Continue to next attempt
		}
	}

	return fmt.Errorf("%s: %w: %v", operationName, ErrMaxRetriesExceeded, lastErr)
}

// ensureConnection ensures the connection is healthy, reconnecting if necessary.
func (c *Client) ensureConnection(ctx context.Context) error {
	// Check if connection is healthy
	if err := c.Ping(ctx); err == nil {
		return nil
	}

	// Connection unhealthy - attempt recovery
	c.logger.Println("Connection unhealthy, attempting recovery...")

	// Reconnect with retry
	return c.executeWithRetryContext(ctx, "connection-recovery", func() error {
		// Try to get a fresh connection from the pool
		conn, err := c.pool.Get(ctx)
		if err != nil {
			return fmt.Errorf("failed to get connection during recovery: %w", err)
		}
		defer c.pool.Put(conn)

		// Verify the connection works
		query := "g.V().limit(1)"
		_, err = conn.Execute(ctx, query)
		if err != nil {
			return fmt.Errorf("connection verification failed: %w", err)
		}

		c.logger.Println("Connection recovery successful")
		return nil
	}, map[string]interface{}{
		"pool_size": c.pool.Size(),
	})
}

// executeQuery executes a Gremlin query with connection recovery.
func (c *Client) executeQuery(ctx context.Context, query string) (interface{}, error) {
	return c.executeQueryWithContext(ctx, query, nil)
}

// executeQueryWithContext executes a Gremlin query with connection recovery and additional context.
func (c *Client) executeQueryWithContext(
	ctx context.Context,
	query string,
	opContext map[string]interface{},
) (interface{}, error) {
	// Ensure connection is healthy
	if err := c.ensureConnection(ctx); err != nil {
		return nil, fmt.Errorf("connection recovery failed: %w", err)
	}

	// Get connection from pool
	conn, err := c.pool.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	defer c.pool.Put(conn)

	// Add query to context for logging
	if opContext == nil {
		opContext = make(map[string]interface{})
	}
	opContext["query"] = query
	opContext["query_length"] = len(query)

	// Execute query with retry
	var result interface{}
	err = c.executeWithRetryContext(ctx, "query-execution", func() error {
		var execErr error
		result, execErr = conn.Execute(ctx, query)
		return execErr
	}, opContext)

	if err != nil {
		return nil, fmt.Errorf("query execution failed: %w", err)
	}

	return result, nil
}

// GetConnectionPoolSize returns the current size of the connection pool.
func (c *Client) GetConnectionPoolSize() int {
	if c.pool == nil {
		return 0
	}
	return c.pool.Size()
}

// GetConfig returns the client configuration.
func (c *Client) GetConfig() *Config {
	return c.config
}

// MergeNode creates or updates a vertex in Neptune using the mergeV pattern.
// This implements the GraphClient interface for Neptune.
func (c *Client) MergeNode(ctx context.Context, node *graph.Node) error {
	if node == nil {
		return fmt.Errorf("node cannot be nil")
	}

	// Build the Gremlin query using mergeV pattern
	query := c.buildMergeNodeQuery(node)

	// Execute query with retry and context
	_, err := c.executeQueryWithContext(ctx, query, map[string]interface{}{
		"operation":  "MergeNode",
		"node_id":    node.ID,
		"node_label": node.Label,
	})
	if err != nil {
		return fmt.Errorf("failed to merge node %s: %w", node.ID, err)
	}

	return nil
}

// buildMergeNodeQuery builds a Gremlin mergeV query for a node.
func (c *Client) buildMergeNodeQuery(node *graph.Node) string {
	// Build the merge identifier (using UID as the unique identifier)
	mergeID := fmt.Sprintf("[(T.id): '%s']", escapeString(node.ID))

	// Build onCreate properties (all properties including label)
	onCreateProps := c.buildPropertiesMap(node, true)

	// Build onMatch properties (all properties except label)
	onMatchProps := c.buildPropertiesMap(node, false)

	// Construct the mergeV query
	query := fmt.Sprintf(
		"g.mergeV(%s).option(onCreate, %s).option(onMatch, %s)",
		mergeID,
		onCreateProps,
		onMatchProps,
	)

	return query
}

// buildPropertiesMap builds a Gremlin map of properties for a node.
// If includeLabel is true, includes the T.label property.
func (c *Client) buildPropertiesMap(node *graph.Node, includeLabel bool) string {
	props := make([]string, 0)

	// Add label if requested (only for onCreate)
	if includeLabel {
		props = append(props, fmt.Sprintf("(T.label): '%s'", escapeString(node.Label)))
	}

	// Add uid property (always included)
	props = append(props, fmt.Sprintf("'uid': '%s'", escapeString(node.ID)))

	// Add kind property
	props = append(props, fmt.Sprintf("'kind': '%s'", escapeString(node.Label)))

	// Add all other properties in sorted order for deterministic output
	keys := make([]string, 0, len(node.Properties))
	for key := range node.Properties {
		if key != "uid" { // Skip uid as we already added it
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		value := node.Properties[key]
		// Convert value to Gremlin-compatible format
		gremlinValue := c.toGremlinValue(value)
		props = append(props, fmt.Sprintf("'%s': %s", escapeString(key), gremlinValue))
	}

	// Return as Gremlin map
	return "[" + joinStrings(props, ", ") + "]"
}

// toGremlinValue converts a Go value to a Gremlin-compatible string representation.
func (c *Client) toGremlinValue(value interface{}) string {
	if value == nil {
		return "null"
	}

	switch v := value.(type) {
	case string:
		return fmt.Sprintf("'%s'", escapeString(v))
	case int, int8, int16, int32, int64:
		return fmt.Sprintf("%d", v)
	case uint, uint8, uint16, uint32, uint64:
		return fmt.Sprintf("%d", v)
	case float32, float64:
		return fmt.Sprintf("%f", v)
	case bool:
		return fmt.Sprintf("%t", v)
	default:
		// For complex types, convert to string
		return fmt.Sprintf("'%s'", escapeString(fmt.Sprintf("%v", v)))
	}
}

// escapeString escapes special characters in strings for Gremlin queries.
func escapeString(s string) string {
	// Escape special characters for Gremlin string literals
	var builder strings.Builder
	builder.Grow(len(s) + 10) // Pre-allocate with buffer for escaped characters

	for _, ch := range s {
		switch ch {
		case '\'':
			builder.WriteString("\\'")
		case '\\':
			builder.WriteString("\\\\")
		case '\n':
			builder.WriteString("\\n")
		case '\r':
			builder.WriteString("\\r")
		case '\t':
			builder.WriteString("\\t")
		default:
			builder.WriteRune(ch)
		}
	}
	return builder.String()
}

// DeleteNode deletes a vertex from Neptune by its UID.
// This implements the GraphClient interface for Neptune.
// Neptune automatically removes all connected edges when a vertex is deleted.
// This operation is idempotent - deleting a non-existent vertex does not cause an error.
func (c *Client) DeleteNode(ctx context.Context, uid string) error {
	if uid == "" {
		return fmt.Errorf("uid cannot be empty")
	}

	// Build the Gremlin query for vertex deletion
	query := c.buildDeleteNodeQuery(uid)

	// Execute query with retry and context
	_, err := c.executeQueryWithContext(ctx, query, map[string]interface{}{
		"operation": "DeleteNode",
		"node_uid":  uid,
	})
	if err != nil {
		return fmt.Errorf("failed to delete node %s: %w", uid, err)
	}

	return nil
}

// buildDeleteNodeQuery builds a Gremlin query to delete a vertex by UID.
// The query is idempotent - it won't fail if the vertex doesn't exist.
func (c *Client) buildDeleteNodeQuery(uid string) string {
	// Use fold() to make the operation idempotent
	// If vertex exists, it will be dropped
	// If vertex doesn't exist, fold() returns empty and coalesce does nothing
	query := fmt.Sprintf(
		"g.V('%s').fold().coalesce(unfold().drop(), constant(null))",
		escapeString(uid),
	)
	return query
}

// joinStrings joins a slice of strings with a separator.
func joinStrings(strs []string, sep string) string {
	if len(strs) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString(strs[0])
	for i := 1; i < len(strs); i++ {
		builder.WriteString(sep)
		builder.WriteString(strs[i])
	}

	return builder.String()
}

// MergeRelationship creates or updates an edge in Neptune using the mergeE pattern.
// This implements the GraphClient interface for Neptune.
// The operation is idempotent - creating the same edge multiple times has no effect.
func (c *Client) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	if rel.SourceID == "" {
		return fmt.Errorf("relationship source ID cannot be empty")
	}
	if rel.TargetID == "" {
		return fmt.Errorf("relationship target ID cannot be empty")
	}
	if rel.Type == "" {
		return fmt.Errorf("relationship type cannot be empty")
	}

	// Build the Gremlin query using mergeE pattern
	query := c.buildMergeRelationshipQuery(rel)

	// Execute query with retry and context
	_, err := c.executeQueryWithContext(ctx, query, map[string]interface{}{
		"operation":         "MergeRelationship",
		"source_id":         rel.SourceID,
		"target_id":         rel.TargetID,
		"relationship_type": rel.Type,
	})
	if err != nil {
		return fmt.Errorf("failed to merge relationship %s->%s (%s): %w",
			rel.SourceID, rel.TargetID, rel.Type, err)
	}

	return nil
}

// buildMergeRelationshipQuery builds a Gremlin query for a relationship.
// Uses a conditional pattern that only creates the edge if both source and target vertices exist.
// This prevents ConstraintViolationException when vertices from other resource types haven't been synced yet.
func (c *Client) buildMergeRelationshipQuery(rel graph.Relationship) string {
	// Use a pattern that:
	// 1. Finds the source vertex
	// 2. Finds the target vertex
	// 3. Only creates the edge if both exist
	// The coalesce checks if edge already exists, if not creates it
	return fmt.Sprintf(
		"g.V('%s').as('s').V('%s').coalesce(__.inE('%s').where(outV().hasId('%s')), __.addE('%s').from('s'))",
		escapeString(rel.SourceID),
		escapeString(rel.TargetID),
		escapeString(rel.Type),
		escapeString(rel.SourceID),
		escapeString(rel.Type),
	)
}
