package k8sloader

import (
	"context"
	"fmt"
	"testing"

	"kube-kg/internal/graph"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/scheme"
)

// mockDiscovery is a mock implementation of ResourceDiscovery for testing.
type mockDiscovery struct {
	resolveGVRFunc          func(spec ResourceSpec) (schema.GroupVersionResource, error)
	isNamespacedFunc        func(gvr schema.GroupVersionResource) bool
	getPreferredVersionFunc func(group, kind string) (string, error)
	refreshFunc             func() error
}

func (m *mockDiscovery) ResolveGVR(spec ResourceSpec) (schema.GroupVersionResource, error) {
	if m.resolveGVRFunc != nil {
		return m.resolveGVRFunc(spec)
	}
	return schema.GroupVersionResource{}, nil
}

func (m *mockDiscovery) IsNamespaced(gvr schema.GroupVersionResource) bool {
	if m.isNamespacedFunc != nil {
		return m.isNamespacedFunc(gvr)
	}
	return true
}

func (m *mockDiscovery) GetPreferredVersion(group, kind string) (string, error) {
	if m.getPreferredVersionFunc != nil {
		return m.getPreferredVersionFunc(group, kind)
	}
	return "v1", nil
}

func (m *mockDiscovery) Refresh() error {
	if m.refreshFunc != nil {
		return m.refreshFunc()
	}
	return nil
}

// mockConfigManager is a mock implementation of ConfigManager for testing.
type mockConfigManager struct {
	getResourceConfigFunc func() (*ResourceConfig, error)
	watchFunc             func(ctx context.Context, onChange func(*ResourceConfig)) error
}

func (m *mockConfigManager) GetResourceConfig() (*ResourceConfig, error) {
	if m.getResourceConfigFunc != nil {
		return m.getResourceConfigFunc()
	}
	return DefaultResourceConfig(), nil
}

func (m *mockConfigManager) Watch(ctx context.Context, onChange func(*ResourceConfig)) error {
	if m.watchFunc != nil {
		return m.watchFunc(ctx, onChange)
	}
	return nil
}

// mockGraphClient is a mock implementation of graph.GraphClient for testing.
type mockGraphClient struct {
	connectFunc                         func(ctx context.Context) error
	closeFunc                           func(ctx context.Context) error
	pingFunc                            func(ctx context.Context) error
	mergeNodeFunc                       func(ctx context.Context, node *graph.Node) error
	mergeRelationshipFunc               func(ctx context.Context, rel graph.Relationship) error
	deleteNodeFunc                      func(ctx context.Context, uid string) error
	beginTxFunc                         func(ctx context.Context) (graph.Transaction, error)
	batchMergeNodesAndRelationshipsFunc func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error
	retryDeferredRelationshipsFunc      func(ctx context.Context) (int, int, error)
}

func (m *mockGraphClient) Connect(ctx context.Context) error {
	if m.connectFunc != nil {
		return m.connectFunc(ctx)
	}
	return nil
}

func (m *mockGraphClient) Close(ctx context.Context) error {
	if m.closeFunc != nil {
		return m.closeFunc(ctx)
	}
	return nil
}

func (m *mockGraphClient) Ping(ctx context.Context) error {
	if m.pingFunc != nil {
		return m.pingFunc(ctx)
	}
	return nil
}

func (m *mockGraphClient) MergeNode(ctx context.Context, node *graph.Node) error {
	if m.mergeNodeFunc != nil {
		return m.mergeNodeFunc(ctx, node)
	}
	return nil
}

func (m *mockGraphClient) MergeRelationship(ctx context.Context, rel graph.Relationship) error {
	if m.mergeRelationshipFunc != nil {
		return m.mergeRelationshipFunc(ctx, rel)
	}
	return nil
}

func (m *mockGraphClient) DeleteNode(ctx context.Context, uid string) error {
	if m.deleteNodeFunc != nil {
		return m.deleteNodeFunc(ctx, uid)
	}
	return nil
}

func (m *mockGraphClient) BeginTx(ctx context.Context) (graph.Transaction, error) {
	if m.beginTxFunc != nil {
		return m.beginTxFunc(ctx)
	}
	return nil, nil
}

func (m *mockGraphClient) BatchMergeNodesAndRelationships(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
	if m.batchMergeNodesAndRelationshipsFunc != nil {
		return m.batchMergeNodesAndRelationshipsFunc(ctx, nodes, relationships)
	}
	return nil
}

func (m *mockGraphClient) RetryDeferredRelationships(ctx context.Context) (int, int, error) {
	if m.retryDeferredRelationshipsFunc != nil {
		return m.retryDeferredRelationshipsFunc(ctx)
	}
	// Return 0 successes, 0 failures, no error by default
	return 0, 0, nil
}

