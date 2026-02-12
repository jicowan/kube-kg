package k8sloader

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDefaultResourceConfig(t *testing.T) {
	config := DefaultResourceConfig()

	assert.NotNil(t, config)
	assert.NotEmpty(t, config.Resources)
	assert.False(t, config.EnableFieldDescriptions)
	assert.Equal(t, time.Hour, config.SchemaCacheTTL)

	// Verify default resources include core types
	hasCore := false
	hasApps := false
	hasClusterScoped := false

	for _, res := range config.Resources {
		if res.Group == "" && res.Kind == "Pod" {
			hasCore = true
		}
		if res.Group == "apps" && res.Kind == "Deployment" {
			hasApps = true
		}
		if res.Group == "" && res.Kind == "Node" {
			hasClusterScoped = true
		}
	}

	assert.True(t, hasCore, "default config should include core resources")
	assert.True(t, hasApps, "default config should include apps resources")
	assert.True(t, hasClusterScoped, "default config should include cluster-scoped resources")
}

func TestResourceSpecEquals(t *testing.T) {
	tests := []struct {
		name     string
		spec1    ResourceSpec
		spec2    ResourceSpec
		expected bool
	}{
		{
			name:     "identical specs",
			spec1:    ResourceSpec{Group: "apps", Kind: "Deployment"},
			spec2:    ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: true,
		},
		{
			name:     "different groups",
			spec1:    ResourceSpec{Group: "apps", Kind: "Deployment"},
			spec2:    ResourceSpec{Group: "batch", Kind: "Deployment"},
			expected: false,
		},
		{
			name:     "different kinds",
			spec1:    ResourceSpec{Group: "apps", Kind: "Deployment"},
			spec2:    ResourceSpec{Group: "apps", Kind: "StatefulSet"},
			expected: false,
		},
		{
			name:     "empty version vs specified version",
			spec1:    ResourceSpec{Group: "apps", Kind: "Deployment", Version: ""},
			spec2:    ResourceSpec{Group: "apps", Kind: "Deployment", Version: "v1"},
			expected: true,
		},
		{
			name:     "different versions",
			spec1:    ResourceSpec{Group: "apps", Kind: "Deployment", Version: "v1"},
			spec2:    ResourceSpec{Group: "apps", Kind: "Deployment", Version: "v1beta1"},
			expected: false,
		},
		{
			name:  "nil namespaced vs specified",
			spec1: ResourceSpec{Group: "apps", Kind: "Deployment", Namespaced: nil},
			spec2: func() ResourceSpec {
				namespaced := true
				return ResourceSpec{Group: "apps", Kind: "Deployment", Namespaced: &namespaced}
			}(),
			expected: true,
		},
		{
			name: "different namespaced values",
			spec1: func() ResourceSpec {
				namespaced := true
				return ResourceSpec{Group: "apps", Kind: "Deployment", Namespaced: &namespaced}
			}(),
			spec2: func() ResourceSpec {
				namespaced := false
				return ResourceSpec{Group: "apps", Kind: "Deployment", Namespaced: &namespaced}
			}(),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.spec1.Equals(tt.spec2)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestResourceSpecString(t *testing.T) {
	tests := []struct {
		name     string
		spec     ResourceSpec
		expected string
	}{
		{
			name:     "core resource",
			spec:     ResourceSpec{Group: "", Kind: "Pod"},
			expected: "Pod",
		},
		{
			name:     "apps resource",
			spec:     ResourceSpec{Group: "apps", Kind: "Deployment"},
			expected: "apps/Deployment",
		},
		{
			name:     "custom resource",
			spec:     ResourceSpec{Group: "cert-manager.io", Kind: "Certificate"},
			expected: "cert-manager.io/Certificate",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.spec.String()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestResourceConfigValidation(t *testing.T) {
	t.Run("valid config with all fields", func(t *testing.T) {
		config := &ResourceConfig{
			Resources: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
			EnableFieldDescriptions: true,
			SchemaCacheTTL:          30 * time.Minute,
		}

		assert.NotNil(t, config)
		assert.Len(t, config.Resources, 2)
		assert.True(t, config.EnableFieldDescriptions)
		assert.Equal(t, 30*time.Minute, config.SchemaCacheTTL)
	})

	t.Run("empty resources list", func(t *testing.T) {
		config := &ResourceConfig{
			Resources:               []ResourceSpec{},
			EnableFieldDescriptions: false,
			SchemaCacheTTL:          time.Hour,
		}

		assert.NotNil(t, config)
		assert.Empty(t, config.Resources)
	})
}
