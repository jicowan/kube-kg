package neptune

import (
	"context"
	"kube-kg/internal/graph"
	"strings"
	"testing"
)

// TestClient_MergeNode_NilNode tests that MergeNode returns an error for nil node.
func TestClient_MergeNode_NilNode(t *testing.T) {
	client := &Client{
		config: &Config{},
	}

	err := client.MergeNode(context.Background(), nil)
	if err == nil {
		t.Error("MergeNode() expected error for nil node but got nil")
	}
	if !strings.Contains(err.Error(), "node cannot be nil") {
		t.Errorf("MergeNode() error = %v, want error containing 'node cannot be nil'", err)
	}
}

func TestClient_buildMergeNodeQuery(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name           string
		node           *graph.Node
		wantContains   []string
		wantNotContain []string
	}{
		{
			name: "basic pod node",
			node: &graph.Node{
				ID:    "pod-uid-123",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name":      "nginx-pod",
					"namespace": "default",
				},
			},
			wantContains: []string{
				"g.mergeV",
				"[(T.id): 'pod-uid-123']",
				"onCreate",
				"onMatch",
				"(T.label): 'Pod'",
				"'uid': 'pod-uid-123'",
				"'kind': 'Pod'",
				"'name': 'nginx-pod'",
				"'namespace': 'default'",
			},
			wantNotContain: []string{},
		},
		{
			name: "node with label and annotation prefixes",
			node: &graph.Node{
				ID:    "pod-uid-456",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name":           "app-pod",
					"label.app":      "nginx",
					"annotation.key": "value",
				},
			},
			wantContains: []string{
				"'label.app': 'nginx'",
				"'annotation.key': 'value'",
			},
			wantNotContain: []string{},
		},
		{
			name: "node with special characters",
			node: &graph.Node{
				ID:    "cm-uid-789",
				Label: "ConfigMap",
				Properties: map[string]interface{}{
					"name":        "my-config",
					"description": "Test with 'quotes'",
				},
			},
			wantContains: []string{
				"'description': 'Test with ''quotes'''", // Single quotes should be escaped
			},
			wantNotContain: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := client.buildMergeNodeQuery(tt.node)

			for _, want := range tt.wantContains {
				if !strings.Contains(query, want) {
					t.Errorf("buildMergeNodeQuery() query = %v, want to contain %v", query, want)
				}
			}

			for _, notWant := range tt.wantNotContain {
				if strings.Contains(query, notWant) {
					t.Errorf("buildMergeNodeQuery() query = %v, should not contain %v", query, notWant)
				}
			}
		})
	}
}

func TestClient_buildPropertiesMap(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name         string
		node         *graph.Node
		includeLabel bool
		wantContains []string
	}{
		{
			name: "with label",
			node: &graph.Node{
				ID:    "pod-uid-123",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": "test-pod",
				},
			},
			includeLabel: true,
			wantContains: []string{
				"(T.label): 'Pod'",
				"'uid': 'pod-uid-123'",
				"'kind': 'Pod'",
				"'name': 'test-pod'",
			},
		},
		{
			name: "without label",
			node: &graph.Node{
				ID:    "pod-uid-123",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": "test-pod",
				},
			},
			includeLabel: false,
			wantContains: []string{
				"'uid': 'pod-uid-123'",
				"'kind': 'Pod'",
				"'name': 'test-pod'",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := client.buildPropertiesMap(tt.node, tt.includeLabel)

			for _, want := range tt.wantContains {
				if !strings.Contains(result, want) {
					t.Errorf("buildPropertiesMap() = %v, want to contain %v", result, want)
				}
			}

			if !tt.includeLabel && strings.Contains(result, "(T.label)") {
				t.Errorf("buildPropertiesMap() = %v, should not contain (T.label) when includeLabel=false", result)
			}
		})
	}
}

