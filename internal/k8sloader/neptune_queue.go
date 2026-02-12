package k8sloader

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"kube-kg/internal/graph"
)

// NeptuneUpdateQueue buffers graph operations when Neptune is unavailable
// and retries them with exponential backoff.
//
// This is an in-memory queue implementation for the MVP. Updates are lost
// on pod restart. For production, consider persistent queue storage.
//
// Validates: Requirements 9.6
type NeptuneUpdateQueue struct {
	graphClient graph.GraphClient
	queue       chan queuedOperation
	maxSize     int
	mu          sync.RWMutex
	stopped     bool
	wg          sync.WaitGroup

	// Retry configuration
	retryConfig RetryConfig

	// Metrics
	droppedOps   int64
	queuedOps    int64
	processedOps int64
}

// queuedOperation represents a graph operation to be retried
type queuedOperation struct {
	opType       operationType
	node         *graph.Node
	relationship *graph.Relationship
	uid          string
	attempts     int
	enqueuedAt   time.Time
}

// operationType identifies the type of graph operation
type operationType int

const (
	opMergeNode operationType = iota
	opMergeRelationship
	opDeleteNode
)

// NewNeptuneUpdateQueue creates a new update queue with the specified configuration.
//
// Parameters:
//   - graphClient: The Neptune graph client
//   - maxSize: Maximum queue size (default: 1000)
//   - retryConfig: Retry configuration (use DefaultRetryConfig() for defaults)
//
// Returns:
//   - *NeptuneUpdateQueue: The initialized queue
func NewNeptuneUpdateQueue(graphClient graph.GraphClient, maxSize int, retryConfig RetryConfig) *NeptuneUpdateQueue {
	if maxSize <= 0 {
		maxSize = 1000
	}

	q := &NeptuneUpdateQueue{
		graphClient: graphClient,
		queue:       make(chan queuedOperation, maxSize),
		maxSize:     maxSize,
		retryConfig: retryConfig,
	}

	return q
}

// Start begins processing queued operations in the background.
// This should be called once during initialization.
func (q *NeptuneUpdateQueue) Start(ctx context.Context) {
	q.mu.Lock()
	if q.stopped {
		q.mu.Unlock()
		return
	}
	q.mu.Unlock()

	q.wg.Add(1)
	go q.processQueue(ctx)

	slog.Info("Neptune update queue started",
		"maxSize", q.maxSize,
		"maxAttempts", q.retryConfig.MaxAttempts)
}

// Stop gracefully stops the queue processor and waits for pending operations.
func (q *NeptuneUpdateQueue) Stop() {
	q.mu.Lock()
	if q.stopped {
		q.mu.Unlock()
		return
	}
	q.stopped = true
	q.mu.Unlock()

	close(q.queue)
	q.wg.Wait()

	slog.Info("Neptune update queue stopped",
		"queued", q.queuedOps,
		"processed", q.processedOps,
		"dropped", q.droppedOps)
}

// QueueMergeNode queues a node merge operation.
// If the queue is full, the oldest operation is dropped.
//
// Parameters:
//   - ctx: Context for the operation
//   - node: The node to merge
//
// Returns:
//   - error: Error if the queue is stopped
func (q *NeptuneUpdateQueue) QueueMergeNode(ctx context.Context, node *graph.Node) error {
	return q.enqueue(queuedOperation{
		opType:     opMergeNode,
		node:       node,
		enqueuedAt: time.Now(),
	})
}

// QueueMergeRelationship queues a relationship merge operation.
// If the queue is full, the oldest operation is dropped.
//
// Parameters:
//   - ctx: Context for the operation
//   - rel: The relationship to merge
//
// Returns:
//   - error: Error if the queue is stopped
func (q *NeptuneUpdateQueue) QueueMergeRelationship(ctx context.Context, rel graph.Relationship) error {
	return q.enqueue(queuedOperation{
		opType:       opMergeRelationship,
		relationship: &rel,
		enqueuedAt:   time.Now(),
	})
}

// QueueDeleteNode queues a node deletion operation.
// If the queue is full, the oldest operation is dropped.
//
// Parameters:
//   - ctx: Context for the operation
//   - uid: The UID of the node to delete
//
// Returns:
//   - error: Error if the queue is stopped
func (q *NeptuneUpdateQueue) QueueDeleteNode(ctx context.Context, uid string) error {
	return q.enqueue(queuedOperation{
		opType:     opDeleteNode,
		uid:        uid,
		enqueuedAt: time.Now(),
	})
}

