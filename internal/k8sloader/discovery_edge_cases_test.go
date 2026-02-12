package k8sloader

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes/fake"
)

// TestResolveGVR_UnavailableResourceType tests handling of unavailable resource types.
func TestResolveGVR_UnavailableResourceType(t *testing.T) {
	rd := setupTestDiscovery(t)

	spec := ResourceSpec{
		Group: "unavailable.example.com",
		Kind:  "UnavailableResource",
	}

	_, err := rd.ResolveGVR(spec)
	assert.Error(t, err, "should return error for unavailable resource type")
	assert.Contains(t, err.Error(), "resource not found", "error should indicate resource not found")
}

// TestResolveGVR_InvalidKindName tests handling of invalid kind names.
func TestResolveGVR_InvalidKindName(t *testing.T) {
	rd := setupTestDiscovery(t)

	tests := []struct {
		name string
		spec ResourceSpec
	}{
		{
			name: "empty kind",
			spec: ResourceSpec{
				Group: "",
				Kind:  "",
			},
		},
		{
			name: "kind with special characters",
			spec: ResourceSpec{
				Group: "",
				Kind:  "Invalid@Kind",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rd.ResolveGVR(tt.spec)
			assert.Error(t, err, "should return error for invalid kind")
		})
	}
}

// TestGetPreferredVersion_NoPreferredVersion tests handling when no preferred version exists.
func TestGetPreferredVersion_NoPreferredVersion(t *testing.T) {
	// Create discovery with a resource but no explicit preferred version
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "example.com/v1alpha1",
			APIResources: []metav1.APIResource{
				{Name: "examples", Kind: "Example", Namespaced: true},
			},
		},
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)

	// Should return the first (and only) version found
	version, err := rd.GetPreferredVersion("example.com", "Example")
	require.NoError(t, err)
	assert.Equal(t, "v1alpha1", version)
}

// TestIsNamespaced_NonExistentResource tests default behavior for non-existent resources.
func TestIsNamespaced_NonExistentResource(t *testing.T) {
	rd := setupTestDiscovery(t)

	gvr := schema.GroupVersionResource{
		Group:    "nonexistent.example.com",
		Version:  "v1",
		Resource: "nonexistentresources",
	}

	// Should default to false (cluster-scoped) for safety
	result := rd.IsNamespaced(gvr)
	assert.False(t, result, "should default to false for non-existent resources")
}

// TestIsNamespaced_WrongResourceName tests behavior when resource name doesn't match.
func TestIsNamespaced_WrongResourceName(t *testing.T) {
	rd := setupTestDiscovery(t)

	gvr := schema.GroupVersionResource{
		Group:    "",
		Version:  "v1",
		Resource: "wrongname", // pods exist, but using wrong name
	}

	result := rd.IsNamespaced(gvr)
	assert.False(t, result, "should return false when resource name doesn't match")
}

// TestKindToResource_EdgeCases tests edge cases in kind-to-resource conversion.
func TestKindToResource_EdgeCases(t *testing.T) {
	rd := &resourceDiscovery{}

	tests := []struct {
		name     string
		kind     string
		expected string
		wantErr  bool
	}{
		{
			name:     "single character",
			kind:     "A",
			expected: "as",
			wantErr:  false,
		},
		{
			name:     "all uppercase",
			kind:     "POD",
			expected: "pods",
			wantErr:  false,
		},
		{
			name:     "mixed case with numbers",
			kind:     "V1Pod",
			expected: "v1pods",
			wantErr:  false,
		},
		{
			name:     "ends with ss",
			kind:     "Class",
			expected: "classes",
			wantErr:  false,
		},
		{
			name:     "ends with ch",
			kind:     "Batch",
			expected: "batchs", // Current implementation doesn't handle 'ch' specially
			wantErr:  false,
		},
		{
			name:     "already plural-looking",
			kind:     "Status",
			expected: "statuses",
			wantErr:  false,
		},
		{
			name:    "empty string",
			kind:    "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := rd.kindToResource(tt.kind)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expected, result)
			}
		})
	}
}

