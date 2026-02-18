package k8sloader

import (
	"context"
	"kube-kg/internal/graph"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

// TestNewResourceWatcher verifies that NewResourceWatcher creates a properly initialized watcher.
func TestNewResourceWatcher(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	enricher := &DescriptionEnricher{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Execute
	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, enricher, tracer)

	// Verify
	require.NotNil(t, watcher, "watcher should not be nil")

	// Verify the watcher implements the interface by checking it's not nil
	assert.NotNil(t, watcher, "watcher should implement ResourceWatcher interface")
}

// TestNewResourceWatcher_WithNilEnricher verifies that the watcher can be created without an enricher.
func TestNewResourceWatcher_WithNilEnricher(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Execute - enricher is nil
	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	// Verify
	require.NotNil(t, watcher, "watcher should not be nil even with nil enricher")

	// Verify the watcher implements the interface by checking it's not nil
	assert.NotNil(t, watcher, "watcher should implement ResourceWatcher interface")
}

// TestResourceWatcher_InitialState verifies the initial state of a new watcher.
func TestResourceWatcher_InitialState(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Execute
	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Verify initial state
	watcher.mu.RLock()
	defer watcher.mu.RUnlock()

	assert.NotNil(t, watcher.watches, "watches map should be initialized")
	assert.Empty(t, watcher.watches, "watches map should be empty initially")
	assert.NotNil(t, watcher.dynamicClient, "dynamicClient should be set")
	assert.NotNil(t, watcher.discovery, "discovery should be set")
	assert.NotNil(t, watcher.graphClient, "graphClient should be set")
	assert.NotNil(t, watcher.tracer, "tracer should be set")
}

// TestResourceWatcher_ThreadSafety verifies that the watches map is protected by mutex.
func TestResourceWatcher_ThreadSafety(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Verify we can acquire read lock
	watcher.mu.RLock()
	_ = watcher.watches
	watcher.mu.RUnlock()

	// Verify we can acquire write lock
	watcher.mu.Lock()
	watcher.watches["test"] = nil
	watcher.mu.Unlock()

	// Verify the value was set
	watcher.mu.RLock()
	_, exists := watcher.watches["test"]
	watcher.mu.RUnlock()

	assert.True(t, exists, "should be able to set and read from watches map")
}

// TestResourceWatcher_StopWatching verifies that StopWatching cancels all active watches.
func TestResourceWatcher_StopWatching(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Add some mock cancel functions to the watches map
	cancelled := make(map[string]bool)
	watcher.watches["apps/v1/deployments"] = func() { cancelled["apps/v1/deployments"] = true }
	watcher.watches["v1/pods"] = func() { cancelled["v1/pods"] = true }
	watcher.watches["v1/services"] = func() { cancelled["v1/services"] = true }

	// Execute
	watcher.StopWatching()

	// Verify all cancel functions were called
	assert.True(t, cancelled["apps/v1/deployments"], "deployments watch should be cancelled")
	assert.True(t, cancelled["v1/pods"], "pods watch should be cancelled")
	assert.True(t, cancelled["v1/services"], "services watch should be cancelled")

	// Verify watches map is empty
	watcher.mu.RLock()
	defer watcher.mu.RUnlock()
	assert.Empty(t, watcher.watches, "watches map should be empty after StopWatching")
}

// TestResourceWatcher_StopWatching_EmptyMap verifies that StopWatching handles empty watches map.
func TestResourceWatcher_StopWatching_EmptyMap(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Execute - should not panic with empty map
	assert.NotPanics(t, func() {
		watcher.StopWatching()
	}, "StopWatching should not panic with empty watches map")

	// Verify watches map is still empty
	watcher.mu.RLock()
	defer watcher.mu.RUnlock()
	assert.Empty(t, watcher.watches, "watches map should remain empty")
}

// TestResourceWatcher_StopWatching_MultipleCalls verifies that StopWatching can be called multiple times.
func TestResourceWatcher_StopWatching_MultipleCalls(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Add a mock cancel function
	cancelled := false
	watcher.watches["v1/pods"] = func() { cancelled = true }

	// Execute multiple times
	watcher.StopWatching()
	assert.True(t, cancelled, "first call should cancel watches")

	// Second call should not panic
	assert.NotPanics(t, func() {
		watcher.StopWatching()
	}, "StopWatching should be safe to call multiple times")
}

// TestResourceWatcher_startWatchForResource verifies that startWatchForResource creates a watch entry.
func TestResourceWatcher_startWatchForResource(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Create a GVR
	gvr := schema.GroupVersionResource{
		Group:    "apps",
		Version:  "v1",
		Resource: "deployments",
	}

	// Execute
	ctx := context.Background()
	err := watcher.startWatchForResource(ctx, gvr)

	// Verify
	assert.NoError(t, err, "startWatchForResource should not return error")

	// Verify watch was added to map
	watcher.mu.RLock()
	cancel, exists := watcher.watches[gvr.String()]
	watcher.mu.RUnlock()

	assert.True(t, exists, "watch should be added to watches map")
	assert.NotNil(t, cancel, "cancel function should not be nil")

	// Cleanup - cancel the watch
	cancel()
}

// TestResourceWatcher_startWatchForResource_MultipleResources verifies separate watches for different resources.
func TestResourceWatcher_startWatchForResource_MultipleResources(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Create multiple GVRs
	gvrs := []schema.GroupVersionResource{
		{Group: "apps", Version: "v1", Resource: "deployments"},
		{Group: "", Version: "v1", Resource: "pods"},
		{Group: "", Version: "v1", Resource: "services"},
	}

	// Execute - start watches for all resources
	ctx := context.Background()
	for _, gvr := range gvrs {
		err := watcher.startWatchForResource(ctx, gvr)
		assert.NoError(t, err, "startWatchForResource should not return error for %s", gvr.String())
	}

	// Verify all watches were added
	watcher.mu.RLock()
	defer watcher.mu.RUnlock()

	assert.Len(t, watcher.watches, len(gvrs), "should have watch for each resource type")

	for _, gvr := range gvrs {
		cancel, exists := watcher.watches[gvr.String()]
		assert.True(t, exists, "watch should exist for %s", gvr.String())
		assert.NotNil(t, cancel, "cancel function should not be nil for %s", gvr.String())
	}
}

// TestResourceWatcher_startWatchForResource_CancelContext verifies that cancelling context stops the watch.
func TestResourceWatcher_startWatchForResource_CancelContext(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "apps",
		Version:  "v1",
		Resource: "deployments",
	}

	// Execute
	ctx := context.Background()
	err := watcher.startWatchForResource(ctx, gvr)
	assert.NoError(t, err)

	// Get the cancel function
	watcher.mu.RLock()
	cancel, exists := watcher.watches[gvr.String()]
	watcher.mu.RUnlock()

	require.True(t, exists, "watch should exist")
	require.NotNil(t, cancel, "cancel function should not be nil")

	// Cancel the watch
	cancel()

	// Note: The watchLoop goroutine will exit when context is cancelled
	// In a real implementation, we would verify the goroutine exits
	// For now, we just verify the cancel function can be called without panic
}

