package neptune

import (
	"context"
	"fmt"
	"kube-kg/internal/graph"
	"log"
	"strings"
	"testing"
	"time"
)

// Helper function to create a test client
func createTestClient() *Client {
	cfg := &Config{
		Endpoint:          "localhost",
		Port:              8182,
		Region:            "us-west-2",
		MaxConnections:    10,
		ConnectionTimeout: 5 * time.Second,
		RetryAttempts:     3,
		RetryBackoff:      1 * time.Second,
	}
	pool, _ := NewConnectionPool(cfg.Endpoint, cfg.Port, cfg.MaxConnections, cfg.ConnectionTimeout)
	return &Client{
		config: cfg,
		pool:   pool,
		logger: log.Default(),
	}
}

func TestBeginTx(t *testing.T) {
	tests := []struct {
		name    string
		setup   func() *Client
		wantErr bool
	}{
		{
			name: "successful transaction creation",
			setup: func() *Client {
				cfg := &Config{
					Endpoint:          "localhost",
					Port:              8182,
					Region:            "us-west-2",
					MaxConnections:    10,
					ConnectionTimeout: 5 * time.Second,
					RetryAttempts:     3,
					RetryBackoff:      1 * time.Second,
				}
				pool, _ := NewConnectionPool(cfg.Endpoint, cfg.Port, cfg.MaxConnections, cfg.ConnectionTimeout)
				return &Client{
					config: cfg,
					pool:   pool,
					logger: log.Default(),
				}
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := tt.setup()
			defer client.Close(context.Background())

			ctx := context.Background()
			tx, err := client.BeginTx(ctx)

			if (err != nil) != tt.wantErr {
				t.Errorf("BeginTx() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if !tt.wantErr {
				if tx == nil {
					t.Error("BeginTx() returned nil transaction")
					return
				}
				// Type assert to access internal fields for testing
				neptuneTx, ok := tx.(*Transaction)
				if !ok {
					t.Error("Transaction is not a Neptune transaction")
					return
				}
				if neptuneTx.client != client {
					t.Error("Transaction client not set correctly")
				}
				if neptuneTx.conn == nil {
					t.Error("Transaction connection not set")
				}
				if neptuneTx.IsCommitted() {
					t.Error("New transaction should not be committed")
				}
				if neptuneTx.IsRolledBack() {
					t.Error("New transaction should not be rolled back")
				}
				if neptuneTx.OperationCount() != 0 {
					t.Error("New transaction should have no operations")
				}
			}
		})
	}
}

func TestTransaction_MergeNode(t *testing.T) {
	tests := []struct {
		name     string
		setup    func() graph.Transaction
		node     *graph.Node
		wantErr  bool
		errMsg   string
		checkOps bool
		wantOps  int
	}{
		{
			name: "add node to transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			node: &graph.Node{
				ID:    "test-uid-1",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name":      "test-pod",
					"namespace": "default",
				},
			},
			wantErr:  false,
			checkOps: true,
			wantOps:  1,
		},
		{
			name: "nil node returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			node:    nil,
			wantErr: true,
			errMsg:  "node cannot be nil",
		},
		{
			name: "committed transaction returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.committed = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			node: &graph.Node{
				ID:    "test-uid-1",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": "test-pod",
				},
			},
			wantErr: true,
			errMsg:  "already committed",
		},
		{
			name: "rolled back transaction returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.rolledBack = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			node: &graph.Node{
				ID:    "test-uid-1",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": "test-pod",
				},
			},
			wantErr: true,
			errMsg:  "already rolled back",
		},
		{
			name: "transaction size limit exceeded",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				// Fill transaction to limit
				neptuneTx.mutex.Lock()
				for i := 0; i < neptuneTx.maxOps; i++ {
					neptuneTx.operations = append(neptuneTx.operations, "dummy")
				}
				neptuneTx.mutex.Unlock()
				return tx
			},
			node: &graph.Node{
				ID:    "test-uid-1",
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": "test-pod",
				},
			},
			wantErr: true,
			errMsg:  "size limit exceeded",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := tt.setup()
			neptuneTx := tx.(*Transaction)
			defer neptuneTx.client.Close(context.Background())

			err := tx.MergeNode(context.Background(), tt.node)

			if (err != nil) != tt.wantErr {
				t.Errorf("MergeNode() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr && tt.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("MergeNode() error = %v, want error containing %q", err, tt.errMsg)
				}
			}

			if tt.checkOps {
				if neptuneTx.OperationCount() != tt.wantOps {
					t.Errorf("Transaction has %d operations, want %d", neptuneTx.OperationCount(), tt.wantOps)
				}
			}
		})
	}
}

