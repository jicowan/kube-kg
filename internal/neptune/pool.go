package neptune

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
)

// Connection represents a Neptune connection (placeholder for actual Gremlin connection).
// In a real implementation, this would wrap the Gremlin driver connection.
type Connection interface {
	// Execute executes a Gremlin query
	Execute(ctx context.Context, query string) (interface{}, error)
	// Close closes the connection
	Close() error
	// IsHealthy checks if the connection is healthy
	IsHealthy(ctx context.Context) bool
}

// ConnectionPool manages a pool of Neptune connections.
type ConnectionPool struct {
	connections chan Connection
	factory     func() (Connection, error)
	maxSize     int
	timeout     time.Duration
	mutex       sync.Mutex
	closed      bool
}

// ConnectionPoolConfig holds configuration for the connection pool.
type ConnectionPoolConfig struct {
	Endpoint      string
	Port          int
	Region        string
	EnableIAMAuth bool
	MaxSize       int
	Timeout       time.Duration
}

// NewConnectionPool creates a new connection pool.
func NewConnectionPool(endpoint string, port int, maxSize int, timeout time.Duration) (*ConnectionPool, error) {
	// Default to IAM auth enabled for backward compatibility
	return NewConnectionPoolWithConfig(ConnectionPoolConfig{
		Endpoint:      endpoint,
		Port:          port,
		Region:        getEnv("AWS_REGION", "us-west-2"),
		EnableIAMAuth: true,
		MaxSize:       maxSize,
		Timeout:       timeout,
	})
}

// NewConnectionPoolWithConfig creates a new connection pool with full configuration.
func NewConnectionPoolWithConfig(cfg ConnectionPoolConfig) (*ConnectionPool, error) {
	if cfg.MaxSize <= 0 {
		return nil, fmt.Errorf("maxSize must be positive, got: %d", cfg.MaxSize)
	}

	// Load AWS config once if IAM auth is enabled (shared across all connections)
	var sharedAWSConfig *aws.Config
	if cfg.EnableIAMAuth {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(cfg.Region))
		if err != nil {
			return nil, fmt.Errorf("failed to load AWS config: %w", err)
		}
		sharedAWSConfig = &awsCfg
	}

	pool := &ConnectionPool{
		connections: make(chan Connection, cfg.MaxSize),
		maxSize:     cfg.MaxSize,
		timeout:     cfg.Timeout,
		factory: func() (Connection, error) {
			return NewGremlinConnectionWithAWSConfig(cfg.Endpoint, cfg.Port, cfg.Region, cfg.EnableIAMAuth, sharedAWSConfig)
		},
	}

	// Pre-populate pool with initial connections
	// Only pre-populate 1-2 connections to avoid startup delays
	initialConns := 2
	if cfg.MaxSize < 2 {
		initialConns = 1
	}
	for i := 0; i < initialConns; i++ {
		conn, err := pool.factory()
		if err != nil {
			// Log error but continue - pool can grow on demand
			continue
		}
		pool.connections <- conn
	}

	return pool, nil
}

// Get retrieves a connection from the pool or creates a new one.
func (p *ConnectionPool) Get(ctx context.Context) (Connection, error) {
	p.mutex.Lock()
	if p.closed {
		p.mutex.Unlock()
		return nil, ErrConnectionClosed
	}
	p.mutex.Unlock()

	// Try to get from pool with timeout
	select {
	case conn := <-p.connections:
		// Check if connection is healthy
		if conn.IsHealthy(ctx) {
			return conn, nil
		}
		// Connection unhealthy, close it and create new one
		conn.Close()
		return p.factory()
	case <-time.After(p.timeout):
		// Pool empty and timeout reached, create new connection
		return p.factory()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Put returns a connection to the pool.
func (p *ConnectionPool) Put(conn Connection) {
	p.mutex.Lock()
	if p.closed {
		p.mutex.Unlock()
		conn.Close()
		return
	}
	p.mutex.Unlock()

	select {
	case p.connections <- conn:
		// Connection returned to pool
	default:
		// Pool full, close connection
		conn.Close()
	}
}

// Close closes all connections in the pool.
func (p *ConnectionPool) Close() error {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	if p.closed {
		return nil
	}

	p.closed = true
	close(p.connections)

	// Close all connections in pool
	for conn := range p.connections {
		conn.Close()
	}

	return nil
}

// Size returns the current number of connections in the pool.
func (p *ConnectionPool) Size() int {
	return len(p.connections)
}

// mockConnection is a placeholder for actual Gremlin connection.
type mockConnection struct {
	endpoint string
	port     int
	closed   bool
}

func newMockConnection(endpoint string, port int) *mockConnection {
	return &mockConnection{
		endpoint: endpoint,
		port:     port,
		closed:   false,
	}
}

func (m *mockConnection) Execute(ctx context.Context, query string) (interface{}, error) {
	if m.closed {
		return nil, ErrConnectionClosed
	}
	// TODO: Implement actual Gremlin query execution
	return nil, nil
}

func (m *mockConnection) Close() error {
	m.closed = true
	return nil
}

func (m *mockConnection) IsHealthy(ctx context.Context) bool {
	return !m.closed
}
