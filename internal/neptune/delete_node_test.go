package neptune

import (
	"context"
	"strings"
	"testing"
)

// TestClient_DeleteNode_EmptyUID tests that DeleteNode returns an error for empty UID.
func TestClient_DeleteNode_EmptyUID(t *testing.T) {
	client := &Client{
		config: &Config{},
	}

	err := client.DeleteNode(context.Background(), "")
	if err == nil {
		t.Error("DeleteNode() expected error for empty uid but got nil")
	}
	if !strings.Contains(err.Error(), "uid cannot be empty") {
		t.Errorf("DeleteNode() error = %v, want error containing 'uid cannot be empty'", err)
	}
}

func TestClient_buildDeleteNodeQuery(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name         string
		uid          string
		wantContains []string
	}{
		{
			name: "simple uid",
			uid:  "pod-uid-123",
			wantContains: []string{
				"g.V('pod-uid-123')",
				".fold()",
				".coalesce(",
				"unfold().drop()",
				"constant(null)",
			},
		},
		{
			name: "uid with single quotes",
			uid:  "test-uid-with-'quotes'",
			wantContains: []string{
				"g.V('test-uid-with-''quotes''')",
				".fold()",
				".coalesce(",
			},
		},
		{
			name: "uid with backslashes",
			uid:  "test-uid-with-\\backslash",
			wantContains: []string{
				"g.V('test-uid-with-\\\\backslash')",
				".fold()",
				".coalesce(",
			},
		},
		{
			name: "uid with mixed special characters",
			uid:  "uid-'with'-\\special\\-chars",
			wantContains: []string{
				"g.V('uid-''with''-\\\\special\\\\-chars')",
				".fold()",
				".coalesce(",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			query := client.buildDeleteNodeQuery(tt.uid)

			for _, want := range tt.wantContains {
				if !strings.Contains(query, want) {
					t.Errorf("buildDeleteNodeQuery() query = %v, want to contain %v", query, want)
				}
			}
		})
	}
}

// TestDeleteNodeQueryIdempotency tests that the delete query uses fold/coalesce for idempotency.
func TestDeleteNodeQueryIdempotency(t *testing.T) {
	client := &Client{}

	uid := "test-uid-123"
	query := client.buildDeleteNodeQuery(uid)

	// Verify the query uses fold/coalesce pattern for idempotency
	if !strings.Contains(query, ".fold()") {
		t.Error("Delete query should use .fold() for idempotency")
	}
	if !strings.Contains(query, ".coalesce(") {
		t.Error("Delete query should use .coalesce() for idempotency")
	}
	if !strings.Contains(query, "unfold().drop()") {
		t.Error("Delete query should use unfold().drop() to delete existing vertices")
	}
	if !strings.Contains(query, "constant(null)") {
		t.Error("Delete query should use constant(null) for non-existent vertices")
	}
}

// TestDeleteNodeQueryFormat tests the exact format of the delete query.
func TestDeleteNodeQueryFormat(t *testing.T) {
	client := &Client{}

	tests := []struct {
		name string
		uid  string
		want string
	}{
		{
			name: "basic uid",
			uid:  "test-uid-123",
			want: "g.V('test-uid-123').fold().coalesce(unfold().drop(), constant(null))",
		},
		{
			name: "uid with quotes",
			uid:  "test-'quoted'",
			want: "g.V('test-''quoted''').fold().coalesce(unfold().drop(), constant(null))",
		},
		{
			name: "uid with backslash",
			uid:  "test-\\path",
			want: "g.V('test-\\\\path').fold().coalesce(unfold().drop(), constant(null))",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := client.buildDeleteNodeQuery(tt.uid)
			if got != tt.want {
				t.Errorf("buildDeleteNodeQuery() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestDeleteNodeCascadeEdges tests that the documentation is correct about cascade deletion.
// Note: This is a documentation test - Neptune automatically removes edges when a vertex is deleted.
func TestDeleteNodeCascadeEdges(t *testing.T) {
	client := &Client{}

	// The delete query should simply drop the vertex
	// Neptune will automatically remove all connected edges
	query := client.buildDeleteNodeQuery("test-uid")

	// Verify the query doesn't explicitly handle edges
	// (Neptune does this automatically)
	if strings.Contains(query, "bothE()") {
		t.Error("Delete query should not explicitly handle edges - Neptune does this automatically")
	}
	if strings.Contains(query, "drop().iterate()") {
		t.Error("Delete query should use simple drop() - Neptune handles edge cascade automatically")
	}

	// The query should be simple and rely on Neptune's automatic edge deletion
	expectedPattern := "g.V("
	if !strings.Contains(query, expectedPattern) {
		t.Errorf("Delete query should start with %v", expectedPattern)
	}
}
