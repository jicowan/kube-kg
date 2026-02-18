package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Helper function to create a test resource
func createTestResource(kind, name, namespace, uid string) kubeview.KubernetesResource {
	return kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       kind,
		Metadata: kubeview.ObjectMeta{
			Name:              name,
			Namespace:         namespace,
			UID:               uid,
			CreationTimestamp: time.Now(),
			Labels:            make(map[string]string),
			Annotations:       make(map[string]string),
		},
	}
}

// Helper function to add owner reference to a resource
func addOwnerReference(resource *kubeview.KubernetesResource, ownerKind, ownerName, ownerUID string) {
	ownerRef := map[string]interface{}{
		"apiVersion": "apps/v1",
		"kind":       ownerKind,
		"name":       ownerName,
		"uid":        ownerUID,
	}
	ownerRefJSON, _ := json.Marshal(ownerRef)
	resource.Metadata.OwnerReferences = append(resource.Metadata.OwnerReferences, ownerRefJSON)
}

// Helper function to set service selector
func setServiceSelector(resource *kubeview.KubernetesResource, selector map[string]string) {
	spec := map[string]interface{}{
		"selector": selector,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

// Helper function to add pod volumes
func setPodVolumes(resource *kubeview.KubernetesResource, configMaps, secrets []string) {
	volumes := []map[string]interface{}{}

	for _, cm := range configMaps {
		volumes = append(volumes, map[string]interface{}{
			"name": "vol-" + cm,
			"configMap": map[string]interface{}{
				"name": cm,
			},
		})
	}

	for _, secret := range secrets {
		volumes = append(volumes, map[string]interface{}{
			"name": "vol-" + secret,
			"secret": map[string]interface{}{
				"secretName": secret,
			},
		})
	}

	spec := map[string]interface{}{
		"volumes": volumes,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

// Helper function to set pod nodeName
func setPodNodeName(resource *kubeview.KubernetesResource, nodeName string) {
	spec := map[string]interface{}{
		"nodeName": nodeName,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

// Helper function to set pod serviceAccountName
func setPodServiceAccountName(resource *kubeview.KubernetesResource, serviceAccountName string) {
	spec := map[string]interface{}{
		"serviceAccountName": serviceAccountName,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

// Helper function to set PVC volumeName
func setPVCVolumeName(resource *kubeview.KubernetesResource, volumeName string) {
	spec := map[string]interface{}{
		"volumeName": volumeName,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

func TestNewRelationshipExtractor(t *testing.T) {
	resources := []kubeview.KubernetesResource{
		createTestResource("Pod", "pod1", "default", "pod1-uid"),
		createTestResource("Service", "svc1", "default", "svc1-uid"),
	}

	extractor := NewRelationshipExtractor(resources)

	assert.NotNil(t, extractor)
	assert.Len(t, extractor.resourceIndex, 2)
	assert.Contains(t, extractor.resourceIndex, "pod1-uid")
	assert.Contains(t, extractor.resourceIndex, "svc1-uid")
}

func TestExtractOwnerReferences(t *testing.T) {
	t.Run("single owner reference", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		addOwnerReference(&pod, "ReplicaSet", "test-rs", "rs-uid")

		replicaSet := createTestResource("ReplicaSet", "test-rs", "default", "rs-uid")
		resources := []kubeview.KubernetesResource{pod, replicaSet}

		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractOwnerReferences(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "rs-uid", relationships[0].TargetID)
		assert.Equal(t, "OWNS", relationships[0].Type)
	})

	t.Run("multiple owner references", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		addOwnerReference(&pod, "ReplicaSet", "test-rs", "rs-uid")
		addOwnerReference(&pod, "Job", "test-job", "job-uid")

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractOwnerReferences(pod)

		require.Len(t, relationships, 2)
		assert.Equal(t, "OWNS", relationships[0].Type)
		assert.Equal(t, "OWNS", relationships[1].Type)
	})

	t.Run("no owner references", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractOwnerReferences(pod)

		assert.Empty(t, relationships)
	})

	t.Run("invalid owner reference JSON", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Metadata.OwnerReferences = []json.RawMessage{
			json.RawMessage(`{invalid json}`),
		}

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractOwnerReferences(pod)

		// Should skip invalid owner references
		assert.Empty(t, relationships)
	})
}

func TestExtractServiceSelectors(t *testing.T) {
	t.Run("service selects matching pod", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{
			"app": "nginx",
		})

		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Metadata.Labels["app"] = "nginx"

		resources := []kubeview.KubernetesResource{service, pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		require.Len(t, relationships, 1)
		assert.Equal(t, "svc-uid", relationships[0].SourceID)
		assert.Equal(t, "pod-uid", relationships[0].TargetID)
		assert.Equal(t, "SELECTS", relationships[0].Type)
	})

	t.Run("service selects multiple pods", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{
			"app": "nginx",
		})

		pod1 := createTestResource("Pod", "pod1", "default", "pod1-uid")
		pod1.Metadata.Labels["app"] = "nginx"

		pod2 := createTestResource("Pod", "pod2", "default", "pod2-uid")
		pod2.Metadata.Labels["app"] = "nginx"

		resources := []kubeview.KubernetesResource{service, pod1, pod2}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		require.Len(t, relationships, 2)
		assert.Equal(t, "SELECTS", relationships[0].Type)
		assert.Equal(t, "SELECTS", relationships[1].Type)
	})

	t.Run("service with multiple selector labels", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{
			"app":  "nginx",
			"tier": "frontend",
		})

		pod1 := createTestResource("Pod", "pod1", "default", "pod1-uid")
		pod1.Metadata.Labels["app"] = "nginx"
		pod1.Metadata.Labels["tier"] = "frontend"

		pod2 := createTestResource("Pod", "pod2", "default", "pod2-uid")
		pod2.Metadata.Labels["app"] = "nginx"
		// Missing "tier" label

		resources := []kubeview.KubernetesResource{service, pod1, pod2}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		// Only pod1 should match (has both labels)
		require.Len(t, relationships, 1)
		assert.Equal(t, "pod1-uid", relationships[0].TargetID)
	})

	t.Run("service in different namespace", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "namespace1", "svc-uid")
		setServiceSelector(&service, map[string]string{
			"app": "nginx",
		})

		pod := createTestResource("Pod", "test-pod", "namespace2", "pod-uid")
		pod.Metadata.Labels["app"] = "nginx"

		resources := []kubeview.KubernetesResource{service, pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		// Should not select pod in different namespace
		assert.Empty(t, relationships)
	})

	t.Run("service with no selector", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{})

		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")

		resources := []kubeview.KubernetesResource{service, pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		assert.Empty(t, relationships)
	})

	t.Run("service with invalid spec", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		service.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{service}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		assert.Empty(t, relationships)
	})
}

