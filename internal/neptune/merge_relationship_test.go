package neptune

import (
	"context"
	"kube-kg/internal/graph"
	"strings"
	"testing"
)

func TestClient_MergeRelationship(t *testing.T) {
	tests := []struct {
		name    string
		rel     graph.Relationship
		wantErr bool
		errMsg  string
	}{
		{
			name: "empty source ID",
			rel: graph.Relationship{
				SourceID: "",
				TargetID: "target-uid",
				Type:     "OWNS",
			},
			wantErr: true,
			errMsg:  "source ID cannot be empty",
		},
		{
			name: "empty target ID",
			rel: graph.Relationship{
				SourceID: "source-uid",
				TargetID: "",
				Type:     "OWNS",
			},
			wantErr: true,
			errMsg:  "target ID cannot be empty",
		},
		{
			name: "empty relationship type",
			rel: graph.Relationship{
				SourceID: "source-uid",
				TargetID: "target-uid",
				Type:     "",
			},
			wantErr: true,
			errMsg:  "type cannot be empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock client with minimal setup
			client := &Client{
				config: &Config{
					RetryAttempts: 0,
				},
			}

			// Test the method
			err := client.MergeRelationship(context.Background(), tt.rel)

			// Check error expectation
			if tt.wantErr {
				if err == nil {
					t.Errorf("MergeRelationship() expected error but got none")
				} else if tt.errMsg != "" && !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("MergeRelationship() error = %v, want error containing %v", err, tt.errMsg)
				}
			} else if err != nil {
				t.Errorf("MergeRelationship() unexpected error = %v", err)
			}
		})
	}
}

func TestClient_buildMergeRelationshipQuery(t *testing.T) {
	tests := []struct {
		name     string
		rel      graph.Relationship
		wantPart []string // Parts that should be in the query
	}{
		{
			name: "basic OWNS relationship",
			rel: graph.Relationship{
				SourceID: "deployment-uid-123",
				TargetID: "replicaset-uid-456",
				Type:     "OWNS",
			},
			wantPart: []string{
				"g.mergeE",
				"Direction.OUT",
				"deployment-uid-123",
				"Direction.IN",
				"replicaset-uid-456",
				"T.label",
				"OWNS",
				"onCreate",
				"onMatch",
			},
		},
		{
			name: "SELECTS relationship",
			rel: graph.Relationship{
				SourceID: "service-uid-789",
				TargetID: "pod-uid-111",
				Type:     "SELECTS",
			},
			wantPart: []string{
				"g.mergeE",
				"service-uid-789",
				"pod-uid-111",
				"SELECTS",
			},
		},
		{
			name: "MOUNTS relationship",
			rel: graph.Relationship{
				SourceID: "pod-uid-222",
				TargetID: "configmap-uid-333",
				Type:     "MOUNTS",
			},
			wantPart: []string{
				"g.mergeE",
				"pod-uid-222",
				"configmap-uid-333",
				"MOUNTS",
			},
		},
		{
			name: "REFERENCES relationship",
			rel: graph.Relationship{
				SourceID: "certificate-uid-444",
				TargetID: "secret-uid-555",
				Type:     "REFERENCES",
			},
			wantPart: []string{
				"g.mergeE",
				"certificate-uid-444",
				"secret-uid-555",
				"REFERENCES",
			},
		},
		{
			name: "relationship with special characters",
			rel: graph.Relationship{
				SourceID: "uid-with-'quotes'",
				TargetID: "uid-with-\\backslash",
				Type:     "OWNS",
			},
			wantPart: []string{
				"g.mergeE",
				"uid-with-''quotes''", // Escaped quotes
				"OWNS",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{}
			query := client.buildMergeRelationshipQuery(tt.rel)

			// Check that query contains expected parts
			for _, part := range tt.wantPart {
				if !strings.Contains(query, part) {
					t.Errorf("buildMergeRelationshipQuery() query = %v, want to contain %v", query, part)
				}
			}

			// Verify query structure
			if !strings.HasPrefix(query, "g.mergeE") {
				t.Errorf("buildMergeRelationshipQuery() query should start with 'g.mergeE', got %v", query)
			}

			if !strings.Contains(query, "option(onCreate") {
				t.Errorf("buildMergeRelationshipQuery() query should contain 'option(onCreate', got %v", query)
			}

			if !strings.Contains(query, "option(onMatch") {
				t.Errorf("buildMergeRelationshipQuery() query should contain 'option(onMatch', got %v", query)
			}
		})
	}
}

