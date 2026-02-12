package k8sloader

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/version"
	fakediscovery "k8s.io/client-go/discovery/fake"
	"k8s.io/client-go/kubernetes/fake"
)

// TestNewResourceDiscovery tests the creation of a new ResourceDiscovery instance.
func TestNewResourceDiscovery(t *testing.T) {
	// Create a fake K8s client
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	// Set up fake API resources
	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Namespaced: true},
				{Name: "services", Kind: "Service", Namespaced: true},
				{Name: "nodes", Kind: "Node", Namespaced: false},
			},
		},
		{
			GroupVersion: "apps/v1",
			APIResources: []metav1.APIResource{
				{Name: "deployments", Kind: "Deployment", Namespaced: true},
				{Name: "replicasets", Kind: "ReplicaSet", Namespaced: true},
			},
		},
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	// Create ResourceDiscovery
	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)
	require.NotNil(t, rd)

	// Verify that the discovery was successful by checking cache
	rdImpl := rd.(*resourceDiscovery)
	assert.NotEmpty(t, rdImpl.cache)
	assert.Contains(t, rdImpl.cache, "v1")
	assert.Contains(t, rdImpl.cache, "apps/v1")
}

// TestResourceDiscovery_ResolveGVR tests GVR resolution.
func TestResourceDiscovery_ResolveGVR(t *testing.T) {
	rd := setupTestDiscovery(t)

	tests := []struct {
		name     string
		spec     ResourceSpec
		expected schema.GroupVersionResource
		wantErr  bool
	}{
		{
			name: "core resource with explicit version",
			spec: ResourceSpec{
				Group:   "",
				Version: "v1",
				Kind:    "Pod",
			},
			expected: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			wantErr: false,
		},
		{
			name: "core resource without version",
			spec: ResourceSpec{
				Group: "",
				Kind:  "Service",
			},
			expected: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "services",
			},
			wantErr: false,
		},
		{
			name: "apps resource with explicit version",
			spec: ResourceSpec{
				Group:   "apps",
				Version: "v1",
				Kind:    "Deployment",
			},
			expected: schema.GroupVersionResource{
				Group:    "apps",
				Version:  "v1",
				Resource: "deployments",
			},
			wantErr: false,
		},
		{
			name: "apps resource without version",
			spec: ResourceSpec{
				Group: "apps",
				Kind:  "ReplicaSet",
			},
			expected: schema.GroupVersionResource{
				Group:    "apps",
				Version:  "v1",
				Resource: "replicasets",
			},
			wantErr: false,
		},
		{
			name: "non-existent resource",
			spec: ResourceSpec{
				Group: "nonexistent",
				Kind:  "FakeResource",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gvr, err := rd.ResolveGVR(tt.spec)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expected, gvr)
			}
		})
	}
}

// TestResourceDiscovery_IsNamespaced tests namespace scope detection.
func TestResourceDiscovery_IsNamespaced(t *testing.T) {
	rd := setupTestDiscovery(t)

	tests := []struct {
		name     string
		gvr      schema.GroupVersionResource
		expected bool
	}{
		{
			name: "namespaced core resource",
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			},
			expected: true,
		},
		{
			name: "cluster-scoped core resource",
			gvr: schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "nodes",
			},
			expected: false,
		},
		{
			name: "namespaced apps resource",
			gvr: schema.GroupVersionResource{
				Group:    "apps",
				Version:  "v1",
				Resource: "deployments",
			},
			expected: true,
		},
		{
			name: "non-existent resource",
			gvr: schema.GroupVersionResource{
				Group:    "nonexistent",
				Version:  "v1",
				Resource: "fakeresources",
			},
			expected: false, // Default to false for safety
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := rd.IsNamespaced(tt.gvr)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestResourceDiscovery_GetPreferredVersion tests preferred version retrieval.
func TestResourceDiscovery_GetPreferredVersion(t *testing.T) {
	rd := setupTestDiscovery(t)

	tests := []struct {
		name     string
		group    string
		kind     string
		expected string
		wantErr  bool
	}{
		{
			name:     "core resource",
			group:    "",
			kind:     "Pod",
			expected: "v1",
			wantErr:  false,
		},
		{
			name:     "apps resource",
			group:    "apps",
			kind:     "Deployment",
			expected: "v1",
			wantErr:  false,
		},
		{
			name:    "non-existent resource",
			group:   "nonexistent",
			kind:    "FakeResource",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version, err := rd.GetPreferredVersion(tt.group, tt.kind)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tt.expected, version)
			}
		})
	}
}

// TestResourceDiscovery_kindToResource tests kind to resource name conversion.
func TestResourceDiscovery_kindToResource(t *testing.T) {
	rd := &resourceDiscovery{}

	tests := []struct {
		name     string
		kind     string
		expected string
		wantErr  bool
	}{
		{
			name:     "simple plural",
			kind:     "Pod",
			expected: "pods",
			wantErr:  false,
		},
		{
			name:     "ends with s",
			kind:     "Ingress",
			expected: "ingresses",
			wantErr:  false,
		},
		{
			name:     "ends with y",
			kind:     "NetworkPolicy",
			expected: "networkpolicies",
			wantErr:  false,
		},
		{
			name:     "ends with x",
			kind:     "Index",
			expected: "indexes",
			wantErr:  false,
		},
		{
			name:    "empty kind",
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

// TestResourceDiscovery_Refresh tests cache refresh functionality.
func TestResourceDiscovery_Refresh(t *testing.T) {
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	// Initial resources
	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Namespaced: true},
			},
		},
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)

	rdImpl := rd.(*resourceDiscovery)
	assert.Len(t, rdImpl.cache, 1)

	// Update resources
	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Namespaced: true},
				{Name: "services", Kind: "Service", Namespaced: true},
			},
		},
		{
			GroupVersion: "apps/v1",
			APIResources: []metav1.APIResource{
				{Name: "deployments", Kind: "Deployment", Namespaced: true},
			},
		},
	}

	// Refresh cache
	err = rd.Refresh()
	require.NoError(t, err)

	// Verify cache was updated
	assert.Len(t, rdImpl.cache, 2)
	assert.Contains(t, rdImpl.cache, "v1")
	assert.Contains(t, rdImpl.cache, "apps/v1")
}

// setupTestDiscovery creates a test ResourceDiscovery with fake data.
func setupTestDiscovery(t *testing.T) ResourceDiscovery {
	fakeClientset := fake.NewSimpleClientset()
	fakeDiscovery := fakeClientset.Discovery().(*fakediscovery.FakeDiscovery)

	// Set up fake API resources
	fakeDiscovery.Resources = []*metav1.APIResourceList{
		{
			GroupVersion: "v1",
			APIResources: []metav1.APIResource{
				{Name: "pods", Kind: "Pod", Namespaced: true},
				{Name: "services", Kind: "Service", Namespaced: true},
				{Name: "nodes", Kind: "Node", Namespaced: false},
			},
		},
		{
			GroupVersion: "apps/v1",
			APIResources: []metav1.APIResource{
				{Name: "deployments", Kind: "Deployment", Namespaced: true},
				{Name: "replicasets", Kind: "ReplicaSet", Namespaced: true},
			},
		},
	}

	// Set up fake server groups for preferred versions
	fakeDiscovery.FakedServerVersion = &version.Info{
		Major: "1",
		Minor: "28",
	}

	client := &K8sClient{
		clientset:       fakeClientset,
		discoveryClient: fakeDiscovery,
	}

	rd, err := NewResourceDiscovery(client)
	require.NoError(t, err)

	return rd
}