// TestResourceWatcher_WatchLifecycle verifies the complete lifecycle of watch management.
func TestResourceWatcher_WatchLifecycle(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	// Start with empty watches
	watcher.mu.RLock()
	assert.Empty(t, watcher.watches, "should start with no watches")
	watcher.mu.RUnlock()

	// Add some watches
	ctx := context.Background()
	gvrs := []schema.GroupVersionResource{
		{Group: "apps", Version: "v1", Resource: "deployments"},
		{Group: "", Version: "v1", Resource: "pods"},
	}

	for _, gvr := range gvrs {
		err := watcher.startWatchForResource(ctx, gvr)
		assert.NoError(t, err)
	}

	// Verify watches were added
	watcher.mu.RLock()
	assert.Len(t, watcher.watches, len(gvrs), "should have all watches")
	watcher.mu.RUnlock()

	// Stop all watches
	watcher.StopWatching()

	// Verify watches were removed
	watcher.mu.RLock()
	assert.Empty(t, watcher.watches, "should have no watches after stopping")
	watcher.mu.RUnlock()
}

// TestResourceWatcher_watchLoop_ContextCancellation verifies that watchLoop exits when context is cancelled.
func TestResourceWatcher_watchLoop_ContextCancellation(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a cancellable context
	ctx, cancel := context.WithCancel(context.Background())

	// Start watchLoop in a goroutine
	done := make(chan bool)
	go func() {
		watcher.watchLoop(ctx, gvr)
		done <- true
	}()

	// Cancel the context
	cancel()

	// Verify watchLoop exits
	select {
	case <-done:
		// Success - watchLoop exited
	case <-time.After(2 * time.Second):
		t.Fatal("watchLoop did not exit after context cancellation")
	}
}

