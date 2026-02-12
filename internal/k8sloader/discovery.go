package k8sloader

import (
	"fmt"
	"strings"
	"sync"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
)

// resourceDiscovery implements the ResourceDiscovery interface.
// It discovers available Kubernetes resource types and resolves kind names to GVR.
type resourceDiscovery struct {
	// discoveryClient is the Kubernetes discovery client
	discoveryClient discovery.DiscoveryInterface

	// cache stores discovered API resources by GroupVersion string
	// key: "group/version" (e.g., "apps/v1", "v1" for core)
	// value: list of API resources in that GroupVersion
	cache map[string]*metav1.APIResourceList

	// preferredVersions stores the preferred version for each group+kind
	// key: "group/kind" (e.g., "apps/Deployment", "/Pod" for core)
	// value: preferred version string (e.g., "v1")
	preferredVersions map[string]string

	// resourceToKind stores the mapping from resource name to Kind
	// key: "group/resource" (e.g., "apps/deployments", "/pods" for core)
	// value: Kind name (e.g., "Deployment", "Pod")
	// This enables resolving short names like "pods" to "Pod"
	resourceToKind map[string]string

	// mu protects concurrent access to cache and preferredVersions
	mu sync.RWMutex
}

// NewResourceDiscovery creates a new ResourceDiscovery instance.
// It queries the API server for available resource types on initialization
// and builds a cache of discovered resources.
//
// Parameters:
//   - client: The K8sClient containing the discovery client
//
// Returns:
//   - ResourceDiscovery: The initialized discovery instance
//   - error: An error if discovery initialization fails
func NewResourceDiscovery(client *K8sClient) (ResourceDiscovery, error) {
	rd := &resourceDiscovery{
		discoveryClient:   client.DiscoveryClient(),
		cache:             make(map[string]*metav1.APIResourceList),
		preferredVersions: make(map[string]string),
		resourceToKind:    make(map[string]string),
	}

	// Perform initial discovery
	if err := rd.Refresh(); err != nil {
		return nil, fmt.Errorf("failed to perform initial resource discovery: %w", err)
	}

	return rd, nil
}

// Refresh refreshes the cached resource list by querying the API server.
// This method is thread-safe and can be called to update the cache.
func (rd *resourceDiscovery) Refresh() error {
	// Fetch all API resources from the server
	_, apiResourceLists, err := rd.discoveryClient.ServerGroupsAndResources()
	if err != nil {
		// Partial errors are acceptable (some API groups may be unavailable)
		// Check if we got any resources despite the error
		if apiResourceLists == nil || len(apiResourceLists) == 0 {
			return fmt.Errorf("failed to discover API resources: %w", err)
		}
		// Log warning but continue with partial results
		// In production, this would use a proper logger
	}

	rd.mu.Lock()
	defer rd.mu.Unlock()

	// Clear existing cache
	rd.cache = make(map[string]*metav1.APIResourceList)
	rd.preferredVersions = make(map[string]string)
	rd.resourceToKind = make(map[string]string)

	// Build cache from discovered resources
	for _, resourceList := range apiResourceLists {
		if resourceList == nil {
			continue
		}

		// Parse GroupVersion
		gv, err := schema.ParseGroupVersion(resourceList.GroupVersion)
		if err != nil {
			// Skip invalid group versions
			continue
		}

		// Store in cache
		key := gv.String()
		rd.cache[key] = resourceList

		// Track preferred versions for each kind
		for _, resource := range resourceList.APIResources {
			// Build key as "group/kind"
			groupKindKey := rd.makeGroupKindKey(gv.Group, resource.Kind)

			// If this is the first version we've seen for this group/kind,
			// or if we haven't set a preferred version yet, use this one
			if _, exists := rd.preferredVersions[groupKindKey]; !exists {
				rd.preferredVersions[groupKindKey] = gv.Version
			}

			// Build resource name to Kind mapping for short name support
			groupResourceKey := rd.makeGroupResourceKey(gv.Group, resource.Name)
			rd.resourceToKind[groupResourceKey] = resource.Kind
		}
	}

	// Fetch preferred versions from API groups
	apiGroupList, err := rd.discoveryClient.ServerGroups()
	if err == nil && apiGroupList != nil {
		for _, group := range apiGroupList.Groups {
			if group.PreferredVersion.Version != "" {
				// Update preferred versions for all kinds in this group
				for groupKindKey := range rd.preferredVersions {
					// Check if this key belongs to this group
					parts := strings.SplitN(groupKindKey, "/", 2)
					if len(parts) == 2 && parts[0] == group.Name {
						// Update to preferred version
						rd.preferredVersions[groupKindKey] = group.PreferredVersion.Version
					}
				}
			}
		}
	}

	return nil
}

