package k8sloader

import (
	"context"

	"kube-kg/internal/kubeview"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ConfigManager manages resource configuration from a mounted file.
type ConfigManager interface {
	// GetResourceConfig returns the current resource configuration
	GetResourceConfig() (*ResourceConfig, error)
}

// ResourceLoader loads Kubernetes resources and converts them to graph nodes.
type ResourceLoader interface {
	// InitialSync performs initial synchronization of all configured resources
	InitialSync(ctx context.Context) error

	// LoadResource loads a specific resource and returns it as KubernetesResource
	LoadResource(ctx context.Context, gvr schema.GroupVersionResource, namespace, name string) (*kubeview.KubernetesResource, error)

	// ListResources lists all resources of a given type
	ListResources(ctx context.Context, gvr schema.GroupVersionResource, namespace string) ([]kubeview.KubernetesResource, error)
}

// ResourceWatcher watches Kubernetes resources for real-time updates.
type ResourceWatcher interface {
	// StartWatching starts watch streams for all configured resources
	// TODO: Once ConfigManager is integrated, remove the resources parameter
	// and retrieve configuration from ConfigManager instead
	StartWatching(ctx context.Context, resources []ResourceSpec) error

	// StopWatching stops all watch streams
	StopWatching()

	// UpdateWatchList updates the list of resources being watched
	UpdateWatchList(resources []ResourceSpec) error
}

// ResourceDiscovery discovers available Kubernetes resource types and resolves kind names to GVR.
type ResourceDiscovery interface {
	// ResolveGVR resolves a ResourceSpec to a GroupVersionResource
	ResolveGVR(spec ResourceSpec) (schema.GroupVersionResource, error)

	// IsNamespaced returns whether a resource is namespaced
	IsNamespaced(gvr schema.GroupVersionResource) bool

	// GetPreferredVersion returns the preferred API version for a resource
	GetPreferredVersion(group, kind string) (string, error)

	// Refresh refreshes the cached resource list
	Refresh() error
}
