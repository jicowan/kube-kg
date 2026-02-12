package neptune

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewClient(t *testing.T) {
	t.Run("creates client with valid config", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			EnableIAMAuth:     false,
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			QueryTimeout:      30 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		assert.NotNil(t, client)
		assert.Equal(t, cfg, client.config)
		assert.NotNil(t, client.pool)

		client.Close(ctx)
	})

	t.Run("fails with nil config", func(t *testing.T) {
		ctx := context.Background()
		client, err := NewClient(ctx, nil)
		assert.Error(t, err)
		assert.Nil(t, client)
		assert.Contains(t, err.Error(), "config cannot be nil")
	})
}

func TestClient_Connect(t *testing.T) {
	t.Run("connect succeeds", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		err = client.Connect(ctx)
		assert.NoError(t, err)
	})
}

func TestClient_Close(t *testing.T) {
	t.Run("close succeeds", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)

		err = client.Close(ctx)
		assert.NoError(t, err)
	})

	t.Run("close is idempotent", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)

		err = client.Close(ctx)
		assert.NoError(t, err)

		err = client.Close(ctx)
		assert.NoError(t, err)
	})
}

func TestClient_Ping(t *testing.T) {
	t.Run("ping succeeds", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		err = client.Ping(ctx)
		assert.NoError(t, err)
	})
}

func TestClient_ExecuteWithRetry(t *testing.T) {
	t.Run("succeeds on first attempt", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      10 * time.Millisecond,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		attempts := 0
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			return nil
		})

		assert.NoError(t, err)
		assert.Equal(t, 1, attempts)
	})

	t.Run("retries transient errors", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      10 * time.Millisecond,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		attempts := 0
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			if attempts < 3 {
				return errors.New("connection refused")
			}
			return nil
		})

		assert.NoError(t, err)
		assert.Equal(t, 3, attempts)
	})

	t.Run("does not retry permanent errors", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      10 * time.Millisecond,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		attempts := 0
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			return errors.New("invalid query syntax")
		})

		assert.Error(t, err)
		assert.Equal(t, 1, attempts)
		assert.Contains(t, err.Error(), "invalid query")
	})

	t.Run("respects max retry attempts", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      10 * time.Millisecond,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		attempts := 0
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			return errors.New("connection refused")
		})

		assert.Error(t, err)
		assert.Equal(t, 4, attempts) // Initial + 3 retries
		assert.Contains(t, err.Error(), "maximum retry attempts exceeded")
	})

	t.Run("respects context cancellation", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     10,
			RetryBackoff:      100 * time.Millisecond,
		}

		ctx, cancel := context.WithCancel(context.Background())
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		// Cancel after first attempt
		attempts := 0
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			if attempts == 1 {
				cancel()
			}
			return errors.New("connection refused")
		})

		assert.Error(t, err)
		assert.ErrorIs(t, err, context.Canceled)
	})

	t.Run("exponential backoff for throttle errors", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     2,
			RetryBackoff:      10 * time.Millisecond,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		attempts := 0
		start := time.Now()
		err = client.executeWithRetry(ctx, func() error {
			attempts++
			if attempts < 3 {
				return errors.New("ThrottlingException: rate exceeded")
			}
			return nil
		})

		duration := time.Since(start)
		assert.NoError(t, err)
		assert.Equal(t, 3, attempts)
		// Should have exponential backoff: 10ms + 20ms = 30ms minimum
		assert.Greater(t, duration, 30*time.Millisecond)
	})
}

func TestClient_GetConnectionPoolSize(t *testing.T) {
	t.Run("returns pool size", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		size := client.GetConnectionPoolSize()
		assert.GreaterOrEqual(t, size, 0)
		assert.LessOrEqual(t, size, 10)
	})

	t.Run("returns 0 for nil pool", func(t *testing.T) {
		client := &Client{pool: nil}
		size := client.GetConnectionPoolSize()
		assert.Equal(t, 0, size)
	})
}

func TestClient_GetConfig(t *testing.T) {
	t.Run("returns config", func(t *testing.T) {
		cfg := &Config{
			Endpoint:          "localhost",
			Port:              8182,
			Region:            "us-west-2",
			MaxConnections:    10,
			ConnectionTimeout: 5 * time.Second,
			RetryAttempts:     3,
			RetryBackoff:      1 * time.Second,
		}

		ctx := context.Background()
		client, err := NewClient(ctx, cfg)
		require.NoError(t, err)
		defer client.Close(ctx)

		returnedCfg := client.GetConfig()
		assert.Equal(t, cfg, returnedCfg)
	})
}
