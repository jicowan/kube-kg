package k8sloader

import (
	"fmt"
	"os"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
	"k8s.io/klog/v2"
)

// configManager implements the ConfigManager interface.
type configManager struct {
	configPath string // Path to mounted config file

	mu            sync.RWMutex
	currentConfig *ResourceConfig
}

// NewConfigManager creates a new ConfigManager instance.
// It reads the configuration from a mounted file.
// If the file is not found or invalid, it uses the default configuration.
func NewConfigManager(configPath string) (ConfigManager, error) {
	if configPath == "" {
		configPath = "/config/config.yaml" // Default mounted config path
	}

	cm := &configManager{
		configPath: configPath,
	}

	// Load initial configuration
	if err := cm.loadConfig(); err != nil {
		klog.Warningf("Failed to load configuration from %s: %v, using defaults", configPath, err)
		cm.currentConfig = DefaultResourceConfig()
	}

	return cm, nil
}

// GetResourceConfig returns the current resource configuration.
func (cm *configManager) GetResourceConfig() (*ResourceConfig, error) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	if cm.currentConfig == nil {
		return nil, fmt.Errorf("configuration not loaded")
	}

	// Return a copy to prevent external modifications
	return cm.copyConfig(cm.currentConfig), nil
}

// loadConfig loads the configuration from the mounted file.
func (cm *configManager) loadConfig() error {
	data, err := os.ReadFile(cm.configPath)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	klog.Infof("Loading configuration from mounted file: %s", cm.configPath)
	config, err := cm.parseConfig(string(data))
	if err != nil {
		return fmt.Errorf("failed to parse config: %w", err)
	}

	if err := cm.validateConfig(config); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}

	// Deduplicate resources
	config.Resources = cm.deduplicateResources(config.Resources)

	cm.mu.Lock()
	cm.currentConfig = config
	cm.mu.Unlock()

	klog.Info("Configuration loaded successfully from mounted file")
	return nil
}

// parseConfig parses the YAML configuration data.
func (cm *configManager) parseConfig(data string) (*ResourceConfig, error) {
	var config ResourceConfig
	if err := yaml.Unmarshal([]byte(data), &config); err != nil {
		return nil, fmt.Errorf("failed to unmarshal YAML: %w", err)
	}

	// Set defaults if not specified
	if config.SchemaCacheTTL == 0 {
		config.SchemaCacheTTL = time.Hour
	}

	return &config, nil
}

// validateConfig validates the resource configuration.
func (cm *configManager) validateConfig(config *ResourceConfig) error {
	if config == nil {
		return fmt.Errorf("configuration is nil")
	}

	if len(config.Resources) == 0 {
		return fmt.Errorf("no resources configured")
	}

	// Validate each resource specification
	for i, spec := range config.Resources {
		if err := cm.validateResourceSpec(spec); err != nil {
			return fmt.Errorf("invalid resource spec at index %d: %w", i, err)
		}
	}

	// Validate schema cache TTL
	if config.SchemaCacheTTL < 0 {
		return fmt.Errorf("schemaCacheTTL must be non-negative")
	}

	return nil
}

// validateResourceSpec validates a single resource specification.
func (cm *configManager) validateResourceSpec(spec ResourceSpec) error {
	if spec.Kind == "" {
		return fmt.Errorf("kind is required")
	}

	// Group can be empty for core resources
	// Version can be empty (will use preferred version)
	// Namespaced can be nil (will auto-detect)

	return nil
}

// deduplicateResources removes duplicate resource specifications.
func (cm *configManager) deduplicateResources(resources []ResourceSpec) []ResourceSpec {
	seen := make(map[string]bool)
	result := make([]ResourceSpec, 0, len(resources))

	for _, spec := range resources {
		key := cm.resourceKey(spec)
		if !seen[key] {
			seen[key] = true
			result = append(result, spec)
		}
	}

	return result
}

// resourceKey generates a unique key for a resource specification.
func (cm *configManager) resourceKey(spec ResourceSpec) string {
	key := fmt.Sprintf("%s/%s", spec.Group, spec.Kind)
	if spec.Version != "" {
		key = fmt.Sprintf("%s/%s", key, spec.Version)
	}
	return key
}

// copyConfig creates a deep copy of the resource configuration.
func (cm *configManager) copyConfig(config *ResourceConfig) *ResourceConfig {
	if config == nil {
		return nil
	}

	copy := &ResourceConfig{
		EnableFieldDescriptions: config.EnableFieldDescriptions,
		SchemaCacheTTL:          config.SchemaCacheTTL,
		Resources:               make([]ResourceSpec, len(config.Resources)),
	}

	for i, spec := range config.Resources {
		copy.Resources[i] = spec
		// Copy the Namespaced pointer if it exists
		if spec.Namespaced != nil {
			val := *spec.Namespaced
			copy.Resources[i].Namespaced = &val
		}
	}

	return copy
}