// ResolveGVR resolves a ResourceSpec to a GroupVersionResource.
// If the version is specified in the spec, it uses that version directly.
// Otherwise, it uses the preferred version for the resource.
// Supports both Kind names (e.g., "Pod") and short names (e.g., "pods").
// If group is not specified, it will be auto-detected from the API server.
func (rd *resourceDiscovery) ResolveGVR(spec ResourceSpec) (schema.GroupVersionResource, error) {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	// If group is not specified, try to auto-detect it
	group := spec.Group
	if group == "" {
		detectedGroup, kind, err := rd.detectGroupAndKind(spec.Kind)
		if err != nil {
			// If auto-detection fails, assume it's a core resource (empty group)
			// and let the normal resolution handle it
			group = ""
		} else {
			group = detectedGroup
			// Use the detected Kind name for consistency
			spec.Kind = kind
		}
	}

	// Normalize the Kind field to handle both Kind names and short names
	normalizedKind := rd.normalizeResourceName(group, spec.Kind)

	// If version is specified, use it directly
	if spec.Version != "" {
		resource, err := rd.kindToResource(normalizedKind)
		if err != nil {
			return schema.GroupVersionResource{}, err
		}

		return schema.GroupVersionResource{
			Group:    group,
			Version:  spec.Version,
			Resource: resource,
		}, nil
	}

	// Otherwise, find preferred version
	version, err := rd.getPreferredVersionLocked(group, normalizedKind)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}

	resource, err := rd.kindToResource(normalizedKind)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}

	return schema.GroupVersionResource{
		Group:    group,
		Version:  version,
		Resource: resource,
	}, nil
}

// IsNamespaced returns whether a resource is namespaced.
// It looks up the resource in the cache to determine its scope.
func (rd *resourceDiscovery) IsNamespaced(gvr schema.GroupVersionResource) bool {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	// Look up the resource in cache
	key := gvr.GroupVersion().String()
	resourceList, ok := rd.cache[key]
	if !ok {
		// Default to false if not found (safer for cluster-scoped operations)
		return false
	}

	// Find the specific resource
	for _, resource := range resourceList.APIResources {
		if resource.Name == gvr.Resource {
			return resource.Namespaced
		}
	}

	// Default to false if not found
	return false
}

// GetPreferredVersion returns the preferred API version for a resource.
// It uses the server's preferred version if available, otherwise returns
// the first version found in the cache.
func (rd *resourceDiscovery) GetPreferredVersion(group, kind string) (string, error) {
	rd.mu.RLock()
	defer rd.mu.RUnlock()

	return rd.getPreferredVersionLocked(group, kind)
}

// getPreferredVersionLocked is the internal implementation of GetPreferredVersion
// that assumes the lock is already held.
func (rd *resourceDiscovery) getPreferredVersionLocked(group, kind string) (string, error) {
	groupKindKey := rd.makeGroupKindKey(group, kind)

	// Check if we have a preferred version cached
	if version, ok := rd.preferredVersions[groupKindKey]; ok {
		return version, nil
	}

	// If not found, search through all versions to find any version
	// that has this kind
	for gvKey, resourceList := range rd.cache {
		gv, err := schema.ParseGroupVersion(gvKey)
		if err != nil {
			continue
		}

		// Check if this is the right group
		if gv.Group != group {
			continue
		}

		// Check if this version has the kind
		for _, resource := range resourceList.APIResources {
			if resource.Kind == kind {
				// Found it! Cache and return this version
				rd.preferredVersions[groupKindKey] = gv.Version
				return gv.Version, nil
			}
		}
	}

	return "", fmt.Errorf("resource not found: group=%s, kind=%s", group, kind)
}

