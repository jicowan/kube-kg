package graph

import (
	"encoding/json"
	"fmt"
	"kube-kg/internal/kubeview"
)

// RelationshipExtractor extracts relationships from Kubernetes resources.
type RelationshipExtractor struct {
	// resourceIndex maps resource UIDs to resources for efficient lookup
	resourceIndex map[string]kubeview.KubernetesResource
}

// NewRelationshipExtractor creates a new relationship extractor.
func NewRelationshipExtractor(resources []kubeview.KubernetesResource) *RelationshipExtractor {
	index := make(map[string]kubeview.KubernetesResource)
	for _, r := range resources {
		index[r.Metadata.UID] = r
	}
	return &RelationshipExtractor{
		resourceIndex: index,
	}
}

// ExtractAll extracts all relationships from a resource.
// This is the main entry point that delegates to specific extractors.
func (e *RelationshipExtractor) ExtractAll(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Extract owner references (OWNS relationships)
	relationships = append(relationships, e.extractOwnerReferences(resource)...)

	// Extract service selectors (SELECTS relationships)
	if resource.Kind == "Service" {
		relationships = append(relationships, e.extractServiceSelectors(resource)...)
	}

	// Extract volume mounts (MOUNTS relationships)
	if resource.Kind == "Pod" {
		relationships = append(relationships, e.extractVolumeMounts(resource)...)
	}

	// Extract RUNS_ON relationship (Pod → Node)
	if resource.Kind == "Pod" {
		relationships = append(relationships, e.extractRunsOnRelationship(resource)...)
	}

	// Extract USES relationship (Pod → ServiceAccount)
	if resource.Kind == "Pod" {
		relationships = append(relationships, e.extractUsesRelationship(resource)...)
	}

	// Extract RBAC relationships (RoleBinding → Role, RoleBinding → ServiceAccount)
	if resource.Kind == "RoleBinding" || resource.Kind == "ClusterRoleBinding" {
		relationships = append(relationships, e.extractRBACRelationships(resource)...)
	}

	// Extract APPLIES_TO relationship (NetworkPolicy → Pod)
	if resource.Kind == "NetworkPolicy" {
		relationships = append(relationships, e.extractAppliesToRelationship(resource)...)
	}

	// Extract ROUTES_TO relationship (Ingress → Service)
	if resource.Kind == "Ingress" {
		relationships = append(relationships, e.extractRoutesToRelationship(resource)...)
	}

	// Extract CLAIMS relationship (PVC → PV)
	if resource.Kind == "PersistentVolumeClaim" {
		relationships = append(relationships, e.extractClaimsRelationship(resource)...)
	}

	return relationships
}

// extractOwnerReferences extracts OWNS relationships from owner references.
// Requirement 2.1.3.3: Handle owner references (Deployment → ReplicaSet → Pod)
func (e *RelationshipExtractor) extractOwnerReferences(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	type OwnerReference struct {
		APIVersion string `json:"apiVersion"`
		Kind       string `json:"kind"`
		Name       string `json:"name"`
		UID        string `json:"uid"`
	}

	for _, rawOwner := range resource.Metadata.OwnerReferences {
		var owner OwnerReference
		if err := json.Unmarshal(rawOwner, &owner); err != nil {
			// Skip invalid owner references
			continue
		}

		// Create OWNS relationship from child to parent
		// Direction: child --OWNS--> parent (child is owned by parent)
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: owner.UID,
			Type:     "OWNS",
		})
	}

	return relationships
}

// extractServiceSelectors extracts SELECTS relationships from service selectors.
// Requirement 2.1.3.4: Handle service selectors (Service → Pod)
func (e *RelationshipExtractor) extractServiceSelectors(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse service spec to get selector
	var serviceSpec struct {
		Selector map[string]string `json:"selector"`
	}
	if err := json.Unmarshal(resource.Spec, &serviceSpec); err != nil {
		return relationships
	}

	// If no selector, return empty
	if len(serviceSpec.Selector) == 0 {
		return relationships
	}

	// Find all pods that match the selector
	for _, targetResource := range e.resourceIndex {
		if targetResource.Kind != "Pod" {
			continue
		}

		// Check if pod is in the same namespace
		if targetResource.Metadata.Namespace != resource.Metadata.Namespace {
			continue
		}

		// Check if all selector labels match
		if e.labelsMatch(serviceSpec.Selector, targetResource.Metadata.Labels) {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetResource.Metadata.UID,
				Type:     "SELECTS",
			})
		}
	}

	return relationships
}

