package neptune

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewConnectionPool(t *testing.T) {
	t.Run("creates pool with valid parameters", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 10, 5*time.Second)
		require.NoError(t, err)
		assert.NotNil(t, pool)
		assert.Equal(t, 10, pool.maxSize)
		assert.LessOrEqual(t, pool.Size(), 10)
		pool.Close()
	})

	t.Run("fails with invalid max size", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 0, 5*time.Second)
		assert.Error(t, err)
		assert.Nil(t, pool)
		assert.Contains(t, err.Error(), "maxSize must be positive")
	})

	t.Run("pre-populates pool", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 10, 5*time.Second)
		require.NoError(t, err)
		defer pool.Close()

		// Pool should have some connections pre-populated (maxSize/2)
		assert.Greater(t, pool.Size(), 0)
		assert.LessOrEqual(t, pool.Size(), 5)
	})
}

func TestConnectionPool_GetPut(t *testing.T) {
	t.Run("get and put connection", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 5, 1*time.Second)
		require.NoError(t, err)
		defer pool.Close()

		ctx := context.Background()
		conn, err := pool.Get(ctx)
		require.NoError(t, err)
		assert.NotNil(t, conn)

		// Put connection back
		pool.Put(conn)
	})

	t.Run("get returns healthy connection", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 5, 1*time.Second)
		require.NoError(t, err)
		defer pool.Close()

		ctx := context.Background()
		conn, err := pool.Get(ctx)
		require.NoError(t, err)
		assert.True(t, conn.IsHealthy(ctx))
	})

	t.Run("get creates new connection when pool empty", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 2, 100*time.Millisecond)
		require.NoError(t, err)
		defer pool.Close()

		ctx := context.Background()

		// Get all connections from pool
		conn1, err := pool.Get(ctx)
		require.NoError(t, err)
		conn2, err := pool.Get(ctx)
		require.NoError(t, err)

		// Pool should be empty, next Get should create new connection
		conn3, err := pool.Get(ctx)
		require.NoError(t, err)
		assert.NotNil(t, conn3)

		// Return connections
		pool.Put(conn1)
		pool.Put(conn2)
		pool.Put(conn3)
	})

	t.Run("get respects context cancellation", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 1, 5*time.Second)
		require.NoError(t, err)
		defer pool.Close()

		ctx, cancel := context.WithCancel(context.Background())

		// Get the only connection
		conn, err := pool.Get(ctx)
		require.NoError(t, err)

		// Cancel context
		cancel()

		// Try to get another connection with cancelled context
		_, err = pool.Get(ctx)
		assert.Error(t, err)
		assert.Equal(t, context.Canceled, err)

		pool.Put(conn)
	})

	t.Run("put to full pool closes connection", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 2, 1*time.Second)
		require.NoError(t, err)
		defer pool.Close()

		ctx := context.Background()

		// Fill pool
		conn1, _ := pool.Get(ctx)
		conn2, _ := pool.Get(ctx)
		pool.Put(conn1)
		pool.Put(conn2)

		// Pool is full (size 2), putting another connection should close it
		conn3, _ := pool.Get(ctx)
		initialSize := pool.Size()
		pool.Put(conn3)

		// Size should not increase beyond maxSize (2)
		assert.LessOrEqual(t, pool.Size(), 2)
		assert.LessOrEqual(t, pool.Size(), initialSize+1)
	})
}

func TestConnectionPool_Close(t *testing.T) {
	t.Run("closes all connections", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 5, 1*time.Second)
		require.NoError(t, err)

		ctx := context.Background()
		conn, _ := pool.Get(ctx)
		pool.Put(conn)

		err = pool.Close()
		assert.NoError(t, err)

		// Pool should be closed
		_, err = pool.Get(ctx)
		assert.Error(t, err)
		assert.Equal(t, ErrConnectionClosed, err)
	})

	t.Run("close is idempotent", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 5, 1*time.Second)
		require.NoError(t, err)

		err = pool.Close()
		assert.NoError(t, err)

		// Close again
		err = pool.Close()
		assert.NoError(t, err)
	})

	t.Run("put after close closes connection", func(t *testing.T) {
		pool, err := NewConnectionPool("localhost", 8182, 5, 1*time.Second)
		require.NoError(t, err)

		ctx := context.Background()
		conn, _ := pool.Get(ctx)

		pool.Close()

		// Putting connection after close should close it
		pool.Put(conn)
		assert.False(t, conn.IsHealthy(ctx))
	})
}

func TestMockConnection(t *testing.T) {
	t.Run("execute query", func(t *testing.T) {
		conn := newMockConnection("localhost", 8182)
		ctx := context.Background()

		result, err := conn.Execute(ctx, "g.V().limit(1)")
		assert.NoError(t, err)
		assert.Nil(t, result) // Mock returns nil
	})

	t.Run("execute on closed connection fails", func(t *testing.T) {
		conn := newMockConnection("localhost", 8182)
		ctx := context.Background()

		conn.Close()

		_, err := conn.Execute(ctx, "g.V().limit(1)")
		assert.Error(t, err)
		assert.Equal(t, ErrConnectionClosed, err)
	})

	t.Run("is healthy", func(t *testing.T) {
		conn := newMockConnection("localhost", 8182)
		ctx := context.Background()

		assert.True(t, conn.IsHealthy(ctx))

		conn.Close()
		assert.False(t, conn.IsHealthy(ctx))
	})

	t.Run("close is idempotent", func(t *testing.T) {
		conn := newMockConnection("localhost", 8182)

		err := conn.Close()
		assert.NoError(t, err)

		err = conn.Close()
		assert.NoError(t, err)
	})
}