// enqueue adds an operation to the queue, dropping the oldest if full
func (q *NeptuneUpdateQueue) enqueue(op queuedOperation) error {
	q.mu.RLock()
	if q.stopped {
		q.mu.RUnlock()
		return fmt.Errorf("queue is stopped")
	}
	q.mu.RUnlock()

	select {
	case q.queue <- op:
		q.mu.Lock()
		q.queuedOps++
		q.mu.Unlock()
		slog.Debug("operation queued",
			"type", q.opTypeName(op.opType),
			"queueSize", len(q.queue))
		return nil
	default:
		// Queue is full, drop oldest operation
		select {
		case <-q.queue:
			q.mu.Lock()
			q.droppedOps++
			q.mu.Unlock()
			slog.Warn("queue full, dropped oldest operation",
				"droppedTotal", q.droppedOps)
		default:
		}

		// Try to enqueue again
		select {
		case q.queue <- op:
			q.mu.Lock()
			q.queuedOps++
			q.mu.Unlock()
			return nil
		default:
			return fmt.Errorf("failed to enqueue operation")
		}
	}
}

// processQueue continuously processes queued operations
func (q *NeptuneUpdateQueue) processQueue(ctx context.Context) {
	defer q.wg.Done()

	for {
		select {
		case <-ctx.Done():
			slog.Info("queue processor stopping due to context cancellation")
			return
		case op, ok := <-q.queue:
			if !ok {
				// Queue closed
				return
			}

			q.processOperation(ctx, op)
		}
	}
}

// processOperation attempts to execute a queued operation with retry logic
func (q *NeptuneUpdateQueue) processOperation(ctx context.Context, op queuedOperation) {
	op.attempts++

	// Calculate backoff delay
	var backoff time.Duration
	if op.attempts > 1 {
		backoff = q.calculateBackoff(op.attempts)
		slog.Debug("retrying operation after backoff",
			"type", q.opTypeName(op.opType),
			"attempt", op.attempts,
			"backoff", backoff)
		time.Sleep(backoff)
	}

	// Execute the operation
	err := q.executeOperation(ctx, op)

	if err == nil {
		// Success
		q.mu.Lock()
		q.processedOps++
		q.mu.Unlock()

		queueTime := time.Since(op.enqueuedAt)
		slog.Debug("operation processed successfully",
			"type", q.opTypeName(op.opType),
			"attempts", op.attempts,
			"queueTime", queueTime)
		return
	}

	// Check if error is transient
	if !isTransientError(err) {
		// Permanent error, don't retry
		slog.Error("permanent error processing operation, dropping",
			"type", q.opTypeName(op.opType),
			"attempts", op.attempts,
			"error", err)
		q.mu.Lock()
		q.droppedOps++
		q.mu.Unlock()
		return
	}

	// Check if we've exceeded max attempts
	if op.attempts >= q.retryConfig.MaxAttempts {
		slog.Error("max retry attempts exceeded, dropping operation",
			"type", q.opTypeName(op.opType),
			"attempts", op.attempts,
			"error", err)
		q.mu.Lock()
		q.droppedOps++
		q.mu.Unlock()
		return
	}

	// Re-queue for retry
	slog.Warn("operation failed, re-queuing",
		"type", q.opTypeName(op.opType),
		"attempts", op.attempts,
		"error", err)

	if err := q.enqueue(op); err != nil {
		slog.Error("failed to re-queue operation",
			"type", q.opTypeName(op.opType),
			"error", err)
		q.mu.Lock()
		q.droppedOps++
		q.mu.Unlock()
	}
}

// executeOperation executes a single graph operation
func (q *NeptuneUpdateQueue) executeOperation(ctx context.Context, op queuedOperation) error {
	switch op.opType {
	case opMergeNode:
		return q.graphClient.MergeNode(ctx, op.node)
	case opMergeRelationship:
		return q.graphClient.MergeRelationship(ctx, *op.relationship)
	case opDeleteNode:
		return q.graphClient.DeleteNode(ctx, op.uid)
	default:
		return fmt.Errorf("unknown operation type: %d", op.opType)
	}
}

// calculateBackoff calculates exponential backoff delay
func (q *NeptuneUpdateQueue) calculateBackoff(attempt int) time.Duration {
	backoff := float64(q.retryConfig.InitialBackoff)
	for i := 1; i < attempt; i++ {
		backoff *= q.retryConfig.Multiplier
	}

	duration := time.Duration(backoff)
	if duration > q.retryConfig.MaxBackoff {
		duration = q.retryConfig.MaxBackoff
	}

	return duration
}

// opTypeName returns a human-readable name for an operation type
func (q *NeptuneUpdateQueue) opTypeName(opType operationType) string {
	switch opType {
	case opMergeNode:
		return "MergeNode"
	case opMergeRelationship:
		return "MergeRelationship"
	case opDeleteNode:
		return "DeleteNode"
	default:
		return "Unknown"
	}
}

// GetMetrics returns current queue metrics
func (q *NeptuneUpdateQueue) GetMetrics() QueueMetrics {
	q.mu.RLock()
	defer q.mu.RUnlock()

	return QueueMetrics{
		QueueSize:    len(q.queue),
		MaxSize:      q.maxSize,
		QueuedOps:    q.queuedOps,
		ProcessedOps: q.processedOps,
		DroppedOps:   q.droppedOps,
	}
}

// QueueMetrics contains queue statistics
type QueueMetrics struct {
	QueueSize    int
	MaxSize      int
	QueuedOps    int64
	ProcessedOps int64
	DroppedOps   int64
}
