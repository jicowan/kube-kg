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
	// resourceByName provides O(1) lookup by (kind, name, namespace) - secondary index
	resourceByName map[resourceKey]string
	// podsByNamespace provides namespace-scoped pod lists for efficient selector matching
	podsByNamespace map[string][]kubeview.KubernetesResource
	// missingTargets tracks resources that were referenced but not found
	missingTargets map[string][]MissingTarget
}

// MissingTarget represents a relationship target that wasn't found in the resource index.
type MissingTarget struct {
	SourceUID        string
	SourceKind       string
	SourceName       string
	TargetKind       string
	TargetName       string
	TargetNamespace  string
	RelationshipType string
}

// resourceKey is used as a composite key for O(1) resource lookups by name.
type resourceKey struct {
	kind      string
	name      string
	namespace string
}

// NewRelationshipExtractor creates a new relationship extractor.
func NewRelationshipExtractor(resources []kubeview.KubernetesResource) *RelationshipExtractor {
	index := make(map[string]kubeview.KubernetesResource)
	byName := make(map[resourceKey]string)
	podsByNS := make(map[string][]kubeview.KubernetesResource)

	for _, r := range resources {
		index[r.Metadata.UID] = r

		// Build secondary index for O(1) lookup by (kind, name, namespace)
		key := resourceKey{
			kind:      r.Kind,
			name:      r.Metadata.Name,
			namespace: r.Metadata.Namespace,
		}
		byName[key] = r.Metadata.UID

		// Build pod index for efficient selector matching
		if r.Kind == "Pod" {
			ns := r.Metadata.Namespace
			podsByNS[ns] = append(podsByNS[ns], r)
		}
	}

	return &RelationshipExtractor{
		resourceIndex:   index,
		resourceByName:  byName,
		podsByNamespace: podsByNS,
		missingTargets:  make(map[string][]MissingTarget),
	}
}

// GetMissingTargets returns all missing targets that were encountered during relationship extraction.
func (e *RelationshipExtractor) GetMissingTargets() map[string][]MissingTarget {
	return e.missingTargets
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
			Properties: map[string]interface{}{
				"owner_kind": owner.Kind,
				"owner_name": owner.Name,
			},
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

	// Format selector as string for properties
	selectorStr := ""
	for k, v := range serviceSpec.Selector {
		if selectorStr != "" {
			selectorStr += ","
		}
		selectorStr += k + "=" + v
	}

	// Find all pods that match the selector
	// Only search pods in the same namespace (much more efficient than scanning all resources)
	podsInNamespace := e.podsByNamespace[resource.Metadata.Namespace]
	for _, targetResource := range podsInNamespace {
		// Check if all selector labels match
		if e.labelsMatch(serviceSpec.Selector, targetResource.Metadata.Labels) {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetResource.Metadata.UID,
				Type:     "SELECTS",
				Properties: map[string]interface{}{
					"selector":     selectorStr,
					"match_labels": len(serviceSpec.Selector),
				},
			})
		}
	}

	return relationships
}