func TestExtractVolumeMounts(t *testing.T) {
	t.Run("pod mounts configmap", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, []string{"test-cm"}, nil)

		configMap := createTestResource("ConfigMap", "test-cm", "default", "cm-uid")

		resources := []kubeview.KubernetesResource{pod, configMap}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "cm-uid", relationships[0].TargetID)
		assert.Equal(t, "MOUNTS", relationships[0].Type)
	})

	t.Run("pod mounts secret", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, nil, []string{"test-secret"})

		secret := createTestResource("Secret", "test-secret", "default", "secret-uid")

		resources := []kubeview.KubernetesResource{pod, secret}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "secret-uid", relationships[0].TargetID)
		assert.Equal(t, "MOUNTS", relationships[0].Type)
	})

	t.Run("pod mounts multiple volumes", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, []string{"cm1", "cm2"}, []string{"secret1"})

		cm1 := createTestResource("ConfigMap", "cm1", "default", "cm1-uid")
		cm2 := createTestResource("ConfigMap", "cm2", "default", "cm2-uid")
		secret1 := createTestResource("Secret", "secret1", "default", "secret1-uid")

		resources := []kubeview.KubernetesResource{pod, cm1, cm2, secret1}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		require.Len(t, relationships, 3)
		assert.Equal(t, "MOUNTS", relationships[0].Type)
		assert.Equal(t, "MOUNTS", relationships[1].Type)
		assert.Equal(t, "MOUNTS", relationships[2].Type)
	})

	t.Run("pod mounts non-existent configmap", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, []string{"non-existent-cm"}, nil)

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		// Should not create relationship if target doesn't exist
		assert.Empty(t, relationships)
	})

	t.Run("pod with no volumes", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, nil, nil)

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		assert.Empty(t, relationships)
	})

	t.Run("pod with invalid spec", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		assert.Empty(t, relationships)
	})

	t.Run("configmap in different namespace", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "namespace1", "pod-uid")
		setPodVolumes(&pod, []string{"test-cm"}, nil)

		configMap := createTestResource("ConfigMap", "test-cm", "namespace2", "cm-uid")

		resources := []kubeview.KubernetesResource{pod, configMap}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		// Should not mount configmap from different namespace
		assert.Empty(t, relationships)
	})
}

