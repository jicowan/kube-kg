package neptune

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
)

// GremlinConnection implements the Connection interface using Neptune's HTTP API.
type GremlinConnection struct {
	endpoint      string
	port          int
	region        string
	enableIAMAuth bool
	httpClient    *http.Client
	awsConfig     *aws.Config
	closed        bool
	mutex         sync.RWMutex
}

// GremlinRequest represents a Gremlin query request body.
type GremlinRequest struct {
	Gremlin string `json:"gremlin"`
}

// GremlinResponse represents a Neptune Gremlin HTTP API response.
type GremlinResponse struct {
	RequestID string `json:"requestId"`
	Status    struct {
		Message    string `json:"message"`
		Code       int    `json:"code"`
		Attributes struct {
			Code int `json:"code"`
		} `json:"attributes"`
	} `json:"status"`
	Result struct {
		Data json.RawMessage `json:"data"`
		Meta interface{}     `json:"meta"`
	} `json:"result"`
}

// NewGremlinConnection creates a new real Gremlin connection to Neptune.
func NewGremlinConnection(endpoint string, port int, region string, enableIAMAuth bool) (*GremlinConnection, error) {
	conn := &GremlinConnection{
		endpoint:      endpoint,
		port:          port,
		region:        region,
		enableIAMAuth: enableIAMAuth,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		closed: false,
	}

	// Load AWS config once during connection creation if IAM auth is enabled
	if enableIAMAuth {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
		if err != nil {
			return nil, fmt.Errorf("failed to load AWS config: %w", err)
		}
		conn.awsConfig = &cfg
	}

	return conn, nil
}

// NewGremlinConnectionWithAWSConfig creates a new Gremlin connection with a pre-loaded AWS config.
// This is more efficient when creating multiple connections as it avoids loading AWS config repeatedly.
func NewGremlinConnectionWithAWSConfig(endpoint string, port int, region string, enableIAMAuth bool, awsConfig *aws.Config) (*GremlinConnection, error) {
	conn := &GremlinConnection{
		endpoint:      endpoint,
		port:          port,
		region:        region,
		enableIAMAuth: enableIAMAuth,
		awsConfig:     awsConfig,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		closed: false,
	}

	return conn, nil
}

// Execute executes a Gremlin query via Neptune's HTTP API.
func (c *GremlinConnection) Execute(ctx context.Context, query string) (interface{}, error) {
	c.mutex.RLock()
	if c.closed {
		c.mutex.RUnlock()
		return nil, ErrConnectionClosed
	}
	c.mutex.RUnlock()

	// Build request body
	reqBody := GremlinRequest{Gremlin: query}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Create HTTP request
	url := fmt.Sprintf("https://%s:%d/gremlin", c.endpoint, c.port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	// Sign request with SigV4 if IAM auth is enabled
	if c.enableIAMAuth {
		if err := c.signRequest(ctx, req, bodyBytes); err != nil {
			return nil, fmt.Errorf("failed to sign request: %w", err)
		}
	}

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Check HTTP status
	if resp.StatusCode != http.StatusOK {
		return nil, c.handleHTTPError(resp.StatusCode, respBody)
	}

	// Parse response
	var gremlinResp GremlinResponse
	if err := json.Unmarshal(respBody, &gremlinResp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Check Gremlin status
	if gremlinResp.Status.Code != 200 {
		return nil, fmt.Errorf("gremlin error (code %d): %s",
			gremlinResp.Status.Code, gremlinResp.Status.Message)
	}

	return gremlinResp.Result.Data, nil
}

// signRequest signs an HTTP request using AWS SigV4.
func (c *GremlinConnection) signRequest(ctx context.Context, req *http.Request, body []byte) error {
	if c.awsConfig == nil {
		return fmt.Errorf("AWS config not initialized")
	}

	// Get credentials from cached config
	creds, err := c.awsConfig.Credentials.Retrieve(ctx)
	if err != nil {
		return fmt.Errorf("failed to retrieve credentials: %w", err)
	}

	// Calculate payload hash
	hash := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(hash[:])

	// Create signer and sign request
	signer := v4.NewSigner()
	err = signer.SignHTTP(ctx, creds, req, payloadHash, "neptune-db", c.region, time.Now())
	if err != nil {
		return fmt.Errorf("failed to sign request: %w", err)
	}

	return nil
}

// handleHTTPError converts HTTP error responses into appropriate errors.
func (c *GremlinConnection) handleHTTPError(statusCode int, body []byte) error {
	switch statusCode {
	case http.StatusForbidden:
		return fmt.Errorf("%w: HTTP 403 - IAM authentication failed or insufficient permissions: %s",
			ErrAuthenticationFailed, string(body))
	case http.StatusBadRequest:
		return fmt.Errorf("%w: HTTP 400 - Invalid query: %s",
			ErrInvalidQuery, string(body))
	case http.StatusTooManyRequests:
		return fmt.Errorf("%w: HTTP 429 - Rate limited: %s",
			ErrThrottling, string(body))
	case http.StatusServiceUnavailable:
		return fmt.Errorf("%w: HTTP 503 - Service unavailable: %s",
			ErrConnectionFailed, string(body))
	default:
		return fmt.Errorf("HTTP %d: %s", statusCode, string(body))
	}
}

// Close closes the connection.
func (c *GremlinConnection) Close() error {
	c.mutex.Lock()
	defer c.mutex.Unlock()

	c.closed = true
	return nil
}

// IsHealthy checks if the connection is healthy by executing a simple query.
func (c *GremlinConnection) IsHealthy(ctx context.Context) bool {
	c.mutex.RLock()
	if c.closed {
		c.mutex.RUnlock()
		return false
	}
	c.mutex.RUnlock()

	// Execute a simple health check query
	_, err := c.Execute(ctx, "g.V().limit(1)")
	return err == nil
}

// Ensure GremlinConnection implements Connection interface
var _ Connection = (*GremlinConnection)(nil)