// TestNewResourceLoader_Success tests successful creation of ResourceLoader.
func TestNewResourceLoader_Success(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)

	require.NoError(t, err)
	require.NotNil(t, loader)

	// Verify the loader implements the interface
	var _ ResourceLoader = loader
}

// TestNewResourceLoader_WithEnricher tests creation with optional enricher.
func TestNewResourceLoader_WithEnricher(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	enricher := &DescriptionEnricher{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, enricher, tracer)

	require.NoError(t, err)
	require.NotNil(t, loader)

	// Verify enricher is set
	rl := loader.(*resourceLoader)
	assert.NotNil(t, rl.enricher)
}

// TestNewResourceLoader_NilDynamicClient tests error when dynamic client is nil.
func TestNewResourceLoader_NilDynamicClient(t *testing.T) {
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(nil, discovery, configMgr, graphClient, nil, tracer)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrNilDynamicClient)
	assert.Nil(t, loader)
}

// TestNewResourceLoader_NilDiscovery tests error when discovery is nil.
func TestNewResourceLoader_NilDiscovery(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, nil, configMgr, graphClient, nil, tracer)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrNilDiscovery)
	assert.Nil(t, loader)
}

// TestNewResourceLoader_NilConfigManager tests error when config manager is nil.
func TestNewResourceLoader_NilConfigManager(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, nil, graphClient, nil, tracer)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrNilConfigManager)
	assert.Nil(t, loader)
}

// TestNewResourceLoader_NilGraphClient tests error when graph client is nil.
func TestNewResourceLoader_NilGraphClient(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, nil, nil, tracer)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrNilGraphClient)
	assert.Nil(t, loader)
}

// TestNewResourceLoader_NilTracer tests error when tracer is nil.
func TestNewResourceLoader_NilTracer(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, nil)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrNilTracer)
	assert.Nil(t, loader)
}

// TestNewResourceLoader_AllFieldsSet tests that all struct fields are properly initialized.
func TestNewResourceLoader_AllFieldsSet(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	enricher := &DescriptionEnricher{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, enricher, tracer)

	require.NoError(t, err)
	require.NotNil(t, loader)

	// Cast to concrete type to verify fields
	rl := loader.(*resourceLoader)
	assert.NotNil(t, rl.dynamicClient)
	assert.NotNil(t, rl.discovery)
	assert.NotNil(t, rl.configMgr)
	assert.NotNil(t, rl.graphClient)
	assert.NotNil(t, rl.enricher)
	assert.NotNil(t, rl.tracer)
}

// TestNewResourceLoader_NilEnricherAllowed tests that nil enricher is allowed.
func TestNewResourceLoader_NilEnricherAllowed(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)

	require.NoError(t, err)
	require.NotNil(t, loader)

	// Verify enricher is nil
	rl := loader.(*resourceLoader)
	assert.Nil(t, rl.enricher)
}

// TestResourceLoader_InterfaceCompliance tests that resourceLoader implements ResourceLoader interface.
func TestResourceLoader_InterfaceCompliance(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Verify interface compliance
	var _ ResourceLoader = loader

	// Verify all interface methods are callable
	ctx := context.Background()

	// InitialSync should be callable (returns nil for now)
	err = loader.InitialSync(ctx)
	assert.NoError(t, err)

	// LoadResource should be callable (returns nil for now)
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	resource, err := loader.LoadResource(ctx, gvr, "default", "test-pod")
	assert.NoError(t, err)
	assert.Nil(t, resource)

	// ListResources should be callable (returns nil for now)
	resources, err := loader.ListResources(ctx, gvr, "default")
	assert.NoError(t, err)
	assert.Nil(t, resources)
}