// extractVolumeMounts extracts MOUNTS relationships from pod volumes.
// Requirement 2.1.3.5: Handle volume mounts (Pod → ConfigMap/Secret)
func (e *RelationshipExtractor) extractVolumeMounts(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse pod spec to get volumes
	var podSpec struct {
		Volumes []struct {
			Name      string `json:"name"`
			ConfigMap *struct {
				Name string `json:"name"`
			} `json:"configMap,omitempty"`
			Secret *struct {
				SecretName string `json:"secretName"`
			} `json:"secret,omitempty"`
		} `json:"volumes"`
	}
	if err := json.Unmarshal(resource.Spec, &podSpec); err != nil {
		return relationships
	}

	// Process each volume
	for _, volume := range podSpec.Volumes {
		// Handle ConfigMap volumes
		if volume.ConfigMap != nil && volume.ConfigMap.Name != "" {
			targetUID := e.findResourceUID("ConfigMap", volume.ConfigMap.Name, resource.Metadata.Namespace)
			if targetUID != "" {
				relationships = append(relationships, Relationship{
					SourceID: resource.Metadata.UID,
					TargetID: targetUID,
					Type:     "MOUNTS",
				})
			}
		}

		// Handle Secret volumes
		if volume.Secret != nil && volume.Secret.SecretName != "" {
			targetUID := e.findResourceUID("Secret", volume.Secret.SecretName, resource.Metadata.Namespace)
			if targetUID != "" {
				relationships = append(relationships, Relationship{
					SourceID: resource.Metadata.UID,
					TargetID: targetUID,
					Type:     "MOUNTS",
				})
			}
		}
	}

	return relationships
}

// extractRunsOnRelationship extracts RUNS_ON relationship from Pod to Node.
// Requirement 5.1: Extract node name from Pod spec (spec.nodeName)
func (e *RelationshipExtractor) extractRunsOnRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse pod spec to get nodeName
	var podSpec struct {
		NodeName string `json:"nodeName"`
	}
	if err := json.Unmarshal(resource.Spec, &podSpec); err != nil {
		return relationships
	}

	// If no nodeName is set, return empty (pod not scheduled yet)
	if podSpec.NodeName == "" {
		return relationships
	}

	// Find the Node resource by name
	// Nodes are cluster-scoped, so namespace is empty
	targetUID := e.findResourceUID("Node", podSpec.NodeName, "")
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "RUNS_ON",
		})
	}

	return relationships
}

// extractUsesRelationship extracts USES relationship from Pod to ServiceAccount.
// Requirement 5.2: Extract serviceAccountName from Pod spec (spec.serviceAccountName)
func (e *RelationshipExtractor) extractUsesRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse pod spec to get serviceAccountName
	var podSpec struct {
		ServiceAccountName string `json:"serviceAccountName"`
	}
	if err := json.Unmarshal(resource.Spec, &podSpec); err != nil {
		return relationships
	}

	// If no serviceAccountName is set, Kubernetes uses "default" ServiceAccount
	serviceAccountName := podSpec.ServiceAccountName
	if serviceAccountName == "" {
		serviceAccountName = "default"
	}

	// Find the ServiceAccount resource by name
	// ServiceAccounts are namespaced, so use the same namespace as the Pod
	targetUID := e.findResourceUID("ServiceAccount", serviceAccountName, resource.Metadata.Namespace)
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "USES",
		})
	}

	return relationships
}

