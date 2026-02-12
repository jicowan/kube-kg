package k8sloader

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

// newTestDiscovery creates a mock discovery with standard resource mappings for tests
func newTestDiscovery() *mockDiscovery {
	return &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			switch spec.Kind {
			case "Pod":
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
			case "Service":
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "services"}, nil
			case "ConfigMap":
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, nil
			case "Deployment":
				return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, nil
			default:
				return schema.GroupVersionResource{}, assert.AnError
			}
		},
	}
}

// TestResourceWatcher_UpdateWatchList_AddResources tests adding new resources to the watch list
func TestResourceWatcher_UpdateWatchList_AddResources(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Verify initial state
	watcher.mu.RLock()
	initialCount := len(watcher.watches)
	watcher.mu.RUnlock()
	assert.Equal(t, 2, initialCount, "should have 2 initial watches")

	// Update with additional resources
	updatedResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
		{Group: "", Kind: "Service"}, // New resource
	}

	err = watcher.UpdateWatchList(updatedResources)
	require.NoError(t, err)

	// Wait for new watch to start
	time.Sleep(200 * time.Millisecond)

	// Verify new watch was added
	watcher.mu.RLock()
	finalCount := len(watcher.watches)
	// Check for Service watch using the actual GVR string format
	hasService := false
	for gvrStr := range watcher.watches {
		if gvrStr == "/v1, Resource=services" {
			hasService = true
			break
		}
	}
	watcher.mu.RUnlock()

	assert.Equal(t, 3, finalCount, "should have 3 watches after update")
	assert.True(t, hasService, "should have watch for Service")
}

// TestResourceWatcher_UpdateWatchList_RemoveResources tests removing resources from the watch list
func TestResourceWatcher_UpdateWatchList_RemoveResources(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
		{Group: "", Kind: "Service"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Verify initial state
	watcher.mu.RLock()
	initialCount := len(watcher.watches)
	watcher.mu.RUnlock()
	assert.Equal(t, 3, initialCount, "should have 3 initial watches")

	// Update with fewer resources (remove Service)
	updatedResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
	}

	err = watcher.UpdateWatchList(updatedResources)
	require.NoError(t, err)

	// Wait for watch to stop
	time.Sleep(200 * time.Millisecond)

	// Verify watch was removed
	watcher.mu.RLock()
	finalCount := len(watcher.watches)
	hasService := false
	for gvrStr := range watcher.watches {
		if gvrStr == "/v1, Resource=services" {
			hasService = true
			break
		}
	}
	watcher.mu.RUnlock()

	assert.Equal(t, 2, finalCount, "should have 2 watches after update")
	assert.False(t, hasService, "should not have watch for Service")
}

// TestResourceWatcher_UpdateWatchList_AddAndRemove tests both adding and removing resources
func TestResourceWatcher_UpdateWatchList_AddAndRemove(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Update: remove Deployment, add Service and ConfigMap
	updatedResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},       // Keep
		{Group: "", Kind: "Service"},   // Add
		{Group: "", Kind: "ConfigMap"}, // Add
	}

	err = watcher.UpdateWatchList(updatedResources)
	require.NoError(t, err)

	// Wait for changes to take effect
	time.Sleep(200 * time.Millisecond)

	// Verify final state
	watcher.mu.RLock()
	finalCount := len(watcher.watches)
	hasPod := false
	hasDeployment := false
	hasService := false
	hasConfigMap := false
	for gvrStr := range watcher.watches {
		switch gvrStr {
		case "/v1, Resource=pods":
			hasPod = true
		case "apps/v1, Resource=deployments":
			hasDeployment = true
		case "/v1, Resource=services":
			hasService = true
		case "/v1, Resource=configmaps":
			hasConfigMap = true
		}
	}
	watcher.mu.RUnlock()

	assert.Equal(t, 3, finalCount, "should have 3 watches after update")
	assert.True(t, hasPod, "should still have watch for Pod")
	assert.False(t, hasDeployment, "should not have watch for Deployment")
	assert.True(t, hasService, "should have watch for Service")
	assert.True(t, hasConfigMap, "should have watch for ConfigMap")
}

