package k8sloader

import (
	"testing"
	"time"

	"kube-kg/internal/graph"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestDescriptionEnricherCreation(t *testing.T) {
	t.Run("enabled with nil schema fetcher returns error", func(t *testing.T) {
		enricher, err := NewDescriptionEnricher(nil, true)
		assert.Error(t, err)
		assert.Nil(t, enricher)
	})

	t.Run("disabled with nil schema fetcher is allowed", func(t *testing.T) {
		enricher, err := NewDescriptionEnricher(nil, false)
		require.NoError(t, err)
		require.NotNil(t, enricher)
		assert.False(t, enricher.IsEnabled())
	})
}

func TestDescriptionEnricherFieldPaths(t *testing.T) {
	enricher, _ := NewDescriptionEnricher(nil, false)

	t.Run("label field paths", func(t *testing.T) {
		paths := enricher.buildFieldPaths("label.app", "Pod")
		assert.Contains(t, paths, "metadata.labels.app")
	})

	t.Run("metadata field paths", func(t *testing.T) {
		paths := enricher.buildFieldPaths("name", "Pod")
		assert.Contains(t, paths, "metadata.name")
	})
}

func TestDescriptionEnricherEnrichNode(t *testing.T) {
	t.Run("disabled enricher returns node unchanged", func(t *testing.T) {
		enricher, _ := NewDescriptionEnricher(nil, false)
		node := &graph.Node{
			ID:         "test-uid",
			Label:      "Pod",
			Properties: map[string]interface{}{"name": "test-pod"},
		}
		gvk := schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Pod"}

		result, err := enricher.EnrichNode(node, gvk)
		require.NoError(t, err)
		assert.Equal(t, node, result)
	})
}

func TestExtractProperties(t *testing.T) {
	sf := &SchemaFetcher{ttl: time.Hour}

	schema := map[string]interface{}{
		"properties": map[string]interface{}{
			"name": map[string]interface{}{
				"description": "Name of the resource",
				"type":        "string",
			},
		},
	}

	result := make(map[string]PropertySchema)
	sf.extractProperties(schema, "", result)

	assert.Contains(t, result, "name")
	assert.Equal(t, "Name of the resource", result["name"].Description)
}
