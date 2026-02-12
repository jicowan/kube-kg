package k8sloader

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
)

// TestConvertToKubernetesResource_Pod tests conversion of a Pod resource
func TestConvertToKubernetesResource_Pod(t *testing.T) {
	// Create a sample Pod as unstructured
	pod := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name":              "test-pod",
				"namespace":         "default",
				"uid":               "pod-uid-123",
				"resourceVersion":   "12345",
				"creationTimestamp": "2024-01-15T10:30:00Z",
				"labels": map[string]interface{}{
					"app":  "test",
					"tier": "frontend",
				},
				"annotations": map[string]interface{}{
					"description": "test pod",
				},
			},
			"spec": map[string]interface{}{
				"containers": []interface{}{
					map[string]interface{}{
						"name":  "nginx",
						"image": "nginx:latest",
					},
				},
				"nodeName": "node-1",
			},
			"status": map[string]interface{}{
				"phase": "Running",
			},
		},
	}

	result, err := ConvertToKubernetesResource(pod)

	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify basic fields
	assert.Equal(t, "v1", result.APIVersion)
	assert.Equal(t, "Pod", result.Kind)
	assert.Equal(t, "test-pod", result.Metadata.Name)
	assert.Equal(t, "default", result.Metadata.Namespace)
	assert.Equal(t, "pod-uid-123", result.Metadata.UID)
	assert.Equal(t, "12345", result.Metadata.ResourceVersion)

	// Verify labels
	assert.Equal(t, "test", result.Metadata.Labels["app"])
	assert.Equal(t, "frontend", result.Metadata.Labels["tier"])

	// Verify annotations
	assert.Equal(t, "test pod", result.Metadata.Annotations["description"])

	// Verify spec is marshaled correctly
	require.NotNil(t, result.Spec)
	var spec map[string]interface{}
	err = json.Unmarshal(result.Spec, &spec)
	require.NoError(t, err)
	assert.Equal(t, "node-1", spec["nodeName"])

	// Verify status is marshaled correctly
	require.NotNil(t, result.Status)
	var status map[string]interface{}
	err = json.Unmarshal(result.Status, &status)
	require.NoError(t, err)
	assert.Equal(t, "Running", status["phase"])
}

// TestConvertToKubernetesResource_Deployment tests conversion of a Deployment resource
func TestConvertToKubernetesResource_Deployment(t *testing.T) {
	deployment := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata": map[string]interface{}{
				"name":      "test-deployment",
				"namespace": "production",
				"uid":       "deploy-uid-456",
			},
			"spec": map[string]interface{}{
				"replicas": int64(3),
				"selector": map[string]interface{}{
					"matchLabels": map[string]interface{}{
						"app": "myapp",
					},
				},
			},
			"status": map[string]interface{}{
				"availableReplicas": int64(3),
				"readyReplicas":     int64(3),
			},
		},
	}

	result, err := ConvertToKubernetesResource(deployment)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "apps/v1", result.APIVersion)
	assert.Equal(t, "Deployment", result.Kind)
	assert.Equal(t, "test-deployment", result.Metadata.Name)
	assert.Equal(t, "production", result.Metadata.Namespace)
}

// TestConvertToKubernetesResource_Service tests conversion of a Service resource
func TestConvertToKubernetesResource_Service(t *testing.T) {
	service := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Service",
			"metadata": map[string]interface{}{
				"name":      "test-service",
				"namespace": "default",
				"uid":       "svc-uid-789",
				"labels": map[string]interface{}{
					"app": "web",
				},
			},
			"spec": map[string]interface{}{
				"type": "ClusterIP",
				"ports": []interface{}{
					map[string]interface{}{
						"port":       int64(80),
						"targetPort": int64(8080),
					},
				},
			},
		},
	}

	result, err := ConvertToKubernetesResource(service)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "v1", result.APIVersion)
	assert.Equal(t, "Service", result.Kind)
	assert.Equal(t, "test-service", result.Metadata.Name)
	assert.Equal(t, "web", result.Metadata.Labels["app"])
}

// TestConvertToKubernetesResource_WithoutSpec tests conversion of a resource without spec
func TestConvertToKubernetesResource_WithoutSpec(t *testing.T) {
	resource := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]interface{}{
				"name": "test-namespace",
				"uid":  "ns-uid-111",
			},
		},
	}

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "v1", result.APIVersion)
	assert.Equal(t, "Namespace", result.Kind)
	assert.Equal(t, "test-namespace", result.Metadata.Name)
	assert.Nil(t, result.Spec) // No spec field
}