func TestExtractRunsOnRelationship(t *testing.T) {
	t.Run("pod runs on node", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodNodeName(&pod, "node-1")

		node := createTestResource("Node", "node-1", "", "node-uid")

		resources := []kubeview.KubernetesResource{pod, node}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRunsOnRelationship(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "node-uid", relationships[0].TargetID)
		assert.Equal(t, "RUNS_ON", relationships[0].Type)
	})

	t.Run("pod without nodeName", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodNodeName(&pod, "")

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRunsOnRelationship(pod)

		// Pod not scheduled yet, no relationship
		assert.Empty(t, relationships)
	})

	t.Run("pod with non-existent node", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodNodeName(&pod, "non-existent-node")

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRunsOnRelationship(pod)

		// Node doesn't exist, no relationship created
		assert.Empty(t, relationships)
	})

	t.Run("pod with invalid spec", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRunsOnRelationship(pod)

		assert.Empty(t, relationships)
	})

	t.Run("multiple pods on same node", func(t *testing.T) {
		pod1 := createTestResource("Pod", "pod1", "default", "pod1-uid")
		setPodNodeName(&pod1, "node-1")

		pod2 := createTestResource("Pod", "pod2", "default", "pod2-uid")
		setPodNodeName(&pod2, "node-1")

		node := createTestResource("Node", "node-1", "", "node-uid")

		resources := []kubeview.KubernetesResource{pod1, pod2, node}
		extractor := NewRelationshipExtractor(resources)

		relationships1 := extractor.extractRunsOnRelationship(pod1)
		relationships2 := extractor.extractRunsOnRelationship(pod2)

		require.Len(t, relationships1, 1)
		require.Len(t, relationships2, 1)
		assert.Equal(t, "node-uid", relationships1[0].TargetID)
		assert.Equal(t, "node-uid", relationships2[0].TargetID)
	})

	t.Run("pod with nodeName in spec with other fields", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		// Set spec with nodeName and other fields
		spec := map[string]interface{}{
			"nodeName": "node-1",
			"containers": []map[string]interface{}{
				{"name": "nginx", "image": "nginx:latest"},
			},
		}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		node := createTestResource("Node", "node-1", "", "node-uid")

		resources := []kubeview.KubernetesResource{pod, node}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRunsOnRelationship(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "node-uid", relationships[0].TargetID)
		assert.Equal(t, "RUNS_ON", relationships[0].Type)
	})
}

func TestExtractUsesRelationship(t *testing.T) {
	t.Run("pod uses explicit service account", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodServiceAccountName(&pod, "my-service-account")

		serviceAccount := createTestResource("ServiceAccount", "my-service-account", "default", "sa-uid")

		resources := []kubeview.KubernetesResource{pod, serviceAccount}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "sa-uid", relationships[0].TargetID)
		assert.Equal(t, "USES", relationships[0].Type)
	})

	t.Run("pod uses default service account when not specified", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodServiceAccountName(&pod, "")

		defaultSA := createTestResource("ServiceAccount", "default", "default", "default-sa-uid")

		resources := []kubeview.KubernetesResource{pod, defaultSA}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "default-sa-uid", relationships[0].TargetID)
		assert.Equal(t, "USES", relationships[0].Type)
	})

	t.Run("pod with non-existent service account", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodServiceAccountName(&pod, "non-existent-sa")

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		// ServiceAccount doesn't exist, no relationship created
		assert.Empty(t, relationships)
	})

	t.Run("pod with invalid spec", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		assert.Empty(t, relationships)
	})

	t.Run("multiple pods using same service account", func(t *testing.T) {
		pod1 := createTestResource("Pod", "pod1", "default", "pod1-uid")
		setPodServiceAccountName(&pod1, "shared-sa")

		pod2 := createTestResource("Pod", "pod2", "default", "pod2-uid")
		setPodServiceAccountName(&pod2, "shared-sa")

		serviceAccount := createTestResource("ServiceAccount", "shared-sa", "default", "sa-uid")

		resources := []kubeview.KubernetesResource{pod1, pod2, serviceAccount}
		extractor := NewRelationshipExtractor(resources)

		relationships1 := extractor.extractUsesRelationship(pod1)
		relationships2 := extractor.extractUsesRelationship(pod2)

		require.Len(t, relationships1, 1)
		require.Len(t, relationships2, 1)
		assert.Equal(t, "sa-uid", relationships1[0].TargetID)
		assert.Equal(t, "sa-uid", relationships2[0].TargetID)
	})

	t.Run("service account in different namespace", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "namespace1", "pod-uid")
		setPodServiceAccountName(&pod, "my-sa")

		serviceAccount := createTestResource("ServiceAccount", "my-sa", "namespace2", "sa-uid")

		resources := []kubeview.KubernetesResource{pod, serviceAccount}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		// ServiceAccount must be in same namespace as Pod
		assert.Empty(t, relationships)
	})

	t.Run("pod with serviceAccountName in spec with other fields", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		// Set spec with serviceAccountName and other fields
		spec := map[string]interface{}{
			"serviceAccountName": "my-sa",
			"nodeName":           "node-1",
			"containers": []map[string]interface{}{
				{"name": "nginx", "image": "nginx:latest"},
			},
		}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		serviceAccount := createTestResource("ServiceAccount", "my-sa", "default", "sa-uid")

		resources := []kubeview.KubernetesResource{pod, serviceAccount}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pod-uid", relationships[0].SourceID)
		assert.Equal(t, "sa-uid", relationships[0].TargetID)
		assert.Equal(t, "USES", relationships[0].Type)
	})

	t.Run("pod without spec defaults to default service account", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		// Set empty spec (no serviceAccountName field)
		spec := map[string]interface{}{}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		defaultSA := createTestResource("ServiceAccount", "default", "default", "default-sa-uid")

		resources := []kubeview.KubernetesResource{pod, defaultSA}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractUsesRelationship(pod)

		// Should default to "default" ServiceAccount
		require.Len(t, relationships, 1)
		assert.Equal(t, "default-sa-uid", relationships[0].TargetID)
	})
}

