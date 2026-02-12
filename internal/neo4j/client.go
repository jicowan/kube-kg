package neo4j

import (
	"context"
	"fmt"
	"kube-kg/internal/config"
	"strings"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
)

// Client wraps the Neo4j driver.
type Client struct {
	driver neo4j.DriverWithContext
}

// NewClient creates a new Neo4j client and connects to the database.
func NewClient(ctx context.Context, cfg *config.Config) (*Client, error) {
	var authToken neo4j.AuthToken
	if cfg.Neo4JAuth != "" {
		authParts := strings.Split(cfg.Neo4JAuth, "/")
		if len(authParts) != 2 {
			return nil, fmt.Errorf("invalid NEO4J_AUTH format. Expected username/password")
		}
		authToken = neo4j.BasicAuth(authParts[0], authParts[1], cfg.Neo4JAuth)
	}

	driver, err := neo4j.NewDriverWithContext(cfg.Neo4jURI, authToken)

	if err != nil {
		return nil, fmt.Errorf("failed to create Neo4j driver: %w", err)
	}

	if err := driver.VerifyConnectivity(ctx); err != nil {
		return nil, fmt.Errorf("failed to verify Neo4j connectivity: %w", err)
	}

	return &Client{driver: driver}, nil
}

func (c *Client) VerifyConnectivity(ctx context.Context) error {
	return c.driver.VerifyConnectivity(ctx)
}

// Close closes the Neo4j driver.
func (c *Client) Close(ctx context.Context) error {
	return c.driver.Close(ctx)
}

// Begin starts a new transaction.
// Deprecated: Use BeginTx instead for the GraphClient interface.
func (c *Client) Begin(ctx context.Context) (neo4j.ExplicitTransaction, error) {
	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	tx, err := session.BeginTransaction(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	return tx, nil
}

// DeleteNode deletes a node from the graph.
func (c *Client) DeleteNode(ctx context.Context, uid string) error {
	query := `
	MATCH (n {uid: $uid})
	DETACH DELETE n
	`

	params := map[string]interface{}{
		"uid": uid,
	}

	session := c.driver.NewSession(ctx, neo4j.SessionConfig{})
	_, err := session.Run(ctx, query, params)
	return err
}
