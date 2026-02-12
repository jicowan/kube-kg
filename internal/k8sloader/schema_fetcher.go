package k8sloader

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
)

// SchemaInfo contains the schema information for a Kubernetes resource type.
// It stores the JSON schema properties and descriptions extracted from OpenAPI specs.
type SchemaInfo struct {
	// Properties stores the schema properties map
	// key: property path (e.g., "spec.replicas", "metadata.name")
	// value: property schema containing description, type, etc.
	Properties map[string]PropertySchema

	// FetchedAt records when this schema was fetched
	FetchedAt time.Time

	// Version indicates whether this is from OpenAPI v3 or v2
	Version string
}

// PropertySchema represents the schema for a single property.
type PropertySchema struct {
	Description string      `json:"description,omitempty"`
	Type        string      `json:"type,omitempty"`
	Format      string      `json:"format,omitempty"`
	Items       interface{} `json:"items,omitempty"`
	Properties  interface{} `json:"properties,omitempty"`
}

// SchemaFetcher fetches and caches OpenAPI schemas for Kubernetes resources.
// It supports both OpenAPI v3 and v2 (Swagger) with automatic fallback.
// Schemas are cached with a configurable TTL to reduce API server load.
//
// Thread-safety: All public methods are thread-safe using sync.RWMutex.
//
// Implements: Task 14.1, 14.2, 14.3, 14.5, 14.7
type SchemaFetcher struct {
	// discoveryClient is the Kubernetes discovery client used to fetch OpenAPI specs
	discoveryClient discovery.DiscoveryInterface

	// cache stores fetched schemas by GVK string
	// key: GroupVersionKind string (e.g., "apps/v1/Deployment")
	// value: SchemaInfo containing the schema and metadata
	cache map[string]*SchemaInfo

	// ttl is the time-to-live for cached schemas
	ttl time.Duration

	// mu protects concurrent access to the cache
	mu sync.RWMutex
}

// NewSchemaFetcher creates a new SchemaFetcher instance with the specified TTL.
//
// Parameters:
//   - discoveryClient: The Kubernetes discovery client for fetching OpenAPI specs
//   - ttl: Time-to-live for cached schemas (use 0 for default of 1 hour)
//
// Returns:
//   - *SchemaFetcher: The initialized schema fetcher
//   - error: An error if the discovery client is nil
//
// Implements: Task 14.1
func NewSchemaFetcher(discoveryClient discovery.DiscoveryInterface, ttl time.Duration) (*SchemaFetcher, error) {
	if discoveryClient == nil {
		return nil, fmt.Errorf("discovery client cannot be nil")
	}

	if ttl <= 0 {
		ttl = time.Hour // Default TTL
	}

	return &SchemaFetcher{
		discoveryClient: discoveryClient,
		cache:           make(map[string]*SchemaInfo),
		ttl:             ttl,
		mu:              sync.RWMutex{},
	}, nil
}

// GetSchema retrieves the schema for a given GroupVersionKind.
// It checks the cache first and fetches from the API server if the cache is empty or expired.
//
// Parameters:
//   - gvk: The GroupVersionKind to get the schema for
//
// Returns:
//   - *SchemaInfo: The schema information, or nil if not found
//   - error: An error if schema fetching fails
//
// Implements: Task 14.7
func (sf *SchemaFetcher) GetSchema(gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	key := sf.makeKey(gvk)

	// Check cache first with read lock
	sf.mu.RLock()
	cached, exists := sf.cache[key]
	sf.mu.RUnlock()

	// If cached and not expired, return it
	if exists && !sf.isExpired(cached) {
		return cached, nil
	}

	// Cache miss or expired - fetch new schema with write lock
	sf.mu.Lock()
	defer sf.mu.Unlock()

	// Double-check after acquiring write lock (another goroutine may have fetched it)
	if cached, exists := sf.cache[key]; exists && !sf.isExpired(cached) {
		return cached, nil
	}

	// Fetch new schema
	schemaInfo, err := sf.fetchSchema(gvk)
	if err != nil {
		return nil, err
	}

	// Cache the result
	sf.cache[key] = schemaInfo

	return schemaInfo, nil
}

