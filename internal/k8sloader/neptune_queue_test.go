package k8sloader

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"kube-kg/internal/graph"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockGraphClientForQueue is a mock graph client for testing the queue
type mockGraphClientForQueue struct {
	mu              sync.Mutex
	mergeNodeCalls  int
	mergeRelCalls   int
	deleteNodeCalls int
	shouldFail      bool
	failureCount    int
	currentFailures int
	transientError  bool
	lastMergedNode  *graph.Node
	lastMergedRel   *graph.Relationship
	lastDeletedUID  string
}

func (m *mockGraphClientForQueue) Connect(ctx context.Context) error {
	return nil
}

func (m *mockGraphClientForQueue) Close(ctx context.Context) error {
	return nil
}

func (m *mockGraphClientForQueue) Ping(ctx context.Context) error {
	return nil
}

func (m *mockGraphClientForQueue) MergeNode(ctx context.Context, node *graph.Node) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.mergeNodeCalls++
	m.lastMergedNode = node

	if m.shouldFail {
		if m.failureCount > 0 && m.currentFailures < m.failureCount {
			m.currentFailures++
			if m.transientError {
				return errors.New("connection refused")
			}
			return errors.New("permanent error")
		}
	}

	return nil
}

func (m *mockGraphClientForQueue) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.mergeRelCalls++
	m.lastMergedRel = &rel

	if m.shouldFail {
		if m.failureCount > 0 && m.currentFailures < m.failureCount {
			m.currentFailures++
			if m.transientError {
				return errors.New("connection refused")
			}
			return errors.New("permanent error")
		}
	}

	return nil
}

func (m *mockGraphClientForQueue) DeleteNode(ctx context.Context, uid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.deleteNodeCalls++
	m.lastDeletedUID = uid

	if m.shouldFail {
		if m.failureCount > 0 && m.currentFailures < m.failureCount {
			m.currentFailures++
			if m.transientError {
				return errors.New("connection refused")
			}
			return errors.New("permanent error")
		}
	}

	return nil
}

func (m *mockGraphClientForQueue) BeginTx(ctx context.Context) (graph.Transaction, error) {
	return nil, errors.New("not implemented")
}

func (m *mockGraphClientForQueue) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	return nil
}

func (m *mockGraphClientForQueue) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

func TestNeptuneUpdateQueue_QueueAndProcess(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{}

	// Create queue with fast retry for testing
	retryConfig := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a node merge
	node := &graph.Node{
		ID:    "test-uid",
		Label: "Pod",
		Properties: map[string]interface{}{
			"name": "test-pod",
		},
	}

	err := queue.QueueMergeNode(ctx, node)
	require.NoError(t, err)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Verify the operation was processed
	mockClient.mu.Lock()
	assert.Equal(t, 1, mockClient.mergeNodeCalls)
	assert.Equal(t, "test-uid", mockClient.lastMergedNode.ID)
	mockClient.mu.Unlock()

	// Check metrics
	metrics := queue.GetMetrics()
	assert.Equal(t, int64(1), metrics.QueuedOps)
	assert.Equal(t, int64(1), metrics.ProcessedOps)
	assert.Equal(t, int64(0), metrics.DroppedOps)
}