// Helper function to set Ingress rules
func setIngressRules(resource *kubeview.KubernetesResource, serviceNames []string) {
	rules := []map[string]interface{}{}

	for _, serviceName := range serviceNames {
		rules = append(rules, map[string]interface{}{
			"http": map[string]interface{}{
				"paths": []map[string]interface{}{
					{
						"path":     "/",
						"pathType": "Prefix",
						"backend": map[string]interface{}{
							"service": map[string]interface{}{
								"name": serviceName,
								"port": map[string]interface{}{
									"number": 80,
								},
							},
						},
					},
				},
			},
		})
	}

	spec := map[string]interface{}{
		"rules": rules,
	}
	specJSON, _ := json.Marshal(spec)
	resource.Spec = specJSON
}

func TestExtractRoutesToRelationship(t *testing.T) {
	t.Run("ingress routes to single service", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		setIngressRules(&ingress, []string{"backend-service"})

		service := createTestResource("Service", "backend-service", "default", "service-uid")

		resources := []kubeview.KubernetesResource{ingress, service}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		require.Len(t, relationships, 1)
		assert.Equal(t, "ingress-uid", relationships[0].SourceID)
		assert.Equal(t, "service-uid", relationships[0].TargetID)
		assert.Equal(t, "ROUTES_TO", relationships[0].Type)
	})

	t.Run("ingress routes to multiple services", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		setIngressRules(&ingress, []string{"service1", "service2", "service3"})

		service1 := createTestResource("Service", "service1", "default", "service1-uid")
		service2 := createTestResource("Service", "service2", "default", "service2-uid")
		service3 := createTestResource("Service", "service3", "default", "service3-uid")

		resources := []kubeview.KubernetesResource{ingress, service1, service2, service3}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		require.Len(t, relationships, 3)
		assert.Equal(t, "ROUTES_TO", relationships[0].Type)
		assert.Equal(t, "ROUTES_TO", relationships[1].Type)
		assert.Equal(t, "ROUTES_TO", relationships[2].Type)
	})

	t.Run("ingress with multiple paths to same service", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		// Set spec with multiple paths pointing to the same service
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{
				{
					"http": map[string]interface{}{
						"paths": []map[string]interface{}{
							{
								"path":     "/api",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "backend-service",
										"port": map[string]interface{}{
											"number": 80,
										},
									},
								},
							},
							{
								"path":     "/admin",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "backend-service",
										"port": map[string]interface{}{
											"number": 8080,
										},
									},
								},
							},
						},
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		service := createTestResource("Service", "backend-service", "default", "service-uid")

		resources := []kubeview.KubernetesResource{ingress, service}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		// Should create one relationship per path with path-specific metadata for Graph RAG
		require.Len(t, relationships, 2)

		// Verify first path /api
		assert.Equal(t, "ingress-uid", relationships[0].SourceID)
		assert.Equal(t, "service-uid", relationships[0].TargetID)
		assert.Equal(t, "ROUTES_TO", relationships[0].Type)
		assert.Equal(t, "/api", relationships[0].Properties["path"])
		assert.Equal(t, 80, relationships[0].Properties["port_number"])

		// Verify second path /admin
		assert.Equal(t, "ingress-uid", relationships[1].SourceID)
		assert.Equal(t, "service-uid", relationships[1].TargetID)
		assert.Equal(t, "ROUTES_TO", relationships[1].Type)
		assert.Equal(t, "/admin", relationships[1].Properties["path"])
		assert.Equal(t, 8080, relationships[1].Properties["port_number"])
	})

	t.Run("ingress with non-existent service", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		setIngressRules(&ingress, []string{"non-existent-service"})

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		// Should not create relationship if target service doesn't exist
		assert.Empty(t, relationships)
	})

	t.Run("ingress with no rules", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		assert.Empty(t, relationships)
	})

	t.Run("ingress with invalid spec", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		ingress.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		assert.Empty(t, relationships)
	})

	t.Run("service in different namespace", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "namespace1", "ingress-uid")
		setIngressRules(&ingress, []string{"backend-service"})

		service := createTestResource("Service", "backend-service", "namespace2", "service-uid")

		resources := []kubeview.KubernetesResource{ingress, service}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		// Should not route to service in different namespace
		assert.Empty(t, relationships)
	})

	t.Run("ingress with rule without http", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{
				{
					"host": "example.com",
					// No http field
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		assert.Empty(t, relationships)
	})

	t.Run("ingress with path without service backend", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{
				{
					"http": map[string]interface{}{
						"paths": []map[string]interface{}{
							{
								"path":     "/",
								"pathType": "Prefix",
								"backend":  map[string]interface{}{
									// No service field (could be a resource backend)
								},
							},
						},
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		assert.Empty(t, relationships)
	})

	t.Run("ingress with empty service name", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{
				{
					"http": map[string]interface{}{
						"paths": []map[string]interface{}{
							{
								"path":     "/",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "",
										"port": map[string]interface{}{
											"number": 80,
										},
									},
								},
							},
						},
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		resources := []kubeview.KubernetesResource{ingress}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		assert.Empty(t, relationships)
	})

	t.Run("ingress with multiple rules and mixed services", func(t *testing.T) {
		ingress := createTestResource("Ingress", "test-ingress", "default", "ingress-uid")
		spec := map[string]interface{}{
			"rules": []map[string]interface{}{
				{
					"host": "api.example.com",
					"http": map[string]interface{}{
						"paths": []map[string]interface{}{
							{
								"path":     "/v1",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "api-v1",
										"port": map[string]interface{}{
											"number": 80,
										},
									},
								},
							},
							{
								"path":     "/v2",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "api-v2",
										"port": map[string]interface{}{
											"number": 80,
										},
									},
								},
							},
						},
					},
				},
				{
					"host": "admin.example.com",
					"http": map[string]interface{}{
						"paths": []map[string]interface{}{
							{
								"path":     "/",
								"pathType": "Prefix",
								"backend": map[string]interface{}{
									"service": map[string]interface{}{
										"name": "admin-service",
										"port": map[string]interface{}{
											"number": 8080,
										},
									},
								},
							},
						},
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		ingress.Spec = specJSON

		apiV1 := createTestResource("Service", "api-v1", "default", "api-v1-uid")
		apiV2 := createTestResource("Service", "api-v2", "default", "api-v2-uid")
		adminService := createTestResource("Service", "admin-service", "default", "admin-uid")

		resources := []kubeview.KubernetesResource{ingress, apiV1, apiV2, adminService}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractRoutesToRelationship(ingress)

		require.Len(t, relationships, 3)

		// Verify all relationships are ROUTES_TO type
		for _, rel := range relationships {
			assert.Equal(t, "ROUTES_TO", rel.Type)
			assert.Equal(t, "ingress-uid", rel.SourceID)
		}

		// Verify all three services are referenced
		targetUIDs := make(map[string]bool)
		for _, rel := range relationships {
			targetUIDs[rel.TargetID] = true
		}
		assert.True(t, targetUIDs["api-v1-uid"])
		assert.True(t, targetUIDs["api-v2-uid"])
		assert.True(t, targetUIDs["admin-uid"])
	})
}

func TestExtractAll(t *testing.T) {
	t.Run("extract all relationship types from pod", func(t *testing.T) {
		// Create a pod with owner reference, volumes, nodeName, and serviceAccountName
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Metadata.Labels["app"] = "nginx"
		addOwnerReference(&pod, "ReplicaSet", "test-rs", "rs-uid")

		// Set spec with volumes, nodeName, and serviceAccountName
		spec := map[string]interface{}{
			"nodeName":           "node-1",
			"serviceAccountName": "my-sa",
			"volumes": []map[string]interface{}{
				{
					"name": "vol-test-cm",
					"configMap": map[string]interface{}{
						"name": "test-cm",
					},
				},
				{
					"name": "vol-test-secret",
					"secret": map[string]interface{}{
						"secretName": "test-secret",
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		// Create related resources
		replicaSet := createTestResource("ReplicaSet", "test-rs", "default", "rs-uid")
		configMap := createTestResource("ConfigMap", "test-cm", "default", "cm-uid")
		secret := createTestResource("Secret", "test-secret", "default", "secret-uid")
		node := createTestResource("Node", "node-1", "", "node-uid")
		serviceAccount := createTestResource("ServiceAccount", "my-sa", "default", "sa-uid")

		resources := []kubeview.KubernetesResource{pod, replicaSet, configMap, secret, node, serviceAccount}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(pod)

		// Should have 1 OWNS + 2 MOUNTS + 1 RUNS_ON + 1 USES = 5 relationships
		require.Len(t, relationships, 5)

		// Check relationship types
		types := make(map[string]int)
		for _, rel := range relationships {
			types[rel.Type]++
		}
		assert.Equal(t, 1, types["OWNS"])
		assert.Equal(t, 2, types["MOUNTS"])
		assert.Equal(t, 1, types["RUNS_ON"])
		assert.Equal(t, 1, types["USES"])
	})

	t.Run("extract all relationship types from service", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{"app": "nginx"})

		pod1 := createTestResource("Pod", "pod1", "default", "pod1-uid")
		pod1.Metadata.Labels["app"] = "nginx"

		pod2 := createTestResource("Pod", "pod2", "default", "pod2-uid")
		pod2.Metadata.Labels["app"] = "nginx"

		resources := []kubeview.KubernetesResource{service, pod1, pod2}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(service)

		// Should have 2 SELECTS relationships
		require.Len(t, relationships, 2)
		assert.Equal(t, "SELECTS", relationships[0].Type)
		assert.Equal(t, "SELECTS", relationships[1].Type)
	})

	t.Run("pod without nodeName still extracts other relationships", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		addOwnerReference(&pod, "ReplicaSet", "test-rs", "rs-uid")

		// Set spec with volumes and serviceAccountName but no nodeName
		spec := map[string]interface{}{
			"serviceAccountName": "my-sa",
			"volumes": []map[string]interface{}{
				{
					"name": "vol-test-cm",
					"configMap": map[string]interface{}{
						"name": "test-cm",
					},
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		replicaSet := createTestResource("ReplicaSet", "test-rs", "default", "rs-uid")
		configMap := createTestResource("ConfigMap", "test-cm", "default", "cm-uid")
		serviceAccount := createTestResource("ServiceAccount", "my-sa", "default", "sa-uid")

		resources := []kubeview.KubernetesResource{pod, replicaSet, configMap, serviceAccount}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(pod)

		// Should have 1 OWNS + 1 MOUNTS + 1 USES = 3 relationships (no RUNS_ON)
		require.Len(t, relationships, 3)

		types := make(map[string]int)
		for _, rel := range relationships {
			types[rel.Type]++
		}
		assert.Equal(t, 1, types["OWNS"])
		assert.Equal(t, 1, types["MOUNTS"])
		assert.Equal(t, 0, types["RUNS_ON"])
		assert.Equal(t, 1, types["USES"])
	})
}

func TestExtractRelationshipsFromResources(t *testing.T) {
	// Create a complete scenario with multiple resources
	deployment := createTestResource("Deployment", "test-deploy", "default", "deploy-uid")

	replicaSet := createTestResource("ReplicaSet", "test-rs", "default", "rs-uid")
	addOwnerReference(&replicaSet, "Deployment", "test-deploy", "deploy-uid")

	pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
	pod.Metadata.Labels["app"] = "nginx"
	addOwnerReference(&pod, "ReplicaSet", "test-rs", "rs-uid")

	// Set spec with volumes, nodeName, and serviceAccountName
	spec := map[string]interface{}{
		"nodeName":           "node-1",
		"serviceAccountName": "my-sa",
		"volumes": []map[string]interface{}{
			{
				"name": "vol-test-cm",
				"configMap": map[string]interface{}{
					"name": "test-cm",
				},
			},
		},
	}
	specJSON, _ := json.Marshal(spec)
	pod.Spec = specJSON

	service := createTestResource("Service", "test-svc", "default", "svc-uid")
	setServiceSelector(&service, map[string]string{"app": "nginx"})

	configMap := createTestResource("ConfigMap", "test-cm", "default", "cm-uid")
	node := createTestResource("Node", "node-1", "", "node-uid")
	serviceAccount := createTestResource("ServiceAccount", "my-sa", "default", "sa-uid")

	resources := []kubeview.KubernetesResource{deployment, replicaSet, pod, service, configMap, node, serviceAccount}
	relationships := ExtractRelationshipsFromResources(resources)

	// Expected relationships:
	// - ReplicaSet -> Deployment (OWNS)
	// - Pod -> ReplicaSet (OWNS)
	// - Pod -> ConfigMap (MOUNTS)
	// - Pod -> Node (RUNS_ON)
	// - Pod -> ServiceAccount (USES)
	// - Service -> Pod (SELECTS)
	require.Len(t, relationships, 6)

	// Count by type
	types := make(map[string]int)
	for _, rel := range relationships {
		types[rel.Type]++
	}
	assert.Equal(t, 2, types["OWNS"])
	assert.Equal(t, 1, types["MOUNTS"])
	assert.Equal(t, 1, types["SELECTS"])
	assert.Equal(t, 1, types["RUNS_ON"])
	assert.Equal(t, 1, types["USES"])
}

func TestValidateRelationship(t *testing.T) {
	t.Run("valid relationship", func(t *testing.T) {
		rel := Relationship{
			SourceID: "source-uid",
			TargetID: "target-uid",
			Type:     "OWNS",
		}
		err := ValidateRelationship(rel)
		assert.NoError(t, err)
	})

	t.Run("empty source ID", func(t *testing.T) {
		rel := Relationship{
			SourceID: "",
			TargetID: "target-uid",
			Type:     "OWNS",
		}
		err := ValidateRelationship(rel)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "source ID cannot be empty")
	})

	t.Run("empty target ID", func(t *testing.T) {
		rel := Relationship{
			SourceID: "source-uid",
			TargetID: "",
			Type:     "OWNS",
		}
		err := ValidateRelationship(rel)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "target ID cannot be empty")
	})

	t.Run("empty type", func(t *testing.T) {
		rel := Relationship{
			SourceID: "source-uid",
			TargetID: "target-uid",
			Type:     "",
		}
		err := ValidateRelationship(rel)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "type cannot be empty")
	})

	t.Run("same source and target", func(t *testing.T) {
		rel := Relationship{
			SourceID: "same-uid",
			TargetID: "same-uid",
			Type:     "OWNS",
		}
		err := ValidateRelationship(rel)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "same source and target")
	})
}

func TestLabelsMatch(t *testing.T) {
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{})

	t.Run("exact match", func(t *testing.T) {
		selector := map[string]string{"app": "nginx"}
		labels := map[string]string{"app": "nginx"}
		assert.True(t, extractor.labelsMatch(selector, labels))
	})

	t.Run("subset match", func(t *testing.T) {
		selector := map[string]string{"app": "nginx"}
		labels := map[string]string{"app": "nginx", "tier": "frontend"}
		assert.True(t, extractor.labelsMatch(selector, labels))
	})

	t.Run("no match", func(t *testing.T) {
		selector := map[string]string{"app": "nginx"}
		labels := map[string]string{"app": "apache"}
		assert.False(t, extractor.labelsMatch(selector, labels))
	})

	t.Run("missing label", func(t *testing.T) {
		selector := map[string]string{"app": "nginx", "tier": "frontend"}
		labels := map[string]string{"app": "nginx"}
		assert.False(t, extractor.labelsMatch(selector, labels))
	})

	t.Run("empty selector", func(t *testing.T) {
		selector := map[string]string{}
		labels := map[string]string{"app": "nginx"}
		assert.True(t, extractor.labelsMatch(selector, labels))
	})
}

func TestFindResourceUID(t *testing.T) {
	pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
	configMap := createTestResource("ConfigMap", "test-cm", "default", "cm-uid")
	secret := createTestResource("Secret", "test-secret", "kube-system", "secret-uid")

	resources := []kubeview.KubernetesResource{pod, configMap, secret}
	extractor := NewRelationshipExtractor(resources)

	t.Run("find existing resource", func(t *testing.T) {
		uid := extractor.findResourceUID("ConfigMap", "test-cm", "default")
		assert.Equal(t, "cm-uid", uid)
	})

	t.Run("find resource in different namespace", func(t *testing.T) {
		uid := extractor.findResourceUID("Secret", "test-secret", "kube-system")
		assert.Equal(t, "secret-uid", uid)
	})

	t.Run("resource not found", func(t *testing.T) {
		uid := extractor.findResourceUID("ConfigMap", "non-existent", "default")
		assert.Empty(t, uid)
	})

	t.Run("wrong namespace", func(t *testing.T) {
		uid := extractor.findResourceUID("ConfigMap", "test-cm", "wrong-namespace")
		assert.Empty(t, uid)
	})

	t.Run("wrong kind", func(t *testing.T) {
		uid := extractor.findResourceUID("Secret", "test-cm", "default")
		assert.Empty(t, uid)
	})
}

func TestExtractClaimsRelationship(t *testing.T) {
	t.Run("pvc claims bound pv", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "pv-volume-1")

		pv := createTestResource("PersistentVolume", "pv-volume-1", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pvc-uid", relationships[0].SourceID)
		assert.Equal(t, "pv-uid", relationships[0].TargetID)
		assert.Equal(t, "CLAIMS", relationships[0].Type)
	})

	t.Run("pvc without volumeName", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "")

		resources := []kubeview.KubernetesResource{pvc}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		// PVC not bound yet, no relationship
		assert.Empty(t, relationships)
	})

	t.Run("pvc with non-existent pv", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "non-existent-pv")

		resources := []kubeview.KubernetesResource{pvc}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		// PV doesn't exist, no relationship created
		assert.Empty(t, relationships)
	})

	t.Run("pvc with invalid spec", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		pvc.Spec = json.RawMessage(`{invalid json}`)

		resources := []kubeview.KubernetesResource{pvc}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		assert.Empty(t, relationships)
	})

	t.Run("multiple pvcs claiming different pvs", func(t *testing.T) {
		pvc1 := createTestResource("PersistentVolumeClaim", "pvc1", "default", "pvc1-uid")
		setPVCVolumeName(&pvc1, "pv-volume-1")

		pvc2 := createTestResource("PersistentVolumeClaim", "pvc2", "default", "pvc2-uid")
		setPVCVolumeName(&pvc2, "pv-volume-2")

		pv1 := createTestResource("PersistentVolume", "pv-volume-1", "", "pv1-uid")
		pv2 := createTestResource("PersistentVolume", "pv-volume-2", "", "pv2-uid")

		resources := []kubeview.KubernetesResource{pvc1, pvc2, pv1, pv2}
		extractor := NewRelationshipExtractor(resources)

		relationships1 := extractor.extractClaimsRelationship(pvc1)
		relationships2 := extractor.extractClaimsRelationship(pvc2)

		require.Len(t, relationships1, 1)
		require.Len(t, relationships2, 1)
		assert.Equal(t, "pv1-uid", relationships1[0].TargetID)
		assert.Equal(t, "pv2-uid", relationships2[0].TargetID)
	})

	t.Run("pvc with volumeName in spec with other fields", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		// Set spec with volumeName and other fields
		spec := map[string]interface{}{
			"volumeName":  "pv-volume-1",
			"accessModes": []string{"ReadWriteOnce"},
			"resources": map[string]interface{}{
				"requests": map[string]interface{}{
					"storage": "10Gi",
				},
			},
		}
		specJSON, _ := json.Marshal(spec)
		pvc.Spec = specJSON

		pv := createTestResource("PersistentVolume", "pv-volume-1", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		require.Len(t, relationships, 1)
		assert.Equal(t, "pvc-uid", relationships[0].SourceID)
		assert.Equal(t, "pv-uid", relationships[0].TargetID)
		assert.Equal(t, "CLAIMS", relationships[0].Type)
	})

	t.Run("pvc without spec defaults to no volumeName", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		// Set empty spec (no volumeName field)
		spec := map[string]interface{}{}
		specJSON, _ := json.Marshal(spec)
		pvc.Spec = specJSON

		resources := []kubeview.KubernetesResource{pvc}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		// Should not create relationship if volumeName is not set
		assert.Empty(t, relationships)
	})

	t.Run("pvcs in different namespaces claiming same pv", func(t *testing.T) {
		pvc1 := createTestResource("PersistentVolumeClaim", "pvc1", "namespace1", "pvc1-uid")
		setPVCVolumeName(&pvc1, "shared-pv")

		pvc2 := createTestResource("PersistentVolumeClaim", "pvc2", "namespace2", "pvc2-uid")
		setPVCVolumeName(&pvc2, "shared-pv")

		pv := createTestResource("PersistentVolume", "shared-pv", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc1, pvc2, pv}
		extractor := NewRelationshipExtractor(resources)

		relationships1 := extractor.extractClaimsRelationship(pvc1)
		relationships2 := extractor.extractClaimsRelationship(pvc2)

		// Both PVCs can claim the same PV (though in practice only one would be bound)
		require.Len(t, relationships1, 1)
		require.Len(t, relationships2, 1)
		assert.Equal(t, "pv-uid", relationships1[0].TargetID)
		assert.Equal(t, "pv-uid", relationships2[0].TargetID)
	})

	t.Run("pv is cluster-scoped with empty namespace", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "pv-volume-1")

		// PV with empty namespace (cluster-scoped)
		pv := createTestResource("PersistentVolume", "pv-volume-1", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		require.Len(t, relationships, 1)
		assert.Equal(t, "CLAIMS", relationships[0].Type)
	})

	t.Run("pv with namespace should not match", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "pv-volume-1")

		// PV incorrectly has a namespace (should be cluster-scoped)
		pv := createTestResource("PersistentVolume", "pv-volume-1", "some-namespace", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractClaimsRelationship(pvc)

		// Should not match because PV should have empty namespace
		assert.Empty(t, relationships)
	})
}