func TestClient_toGremlinValue(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name  string
		value interface{}
		want  string
	}{
		{
			name:  "string value",
			value: "test",
			want:  "'test'",
		},
		{
			name:  "integer value",
			value: 42,
			want:  "42",
		},
		{
			name:  "int64 value",
			value: int64(100),
			want:  "100",
		},
		{
			name:  "float value",
			value: 3.14,
			want:  "3.140000", // Go's %f format includes trailing zeros
		},
		{
			name:  "boolean true",
			value: true,
			want:  "true",
		},
		{
			name:  "boolean false",
			value: false,
			want:  "false",
		},
		{
			name:  "nil value",
			value: nil,
			want:  "null",
		},
		{
			name:  "string with quotes",
			value: "test 'with' quotes",
			want:  "'test ''with'' quotes'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := client.toGremlinValue(tt.value)
			if got != tt.want {
				t.Errorf("toGremlinValue() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestEscapeString(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no special characters",
			input: "simple",
			want:  "simple",
		},
		{
			name:  "single quote",
			input: "test'value",
			want:  "test\\'value",
		},
		{
			name:  "multiple single quotes",
			input: "it's a 'test'",
			want:  "it\\'s a \\'test\\'",
		},
		{
			name:  "backslash",
			input: "path\\to\\file",
			want:  "path\\\\to\\\\file",
		},
		{
			name:  "mixed special characters",
			input: "test's\\path",
			want:  "test\\'s\\\\path",
		},
		{
			name:  "newline",
			input: "line1\nline2",
			want:  "line1\\nline2",
		},
		{
			name:  "tab",
			input: "col1\tcol2",
			want:  "col1\\tcol2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := escapeString(tt.input)
			if got != tt.want {
				t.Errorf("escapeString() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJoinStrings(t *testing.T) {
	tests := []struct {
		name string
		strs []string
		sep  string
		want string
	}{
		{
			name: "empty slice",
			strs: []string{},
			sep:  ", ",
			want: "",
		},
		{
			name: "single element",
			strs: []string{"one"},
			sep:  ", ",
			want: "one",
		},
		{
			name: "multiple elements",
			strs: []string{"one", "two", "three"},
			sep:  ", ",
			want: "one, two, three",
		},
		{
			name: "different separator",
			strs: []string{"a", "b", "c"},
			sep:  "|",
			want: "a|b|c",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := joinStrings(tt.strs, tt.sep)
			if got != tt.want {
				t.Errorf("joinStrings() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestMergeNodeIdempotency tests that merging the same node multiple times produces identical queries.
func TestMergeNodeIdempotency(t *testing.T) {
	client := &Client{}

	node := &graph.Node{
		ID:    "pod-uid-123",
		Label: "Pod",
		Properties: map[string]interface{}{
			"name":      "test-pod",
			"namespace": "default",
		},
	}

	// Build query twice - should produce identical results
	query1 := client.buildMergeNodeQuery(node)
	query2 := client.buildMergeNodeQuery(node)

	if query1 != query2 {
		t.Errorf("buildMergeNodeQuery() not idempotent: query1 = %v, query2 = %v", query1, query2)
	}
}

// TestMergeNodePropertyMapping tests that label.* and annotation.* prefixes are preserved.
func TestMergeNodePropertyMapping(t *testing.T) {
	client := &Client{}

	node := &graph.Node{
		ID:    "pod-uid-123",
		Label: "Pod",
		Properties: map[string]interface{}{
			"name":                  "test-pod",
			"label.app":             "nginx",
			"label.version":         "1.0",
			"annotation.prometheus": "true",
			"annotation.owner":      "team-a",
		},
	}

	query := client.buildMergeNodeQuery(node)

	// Verify all label.* properties are included
	if !strings.Contains(query, "'label.app': 'nginx'") {
		t.Errorf("Query missing label.app property")
	}
	if !strings.Contains(query, "'label.version': '1.0'") {
		t.Errorf("Query missing label.version property")
	}

	// Verify all annotation.* properties are included
	if !strings.Contains(query, "'annotation.prometheus': 'true'") {
		t.Errorf("Query missing annotation.prometheus property")
	}
	if !strings.Contains(query, "'annotation.owner': 'team-a'") {
		t.Errorf("Query missing annotation.owner property")
	}
}

// TestMergeNodeVariousPropertyTypes tests handling of different property value types.
func TestMergeNodeVariousPropertyTypes(t *testing.T) {
	client := &Client{}

	node := &graph.Node{
		ID:    "deployment-uid-789",
		Label: "Deployment",
		Properties: map[string]interface{}{
			"name":     "my-deployment",
			"replicas": int64(3),
			"ready":    true,
			"progress": 0.75,
			"nilValue": nil,
		},
	}

	query := client.buildMergeNodeQuery(node)

	// Verify different types are handled correctly
	if !strings.Contains(query, "'replicas': 3") {
		t.Errorf("Query should contain integer value for replicas")
	}
	if !strings.Contains(query, "'ready': true") {
		t.Errorf("Query should contain boolean value for ready")
	}
	if !strings.Contains(query, "'progress': 0.75") {
		t.Errorf("Query should contain float value for progress")
	}
	if !strings.Contains(query, "'nilValue': null") {
		t.Errorf("Query should contain null for nil value")
	}
}
