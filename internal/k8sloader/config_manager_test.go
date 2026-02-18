package k8sloader

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewConfigManager(t *testing.T) {
	tests := []struct {
		name          string
		configContent string
		expectDefault bool
		expectError   bool
	}{
		{
			name: "valid configuration",
			configContent: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
enableFieldDescriptions: false
schemaCacheTTL: 1h
`,
			expectDefault: false,
			expectError:   false,
		},
		{
			name:          "missing file uses default",
			configContent: "",
			expectDefault: true,
			expectError:   false,
		},
		{
			name:          "invalid YAML uses default",
			configContent: `invalid: yaml: content: [`,
			expectDefault: true,
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var configPath string

			if tt.configContent != "" {
				// Create temporary config file
				tmpDir := t.TempDir()
				configPath = filepath.Join(tmpDir, "config.yaml")
				err := os.WriteFile(configPath, []byte(tt.configContent), 0644)
				require.NoError(t, err)
			} else {
				// Use non-existent path
				configPath = "/nonexistent/config.yaml"
			}

			cm, err := NewConfigManager(configPath)

			if tt.expectError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, cm)

			config, err := cm.GetResourceConfig()
			require.NoError(t, err)
			require.NotNil(t, config)

			if tt.expectDefault {
				// Should have default resources
				assert.Greater(t, len(config.Resources), 0)
				assert.Equal(t, time.Hour, config.SchemaCacheTTL)
			} else {
				// Should have configured resources
				assert.Equal(t, 2, len(config.Resources))
			}
		})
	}
}

func TestConfigManager_GetResourceConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
enableFieldDescriptions: true
schemaCacheTTL: 2h
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	cm, err := NewConfigManager(configPath)
	require.NoError(t, err)

	config, err := cm.GetResourceConfig()
	require.NoError(t, err)
	require.NotNil(t, config)

	assert.Equal(t, 2, len(config.Resources))
	assert.Equal(t, "", config.Resources[0].Group)
	assert.Equal(t, "Pod", config.Resources[0].Kind)
	assert.Equal(t, "apps", config.Resources[1].Group)
	assert.Equal(t, "Deployment", config.Resources[1].Kind)
	assert.True(t, config.EnableFieldDescriptions)
	assert.Equal(t, 2*time.Hour, config.SchemaCacheTTL)
}

func TestConfigManager_GetResourceConfig_ReturnsCopy(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
resources:
  - group: ""
    kind: Pod
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	cm, err := NewConfigManager(configPath)
	require.NoError(t, err)

	config1, err := cm.GetResourceConfig()
	require.NoError(t, err)

	config2, err := cm.GetResourceConfig()
	require.NoError(t, err)

	// Modify config1
	config1.Resources = append(config1.Resources, ResourceSpec{Group: "apps", Kind: "Deployment"})

	// config2 should not be affected
	assert.Equal(t, 1, len(config2.Resources))
}

func TestConfigManager_ParseConfig(t *testing.T) {
	tests := []struct {
		name        string
		yaml        string
		expectError bool
		validate    func(*testing.T, *ResourceConfig)
	}{
		{
			name: "valid configuration",
			yaml: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
    version: v1
enableFieldDescriptions: true
schemaCacheTTL: 30m
`,
			expectError: false,
			validate: func(t *testing.T, config *ResourceConfig) {
				assert.Equal(t, 2, len(config.Resources))
				assert.Equal(t, "Pod", config.Resources[0].Kind)
				assert.Equal(t, "Deployment", config.Resources[1].Kind)
				assert.Equal(t, "v1", config.Resources[1].Version)
				assert.True(t, config.EnableFieldDescriptions)
				assert.Equal(t, 30*time.Minute, config.SchemaCacheTTL)
			},
		},
		{
			name: "default TTL when not specified",
			yaml: `
resources:
  - group: ""
    kind: Pod
`,
			expectError: false,
			validate: func(t *testing.T, config *ResourceConfig) {
				assert.Equal(t, time.Hour, config.SchemaCacheTTL)
			},
		},
		{
			name:        "invalid YAML",
			yaml:        `invalid: yaml: [`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm := &configManager{}
			config, err := cm.parseConfig(tt.yaml)

			if tt.expectError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, config)

			if tt.validate != nil {
				tt.validate(t, config)
			}
		})
	}
}