// TestResourceWatcher_UpdateWatchList_EmptyList tests updating with an empty list
func TestResourceWatcher_UpdateWatchList_EmptyList(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Update with empty list
	err = watcher.UpdateWatchList([]ResourceSpec{})
	require.NoError(t, err)

	// Verify watches remain unchanged (empty list is a no-op)
	watcher.mu.RLock()
	count := len(watcher.watches)
	watcher.mu.RUnlock()

	assert.Equal(t, 1, count, "watches should remain unchanged with empty list")
}

// TestResourceWatcher_UpdateWatchList_InvalidResource tests handling of invalid resources
func TestResourceWatcher_UpdateWatchList_InvalidResource(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Update with mix of valid and invalid resources
	updatedResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "invalid", Kind: "InvalidKind"}, // Invalid resource
		{Group: "", Kind: "Service"},            // Valid resource
	}

	err = watcher.UpdateWatchList(updatedResources)
	require.NoError(t, err) // Should not fail, just skip invalid

	// Wait for changes to take effect
	time.Sleep(200 * time.Millisecond)

	// Verify valid resources were processed
	watcher.mu.RLock()
	count := len(watcher.watches)
	hasPod := false
	hasService := false
	for gvrStr := range watcher.watches {
		if gvrStr == "/v1, Resource=pods" {
			hasPod = true
		}
		if gvrStr == "/v1, Resource=services" {
			hasService = true
		}
	}
	watcher.mu.RUnlock()

	assert.Equal(t, 2, count, "should have 2 watches (invalid skipped)")
	assert.True(t, hasPod, "should have watch for Pod")
	assert.True(t, hasService, "should have watch for Service")
}

// TestResourceWatcher_UpdateWatchList_NoChanges tests updating with the same list
func TestResourceWatcher_UpdateWatchList_NoChanges(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
		{Group: "apps", Kind: "Deployment"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Get initial watch cancel functions
	watcher.mu.RLock()
	initialWatches := make(map[string]context.CancelFunc)
	for k, v := range watcher.watches {
		initialWatches[k] = v
	}
	watcher.mu.RUnlock()

	// Update with same resources
	err = watcher.UpdateWatchList(initialResources)
	require.NoError(t, err)

	// Wait a bit
	time.Sleep(100 * time.Millisecond)

	// Verify watches remain unchanged
	watcher.mu.RLock()
	finalCount := len(watcher.watches)
	// Check that the same GVRs are present
	for k := range initialWatches {
		_, exists := watcher.watches[k]
		assert.True(t, exists, "watch for %s should still exist", k)
	}
	watcher.mu.RUnlock()

	assert.Equal(t, 2, finalCount, "should still have 2 watches")
}

// TestResourceWatcher_UpdateWatchList_ThreadSafety tests concurrent updates
func TestResourceWatcher_UpdateWatchList_ThreadSafety(t *testing.T) {
	// Setup
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := newTestDiscovery()
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	watcher := NewResourceWatcher(dynamicClient, discovery, graphClient, nil, tracer).(*resourceWatcher)
	defer watcher.StopWatching()

	// Start with initial resources
	initialResources := []ResourceSpec{
		{Group: "", Kind: "Pod"},
	}

	err := watcher.StartWatching(context.Background(), initialResources)
	require.NoError(t, err)

	// Wait for watches to start
	time.Sleep(100 * time.Millisecond)

	// Perform concurrent updates
	done := make(chan bool, 3)

	go func() {
		_ = watcher.UpdateWatchList([]ResourceSpec{
			{Group: "", Kind: "Pod"},
			{Group: "", Kind: "Service"},
		})
		done <- true
	}()

	go func() {
		_ = watcher.UpdateWatchList([]ResourceSpec{
			{Group: "", Kind: "Pod"},
			{Group: "", Kind: "ConfigMap"},
		})
		done <- true
	}()

	go func() {
		_ = watcher.UpdateWatchList([]ResourceSpec{
			{Group: "", Kind: "Pod"},
			{Group: "apps", Kind: "Deployment"},
		})
		done <- true
	}()

	// Wait for all goroutines to complete
	for i := 0; i < 3; i++ {
		<-done
	}

	// Verify no panic occurred and watches map is consistent
	watcher.mu.RLock()
	count := len(watcher.watches)
	watcher.mu.RUnlock()

	assert.GreaterOrEqual(t, count, 1, "should have at least Pod watch")
	assert.LessOrEqual(t, count, 4, "should not have more than 4 watches")
}