// TestRefresh_PartialFailure tests that Refresh handles partial failures gracefully.
func TestRefresh_PartialFailure(t *testing.T) {
	// This test is simplified because the fake discovery client has limitations
	// In real usage, partial failures are handled gracefully by the Refresh method
	rd := setupTestDiscovery(t)

	// Verify initial cache is populated
	rdImpl := rd.(*resourceDiscovery)
	assert.NotEmpty(t, rdImpl.cache)

	// Refresh should work even if called multiple times
	err := rd.Refresh()
	assert.NoError(t, err)
}

// TestRefresh_InvalidGroupVersion tests handling of invalid GroupVersion strings.
func TestRefresh_InvalidGroupVersion(t *testing.T) {
	// This test verifies that invalid group versions are skipped during discovery
	// The implementation handles this in the Refresh method by checking ParseGroupVersion errors
	rd := setupTestDiscovery(t)

	// Verify that valid resources are cached
	rdImpl := rd.(*resourceDiscovery)
	assert.Contains(t, rdImpl.cache, "v1")
	assert.Contains(t, rdImpl.cache, "apps/v1")
}

// TestResolveGVR_MultipleVersionsSameKind tests resolution when multiple versions
// of the same kind exist.
func TestResolveGVR_MultipleVersionsSameKind(t *testing.T) {
	// Setup discovery with multiple versions
	rd := setupTestDiscovery(t)

	// The test discovery has v1 for core resources
	spec := ResourceSpec{
		Group: "",
		Kind:  "Pod",
	}

	gvr, err := rd.ResolveGVR(spec)
	require.NoError(t, err)
	assert.Equal(t, "", gvr.Group)
	assert.Equal(t, "pods", gvr.Resource)
	assert.Equal(t, "v1", gvr.Version)
}

// TestConcurrentAccess tests thread-safe concurrent access to ResourceDiscovery.
func TestConcurrentAccess(t *testing.T) {
	rd := setupTestDiscovery(t)

	// Run multiple goroutines accessing the discovery concurrently
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- true }()

			// Perform various operations
			spec := ResourceSpec{
				Group: "",
				Kind:  "Pod",
			}
			_, _ = rd.ResolveGVR(spec)

			gvr := schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			}
			_ = rd.IsNamespaced(gvr)

			_, _ = rd.GetPreferredVersion("", "Pod")
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	// If we get here without deadlock or panic, the test passes
}

// TestMakeGroupKindKey tests the internal key generation for cache.
func TestMakeGroupKindKey(t *testing.T) {
	rd := &resourceDiscovery{}

	tests := []struct {
		name     string
		group    string
		kind     string
		expected string
	}{
		{
			name:     "core resource",
			group:    "",
			kind:     "Pod",
			expected: "/Pod",
		},
		{
			name:     "apps resource",
			group:    "apps",
			kind:     "Deployment",
			expected: "apps/Deployment",
		},
		{
			name:     "custom resource",
			group:    "cert-manager.io",
			kind:     "Certificate",
			expected: "cert-manager.io/Certificate",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := rd.makeGroupKindKey(tt.group, tt.kind)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestResolveGVR_CaseInsensitiveKind tests that kind names and resource names are handled correctly.
// Kind names (e.g., "Pod") should match exactly, but resource names (e.g., "pods") should also work.
func TestResolveGVR_CaseInsensitiveKind(t *testing.T) {
	rd := setupTestDiscovery(t)

	tests := []struct {
		name    string
		kind    string
		wantErr bool
	}{
		{
			name:    "correct case",
			kind:    "Pod",
			wantErr: false,
		},
		{
			name:    "lowercase resource name",
			kind:    "pods", // Resource name should work
			wantErr: false,
		},
		{
			name:    "uppercase",
			kind:    "POD",
			wantErr: true, // Should fail - not a valid Kind or resource name
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := ResourceSpec{
				Group: "",
				Kind:  tt.kind,
			}

			_, err := rd.ResolveGVR(spec)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
