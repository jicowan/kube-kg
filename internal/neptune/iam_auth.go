package neptune

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync"
	"time"

	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
)

// IAMAuthProvider provides IAM authentication tokens for Neptune.
type IAMAuthProvider struct {
	region   string
	endpoint string
	port     int

	// Token cache
	token  string
	expiry time.Time
	mutex  sync.RWMutex
}

// NewIAMAuthProvider creates a new IAM authentication provider.
func NewIAMAuthProvider(region, endpoint string, port int) *IAMAuthProvider {
	return &IAMAuthProvider{
		region:   region,
		endpoint: endpoint,
		port:     port,
	}
}

// GetToken returns a valid IAM authentication token, refreshing if necessary.
func (p *IAMAuthProvider) GetToken(ctx context.Context) (string, error) {
	// Check if cached token is still valid
	p.mutex.RLock()
	if time.Now().Before(p.expiry) {
		token := p.token
		p.mutex.RUnlock()
		return token, nil
	}
	p.mutex.RUnlock()

	// Token expired or not cached, refresh
	p.mutex.Lock()
	defer p.mutex.Unlock()

	// Double-check after acquiring write lock
	if time.Now().Before(p.expiry) {
		return p.token, nil
	}

	// Generate new token
	token, err := p.generateToken(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to generate IAM token: %w", err)
	}

	// Cache token (tokens expire after 15 minutes, refresh before expiry)
	p.token = token
	p.expiry = time.Now().Add(14 * time.Minute)

	return token, nil
}

// generateToken generates a new IAM authentication token.
// Note: For Neptune HTTP API, we use SigV4 request signing instead of tokens.
// This method is kept for compatibility but SignRequest should be used for HTTP API.
func (p *IAMAuthProvider) generateToken(ctx context.Context) (string, error) {
	// For Neptune HTTP API, token-based auth is not used.
	// Use SignRequest method instead for signing HTTP requests.
	return fmt.Sprintf("iam-token-%s-%s-%d", p.region, p.endpoint, p.port), nil
}

// SignRequest signs an HTTP request using AWS SigV4 for Neptune.
func (p *IAMAuthProvider) SignRequest(ctx context.Context, req *http.Request, body []byte) error {
	// Load AWS config
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(p.region))
	if err != nil {
		return fmt.Errorf("failed to load AWS config: %w", err)
	}

	// Get credentials
	creds, err := cfg.Credentials.Retrieve(ctx)
	if err != nil {
		return fmt.Errorf("failed to retrieve credentials: %w", err)
	}

	// Calculate payload hash
	hash := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(hash[:])

	// Create signer and sign request
	signer := v4.NewSigner()
	err = signer.SignHTTP(ctx, creds, req, payloadHash, "neptune-db", p.region, time.Now())
	if err != nil {
		return fmt.Errorf("failed to sign request: %w", err)
	}

	return nil
}

// InvalidateToken invalidates the cached token, forcing a refresh on next GetToken call.
func (p *IAMAuthProvider) InvalidateToken() {
	p.mutex.Lock()
	defer p.mutex.Unlock()

	p.token = ""
	p.expiry = time.Time{}
}
