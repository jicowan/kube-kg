package graph

import (
	"kube-kg/internal/kubeview"
)

// Node represents a node in the graph.
type Node struct {
	ID         string                 `json:"id"`
	Label      string                 `json:"label"`
	Properties map[string]interface{} `json:"properties"`
}

// Relationship represents a relationship between two nodes in the graph.
type Relationship struct {
	SourceID   string                 `json:"sourceId"`
	TargetID   string                 `json:"targetId"`
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties,omitempty"`
}

// KubernetesResourceToNode converts a Kubernetes resource to a graph node.
func KubernetesResourceToNode(resource kubeview.KubernetesResource) Node {
	properties := make(map[string]interface{})
	properties["name"] = resource.Metadata.Name
	properties["namespace"] = resource.Metadata.Namespace
	properties["creationTimestamp"] = resource.Metadata.CreationTimestamp
	properties["uid"] = resource.Metadata.UID

	// Add all labels and annotations as properties
	for k, v := range resource.Metadata.Labels {
		properties["label."+k] = v
	}
	for k, v := range resource.Metadata.Annotations {
		properties["annotation."+k] = v
	}

	// Add configuration metadata for Graph RAG queries
	configMetadata := ExtractConfigMetadata(resource)
	for key, value := range configMetadata {
		properties["config."+key] = value
	}

	// Add status metadata for health and status queries
	statusMetadata := ExtractStatusMetadata(resource)
	for key, value := range statusMetadata {
		properties["status."+key] = value
	}

	return Node{
		ID:         resource.Metadata.UID,
		Label:      resource.Kind,
		Properties: properties,
	}
}

// ExtractRelationships extracts relationships from a Kubernetes resource.
// This function maintains backward compatibility with the existing API.
// It uses the new RelationshipExtractor internally.
func ExtractRelationships(resource kubeview.KubernetesResource, resources []kubeview.KubernetesResource) []Relationship {
	extractor := NewRelationshipExtractor(resources)
	return extractor.ExtractAll(resource)
}
