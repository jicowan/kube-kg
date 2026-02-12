package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExtractAppliesToRelationship_NetworkPolicyToPod tests APPLIES_TO relationship from NetworkPolicy to Pod
func TestExtractAppliesToRelationship_NetworkPolicyToPod(t *testing.T) {
	// Create a Pod with matching labels
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app":  "nginx",
				"tier": "frontend",
			},
		},
	}

	// Create a NetworkPolicy with podSelector
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	require.Len(t, relationships, 1)
	assert.Equal(t, "netpol-uid", relationships[0].SourceID)
	assert.Equal(t, "pod-uid", relationships[0].TargetID)
	assert.Equal(t, "APPLIES_TO", relationships[0].Type)
}

// TestExtractAppliesToRelationship_MultiplePods tests NetworkPolicy applying to multiple Pods
func TestExtractAppliesToRelationship_MultiplePods(t *testing.T) {
	// Create multiple Pods with matching labels
	pod1 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod1",
			Namespace:         "default",
			UID:               "pod1-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	pod2 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod2",
			Namespace:         "default",
			UID:               "pod2-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	// Create a NetworkPolicy with podSelector
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod1, pod2}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	require.Len(t, relationships, 2)
	assert.Equal(t, "APPLIES_TO", relationships[0].Type)
	assert.Equal(t, "APPLIES_TO", relationships[1].Type)

	// Check that both pods are targeted
	targetUIDs := []string{relationships[0].TargetID, relationships[1].TargetID}
	assert.Contains(t, targetUIDs, "pod1-uid")
	assert.Contains(t, targetUIDs, "pod2-uid")
}

// TestExtractAppliesToRelationship_EmptySelector tests NetworkPolicy with empty podSelector (applies to all pods)
func TestExtractAppliesToRelationship_EmptySelector(t *testing.T) {
	// Create Pods with different labels
	pod1 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod1",
			Namespace:         "default",
			UID:               "pod1-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	pod2 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod2",
			Namespace:         "default",
			UID:               "pod2-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "redis",
			},
		},
	}

	// Create a NetworkPolicy with empty podSelector (applies to all pods in namespace)
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod1, pod2}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// Empty selector should match all pods in the namespace
	require.Len(t, relationships, 2)
	assert.Equal(t, "APPLIES_TO", relationships[0].Type)
	assert.Equal(t, "APPLIES_TO", relationships[1].Type)
}

// TestExtractAppliesToRelationship_MultipleLabels tests NetworkPolicy with multiple label selectors
func TestExtractAppliesToRelationship_MultipleLabels(t *testing.T) {
	// Create Pods with different label combinations
	pod1 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod1",
			Namespace:         "default",
			UID:               "pod1-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app":  "nginx",
				"tier": "frontend",
			},
		},
	}

	pod2 := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "pod2",
			Namespace:         "default",
			UID:               "pod2-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
				// Missing "tier" label
			},
		},
	}

	// Create a NetworkPolicy with multiple label selectors
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app":  "nginx",
				"tier": "frontend",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod1, pod2}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// Only pod1 should match (has both labels)
	require.Len(t, relationships, 1)
	assert.Equal(t, "pod1-uid", relationships[0].TargetID)
}

// TestExtractAppliesToRelationship_DifferentNamespace tests that NetworkPolicy only applies to pods in same namespace
func TestExtractAppliesToRelationship_DifferentNamespace(t *testing.T) {
	// Create a Pod in a different namespace
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "other-namespace",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	// Create a NetworkPolicy in default namespace
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// Should not apply to pod in different namespace
	assert.Empty(t, relationships)
}

// TestExtractAppliesToRelationship_NoMatchingPods tests NetworkPolicy with no matching pods
func TestExtractAppliesToRelationship_NoMatchingPods(t *testing.T) {
	// Create a Pod with non-matching labels
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "redis",
			},
		},
	}

	// Create a NetworkPolicy with podSelector
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// No matching pods
	assert.Empty(t, relationships)
}

// TestExtractAppliesToRelationship_InvalidSpec tests NetworkPolicy with invalid spec
func TestExtractAppliesToRelationship_InvalidSpec(t *testing.T) {
	// Create a NetworkPolicy with invalid spec
	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: json.RawMessage(`{invalid json}`),
	}

	resources := []kubeview.KubernetesResource{networkPolicy}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// Should return empty relationships on parse error
	assert.Empty(t, relationships)
}

// TestExtractAppliesToRelationship_PodWithExtraLabels tests that pods with extra labels still match
func TestExtractAppliesToRelationship_PodWithExtraLabels(t *testing.T) {
	// Create a Pod with extra labels beyond the selector
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app":     "nginx",
				"tier":    "frontend",
				"version": "1.0",
			},
		},
	}

	// Create a NetworkPolicy with podSelector (subset of pod labels)
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.extractAppliesToRelationship(networkPolicy)

	// Pod should match even with extra labels
	require.Len(t, relationships, 1)
	assert.Equal(t, "pod-uid", relationships[0].TargetID)
}

// TestExtractAll_NetworkPolicy tests that ExtractAll includes APPLIES_TO relationships
func TestExtractAll_NetworkPolicy(t *testing.T) {
	// Create a Pod with matching labels
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	// Create a NetworkPolicy with podSelector
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.ExtractAll(networkPolicy)

	// Should have APPLIES_TO relationship
	require.Len(t, relationships, 1)
	assert.Equal(t, "APPLIES_TO", relationships[0].Type)
	assert.Equal(t, "netpol-uid", relationships[0].SourceID)
	assert.Equal(t, "pod-uid", relationships[0].TargetID)
}

// TestExtractAll_NetworkPolicyWithMultipleRelationships tests NetworkPolicy with owner reference and APPLIES_TO
func TestExtractAll_NetworkPolicyWithMultipleRelationships(t *testing.T) {
	// Create a Pod with matching labels
	pod := kubeview.KubernetesResource{
		APIVersion: "v1",
		Kind:       "Pod",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-pod",
			Namespace:         "default",
			UID:               "pod-uid",
			CreationTimestamp: time.Now(),
			Labels: map[string]string{
				"app": "nginx",
			},
		},
	}

	// Create a NetworkPolicy with podSelector and owner reference
	networkPolicySpec := map[string]interface{}{
		"podSelector": map[string]interface{}{
			"matchLabels": map[string]string{
				"app": "nginx",
			},
		},
		"policyTypes": []string{"Ingress"},
	}
	specJSON, _ := json.Marshal(networkPolicySpec)

	ownerRef := map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"name":       "owner-cm",
		"uid":        "owner-uid",
	}
	ownerRefJSON, _ := json.Marshal(ownerRef)

	networkPolicy := kubeview.KubernetesResource{
		APIVersion: "networking.k8s.io/v1",
		Kind:       "NetworkPolicy",
		Metadata: kubeview.ObjectMeta{
			Name:              "test-netpol",
			Namespace:         "default",
			UID:               "netpol-uid",
			CreationTimestamp: time.Now(),
			OwnerReferences:   []json.RawMessage{ownerRefJSON},
		},
		Spec: specJSON,
	}

	resources := []kubeview.KubernetesResource{networkPolicy, pod}
	extractor := NewRelationshipExtractor(resources)
	relationships := extractor.ExtractAll(networkPolicy)

	// Should have both OWNS and APPLIES_TO relationships
	require.Len(t, relationships, 2)

	types := make(map[string]int)
	for _, rel := range relationships {
		types[rel.Type]++
	}
	assert.Equal(t, 1, types["OWNS"])
	assert.Equal(t, 1, types["APPLIES_TO"])
}
