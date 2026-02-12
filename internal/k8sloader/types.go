package k8sloader

import (
	"time"
)

// ResourceConfig represents the configuration for resource loading.
type ResourceConfig struct {
	// Resources is the list of resource types to load
	Resources []ResourceSpec `json:"resources" yaml:"resources"`

	// EnableFieldDescriptions enables field description enrichment from OpenAPI schemas
	EnableFieldDescriptions bool `json:"enableFieldDescriptions" yaml:"enableFieldDescriptions"`

	// SchemaCacheTTL is the time-to-live for cached OpenAPI schemas
	SchemaCacheTTL time.Duration `json:"schemaCacheTTL" yaml:"schemaCacheTTL"`
}

// ResourceSpec specifies a Kubernetes resource type to load.
type ResourceSpec struct {
	// Group is the API group (e.g., "apps", "", "cert-manager.io")
	// If empty, the group will be auto-detected from the API server
	Group string `json:"group,omitempty" yaml:"group,omitempty"`

	// Version is the API version (e.g., "v1", "v1beta1")
	// If empty, the preferred version will be used
	Version string `json:"version,omitempty" yaml:"version,omitempty"`

	// Kind is the resource kind or short name (e.g., "Pod", "pods", "Deployment", "deployments")
	// This is the only required field
	Kind string `json:"kind" yaml:"kind"`

	// Namespaced indicates whether the resource is namespaced
	// nil = auto-detect, true = namespaced, false = cluster-scoped
	Namespaced *bool `json:"namespaced,omitempty" yaml:"namespaced,omitempty"`
}

// DefaultResourceConfig returns the default resource configuration.
func DefaultResourceConfig() *ResourceConfig {
	return &ResourceConfig{
		Resources: []ResourceSpec{
			// Core resources
			{Group: "", Kind: "Pod"},
			{Group: "", Kind: "Service"},
			{Group: "", Kind: "ConfigMap"},
			{Group: "", Kind: "Secret"},
			{Group: "", Kind: "PersistentVolumeClaim"},

			// Apps resources
			{Group: "apps", Kind: "Deployment"},
			{Group: "apps", Kind: "ReplicaSet"},
			{Group: "apps", Kind: "StatefulSet"},
			{Group: "apps", Kind: "DaemonSet"},

			// Cluster-scoped resources
			{Group: "", Kind: "Node"},
			{Group: "", Kind: "PersistentVolume"},
			{Group: "", Kind: "Namespace"},
		},
		EnableFieldDescriptions: false,
		SchemaCacheTTL:          time.Hour,
	}
}

// Equals checks if two ResourceSpec instances are equal.
func (r ResourceSpec) Equals(other ResourceSpec) bool {
	if r.Group != other.Group || r.Kind != other.Kind {
		return false
	}

	// Version comparison: empty versions are considered equal
	if r.Version != "" && other.Version != "" && r.Version != other.Version {
		return false
	}

	// Namespaced comparison: nil values are considered equal
	if r.Namespaced != nil && other.Namespaced != nil && *r.Namespaced != *other.Namespaced {
		return false
	}

	return true
}

// String returns a string representation of the ResourceSpec.
func (r ResourceSpec) String() string {
	if r.Group == "" {
		return r.Kind
	}
	return r.Group + "/" + r.Kind
}