func TestExtractAll_PersistentVolumeClaim(t *testing.T) {
	t.Run("pvc with claims relationship", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		setPVCVolumeName(&pvc, "pv-volume-1")

		pv := createTestResource("PersistentVolume", "pv-volume-1", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(pvc)

		// Should have 1 CLAIMS relationship
		require.Len(t, relationships, 1)
		assert.Equal(t, "CLAIMS", relationships[0].Type)
		assert.Equal(t, "pvc-uid", relationships[0].SourceID)
		assert.Equal(t, "pv-uid", relationships[0].TargetID)
	})

	t.Run("pvc with owner reference and claims relationship", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		addOwnerReference(&pvc, "StatefulSet", "test-sts", "sts-uid")
		setPVCVolumeName(&pvc, "pv-volume-1")

		statefulSet := createTestResource("StatefulSet", "test-sts", "default", "sts-uid")
		pv := createTestResource("PersistentVolume", "pv-volume-1", "", "pv-uid")

		resources := []kubeview.KubernetesResource{pvc, statefulSet, pv}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(pvc)

		// Should have 1 OWNS + 1 CLAIMS = 2 relationships
		require.Len(t, relationships, 2)

		types := make(map[string]int)
		for _, rel := range relationships {
			types[rel.Type]++
		}
		assert.Equal(t, 1, types["OWNS"])
		assert.Equal(t, 1, types["CLAIMS"])
	})

	t.Run("unbound pvc only has owner reference", func(t *testing.T) {
		pvc := createTestResource("PersistentVolumeClaim", "test-pvc", "default", "pvc-uid")
		addOwnerReference(&pvc, "StatefulSet", "test-sts", "sts-uid")
		// No volumeName set (unbound PVC)

		statefulSet := createTestResource("StatefulSet", "test-sts", "default", "sts-uid")

		resources := []kubeview.KubernetesResource{pvc, statefulSet}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.ExtractAll(pvc)

		// Should have only 1 OWNS relationship (no CLAIMS)
		require.Len(t, relationships, 1)
		assert.Equal(t, "OWNS", relationships[0].Type)
	})
}
