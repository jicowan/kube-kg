package neptune

import (
	"context"
	"kube-kg/internal/graph"
	"testing"
	"time"
)

func TestDefaultBatchConfig(t *testing.T) {
	cfg := DefaultBatchConfig()

	if cfg.MaxVerticesPerBatch != 40 {
		t.Errorf("Expected MaxVerticesPerBatch to be 40, got %d", cfg.MaxVerticesPerBatch)
	}

	if cfg.MaxEdgesPerBatch != 50 {
		t.Errorf("Expected MaxEdgesPerBatch to be 50, got %d", cfg.MaxEdgesPerBatch)
	}
}

func TestBuildBatchMergeNodesQuery(t *testing.T) {
	client := &Client{
		config: &Config{
			BatchConfig: DefaultBatchConfig(),
		},
	}

	tests := []struct {
		name     string
		nodes    []*graph.Node
		wantNil  bool
		contains []string
	}{
		{
			name:    "empty nodes",
			nodes:   []*graph.Node{},
			wantNil: true,
		},
		{
			name: "single node",
			nodes: []*graph.Node{
				{
					ID:    "node-1",
					Label: "Pod",
					Properties: map[string]interface{}{
						"name":      "test-pod",
						"namespace": "default",
					},
				},
			},
			contains: []string{
				"g.mergeV",
				"[(T.id): 'node-1']",
				"(T.label): 'Pod'",
				"'name': 'test-pod'",
				"'namespace': 'default'",
				".iterate()",
			},
		},
		{
			name: "multiple nodes",
			nodes: []*graph.Node{
				{
					ID:    "node-1",
					Label: "Pod",
					Properties: map[string]interface{}{
						"name": "pod-1",
					},
				},
				{
					ID:    "node-2",
					Label: "Service",
					Properties: map[string]interface{}{
						"name": "svc-1",
					},
				},
			},
			contains: []string{
				"g.mergeV",
				"[(T.id): 'node-1']",
				"[(T.id): 'node-2']",
				"(T.label): 'Pod'",
				"(T.label): 'Service'",
				"'name': 'pod-1'",
				"'name': 'svc-1'",
				".iterate()",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := client.buildBatchMergeNodesQuery(tt.nodes)

			if tt.wantNil {
				if query != "" {
					t.Errorf("Expected empty query, got: %s", query)
				}
				return
			}

			for _, substr := range tt.contains {
				if !contains(query, substr) {
					t.Errorf("Query does not contain expected substring: %s\nQuery: %s", substr, query)
				}
			}
		})
	}
}

func TestBuildBatchMergeRelationshipsQuery(t *testing.T) {
	client := &Client{
		config: &Config{
			BatchConfig: DefaultBatchConfig(),
		},
	}

	tests := []struct {
		name          string
		relationships []graph.Relationship
		wantNil       bool
		contains      []string
	}{
		{
			name:          "empty relationships",
			relationships: []graph.Relationship{},
			wantNil:       true,
		},
		{
			name: "single relationship",
			relationships: []graph.Relationship{
				{
					SourceID: "node-1",
					TargetID: "node-2",
					Type:     "OWNS",
				},
			},
			contains: []string{
				"g.mergeE",
				"[(Direction.OUT): 'node-1', (Direction.IN): 'node-2', (T.label): 'OWNS']",
				".option(onCreate, [:])",
				".option(onMatch, [:])",
				".iterate()",
			},
		},
		{
			name: "multiple relationships",
			relationships: []graph.Relationship{
				{
					SourceID: "node-1",
					TargetID: "node-2",
					Type:     "OWNS",
				},
				{
					SourceID: "node-2",
					TargetID: "node-3",
					Type:     "SELECTS",
				},
			},
			contains: []string{
				"g.mergeE",
				"[(Direction.OUT): 'node-1', (Direction.IN): 'node-2', (T.label): 'OWNS']",
				"[(Direction.OUT): 'node-2', (Direction.IN): 'node-3', (T.label): 'SELECTS']",
				".iterate()",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := client.buildBatchMergeRelationshipsQuery(tt.relationships)

			if tt.wantNil {
				if query != "" {
					t.Errorf("Expected empty query, got: %s", query)
				}
				return
			}

			for _, substr := range tt.contains {
				if !contains(query, substr) {
					t.Errorf("Query does not contain expected substring: %s\nQuery: %s", substr, query)
				}
			}
		})
	}
}