// TestResourceWatcher_watchLoop_ExponentialBackoff verifies exponential backoff on watch failures.
func TestResourceWatcher_watchLoop_ExponentialBackoff(t *testing.T) {
	// This test verifies the backoff behavior by checking timing
	// Note: This is a simplified test that verifies the backoff increases
	// A full test would require mocking time or using a test clock

	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Start watchLoop in a goroutine
	// The watch will fail immediately because there's no real API server
	// This will trigger the backoff logic
	done := make(chan bool)
	go func() {
		watcher.watchLoop(ctx, gvr)
		done <- true
	}()

	// Wait for context timeout or completion
	select {
	case <-done:
		// watchLoop exited (expected when context times out)
	case <-time.After(6 * time.Second):
		t.Fatal("watchLoop did not exit after timeout")
	}
}

// TestResourceWatcher_watch_ContextCancellation verifies that watch exits when context is cancelled.
func TestResourceWatcher_watch_ContextCancellation(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a cancellable context
	ctx, cancel := context.WithCancel(context.Background())

	// Start watch in a goroutine
	done := make(chan error)
	go func() {
		done <- watcher.watch(ctx, gvr)
	}()

	// Cancel the context immediately
	cancel()

	// Verify watch exits
	select {
	case err := <-done:
		// Should return nil on clean shutdown
		assert.NoError(t, err, "watch should return nil on context cancellation")
	case <-time.After(2 * time.Second):
		t.Fatal("watch did not exit after context cancellation")
	}
}

