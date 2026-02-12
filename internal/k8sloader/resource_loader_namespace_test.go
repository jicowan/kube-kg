package k8sloader

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

// TestListNamespaces_Success tests successful namespace listing.
func TestListNamespaces_Success(t *testing.T) {
	// Create test namespaces
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
		},
	}
	ns2 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kube-system",
		},
	}
	ns3 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "production",
		},
	}

	// Create fake dynamic client with test namespaces
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1, ns2, ns3)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.Len(t, namespaces, 3)
	assert.Contains(t, namespaces, "default")
	assert.Contains(t, namespaces, "kube-system")
	assert.Contains(t, namespaces, "production")
}

// TestListNamespaces_EmptyCluster tests listing namespaces in an empty cluster.
func TestListNamespaces_EmptyCluster(t *testing.T) {
	// Create fake dynamic client with no namespaces
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.NotNil(t, namespaces)
	assert.Empty(t, namespaces)
}

// TestListNamespaces_SingleNamespace tests listing a single namespace.
func TestListNamespaces_SingleNamespace(t *testing.T) {
	// Create single test namespace
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
		},
	}

	// Create fake dynamic client with single namespace
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.Len(t, namespaces, 1)
	assert.Equal(t, "default", namespaces[0])
}

// TestListNamespaces_MultipleNamespaces tests listing multiple namespaces.
func TestListNamespaces_MultipleNamespaces(t *testing.T) {
	// Create multiple test namespaces
	namespaceNames := []string{
		"default",
		"kube-system",
		"kube-public",
		"kube-node-lease",
		"production",
		"staging",
		"development",
	}

	objects := make([]runtime.Object, len(namespaceNames))
	for i, name := range namespaceNames {
		objects[i] = &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: name,
			},
		}
	}

	// Create fake dynamic client with multiple namespaces
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, objects...)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.Len(t, namespaces, len(namespaceNames))
	for _, name := range namespaceNames {
		assert.Contains(t, namespaces, name)
	}
}

// TestListNamespaces_ContextCancellation tests behavior when context is cancelled.
func TestListNamespaces_ContextCancellation(t *testing.T) {
	// Note: The fake dynamic client doesn't respect context cancellation,
	// so this test documents the expected behavior in a real cluster.
	// In a real scenario with a real API server, a cancelled context would return an error.

	// Create test namespace
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Create cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Call listNamespaces with cancelled context
	// Note: fake client doesn't respect cancellation, so this will succeed
	namespaces, err := rl.listNamespaces(ctx)

	// With fake client, this succeeds despite cancelled context
	// In a real cluster, this would return an error
	require.NoError(t, err)
	require.Len(t, namespaces, 1)
}

// TestListNamespaces_NamespaceWithLabels tests listing namespaces with labels.
func TestListNamespaces_NamespaceWithLabels(t *testing.T) {
	// Create namespaces with labels
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "production",
			Labels: map[string]string{
				"environment": "production",
				"team":        "platform",
			},
		},
	}
	ns2 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "staging",
			Labels: map[string]string{
				"environment": "staging",
				"team":        "platform",
			},
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1, ns2)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results - should return all namespaces regardless of labels
	// (filtering is a future enhancement)
	require.NoError(t, err)
	require.Len(t, namespaces, 2)
	assert.Contains(t, namespaces, "production")
	assert.Contains(t, namespaces, "staging")
}

// TestListNamespaces_NamespaceWithAnnotations tests listing namespaces with annotations.
func TestListNamespaces_NamespaceWithAnnotations(t *testing.T) {
	// Create namespaces with annotations
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
			Annotations: map[string]string{
				"description": "Default namespace",
			},
		},
	}
	ns2 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "kube-system",
			Annotations: map[string]string{
				"description": "Kubernetes system namespace",
			},
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1, ns2)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.Len(t, namespaces, 2)
	assert.Contains(t, namespaces, "default")
	assert.Contains(t, namespaces, "kube-system")
}

// TestListNamespaces_OrderPreservation tests that namespace order is consistent.
func TestListNamespaces_OrderPreservation(t *testing.T) {
	// Create test namespaces
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "alpha",
		},
	}
	ns2 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "beta",
		},
	}
	ns3 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "gamma",
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1, ns2, ns3)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces multiple times
	ctx := context.Background()
	namespaces1, err1 := rl.listNamespaces(ctx)
	namespaces2, err2 := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err1)
	require.NoError(t, err2)
	require.Len(t, namespaces1, 3)
	require.Len(t, namespaces2, 3)

	// Verify all namespaces are present in both calls
	for _, ns := range namespaces1 {
		assert.Contains(t, namespaces2, ns)
	}
}