// TestResourceLoader_DependencyInjection tests that dependencies are properly injected.
func TestResourceLoader_DependencyInjection(t *testing.T) {
	// Create specific mock instances
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	enricher := &DescriptionEnricher{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, enricher, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Verify each dependency is the exact instance we provided
	assert.Same(t, dynamicClient, rl.dynamicClient)
	assert.Same(t, discovery, rl.discovery)
	assert.Same(t, configMgr, rl.configMgr)
	assert.Same(t, graphClient, rl.graphClient)
	assert.Same(t, enricher, rl.enricher)
	// Tracer is an interface, so we just verify it's not nil
	assert.NotNil(t, rl.tracer)
}

// TestResourceLoader_MultipleInstances tests creating multiple loader instances.
func TestResourceLoader_MultipleInstances(t *testing.T) {
	dynamicClient1 := fake.NewSimpleDynamicClient(scheme.Scheme)
	dynamicClient2 := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader1, err1 := NewResourceLoader(dynamicClient1, discovery, configMgr, graphClient, nil, tracer)
	loader2, err2 := NewResourceLoader(dynamicClient2, discovery, configMgr, graphClient, nil, tracer)

	require.NoError(t, err1)
	require.NoError(t, err2)
	require.NotNil(t, loader1)
	require.NotNil(t, loader2)

	// Verify they are different instances
	assert.NotSame(t, loader1, loader2)

	// Verify they have different dynamic clients
	rl1 := loader1.(*resourceLoader)
	rl2 := loader2.(*resourceLoader)
	assert.NotSame(t, rl1.dynamicClient, rl2.dynamicClient)
}

// TestResourceLoader_TracerTypes tests with different tracer implementations.
func TestResourceLoader_TracerTypes(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	graphClient := &mockGraphClient{}

	testCases := []struct {
		name   string
		tracer trace.Tracer
	}{
		{
			name:   "noop tracer",
			tracer: noop.NewTracerProvider().Tracer("test"),
		},
		{
			name:   "noop tracer with different name",
			tracer: noop.NewTracerProvider().Tracer("another-test"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tc.tracer)
			require.NoError(t, err)
			require.NotNil(t, loader)

			rl := loader.(*resourceLoader)
			assert.NotNil(t, rl.tracer)
		})
	}
}