// extractRBACRelationships extracts RBAC relationships from RoleBinding and ClusterRoleBinding.
// Requirements 5.3, 5.4:
// - BINDS relationship from RoleBinding to Role/ClusterRole
// - GRANTS relationship from RoleBinding to ServiceAccount subjects
func (e *RelationshipExtractor) extractRBACRelationships(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse RoleBinding to get roleRef and subjects
	var roleBinding struct {
		RoleRef struct {
			APIGroup string `json:"apiGroup"`
			Kind     string `json:"kind"`
			Name     string `json:"name"`
		} `json:"roleRef"`
		Subjects []struct {
			Kind      string `json:"kind"`
			Name      string `json:"name"`
			Namespace string `json:"namespace,omitempty"`
		} `json:"subjects"`
	}
	if err := json.Unmarshal(resource.Spec, &roleBinding); err != nil {
		return relationships
	}

	// Extract BINDS relationship (RoleBinding → Role/ClusterRole)
	// Requirement 5.3: Extract roleRef from RoleBinding
	if roleBinding.RoleRef.Name != "" {
		var targetUID string
		var targetNamespace string

		// ClusterRoles are cluster-scoped (empty namespace)
		// Roles are namespaced (use RoleBinding's namespace)
		if roleBinding.RoleRef.Kind == "ClusterRole" {
			targetNamespace = ""
		} else if roleBinding.RoleRef.Kind == "Role" {
			targetNamespace = resource.Metadata.Namespace
		}

		targetUID = e.findResourceUID(roleBinding.RoleRef.Kind, roleBinding.RoleRef.Name, targetNamespace)
		if targetUID != "" {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetUID,
				Type:     "BINDS",
			})
		}
	}

	// Extract GRANTS relationships (RoleBinding → ServiceAccount)
	// Requirement 5.4: Extract subjects from RoleBinding, create GRANTS for ServiceAccount subjects
	for _, subject := range roleBinding.Subjects {
		// Only create GRANTS relationships for ServiceAccount subjects
		if subject.Kind != "ServiceAccount" {
			continue
		}

		// Determine the namespace for the ServiceAccount
		// If subject.namespace is specified, use it
		// Otherwise, use the RoleBinding's namespace
		subjectNamespace := subject.Namespace
		if subjectNamespace == "" {
			subjectNamespace = resource.Metadata.Namespace
		}

		targetUID := e.findResourceUID("ServiceAccount", subject.Name, subjectNamespace)
		if targetUID != "" {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetUID,
				Type:     "GRANTS",
			})
		}
	}

	return relationships
}

// extractAppliesToRelationship extracts APPLIES_TO relationship from NetworkPolicy to Pod.
// Requirement 5.5: Extract podSelector from NetworkPolicy spec (spec.podSelector)
// NetworkPolicy podSelector matches Pods in the same namespace
func (e *RelationshipExtractor) extractAppliesToRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse NetworkPolicy spec to get podSelector
	var networkPolicySpec struct {
		PodSelector struct {
			MatchLabels map[string]string `json:"matchLabels"`
		} `json:"podSelector"`
	}
	if err := json.Unmarshal(resource.Spec, &networkPolicySpec); err != nil {
		return relationships
	}

	// Empty podSelector means it applies to all pods in the namespace
	selector := networkPolicySpec.PodSelector.MatchLabels

	// Find all pods that match the selector in the same namespace
	for _, targetResource := range e.resourceIndex {
		if targetResource.Kind != "Pod" {
			continue
		}

		// Check if pod is in the same namespace
		if targetResource.Metadata.Namespace != resource.Metadata.Namespace {
			continue
		}

		// Check if all selector labels match
		// Empty selector matches all pods in the namespace
		if e.labelsMatch(selector, targetResource.Metadata.Labels) {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetResource.Metadata.UID,
				Type:     "APPLIES_TO",
			})
		}
	}

	return relationships
}

