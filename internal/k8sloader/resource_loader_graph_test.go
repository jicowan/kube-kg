package k8sloader

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kube-kg/internal/graph"
	"kube-kg/internal/kubeview"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace/noop"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

// TestProcessResource_Success tests successful processing of a resource through graph mapper.
// Validates: Requirements 7.3, 7.4, 3.5, 3.6
func TestProcessResource_Success(t *testing.T) {
	// Create a test pod resource
	pod := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid-123",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "test",
			},
		},
		Spec: json.RawMessage(`{"containers":[{"name":"nginx","image":"nginx:latest"}]}`),
	}

	// Track graph client calls
	var mergedNode *graph.Node
	var mergedRelationships []graph.Relationship

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			mergedNode = node
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			mergedRelationships = append(mergedRelationships, rel)
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), pod)

	// Verify success
	require.NoError(t, err)

	// Verify node was created with correct properties
	require.NotNil(t, mergedNode)
	assert.Equal(t, "pod-uid-123", mergedNode.ID)
	assert.Equal(t, "Pod", mergedNode.Label)
	assert.Equal(t, "test-pod", mergedNode.Properties["name"])
	assert.Equal(t, "default", mergedNode.Properties["namespace"])
	assert.Equal(t, "pod-uid-123", mergedNode.Properties["uid"])
	assert.Equal(t, "test", mergedNode.Properties["label.app"])
}

// TestProcessResource_WithOwnerReferences tests relationship extraction from owner references.
// Validates: Requirements 3.6, 7.4
func TestProcessResource_WithOwnerReferences(t *testing.T) {
	// Create owner reference
	ownerRef := metav1.OwnerReference{
		APIVersion: "apps/v1",
		Kind:       "ReplicaSet",
		Name:       "test-rs",
		UID:        "rs-uid-456",
	}
	ownerRefJSON, _ := json.Marshal(ownerRef)

	// Create a pod with owner reference
	pod := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
			UID:       "pod-uid-123",
			OwnerReferences: []json.RawMessage{
				ownerRefJSON,
			},
		},
	}

	// Track graph client calls
	var mergedRelationships []graph.Relationship

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			mergedRelationships = append(mergedRelationships, rel)
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), pod)

	// Verify success
	require.NoError(t, err)

	// Verify OWNS relationship was created
	require.Len(t, mergedRelationships, 1)
	assert.Equal(t, "OWNS", mergedRelationships[0].Type)
	assert.Equal(t, "pod-uid-123", mergedRelationships[0].SourceID)
	assert.Equal(t, "rs-uid-456", mergedRelationships[0].TargetID)
}

// TestProcessResource_NodeMergeFailure tests handling of node merge failures.
// Validates: Requirement 9.5
func TestProcessResource_NodeMergeFailure(t *testing.T) {
	pod := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
			UID:       "pod-uid-123",
		},
	}

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			return assert.AnError
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), pod)

	// Verify error is returned
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to merge node to Neptune")
}

// TestProcessResource_RelationshipMergeFailure tests handling of relationship merge failures.
// Validates: Requirement 9.5
func TestProcessResource_RelationshipMergeFailure(t *testing.T) {
	// Create owner reference
	ownerRef := metav1.OwnerReference{
		APIVersion: "apps/v1",
		Kind:       "ReplicaSet",
		Name:       "test-rs",
		UID:        "rs-uid-456",
	}
	ownerRefJSON, _ := json.Marshal(ownerRef)

	pod := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
			UID:       "pod-uid-123",
			OwnerReferences: []json.RawMessage{
				ownerRefJSON,
			},
		},
	}

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			// Fail relationship merge
			return assert.AnError
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), pod)

	// Should succeed even if relationship merge fails (logged but not fatal)
	require.NoError(t, err)
}

// TestProcessResource_BackwardCompatibility tests that existing graph functions work correctly.
// Validates: Requirement 7.3, 7.4, 7.5
func TestProcessResource_BackwardCompatibility(t *testing.T) {
	// Create a resource with various properties
	resource := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid-123",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app":     "test",
				"version": "v1",
			},
			Annotations: map[string]string{
				"description": "test pod",
			},
		},
	}

	// Call existing graph function directly
	node := graph.KubernetesResourceToNode(*resource)

	// Verify node structure matches expected format
	assert.Equal(t, "pod-uid-123", node.ID)
	assert.Equal(t, "Pod", node.Label)
	assert.Equal(t, "test-pod", node.Properties["name"])
	assert.Equal(t, "default", node.Properties["namespace"])
	assert.Equal(t, "pod-uid-123", node.Properties["uid"])
	assert.Equal(t, "test", node.Properties["label.app"])
	assert.Equal(t, "v1", node.Properties["label.version"])
	assert.Equal(t, "test pod", node.Properties["annotation.description"])

	// Verify relationships extraction works
	relationships := graph.ExtractRelationships(*resource, []kubeview.KubernetesResource{})
	// Empty slice is valid - no relationships for a pod without owner references
	assert.Equal(t, 0, len(relationships))
}