func TestNeptuneUpdateQueue_RetryTransientError(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{
		shouldFail:     true,
		failureCount:   2, // Fail twice, then succeed
		transientError: true,
	}

	// Create queue with fast retry for testing
	retryConfig := RetryConfig{
		MaxAttempts:    5,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a node merge
	node := &graph.Node{
		ID:    "test-uid",
		Label: "Pod",
	}

	err := queue.QueueMergeNode(ctx, node)
	require.NoError(t, err)

	// Wait for retries and eventual success
	time.Sleep(500 * time.Millisecond)

	// Verify the operation was retried and eventually succeeded
	mockClient.mu.Lock()
	assert.GreaterOrEqual(t, mockClient.mergeNodeCalls, 3, "should have retried at least 3 times")
	mockClient.mu.Unlock()

	// Check metrics
	metrics := queue.GetMetrics()
	assert.Equal(t, int64(1), metrics.ProcessedOps, "should eventually process successfully")
}

func TestNeptuneUpdateQueue_DropPermanentError(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{
		shouldFail:     true,
		failureCount:   10, // Always fail
		transientError: false,
	}

	// Create queue with fast retry for testing
	retryConfig := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a node merge
	node := &graph.Node{
		ID:    "test-uid",
		Label: "Pod",
	}

	err := queue.QueueMergeNode(ctx, node)
	require.NoError(t, err)

	// Wait for processing
	time.Sleep(200 * time.Millisecond)

	// Verify the operation was attempted once and dropped (permanent error)
	mockClient.mu.Lock()
	assert.Equal(t, 1, mockClient.mergeNodeCalls, "should only attempt once for permanent error")
	mockClient.mu.Unlock()

	// Check metrics
	metrics := queue.GetMetrics()
	assert.Equal(t, int64(1), metrics.DroppedOps, "should drop permanent error")
}

func TestNeptuneUpdateQueue_MaxRetriesExceeded(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{
		shouldFail:     true,
		failureCount:   10, // Always fail
		transientError: true,
	}

	// Create queue with fast retry for testing
	retryConfig := RetryConfig{
		MaxAttempts:    3,
		InitialBackoff: 10 * time.Millisecond,
		MaxBackoff:     100 * time.Millisecond,
		Multiplier:     2.0,
	}

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a node merge
	node := &graph.Node{
		ID:    "test-uid",
		Label: "Pod",
	}

	err := queue.QueueMergeNode(ctx, node)
	require.NoError(t, err)

	// Wait for retries to exhaust
	time.Sleep(500 * time.Millisecond)

	// Verify the operation was retried max times and dropped
	mockClient.mu.Lock()
	assert.Equal(t, 3, mockClient.mergeNodeCalls, "should retry max attempts")
	mockClient.mu.Unlock()

	// Check metrics
	metrics := queue.GetMetrics()
	assert.Equal(t, int64(1), metrics.DroppedOps, "should drop after max retries")
}

func TestNeptuneUpdateQueue_QueueFull(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{
		shouldFail:     true,
		failureCount:   100, // Always fail to keep queue full
		transientError: true,
	}

	// Create small queue
	retryConfig := RetryConfig{
		MaxAttempts:    10,
		InitialBackoff: 1 * time.Second, // Long backoff to keep queue full
		MaxBackoff:     5 * time.Second,
		Multiplier:     2.0,
	}

	queue := NewNeptuneUpdateQueue(mockClient, 5, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue more operations than the queue can hold
	for i := 0; i < 10; i++ {
		node := &graph.Node{
			ID:    "test-uid-" + string(rune(i)),
			Label: "Pod",
		}
		_ = queue.QueueMergeNode(ctx, node)
	}

	// Wait a bit
	time.Sleep(100 * time.Millisecond)

	// Check metrics - some operations should be dropped
	metrics := queue.GetMetrics()
	assert.Greater(t, metrics.DroppedOps, int64(0), "should drop operations when queue is full")
}

func TestNeptuneUpdateQueue_QueueRelationship(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{}

	retryConfig := DefaultRetryConfig()
	retryConfig.InitialBackoff = 10 * time.Millisecond

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a relationship merge
	rel := graph.Relationship{
		SourceID: "source-uid",
		TargetID: "target-uid",
		Type:     "OWNS",
	}

	err := queue.QueueMergeRelationship(ctx, rel)
	require.NoError(t, err)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Verify the operation was processed
	mockClient.mu.Lock()
	assert.Equal(t, 1, mockClient.mergeRelCalls)
	assert.Equal(t, "source-uid", mockClient.lastMergedRel.SourceID)
	mockClient.mu.Unlock()
}

func TestNeptuneUpdateQueue_QueueDelete(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{}

	retryConfig := DefaultRetryConfig()
	retryConfig.InitialBackoff = 10 * time.Millisecond

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)
	defer queue.Stop()

	// Queue a node deletion
	err := queue.QueueDeleteNode(ctx, "test-uid")
	require.NoError(t, err)

	// Wait for processing
	time.Sleep(100 * time.Millisecond)

	// Verify the operation was processed
	mockClient.mu.Lock()
	assert.Equal(t, 1, mockClient.deleteNodeCalls)
	assert.Equal(t, "test-uid", mockClient.lastDeletedUID)
	mockClient.mu.Unlock()
}

func TestNeptuneUpdateQueue_StopGracefully(t *testing.T) {
	ctx := context.Background()
	mockClient := &mockGraphClientForQueue{}

	retryConfig := DefaultRetryConfig()
	retryConfig.InitialBackoff = 10 * time.Millisecond

	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)
	queue.Start(ctx)

	// Queue some operations
	for i := 0; i < 5; i++ {
		node := &graph.Node{
			ID:    "test-uid-" + string(rune(i)),
			Label: "Pod",
		}
		_ = queue.QueueMergeNode(ctx, node)
	}

	// Stop the queue
	queue.Stop()

	// Verify we can't queue after stop
	node := &graph.Node{
		ID:    "test-uid-after-stop",
		Label: "Pod",
	}
	err := queue.QueueMergeNode(ctx, node)
	assert.Error(t, err, "should error when queuing after stop")
}

func TestNeptuneUpdateQueue_ExponentialBackoff(t *testing.T) {
	retryConfig := RetryConfig{
		MaxAttempts:    5,
		InitialBackoff: 100 * time.Millisecond,
		MaxBackoff:     1 * time.Second,
		Multiplier:     2.0,
	}

	mockClient := &mockGraphClientForQueue{}
	queue := NewNeptuneUpdateQueue(mockClient, 10, retryConfig)

	// Test backoff calculation
	backoff1 := queue.calculateBackoff(1)
	assert.Equal(t, 100*time.Millisecond, backoff1)

	backoff2 := queue.calculateBackoff(2)
	assert.Equal(t, 200*time.Millisecond, backoff2)

	backoff3 := queue.calculateBackoff(3)
	assert.Equal(t, 400*time.Millisecond, backoff3)

	backoff4 := queue.calculateBackoff(4)
	assert.Equal(t, 800*time.Millisecond, backoff4)

	// Should cap at max backoff
	backoff5 := queue.calculateBackoff(5)
	assert.Equal(t, 1*time.Second, backoff5)

	backoff6 := queue.calculateBackoff(6)
	assert.Equal(t, 1*time.Second, backoff6)
}
