package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"kube-kg/internal/graph"
	"kube-kg/internal/kubeview"

	"go.opentelemetry.io/otel"
)

// Processor handles the synchronization of Kubernetes data to the graph database.
type Processor struct {
	kubeClient  *kubeview.Client
	graphClient graph.GraphClient
}

// NewProcessor creates a new Processor.
func NewProcessor(kubeClient *kubeview.Client, graphClient graph.GraphClient) *Processor {
	return &Processor{
		kubeClient:  kubeClient,
		graphClient: graphClient,
	}
}

// InitialSync performs an initial synchronization of the Kubernetes cluster state to the graph database.
func (p *Processor) InitialSync(ctx context.Context) error {
	ctx, span := otel.Tracer("kube-kg/internal/processor").Start(ctx, "InitialSync")
	defer span.End()

	namespaceResult, err := p.kubeClient.ListNamespaces(ctx)
	if err != nil {
		return fmt.Errorf("failed to list namespaces: %w", err)
	}

	for _, namespace := range namespaceResult.Namespaces {
		span.AddEvent(fmt.Sprintf("processing namespace: %s", namespace))
		rawResources, err := p.kubeClient.FetchNamespaceResources(ctx, namespace, "initial-sync")
		if err != nil {
			return fmt.Errorf("failed to fetch resources for namespace %s: %w", namespace, err)
		}

		var resources []kubeview.KubernetesResource
		for _, rawResourceArray := range rawResources {
			var resourceSlice []kubeview.KubernetesResource
			if err := json.Unmarshal(rawResourceArray, &resourceSlice); err != nil {
				return fmt.Errorf("failed to unmarshal resource slice: %w", err)
			}
			resources = append(resources, resourceSlice...)
		}

		// Convert resources to nodes and extract relationships
		nodes := make([]*graph.Node, 0, len(resources))
		var allRelationships []graph.Relationship

		for _, resource := range resources {
			span.AddEvent(fmt.Sprintf("processing resource: %s", resource.Metadata.Name))
			node := graph.KubernetesResourceToNode(resource)
			nodes = append(nodes, &node)

			relationships := graph.ExtractRelationships(resource, resources)
			allRelationships = append(allRelationships, relationships...)
		}

		// Use batch operations to handle Neptune's transaction size limits
		// This automatically splits operations into batches of 40 vertices and 50 edges
		if err := p.graphClient.BatchMergeNodesAndRelationships(ctx, nodes, allRelationships); err != nil {
			return fmt.Errorf("failed to batch merge nodes and relationships for namespace %s: %w", namespace, err)
		}

		slog.Info("completed namespace sync", "namespace", namespace, "nodes", len(nodes), "relationships", len(allRelationships))
	}

	return nil
}

// StartEventProcessor starts a goroutine to process events from the KubeView SSE stream.
func StartEventProcessor(ctx context.Context, eventChan <-chan kubeview.Event, graphClient graph.GraphClient) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				slog.Info("stopping event processor")
				return
			case event := <-eventChan:
				processEvent(ctx, event, graphClient)
			}
		}
	}()
}

func processEvent(ctx context.Context, event kubeview.Event, graphClient graph.GraphClient) {
	ctx, span := otel.Tracer("kube-kg/internal/processor").Start(ctx, "processEvent")
	defer span.End()

	switch event.Type {
	case "add", "update":
		handleAddOrUpdate(ctx, event, graphClient)
	case "delete":
		handleDelete(ctx, event, graphClient)
	default:
		slog.Warn("unknown event type", "type", event.Type)
	}
}

func handleAddOrUpdate(ctx context.Context, event kubeview.Event, graphClient graph.GraphClient) {
	node := graph.KubernetesResourceToNode(event.Object)
	relationships := graph.ExtractRelationships(event.Object, nil) // In a real-time scenario, we might need to fetch related resources

	tx, err := graphClient.BeginTx(ctx)
	if err != nil {
		slog.Error("failed to begin transaction", "err", err)
		return
	}
	defer func() {
		if err := tx.Close(ctx); err != nil {
			slog.Error("failed to close transaction", "err", err)
		}
	}()

	if err := tx.MergeNode(ctx, &node); err != nil {
		slog.Error("failed to merge node", "err", err)
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
			slog.Error("failed to rollback transaction", "err", rollbackErr)
		}
		return
	}

	for _, rel := range relationships {
		if err := tx.MergeRelationship(ctx, rel); err != nil {
			slog.Error("failed to merge relationship", "err", err)
			if rollbackErr := tx.Rollback(ctx); rollbackErr != nil {
				slog.Error("failed to rollback transaction", "err", rollbackErr)
			}
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		slog.Error("failed to commit transaction", "err", err)
	}
}

func handleDelete(ctx context.Context, event kubeview.Event, graphClient graph.GraphClient) {
	if err := graphClient.DeleteNode(ctx, event.Object.Metadata.UID); err != nil {
		slog.Error("failed to delete node", "err", err)
	}
}
