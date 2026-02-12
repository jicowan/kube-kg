package k8sloader

import (
        "fmt"
        "log/slog"
        "strings"

        "kube-kg/internal/graph"

        "k8s.io/apimachinery/pkg/runtime/schema"
)

// DescriptionEnricher enriches graph node properties with field descriptions from OpenAPI schemas.
// When enabled, it adds "_desc" suffix properties for fields that have descriptions in the schema.
//
// For example, if a node has property "replicas=3" and the schema has a description for
// spec.replicas, the enricher adds "replicas_desc=The desired number of pod replicas".
//
// Thread-safety: The enricher is thread-safe as it only reads from the SchemaFetcher.
//
// Implements: Task 15.1, 15.2, 15.3
type DescriptionEnricher struct {
        // schemaFetcher is used to get field descriptions from OpenAPI schemas
        schemaFetcher *SchemaFetcher

        // enabled controls whether enrichment is active
        enabled bool
}

// NewDescriptionEnricher creates a new DescriptionEnricher instance.
//
// Parameters:
//   - schemaFetcher: The SchemaFetcher for retrieving field descriptions (can be nil if disabled)
//   - enabled: Whether enrichment should be performed
//
// Returns:
//   - *DescriptionEnricher: The initialized enricher
//   - error: An error if enabled but schemaFetcher is nil
//
// Implements: Task 15.1
func NewDescriptionEnricher(schemaFetcher *SchemaFetcher, enabled bool) (*DescriptionEnricher, error) {
        if enabled && schemaFetcher == nil {
                return nil, fmt.Errorf("schema fetcher cannot be nil when enrichment is enabled")
        }

        return &DescriptionEnricher{
                schemaFetcher: schemaFetcher,
                enabled:       enabled,
        }, nil
}

// IsEnabled returns whether enrichment is currently enabled.
func (e *DescriptionEnricher) IsEnabled() bool {
        return e.enabled
}

// SetEnabled enables or disables enrichment.
// Note: Enabling enrichment requires a valid SchemaFetcher to have been provided.
func (e *DescriptionEnricher) SetEnabled(enabled bool) error {
        if enabled && e.schemaFetcher == nil {
                return fmt.Errorf("cannot enable enrichment without a schema fetcher")
        }
        e.enabled = enabled
        return nil
}

// EnrichNode enriches a graph node with field descriptions from the OpenAPI schema.
// For each property in the node, if a description is found in the schema, a new property
// with "_desc" suffix is added containing the description.
//
// Parameters:
//   - node: The graph node to enrich
//   - gvk: The GroupVersionKind of the resource
//
// Returns:
//   - *graph.Node: The enriched node (same pointer, modified in place)
//   - error: An error if schema fetching fails (the node is still returned)
//
// Implements: Task 15.3
func (e *DescriptionEnricher) EnrichNode(node *graph.Node, gvk schema.GroupVersionKind) (*graph.Node, error) {
        if !e.enabled || e.schemaFetcher == nil {
                return node, nil
        }

        if node == nil {
                return nil, fmt.Errorf("node cannot be nil")
        }

        // Get the schema for this resource type
        schemaInfo, err := e.schemaFetcher.GetSchema(gvk)
        if err != nil {
                slog.Warn("failed to get schema for enrichment",
                        "gvk", gvk.String(),
                        "error", err)
                // Return the node without enrichment rather than failing
                return node, err
        }

        if schemaInfo == nil || len(schemaInfo.Properties) == 0 {
                return node, nil
        }

        // Enrich properties with descriptions
        e.enrichProperties(node, schemaInfo)

        return node, nil
}

// enrichProperties adds description properties to the node.
// For each property in the node, it looks up the description in the schema and adds
// a corresponding "_desc" property if found.
func (e *DescriptionEnricher) enrichProperties(node *graph.Node, schemaInfo *SchemaInfo) {
        if node.Properties == nil {
                return
        }

        // Create a map of descriptions to add (to avoid modifying map during iteration)
        descriptionsToAdd := make(map[string]string)

        // Check each property for a matching schema description
        for propName := range node.Properties {
                // Skip properties that are already descriptions
                if strings.HasSuffix(propName, "_desc") {
                        continue
                }

                // Try different field path patterns
                fieldPaths := e.buildFieldPaths(propName, node.Label)
                for _, fieldPath := range fieldPaths {
                        desc := e.getFieldDescription(fieldPath, schemaInfo)
                        if desc != "" {
                                descPropName := propName + "_desc"
                                descriptionsToAdd[descPropName] = desc
                                break
                        }
                }
        }

        // Add the descriptions to the node
        for propName, desc := range descriptionsToAdd {
                node.Properties[propName] = desc
        }
}

// buildFieldPaths builds possible field paths for a property name.
// This handles the mapping from flattened property names to schema paths.
//
// For example:
//   - "name" -> ["metadata.name", "name", "spec.name"]
//   - "replicas" -> ["spec.replicas", "replicas"]
//   - "label.app" -> ["metadata.labels.app"]
func (e *DescriptionEnricher) buildFieldPaths(propName string, kind string) []string {
        paths := make([]string, 0, 4)

        // Handle special prefixes
        if strings.HasPrefix(propName, "label.") {
                // Labels are stored under metadata.labels
                labelKey := strings.TrimPrefix(propName, "label.")
                paths = append(paths, "metadata.labels."+labelKey)
                paths = append(paths, "metadata.labels")
                return paths
        }

        if strings.HasPrefix(propName, "annotation.") {
                // Annotations are stored under metadata.annotations
                annotationKey := strings.TrimPrefix(propName, "annotation.")
                paths = append(paths, "metadata.annotations."+annotationKey)
                paths = append(paths, "metadata.annotations")
                return paths
        }

        // Standard metadata fields
        metadataFields := map[string]bool{
                "name":              true,
                "namespace":         true,
                "uid":               true,
                "resourceVersion":   true,
                "creationTimestamp": true,
                "labels":            true,
                "annotations":       true,
                "finalizers":        true,
        }

        if metadataFields[propName] {
                paths = append(paths, "metadata."+propName)
        }

        // Try spec path
        paths = append(paths, "spec."+propName)

        // Try status path
        paths = append(paths, "status."+propName)

        // Try direct path
        paths = append(paths, propName)

        return paths
}

// getFieldDescription looks up the description for a field path in the schema.
//
// Implements: Task 15.2
func (e *DescriptionEnricher) getFieldDescription(fieldPath string, schemaInfo *SchemaInfo) string {
        if schemaInfo == nil || schemaInfo.Properties == nil {
                return ""
        }

        // Direct lookup
        if prop, exists := schemaInfo.Properties[fieldPath]; exists {
                return prop.Description
        }

        // Try without leading dots or with different casing
        normalizedPath := strings.TrimPrefix(fieldPath, ".")
        if prop, exists := schemaInfo.Properties[normalizedPath]; exists {
                return prop.Description
        }

        return ""
}

// EnrichNodeWithResource is a convenience method that extracts the GVK from API version and kind.
// This is useful when you have the apiVersion and kind strings rather than a GVK.
func (e *DescriptionEnricher) EnrichNodeWithResource(node *graph.Node, apiVersion, kind string) (*graph.Node, error) {
        if !e.enabled {
                return node, nil
        }

        gvk := schema.FromAPIVersionAndKind(apiVersion, kind)
        return e.EnrichNode(node, gvk)
}