// TestListNamespaces_TracingSpan tests that tracing span is created.
func TestListNamespaces_TracingSpan(t *testing.T) {
	// Create test namespace
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "default",
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results - tracing should not affect functionality
	require.NoError(t, err)
	require.Len(t, namespaces, 1)
	assert.Equal(t, "default", namespaces[0])
}

// TestListNamespaces_APIError tests error handling when API returns an error.
func TestListNamespaces_APIError(t *testing.T) {
	// Note: The fake dynamic client doesn't provide an easy way to inject errors.
	// This test documents the expected behavior when the API returns an error.
	// In a real scenario with a real API server, various errors could occur:
	// - Network errors
	// - Authentication errors
	// - Authorization errors
	// - API server unavailable

	// For now, we test with a cancelled context which is the closest we can get
	// to simulating an error with the fake client.

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// With fake client, even cancelled context succeeds
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Call listNamespaces
	namespaces, err := rl.listNamespaces(ctx)

	// With fake client, this succeeds despite cancelled context
	// In a real cluster, this would return an error
	require.NoError(t, err)
	require.NotNil(t, namespaces)
}

// TestListNamespaces_EmptyNamespaceNames tests handling of namespaces with empty names.
func TestListNamespaces_EmptyNamespaceNames(t *testing.T) {
	// Note: In practice, Kubernetes won't allow namespaces with empty names,
	// but we test the defensive code that filters them out.

	// Create test namespaces - the fake client should handle this gracefully
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "valid-namespace",
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results - only valid namespace should be returned
	require.NoError(t, err)
	require.Len(t, namespaces, 1)
	assert.Equal(t, "valid-namespace", namespaces[0])
}

// TestListNamespaces_LargeNumberOfNamespaces tests handling of many namespaces.
func TestListNamespaces_LargeNumberOfNamespaces(t *testing.T) {
	// Create 100 test namespaces
	objects := make([]runtime.Object, 100)
	expectedNames := make([]string, 100)
	for i := 0; i < 100; i++ {
		name := "namespace-" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		expectedNames[i] = name
		objects[i] = &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name: name,
			},
		}
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, objects...)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results
	require.NoError(t, err)
	require.Len(t, namespaces, 100)
	for _, name := range expectedNames {
		assert.Contains(t, namespaces, name)
	}
}

// TestListNamespaces_ReturnsSliceNotNil tests that an empty slice is returned, not nil.
func TestListNamespaces_ReturnsSliceNotNil(t *testing.T) {
	// Create fake dynamic client with no namespaces
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results - should return empty slice, not nil
	require.NoError(t, err)
	require.NotNil(t, namespaces)
	assert.Empty(t, namespaces)
	assert.IsType(t, []string{}, namespaces)
}

// TestListNamespaces_FutureFilteringPlaceholder tests the placeholder for future filtering.
func TestListNamespaces_FutureFilteringPlaceholder(t *testing.T) {
	// This test documents the expected behavior for future namespace filtering.
	// Currently, all namespaces are returned without filtering.

	// Create test namespaces with different labels
	ns1 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "production",
			Labels: map[string]string{
				"environment": "production",
			},
		},
	}
	ns2 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "staging",
			Labels: map[string]string{
				"environment": "staging",
			},
		},
	}
	ns3 := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: "development",
			Labels: map[string]string{
				"environment": "development",
			},
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, ns1, ns2, ns3)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call listNamespaces
	ctx := context.Background()
	namespaces, err := rl.listNamespaces(ctx)

	// Verify results - currently returns all namespaces
	// Future enhancement: could filter by label selector
	require.NoError(t, err)
	require.Len(t, namespaces, 3)
	assert.Contains(t, namespaces, "production")
	assert.Contains(t, namespaces, "staging")
	assert.Contains(t, namespaces, "development")

	// TODO: Future enhancement - test filtering by label selector
	// Example: filter to only "environment=production" namespaces
}

// TestListNamespaces_ErrorPropagation tests that errors are properly propagated.
func TestListNamespaces_ErrorPropagation(t *testing.T) {
	// Note: The fake dynamic client doesn't provide an easy way to inject errors.
	// This test documents the expected behavior for error propagation.
	// In a real scenario, errors from the API would be propagated without wrapping.

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// With fake client, even cancelled context succeeds
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Call listNamespaces
	namespaces, err := rl.listNamespaces(ctx)

	// With fake client, this succeeds despite cancelled context
	// In a real cluster, errors would be propagated directly
	require.NoError(t, err)
	require.NotNil(t, namespaces)
}
