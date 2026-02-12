package neptune

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds Neptune client configuration.
type Config struct {
	// Connection settings
	Endpoint string
	Port     int
	Region   string

	// Authentication
	EnableIAMAuth bool

	// Connection pool settings
	MaxConnections    int
	ConnectionTimeout time.Duration
	QueryTimeout      time.Duration

	// Retry settings
	RetryAttempts int
	RetryBackoff  time.Duration

	// Batch operation settings
	BatchConfig *BatchConfig
}

// LoadConfig loads Neptune configuration from environment variables.
func LoadConfig() (*Config, error) {
	cfg := &Config{
		Endpoint:          getEnv("NEPTUNE_ENDPOINT", ""),
		Port:              getEnvInt("NEPTUNE_PORT", 8182),
		Region:            getEnv("AWS_REGION", "us-west-2"),
		EnableIAMAuth:     getEnvBool("ENABLE_IAM_AUTH", true),
		MaxConnections:    getEnvInt("MAX_CONNECTIONS", 50),
		ConnectionTimeout: getEnvDuration("CONNECTION_TIMEOUT", 30*time.Second),
		QueryTimeout:      getEnvDuration("QUERY_TIMEOUT", 30*time.Second),
		RetryAttempts:     getEnvInt("RETRY_ATTEMPTS", 3),
		RetryBackoff:      getEnvDuration("RETRY_BACKOFF", 1*time.Second),
		BatchConfig: &BatchConfig{
			MaxVerticesPerBatch: getEnvInt("BATCH_MAX_VERTICES", 40),
			MaxEdgesPerBatch:    getEnvInt("BATCH_MAX_EDGES", 50),
		},
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return cfg, nil
}

// Validate validates the configuration.
func (c *Config) Validate() error {
	if c.Endpoint == "" {
		return fmt.Errorf("NEPTUNE_ENDPOINT is required")
	}

	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid NEPTUNE_PORT: %d", c.Port)
	}

	if c.MaxConnections <= 0 {
		return fmt.Errorf("MAX_CONNECTIONS must be positive, got: %d", c.MaxConnections)
	}

	if c.RetryAttempts < 0 {
		return fmt.Errorf("RETRY_ATTEMPTS must be non-negative, got: %d", c.RetryAttempts)
	}

	// Validate batch config
	if c.BatchConfig != nil {
		if c.BatchConfig.MaxVerticesPerBatch <= 0 {
			return fmt.Errorf("BATCH_MAX_VERTICES must be positive, got: %d", c.BatchConfig.MaxVerticesPerBatch)
		}
		if c.BatchConfig.MaxEdgesPerBatch <= 0 {
			return fmt.Errorf("BATCH_MAX_EDGES must be positive, got: %d", c.BatchConfig.MaxEdgesPerBatch)
		}
	}

	return nil
}

// Helper functions for environment variable parsing

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvBool(key string, defaultValue bool) bool {
	if value := os.Getenv(key); value != "" {
		if boolValue, err := strconv.ParseBool(value); err == nil {
			return boolValue
		}
	}
	return defaultValue
}

func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}