// TestShouldSyncResource_ConfiguredResource tests that configured resources return true.
func TestShouldSyncResource_ConfiguredResource(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create config manager that returns a specific configuration
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps", Kind: "Deployment"},
					{Group: "cert-manager.io", Kind: "Certificate"},
				},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	testCases := []struct {
		name     string
		spec     ResourceSpec
		expected bool
	}{
		{
			name:     "core resource Pod",
			spec:     ResourceSpec{Group: "", Kind: "Pod"},
			expected: true,
		},
		{
			name:     "apps resource Deployment",
			spec:     ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "custom resource Certificate",
			spec:     ResourceSpec{Group: "cert-manager.io", Kind: "Certificate"},
			expected: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := rl.shouldSyncResource(tc.spec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_UnconfiguredResource tests that unconfigured resources return false.
func TestShouldSyncResource_UnconfiguredResource(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create config manager that returns a specific configuration
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps", Kind: "Deployment"},
				},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	testCases := []struct {
		name     string
		spec     ResourceSpec
		expected bool
	}{
		{
			name:     "unconfigured Service",
			spec:     ResourceSpec{Group: "", Kind: "Service"},
			expected: false,
		},
		{
			name:     "unconfigured StatefulSet",
			spec:     ResourceSpec{Group: "apps", Kind: "StatefulSet"},
			expected: false,
		},
		{
			name:     "unconfigured custom resource",
			spec:     ResourceSpec{Group: "custom.io", Kind: "CustomResource"},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := rl.shouldSyncResource(tc.spec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_EmptyConfiguration tests behavior with empty configuration.
func TestShouldSyncResource_EmptyConfiguration(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create config manager that returns empty configuration
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Any resource should return false with empty configuration
	result := rl.shouldSyncResource(ResourceSpec{Group: "", Kind: "Pod"})
	assert.False(t, result)
}

// TestShouldSyncResource_ConfigError tests behavior when GetResourceConfig returns an error.
func TestShouldSyncResource_ConfigError(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Create config manager that returns an error
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return nil, assert.AnError
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Should return false when config retrieval fails
	result := rl.shouldSyncResource(ResourceSpec{Group: "", Kind: "Pod"})
	assert.False(t, result)
}

// TestShouldSyncResource_VersionMatching tests version matching behavior.
func TestShouldSyncResource_VersionMatching(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	testCases := []struct {
		name           string
		configuredSpec ResourceSpec
		testSpec       ResourceSpec
		expected       bool
	}{
		{
			name:           "exact version match",
			configuredSpec: ResourceSpec{Group: "apps", Version: "v1", Kind: "Deployment"},
			testSpec:       ResourceSpec{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected:       true,
		},
		{
			name:           "version mismatch",
			configuredSpec: ResourceSpec{Group: "apps", Version: "v1", Kind: "Deployment"},
			testSpec:       ResourceSpec{Group: "apps", Version: "v1beta1", Kind: "Deployment"},
			expected:       false,
		},
		{
			name:           "empty version in config matches any",
			configuredSpec: ResourceSpec{Group: "apps", Kind: "Deployment"},
			testSpec:       ResourceSpec{Group: "apps", Version: "v1", Kind: "Deployment"},
			expected:       true,
		},
		{
			name:           "empty version in test matches any",
			configuredSpec: ResourceSpec{Group: "apps", Version: "v1", Kind: "Deployment"},
			testSpec:       ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected:       true,
		},
		{
			name:           "both versions empty",
			configuredSpec: ResourceSpec{Group: "apps", Kind: "Deployment"},
			testSpec:       ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected:       true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			configMgr := &mockConfigManager{
				getResourceConfigFunc: func() (*ResourceConfig, error) {
					return &ResourceConfig{
						Resources: []ResourceSpec{tc.configuredSpec},
					}, nil
				},
			}

			loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
			require.NoError(t, err)

			rl := loader.(*resourceLoader)
			result := rl.shouldSyncResource(tc.testSpec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_NamespacedMatching tests namespaced field matching behavior.
func TestShouldSyncResource_NamespacedMatching(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	trueVal := true
	falseVal := false

	testCases := []struct {
		name           string
		configuredSpec ResourceSpec
		testSpec       ResourceSpec
		expected       bool
	}{
		{
			name:           "exact namespaced match - true",
			configuredSpec: ResourceSpec{Group: "", Kind: "Pod", Namespaced: &trueVal},
			testSpec:       ResourceSpec{Group: "", Kind: "Pod", Namespaced: &trueVal},
			expected:       true,
		},
		{
			name:           "exact namespaced match - false",
			configuredSpec: ResourceSpec{Group: "", Kind: "Node", Namespaced: &falseVal},
			testSpec:       ResourceSpec{Group: "", Kind: "Node", Namespaced: &falseVal},
			expected:       true,
		},
		{
			name:           "namespaced mismatch",
			configuredSpec: ResourceSpec{Group: "", Kind: "Pod", Namespaced: &trueVal},
			testSpec:       ResourceSpec{Group: "", Kind: "Pod", Namespaced: &falseVal},
			expected:       false,
		},
		{
			name:           "nil in config matches any",
			configuredSpec: ResourceSpec{Group: "", Kind: "Pod"},
			testSpec:       ResourceSpec{Group: "", Kind: "Pod", Namespaced: &trueVal},
			expected:       true,
		},
		{
			name:           "nil in test matches any",
			configuredSpec: ResourceSpec{Group: "", Kind: "Pod", Namespaced: &trueVal},
			testSpec:       ResourceSpec{Group: "", Kind: "Pod"},
			expected:       true,
		},
		{
			name:           "both nil",
			configuredSpec: ResourceSpec{Group: "", Kind: "Pod"},
			testSpec:       ResourceSpec{Group: "", Kind: "Pod"},
			expected:       true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			configMgr := &mockConfigManager{
				getResourceConfigFunc: func() (*ResourceConfig, error) {
					return &ResourceConfig{
						Resources: []ResourceSpec{tc.configuredSpec},
					}, nil
				},
			}

			loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
			require.NoError(t, err)

			rl := loader.(*resourceLoader)
			result := rl.shouldSyncResource(tc.testSpec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_MultipleConfiguredResources tests with multiple resources in config.
func TestShouldSyncResource_MultipleConfiguredResources(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "", Kind: "Service"},
					{Group: "apps", Kind: "Deployment"},
					{Group: "apps", Kind: "StatefulSet"},
					{Group: "cert-manager.io", Kind: "Certificate"},
				},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	testCases := []struct {
		name     string
		spec     ResourceSpec
		expected bool
	}{
		{
			name:     "first resource",
			spec:     ResourceSpec{Group: "", Kind: "Pod"},
			expected: true,
		},
		{
			name:     "middle resource",
			spec:     ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "last resource",
			spec:     ResourceSpec{Group: "cert-manager.io", Kind: "Certificate"},
			expected: true,
		},
		{
			name:     "not in list",
			spec:     ResourceSpec{Group: "", Kind: "ConfigMap"},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := rl.shouldSyncResource(tc.spec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_CaseSensitivity tests that matching is case-sensitive.
func TestShouldSyncResource_CaseSensitivity(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "apps", Kind: "Deployment"},
				},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	testCases := []struct {
		name     string
		spec     ResourceSpec
		expected bool
	}{
		{
			name:     "exact match",
			spec:     ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "lowercase kind",
			spec:     ResourceSpec{Group: "apps", Kind: "deployment"},
			expected: false,
		},
		{
			name:     "uppercase kind",
			spec:     ResourceSpec{Group: "apps", Kind: "DEPLOYMENT"},
			expected: false,
		},
		{
			name:     "uppercase group",
			spec:     ResourceSpec{Group: "APPS", Kind: "Deployment"},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := rl.shouldSyncResource(tc.spec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_DefaultConfiguration tests with default configuration.
func TestShouldSyncResource_DefaultConfiguration(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	// Use default config manager (returns DefaultResourceConfig)
	configMgr := &mockConfigManager{}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Test resources from default configuration
	testCases := []struct {
		name     string
		spec     ResourceSpec
		expected bool
	}{
		{
			name:     "Pod in default config",
			spec:     ResourceSpec{Group: "", Kind: "Pod"},
			expected: true,
		},
		{
			name:     "Service in default config",
			spec:     ResourceSpec{Group: "", Kind: "Service"},
			expected: true,
		},
		{
			name:     "Deployment in default config",
			spec:     ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "Ingress not in default config",
			spec:     ResourceSpec{Group: "networking.k8s.io", Kind: "Ingress"},
			expected: false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result := rl.shouldSyncResource(tc.spec)
			assert.Equal(t, tc.expected, result)
		})
	}
}

// TestShouldSyncResource_ConcurrentAccess tests thread-safety of shouldSyncResource.
func TestShouldSyncResource_ConcurrentAccess(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps", Kind: "Deployment"},
				},
			}, nil
		},
	}

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Run multiple goroutines concurrently
	const numGoroutines = 10
	done := make(chan bool, numGoroutines)

	for i := 0; i < numGoroutines; i++ {
		go func() {
			// Each goroutine checks multiple resources
			result1 := rl.shouldSyncResource(ResourceSpec{Group: "", Kind: "Pod"})
			assert.True(t, result1)

			result2 := rl.shouldSyncResource(ResourceSpec{Group: "apps", Kind: "Deployment"})
			assert.True(t, result2)

			result3 := rl.shouldSyncResource(ResourceSpec{Group: "", Kind: "Service"})
			assert.False(t, result3)

			done <- true
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
}

// TestInitialSync_Success tests successful initial sync with multiple resource types.
func TestInitialSync_Success(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			// Return appropriate GVR based on spec
			if spec.Group == "" && spec.Kind == "Pod" {
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
			}
			if spec.Group == "apps" && spec.Kind == "Deployment" {
				return schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, nil
			}
			if spec.Group == "" && spec.Kind == "Node" {
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "nodes"}, nil
			}
			return schema.GroupVersionResource{}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			// Pods and Deployments are namespaced, Nodes are not
			return gvr.Resource == "pods" || gvr.Resource == "deployments"
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps", Kind: "Deployment"},
					{Group: "", Kind: "Node"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			// Track that sync was called
			return nil
		},
	}

	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	// Should succeed even if individual resources fail
	assert.NoError(t, err)
}

// TestInitialSync_ConfigurationError tests handling of configuration retrieval errors.
func TestInitialSync_ConfigurationError(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return nil, assert.AnError
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	// Should return error when configuration is unavailable
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to get resource configuration")
}

// TestInitialSync_EmptyConfiguration tests sync with empty resource list.
func TestInitialSync_EmptyConfiguration(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{}, // Empty list
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	// Should succeed with empty configuration
	assert.NoError(t, err)
}

// TestInitialSync_GVRResolutionFailure tests handling of GVR resolution failures.
func TestInitialSync_GVRResolutionFailure(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			// Fail to resolve GVR
			return schema.GroupVersionResource{}, assert.AnError
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	// Should succeed even if GVR resolution fails (logs warning and continues)
	assert.NoError(t, err)
}

// TestInitialSync_MixedNamespacedAndClusterScoped tests sync with both resource types.
func TestInitialSync_MixedNamespacedAndClusterScoped(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	namespacedCalled := false
	clusterScopedCalled := false

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			if spec.Kind == "Pod" {
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
			}
			if spec.Kind == "Node" {
				return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "nodes"}, nil
			}
			return schema.GroupVersionResource{}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			if gvr.Resource == "pods" {
				namespacedCalled = true
				return true
			}
			if gvr.Resource == "nodes" {
				clusterScopedCalled = true
				return false
			}
			return false
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "", Kind: "Node"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	assert.NoError(t, err)
	assert.True(t, namespacedCalled, "namespaced resource should be checked")
	assert.True(t, clusterScopedCalled, "cluster-scoped resource should be checked")
}

// TestInitialSync_PartialFailure tests that sync continues after individual resource failures.
func TestInitialSync_PartialFailure(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	callCount := 0

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			callCount++
			// First resource fails, second succeeds
			if callCount == 1 {
				return schema.GroupVersionResource{}, assert.AnError
			}
			return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "InvalidResource"},
					{Group: "", Kind: "Pod"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	// Should succeed even with partial failures
	assert.NoError(t, err)
	assert.Equal(t, 2, callCount, "should attempt to resolve both resources")
}

// TestInitialSync_ContextCancellation tests handling of context cancellation.
func TestInitialSync_ContextCancellation(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Create cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Execute initial sync with cancelled context
	err = loader.InitialSync(ctx)

	// InitialSync itself doesn't fail on context cancellation at the top level
	// The cancellation is handled by the underlying sync methods
	// So we just verify it completes without panicking
	assert.NoError(t, err)
}

// TestInitialSync_FiltersByConfiguration tests that only configured resources are synced.
func TestInitialSync_FiltersByConfiguration(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	resolvedResources := []string{}

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			resolvedResources = append(resolvedResources, spec.Kind)
			return schema.GroupVersionResource{Group: spec.Group, Version: "v1", Resource: spec.Kind + "s"}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "", Kind: "Service"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	assert.NoError(t, err)
	// Should only resolve configured resources
	assert.Contains(t, resolvedResources, "Pod")
	assert.Contains(t, resolvedResources, "Service")
	assert.Len(t, resolvedResources, 2)
}

// TestInitialSync_WithTracing tests that OpenTelemetry spans are created.
func TestInitialSync_WithTracing(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}

	// Use a real tracer provider to verify spans are created
	tracerProvider := noop.NewTracerProvider()
	tracer := tracerProvider.Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	assert.NoError(t, err)
	// Note: With noop tracer, we can't verify spans were created
	// In a real test with a recording tracer, we would verify span attributes
}

// TestInitialSync_MultipleResourceTypes tests sync with many resource types.
func TestInitialSync_MultipleResourceTypes(t *testing.T) {
	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)

	resolvedCount := 0

	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			resolvedCount++
			return schema.GroupVersionResource{
				Group:    spec.Group,
				Version:  "v1",
				Resource: spec.Kind + "s",
			}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			// Nodes and PVs are cluster-scoped
			return gvr.Resource != "nodes" && gvr.Resource != "persistentvolumes"
		},
	}

	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "", Kind: "Service"},
					{Group: "apps", Kind: "Deployment"},
					{Group: "", Kind: "Node"},
					{Group: "", Kind: "PersistentVolume"},
				},
			}, nil
		},
	}

	graphClient := &mockGraphClient{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	// Execute initial sync
	err = loader.InitialSync(context.Background())

	assert.NoError(t, err)
	assert.Equal(t, 5, resolvedCount, "should resolve all 5 resource types")
}

// TestBatchInsertToGraph_Success tests successful batch insertion of nodes and relationships.
func TestBatchInsertToGraph_Success(t *testing.T) {
	// Create test nodes
	nodes := []*graph.Node{
		{
			ID:    "pod-1",
			Label: "Pod",
			Properties: map[string]interface{}{
				"name":      "test-pod-1",
				"namespace": "default",
			},
		},
		{
			ID:    "pod-2",
			Label: "Pod",
			Properties: map[string]interface{}{
				"name":      "test-pod-2",
				"namespace": "default",
			},
		},
	}

	// Create test relationships
	relationships := []graph.Relationship{
		{
			SourceID: "deployment-1",
			TargetID: "pod-1",
			Type:     "OWNS",
		},
		{
			SourceID: "deployment-1",
			TargetID: "pod-2",
			Type:     "OWNS",
		},
	}

	// Track batch merge calls
	var batchMergeCalled bool
	var capturedNodes []*graph.Node
	var capturedRelationships []graph.Relationship

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalled = true
			capturedNodes = nodes
			capturedRelationships = relationships
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call batchInsertToGraph
	err = rl.batchInsertToGraph(context.Background(), nodes, relationships)

	// Verify
	assert.NoError(t, err)
	assert.True(t, batchMergeCalled, "BatchMergeNodesAndRelationships should be called")
	assert.Equal(t, nodes, capturedNodes, "Nodes should be passed correctly")
	assert.Equal(t, relationships, capturedRelationships, "Relationships should be passed correctly")
}

// TestBatchInsertToGraph_EmptyBatch tests batch insertion with empty nodes and relationships.
func TestBatchInsertToGraph_EmptyBatch(t *testing.T) {
	var batchMergeCalled bool

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalled = true
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call with empty slices
	err = rl.batchInsertToGraph(context.Background(), []*graph.Node{}, []graph.Relationship{})

	// Verify - should still call the batch merge method
	assert.NoError(t, err)
	assert.True(t, batchMergeCalled, "BatchMergeNodesAndRelationships should be called even with empty batch")
}

// TestBatchInsertToGraph_Error tests error handling in batch insertion.
func TestBatchInsertToGraph_Error(t *testing.T) {
	nodes := []*graph.Node{
		{ID: "pod-1", Label: "Pod"},
	}

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			return assert.AnError
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call batchInsertToGraph
	err = rl.batchInsertToGraph(context.Background(), nodes, []graph.Relationship{})

	// Verify error is returned
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to batch merge nodes and relationships")
}

// TestBatchInsertToGraph_LargeBatch tests batch insertion with exactly 40 nodes (Neptune limit).
func TestBatchInsertToGraph_LargeBatch(t *testing.T) {
	// Create 40 nodes (Neptune recommendation)
	nodes := make([]*graph.Node, 40)
	for i := 0; i < 40; i++ {
		nodes[i] = &graph.Node{
			ID:    fmt.Sprintf("pod-%d", i),
			Label: "Pod",
			Properties: map[string]interface{}{
				"name": fmt.Sprintf("test-pod-%d", i),
			},
		}
	}

	var capturedNodeCount int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			capturedNodeCount = len(nodes)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call batchInsertToGraph
	err = rl.batchInsertToGraph(context.Background(), nodes, []graph.Relationship{})

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 40, capturedNodeCount, "Should handle 40 nodes (Neptune batch limit)")
}

// TestBatchInsertToGraph_ContextCancellation tests context cancellation handling.
func TestBatchInsertToGraph_ContextCancellation(t *testing.T) {
	nodes := []*graph.Node{
		{ID: "pod-1", Label: "Pod"},
	}

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			return ctx.Err()
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Create cancelled context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Call batchInsertToGraph
	err = rl.batchInsertToGraph(ctx, nodes, []graph.Relationship{})

	// Verify error is returned
	assert.Error(t, err)
}

// TestBatchInsertToGraph_WithRelationships tests batch insertion with both nodes and relationships.
func TestBatchInsertToGraph_WithRelationships(t *testing.T) {
	nodes := []*graph.Node{
		{ID: "deployment-1", Label: "Deployment"},
		{ID: "pod-1", Label: "Pod"},
		{ID: "pod-2", Label: "Pod"},
	}

	relationships := []graph.Relationship{
		{SourceID: "deployment-1", TargetID: "pod-1", Type: "OWNS"},
		{SourceID: "deployment-1", TargetID: "pod-2", Type: "OWNS"},
		{SourceID: "service-1", TargetID: "pod-1", Type: "SELECTS"},
		{SourceID: "service-1", TargetID: "pod-2", Type: "SELECTS"},
	}

	var capturedNodeCount int
	var capturedRelCount int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			capturedNodeCount = len(nodes)
			capturedRelCount = len(relationships)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme)
	discovery := &mockDiscovery{}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Call batchInsertToGraph
	err = rl.batchInsertToGraph(context.Background(), nodes, relationships)

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 3, capturedNodeCount, "Should pass all nodes")
	assert.Equal(t, 4, capturedRelCount, "Should pass all relationships")
}

// TestSyncClusterResource_BatchInsertion tests that cluster resource sync uses batch insertion.
func TestSyncClusterResource_BatchInsertion(t *testing.T) {
	// Create test data - 45 pods to trigger batching (40 + 5)
	pods := createTestPods(45, "", "")

	// Track batch merge calls
	var batchMergeCalls int
	var totalNodesMerged int
	var totalRelsMerged int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			totalNodesMerged += len(nodes)
			totalRelsMerged += len(relationships)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return false // Treat as cluster-scoped for this test
		},
	}
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Version: "v1", Kind: "Pod"},
				},
			}, nil
		},
	}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync cluster resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncClusterResource(context.Background(), gvr)

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 2, batchMergeCalls, "Should make 2 batch calls (40 + 5)")
	assert.Equal(t, 45, totalNodesMerged, "Should merge all 45 nodes")
}