// GetFieldDescription retrieves the description for a specific field path in a resource type.
// It uses the cached schema or fetches it if needed.
//
// Parameters:
//   - gvk: The GroupVersionKind of the resource
//   - fieldPath: The dot-separated field path (e.g., "spec.replicas", "metadata.name")
//
// Returns:
//   - string: The field description, or empty string if not found
//   - error: An error if schema fetching fails
func (sf *SchemaFetcher) GetFieldDescription(gvk schema.GroupVersionKind, fieldPath string) (string, error) {
	schemaInfo, err := sf.GetSchema(gvk)
	if err != nil {
		return "", err
	}

	if schemaInfo == nil || schemaInfo.Properties == nil {
		return "", nil
	}

	if prop, exists := schemaInfo.Properties[fieldPath]; exists {
		return prop.Description, nil
	}

	return "", nil
}

// ClearCache clears all cached schemas.
// This can be useful when the API server schemas are known to have changed.
func (sf *SchemaFetcher) ClearCache() {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	sf.cache = make(map[string]*SchemaInfo)
}

// SetTTL updates the TTL for cached schemas.
// This does not affect already cached schemas.
func (sf *SchemaFetcher) SetTTL(ttl time.Duration) {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	sf.ttl = ttl
}

// makeKey creates a cache key from a GroupVersionKind.
func (sf *SchemaFetcher) makeKey(gvk schema.GroupVersionKind) string {
	return fmt.Sprintf("%s/%s/%s", gvk.Group, gvk.Version, gvk.Kind)
}

// isExpired checks if a cached schema has expired based on TTL.
func (sf *SchemaFetcher) isExpired(schemaInfo *SchemaInfo) bool {
	if schemaInfo == nil {
		return true
	}
	return time.Since(schemaInfo.FetchedAt) > sf.ttl
}

// fetchSchema fetches the schema for a GVK from the API server.
// It tries OpenAPI v3 first, then falls back to v2 (Swagger) if v3 is unavailable.
//
// Implements: Task 14.2, 14.3
func (sf *SchemaFetcher) fetchSchema(gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	// Try OpenAPI v3 first
	schemaInfo, err := sf.fetchOpenAPIV3Schema(gvk)
	if err == nil && schemaInfo != nil && len(schemaInfo.Properties) > 0 {
		return schemaInfo, nil
	}

	slog.Debug("OpenAPI v3 schema not available or empty, falling back to v2",
		"gvk", gvk.String(),
		"error", err)

	// Fallback to OpenAPI v2 (Swagger)
	schemaInfo, err = sf.fetchOpenAPIV2Schema(gvk)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch schema for %s: %w", gvk.String(), err)
	}

	return schemaInfo, nil
}

// fetchOpenAPIV3Schema fetches the schema using OpenAPI v3.
//
// Implements: Task 14.2
func (sf *SchemaFetcher) fetchOpenAPIV3Schema(gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	// Get OpenAPI v3 root
	openAPIV3Client := sf.discoveryClient.OpenAPIV3()
	if openAPIV3Client == nil {
		return nil, fmt.Errorf("OpenAPI v3 client not available")
	}

	// Get the paths for all API groups
	paths, err := openAPIV3Client.Paths()
	if err != nil {
		return nil, fmt.Errorf("failed to get OpenAPI v3 paths: %w", err)
	}

	// Build the API path for the GVK
	apiPath := sf.buildAPIPath(gvk)

	// Find the matching path
	var gvOpenAPI3 discovery.GroupVersion
	for path, gvClient := range paths {
		if path == apiPath {
			gvOpenAPI3 = gvClient
			break
		}
	}

	if gvOpenAPI3 == nil {
		return nil, fmt.Errorf("OpenAPI v3 schema not found for path: %s", apiPath)
	}

	// Get the schema for this GroupVersion
	schemaBytes, err := gvOpenAPI3.Schema("application/json")
	if err != nil {
		return nil, fmt.Errorf("failed to get OpenAPI v3 schema: %w", err)
	}

	// Parse the schema
	return sf.parseOpenAPIV3Schema(schemaBytes, gvk)
}

