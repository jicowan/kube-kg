package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCompleteKubernetesScenario tests a complete Kubernetes deployment scenario
// with Deployment -> ReplicaSet -> Pod -> ConfigMap/Secret relationships
// and Service -> Pod selector relationships.
func TestCompleteKubernetesScenario(t *testing.T) {
	// Create a complete Kubernetes deployment scenario

	// 1. Deployment
	deployment := createTestResource("Deployment", "nginx-deployment", "production", "deploy-123")
	deployment.Metadata.Labels["app"] = "nginx"
	deployment.Metadata.Labels["tier"] = "frontend"

	// 2. ReplicaSet owned by Deployment
	replicaSet := createTestResource("ReplicaSet", "nginx-rs-abc", "production", "rs-456")
	replicaSet.Metadata.Labels["app"] = "nginx"
	replicaSet.Metadata.Labels["tier"] = "frontend"
	replicaSet.Metadata.Labels["pod-template-hash"] = "abc"
	addOwnerReference(&replicaSet, "Deployment", "nginx-deployment", "deploy-123")

	// 3. Pods owned by ReplicaSet
	pod1 := createTestResource("Pod", "nginx-pod-1", "production", "pod-789")
	pod1.Metadata.Labels["app"] = "nginx"
	pod1.Metadata.Labels["tier"] = "frontend"
	pod1.Metadata.Labels["pod-template-hash"] = "abc"
	addOwnerReference(&pod1, "ReplicaSet", "nginx-rs-abc", "rs-456")
	setPodVolumes(&pod1, []string{"nginx-config"}, []string{"nginx-secret"})

	pod2 := createTestResource("Pod", "nginx-pod-2", "production", "pod-790")
	pod2.Metadata.Labels["app"] = "nginx"
	pod2.Metadata.Labels["tier"] = "frontend"
	pod2.Metadata.Labels["pod-template-hash"] = "abc"
	addOwnerReference(&pod2, "ReplicaSet", "nginx-rs-abc", "rs-456")
	setPodVolumes(&pod2, []string{"nginx-config"}, []string{"nginx-secret"})

	// 4. Service selecting pods
	service := createTestResource("Service", "nginx-service", "production", "svc-111")
	service.Metadata.Labels["app"] = "nginx"
	setServiceSelector(&service, map[string]string{
		"app":  "nginx",
		"tier": "frontend",
	})

	// 5. ConfigMap mounted by pods
	configMap := createTestResource("ConfigMap", "nginx-config", "production", "cm-222")

	// 6. Secret mounted by pods
	secret := createTestResource("Secret", "nginx-secret", "production", "secret-333")

	// Collect all resources
	resources := []kubeview.KubernetesResource{
		deployment,
		replicaSet,
		pod1,
		pod2,
		service,
		configMap,
		secret,
	}

	// Extract all relationships
	allRelationships := ExtractRelationshipsFromResources(resources)

	// Verify the expected relationships
	t.Run("verify relationship count", func(t *testing.T) {
		// Expected relationships:
		// - ReplicaSet -> Deployment (OWNS): 1
		// - Pod1 -> ReplicaSet (OWNS): 1
		// - Pod2 -> ReplicaSet (OWNS): 1
		// - Pod1 -> ConfigMap (MOUNTS): 1
		// - Pod1 -> Secret (MOUNTS): 1
		// - Pod2 -> ConfigMap (MOUNTS): 1
		// - Pod2 -> Secret (MOUNTS): 1
		// - Service -> Pod1 (SELECTS): 1
		// - Service -> Pod2 (SELECTS): 1
		// Total: 9 relationships
		assert.Len(t, allRelationships, 9)
	})

	t.Run("verify OWNS relationships", func(t *testing.T) {
		ownsRels := filterRelationshipsByType(allRelationships, "OWNS")
		require.Len(t, ownsRels, 3)

		// ReplicaSet -> Deployment
		assert.True(t, containsRelationship(ownsRels, "rs-456", "deploy-123", "OWNS"))
		rel := findRelationship(ownsRels, "rs-456", "deploy-123", "OWNS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "Deployment", rel.Properties["owner_kind"])

		// Pod1 -> ReplicaSet
		assert.True(t, containsRelationship(ownsRels, "pod-789", "rs-456", "OWNS"))
		rel = findRelationship(ownsRels, "pod-789", "rs-456", "OWNS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "ReplicaSet", rel.Properties["owner_kind"])

		// Pod2 -> ReplicaSet
		assert.True(t, containsRelationship(ownsRels, "pod-790", "rs-456", "OWNS"))
		rel = findRelationship(ownsRels, "pod-790", "rs-456", "OWNS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "ReplicaSet", rel.Properties["owner_kind"])
	})

	t.Run("verify MOUNTS relationships", func(t *testing.T) {
		mountsRels := filterRelationshipsByType(allRelationships, "MOUNTS")
		require.Len(t, mountsRels, 4)

		// Pod1 -> ConfigMap
		assert.True(t, containsRelationship(mountsRels, "pod-789", "cm-222", "MOUNTS"))
		rel := findRelationship(mountsRels, "pod-789", "cm-222", "MOUNTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "ConfigMap", rel.Properties["volume_type"])

		// Pod1 -> Secret
		assert.True(t, containsRelationship(mountsRels, "pod-789", "secret-333", "MOUNTS"))
		rel = findRelationship(mountsRels, "pod-789", "secret-333", "MOUNTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "Secret", rel.Properties["volume_type"])

		// Pod2 -> ConfigMap
		assert.True(t, containsRelationship(mountsRels, "pod-790", "cm-222", "MOUNTS"))
		rel = findRelationship(mountsRels, "pod-790", "cm-222", "MOUNTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "ConfigMap", rel.Properties["volume_type"])

		// Pod2 -> Secret
		assert.True(t, containsRelationship(mountsRels, "pod-790", "secret-333", "MOUNTS"))
		rel = findRelationship(mountsRels, "pod-790", "secret-333", "MOUNTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, "Secret", rel.Properties["volume_type"])
	})

	t.Run("verify SELECTS relationships", func(t *testing.T) {
		selectsRels := filterRelationshipsByType(allRelationships, "SELECTS")
		require.Len(t, selectsRels, 2)

		// Service -> Pod1
		assert.True(t, containsRelationship(selectsRels, "svc-111", "pod-789", "SELECTS"))
		rel := findRelationship(selectsRels, "svc-111", "pod-789", "SELECTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, 2, rel.Properties["match_labels"])

		// Service -> Pod2
		assert.True(t, containsRelationship(selectsRels, "svc-111", "pod-790", "SELECTS"))
		rel = findRelationship(selectsRels, "svc-111", "pod-790", "SELECTS")
		assert.NotNil(t, rel.Properties)
		assert.Equal(t, 2, rel.Properties["match_labels"])
	})

	t.Run("verify all relationships are valid", func(t *testing.T) {
		for _, rel := range allRelationships {
			err := ValidateRelationship(rel)
			assert.NoError(t, err, "Relationship should be valid: %+v", rel)
		}
	})
}

// TestMultiNamespaceScenario tests that relationships are correctly scoped to namespaces
func TestMultiNamespaceScenario(t *testing.T) {
	// Create resources in namespace1
	pod1 := createTestResource("Pod", "app-pod", "namespace1", "pod-ns1")
	pod1.Metadata.Labels["app"] = "myapp"
	setPodVolumes(&pod1, []string{"config"}, nil)

	configMap1 := createTestResource("ConfigMap", "config", "namespace1", "cm-ns1")

	service1 := createTestResource("Service", "app-service", "namespace1", "svc-ns1")
	setServiceSelector(&service1, map[string]string{"app": "myapp"})

	// Create resources in namespace2 with same names
	pod2 := createTestResource("Pod", "app-pod", "namespace2", "pod-ns2")
	pod2.Metadata.Labels["app"] = "myapp"
	setPodVolumes(&pod2, []string{"config"}, nil)

	configMap2 := createTestResource("ConfigMap", "config", "namespace2", "cm-ns2")

	service2 := createTestResource("Service", "app-service", "namespace2", "svc-ns2")
	setServiceSelector(&service2, map[string]string{"app": "myapp"})

	resources := []kubeview.KubernetesResource{
		pod1, configMap1, service1,
		pod2, configMap2, service2,
	}

	allRelationships := ExtractRelationshipsFromResources(resources)

	t.Run("verify namespace isolation", func(t *testing.T) {
		// Each namespace should have:
		// - Pod -> ConfigMap (MOUNTS): 1
		// - Service -> Pod (SELECTS): 1
		// Total: 4 relationships (2 per namespace)
		require.Len(t, allRelationships, 4)

		// Verify namespace1 relationships
		ns1Mounts := filterRelationships(allRelationships, "pod-ns1", "cm-ns1", "MOUNTS")
		assert.Len(t, ns1Mounts, 1, "Pod in namespace1 should mount ConfigMap in namespace1")

		ns1Selects := filterRelationships(allRelationships, "svc-ns1", "pod-ns1", "SELECTS")
		assert.Len(t, ns1Selects, 1, "Service in namespace1 should select Pod in namespace1")

		// Verify namespace2 relationships
		ns2Mounts := filterRelationships(allRelationships, "pod-ns2", "cm-ns2", "MOUNTS")
		assert.Len(t, ns2Mounts, 1, "Pod in namespace2 should mount ConfigMap in namespace2")

		ns2Selects := filterRelationships(allRelationships, "svc-ns2", "pod-ns2", "SELECTS")
		assert.Len(t, ns2Selects, 1, "Service in namespace2 should select Pod in namespace2")

		// Verify no cross-namespace relationships
		crossNsMounts := filterRelationships(allRelationships, "pod-ns1", "cm-ns2", "MOUNTS")
		assert.Empty(t, crossNsMounts, "Should not have cross-namespace MOUNTS")

		crossNsSelects := filterRelationships(allRelationships, "svc-ns1", "pod-ns2", "SELECTS")
		assert.Empty(t, crossNsSelects, "Should not have cross-namespace SELECTS")
	})
}

// TestEdgeCases tests various edge cases in relationship extraction
func TestEdgeCases(t *testing.T) {
	t.Run("pod with empty volumes list", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		spec := map[string]interface{}{
			"volumes": []interface{}{},
		}
		specJSON, _ := json.Marshal(spec)
		pod.Spec = specJSON

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		assert.Empty(t, relationships)
	})

	t.Run("service with empty selector", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{})

		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")

		resources := []kubeview.KubernetesResource{service, pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		assert.Empty(t, relationships)
	})

	t.Run("resource with empty owner references", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Metadata.OwnerReferences = []json.RawMessage{}

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractOwnerReferences(pod)

		assert.Empty(t, relationships)
	})

	t.Run("pod with volume referencing non-existent resource", func(t *testing.T) {
		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		setPodVolumes(&pod, []string{"non-existent-cm"}, []string{"non-existent-secret"})

		resources := []kubeview.KubernetesResource{pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractVolumeMounts(pod)

		// Should not create relationships for non-existent resources
		assert.Empty(t, relationships)
	})

	t.Run("service selector with no matching pods", func(t *testing.T) {
		service := createTestResource("Service", "test-svc", "default", "svc-uid")
		setServiceSelector(&service, map[string]string{"app": "nginx"})

		pod := createTestResource("Pod", "test-pod", "default", "pod-uid")
		pod.Metadata.Labels["app"] = "apache" // Different label value

		resources := []kubeview.KubernetesResource{service, pod}
		extractor := NewRelationshipExtractor(resources)
		relationships := extractor.extractServiceSelectors(service)

		assert.Empty(t, relationships)
	})
}

// TestBackwardCompatibility ensures the old ExtractRelationships function still works
func TestBackwardCompatibility(t *testing.T) {
	// Load test resources from files (if they exist)
	pod := loadTestResource(t, "testdata/pod.json")
	replicaSet := loadTestResource(t, "testdata/replicaset.json")
	service := loadTestResource(t, "testdata/service.json")
	configMap := loadTestResource(t, "testdata/configmap.json")

	resources := []kubeview.KubernetesResource{pod, replicaSet, service, configMap}

	// Test the old API
	podRelationships := ExtractRelationships(pod, resources)
	assert.NotEmpty(t, podRelationships, "Should extract relationships from pod")

	serviceRelationships := ExtractRelationships(service, resources)
	assert.NotEmpty(t, serviceRelationships, "Should extract relationships from service")

	// Verify relationship types
	for _, rel := range podRelationships {
		assert.Contains(t, []string{"OWNS", "MOUNTS"}, rel.Type)
	}

	for _, rel := range serviceRelationships {
		assert.Equal(t, "SELECTS", rel.Type)
	}
}

// Helper functions

func filterRelationshipsByType(relationships []Relationship, relType string) []Relationship {
	var filtered []Relationship
	for _, rel := range relationships {
		if rel.Type == relType {
			filtered = append(filtered, rel)
		}
	}
	return filtered
}

func filterRelationships(relationships []Relationship, sourceID, targetID, relType string) []Relationship {
	var filtered []Relationship
	for _, rel := range relationships {
		if rel.SourceID == sourceID && rel.TargetID == targetID && rel.Type == relType {
			filtered = append(filtered, rel)
		}
	}
	return filtered
}

func containsRelationship(relationships []Relationship, sourceID, targetID, relType string) bool {
	for _, rel := range relationships {
		if rel.SourceID == sourceID && rel.TargetID == targetID && rel.Type == relType {
			return true
		}
	}
	return false
}

func findRelationship(relationships []Relationship, sourceID, targetID, relType string) *Relationship {
	for _, rel := range relationships {
		if rel.SourceID == sourceID && rel.TargetID == targetID && rel.Type == relType {
			return &rel
		}
	}
	return nil
}