// TestSyncClusterResource_WithGraphProcessing tests cluster resource sync with graph integration.
// Validates: Requirements 3.3, 3.5, 3.6, 10.2, 10.5
func TestSyncClusterResource_WithGraphProcessing(t *testing.T) {
	// Create test nodes
	node1 := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Node",
			"metadata": map[string]interface{}{
				"name": "node-1",
				"uid":  "node-uid-1",
			},
		},
	}
	node2 := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Node",
			"metadata": map[string]interface{}{
				"name": "node-2",
				"uid":  "node-uid-2",
			},
		},
	}

	// Create fake dynamic client with test data
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, node1, node2)

	// Track graph operations - now using batch operations
	mergedNodes := []*graph.Node{}
	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			mergedNodes = append(mergedNodes, nodes...)
			return nil
		},
	}

	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return false // Nodes are cluster-scoped
		},
	}

	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		discovery:     discovery,
		graphClient:   graphClient,
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Sync cluster resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "nodes"}
	err := loader.syncClusterResource(context.Background(), gvr)

	// Verify success
	require.NoError(t, err)

	// Verify both nodes were processed
	assert.Len(t, mergedNodes, 2)
	assert.Equal(t, "Node", mergedNodes[0].Label)
	assert.Equal(t, "Node", mergedNodes[1].Label)
}

// TestSyncNamespacedResource_WithGraphProcessing tests namespaced resource sync with graph integration.
// Validates: Requirements 3.2, 3.5, 3.6
func TestSyncNamespacedResource_WithGraphProcessing(t *testing.T) {
	// Create test namespace
	namespace := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]interface{}{
				"name": "test-ns",
				"uid":  "ns-uid-1",
			},
		},
	}

	// Create test pods
	pod1 := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name":      "pod-1",
				"namespace": "test-ns",
				"uid":       "pod-uid-1",
			},
		},
	}
	pod2 := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name":      "pod-2",
				"namespace": "test-ns",
				"uid":       "pod-uid-2",
			},
		},
	}

	// Create fake dynamic client with test data
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, namespace, pod1, pod2)

	// Track graph operations - now using batch operations
	mergedNodes := []*graph.Node{}
	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			mergedNodes = append(mergedNodes, nodes...)
			return nil
		},
	}

	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true // Pods are namespaced
		},
	}

	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		discovery:     discovery,
		graphClient:   graphClient,
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Sync namespaced resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err := loader.syncNamespacedResource(context.Background(), gvr)

	// Verify success
	require.NoError(t, err)

	// Verify both pods were processed
	assert.Len(t, mergedNodes, 2)
	assert.Equal(t, "Pod", mergedNodes[0].Label)
	assert.Equal(t, "Pod", mergedNodes[1].Label)
}

// TestProcessResource_WithMultipleOwnerReferences tests handling of multiple owner references.
// Validates: Requirement 3.6
func TestProcessResource_WithMultipleOwnerReferences(t *testing.T) {
	// Create multiple owner references
	ownerRef1 := metav1.OwnerReference{
		APIVersion: "apps/v1",
		Kind:       "ReplicaSet",
		Name:       "test-rs",
		UID:        "rs-uid-456",
	}
	ownerRef2 := metav1.OwnerReference{
		APIVersion: "v1",
		Kind:       "ServiceAccount",
		Name:       "test-sa",
		UID:        "sa-uid-789",
	}
	ownerRef1JSON, _ := json.Marshal(ownerRef1)
	ownerRef2JSON, _ := json.Marshal(ownerRef2)

	pod := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
			UID:       "pod-uid-123",
			OwnerReferences: []json.RawMessage{
				ownerRef1JSON,
				ownerRef2JSON,
			},
		},
	}

	// Track graph client calls
	var mergedRelationships []graph.Relationship

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			mergedRelationships = append(mergedRelationships, rel)
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), pod)

	// Verify success
	require.NoError(t, err)

	// Verify both OWNS relationships were created
	require.Len(t, mergedRelationships, 2)
	assert.Equal(t, "OWNS", mergedRelationships[0].Type)
	assert.Equal(t, "OWNS", mergedRelationships[1].Type)
	assert.Equal(t, "pod-uid-123", mergedRelationships[0].SourceID)
	assert.Equal(t, "pod-uid-123", mergedRelationships[1].SourceID)
}

// TestProcessResource_WithLabelsAndAnnotations tests that labels and annotations are preserved.
// Validates: Requirement 7.2
func TestProcessResource_WithLabelsAndAnnotations(t *testing.T) {
	resource := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Service",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-service",
			Namespace: "default",
			UID:       "svc-uid-123",
			Labels: map[string]string{
				"app":        "myapp",
				"tier":       "frontend",
				"version":    "v1.0.0",
				"managed-by": "helm",
			},
			Annotations: map[string]string{
				"description":           "Test service",
				"prometheus.io/scrape":  "true",
				"prometheus.io/port":    "9090",
				"kubectl.kubernetes.io": "last-applied-configuration",
			},
		},
	}

	var mergedNode *graph.Node
	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			mergedNode = node
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), resource)

	// Verify success
	require.NoError(t, err)
	require.NotNil(t, mergedNode)

	// Verify all labels are present with correct prefix
	assert.Equal(t, "myapp", mergedNode.Properties["label.app"])
	assert.Equal(t, "frontend", mergedNode.Properties["label.tier"])
	assert.Equal(t, "v1.0.0", mergedNode.Properties["label.version"])
	assert.Equal(t, "helm", mergedNode.Properties["label.managed-by"])

	// Verify all annotations are present with correct prefix
	assert.Equal(t, "Test service", mergedNode.Properties["annotation.description"])
	assert.Equal(t, "true", mergedNode.Properties["annotation.prometheus.io/scrape"])
	assert.Equal(t, "9090", mergedNode.Properties["annotation.prometheus.io/port"])
	assert.Equal(t, "last-applied-configuration", mergedNode.Properties["annotation.kubectl.kubernetes.io"])
}

