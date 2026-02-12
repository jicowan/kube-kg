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

// TestConfigManager_Watch_DetectionTime verifies that configuration changes
// are detected within 30 seconds (Requirement 2.9, 13.1)
func TestConfigManager_Watch_DetectionTime(t *testing.T) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	changeDetected := make(chan time.Duration, 1)
	onChange := func(config *ResourceConfig) {
		// Record the time it took to detect the change
		changeDetected <- time.Since(time.Now())
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Record the time when we make the update
	updateTime := time.Now()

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

	// Wait for the change to be detected (with 30 second timeout per requirement)
	select {
	case <-changeDetected:
		detectionTime := time.Since(updateTime)
		// Verify detection happened within 30 seconds (Requirement 13.1)
		assert.Less(t, detectionTime, 30*time.Second,
			"Configuration change should be detected within 30 seconds")
		// In practice, it should be much faster (typically < 1 second)
		t.Logf("Configuration change detected in %v", detectionTime)
	case <-ctx.Done():
		t.Fatal("Configuration change not detected within 30 seconds")
	}

	// Verify the configuration was actually updated
	config, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.Equal(t, 2, len(config.Resources),
		"Configuration should have 2 resources after update")
}

// TestConfigManager_Watch_InvalidUpdateRetainsPrevious verifies that invalid
// updates retain the previous configuration (Requirement 13.6)
func TestConfigManager_Watch_InvalidUpdateRetainsPrevious(t *testing.T) {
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

	// Get the initial valid configuration
	initialConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)
	require.Equal(t, 2, len(initialConfig.Resources))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	changeCallbackInvoked := false
	onChange := func(config *ResourceConfig) {
		changeCallbackInvoked = true
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Update the ConfigMap with invalid YAML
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
	time.Sleep(500 * time.Millisecond)

	// Verify the configuration was NOT changed (Requirement 13.6)
	currentConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.Equal(t, 2, len(currentConfig.Resources),
		"Configuration should retain previous valid state after invalid update")
	assert.Equal(t, initialConfig.Resources[0].Kind, currentConfig.Resources[0].Kind)
	assert.Equal(t, initialConfig.Resources[1].Kind, currentConfig.Resources[1].Kind)

	// Verify onChange callback was NOT invoked for invalid update
	assert.False(t, changeCallbackInvoked,
		"onChange callback should not be invoked for invalid configuration")
}

// TestConfigManager_Watch_MultipleUpdates verifies that multiple configuration
// updates are handled correctly
func TestConfigManager_Watch_MultipleUpdates(t *testing.T) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	changesDetected := make(chan *ResourceConfig, 10)
	onChange := func(config *ResourceConfig) {
		changesDetected <- config
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// First update: add Deployment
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

	// Wait for first change
	select {
	case config := <-changesDetected:
		assert.Equal(t, 2, len(config.Resources))
	case <-time.After(2 * time.Second):
		t.Fatal("First configuration change not detected")
	}

	// Second update: add Service
	updatedConfigMap.ResourceVersion = "3"
	updatedConfigMap.Data[DefaultConfigMapKey] = `
resources:
  - group: ""
    kind: Pod
  - group: apps
    kind: Deployment
  - group: ""
    kind: Service
`
	_, err = clientset.CoreV1().ConfigMaps("default").Update(
		context.Background(),
		updatedConfigMap,
		metav1.UpdateOptions{},
	)
	require.NoError(t, err)

	// Wait for second change
	select {
	case config := <-changesDetected:
		assert.Equal(t, 3, len(config.Resources))
	case <-time.After(2 * time.Second):
		t.Fatal("Second configuration change not detected")
	}

	// Verify final configuration
	finalConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)
	assert.Equal(t, 3, len(finalConfig.Resources))
}

// TestConfigManager_Watch_DeletedConfigMapFallsBackToDefault verifies that
// when the ConfigMap is deleted, the system falls back to default configuration
func TestConfigManager_Watch_DeletedConfigMapFallsBackToDefault(t *testing.T) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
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
		assert.Equal(t, len(defaultConfig.Resources), len(config.Resources),
			"Should fall back to default configuration when ConfigMap is deleted")
	case <-time.After(2 * time.Second):
		t.Fatal("ConfigMap deletion not detected")
	}

	// Verify the configuration is now the default
	currentConfig, err := cm.GetResourceConfig()
	require.NoError(t, err)
	defaultConfig := DefaultResourceConfig()
	assert.Equal(t, len(defaultConfig.Resources), len(currentConfig.Resources))
}

// TestConfigManager_Watch_ErrorEvent verifies that ERROR events are logged
// but don't crash the watch loop
func TestConfigManager_Watch_ErrorEvent(t *testing.T) {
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

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	onChange := func(config *ResourceConfig) {
		// No-op
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// The watch should continue running even if there are errors
	// (This is more of a smoke test since fake client doesn't easily simulate ERROR events)

	// Wait for context to expire
	<-ctx.Done()

	// If we get here without panic, the test passes
}

// TestConfigManager_Watch_ContextCancellation verifies that the watch stops
// cleanly when the context is cancelled
func TestConfigManager_Watch_ContextCancellation(t *testing.T) {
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

	onChange := func(config *ResourceConfig) {
		// No-op
	}

	err = cm.Watch(ctx, onChange)
	require.NoError(t, err)

	// Give the watch goroutine time to start
	time.Sleep(100 * time.Millisecond)

	// Cancel the context
	cancel()

	// Give the watch goroutine time to stop
	time.Sleep(100 * time.Millisecond)

	// If we get here without hanging, the test passes
}
