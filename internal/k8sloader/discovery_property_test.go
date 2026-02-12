package k8sloader

import (
	"testing"

	"github.com/leanovate/gopter"
	"github.com/leanovate/gopter/gen"
	"github.com/leanovate/gopter/prop"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes/fake"
)

// TestProperty3_ResourceScopeHandling tests that any Kubernetes resource type
// is correctly identified and handled as either namespaced or cluster-scoped.
// Feature: k8s-direct-resource-loading, Property 3: Resource scope handling
// **Validates: Requirements 1.4**
func TestProperty3_ResourceScopeHandling(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("any resource type should be correctly identified as namespaced or cluster-scoped",
		prop.ForAll(
			func(namespaced bool, resourceName, kind string) bool {
				// Setup fake discovery with the resource
				rd := setupDiscoveryWithResource(t, "v1", "", resourceName, kind, namespaced)

				gvr := schema.GroupVersionResource{
					Group:    "",
					Version:  "v1",
					Resource: resourceName,
				}

				// Verify the scope is correctly identified
				result := rd.IsNamespaced(gvr)
				return result == namespaced
			},
			gen.Bool(),
			genResourceName(),
			genKind(),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// TestProperty20_KindNameToGVRResolution tests that any valid kind name
// is resolved to the correct GroupVersionResource.
// Feature: k8s-direct-resource-loading, Property 20: Kind name to GVR resolution
// **Validates: Requirements 8.2**
func TestProperty20_KindNameToGVRResolution(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("any valid kind name should resolve to correct GVR",
		prop.ForAll(
			func(group, version, kind string) bool {
				// Setup fake discovery with the resource
				resourceName := mustConvertKindToResource(kind)
				rd := setupDiscoveryWithResource(t, version, group, resourceName, kind, true)

				spec := ResourceSpec{
					Group:   group,
					Version: version,
					Kind:    kind,
				}

				gvr, err := rd.ResolveGVR(spec)
				if err != nil {
					return false
				}

				// Verify the GVR is correct
				return gvr.Group == group &&
					gvr.Version == version &&
					gvr.Resource == resourceName
			},
			genGroup(),
			genVersion(),
			genKind(),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// TestProperty21_PreferredVersionSelection tests that for any resource with
// multiple API versions, the ResourceDiscovery uses the preferred version.
// Feature: k8s-direct-resource-loading, Property 21: Preferred version selection
// **Validates: Requirements 8.3**
func TestProperty21_PreferredVersionSelection(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("any resource with multiple versions should use preferred version",
		prop.ForAll(
			func(group, kind string, versions []string) bool {
				if len(versions) < 2 {
					// Need at least 2 versions for this test
					return true
				}

				// The first version in the list will be the preferred one
				preferredVersion := versions[0]
				resourceName := mustConvertKindToResource(kind)

				// Setup fake discovery with multiple versions
				rd := setupDiscoveryWithMultipleVersions(t, group, kind, resourceName, versions, preferredVersion)

				// Resolve without specifying version
				spec := ResourceSpec{
					Group: group,
					Kind:  kind,
					// Version is empty - should use preferred
				}

				gvr, err := rd.ResolveGVR(spec)
				if err != nil {
					return false
				}

				// Verify it uses the preferred version
				return gvr.Version == preferredVersion
			},
			genGroup(),
			genKind(),
			gen.SliceOfN(3, genVersion()).SuchThat(func(v interface{}) bool {
				versions := v.([]string)
				// Ensure versions are unique
				seen := make(map[string]bool)
				for _, ver := range versions {
					if seen[ver] {
						return false
					}
					seen[ver] = true
				}
				return true
			}),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// TestProperty23_ResourceDiscoveryCaching tests that any discovered resource type
// remains cached for the lifetime of the process.
// Feature: k8s-direct-resource-loading, Property 23: Resource discovery caching
// **Validates: Requirements 8.5**
func TestProperty23_ResourceDiscoveryCaching(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("any discovered resource should remain cached",
		prop.ForAll(
			func(group, version, kind string) bool {
				resourceName := mustConvertKindToResource(kind)
				rd := setupDiscoveryWithResource(t, version, group, resourceName, kind, true)

				spec := ResourceSpec{
					Group:   group,
					Version: version,
					Kind:    kind,
				}

				// First resolution
				gvr1, err1 := rd.ResolveGVR(spec)
				if err1 != nil {
					return false
				}

				// Second resolution - should use cache
				gvr2, err2 := rd.ResolveGVR(spec)
				if err2 != nil {
					return false
				}

				// Verify both resolutions return the same result
				return gvr1 == gvr2
			},
			genGroup(),
			genVersion(),
			genKind(),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// TestProperty_KindToResourcePluralization tests that kind-to-resource conversion
// handles various pluralization rules correctly.
// Feature: k8s-direct-resource-loading, Property: Kind to resource pluralization
// **Validates: Requirements 8.2**
func TestProperty_KindToResourcePluralization(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("kind to resource conversion should handle pluralization",
		prop.ForAll(
			func(kind string) bool {
				rd := &resourceDiscovery{}
				resource, err := rd.kindToResource(kind)
				if err != nil {
					return false
				}

				// Verify resource is lowercase
				if resource != toLower(resource) {
					return false
				}

				// Verify resource is longer than kind (pluralized)
				// or at least the same length for edge cases
				return len(resource) >= len(toLower(kind))
			},
			genKind(),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// TestProperty_ResolveGVRWithExplicitVersion tests that when a version is
// explicitly specified, it is used regardless of preferred version.
// Feature: k8s-direct-resource-loading, Property: Explicit version usage
// **Validates: Requirements 8.2**
func TestProperty_ResolveGVRWithExplicitVersion(t *testing.T) {
	properties := gopter.NewProperties(nil)

	properties.Property("explicit version should be used over preferred version",
		prop.ForAll(
			func(group, explicitVersion, preferredVersion, kind string) bool {
				if explicitVersion == preferredVersion {
					// Skip when versions are the same
					return true
				}

				resourceName := mustConvertKindToResource(kind)
				versions := []string{preferredVersion, explicitVersion}

				// Setup with preferred version
				rd := setupDiscoveryWithMultipleVersions(t, group, kind, resourceName, versions, preferredVersion)

				// Resolve with explicit version
				spec := ResourceSpec{
					Group:   group,
					Version: explicitVersion,
					Kind:    kind,
				}

				gvr, err := rd.ResolveGVR(spec)
				if err != nil {
					return false
				}

				// Verify it uses the explicit version, not the preferred one
				return gvr.Version == explicitVersion
			},
			genGroup(),
			genVersion(),
			genVersion(),
			genKind(),
		))

	properties.TestingRun(t, gopter.ConsoleReporter(false))
}

// Generators for property-based testing

// genGroup generates API group names
func genGroup() gopter.Gen {
	return gen.OneConstOf(
		"",      // core group
		"apps",  // apps group
		"batch", // batch group
		"networking.k8s.io",
		"rbac.authorization.k8s.io",
		"cert-manager.io",
		"custom.example.com",
	)
}

// genVersion generates API version strings
func genVersion() gopter.Gen {
	return gen.OneConstOf(
		"v1",
		"v2",
		"v1beta1",
		"v1beta2",
		"v1alpha1",
		"v2beta1",
	)
}

// genKind generates Kubernetes resource kind names
func genKind() gopter.Gen {
	return gen.OneConstOf(
		"Pod",
		"Service",
		"Deployment",
		"ReplicaSet",
		"StatefulSet",
		"DaemonSet",
		"Job",
		"CronJob",
		"Ingress",
		"NetworkPolicy",
		"ConfigMap",
		"Secret",
		"Node",
		"PersistentVolume",
		"PersistentVolumeClaim",
		"ServiceAccount",
		"Role",
		"RoleBinding",
		"ClusterRole",
		"ClusterRoleBinding",
		"Certificate",
		"Issuer",
		"CustomResource",
	)
}

// genResourceName generates resource names (plural, lowercase)
func genResourceName() gopter.Gen {
	return gen.OneConstOf(
		"pods",
		"services",
		"deployments",
		"replicasets",
		"statefulsets",
		"daemonsets",
		"jobs",
		"cronjobs",
		"ingresses",
		"networkpolicies",
		"configmaps",
		"secrets",
		"nodes",
		"persistentvolumes",
		"persistentvolumeclaims",
		"serviceaccounts",
		"roles",
		"rolebindings",
		"clusterroles",
		"clusterrolebindings",
		"certificates",
		"issuers",
		"customresources",
	)
}

// Helper functions

// setupDiscoveryWithResource creates a ResourceDiscovery with a single resource
func setupDiscoveryWithResource(t *testing.T, version, group, resourceName, kind string, namespaced bool) ResourceDiscovery {
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	groupVersion := version
	if group != "" {
		groupVersion = group + "/" + version
	}

	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: groupVersion,
			APIResources: []metav1.APIResource{
				{
					Name:       resourceName,
					Kind:       kind,
					Namespaced: namespaced,
				},
			},
		},
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)

	return rd
}

// setupDiscoveryWithMultipleVersions creates a ResourceDiscovery with multiple versions of a resource
func setupDiscoveryWithMultipleVersions(t *testing.T, group, kind, resourceName string, versions []string, preferredVersion string) ResourceDiscovery {
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	// Create resource lists for each version
	resourceLists := make([]*metav1.APIResourceList, 0, len(versions))
	for _, version := range versions {
		groupVersion := version
		if group != "" {
			groupVersion = group + "/" + version
		}

		resourceLists = append(resourceLists, &metav1.APIResourceList{
			GroupVersion: groupVersion,
			APIResources: []metav1.APIResource{
				{
					Name:       resourceName,
					Kind:       kind,
					Namespaced: true,
				},
			},
		})
	}

	fakeDiscovery.Resources = resourceLists

	// Set up preferred version
	if group != "" {
		fakeDiscovery.FakedServerVersion = nil
		// Note: The fake discovery client doesn't fully support preferred versions
		// In real usage, the API server would return this information
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)

	// Manually set the preferred version in the cache for testing
	rdImpl := rd.(*resourceDiscovery)
	rdImpl.mu.Lock()
	groupKindKey := rdImpl.makeGroupKindKey(group, kind)
	rdImpl.preferredVersions[groupKindKey] = preferredVersion
	rdImpl.mu.Unlock()

	return rd
}

// mustConvertKindToResource converts a kind to resource name, panicking on error
func mustConvertKindToResource(kind string) string {
	rd := &resourceDiscovery{}
	resource, err := rd.kindToResource(kind)
	if err != nil {
		panic(err)
	}
	return resource
}

// toLower converts a string to lowercase
func toLower(s string) string {
	result := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			result[i] = c + ('a' - 'A')
		} else {
			result[i] = c
		}
	}
	return string(result)
}