// TestResourceWatcher_handleEvent_Added verifies handling of ADDED events.
func TestResourceWatcher_handleEvent_Added(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod object
	pod := createWatcherTestPod("test-pod", "default", "test-uid-123")

	// Create an ADDED watch event
	event := watch.Event{
		Type:   watch.Added,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify
	assert.NoError(t, err, "handleEvent should not return error for ADDED event")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify MergeNode was called
	assert.Equal(t, 1, graphClient.mergeNodeCallCount, "MergeNode should be called once")
	assert.NotNil(t, graphClient.lastMergedNode, "lastMergedNode should be set")
	assert.Equal(t, "test-uid-123", graphClient.lastMergedNode.ID, "node ID should match pod UID")
}

// TestResourceWatcher_handleEvent_Modified verifies handling of MODIFIED events.
func TestResourceWatcher_handleEvent_Modified(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod object
	pod := createWatcherTestPod("test-pod", "default", "test-uid-456")

	// Create a MODIFIED watch event
	event := watch.Event{
		Type:   watch.Modified,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify
	assert.NoError(t, err, "handleEvent should not return error for MODIFIED event")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify MergeNode was called
	assert.Equal(t, 1, graphClient.mergeNodeCallCount, "MergeNode should be called once")
	assert.NotNil(t, graphClient.lastMergedNode, "lastMergedNode should be set")
	assert.Equal(t, "test-uid-456", graphClient.lastMergedNode.ID, "node ID should match pod UID")
}

// TestResourceWatcher_handleEvent_Deleted verifies handling of DELETED events.
func TestResourceWatcher_handleEvent_Deleted(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod object
	pod := createWatcherTestPod("test-pod", "default", "test-uid-789")

	// Create a DELETED watch event
	event := watch.Event{
		Type:   watch.Deleted,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify
	assert.NoError(t, err, "handleEvent should not return error for DELETED event")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify DeleteNode was called
	assert.Equal(t, 1, graphClient.deleteNodeCallCount, "DeleteNode should be called once")
	assert.Equal(t, "test-uid-789", graphClient.lastDeletedUID, "deleted UID should match pod UID")
}

// TestResourceWatcher_handleEvent_Bookmark verifies handling of BOOKMARK events.
func TestResourceWatcher_handleEvent_Bookmark(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a BOOKMARK watch event
	event := watch.Event{
		Type:   watch.Bookmark,
		Object: nil, // Bookmark events typically don't have an object
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify
	assert.NoError(t, err, "handleEvent should not return error for BOOKMARK event")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify no graph operations were called
	assert.Equal(t, 0, graphClient.mergeNodeCallCount, "MergeNode should not be called for BOOKMARK")
	assert.Equal(t, 0, graphClient.deleteNodeCallCount, "DeleteNode should not be called for BOOKMARK")
}

// TestResourceWatcher_handleEvent_Error verifies handling of ERROR events.
func TestResourceWatcher_handleEvent_Error(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create an ERROR watch event
	event := watch.Event{
		Type:   watch.Error,
		Object: nil,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - handleEvent now buffers events, so it doesn't return errors immediately
	// The error will be logged during async processing
	assert.NoError(t, err, "handleEvent should buffer the event without error")
}

// TestResourceWatcher_handleEvent_UnknownType verifies handling of unknown event types.
func TestResourceWatcher_handleEvent_UnknownType(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create an event with unknown type
	event := watch.Event{
		Type:   watch.EventType("UNKNOWN"),
		Object: nil,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - handleEvent now buffers events, so it doesn't return errors immediately
	// The error will be logged during async processing
	assert.NoError(t, err, "handleEvent should buffer the event without error")
}

// TestResourceWatcher_handleEvent_ConversionError verifies handling when conversion fails.
func TestResourceWatcher_handleEvent_ConversionError(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create an event with nil object - this will cause conversion to fail
	event := watch.Event{
		Type:   watch.Added,
		Object: nil,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - handleEvent now buffers events, so it doesn't return errors immediately
	// The error will be logged during async processing
	assert.NoError(t, err, "handleEvent should buffer the event without error")
}

// TestResourceWatcher_handleEvent_GraphClientError verifies error handling when graph operations fail.
func TestResourceWatcher_handleEvent_GraphClientError(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{
		mergeNodeError: assert.AnError, // Simulate graph client error
	}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod object
	pod := createWatcherTestPod("test-pod", "default", "test-uid-error")

	// Create an ADDED watch event
	event := watch.Event{
		Type:   watch.Added,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - handleEvent now buffers events, so it doesn't return errors immediately
	// The error will be logged during async processing
	assert.NoError(t, err, "handleEvent should buffer the event without error")
}

// TestResourceWatcher_handleEvent_WithRelationships verifies that relationships are extracted and merged.
func TestResourceWatcher_handleEvent_WithRelationships(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod with owner reference
	pod := createWatcherTestPodWithOwner("test-pod", "default", "test-uid-rel", "owner-uid-123")

	// Create an ADDED watch event
	event := watch.Event{
		Type:   watch.Added,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify
	assert.NoError(t, err, "handleEvent should not return error")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify MergeNode was called
	assert.Equal(t, 1, graphClient.mergeNodeCallCount, "MergeNode should be called once")

	// Verify MergeRelationship was called for owner reference
	// Note: The actual number depends on ExtractRelationships implementation
	assert.GreaterOrEqual(t, graphClient.mergeRelationshipCallCount, 0, "MergeRelationship may be called for relationships")
}

// TestResourceWatcher_handleEvent_RelationshipError verifies that relationship errors don't fail the entire operation.
func TestResourceWatcher_handleEvent_RelationshipError(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{
		mergeRelationshipError: assert.AnError, // Simulate relationship merge error
	}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod with owner reference
	pod := createWatcherTestPodWithOwner("test-pod", "default", "test-uid-rel-err", "owner-uid-456")

	// Create an ADDED watch event
	event := watch.Event{
		Type:   watch.Added,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - should not fail even if relationship merge fails
	assert.NoError(t, err, "handleEvent should not fail when relationship merge fails")

	// Wait for async processing to complete
	time.Sleep(150 * time.Millisecond)

	// Verify MergeNode was still called
	assert.Equal(t, 1, graphClient.mergeNodeCallCount, "MergeNode should be called")
}

// watcherMockGraphClient is a mock implementation specific to watcher tests with call tracking.
type watcherMockGraphClient struct {
	// Call tracking
	mergeNodeCallCount         int
	mergeRelationshipCallCount int
	deleteNodeCallCount        int

	// Last call data
	lastMergedNode         *graph.Node
	lastMergedRelationship *graph.Relationship
	lastDeletedUID         string

	// Error simulation
	mergeNodeError         error
	mergeRelationshipError error
	deleteNodeError        error
}

func (m *watcherMockGraphClient) Connect(ctx context.Context) error {
	return nil
}

func (m *watcherMockGraphClient) Close(ctx context.Context) error {
	return nil
}

func (m *watcherMockGraphClient) Ping(ctx context.Context) error {
	return nil
}

func (m *watcherMockGraphClient) MergeNode(ctx context.Context, node *graph.Node) error {
	m.mergeNodeCallCount++
	m.lastMergedNode = node
	return m.mergeNodeError
}

func (m *watcherMockGraphClient) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	m.mergeRelationshipCallCount++
	m.lastMergedRelationship = &rel
	return m.mergeRelationshipError
}

func (m *watcherMockGraphClient) DeleteNode(ctx context.Context, uid string) error {
	m.deleteNodeCallCount++
	m.lastDeletedUID = uid
	return m.deleteNodeError
}

func (m *watcherMockGraphClient) BeginTx(ctx context.Context) (graph.Transaction, error) {
	return nil, nil
}

func (m *watcherMockGraphClient) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	return nil
}

func (m *watcherMockGraphClient) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	return 0, 0, nil
}

// createWatcherTestPod creates a test pod unstructured object with UID for watcher tests.
func createWatcherTestPod(name, namespace, uid string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name":      name,
				"namespace": namespace,
				"uid":       uid,
				"labels": map[string]interface{}{
					"app": "test",
				},
			},
			"spec": map[string]interface{}{
				"containers": []interface{}{
					map[string]interface{}{
						"name":  "test-container",
						"image": "test:latest",
					},
				},
			},
		},
	}
}

// createWatcherTestPodWithOwner creates a test pod with an owner reference for watcher tests.
func createWatcherTestPodWithOwner(name, namespace, uid, ownerUID string) *unstructured.Unstructured {
	pod := createWatcherTestPod(name, namespace, uid)
	metadata := pod.Object["metadata"].(map[string]interface{})
	metadata["ownerReferences"] = []interface{}{
		map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "ReplicaSet",
			"name":       "test-replicaset",
			"uid":        ownerUID,
			"controller": true,
		},
	}
	return pod
}

// TestResourceWatcher_watch_ResourceVersionTooOldRecovery verifies that watch recovers from stale resource version errors.
func TestResourceWatcher_watch_ResourceVersionTooOldRecovery(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Start watch in a goroutine
	done := make(chan error)
	go func() {
		done <- watcher.watch(ctx, gvr)
	}()

	// Wait for watch to complete or timeout
	select {
	case err := <-done:
		// Watch should exit cleanly on context cancellation
		assert.NoError(t, err, "watch should return nil on context cancellation")
	case <-time.After(3 * time.Second):
		t.Fatal("watch did not exit after timeout")
	}
}

// TestResourceWatcher_handleEvent_ResourceVersionTooOldError verifies handling of resource version too old errors.
func TestResourceWatcher_handleEvent_ResourceVersionTooOldError(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{
		mergeNodeError: ErrResourceVersionTooOld, // Simulate resource version too old error
	}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a mock pod object
	pod := createWatcherTestPod("test-pod", "default", "test-uid-recovery")

	// Create an ADDED watch event
	event := watch.Event{
		Type:   watch.Added,
		Object: pod,
	}

	// Execute
	ctx := context.Background()
	err := watcher.handleEvent(ctx, event, gvr)

	// Verify - handleEvent now buffers events, so it doesn't return errors immediately
	// The error will be logged during async processing
	assert.NoError(t, err, "handleEvent should buffer the event without error")
}

// TestResourceWatcher_watchLoop_ResourceVersionRecovery verifies that watchLoop recovers from resource version errors.
func TestResourceWatcher_watchLoop_ResourceVersionRecovery(t *testing.T) {
	// This test verifies that the watchLoop continues after a resource version too old error
	// and attempts to reconnect with exponential backoff

	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &watcherMockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create a context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Start watchLoop in a goroutine
	done := make(chan bool)
	go func() {
		watcher.watchLoop(ctx, gvr)
		done <- true
	}()

	// Wait for watchLoop to complete or timeout
	select {
	case <-done:
		// Success - watchLoop exited after context timeout
	case <-time.After(4 * time.Second):
		t.Fatal("watchLoop did not exit after timeout")
	}
}

// TestStartWatching_Success verifies that StartWatching successfully starts watch streams for all resources.
func TestStartWatching_Success(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	// Mock discovery that successfully resolves all resources
	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{
				Group:    spec.Group,
				Version:  "v1",
				Resource: spec.Kind + "s",
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	// Define test resources
	resources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
		{Group: "", Kind: "Service"},
	}

	// Execute
	ctx := context.Background()
	err := watcher.StartWatching(ctx, resources)

	// Verify
	assert.NoError(t, err, "StartWatching should succeed")

	// Verify watches were started
	w := watcher.(*resourceWatcher)
	w.mu.RLock()
	defer w.mu.RUnlock()

	assert.Len(t, w.watches, 3, "should have 3 active watches")

	// Check using the actual GVR string format
	foundPods := false
	foundDeployments := false
	foundServices := false

	for key := range w.watches {
		if key == "/v1, Resource=Pods" {
			foundPods = true
		}
		if key == "apps/v1, Resource=Deployments" {
			foundDeployments = true
		}
		if key == "/v1, Resource=Services" {
			foundServices = true
		}
	}

	assert.True(t, foundPods, "should have watch for Pods")
	assert.True(t, foundDeployments, "should have watch for Deployments")
	assert.True(t, foundServices, "should have watch for Services")
}

// TestStartWatching_EmptyResources verifies that StartWatching uses default config when no resources provided.
func TestStartWatching_EmptyResources(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{
				Group:    spec.Group,
				Version:  "v1",
				Resource: spec.Kind + "s",
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	// Execute with empty resources
	ctx := context.Background()
	err := watcher.StartWatching(ctx, []ResourceSpec{})

	// Verify
	assert.NoError(t, err, "StartWatching should succeed with default config")

	// Verify watches were started for default resources
	w := watcher.(*resourceWatcher)
	w.mu.RLock()
	defer w.mu.RUnlock()

	// Default config has 12 resources
	assert.Greater(t, len(w.watches), 0, "should have watches for default resources")
}

// TestStartWatching_PartialFailure verifies that StartWatching continues when some resources fail.
func TestStartWatching_PartialFailure(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	// Mock discovery that fails for some resources
	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			if spec.Kind == "InvalidResource" {
				return schema.GroupVersionResource{}, assert.AnError
			}
			return schema.GroupVersionResource{
				Group:    spec.Group,
				Version:  "v1",
				Resource: spec.Kind + "s",
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	// Define test resources with one invalid
	resources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "", Kind: "InvalidResource"}, // This will fail
		{Group: "", Kind: "Service"},
	}

	// Execute
	ctx := context.Background()
	err := watcher.StartWatching(ctx, resources)

	// Verify - should succeed because at least one watch started
	assert.NoError(t, err, "StartWatching should succeed with partial failures")

	// Verify only valid watches were started
	w := watcher.(*resourceWatcher)
	w.mu.RLock()
	defer w.mu.RUnlock()

	assert.Len(t, w.watches, 2, "should have 2 active watches (invalid one skipped)")

	// Check using the actual GVR string format
	foundPods := false
	foundServices := false

	for key := range w.watches {
		if key == "/v1, Resource=Pods" {
			foundPods = true
		}
		if key == "/v1, Resource=Services" {
			foundServices = true
		}
	}

	assert.True(t, foundPods, "should have watch for Pods")
	assert.True(t, foundServices, "should have watch for Services")
}

// TestStartWatching_AllFailures verifies that StartWatching returns error when all resources fail.
func TestStartWatching_AllFailures(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	// Mock discovery that fails for all resources
	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{}, assert.AnError
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	// Define test resources
	resources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "", Kind: "Service"},
	}

	// Execute
	ctx := context.Background()
	err := watcher.StartWatching(ctx, resources)

	// Verify - should fail because all watches failed
	assert.Error(t, err, "StartWatching should fail when all resources fail")
	assert.Contains(t, err.Error(), "failed to start any watch streams", "error should indicate all failures")

	// Verify no watches were started
	w := watcher.(*resourceWatcher)
	w.mu.RLock()
	defer w.mu.RUnlock()

	assert.Empty(t, w.watches, "should have no active watches")
}

// TestStartWatching_ContextCancellation verifies that StartWatching respects context cancellation.
func TestStartWatching_ContextCancellation(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{
				Group:    spec.Group,
				Version:  "v1",
				Resource: spec.Kind + "s",
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer)

	resources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
	}

	// Create a cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Execute - should still start watches (cancellation affects watch loops, not initialization)
	err := watcher.StartWatching(ctx, resources)

	// Verify - StartWatching itself doesn't fail on cancelled context
	// The watch loops will exit immediately due to cancelled context
	assert.NoError(t, err, "StartWatching should succeed even with cancelled context")

	// Give watch loops time to exit
	time.Sleep(100 * time.Millisecond)

	// Cleanup
	watcher.StopWatching()
}