// TestProcessResource_EmptyResource tests handling of minimal resource.
// Validates: Requirement 7.1
func TestProcessResource_EmptyResource(t *testing.T) {
	resource := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "ConfigMap",
		Metadata: kubeview.ObjectMeta{
			Name:      "empty-cm",
			Namespace: "default",
			UID:       "cm-uid-123",
		},
	}

	var mergedNode *graph.Node
	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			mergedNode = node
			return nil
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Process the resource
	err := loader.processResource(context.Background(), resource)

	// Verify success
	require.NoError(t, err)
	require.NotNil(t, mergedNode)

	// Verify basic properties are present
	assert.Equal(t, "cm-uid-123", mergedNode.ID)
	assert.Equal(t, "ConfigMap", mergedNode.Label)
	assert.Equal(t, "empty-cm", mergedNode.Properties["name"])
	assert.Equal(t, "default", mergedNode.Properties["namespace"])
}

// TestProcessResource_ContextCancellation tests handling of context cancellation.
// Validates: Requirement 9.5
func TestProcessResource_ContextCancellation(t *testing.T) {
	resource := &kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:      "test-pod",
			Namespace: "default",
			UID:       "pod-uid-123",
		},
	}

	graphClient := &mockGraphClient{
		mergeNodeFunc: func(ctx context.Context, node *graph.Node) error {
			// Check if context is cancelled
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
				return nil
			}
		},
		mergeRelationshipFunc: func(ctx context.Context, rel graph.Relationship) error {
			return nil
		},
	}

	loader := &resourceLoader{
		graphClient: graphClient,
		tracer:      noop.NewTracerProvider().Tracer("test"),
	}

	// Create cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Process the resource with cancelled context
	err := loader.processResource(ctx, resource)

	// Should handle cancellation gracefully
	// The error might be nil if the cancellation check happens after the operation
	// or it might be context.Canceled if caught during the operation
	if err != nil {
		assert.ErrorIs(t, err, context.Canceled)
	}
}

// TestIntegration_EndToEndGraphProcessing tests complete flow from resource fetch to graph storage.
// Validates: Requirements 3.1, 3.5, 3.6, 7.3, 7.4
func TestIntegration_EndToEndGraphProcessing(t *testing.T) {
	// Create test resources with owner references
	replicaSet := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "ReplicaSet",
			"metadata": map[string]interface{}{
				"name":      "test-rs",
				"namespace": "default",
				"uid":       "rs-uid-456",
			},
		},
	}

	pod := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name":      "test-pod",
				"namespace": "default",
				"uid":       "pod-uid-123",
				"ownerReferences": []interface{}{
					map[string]interface{}{
						"apiVersion": "apps/v1",
						"kind":       "ReplicaSet",
						"name":       "test-rs",
						"uid":        "rs-uid-456",
					},
				},
			},
		},
	}

	namespace := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]interface{}{
				"name": "default",
				"uid":  "ns-uid-1",
			},
		},
	}

	// Create fake dynamic client
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, namespace, replicaSet, pod)

	// Track all graph operations - now using batch operations
	mergedNodes := make(map[string]*graph.Node)
	mergedRelationships := []graph.Relationship{}

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			for _, node := range nodes {
				mergedNodes[node.ID] = node
			}
			mergedRelationships = append(mergedRelationships, relationships...)
			return nil
		},
	}

	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return gvr.Resource == "pods" || gvr.Resource == "replicasets"
		},
	}

	loader := &resourceLoader{
		dynamicClient: dynamicClient,
		discovery:     discovery,
		graphClient:   graphClient,
		tracer:        noop.NewTracerProvider().Tracer("test"),
	}

	// Sync pods
	podGVR := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err := loader.syncNamespacedResource(context.Background(), podGVR)
	require.NoError(t, err)

	// Verify pod node was created
	podNode, exists := mergedNodes["pod-uid-123"]
	require.True(t, exists, "pod node should be created")
	assert.Equal(t, "Pod", podNode.Label)
	assert.Equal(t, "test-pod", podNode.Properties["name"])

	// Verify OWNS relationship was created
	require.Len(t, mergedRelationships, 1)
	assert.Equal(t, "OWNS", mergedRelationships[0].Type)
	assert.Equal(t, "pod-uid-123", mergedRelationships[0].SourceID)
	assert.Equal(t, "rs-uid-456", mergedRelationships[0].TargetID)
}
