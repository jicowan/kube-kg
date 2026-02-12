package neptune

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		envVars map[string]string
		want    *Config
		wantErr bool
	}{
		{
			name: "valid configuration with all values",
			envVars: map[string]string{
				"NEPTUNE_ENDPOINT":   "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				"NEPTUNE_PORT":       "8182",
				"AWS_REGION":         "us-west-2",
				"ENABLE_IAM_AUTH":    "true",
				"MAX_CONNECTIONS":    "50",
				"CONNECTION_TIMEOUT": "30s",
				"QUERY_TIMEOUT":      "30s",
				"RETRY_ATTEMPTS":     "3",
				"RETRY_BACKOFF":      "1s",
			},
			want: &Config{
				Endpoint:          "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:              8182,
				Region:            "us-west-2",
				EnableIAMAuth:     true,
				MaxConnections:    50,
				ConnectionTimeout: 30 * time.Second,
				QueryTimeout:      30 * time.Second,
				RetryAttempts:     3,
				RetryBackoff:      1 * time.Second,
			},
			wantErr: false,
		},
		{
			name: "valid configuration with defaults",
			envVars: map[string]string{
				"NEPTUNE_ENDPOINT": "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
			},
			want: &Config{
				Endpoint:          "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:              8182,
				Region:            "us-west-2",
				EnableIAMAuth:     true,
				MaxConnections:    50,
				ConnectionTimeout: 30 * time.Second,
				QueryTimeout:      30 * time.Second,
				RetryAttempts:     3,
				RetryBackoff:      1 * time.Second,
			},
			wantErr: false,
		},
		{
			name:    "missing endpoint",
			envVars: map[string]string{},
			want:    nil,
			wantErr: true,
		},
		{
			name: "invalid port",
			envVars: map[string]string{
				"NEPTUNE_ENDPOINT": "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				"NEPTUNE_PORT":     "99999",
			},
			want:    nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Clear environment
			os.Clearenv()

			// Set environment variables
			for k, v := range tt.envVars {
				os.Setenv(k, v)
			}

			// Load config
			got, err := LoadConfig()

			if tt.wantErr {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want.Endpoint, got.Endpoint)
			assert.Equal(t, tt.want.Port, got.Port)
			assert.Equal(t, tt.want.Region, got.Region)
			assert.Equal(t, tt.want.EnableIAMAuth, got.EnableIAMAuth)
			assert.Equal(t, tt.want.MaxConnections, got.MaxConnections)
			assert.Equal(t, tt.want.ConnectionTimeout, got.ConnectionTimeout)
			assert.Equal(t, tt.want.QueryTimeout, got.QueryTimeout)
			assert.Equal(t, tt.want.RetryAttempts, got.RetryAttempts)
			assert.Equal(t, tt.want.RetryBackoff, got.RetryBackoff)
		})
	}
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		config  *Config
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid config",
			config: &Config{
				Endpoint:       "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:           8182,
				MaxConnections: 50,
				RetryAttempts:  3,
			},
			wantErr: false,
		},
		{
			name: "missing endpoint",
			config: &Config{
				Port:           8182,
				MaxConnections: 50,
			},
			wantErr: true,
			errMsg:  "NEPTUNE_ENDPOINT is required",
		},
		{
			name: "invalid port - too low",
			config: &Config{
				Endpoint:       "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:           0,
				MaxConnections: 50,
			},
			wantErr: true,
			errMsg:  "invalid NEPTUNE_PORT",
		},
		{
			name: "invalid port - too high",
			config: &Config{
				Endpoint:       "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:           99999,
				MaxConnections: 50,
			},
			wantErr: true,
			errMsg:  "invalid NEPTUNE_PORT",
		},
		{
			name: "invalid max connections",
			config: &Config{
				Endpoint:       "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:           8182,
				MaxConnections: 0,
			},
			wantErr: true,
			errMsg:  "MAX_CONNECTIONS must be positive",
		},
		{
			name: "invalid retry attempts",
			config: &Config{
				Endpoint:       "db-neptune-1.cluster-xyz.us-west-2.neptune.amazonaws.com",
				Port:           8182,
				MaxConnections: 50,
				RetryAttempts:  -1,
			},
			wantErr: true,
			errMsg:  "RETRY_ATTEMPTS must be non-negative",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()

			if tt.wantErr {
				assert.Error(t, err)
				if tt.errMsg != "" {
					assert.Contains(t, err.Error(), tt.errMsg)
				}
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestGetEnvHelpers(t *testing.T) {
	t.Run("getEnv", func(t *testing.T) {
		os.Clearenv()
		assert.Equal(t, "default", getEnv("TEST_VAR", "default"))

		os.Setenv("TEST_VAR", "value")
		assert.Equal(t, "value", getEnv("TEST_VAR", "default"))
	})

	t.Run("getEnvInt", func(t *testing.T) {
		os.Clearenv()
		assert.Equal(t, 42, getEnvInt("TEST_INT", 42))

		os.Setenv("TEST_INT", "100")
		assert.Equal(t, 100, getEnvInt("TEST_INT", 42))

		os.Setenv("TEST_INT", "invalid")
		assert.Equal(t, 42, getEnvInt("TEST_INT", 42))
	})

	t.Run("getEnvBool", func(t *testing.T) {
		os.Clearenv()
		assert.Equal(t, true, getEnvBool("TEST_BOOL", true))

		os.Setenv("TEST_BOOL", "false")
		assert.Equal(t, false, getEnvBool("TEST_BOOL", true))

		os.Setenv("TEST_BOOL", "invalid")
		assert.Equal(t, true, getEnvBool("TEST_BOOL", true))
	})

	t.Run("getEnvDuration", func(t *testing.T) {
		os.Clearenv()
		assert.Equal(t, 5*time.Second, getEnvDuration("TEST_DURATION", 5*time.Second))

		os.Setenv("TEST_DURATION", "10s")
		assert.Equal(t, 10*time.Second, getEnvDuration("TEST_DURATION", 5*time.Second))

		os.Setenv("TEST_DURATION", "invalid")
		assert.Equal(t, 5*time.Second, getEnvDuration("TEST_DURATION", 5*time.Second))
	})
}