// kindToResource converts a Kind name to a resource name.
// This implements basic pluralization rules for Kubernetes resources.
//
// Examples:
//   - Pod -> pods
//   - Service -> services
//   - Ingress -> ingresses
//   - NetworkPolicy -> networkpolicies
func (rd *resourceDiscovery) kindToResource(kind string) (string, error) {
	if kind == "" {
		return "", fmt.Errorf("kind cannot be empty")
	}

	// Convert to lowercase
	lower := strings.ToLower(kind)

	// Check if it's already a plural resource name (ends with 's' but not 'ss')
	// Common plural resources: pods, services, endpoints, nodes, etc.
	if strings.HasSuffix(lower, "s") && !strings.HasSuffix(lower, "ss") {
		// Check if this looks like it's already plural by checking common patterns
		// Most Kubernetes resources that end in 's' are already plural
		// Exceptions are resources like "Ingress" which need "es"

		// Special cases that need "es" even though they end in "s"
		specialCases := []string{"ingress", "address", "process", "class"}
		for _, special := range specialCases {
			if strings.HasSuffix(lower, special) {
				return lower + "es", nil
			}
		}

		// Already plural (e.g., "pods", "services", "endpoints")
		return lower, nil
	}

	// Apply pluralization rules
	switch {
	case strings.HasSuffix(lower, "y"):
		// Replace 'y' with 'ies' (e.g., "NetworkPolicy" -> "networkpolicies")
		return lower[:len(lower)-1] + "ies", nil
	case strings.HasSuffix(lower, "x"):
		// Add 'es' (e.g., "Index" -> "indexes")
		return lower + "es", nil
	default:
		// Default: add 's' (e.g., "Pod" -> "pods")
		return lower + "s", nil
	}
}

// makeGroupKindKey creates a cache key from group and kind.
// For core resources (empty group), the key is "/Kind".
// For other resources, the key is "group/Kind".
func (rd *resourceDiscovery) makeGroupKindKey(group, kind string) string {
	if group == "" {
		return "/" + kind
	}
	return group + "/" + kind
}

// makeGroupResourceKey creates a cache key from group and resource name.
// For core resources (empty group), the key is "/resource".
// For other resources, the key is "group/resource".
func (rd *resourceDiscovery) makeGroupResourceKey(group, resource string) string {
	if group == "" {
		return "/" + resource
	}
	return group + "/" + resource
}

// normalizeResourceName resolves a resource specification to a Kind name.
// It handles both Kind names (e.g., "Pod") and short names (e.g., "pods").
// The resolution is case-insensitive.
//
// Resolution order:
// 1. Check if it's a known resource name (short name) from API server
// 2. Check if it's a known Kind name
// 3. Return original input if not found (error will be caught later)
func (rd *resourceDiscovery) normalizeResourceName(group, name string) string {
	// First, check if it's an exact Kind match (case-sensitive)
	groupKindKey := rd.makeGroupKindKey(group, name)
	if _, exists := rd.preferredVersions[groupKindKey]; exists {
		return name
	}

	// Second, check if it's a resource name (short name) from API server
	// Resource names are lowercase, so normalize for lookup
	normalized := strings.ToLower(name)
	groupResourceKey := rd.makeGroupResourceKey(group, normalized)
	if kind, exists := rd.resourceToKind[groupResourceKey]; exists {
		return kind
	}

	// Return original input if we can't resolve it
	// The error will be caught later in ResolveGVR
	return name
}

// detectGroupAndKind attempts to auto-detect the API group for a resource name or Kind.
// It searches through all cached resources to find a match.
// Returns the group and normalized Kind name if found.
func (rd *resourceDiscovery) detectGroupAndKind(name string) (string, string, error) {
	normalized := strings.ToLower(name)

	// First, try to find it as a resource name (short name)
	for key, kind := range rd.resourceToKind {
		// key format: "group/resource" or "/resource" for core
		parts := strings.SplitN(key, "/", 2)
		if len(parts) != 2 {
			continue
		}

		resource := parts[1]
		if resource == normalized {
			// Found it! Return the group and Kind
			group := parts[0]
			return group, kind, nil
		}
	}

	// Second, try to find it as an exact Kind name (case-sensitive)
	for key := range rd.preferredVersions {
		// key format: "group/Kind" or "/Kind" for core
		parts := strings.SplitN(key, "/", 2)
		if len(parts) != 2 {
			continue
		}

		kind := parts[1]
		if kind == name { // Exact match, case-sensitive
			// Found it! Return the group and Kind
			group := parts[0]
			return group, kind, nil
		}
	}

	return "", "", fmt.Errorf("resource %q not found in any API group", name)
}