// fetchOpenAPIV2Schema fetches the schema using OpenAPI v2 (Swagger).
//
// Implements: Task 14.3
func (sf *SchemaFetcher) fetchOpenAPIV2Schema(gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	// Get OpenAPI v2 schema (Swagger)
	openAPISchema, err := sf.discoveryClient.OpenAPISchema()
	if err != nil {
		return nil, fmt.Errorf("failed to get OpenAPI v2 schema: %w", err)
	}

	if openAPISchema == nil || openAPISchema.Definitions == nil {
		return nil, fmt.Errorf("OpenAPI v2 schema is empty")
	}

	// Build the definition name for the GVK
	defName := sf.buildDefinitionName(gvk)

	// Find the definition
	for _, def := range openAPISchema.Definitions.AdditionalProperties {
		if def.Name == defName {
			return sf.parseOpenAPIV2Definition(def.Value, gvk)
		}
	}

	// Try alternative definition naming patterns
	alternativeNames := sf.buildAlternativeDefinitionNames(gvk)
	for _, altName := range alternativeNames {
		for _, def := range openAPISchema.Definitions.AdditionalProperties {
			if def.Name == altName {
				return sf.parseOpenAPIV2Definition(def.Value, gvk)
			}
		}
	}

	return nil, fmt.Errorf("OpenAPI v2 definition not found for: %s", defName)
}

// buildAPIPath builds the OpenAPI v3 API path for a GVK.
func (sf *SchemaFetcher) buildAPIPath(gvk schema.GroupVersionKind) string {
	if gvk.Group == "" {
		// Core API group
		return fmt.Sprintf("api/%s", gvk.Version)
	}
	return fmt.Sprintf("apis/%s/%s", gvk.Group, gvk.Version)
}

// buildDefinitionName builds the OpenAPI v2 definition name for a GVK.
func (sf *SchemaFetcher) buildDefinitionName(gvk schema.GroupVersionKind) string {
	if gvk.Group == "" {
		// Core API group: io.k8s.api.core.v1.Pod
		return fmt.Sprintf("io.k8s.api.core.%s.%s", gvk.Version, gvk.Kind)
	}
	// Named API group: io.k8s.api.apps.v1.Deployment
	return fmt.Sprintf("io.k8s.api.%s.%s.%s", gvk.Group, gvk.Version, gvk.Kind)
}

// buildAlternativeDefinitionNames builds alternative definition names to try.
func (sf *SchemaFetcher) buildAlternativeDefinitionNames(gvk schema.GroupVersionKind) []string {
	names := make([]string, 0, 3)

	if gvk.Group == "" {
		// Alternative patterns for core API
		names = append(names, fmt.Sprintf("io.k8s.kubernetes.pkg.api.%s.%s", gvk.Version, gvk.Kind))
		names = append(names, fmt.Sprintf("%s.%s", gvk.Version, gvk.Kind))
	} else {
		// Alternative patterns for named API groups
		// Replace dots in group name with underscores or remove them
		groupNoDots := gvk.Group
		names = append(names, fmt.Sprintf("io.k8s.api.%s.%s.%s", groupNoDots, gvk.Version, gvk.Kind))
	}

	return names
}

// parseOpenAPIV3Schema parses OpenAPI v3 schema bytes into SchemaInfo.
func (sf *SchemaFetcher) parseOpenAPIV3Schema(schemaBytes []byte, gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	// Parse the JSON schema
	var schema map[string]interface{}
	if err := json.Unmarshal(schemaBytes, &schema); err != nil {
		return nil, fmt.Errorf("failed to parse OpenAPI v3 schema JSON: %w", err)
	}

	schemaInfo := &SchemaInfo{
		Properties: make(map[string]PropertySchema),
		FetchedAt:  time.Now(),
		Version:    "v3",
	}

	// Navigate to the schemas/components section
	components, ok := schema["components"].(map[string]interface{})
	if !ok {
		return schemaInfo, nil
	}

	schemas, ok := components["schemas"].(map[string]interface{})
	if !ok {
		return schemaInfo, nil
	}

	// Find the schema for the GVK
	defName := sf.buildV3DefinitionName(gvk)
	kindSchema, ok := schemas[defName].(map[string]interface{})
	if !ok {
		// Try alternative names
		altNames := sf.buildAlternativeV3DefinitionNames(gvk)
		for _, altName := range altNames {
			if s, ok := schemas[altName].(map[string]interface{}); ok {
				kindSchema = s
				break
			}
		}
	}

	if kindSchema == nil {
		return schemaInfo, nil
	}

	// Extract properties recursively
	sf.extractProperties(kindSchema, "", schemaInfo.Properties)

	return schemaInfo, nil
}

