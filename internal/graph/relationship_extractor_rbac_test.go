package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExtractRBACRelationships_RoleBindingToRole tests BINDS relationship from RoleBinding to Role
func TestExtractRBACRelationships_RoleBindingToRole(t *testing.T) {
	// Create a Role
	role := kubeview.KubernetesResource{
		Kind: "Role",
		Metadata: kubeview.ObjectMeta{
			UID:       "role-uid-123",
			Name:      "pod-reader",
			Namespace: "default",
		},
	}

	// Create a RoleBinding that references the Role
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with both resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{role, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify BINDS relationship exists
	require.Len(t, relationships, 1)
	assert.Equal(t, "rolebinding-uid-456", relationships[0].SourceID)
	assert.Equal(t, "role-uid-123", relationships[0].TargetID)
	assert.Equal(t, "BINDS", relationships[0].Type)
}

// TestExtractRBACRelationships_RoleBindingToClusterRole tests BINDS relationship from RoleBinding to ClusterRole
func TestExtractRBACRelationships_RoleBindingToClusterRole(t *testing.T) {
	// Create a ClusterRole (cluster-scoped, no namespace)
	clusterRole := kubeview.KubernetesResource{
		Kind: "ClusterRole",
		Metadata: kubeview.ObjectMeta{
			UID:       "clusterrole-uid-789",
			Name:      "cluster-admin",
			Namespace: "", // ClusterRoles are cluster-scoped
		},
	}

	// Create a RoleBinding that references the ClusterRole
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "ClusterRole",
			"name":     "cluster-admin",
		},
		"subjects": []interface{}{},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "admin-binding",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with both resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{clusterRole, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify BINDS relationship exists
	require.Len(t, relationships, 1)
	assert.Equal(t, "rolebinding-uid-456", relationships[0].SourceID)
	assert.Equal(t, "clusterrole-uid-789", relationships[0].TargetID)
	assert.Equal(t, "BINDS", relationships[0].Type)
}

// TestExtractRBACRelationships_RoleBindingToServiceAccount tests GRANTS relationship from RoleBinding to ServiceAccount
func TestExtractRBACRelationships_RoleBindingToServiceAccount(t *testing.T) {
	// Create a ServiceAccount
	serviceAccount := kubeview.KubernetesResource{
		Kind: "ServiceAccount",
		Metadata: kubeview.ObjectMeta{
			UID:       "sa-uid-111",
			Name:      "my-service-account",
			Namespace: "default",
		},
	}

	// Create a Role
	role := kubeview.KubernetesResource{
		Kind: "Role",
		Metadata: kubeview.ObjectMeta{
			UID:       "role-uid-123",
			Name:      "pod-reader",
			Namespace: "default",
		},
	}

	// Create a RoleBinding with ServiceAccount subject
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind":      "ServiceAccount",
				"name":      "my-service-account",
				"namespace": "default",
			},
		},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with all resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{serviceAccount, role, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify both BINDS and GRANTS relationships exist
	require.Len(t, relationships, 2)

	// Find BINDS relationship
	var bindsRel *Relationship
	var grantsRel *Relationship
	for i := range relationships {
		if relationships[i].Type == "BINDS" {
			bindsRel = &relationships[i]
		} else if relationships[i].Type == "GRANTS" {
			grantsRel = &relationships[i]
		}
	}

	require.NotNil(t, bindsRel, "BINDS relationship should exist")
	assert.Equal(t, "rolebinding-uid-456", bindsRel.SourceID)
	assert.Equal(t, "role-uid-123", bindsRel.TargetID)

	require.NotNil(t, grantsRel, "GRANTS relationship should exist")
	assert.Equal(t, "rolebinding-uid-456", grantsRel.SourceID)
	assert.Equal(t, "sa-uid-111", grantsRel.TargetID)
}