// TestSyncClusterResource_BatchFailureHandling tests graceful handling of batch failures.
func TestSyncClusterResource_BatchFailureHandling(t *testing.T) {
	// Create test data - 45 pods to trigger batching
	pods := createTestPods(45, "", "")

	// Track batch merge calls - fail the first batch
	var batchMergeCalls int
	var firstBatchFailed bool

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			if batchMergeCalls == 1 {
				firstBatchFailed = true
				return assert.AnError
			}
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		resolveGVRFunc: func(spec ResourceSpec) (schema.GroupVersionResource, error) {
			return schema.GroupVersionResource{
				Group:    "",
				Version:  "v1",
				Resource: "pods",
			}, nil
		},
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return false
		},
	}
	configMgr := &mockConfigManager{
		getResourceConfigFunc: func() (*ResourceConfig, error) {
			return &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Version: "v1", Kind: "Pod"},
				},
			}, nil
		},
	}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync cluster resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncClusterResource(context.Background(), gvr)

	// Verify - should not fail the entire sync, just log errors
	assert.NoError(t, err, "Sync should continue despite batch failure")
	assert.True(t, firstBatchFailed, "First batch should have failed")
	assert.Equal(t, 2, batchMergeCalls, "Should still attempt second batch")
}

// TestSyncResourceInNamespace_BatchInsertion tests that namespaced resource sync uses batch insertion.
func TestSyncResourceInNamespace_BatchInsertion(t *testing.T) {
	// Create test data - 45 pods to trigger batching
	pods := createTestPods(45, "default", "")

	// Track batch merge calls
	var batchMergeCalls int
	var totalNodesMerged int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			totalNodesMerged += len(nodes)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync namespaced resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncResourceInNamespace(context.Background(), gvr, "default")

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 2, batchMergeCalls, "Should make 2 batch calls (40 + 5)")
	assert.Equal(t, 45, totalNodesMerged, "Should merge all 45 nodes")
}