func TestTransaction_MergeRelationship(t *testing.T) {
	tests := []struct {
		name     string
		setup    func() graph.Transaction
		rel      graph.Relationship
		wantErr  bool
		errMsg   string
		checkOps bool
		wantOps  int
	}{
		{
			name: "add relationship to transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			rel: graph.Relationship{
				SourceID: "source-uid",
				TargetID: "target-uid",
				Type:     "OWNS",
			},
			wantErr:  false,
			checkOps: true,
			wantOps:  1,
		},
		{
			name: "empty source ID returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			rel: graph.Relationship{
				SourceID: "",
				TargetID: "target-uid",
				Type:     "OWNS",
			},
			wantErr: true,
			errMsg:  "source ID cannot be empty",
		},
		{
			name: "empty target ID returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			rel: graph.Relationship{
				SourceID: "source-uid",
				TargetID: "",
				Type:     "OWNS",
			},
			wantErr: true,
			errMsg:  "target ID cannot be empty",
		},
		{
			name: "empty type returns error",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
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
			tx := tt.setup()
			neptuneTx := tx.(*Transaction)
			defer neptuneTx.client.Close(context.Background())

			err := tx.MergeRelationship(context.Background(), tt.rel)

			if (err != nil) != tt.wantErr {
				t.Errorf("MergeRelationship() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr && tt.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("MergeRelationship() error = %v, want error containing %q", err, tt.errMsg)
				}
			}

			if tt.checkOps {
				if neptuneTx.OperationCount() != tt.wantOps {
					t.Errorf("Transaction has %d operations, want %d", neptuneTx.OperationCount(), tt.wantOps)
				}
			}
		})
	}
}

func TestTransaction_Commit(t *testing.T) {
	tests := []struct {
		name    string
		setup   func() graph.Transaction
		wantErr bool
		errMsg  string
	}{
		{
			name: "commit empty transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			wantErr: false,
		},
		{
			name: "commit transaction with operations",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				node := &graph.Node{
					ID:    "test-uid",
					Label: "Pod",
					Properties: map[string]interface{}{
						"name": "test-pod",
					},
				}
				tx.MergeNode(context.Background(), node)
				return tx
			},
			wantErr: false,
		},
		{
			name: "commit already committed transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.committed = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			wantErr: true,
			errMsg:  "already committed",
		},
		{
			name: "commit already rolled back transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.rolledBack = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			wantErr: true,
			errMsg:  "already rolled back",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := tt.setup()
			neptuneTx := tx.(*Transaction)
			defer neptuneTx.client.Close(context.Background())

			err := tx.Commit(context.Background())

			if (err != nil) != tt.wantErr {
				t.Errorf("Commit() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr && tt.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Commit() error = %v, want error containing %q", err, tt.errMsg)
				}
			}

			if !tt.wantErr {
				if !neptuneTx.IsCommitted() {
					t.Error("Transaction should be marked as committed")
				}
			}
		})
	}
}

