package k8sloader

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestNewConfigManager(t *testing.T) {
	tests := []struct {
		name          string
		configMap     *corev1.ConfigMap
		expectDefault bool
		expectError   bool
	}{
		{
			name: "valid configuration",
			configMap: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      DefaultConfigMapName,
					Namespace: "default",
				},
				Data: map[string]string{
					DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
enableFieldDescriptions: false
schemaCacheTTL: 1h
`,
				},
			},
			expectDefault: false,
			expectError:   false,
		},
		{
			name:          "missing ConfigMap uses default",
			configMap:     nil,
			expectDefault: true,
			expectError:   false,
		},
		{
			name: "invalid YAML uses default",
			configMap: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      DefaultConfigMapName,
					Namespace: "default",
				},
				Data: map[string]string{
					DefaultConfigMapKey: `invalid: yaml: content: [`,
				},
			},
			expectDefault: true,
			expectError:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := fake.NewSimpleClientset()
			if tt.configMap != nil {
				_, err := clientset.CoreV1().ConfigMaps("default").Create(
					context.Background(),
					tt.configMap,
					metav1.CreateOptions{},
				)
				require.NoError(t, err)
			}

			cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)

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
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
enableFieldDescriptions: true
schemaCacheTTL: 2h
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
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
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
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

func TestConfigManager_Watch(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:            DefaultConfigMapName,
			Namespace:       "default",
			ResourceVersion: "1",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changeDetected := make(chan *ResourceConfig, 1)
	onChange := func(config *ResourceConfig) {
		changeDetected <- config
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Update the ConfigMap
	updatedConfigMap := configMap.DeepCopy()
	updatedConfigMap.ResourceVersion = "2"
	updatedConfigMap.Data[DefaultConfigMapKey] = `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
`

	_, err = clientset.CoreV1().ConfigMaps("default").Update(
		context.Background(),
		updatedConfigMap,
		metav1.UpdateOptions{},
	)
	require.NoError(t, err)

	// Wait for the change to be detected
	select {
	case config := <-changeDetected:
		assert.Equal(t, 2, len(config.Resources))
	case <-time.After(2 * time.Second):
		t.Fatal("Configuration change not detected within timeout")
	}
}

func TestConfigManager_Watch_InvalidUpdate(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:            DefaultConfigMapName,
			Namespace:       "default",
			ResourceVersion: "1",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changeDetected := make(chan *ResourceConfig, 1)
	onChange := func(config *ResourceConfig) {
		changeDetected <- config
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Get the initial config
	initialConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)

	// Update the ConfigMap with invalid data
	updatedConfigMap := configMap.DeepCopy()
	updatedConfigMap.ResourceVersion = "2"
	updatedConfigMap.Data[DefaultConfigMapKey] = `invalid: yaml: [`

	_, err = clientset.CoreV1().ConfigMaps("default").Update(
		context.Background(),
		updatedConfigMap,
		metav1.UpdateOptions{},
	)
	require.NoError(t, err)

	// Wait a bit to ensure the watch processes the event
	time.Sleep(200 * time.Millisecond)

	// Configuration should remain unchanged
	currentConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.Equal(t, len(initialConfig.Resources), len(currentConfig.Resources))

	// onChange should not have been called
	select {
	case <-changeDetected:
		t.Fatal("onChange should not have been called for invalid update")
	default:
		// Expected: no change detected
	}
}

func TestConfigManager_Watch_ConfigMapDeleted(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:            DefaultConfigMapName,
			Namespace:       "default",
			ResourceVersion: "1",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	changeDetected := make(chan *ResourceConfig, 1)
	onChange := func(config *ResourceConfig) {
		changeDetected <- config
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Delete the ConfigMap
	err = clientset.CoreV1().ConfigMaps("default").Delete(
		context.Background(),
		DefaultConfigMapName,
		metav1.DeleteOptions{},
	)
	require.NoError(t, err)

	// Wait for the change to be detected
	select {
	case config := <-changeDetected:
		// Should fall back to default configuration
		defaultConfig := DefaultResourceConfig()
		assert.Equal(t, len(defaultConfig.Resources), len(config.Resources))
	case <-time.After(2 * time.Second):
		t.Fatal("Configuration change not detected within timeout")
	}
}

func TestConfigManager_ConcurrentAccess(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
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

func TestConfigManager_DefaultConfigMapName(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)

	// Pass empty string for configMapName
	cm, err := NewConfigManager(clientset, "default", "")
	require.NoError(t, err)

	config, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.NotNil(t, config)
}

func TestConfigManager_MissingConfigMapKey(t *testing.T) {
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			"wrong-key": `resources: []`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)

	// Should not error, but should use default config
	require.NoError(t, err)

	config, err := cm.GetResourceConfig()
	require.NoError(t, err)

	// Should have default resources
	defaultConfig := DefaultResourceConfig()
	assert.Equal(t, len(defaultConfig.Resources), len(config.Resources))
}

func TestConfigManager_NamespacedPointerCopy(t *testing.T) {
	namespaced := true
	configMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      DefaultConfigMapName,
			Namespace: "default",
		},
		Data: map[string]string{
			DefaultConfigMapKey: `
resources:
  - group: ""
    kind: Pod
    namespaced: true
`,
		},
	}

	clientset := fake.NewSimpleClientset(configMap)
	cm, err := NewConfigManager(clientset, "default", DefaultConfigMapName)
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