// TestExtractRBACRelationships_MultipleServiceAccountSubjects tests GRANTS relationships with multiple ServiceAccount subjects
func TestExtractRBACRelationships_MultipleServiceAccountSubjects(t *testing.T) {
	// Create multiple ServiceAccounts
	sa1 := kubeview.KubernetesResource{
		Kind: "ServiceAccount",
		Metadata: kubeview.ObjectMeta{
			UID:       "sa-uid-111",
			Name:      "service-account-1",
			Namespace: "default",
		},
	}

	sa2 := kubeview.KubernetesResource{
		Kind: "ServiceAccount",
		Metadata: kubeview.ObjectMeta{
			UID:       "sa-uid-222",
			Name:      "service-account-2",
			Namespace: "default",
		},
	}

	// Create a Role
	role := kubeview.KubernetesResource{
		Kind: "Role",
		Metadata: kubeview.ObjectMeta{
			UID:       "role-uid-123",
			Name:      "pod-reader",
			Namespace: "default",
		},
	}

	// Create a RoleBinding with multiple ServiceAccount subjects
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind":      "ServiceAccount",
				"name":      "service-account-1",
				"namespace": "default",
			},
			map[string]interface{}{
				"kind":      "ServiceAccount",
				"name":      "service-account-2",
				"namespace": "default",
			},
		},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with all resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{sa1, sa2, role, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify BINDS and 2 GRANTS relationships exist
	require.Len(t, relationships, 3)

	// Count relationship types
	bindsCount := 0
	grantsCount := 0
	for _, rel := range relationships {
		if rel.Type == "BINDS" {
			bindsCount++
		} else if rel.Type == "GRANTS" {
			grantsCount++
		}
	}

	assert.Equal(t, 1, bindsCount, "Should have 1 BINDS relationship")
	assert.Equal(t, 2, grantsCount, "Should have 2 GRANTS relationships")
}

// TestExtractRBACRelationships_NonServiceAccountSubjects tests that non-ServiceAccount subjects are skipped
func TestExtractRBACRelationships_NonServiceAccountSubjects(t *testing.T) {
	// Create a Role
	role := kubeview.KubernetesResource{
		Kind: "Role",
		Metadata: kubeview.ObjectMeta{
			UID:       "role-uid-123",
			Name:      "pod-reader",
			Namespace: "default",
		},
	}

	// Create a RoleBinding with User and Group subjects (should be skipped)
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind": "User",
				"name": "john@example.com",
			},
			map[string]interface{}{
				"kind": "Group",
				"name": "developers",
			},
		},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with both resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{role, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify only BINDS relationship exists (no GRANTS for User/Group)
	require.Len(t, relationships, 1)
	assert.Equal(t, "BINDS", relationships[0].Type)
}

// TestExtractRBACRelationships_ClusterRoleBinding tests ClusterRoleBinding relationships
func TestExtractRBACRelationships_ClusterRoleBinding(t *testing.T) {
	// Create a ClusterRole
	clusterRole := kubeview.KubernetesResource{
		Kind: "ClusterRole",
		Metadata: kubeview.ObjectMeta{
			UID:       "clusterrole-uid-789",
			Name:      "cluster-admin",
			Namespace: "", // ClusterRoles are cluster-scoped
		},
	}

	// Create a ServiceAccount
	serviceAccount := kubeview.KubernetesResource{
		Kind: "ServiceAccount",
		Metadata: kubeview.ObjectMeta{
			UID:       "sa-uid-111",
			Name:      "admin-sa",
			Namespace: "kube-system",
		},
	}

	// Create a ClusterRoleBinding
	clusterRoleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "ClusterRole",
			"name":     "cluster-admin",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind":      "ServiceAccount",
				"name":      "admin-sa",
				"namespace": "kube-system",
			},
		},
	}
	clusterRoleBindingSpecJSON, err := json.Marshal(clusterRoleBindingSpec)
	require.NoError(t, err)

	clusterRoleBinding := kubeview.KubernetesResource{
		Kind: "ClusterRoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "clusterrolebinding-uid-999",
			Name:      "admin-binding",
			Namespace: "", // ClusterRoleBindings are cluster-scoped
		},
		Spec: clusterRoleBindingSpecJSON,
	}

	// Create extractor with all resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{clusterRole, serviceAccount, clusterRoleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(clusterRoleBinding)

	// Verify both BINDS and GRANTS relationships exist
	require.Len(t, relationships, 2)

	// Find BINDS relationship
	var bindsRel *Relationship
	var grantsRel *Relationship
	for i := range relationships {
		if relationships[i].Type == "BINDS" {
			bindsRel = &relationships[i]
		} else if relationships[i].Type == "GRANTS" {
			grantsRel = &relationships[i]
		}
	}

	require.NotNil(t, bindsRel, "BINDS relationship should exist")
	assert.Equal(t, "clusterrolebinding-uid-999", bindsRel.SourceID)
	assert.Equal(t, "clusterrole-uid-789", bindsRel.TargetID)

	require.NotNil(t, grantsRel, "GRANTS relationship should exist")
	assert.Equal(t, "clusterrolebinding-uid-999", grantsRel.SourceID)
	assert.Equal(t, "sa-uid-111", grantsRel.TargetID)
}