// TestSyncResourceInNamespace_SmallBatch tests that small batches are handled correctly.
func TestSyncResourceInNamespace_SmallBatch(t *testing.T) {
	// Create test data - only 10 pods (less than batch size)
	pods := createTestPods(10, "default", "")

	// Track batch merge calls
	var batchMergeCalls int
	var totalNodesMerged int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			totalNodesMerged += len(nodes)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync namespaced resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncResourceInNamespace(context.Background(), gvr, "default")

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 1, batchMergeCalls, "Should make 1 batch call for small batch")
	assert.Equal(t, 10, totalNodesMerged, "Should merge all 10 nodes")
}

// TestSyncResourceInNamespace_ExactBatchSize tests handling of exactly 40 nodes.
func TestSyncResourceInNamespace_ExactBatchSize(t *testing.T) {
	// Create test data - exactly 40 pods (batch size)
	pods := createTestPods(40, "default", "")

	// Track batch merge calls
	var batchMergeCalls int
	var totalNodesMerged int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			totalNodesMerged += len(nodes)
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync namespaced resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncResourceInNamespace(context.Background(), gvr, "default")

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 1, batchMergeCalls, "Should make exactly 1 batch call for 40 nodes")
	assert.Equal(t, 40, totalNodesMerged, "Should merge all 40 nodes")
}

