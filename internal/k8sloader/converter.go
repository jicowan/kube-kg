package k8sloader

import (
	"encoding/json"
	"fmt"

	"kube-kg/internal/kubeview"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// ConvertToKubernetesResource converts an unstructured.Unstructured object to a kubeview.KubernetesResource.
// This function extracts all relevant fields from the unstructured object and marshals spec and status
// to json.RawMessage for compatibility with the existing graph processing logic.
//
// Requirements: 7.1, 7.2
func ConvertToKubernetesResource(obj *unstructured.Unstructured) (*kubeview.KubernetesResource, error) {
	if obj == nil {
		return nil, fmt.Errorf("unstructured object is nil")
	}

	resource := &kubeview.KubernetesResource{
		APIVersion: obj.GetAPIVersion(),
		Kind:       obj.GetKind(),
		Metadata: kubeview.ObjectMeta{
			Name:              obj.GetName(),
			Namespace:         obj.GetNamespace(),
			UID:               string(obj.GetUID()),
			ResourceVersion:   obj.GetResourceVersion(),
			CreationTimestamp: obj.GetCreationTimestamp().Time,
			Labels:            obj.GetLabels(),
			Annotations:       obj.GetAnnotations(),
			Finalizers:        obj.GetFinalizers(),
		},
	}

	// Extract spec if present
	if spec, found, err := unstructured.NestedMap(obj.Object, "spec"); err != nil {
		return nil, fmt.Errorf("failed to extract spec: %w", err)
	} else if found && spec != nil {
		specBytes, err := json.Marshal(spec)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal spec: %w", err)
		}
		resource.Spec = json.RawMessage(specBytes)
	}

	// Extract status if present
	if status, found, err := unstructured.NestedMap(obj.Object, "status"); err != nil {
		return nil, fmt.Errorf("failed to extract status: %w", err)
	} else if found && status != nil {
		statusBytes, err := json.Marshal(status)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal status: %w", err)
		}
		resource.Status = json.RawMessage(statusBytes)
	}

	// Extract owner references
	ownerRefs := obj.GetOwnerReferences()
	if len(ownerRefs) > 0 {
		resource.Metadata.OwnerReferences = make([]json.RawMessage, len(ownerRefs))
		for i, ref := range ownerRefs {
			refBytes, err := json.Marshal(ref)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal owner reference %d: %w", i, err)
			}
			resource.Metadata.OwnerReferences[i] = json.RawMessage(refBytes)
		}
	}

	// Extract managed fields
	managedFields := obj.GetManagedFields()
	if len(managedFields) > 0 {
		resource.Metadata.ManagedFields = make([]json.RawMessage, len(managedFields))
		for i, field := range managedFields {
			fieldBytes, err := json.Marshal(field)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal managed field %d: %w", i, err)
			}
			resource.Metadata.ManagedFields[i] = json.RawMessage(fieldBytes)
		}
	}

	return resource, nil
}