// TestExtractRBACRelationships_MissingTargets tests that missing target resources don't create relationships
func TestExtractRBACRelationships_MissingTargets(t *testing.T) {
	// Create a RoleBinding that references non-existent Role and ServiceAccount
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "non-existent-role",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind":      "ServiceAccount",
				"name":      "non-existent-sa",
				"namespace": "default",
			},
		},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with only the RoleBinding (no targets)
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify no relationships are created when targets don't exist
	assert.Empty(t, relationships)
}

// TestExtractRBACRelationships_SubjectNamespaceInference tests that subject namespace is inferred from RoleBinding namespace
func TestExtractRBACRelationships_SubjectNamespaceInference(t *testing.T) {
	// Create a ServiceAccount in the same namespace as the RoleBinding
	serviceAccount := kubeview.KubernetesResource{
		Kind: "ServiceAccount",
		Metadata: kubeview.ObjectMeta{
			UID:       "sa-uid-111",
			Name:      "my-service-account",
			Namespace: "production",
		},
	}

	// Create a Role
	role := kubeview.KubernetesResource{
		Kind: "Role",
		Metadata: kubeview.ObjectMeta{
			UID:       "role-uid-123",
			Name:      "pod-reader",
			Namespace: "production",
		},
	}

	// Create a RoleBinding with ServiceAccount subject WITHOUT namespace specified
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{
			map[string]interface{}{
				"kind": "ServiceAccount",
				"name": "my-service-account",
				// namespace not specified, should use RoleBinding's namespace
			},
		},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "production",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with all resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{serviceAccount, role, roleBinding})

	// Extract relationships
	relationships := extractor.ExtractAll(roleBinding)

	// Verify both BINDS and GRANTS relationships exist
	require.Len(t, relationships, 2)

	// Find GRANTS relationship
	var grantsRel *Relationship
	for i := range relationships {
		if relationships[i].Type == "GRANTS" {
			grantsRel = &relationships[i]
		}
	}

	require.NotNil(t, grantsRel, "GRANTS relationship should exist")
	assert.Equal(t, "rolebinding-uid-456", grantsRel.SourceID)
	assert.Equal(t, "sa-uid-111", grantsRel.TargetID)
}

// TestExtractRBACRelationships_OtherRelationshipsStillExtracted tests that other relationships are still extracted
func TestExtractRBACRelationships_OtherRelationshipsStillExtracted(t *testing.T) {
	// Create a Pod with owner reference
	ownerRef := map[string]interface{}{
		"apiVersion": "apps/v1",
		"kind":       "ReplicaSet",
		"name":       "my-replicaset",
		"uid":        "replicaset-uid-789",
	}
	ownerRefJSON, err := json.Marshal(ownerRef)
	require.NoError(t, err)

	pod := kubeview.KubernetesResource{
		Kind: "Pod",
		Metadata: kubeview.ObjectMeta{
			UID:             "pod-uid-123",
			Name:            "my-pod",
			Namespace:       "default",
			OwnerReferences: []json.RawMessage{ownerRefJSON},
		},
	}

	// Create a RoleBinding
	roleBindingSpec := map[string]interface{}{
		"roleRef": map[string]interface{}{
			"apiGroup": "rbac.authorization.k8s.io",
			"kind":     "Role",
			"name":     "pod-reader",
		},
		"subjects": []interface{}{},
	}
	roleBindingSpecJSON, err := json.Marshal(roleBindingSpec)
	require.NoError(t, err)

	roleBinding := kubeview.KubernetesResource{
		Kind: "RoleBinding",
		Metadata: kubeview.ObjectMeta{
			UID:       "rolebinding-uid-456",
			Name:      "read-pods",
			Namespace: "default",
		},
		Spec: roleBindingSpecJSON,
	}

	// Create extractor with both resources
	extractor := NewRelationshipExtractor([]kubeview.KubernetesResource{pod, roleBinding})

	// Extract relationships from Pod
	podRelationships := extractor.ExtractAll(pod)

	// Verify Pod's OWNS relationship is still extracted
	require.Len(t, podRelationships, 1)
	assert.Equal(t, "OWNS", podRelationships[0].Type)
	assert.Equal(t, "pod-uid-123", podRelationships[0].SourceID)
	assert.Equal(t, "replicaset-uid-789", podRelationships[0].TargetID)
}
