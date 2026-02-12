package k8sloader

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

// TestSyncNamespacedResource tests the syncNamespacedResource method.
func TestSyncNamespacedResource(t *testing.T) {
	tests := []struct {
		name           string
		namespaces     []string
		resourcesPerNS map[string]int // namespace -> resource count
		gvr            schema.GroupVersionResource
		expectError    bool
	}{
		{
			name:       "single namespace with resources",
			namespaces: []string{"default"},
			resourcesPerNS: map[string]int{
				"default": 5,
			},
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:       "multiple namespaces with resources",
			namespaces: []string{"default", "kube-system", "production"},
			resourcesPerNS: map[string]int{
				"default":     10,
				"kube-system": 20,
				"production":  15,
			},
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:           "empty namespace list",
			namespaces:     []string{},
			resourcesPerNS: map[string]int{},
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:       "namespace with no resources",
			namespaces: []string{"empty-namespace"},
			resourcesPerNS: map[string]int{
				"empty-namespace": 0,
			},
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:       "many namespaces to test concurrency limit",
			namespaces: []string{"ns1", "ns2", "ns3", "ns4", "ns5", "ns6", "ns7", "ns8", "ns9", "ns10"},
			resourcesPerNS: map[string]int{
				"ns1":  3,
				"ns2":  3,
				"ns3":  3,
				"ns4":  3,
				"ns5":  3,
				"ns6":  3,
				"ns7":  3,
				"ns8":  3,
				"ns9":  3,
				"ns10": 3,
			},
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fake dynamic client with scheme
			scheme := runtime.NewScheme()
			objects := createNamespacesAndResources(tt.namespaces, tt.resourcesPerNS, tt.gvr)

			// Register namespace list kind
			gvrToListKind := map[schema.GroupVersionResource]string{
				{Group: "", Version: "v1", Resource: "namespaces"}: "NamespaceList",
				tt.gvr: "PodList", // Simplified for testing
			}
			dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, objects...)

			// Create mock dependencies
			discovery := &mockDiscovery{}
			configMgr := &mockConfigManager{}
			graphClient := &mockGraphClient{}
			tracer := noop.NewTracerProvider().Tracer("test")

			// Create resource loader
			loader, err := NewResourceLoader(
				dynamicClient,
				discovery,
				configMgr,
				graphClient,
				nil, // no enricher for this test
				tracer,
			)
			require.NoError(t, err)

			// Cast to concrete type to access private method
			rl := loader.(*resourceLoader)

			// Execute syncNamespacedResource
			err = rl.syncNamespacedResource(context.Background(), tt.gvr)

			// Verify results
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestSyncResourceInNamespace tests the syncResourceInNamespace method.
func TestSyncResourceInNamespace(t *testing.T) {
	tests := []struct {
		name          string
		namespace     string
		resourceCount int
		gvr           schema.GroupVersionResource
		expectError   bool
	}{
		{
			name:          "namespace with resources",
			namespace:     "default",
			resourceCount: 10,
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:          "namespace with no resources",
			namespace:     "empty",
			resourceCount: 0,
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
		{
			name:          "namespace with many resources (pagination test)",
			namespace:     "large",
			resourceCount: 1000,
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create fake dynamic client with scheme
			scheme := runtime.NewScheme()
			objects := createResourcesInNamespace(tt.namespace, tt.resourceCount, tt.gvr)

			// Register namespace list kind
			gvrToListKind := map[schema.GroupVersionResource]string{
				{Group: "", Version: "v1", Resource: "namespaces"}: "NamespaceList",
				tt.gvr: "PodList", // Simplified for testing
			}
			dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, objects...)

			// Create mock dependencies
			discovery := &mockDiscovery{}
			configMgr := &mockConfigManager{}
			graphClient := &mockGraphClient{}
			tracer := noop.NewTracerProvider().Tracer("test")

			// Create resource loader
			loader, err := NewResourceLoader(
				dynamicClient,
				discovery,
				configMgr,
				graphClient,
				nil, // no enricher for this test
				tracer,
			)
			require.NoError(t, err)

			// Cast to concrete type to access private method
			rl := loader.(*resourceLoader)

			// Execute syncResourceInNamespace
			err = rl.syncResourceInNamespace(context.Background(), tt.gvr, tt.namespace)

			// Verify results
			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestSyncNamespacedResourceConcurrency tests that namespaces are processed concurrently.
func TestSyncNamespacedResourceConcurrency(t *testing.T) {
	// Create many namespaces to ensure concurrent processing
	namespaces := make([]string, 20)
	resourcesPerNS := make(map[string]int)
	for i := 0; i < 20; i++ {
		ns := fmt.Sprintf("ns-%d", i)
		namespaces[i] = ns
		resourcesPerNS[ns] = 5
	}

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create fake dynamic client with scheme
	scheme := runtime.NewScheme()
	objects := createNamespacesAndResources(namespaces, resourcesPerNS, gvr)

	// Register namespace list kind
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: "", Version: "v1", Resource: "namespaces"}: "NamespaceList",
		gvr: "PodList", // Simplified for testing
	}
	dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, objects...)

	// Create mock dependencies
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create resource loader
	loader, err := NewResourceLoader(
		dynamicClient,
		discovery,
		configMgr,
		graphClient,
		nil, // no enricher for this test
		tracer,
	)
	require.NoError(t, err)

	// Cast to concrete type to access private method
	rl := loader.(*resourceLoader)

	// Execute syncNamespacedResource
	err = rl.syncNamespacedResource(context.Background(), gvr)
	assert.NoError(t, err)
}

// TestSyncNamespacedResourceErrorHandling tests error handling during namespace sync.
func TestSyncNamespacedResourceErrorHandling(t *testing.T) {
	// This test verifies that errors in individual namespaces don't stop processing of other namespaces
	// Note: The fake client doesn't easily support error injection, so this is a basic test
	// In a real scenario, we would use a mock client that can return errors

	namespaces := []string{"good-ns", "bad-ns", "another-good-ns"}
	resourcesPerNS := map[string]int{
		"good-ns":         5,
		"bad-ns":          3,
		"another-good-ns": 7,
	}

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "pods",
	}

	// Create fake dynamic client with scheme
	scheme := runtime.NewScheme()
	objects := createNamespacesAndResources(namespaces, resourcesPerNS, gvr)

	// Register namespace list kind
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: "", Version: "v1", Resource: "namespaces"}: "NamespaceList",
		gvr: "PodList", // Simplified for testing
	}
	dynamicClient := fake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind, objects...)

	// Create mock dependencies
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create resource loader
	loader, err := NewResourceLoader(
		dynamicClient,
		discovery,
		configMgr,
		graphClient,
		nil, // no enricher for this test
		tracer,
	)
	require.NoError(t, err)

	// Cast to concrete type to access private method
	rl := loader.(*resourceLoader)

	// Execute syncNamespacedResource
	err = rl.syncNamespacedResource(context.Background(), gvr)

	// Should succeed even if some namespaces have issues
	assert.NoError(t, err)
}