// TestSyncResourceInNamespace_MultipleBatches tests handling of multiple full batches.
func TestSyncResourceInNamespace_MultipleBatches(t *testing.T) {
	// Create test data - 120 pods (3 full batches)
	pods := createTestPods(120, "default", "")

	// Track batch merge calls
	var batchMergeCalls int
	var batchSizes []int

	graphClient := &mockGraphClient{
		batchMergeNodesAndRelationshipsFunc: func(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
			batchMergeCalls++
			batchSizes = append(batchSizes, len(nodes))
			return nil
		},
	}

	dynamicClient := fake.NewSimpleDynamicClient(scheme.Scheme, pods...)
	discovery := &mockDiscovery{
		isNamespacedFunc: func(gvr schema.GroupVersionResource) bool {
			return true
		},
	}
	configMgr := &mockConfigManager{}
	tracer := noop.NewTracerProvider().Tracer("test")

	loader, err := NewResourceLoader(dynamicClient, discovery, configMgr, graphClient, nil, tracer)
	require.NoError(t, err)

	rl := loader.(*resourceLoader)

	// Sync namespaced resources
	gvr := schema.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}
	err = rl.syncResourceInNamespace(context.Background(), gvr, "default")

	// Verify
	assert.NoError(t, err)
	assert.Equal(t, 3, batchMergeCalls, "Should make 3 batch calls for 120 nodes")
	assert.Equal(t, []int{40, 40, 40}, batchSizes, "All batches should be size 40")
}