// extractRoutesToRelationship extracts ROUTES_TO relationship from Ingress to Service.
// Requirement 5.6: Extract backend service references from Ingress rules (spec.rules[].http.paths[].backend.service.name)
// Ingress resources can have multiple rules, each with multiple paths
// Each path can reference a backend service
// Services are namespaced, use the same namespace as the Ingress
func (e *RelationshipExtractor) extractRoutesToRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse Ingress spec to get rules
	var ingressSpec struct {
		Rules []struct {
			HTTP *struct {
				Paths []struct {
					Backend struct {
						Service *struct {
							Name string `json:"name"`
							Port *struct {
								Number int    `json:"number,omitempty"`
								Name   string `json:"name,omitempty"`
							} `json:"port,omitempty"`
						} `json:"service,omitempty"`
					} `json:"backend"`
				} `json:"paths"`
			} `json:"http,omitempty"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(resource.Spec, &ingressSpec); err != nil {
		return relationships
	}

	// Track services we've already created relationships for to avoid duplicates
	seenServices := make(map[string]bool)

	// Process each rule
	for _, rule := range ingressSpec.Rules {
		if rule.HTTP == nil {
			continue
		}

		// Process each path in the rule
		for _, path := range rule.HTTP.Paths {
			if path.Backend.Service == nil || path.Backend.Service.Name == "" {
				continue
			}

			serviceName := path.Backend.Service.Name

			// Skip if we've already created a relationship for this service
			if seenServices[serviceName] {
				continue
			}

			// Find the Service resource by name
			// Services are namespaced, so use the same namespace as the Ingress
			targetUID := e.findResourceUID("Service", serviceName, resource.Metadata.Namespace)
			if targetUID != "" {
				relationships = append(relationships, Relationship{
					SourceID: resource.Metadata.UID,
					TargetID: targetUID,
					Type:     "ROUTES_TO",
				})
				seenServices[serviceName] = true
			}
		}
	}

	return relationships
}

// extractClaimsRelationship extracts CLAIMS relationship from PersistentVolumeClaim to PersistentVolume.
// Requirement 5.7: Extract volumeName from PVC spec (spec.volumeName)
// PersistentVolumeClaims are namespaced, PersistentVolumes are cluster-scoped (empty namespace)
// A PVC may not have a volumeName if it's not bound yet
func (e *RelationshipExtractor) extractClaimsRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse PVC spec to get volumeName
	var pvcSpec struct {
		VolumeName string `json:"volumeName"`
	}
	if err := json.Unmarshal(resource.Spec, &pvcSpec); err != nil {
		return relationships
	}

	// If no volumeName is set, return empty (PVC not bound yet)
	if pvcSpec.VolumeName == "" {
		return relationships
	}

	// Find the PersistentVolume resource by name
	// PersistentVolumes are cluster-scoped, so namespace is empty
	targetUID := e.findResourceUID("PersistentVolume", pvcSpec.VolumeName, "")
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "CLAIMS",
		})
	}

	return relationships
}

// labelsMatch checks if all selector labels match the target labels.
func (e *RelationshipExtractor) labelsMatch(selector, targetLabels map[string]string) bool {
	for key, value := range selector {
		if targetLabels[key] != value {
			return false
		}
	}
	return true
}

// findResourceUID finds the UID of a resource by kind, name, and namespace.
func (e *RelationshipExtractor) findResourceUID(kind, name, namespace string) string {
	for _, resource := range e.resourceIndex {
		if resource.Kind == kind &&
			resource.Metadata.Name == name &&
			resource.Metadata.Namespace == namespace {
			return resource.Metadata.UID
		}
	}
	return ""
}

// ExtractRelationshipsFromResources is a convenience function that extracts
// relationships from all resources in a list.
func ExtractRelationshipsFromResources(resources []kubeview.KubernetesResource) []Relationship {
	extractor := NewRelationshipExtractor(resources)
	var allRelationships []Relationship

	for _, resource := range resources {
		relationships := extractor.ExtractAll(resource)
		allRelationships = append(allRelationships, relationships...)
	}

	return allRelationships
}

// ValidateRelationship validates that a relationship is well-formed.
func ValidateRelationship(rel Relationship) error {
	if rel.SourceID == "" {
		return fmt.Errorf("relationship source ID cannot be empty")
	}
	if rel.TargetID == "" {
		return fmt.Errorf("relationship target ID cannot be empty")
	}
	if rel.Type == "" {
		return fmt.Errorf("relationship type cannot be empty")
	}
	if rel.SourceID == rel.TargetID {
		return fmt.Errorf("relationship cannot have same source and target: %s", rel.SourceID)
	}
	return nil
}