func TestClient_MergeRelationship_Idempotency(t *testing.T) {
	// This test verifies that the query structure supports idempotent operations
	// The actual idempotency is guaranteed by Neptune's mergeE implementation

	client := &Client{}

	rel := graph.Relationship{
		SourceID: "source-uid-123",
		TargetID: "target-uid-456",
		Type:     "OWNS",
	}

	// Build query twice
	query1 := client.buildMergeRelationshipQuery(rel)
	query2 := client.buildMergeRelationshipQuery(rel)

	// Queries should be identical
	if query1 != query2 {
		t.Errorf("buildMergeRelationshipQuery() should produce identical queries for same relationship, got:\n%v\nvs\n%v", query1, query2)
	}

	// Verify the query uses mergeE (which is idempotent)
	if !strings.Contains(query1, "mergeE") {
		t.Errorf("buildMergeRelationshipQuery() should use mergeE for idempotency, got %v", query1)
	}
}

func TestClient_MergeRelationship_AllRelationshipTypes(t *testing.T) {
	// Test all supported relationship types from the requirements
	relationshipTypes := []string{
		"OWNS",
		"SELECTS",
		"MOUNTS",
		"REFERENCES",
		"TARGETS",
		"PROTECTS",
		"ROUTES_TO",
		"SECURES",
		"INSTANCE_OF",
	}

	client := &Client{}

	for _, relType := range relationshipTypes {
		t.Run(relType, func(t *testing.T) {
			rel := graph.Relationship{
				SourceID: "source-uid",
				TargetID: "target-uid",
				Type:     relType,
			}

			query := client.buildMergeRelationshipQuery(rel)

			// Verify the relationship type is in the query
			if !strings.Contains(query, relType) {
				t.Errorf("buildMergeRelationshipQuery() should contain relationship type %v, got %v", relType, query)
			}

			// Verify query structure
			if !strings.HasPrefix(query, "g.mergeE") {
				t.Errorf("buildMergeRelationshipQuery() should start with 'g.mergeE', got %v", query)
			}
		})
	}
}

func TestClient_MergeRelationship_QueryFormat(t *testing.T) {
	// Test that the query follows the correct Gremlin mergeE format
	client := &Client{}

	rel := graph.Relationship{
		SourceID: "source-123",
		TargetID: "target-456",
		Type:     "OWNS",
	}

	query := client.buildMergeRelationshipQuery(rel)

	// The query should follow this pattern:
	// g.mergeE([(Direction.OUT): 'source', (Direction.IN): 'target', (T.label): 'TYPE'])
	//   .option(onCreate, [:])
	//   .option(onMatch, [:])

	expectedPatterns := []string{
		"g.mergeE([",
		"(Direction.OUT):",
		"(Direction.IN):",
		"(T.label):",
		"]).option(onCreate, [:]).option(onMatch, [:])",
	}

	for _, pattern := range expectedPatterns {
		if !strings.Contains(query, pattern) {
			t.Errorf("buildMergeRelationshipQuery() query should contain pattern %v, got %v", pattern, query)
		}
	}
}

func TestClient_MergeRelationship_EscapingSpecialCharacters(t *testing.T) {
	// Test that special characters in UIDs are properly escaped
	tests := []struct {
		name     string
		sourceID string
		targetID string
		wantIn   string
	}{
		{
			name:     "single quotes",
			sourceID: "uid-with-'quotes'",
			targetID: "target",
			wantIn:   "uid-with-''quotes''", // Single quotes should be doubled
		},
		{
			name:     "backslashes",
			sourceID: "uid-with-\\backslash",
			targetID: "target",
			wantIn:   "uid-with-\\\\backslash", // Backslashes should be doubled
		},
		{
			name:     "both special characters",
			sourceID: "uid-with-'quotes'-and-\\backslash",
			targetID: "target",
			wantIn:   "uid-with-''quotes''-and-\\\\backslash",
		},
	}

	client := &Client{}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rel := graph.Relationship{
				SourceID: tt.sourceID,
				TargetID: tt.targetID,
				Type:     "OWNS",
			}

			query := client.buildMergeRelationshipQuery(rel)

			if !strings.Contains(query, tt.wantIn) {
				t.Errorf("buildMergeRelationshipQuery() query should contain escaped string %v, got %v", tt.wantIn, query)
			}
		})
	}
}