// extractVolumeMounts extracts MOUNTS relationships from pod volumes.
// Requirement 2.1.3.5: Handle volume mounts (Pod → ConfigMap/Secret)
func (e *RelationshipExtractor) extractVolumeMounts(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse pod spec to get volumes and container volume mounts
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
		Containers []struct {
			VolumeMounts []struct {
				Name      string `json:"name"`
				MountPath string `json:"mountPath"`
				ReadOnly  bool   `json:"readOnly"`
			} `json:"volumeMounts"`
		} `json:"containers"`
	}
	if err := json.Unmarshal(resource.Spec, &podSpec); err != nil {
		return relationships
	}

	// Build a map of volume name to mount details
	volumeMountDetails := make(map[string]struct {
		MountPath string
		ReadOnly  bool
	})
	for _, container := range podSpec.Containers {
		for _, mount := range container.VolumeMounts {
			// Use first mount path found for each volume
			if _, exists := volumeMountDetails[mount.Name]; !exists {
				volumeMountDetails[mount.Name] = struct {
					MountPath string
					ReadOnly  bool
				}{
					MountPath: mount.MountPath,
					ReadOnly:  mount.ReadOnly,
				}
			}
		}
	}

	// Process each volume
	for _, volume := range podSpec.Volumes {
		var targetUID string
		var volumeType string
		var targetName string

		// Handle ConfigMap volumes
		if volume.ConfigMap != nil && volume.ConfigMap.Name != "" {
			volumeType = "ConfigMap"
			targetName = volume.ConfigMap.Name
			targetUID = e.findResourceUIDOrTrack(resource, "ConfigMap", targetName, resource.Metadata.Namespace, "MOUNTS")
		}

		// Handle Secret volumes
		if volume.Secret != nil && volume.Secret.SecretName != "" {
			volumeType = "Secret"
			targetName = volume.Secret.SecretName
			targetUID = e.findResourceUIDOrTrack(resource, "Secret", targetName, resource.Metadata.Namespace, "MOUNTS")
		}

		if targetUID != "" {
			// Build relationship properties
			properties := map[string]interface{}{
				"volume_type": volumeType,
				"volume_name": volume.Name,
			}

			// Add mount details if available
			if mountDetails, exists := volumeMountDetails[volume.Name]; exists {
				properties["mount_path"] = mountDetails.MountPath
				properties["read_only"] = mountDetails.ReadOnly
			}

			relationships = append(relationships, Relationship{
				SourceID:   resource.Metadata.UID,
				TargetID:   targetUID,
				Type:       "MOUNTS",
				Properties: properties,
			})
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
	targetUID := e.findResourceUIDOrTrack(resource, "Node", podSpec.NodeName, "", "RUNS_ON")
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "RUNS_ON",
			Properties: map[string]interface{}{
				"node_name": podSpec.NodeName,
			},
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
	targetUID := e.findResourceUIDOrTrack(resource, "ServiceAccount", serviceAccountName, resource.Metadata.Namespace, "USES")
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "USES",
			Properties: map[string]interface{}{
				"service_account_name": serviceAccountName,
			},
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

		targetUID = e.findResourceUIDOrTrack(resource, roleBinding.RoleRef.Kind, roleBinding.RoleRef.Name, targetNamespace, "BINDS")
		if targetUID != "" {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetUID,
				Type:     "BINDS",
				Properties: map[string]interface{}{
					"role_kind": roleBinding.RoleRef.Kind,
					"role_name": roleBinding.RoleRef.Name,
				},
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

		targetUID := e.findResourceUIDOrTrack(resource, "ServiceAccount", subject.Name, subjectNamespace, "GRANTS")
		if targetUID != "" {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetUID,
				Type:     "GRANTS",
				Properties: map[string]interface{}{
					"subject_kind":      subject.Kind,
					"subject_name":      subject.Name,
					"subject_namespace": subjectNamespace,
				},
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

	// Format selector as string for properties
	selectorStr := ""
	if len(selector) > 0 {
		for k, v := range selector {
			if selectorStr != "" {
				selectorStr += ","
			}
			selectorStr += k + "=" + v
		}
	} else {
		selectorStr = "*" // Empty selector matches all pods
	}

	// Find all pods that match the selector in the same namespace
	// Only search pods in the same namespace (much more efficient than scanning all resources)
	podsInNamespace := e.podsByNamespace[resource.Metadata.Namespace]
	for _, targetResource := range podsInNamespace {
		// Check if all selector labels match
		// Empty selector matches all pods in the namespace
		if e.labelsMatch(selector, targetResource.Metadata.Labels) {
			relationships = append(relationships, Relationship{
				SourceID: resource.Metadata.UID,
				TargetID: targetResource.Metadata.UID,
				Type:     "APPLIES_TO",
				Properties: map[string]interface{}{
					"pod_selector":  selectorStr,
					"match_labels":  len(selector),
					"policy_namespace": resource.Metadata.Namespace,
				},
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
// Creates one relationship per path with path-specific metadata for Graph RAG queries
func (e *RelationshipExtractor) extractRoutesToRelationship(resource kubeview.KubernetesResource) []Relationship {
	var relationships []Relationship

	// Parse Ingress spec to get rules
	var ingressSpec struct {
		Rules []struct {
			Host string `json:"host,omitempty"`
			HTTP *struct {
				Paths []struct {
					Path string `json:"path"`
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

			// Find the Service resource by name
			// Services are namespaced, so use the same namespace as the Ingress
			targetUID := e.findResourceUIDOrTrack(resource, "Service", serviceName, resource.Metadata.Namespace, "ROUTES_TO")
			if targetUID != "" {
				// Build properties with path-specific metadata
				properties := map[string]interface{}{
					"path":         path.Path,
					"service_name": serviceName,
				}

				if rule.Host != "" {
					properties["ingress_host"] = rule.Host
				}

				// Add port information if available
				if path.Backend.Service.Port != nil {
					if path.Backend.Service.Port.Number > 0 {
						properties["port_number"] = path.Backend.Service.Port.Number
					}
					if path.Backend.Service.Port.Name != "" {
						properties["port_name"] = path.Backend.Service.Port.Name
					}
				}

				relationships = append(relationships, Relationship{
					SourceID:   resource.Metadata.UID,
					TargetID:   targetUID,
					Type:       "ROUTES_TO",
					Properties: properties,
				})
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
	targetUID := e.findResourceUIDOrTrack(resource, "PersistentVolume", pvcSpec.VolumeName, "", "CLAIMS")
	if targetUID != "" {
		relationships = append(relationships, Relationship{
			SourceID: resource.Metadata.UID,
			TargetID: targetUID,
			Type:     "CLAIMS",
			Properties: map[string]interface{}{
				"volume_name": pvcSpec.VolumeName,
			},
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
	key := resourceKey{
		kind:      kind,
		name:      name,
		namespace: namespace,
	}
	return e.resourceByName[key]
}

// findResourceUIDOrTrack finds the UID of a resource and tracks it as missing if not found.
func (e *RelationshipExtractor) findResourceUIDOrTrack(
	sourceResource kubeview.KubernetesResource,
	targetKind, targetName, targetNamespace, relationshipType string,
) string {
	uid := e.findResourceUID(targetKind, targetName, targetNamespace)
	if uid == "" {
		// Record missing target
		missing := MissingTarget{
			SourceUID:        sourceResource.Metadata.UID,
			SourceKind:       sourceResource.Kind,
			SourceName:       sourceResource.Metadata.Name,
			TargetKind:       targetKind,
			TargetName:       targetName,
			TargetNamespace:  targetNamespace,
			RelationshipType: relationshipType,
		}
		key := sourceResource.Metadata.UID
		e.missingTargets[key] = append(e.missingTargets[key], missing)
	}
	return uid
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
