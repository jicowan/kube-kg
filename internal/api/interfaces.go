package api

import (
	"context"

	"kube-kg/internal/kubeview"
)

// KubeviewClient is the interface for the Kubeview client.
type KubeviewClient interface {
	ListNamespaces(ctx context.Context) (*kubeview.NamespaceListResult, error)
}

// GraphClient is the interface for the graph database client.
type GraphClient interface {
	Ping(ctx context.Context) error
}

// Processor is the interface for the processor.
type Processor interface {
	InitialSync(ctx context.Context) error
}