// TestConvertToKubernetesResource_WithoutStatus tests conversion of a resource without status
func TestConvertToKubernetesResource_WithoutStatus(t *testing.T) {
	resource := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata": map[string]interface{}{
				"name":      "test-config",
				"namespace": "default",
				"uid":       "cm-uid-222",
			},
			"data": map[string]interface{}{
				"key": "value",
			},
		},
	}

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "ConfigMap", result.Kind)
	assert.Nil(t, result.Status) // No status field
}

// TestConvertToKubernetesResource_EmptyMetadata tests conversion with minimal metadata
func TestConvertToKubernetesResource_EmptyMetadata(t *testing.T) {
	resource := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Pod",
			"metadata": map[string]interface{}{
				"name": "minimal-pod",
				"uid":  "pod-uid-333",
			},
		},
	}

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Equal(t, "minimal-pod", result.Metadata.Name)
	assert.Empty(t, result.Metadata.Namespace) // No namespace
	assert.Nil(t, result.Metadata.Labels)      // No labels
	assert.Nil(t, result.Metadata.Annotations) // No annotations
}

// TestConvertToKubernetesResource_WithOwnerReferences tests owner reference extraction
func TestConvertToKubernetesResource_WithOwnerReferences(t *testing.T) {
	trueVal := true
	pod := &unstructured.Unstructured{}
	pod.SetAPIVersion("v1")
	pod.SetKind("Pod")
	pod.SetName("owned-pod")
	pod.SetNamespace("default")
	pod.SetUID("pod-uid-444")
	pod.SetOwnerReferences([]metav1.OwnerReference{
		{
			APIVersion: "apps/v1",
			Kind:       "ReplicaSet",
			Name:       "my-replicaset",
			UID:        types.UID("rs-uid-555"),
			Controller: &trueVal,
		},
	})

	result, err := ConvertToKubernetesResource(pod)
	require.NoError(t, err)
	require.NotNil(t, result)

	require.Len(t, result.Metadata.OwnerReferences, 1)

	// Unmarshal the owner reference to verify
	var ownerRef metav1.OwnerReference
	err = json.Unmarshal(result.Metadata.OwnerReferences[0], &ownerRef)
	require.NoError(t, err)
	assert.Equal(t, "apps/v1", ownerRef.APIVersion)
	assert.Equal(t, "ReplicaSet", ownerRef.Kind)
	assert.Equal(t, "my-replicaset", ownerRef.Name)
	assert.Equal(t, types.UID("rs-uid-555"), ownerRef.UID)
	assert.True(t, *ownerRef.Controller)
}

// TestConvertToKubernetesResource_WithLabelsAndAnnotations tests label and annotation extraction
func TestConvertToKubernetesResource_WithLabelsAndAnnotations(t *testing.T) {
	resource := &unstructured.Unstructured{}
	resource.SetAPIVersion("v1")
	resource.SetKind("Service")
	resource.SetName("labeled-service")
	resource.SetNamespace("default")
	resource.SetUID("svc-uid-666")
	resource.SetLabels(map[string]string{
		"app":         "myapp",
		"environment": "production",
		"version":     "v1.2.3",
	})
	resource.SetAnnotations(map[string]string{
		"description":           "My service",
		"prometheus.io/scrape":  "true",
		"prometheus.io/port":    "9090",
		"kubectl.kubernetes.io": "last-applied-configuration",
	})

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify labels
	assert.Len(t, result.Metadata.Labels, 3)
	assert.Equal(t, "myapp", result.Metadata.Labels["app"])
	assert.Equal(t, "production", result.Metadata.Labels["environment"])
	assert.Equal(t, "v1.2.3", result.Metadata.Labels["version"])

	// Verify annotations
	assert.Len(t, result.Metadata.Annotations, 4)
	assert.Equal(t, "My service", result.Metadata.Annotations["description"])
	assert.Equal(t, "true", result.Metadata.Annotations["prometheus.io/scrape"])
}