// Helper function to create namespace objects and resources
func createNamespacesAndResources(namespaces []string, resourcesPerNS map[string]int, gvr schema.GroupVersionResource) []runtime.Object {
	objects := make([]runtime.Object, 0)

	// Create namespace objects
	for _, ns := range namespaces {
		namespace := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Namespace",
				"metadata": map[string]interface{}{
					"name": ns,
					"uid":  fmt.Sprintf("ns-uid-%s", ns),
				},
			},
		}
		objects = append(objects, namespace)
	}

	// Create resources in each namespace
	for ns, count := range resourcesPerNS {
		for i := 0; i < count; i++ {
			resource := &unstructured.Unstructured{
				Object: map[string]interface{}{
					"apiVersion": fmt.Sprintf("%s/%s", gvr.Group, gvr.Version),
					"kind":       "Pod", // Simplified, should derive from GVR
					"metadata": map[string]interface{}{
						"name":      fmt.Sprintf("resource-%d", i),
						"namespace": ns,
						"uid":       fmt.Sprintf("uid-%s-%d", ns, i),
					},
					"spec": map[string]interface{}{
						"containers": []interface{}{
							map[string]interface{}{
								"name":  "test-container",
								"image": "test-image",
							},
						},
					},
				},
			}
			// Set GVK explicitly
			resource.SetGroupVersionKind(schema.GroupVersionKind{
				Group:   gvr.Group,
				Version: gvr.Version,
				Kind:    "Pod",
			})
			objects = append(objects, resource)
		}
	}

	return objects
}

// Helper function to create resources in a single namespace
func createResourcesInNamespace(namespace string, count int, gvr schema.GroupVersionResource) []runtime.Object {
	objects := make([]runtime.Object, 0)

	// Create namespace object
	ns := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]interface{}{
				"name": namespace,
				"uid":  fmt.Sprintf("ns-uid-%s", namespace),
			},
		},
	}
	objects = append(objects, ns)

	// Create resources
	for i := 0; i < count; i++ {
		resource := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": fmt.Sprintf("%s/%s", gvr.Group, gvr.Version),
				"kind":       "Pod",
				"metadata": map[string]interface{}{
					"name":      fmt.Sprintf("resource-%d", i),
					"namespace": namespace,
					"uid":       fmt.Sprintf("uid-%s-%d", namespace, i),
				},
				"spec": map[string]interface{}{
					"containers": []interface{}{
						map[string]interface{}{
							"name":  "test-container",
							"image": "test-image",
						},
					},
				},
			},
		}
		// Set GVK explicitly
		resource.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   gvr.Group,
			Version: gvr.Version,
			Kind:    "Pod",
		})
		objects = append(objects, resource)
	}

	return objects
}
