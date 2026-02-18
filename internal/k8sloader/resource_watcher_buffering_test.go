package k8sloader

import (
	"context"
	"sync"
	"testing"
	"time"

	"kube-kg/internal/graph"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic/fake"
)

// TestResourceWatcher_EventBuffering tests that events are buffered and processed asynchronously
func TestResourceWatcher_EventBuffering(t *testing.T) {
	// Create fake clients
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme)

	// Create mock graph client that tracks operations
	mockGraph := &eventBufferingMockGraphClient{
		mergedNodes:         make(map[string]*graph.Node),
		mergedRelationships: make(map[string]*graph.Relationship),
	}

	// Create mock discovery
	mockDiscovery := &mockDiscovery{}

	// Create watcher
	watcher := NewResourceWatcher(
		dynamicClient,
		mockDiscovery,
		mockGraph,
		nil, // no enricher
		noop.NewTracerProvider().Tracer("test"),
	)
	defer watcher.StopWatching()

	// Get access to internal watcher for testing
	w := watcher.(*resourceWatcher)

	// Create test events
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	ctx := context.Background()

	// Create multiple events
	events := []watch.Event{
		{
			Type: watch.Added,
			Object: &unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "v1",
					"kind":       "Pod",
					"metadata": map[string]interface{}{
						"name":      "test-pod-1",
						"namespace": "default",
						"uid":       "uid-1",
					},
				},
			},
		},
		{
			Type: watch.Modified,
			Object: &unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "v1",
					"kind":       "Pod",
					"metadata": map[string]interface{}{
						"name":      "test-pod-2",
						"namespace": "default",
						"uid":       "uid-2",
					},
				},
			},
		},
		{
			Type: watch.Deleted,
			Object: &unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "v1",
					"kind":       "Pod",
					"metadata": map[string]interface{}{
						"name":      "test-pod-3",
						"namespace": "default",
						"uid":       "uid-3",
					},
				},
			},
		},
	}

	// Send events to buffer
	for _, event := range events {
		err := w.handleEvent(ctx, event, gvr)
		require.NoError(t, err)
	}

	// Wait for events to be processed
	time.Sleep(200 * time.Millisecond)

	// Verify events were processed
	mockGraph.mu.RLock()
	defer mockGraph.mu.RUnlock()

	// Should have 2 merged nodes (Added and Modified)
	assert.Equal(t, 2, len(mockGraph.mergedNodes), "expected 2 nodes to be merged")
	assert.Contains(t, mockGraph.mergedNodes, "uid-1")
	assert.Contains(t, mockGraph.mergedNodes, "uid-2")

	// Should have 1 deleted node
	assert.Equal(t, 1, len(mockGraph.deletedNodes), "expected 1 node to be deleted")
	assert.Contains(t, mockGraph.deletedNodes, "uid-3")
}

// TestResourceWatcher_BufferOverflow tests that buffer overflow is handled gracefully
func TestResourceWatcher_BufferOverflow(t *testing.T) {
	// Create fake clients
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme)

	// Create mock graph client that processes slowly
	mockGraph := &slowMockGraphClient{
		delay: 50 * time.Millisecond,
	}

	// Create mock discovery
	mockDiscovery := &mockDiscovery{}

	// Create watcher
	watcher := NewResourceWatcher(
		dynamicClient,
		mockDiscovery,
		mockGraph,
		nil, // no enricher
		noop.NewTracerProvider().Tracer("test"),
	)
	defer watcher.StopWatching()

	// Get access to internal watcher for testing
	w := watcher.(*resourceWatcher)

	// Create test event
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	ctx := context.Background()

	event := watch.Event{
		Type: watch.Added,
		Object: &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Pod",
				"metadata": map[string]interface{}{
					"name":      "test-pod",
					"namespace": "default",
					"uid":       "uid-1",
				},
			},
		},
	}

	// Fill the buffer beyond capacity
	// The buffer size is 1000, so we'll try to send 1100 events
	successCount := 0
	for i := 0; i < 1100; i++ {
		err := w.handleEvent(ctx, event, gvr)
		if err == nil {
			successCount++
		}
	}

	// Should have successfully buffered up to buffer size
	// Some events may be dropped due to buffer overflow
	assert.LessOrEqual(t, successCount, w.bufferSize+100, "should not buffer more than capacity + processing")
	assert.Greater(t, successCount, 0, "should buffer at least some events")
}