// TestConvertToKubernetesResource_ComplexNestedStructure tests complex nested spec/status
func TestConvertToKubernetesResource_ComplexNestedStructure(t *testing.T) {
	resource := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "apps/v1",
			"kind":       "StatefulSet",
			"metadata": map[string]interface{}{
				"name":      "complex-statefulset",
				"namespace": "default",
				"uid":       "sts-uid-777",
			},
			"spec": map[string]interface{}{
				"replicas": int64(3),
				"template": map[string]interface{}{
					"metadata": map[string]interface{}{
						"labels": map[string]interface{}{
							"app": "database",
						},
					},
					"spec": map[string]interface{}{
						"containers": []interface{}{
							map[string]interface{}{
								"name":  "postgres",
								"image": "postgres:13",
								"env": []interface{}{
									map[string]interface{}{
										"name":  "POSTGRES_PASSWORD",
										"value": "secret",
									},
								},
							},
						},
					},
				},
			},
			"status": map[string]interface{}{
				"replicas":      int64(3),
				"readyReplicas": int64(3),
				"conditions": []interface{}{
					map[string]interface{}{
						"type":   "Ready",
						"status": "True",
					},
				},
			},
		},
	}

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify spec marshaling preserves nested structure
	var spec map[string]interface{}
	err = json.Unmarshal(result.Spec, &spec)
	require.NoError(t, err)
	// JSON unmarshaling converts numbers to float64
	assert.Equal(t, float64(3), spec["replicas"])

	template, ok := spec["template"].(map[string]interface{})
	require.True(t, ok)
	templateSpec, ok := template["spec"].(map[string]interface{})
	require.True(t, ok)
	containers, ok := templateSpec["containers"].([]interface{})
	require.True(t, ok)
	require.Len(t, containers, 1)

	// Verify status marshaling preserves nested structure
	var status map[string]interface{}
	err = json.Unmarshal(result.Status, &status)
	require.NoError(t, err)
	conditions, ok := status["conditions"].([]interface{})
	require.True(t, ok)
	require.Len(t, conditions, 1)
}

// TestConvertToKubernetesResource_NilInput tests error handling for nil input
func TestConvertToKubernetesResource_NilInput(t *testing.T) {
	result, err := ConvertToKubernetesResource(nil)
	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "nil")
}

// TestConvertToKubernetesResource_WithFinalizers tests finalizer extraction
func TestConvertToKubernetesResource_WithFinalizers(t *testing.T) {
	resource := &unstructured.Unstructured{}
	resource.SetAPIVersion("v1")
	resource.SetKind("Namespace")
	resource.SetName("test-namespace")
	resource.SetUID("ns-uid-888")
	resource.SetFinalizers([]string{
		"kubernetes",
		"custom-finalizer",
	})

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	assert.Len(t, result.Metadata.Finalizers, 2)
	assert.Equal(t, "kubernetes", result.Metadata.Finalizers[0])
	assert.Equal(t, "custom-finalizer", result.Metadata.Finalizers[1])
}

// TestConvertToKubernetesResource_WithCreationTimestamp tests timestamp conversion
func TestConvertToKubernetesResource_WithCreationTimestamp(t *testing.T) {
	now := time.Now().UTC()
	resource := &unstructured.Unstructured{}
	resource.SetAPIVersion("v1")
	resource.SetKind("Pod")
	resource.SetName("timestamped-pod")
	resource.SetUID("pod-uid-999")
	resource.SetCreationTimestamp(metav1.NewTime(now))

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	// Verify timestamp is preserved (within 1 second tolerance for rounding)
	assert.WithinDuration(t, now, result.Metadata.CreationTimestamp, time.Second)
}

// TestConvertToKubernetesResource_MultipleOwnerReferences tests multiple owner references
func TestConvertToKubernetesResource_MultipleOwnerReferences(t *testing.T) {
	trueVal := true
	falseVal := false
	resource := &unstructured.Unstructured{}
	resource.SetAPIVersion("v1")
	resource.SetKind("Pod")
	resource.SetName("multi-owned-pod")
	resource.SetUID("pod-uid-1000")
	resource.SetOwnerReferences([]metav1.OwnerReference{
		{
			APIVersion: "apps/v1",
			Kind:       "ReplicaSet",
			Name:       "rs-1",
			UID:        types.UID("rs-uid-1"),
			Controller: &trueVal,
		},
		{
			APIVersion: "v1",
			Kind:       "Service",
			Name:       "svc-1",
			UID:        types.UID("svc-uid-1"),
			Controller: &falseVal,
		},
	})

	result, err := ConvertToKubernetesResource(resource)
	require.NoError(t, err)
	require.NotNil(t, result)

	require.Len(t, result.Metadata.OwnerReferences, 2)

	// Verify first owner reference
	var ownerRef1 metav1.OwnerReference
	err = json.Unmarshal(result.Metadata.OwnerReferences[0], &ownerRef1)
	require.NoError(t, err)
	assert.Equal(t, "ReplicaSet", ownerRef1.Kind)
	assert.True(t, *ownerRef1.Controller)

	// Verify second owner reference
	var ownerRef2 metav1.OwnerReference
	err = json.Unmarshal(result.Metadata.OwnerReferences[1], &ownerRef2)
	require.NoError(t, err)
	assert.Equal(t, "Service", ownerRef2.Kind)
	assert.False(t, *ownerRef2.Controller)
}