func TestMergeNodesBatch_EmptyNodes(t *testing.T) {
	// Create mock client
	client := &Client{
		config: &Config{
			BatchConfig:   DefaultBatchConfig(),
			RetryAttempts: 3,
			RetryBackoff:  100 * time.Millisecond,
		},
		pool: &ConnectionPool{
			connections: make(chan Connection, 1),
		},
	}

	ctx := context.Background()
	err := client.MergeNodesBatch(ctx, []*graph.Node{})

	if err != nil {
		t.Errorf("Expected no error for empty nodes, got: %v", err)
	}
}

func TestMergeRelationshipsBatch_EmptyRelationships(t *testing.T) {
	// Create mock client
	client := &Client{
		config: &Config{
			BatchConfig:   DefaultBatchConfig(),
			RetryAttempts: 3,
			RetryBackoff:  100 * time.Millisecond,
		},
		pool: &ConnectionPool{
			connections: make(chan Connection, 1),
		},
	}

	ctx := context.Background()
	err := client.MergeRelationshipsBatch(ctx, []graph.Relationship{})

	if err != nil {
		t.Errorf("Expected no error for empty relationships, got: %v", err)
	}
}

func TestBatchSizeCalculation(t *testing.T) {
	tests := []struct {
		name            string
		totalItems      int
		batchSize       int
		expectedBatches int
	}{
		{
			name:            "exact multiple",
			totalItems:      80,
			batchSize:       40,
			expectedBatches: 2,
		},
		{
			name:            "with remainder",
			totalItems:      85,
			batchSize:       40,
			expectedBatches: 3,
		},
		{
			name:            "less than batch size",
			totalItems:      20,
			batchSize:       40,
			expectedBatches: 1,
		},
		{
			name:            "single item",
			totalItems:      1,
			batchSize:       40,
			expectedBatches: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			batches := (tt.totalItems + tt.batchSize - 1) / tt.batchSize
			if batches != tt.expectedBatches {
				t.Errorf("Expected %d batches, got %d", tt.expectedBatches, batches)
			}
		})
	}
}

func TestBatchQueryOptimization(t *testing.T) {
	client := &Client{
		config: &Config{
			BatchConfig: DefaultBatchConfig(),
		},
	}

	// Create a batch of nodes
	nodes := make([]*graph.Node, 40)
	for i := 0; i < 40; i++ {
		nodes[i] = &graph.Node{
			ID:    "node-" + string(rune(i)),
			Label: "Pod",
			Properties: map[string]interface{}{
				"name":      "pod-" + string(rune(i)),
				"namespace": "default",
			},
		}
	}

	// Build batch query
	query := client.buildBatchMergeNodesQuery(nodes)

	// Verify query structure
	if query == "" {
		t.Fatal("Expected non-empty query")
	}

	// Query should start with "g"
	if query[0] != 'g' {
		t.Errorf("Expected query to start with 'g', got: %c", query[0])
	}

	// Query should end with ".iterate()"
	if !contains(query, ".iterate()") {
		t.Error("Expected query to end with .iterate()")
	}

	// Query should contain all node IDs
	for i := 0; i < 40; i++ {
		nodeID := "node-" + string(rune(i))
		if !contains(query, nodeID) {
			t.Errorf("Query does not contain node ID: %s", nodeID)
		}
	}
}

func TestBatchConfigValidation(t *testing.T) {
	tests := []struct {
		name      string
		config    *Config
		wantError bool
	}{
		{
			name: "valid batch config",
			config: &Config{
				Endpoint:       "localhost",
				Port:           8182,
				MaxConnections: 10,
				BatchConfig: &BatchConfig{
					MaxVerticesPerBatch: 40,
					MaxEdgesPerBatch:    50,
				},
			},
			wantError: false,
		},
		{
			name: "invalid max vertices",
			config: &Config{
				Endpoint:       "localhost",
				Port:           8182,
				MaxConnections: 10,
				BatchConfig: &BatchConfig{
					MaxVerticesPerBatch: 0,
					MaxEdgesPerBatch:    50,
				},
			},
			wantError: true,
		},
		{
			name: "invalid max edges",
			config: &Config{
				Endpoint:       "localhost",
				Port:           8182,
				MaxConnections: 10,
				BatchConfig: &BatchConfig{
					MaxVerticesPerBatch: 40,
					MaxEdgesPerBatch:    0,
				},
			},
			wantError: true,
		},
		{
			name: "nil batch config",
			config: &Config{
				Endpoint:       "localhost",
				Port:           8182,
				MaxConnections: 10,
				BatchConfig:    nil,
			},
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantError {
				t.Errorf("Validate() error = %v, wantError %v", err, tt.wantError)
			}
		})
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