func TestTransaction_Rollback(t *testing.T) {
	tests := []struct {
		name    string
		setup   func() graph.Transaction
		wantErr bool
		errMsg  string
	}{
		{
			name: "rollback transaction with operations",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				node := &graph.Node{
					ID:    "test-uid",
					Label: "Pod",
					Properties: map[string]interface{}{
						"name": "test-pod",
					},
				}
				tx.MergeNode(context.Background(), node)
				return tx
			},
			wantErr: false,
		},
		{
			name: "rollback empty transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				return tx
			},
			wantErr: false,
		},
		{
			name: "rollback already committed transaction",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.committed = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			wantErr: true,
			errMsg:  "already committed",
		},
		{
			name: "rollback already rolled back transaction (idempotent)",
			setup: func() graph.Transaction {
				client := createTestClient()
				tx, _ := client.BeginTx(context.Background())
				neptuneTx := tx.(*Transaction)
				neptuneTx.mutex.Lock()
				neptuneTx.rolledBack = true
				neptuneTx.mutex.Unlock()
				return tx
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := tt.setup()
			neptuneTx := tx.(*Transaction)
			defer neptuneTx.client.Close(context.Background())

			opsBefore := neptuneTx.OperationCount()

			err := tx.Rollback(context.Background())

			if (err != nil) != tt.wantErr {
				t.Errorf("Rollback() error = %v, wantErr %v", err, tt.wantErr)
				return
			}

			if tt.wantErr && tt.errMsg != "" {
				if err == nil || !strings.Contains(err.Error(), tt.errMsg) {
					t.Errorf("Rollback() error = %v, want error containing %q", err, tt.errMsg)
				}
			}

			if !tt.wantErr {
				if !neptuneTx.IsRolledBack() {
					t.Error("Transaction should be marked as rolled back")
				}
				if opsBefore > 0 && neptuneTx.OperationCount() != 0 {
					t.Error("Operations should be cleared after rollback")
				}
			}
		})
	}
}

func TestTransaction_buildCombinedQuery(t *testing.T) {
	tests := []struct {
		name       string
		operations []string
		want       string
	}{
		{
			name:       "empty operations",
			operations: []string{},
			want:       "",
		},
		{
			name: "single operation",
			operations: []string{
				"g.mergeV([(T.id): 'uid-1'])",
			},
			want: "g.mergeV([(T.id): 'uid-1']).iterate()",
		},
		{
			name: "multiple operations",
			operations: []string{
				"g.mergeV([(T.id): 'uid-1'])",
				"g.mergeV([(T.id): 'uid-2'])",
				"g.mergeE([(Direction.OUT): 'uid-1', (Direction.IN): 'uid-2'])",
			},
			want: "g.mergeV([(T.id): 'uid-1']).iterate().g.mergeV([(T.id): 'uid-2']).iterate().g.mergeE([(Direction.OUT): 'uid-1', (Direction.IN): 'uid-2']).iterate()",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := createTestClient()
			tx, _ := client.BeginTx(context.Background())
			defer client.Close(context.Background())

			neptuneTx := tx.(*Transaction)
			neptuneTx.mutex.Lock()
			neptuneTx.operations = tt.operations
			neptuneTx.mutex.Unlock()

			got := neptuneTx.buildCombinedQuery()
			if got != tt.want {
				t.Errorf("buildCombinedQuery() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTransaction_OperationCount(t *testing.T) {
	client := createTestClient()
	defer client.Close(context.Background())

	tx, _ := client.BeginTx(context.Background())
	neptuneTx := tx.(*Transaction)

	if neptuneTx.OperationCount() != 0 {
		t.Errorf("New transaction should have 0 operations, got %d", neptuneTx.OperationCount())
	}

	// Add a node
	node := &graph.Node{
		ID:    "test-uid",
		Label: "Pod",
		Properties: map[string]interface{}{
			"name": "test-pod",
		},
	}
	tx.MergeNode(context.Background(), node)

	if neptuneTx.OperationCount() != 1 {
		t.Errorf("Transaction should have 1 operation, got %d", neptuneTx.OperationCount())
	}

	// Add a relationship
	rel := graph.Relationship{
		SourceID: "source-uid",
		TargetID: "target-uid",
		Type:     "OWNS",
	}
	tx.MergeRelationship(context.Background(), rel)

	if neptuneTx.OperationCount() != 2 {
		t.Errorf("Transaction should have 2 operations, got %d", neptuneTx.OperationCount())
	}
}

func TestTransaction_ConcurrentOperations(t *testing.T) {
	client := createTestClient()
	defer client.Close(context.Background())

	tx, _ := client.BeginTx(context.Background())
	neptuneTx := tx.(*Transaction)

	// Add operations concurrently
	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func(id int) {
			node := &graph.Node{
				ID:    fmt.Sprintf("test-uid-%d", id),
				Label: "Pod",
				Properties: map[string]interface{}{
					"name": fmt.Sprintf("test-pod-%d", id),
				},
			}
			tx.MergeNode(context.Background(), node)
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	if neptuneTx.OperationCount() != 10 {
		t.Errorf("Transaction should have 10 operations, got %d", neptuneTx.OperationCount())
	}
}
