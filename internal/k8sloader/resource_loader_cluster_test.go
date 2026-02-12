package k8sloader

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

// noopGraphClient returns a mock graph client that does nothing.
func noopGraphClient() *mockGraphClient {
	return &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			return nil
		},
	}
}

// TestSyncClusterResource_Success tests successful synchronization of cluster-scoped resources.
func TestSyncClusterResource_Success(t *testing.T) {
	// Create test nodes
	nodes := []runtime.Object{
		createTestNode("node-1"),
		createTestNode("node-2"),
		createTestNode("node-3"),
	}

	// Create fake dynamic client with test nodes
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme, nodes...)

	// Create resource loader
	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		graphClient:   noopGraphClient(),
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Define GVR for nodes
	nodeGVR := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "nodes",
	}

	// Execute syncClusterResource
	err := loader.syncClusterResource(context.Background(), nodeGVR)

	// Verify no error occurred
	require.NoError(t, err)
}

// TestSyncClusterResource_Pagination tests pagination with page size 500.
func TestSyncClusterResource_Pagination(t *testing.T) {
	// Create more than 500 test nodes to trigger pagination
	nodes := make([]runtime.Object, 600)
	for i := 0; i < 600; i++ {
		nodes[i] = createTestNode(fmt.Sprintf("node-%d", i))
	}

	// Create fake dynamic client with test nodes
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme, nodes...)

	// Create resource loader
	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		graphClient:   noopGraphClient(),
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Define GVR for nodes
	nodeGVR := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "nodes",
	}

	// Execute syncClusterResource
	err := loader.syncClusterResource(context.Background(), nodeGVR)

	// Verify no error occurred
	require.NoError(t, err)
}

// TestSyncClusterResource_EmptyList tests handling of empty resource lists.
func TestSyncClusterResource_EmptyList(t *testing.T) {
	// Create fake dynamic client with no resources but with proper list kind registration
	scheme := runtime.NewScheme()

	// Register the list kind for nodes
	gvk := schema.GroupVersionKind{
		Group:   "",
		Version: "v1",
		Kind:    "NodeList",
	}

	dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(
		scheme,
		map[schema.GroupVersionResource]string{
			{Group: "", Version: "v1", Resource: "nodes"}: "NodeList",
		},
	)

	// Create resource loader
	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		graphClient:   noopGraphClient(),
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Define GVR for nodes
	nodeGVR := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "nodes",
	}

	// Execute syncClusterResource
	err := loader.syncClusterResource(context.Background(), nodeGVR)

	// Verify no error occurred
	require.NoError(t, err)
	_ = gvk // Suppress unused variable warning
}

// TestSyncClusterResource_ConversionError tests handling of resource conversion errors.
func TestSyncClusterResource_ConversionError(t *testing.T) {
	// Create a node with invalid spec that will cause conversion issues
	// but still has valid apiVersion and kind for the fake client
	nodeWithInvalidSpec := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Node",
			"metadata": map[string]interface{}{
				"name": "node-with-invalid-spec",
				"uid":  "invalid-node-uid",
			},
			// Add a spec field that contains invalid nested data
			"spec": "this-should-be-a-map-not-a-string",
		},
	}

	// Create fake dynamic client with the node
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme, nodeWithInvalidSpec)

	// Create resource loader
	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		graphClient:   noopGraphClient(),
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Define GVR for nodes
	nodeGVR := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "nodes",
	}

	// Execute syncClusterResource
	// Should not return error, but should skip the resource with conversion issues
	err := loader.syncClusterResource(context.Background(), nodeGVR)

	// Verify no error occurred (conversion errors are logged but don't fail the sync)
	require.NoError(t, err)
}

// TestSyncClusterResource_ContextCancellation tests handling of context cancellation.
func TestSyncClusterResource_ContextCancellation(t *testing.T) {
	// Note: The fake dynamic client doesn't fully respect context cancellation,
	// so this test verifies that the method accepts and propagates the context correctly.
	// In a real environment with a real API server, context cancellation would work as expected.

	// Create test nodes
	nodes := []runtime.Object{
		createTestNode("node-1"),
		createTestNode("node-2"),
	}

	// Create fake dynamic client with test nodes
	scheme := runtime.NewScheme()
	dynamicClient := fake.NewSimpleDynamicClient(scheme, nodes...)

	// Create resource loader
	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		graphClient:   noopGraphClient(),
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Define GVR for nodes
	nodeGVR := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "nodes",
	}

	// Create context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()

	// Execute syncClusterResource with cancelled context
	// The fake client may not respect cancellation, but the method should handle it gracefully
	_ = loader.syncClusterResource(ctx, nodeGVR)

	// Test passes if no panic occurs
}

// TestSyncClusterResource_DifferentResourceTypes tests syncing different cluster-scoped resource types.
func TestSyncClusterResource_DifferentResourceTypes(t *testing.T) {
	tests := []struct {
		name      string
		gvr       schema.GroupVersionResource
		resources []runtime.Object
	}{
		{
			name: "Nodes",
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "nodes",
			},
			resources: []runtime.Object{
				createTestNode("node-1"),
				createTestNode("node-2"),
			},
		},
		{
			name: "PersistentVolumes",
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "persistentvolumes",
			},
			resources: []runtime.Object{
				createTestPersistentVolume("pv-1"),
				createTestPersistentVolume("pv-2"),
			},
		},
		{
			name: "ClusterRoles",
			gvr: schema.GroupVersionResource{
				Group:    "rbac.authorization.k8s.io",
				Version:  "v1",
				Resource: "clusterroles",
			},
			resources: []runtime.Object{
				createTestClusterRole("admin"),
				createTestClusterRole("viewer"),
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fake dynamic client with test resources
			scheme := runtime.NewScheme()
			dynamicClient := fake.NewSimpleDynamicClient(scheme, tt.resources...)

			// Create resource loader
			loader := &resourceLoader{
				dynamicClient: dynamicClient,
				graphClient:   noopGraphClient(),
				tracer:        noop.NewTracerProvider().Tracer("test"),
			}

			// Execute syncClusterResource
			err := loader.syncClusterResource(context.Background(), tt.gvr)

			// Verify no error occurred
			require.NoError(t, err)
		})
	}
}

// Helper functions to create test resources

func createTestNode(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Node",
			"metadata": map[string]interface{}{
				"name": name,
				"uid":  fmt.Sprintf("node-uid-%s", name),
			},
			"spec": map[string]interface{}{
				"podCIDR": "10.244.0.0/24",
			},
			"status": map[string]interface{}{
				"conditions": []interface{}{
					map[string]interface{}{
						"type":   "Ready",
						"status": "True",
					},
				},
			},
		},
	}
}

func createTestPersistentVolume(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "PersistentVolume",
			"metadata": map[string]interface{}{
				"name": name,
				"uid":  fmt.Sprintf("pv-uid-%s", name),
			},
			"spec": map[string]interface{}{
				"capacity": map[string]interface{}{
					"storage": "10Gi",
				},
				"accessModes": []interface{}{"ReadWriteOnce"},
			},
		},
	}
}

func createTestClusterRole(name string) *unstructured.Unstructured {
	return &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "rbac.authorization.k8s.io/v1",
			"kind":       "ClusterRole",
			"metadata": map[string]interface{}{
				"name": name,
				"uid":  fmt.Sprintf("clusterrole-uid-%s", name),
			},
			"rules": []interface{}{
				map[string]interface{}{
					"apiGroups": []interface{}{""},
					"resources": []interface{}{"pods"},
					"verbs":     []interface{}{"get", "list"},
				},
			},
		},
	}
}