func TestConfigManager_ValidateConfig(t *testing.T) {
	tests := []struct {
		name        string
		config      *ResourceConfig
		expectError bool
		errorMsg    string
	}{
		{
			name: "valid configuration",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps", Kind: "Deployment"},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name:        "nil configuration",
			config:      nil,
			expectError: true,
			errorMsg:    "configuration is nil",
		},
		{
			name: "empty resources",
			config: &ResourceConfig{
				Resources: []ResourceSpec{},
			},
			expectError: true,
			errorMsg:    "no resources configured",
		},
		{
			name: "missing kind",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "apps"},
				},
			},
			expectError: true,
			errorMsg:    "kind is required",
		},
		{
			name: "negative TTL",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
				SchemaCacheTTL: -1 * time.Hour,
			},
			expectError: true,
			errorMsg:    "schemaCacheTTL must be non-negative",
		},
		{
			name: "valid core resource with empty group",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "valid resource with version",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "apps", Kind: "Deployment", Version: "v1"},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "valid resource without version",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "apps", Kind: "Deployment"},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "valid resource with namespaced true",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod", Namespaced: boolPtr(true)},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "valid resource with namespaced false",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Node", Namespaced: boolPtr(false)},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "valid resource with nil namespaced",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod", Namespaced: nil},
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: false,
		},
		{
			name: "zero TTL is valid",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
				},
				SchemaCacheTTL: 0,
			},
			expectError: false,
		},
		{
			name: "multiple resources with one invalid",
			config: &ResourceConfig{
				Resources: []ResourceSpec{
					{Group: "", Kind: "Pod"},
					{Group: "apps"}, // Missing kind
				},
				SchemaCacheTTL: time.Hour,
			},
			expectError: true,
			errorMsg:    "kind is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm := &configManager{}
			err := cm.validateConfig(tt.config)

			if tt.expectError {
				assert.Error(t, err)
				if tt.errorMsg != "" {
					assert.Contains(t, err.Error(), tt.errorMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// boolPtr returns a pointer to a bool value
func boolPtr(b bool) *bool {
	return &b
}

func TestConfigManager_DeduplicateResources(t *testing.T) {
	tests := []struct {
		name     string
		input    []ResourceSpec
		expected []ResourceSpec
	}{
		{
			name: "no duplicates",
			input: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
			expected: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
		},
		{
			name: "exact duplicates",
			input: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
			expected: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
		},
		{
			name: "duplicates with different versions",
			input: []ResourceSpec{
				{Group: "apps", Kind: "Deployment", Version: "v1"},
				{Group: "apps", Kind: "Deployment", Version: "v1beta1"},
			},
			expected: []ResourceSpec{
				{Group: "apps", Kind: "Deployment", Version: "v1"},
				{Group: "apps", Kind: "Deployment", Version: "v1beta1"},
			},
		},
		{
			name: "duplicates with same version",
			input: []ResourceSpec{
				{Group: "apps", Kind: "Deployment", Version: "v1"},
				{Group: "apps", Kind: "Deployment", Version: "v1"},
			},
			expected: []ResourceSpec{
				{Group: "apps", Kind: "Deployment", Version: "v1"},
			},
		},
		{
			name: "multiple duplicates in sequence",
			input: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "", Kind: "Pod"},
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
			expected: []ResourceSpec{
				{Group: "", Kind: "Pod"},
				{Group: "apps", Kind: "Deployment"},
			},
		},
		{
			name: "duplicates with empty version",
			input: []ResourceSpec{
				{Group: "apps", Kind: "Deployment"},
				{Group: "apps", Kind: "Deployment"},
			},
			expected: []ResourceSpec{
				{Group: "apps", Kind: "Deployment"},
			},
		},
		{
			name:     "empty input",
			input:    []ResourceSpec{},
			expected: []ResourceSpec{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm := &configManager{}
			result := cm.deduplicateResources(tt.input)
			assert.Equal(t, len(tt.expected), len(result))
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestConfigManager_ConcurrentAccess(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
resources:
  - group: ""
    kind: Pod
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	cm, err := NewConfigManager(configPath)
	require.NoError(t, err)

	// Simulate concurrent reads
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				config, err := cm.GetResourceConfig()
				assert.NoError(t, err)
				assert.NotNil(t, config)
			}
			done <- true
		}()
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}
}

func TestConfigManager_DefaultPath(t *testing.T) {
	// Test with empty path (should use default)
	cm, err := NewConfigManager("")
	require.NoError(t, err)

	// Should fall back to defaults since default path likely doesn't exist in test
	config, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.NotNil(t, config)
	assert.Greater(t, len(config.Resources), 0) // Should have default resources
}

func TestConfigManager_NamespacedPointerCopy(t *testing.T) {
	namespaced := true
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	configContent := `
resources:
  - group: ""
    kind: Pod
    namespaced: true
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	cm, err := NewConfigManager(configPath)
	require.NoError(t, err)

	config, err := cm.GetResourceConfig()
	require.NoError(t, err)
	require.NotNil(t, config.Resources[0].Namespaced)
	assert.Equal(t, namespaced, *config.Resources[0].Namespaced)

	// Modify the returned config
	*config.Resources[0].Namespaced = false

	// Get config again and verify it wasn't affected
	config2, err := cm.GetResourceConfig()
	require.NoError(t, err)
	require.NotNil(t, config2.Resources[0].Namespaced)
	assert.Equal(t, namespaced, *config2.Resources[0].Namespaced)
}

func TestConfigManager_LoadConfig(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		expectError bool
		validate    func(*testing.T, *ResourceConfig)
	}{
		{
			name: "valid config file",
			content: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
schemaCacheTTL: 30m
`,
			expectError: false,
			validate: func(t *testing.T, config *ResourceConfig) {
				assert.Equal(t, 2, len(config.Resources))
				assert.Equal(t, 30*time.Minute, config.SchemaCacheTTL)
			},
		},
		{
			name:        "file does not exist",
			content:     "",
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm := &configManager{}

			if tt.content != "" {
				tmpDir := t.TempDir()
				configPath := filepath.Join(tmpDir, "config.yaml")
				err := os.WriteFile(configPath, []byte(tt.content), 0644)
				require.NoError(t, err)
				cm.configPath = configPath
			} else {
				cm.configPath = "/nonexistent/path/config.yaml"
			}

			err := cm.loadConfig()

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					config, err := cm.GetResourceConfig()
					require.NoError(t, err)
					tt.validate(t, config)
				}
			}
		})
	}
}