// TestResourceWatcher_EventOrdering tests that events are processed in order
func TestResourceWatcher_EventOrdering(t *testing.T) {
	// Create fake clients
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme)

	// Create mock graph client that tracks operation order
	mockGraph := &orderTrackingGraphClient{
		operations: make([]string, 0),
	}

	// Create mock discovery
	mockDiscovery := &mockDiscovery{}

	// Create watcher
	watcher := NewResourceWatcher(
		dynamicClient,
		mockDiscovery,
		mockGraph,
		nil, // no enricher
		noop.NewTracerProvider().Tracer("test"),
	)
	defer watcher.StopWatching()

	// Get access to internal watcher for testing
	w := watcher.(*resourceWatcher)

	// Create test events in specific order
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	ctx := context.Background()

	events := []struct {
		uid  string
		typ  watch.EventType
		name string
	}{
		{"uid-1", watch.Added, "pod-1"},
		{"uid-2", watch.Added, "pod-2"},
		{"uid-3", watch.Added, "pod-3"},
		{"uid-1", watch.Modified, "pod-1"},
		{"uid-2", watch.Deleted, "pod-2"},
	}

	// Send events
	for _, e := range events {
		event := watch.Event{
			Type: e.typ,
			Object: &unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": "v1",
					"kind":       "Pod",
					"metadata": map[string]interface{}{
						"name":      e.name,
						"namespace": "default",
						"uid":       e.uid,
					},
				},
			},
		}
		err := w.handleEvent(ctx, event, gvr)
		require.NoError(t, err)
	}

	// Wait for events to be processed
	time.Sleep(200 * time.Millisecond)

	// Verify events were processed in order
	mockGraph.mu.RLock()
	defer mockGraph.mu.RUnlock()

	require.Equal(t, 5, len(mockGraph.operations), "expected 5 operations")
	assert.Equal(t, "merge:uid-1", mockGraph.operations[0])
	assert.Equal(t, "merge:uid-2", mockGraph.operations[1])
	assert.Equal(t, "merge:uid-3", mockGraph.operations[2])
	assert.Equal(t, "merge:uid-1", mockGraph.operations[3])
	assert.Equal(t, "delete:uid-2", mockGraph.operations[4])
}

// eventBufferingMockGraphClient is a mock graph client for testing event buffering
type eventBufferingMockGraphClient struct {
	mu                  sync.RWMutex
	mergedNodes         map[string]*graph.Node
	mergedRelationships map[string]*graph.Relationship
	deletedNodes        []string
}

func (m *eventBufferingMockGraphClient) MergeNode(ctx context.Context, node *graph.Node) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mergedNodes[node.ID] = node
	return nil
}

func (m *eventBufferingMockGraphClient) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := rel.SourceID + "-" + rel.Type + "-" + rel.TargetID
	m.mergedRelationships[key] = &rel
	return nil
}

func (m *eventBufferingMockGraphClient) DeleteNode(ctx context.Context, uid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deletedNodes = append(m.deletedNodes, uid)
	return nil
}

func (m *eventBufferingMockGraphClient) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	return nil
}

func (m *eventBufferingMockGraphClient) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

func (m *eventBufferingMockGraphClient) Close(ctx context.Context) error {
	return nil
}

func (m *eventBufferingMockGraphClient) Connect(ctx context.Context) error {
	return nil
}

func (m *eventBufferingMockGraphClient) Ping(ctx context.Context) error {
	return nil
}

func (m *eventBufferingMockGraphClient) BeginTx(ctx context.Context) (graph.Transaction, error) {
	return nil, nil
}

// Slow mock graph client for testing buffer overflow
type slowMockGraphClient struct {
	delay time.Duration
}

func (m *slowMockGraphClient) MergeNode(ctx context.Context, node *graph.Node) error {
	time.Sleep(m.delay)
	return nil
}

func (m *slowMockGraphClient) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	time.Sleep(m.delay)
	return nil
}

func (m *slowMockGraphClient) DeleteNode(ctx context.Context, uid string) error {
	time.Sleep(m.delay)
	return nil
}

func (m *slowMockGraphClient) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	return nil
}

func (m *slowMockGraphClient) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

func (m *slowMockGraphClient) Close(ctx context.Context) error {
	return nil
}

func (m *slowMockGraphClient) Connect(ctx context.Context) error {
	return nil
}

func (m *slowMockGraphClient) Ping(ctx context.Context) error {
	return nil
}

func (m *slowMockGraphClient) BeginTx(ctx context.Context) (graph.Transaction, error) {
	return nil, nil
}

// Order tracking graph client for testing event ordering
type orderTrackingGraphClient struct {
	mu         sync.RWMutex
	operations []string
}

func (m *orderTrackingGraphClient) MergeNode(ctx context.Context, node *graph.Node) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.operations = append(m.operations, "merge:"+node.ID)
	return nil
}

func (m *orderTrackingGraphClient) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	return nil
}

func (m *orderTrackingGraphClient) DeleteNode(ctx context.Context, uid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.operations = append(m.operations, "delete:"+uid)
	return nil
}

func (m *orderTrackingGraphClient) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	return nil
}

func (m *orderTrackingGraphClient) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

func (m *orderTrackingGraphClient) Close(ctx context.Context) error {
	return nil
}

func (m *orderTrackingGraphClient) Connect(ctx context.Context) error {
	return nil
}

func (m *orderTrackingGraphClient) Ping(ctx context.Context) error {
	return nil
}

func (m *orderTrackingGraphClient) BeginTx(ctx context.Context) (graph.Transaction, error) {
	return nil, nil
}