// buildV3DefinitionName builds the OpenAPI v3 definition name.
func (sf *SchemaFetcher) buildV3DefinitionName(gvk schema.GroupVersionKind) string {
	if gvk.Group == "" {
		return fmt.Sprintf("io.k8s.api.core.%s.%s", gvk.Version, gvk.Kind)
	}
	return fmt.Sprintf("io.k8s.api.%s.%s.%s", gvk.Group, gvk.Version, gvk.Kind)
}

// buildAlternativeV3DefinitionNames builds alternative v3 definition names.
func (sf *SchemaFetcher) buildAlternativeV3DefinitionNames(gvk schema.GroupVersionKind) []string {
	names := make([]string, 0, 2)
	names = append(names, gvk.Kind)
	if gvk.Group != "" {
		names = append(names, fmt.Sprintf("%s.%s.%s", gvk.Group, gvk.Version, gvk.Kind))
	}
	return names
}

// parseOpenAPIV2Definition parses an OpenAPI v2 definition into SchemaInfo.
func (sf *SchemaFetcher) parseOpenAPIV2Definition(def interface{}, gvk schema.GroupVersionKind) (*SchemaInfo, error) {
	schemaInfo := &SchemaInfo{
		Properties: make(map[string]PropertySchema),
		FetchedAt:  time.Now(),
		Version:    "v2",
	}

	// Convert the definition to a map for easier navigation
	defBytes, err := json.Marshal(def)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal definition: %w", err)
	}

	var defMap map[string]interface{}
	if err := json.Unmarshal(defBytes, &defMap); err != nil {
		return nil, fmt.Errorf("failed to unmarshal definition: %w", err)
	}

	// Extract properties recursively
	sf.extractProperties(defMap, "", schemaInfo.Properties)

	return schemaInfo, nil
}

// extractProperties recursively extracts property descriptions from a schema.
// It builds flat property paths like "spec.replicas" or "metadata.name".
func (sf *SchemaFetcher) extractProperties(schema map[string]interface{}, prefix string, result map[string]PropertySchema) {
	// Extract description at current level
	if desc, ok := schema["description"].(string); ok && prefix != "" {
		propSchema := PropertySchema{Description: desc}
		if typ, ok := schema["type"].(string); ok {
			propSchema.Type = typ
		}
		result[prefix] = propSchema
	}

	// Get properties from the schema
	properties, ok := schema["properties"].(map[string]interface{})
	if !ok {
		return
	}

	// Recursively extract from each property
	for propName, propValue := range properties {
		propMap, ok := propValue.(map[string]interface{})
		if !ok {
			continue
		}

		// Build the full property path
		fullPath := propName
		if prefix != "" {
			fullPath = prefix + "." + propName
		}

		// Extract description for this property
		if desc, ok := propMap["description"].(string); ok {
			propSchema := PropertySchema{Description: desc}
			if typ, ok := propMap["type"].(string); ok {
				propSchema.Type = typ
			}
			result[fullPath] = propSchema
		}

		// Recursively extract nested properties
		sf.extractProperties(propMap, fullPath, result)

		// Handle items for array types
		if items, ok := propMap["items"].(map[string]interface{}); ok {
			sf.extractProperties(items, fullPath, result)
		}
	}
}

// CacheStats returns statistics about the schema cache.
func (sf *SchemaFetcher) CacheStats() (total int, expired int) {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	total = len(sf.cache)
	for _, info := range sf.cache {
		if sf.isExpired(info) {
			expired++
		}
	}
	return total, expired
}