// createTestPods creates a slice of test pod objects for testing.
// If namespace is empty, pods are created without a namespace (cluster-scoped for testing).
// If ownerUID is provided, pods will have an owner reference.
func createTestPods(count int, namespace, ownerUID string) []runtime.Object {
	pods := make([]runtime.Object, count)
	for i := 0; i < count; i++ {
		pod := &unstructured.Unstructured{
			Object: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "Pod",
				"metadata": map[string]interface{}{
					"name":              fmt.Sprintf("test-pod-%d", i),
					"uid":               fmt.Sprintf("pod-uid-%d", i),
					"resourceVersion":   "1",
					"creationTimestamp": "2024-01-01T00:00:00Z",
				},
				"spec": map[string]interface{}{
					"containers": []interface{}{
						map[string]interface{}{
							"name":  "nginx",
							"image": "nginx:latest",
						},
					},
				},
				"status": map[string]interface{}{
					"phase": "Running",
				},
			},
		}

		// Add namespace if provided
		if namespace != "" {
			metadata := pod.Object["metadata"].(map[string]interface{})
			metadata["namespace"] = namespace
		}

		// Add owner reference if provided
		if ownerUID != "" {
			metadata := pod.Object["metadata"].(map[string]interface{})
			metadata["ownerReferences"] = []interface{}{
				map[string]interface{}{
					"apiVersion": "apps/v1",
					"kind":       "ReplicaSet",
					"name":       "test-replicaset",
					"uid":        ownerUID,
					"controller": true,
				},
			}
		}

		pods[i] = pod
	}
	return pods
}
