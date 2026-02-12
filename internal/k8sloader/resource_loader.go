package k8sloader

import (
        "context"
        "fmt"

        "kube-kg/internal/graph"
        "kube-kg/internal/kubeview"

        "go.opentelemetry.io/otel/attribute"
        "go.opentelemetry.io/otel/trace"
        metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
        "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
        "k8s.io/apimachinery/pkg/runtime/schema"
        "k8s.io/client-go/dynamic"
)

// resourceLoader implements the ResourceLoader interface.
type resourceLoader struct {
        dynamicClient dynamic.Interface
        discovery     ResourceDiscovery
        configMgr     ConfigManager
        graphClient   graph.GraphClient
        enricher      *DescriptionEnricher
        tracer        trace.Tracer
}

// NewResourceLoader creates a new ResourceLoader instance.
// The enricher parameter is optional and can be nil if field description enrichment is not needed.
func NewResourceLoader(
        dynamicClient dynamic.Interface,
        discovery ResourceDiscovery,
        configMgr ConfigManager,
        graphClient graph.GraphClient,
        enricher *DescriptionEnricher,
        tracer trace.Tracer,
) (ResourceLoader, error) {
        if dynamicClient == nil {
                return nil, ErrNilDynamicClient
        }
        if discovery == nil {
                return nil, ErrNilDiscovery
        }
        if configMgr == nil {
                return nil, ErrNilConfigManager
        }
        if graphClient == nil {
                return nil, ErrNilGraphClient
        }
        if tracer == nil {
                return nil, ErrNilTracer
        }

        return &resourceLoader{
                dynamicClient: dynamicClient,
                discovery:     discovery,
                configMgr:     configMgr,
                graphClient:   graphClient,
                enricher:      enricher,
                tracer:        tracer,
        }, nil
}

// InitialSync performs initial synchronization of all configured resources.
// It iterates through all configured resource types, resolves them to GVR,
// and syncs them based on their scope (namespaced vs cluster-scoped).
//
// The method is resilient to individual resource failures - if one resource type
// fails to sync, the error is logged and the sync continues with remaining resources.
//
// Returns an error only if critical failures occur (e.g., configuration unavailable).
func (l *resourceLoader) InitialSync(ctx context.Context) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.InitialSync")
        defer span.End()

        // Get resource configuration
        config, err := l.configMgr.GetResourceConfig()
        if err != nil {
                span.RecordError(err)
                return fmt.Errorf("failed to get resource configuration: %w", err)
        }

        span.SetAttributes(
                attribute.Int("resource_types_configured", len(config.Resources)),
        )

        // Track sync metrics
        var (
                totalSynced int
                totalErrors int
        )

        // Iterate through configured resource types
        for _, spec := range config.Resources {
                // Check if we should sync this resource
                if !l.shouldSyncResource(spec) {
                        span.AddEvent("skipping unconfigured resource", trace.WithAttributes(
                                attribute.String("resource", spec.String()),
                        ))
                        continue
                }

                // Resolve ResourceSpec to GVR
                gvr, err := l.discovery.ResolveGVR(spec)
                if err != nil {
                        // Log warning and continue with next resource
                        span.AddEvent("failed to resolve GVR", trace.WithAttributes(
                                attribute.String("resource", spec.String()),
                                attribute.String("error", err.Error()),
                        ))
                        totalErrors++
                        continue
                }

                span.AddEvent("syncing resource", trace.WithAttributes(
                        attribute.String("resource", spec.String()),
                        attribute.String("gvr", gvr.String()),
                ))

                // Determine if resource is namespaced
                isNamespaced := l.discovery.IsNamespaced(gvr)

                // Sync based on scope
                var syncErr error
                if isNamespaced {
                        syncErr = l.syncNamespacedResource(ctx, gvr)
                } else {
                        syncErr = l.syncClusterResource(ctx, gvr)
                }

                if syncErr != nil {
                        // Log error but continue with remaining resources
                        span.AddEvent("failed to sync resource", trace.WithAttributes(
                                attribute.String("resource", spec.String()),
                                attribute.String("gvr", gvr.String()),
                                attribute.Bool("namespaced", isNamespaced),
                                attribute.String("error", syncErr.Error()),
                        ))
                        totalErrors++
                } else {
                        totalSynced++
                        span.AddEvent("successfully synced resource", trace.WithAttributes(
                                attribute.String("resource", spec.String()),
                                attribute.String("gvr", gvr.String()),
                        ))
                }
        }

        // Set final metrics
        span.SetAttributes(
                attribute.Int("resources_synced", totalSynced),
                attribute.Int("resources_failed", totalErrors),
        )

        // Return success even if some resources failed
        // This allows the system to continue operating with partial data
        return nil
}

// LoadResource loads a specific resource and returns it as KubernetesResource.
func (l *resourceLoader) LoadResource(ctx context.Context, gvr schema.GroupVersionResource, namespace, name string) (*kubeview.KubernetesResource, error) {
        // TODO: Implement in Task 7.3
        return nil, nil
}

// ListResources lists all resources of a given type.
func (l *resourceLoader) ListResources(ctx context.Context, gvr schema.GroupVersionResource, namespace string) ([]kubeview.KubernetesResource, error) {
        // TODO: Implement in Task 7.3
        return nil, nil
}

// syncClusterResource synchronizes all cluster-scoped resources of a given type.
// It uses pagination to handle large resource lists efficiently and converts each
// resource to KubernetesResource format for graph processing.
// Resources are batched in groups of 40 vertices to respect Neptune transaction size limits.
//
// Error handling:
//   - API server connection errors: Retried with exponential backoff
//   - Resource conversion errors: Logged and skipped, sync continues
//   - Context cancellation: Respected and propagated
//
// Requirements: 3.3, 3.4, 9.5, 10.1, 10.2, 10.5
func (l *resourceLoader) syncClusterResource(ctx context.Context, gvr schema.GroupVersionResource) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.syncClusterResource")
        defer span.End()

        // Add span attributes for resource type
        span.SetAttributes(
                attribute.String("resource.group", gvr.Group),
                attribute.String("resource.version", gvr.Version),
                attribute.String("resource.kind", gvr.Resource),
                attribute.String("resource.scope", "cluster"),
        )

        var continueToken string
        resourceCount := 0
        errorCount := 0

        // Collect resources for batching
        var nodes []*graph.Node
        var relationships []graph.Relationship

        // Paginate through all resources with page size 500
        for {
                // Check for context cancellation
                select {
                case <-ctx.Done():
                        span.RecordError(ctx.Err())
                        return fmt.Errorf("sync cancelled for %s: %w", gvr.Resource, ctx.Err())
                default:
                }

                listOptions := metav1.ListOptions{
                        Limit:    500,
                        Continue: continueToken,
                }

                // List cluster-scoped resources with retry logic for transient errors
                var list *unstructured.UnstructuredList
                err := RetryWithBackoffContext(ctx, DefaultRetryConfig(), func(ctx context.Context) error {
                        var listErr error
                        list, listErr = l.dynamicClient.Resource(gvr).List(ctx, listOptions)
                        return listErr
                })

                if err != nil {
                        // Log error with structured context
                        span.RecordError(err)
                        span.SetAttributes(
                                attribute.Int("resources.processed", resourceCount),
                                attribute.Int("errors.count", errorCount),
                                attribute.String("error.type", "list_failed"),
                        )
                        return NewResourceError(
                                gvr.Group,
                                gvr.Version,
                                gvr.Resource,
                                "",
                                "",
                                "failed to list cluster-scoped resources after retries",
                                err,
                        )
                }

                // Process each resource in the current page
                for i := range list.Items {
                        resource, err := ConvertToKubernetesResource(&list.Items[i])
                        if err != nil {
                                // Log conversion error with resource details but continue with remaining resources
                                errorCount++
                                span.RecordError(err)
                                span.SetAttributes(
                                        attribute.String("error.resource.name", list.Items[i].GetName()),
                                        attribute.String("error.resource.uid", string(list.Items[i].GetUID())),
                                        attribute.String("error.type", "conversion_failed"),
                                )
                                // Continue with next resource - don't let one bad resource stop the entire sync
                                continue
                        }

                        // Convert resource to graph node and extract relationships
                        node := graph.KubernetesResourceToNode(*resource)

                        // Enrich node with field descriptions if enricher is enabled (Task 16.1)
                        if l.enricher != nil && l.enricher.IsEnabled() {
                                resourceGVK := schema.FromAPIVersionAndKind(resource.APIVersion, resource.Kind)
                                if _, enrichErr := l.enricher.EnrichNode(&node, resourceGVK); enrichErr != nil {
                                        // Log enrichment error but continue - enrichment is optional
                                        span.AddEvent("enrichment failed", trace.WithAttributes(
                                                attribute.String("resource.uid", resource.Metadata.UID),
                                                attribute.String("error", enrichErr.Error()),
                                        ))
                                }
                        }

                        rels := graph.ExtractRelationships(*resource, []kubeview.KubernetesResource{})

                        // Add to batch collections
                        nodes = append(nodes, &node)
                        relationships = append(relationships, rels...)

                        resourceCount++

                        // Batch insert when we reach 40 vertices (Neptune recommendation)
                        // ~200 records per transaction / 5 properties per vertex = 40 vertices
                        if len(nodes) >= 40 {
                                if err := l.batchInsertToGraph(ctx, nodes, relationships); err != nil {
                                        // Log error but continue with remaining resources
                                        errorCount++
                                        span.RecordError(err)
                                        span.SetAttributes(
                                                attribute.String("error.type", "batch_insert_failed"),
                                                attribute.Int("batch.nodes", len(nodes)),
                                                attribute.Int("batch.relationships", len(relationships)),
                                        )
                                        // Continue with next batch - don't let one batch failure stop the entire sync
                                }

                                // Clear batch collections
                                nodes = nil
                                relationships = nil
                        }
                }

                // Check if there are more pages
                continueToken = list.GetContinue()
                if continueToken == "" {
                        break
                }
        }

        // Insert any remaining resources in the final batch
        if len(nodes) > 0 {
                if err := l.batchInsertToGraph(ctx, nodes, relationships); err != nil {
                        errorCount++
                        span.RecordError(err)
                        span.SetAttributes(
                                attribute.String("error.type", "final_batch_insert_failed"),
                                attribute.Int("batch.nodes", len(nodes)),
                                attribute.Int("batch.relationships", len(relationships)),
                        )
                }
        }

        // Add final span attributes with sync summary
        span.SetAttributes(
                attribute.Int("resources.total", resourceCount),
                attribute.Int("errors.total", errorCount),
                attribute.Bool("sync.completed", true),
        )

        return nil
}

// syncNamespacedResource synchronizes all namespaced resources of a given type across all namespaces.
// It processes namespaces concurrently with a limit of 5 concurrent goroutines using a semaphore pattern.
// For each namespace, it lists resources using pagination (page size 500) and converts them to KubernetesResource format.
//
// Error handling:
//   - Namespace listing errors: Fail fast (cannot continue without namespace list)
//   - Individual namespace sync errors: Logged and continue with other namespaces
//   - Context cancellation: Respected and propagated
//
// Requirements: 3.2, 3.4, 9.5, 10.4
func (l *resourceLoader) syncNamespacedResource(ctx context.Context, gvr schema.GroupVersionResource) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.syncNamespacedResource")
        defer span.End()

        // Add span attributes for resource type
        span.SetAttributes(
                attribute.String("resource.group", gvr.Group),
                attribute.String("resource.version", gvr.Version),
                attribute.String("resource.kind", gvr.Resource),
                attribute.String("resource.scope", "namespaced"),
        )

        // Get list of all namespaces with retry logic
        var namespaces []string
        err := RetryWithBackoffContext(ctx, DefaultRetryConfig(), func(ctx context.Context) error {
                var listErr error
                namespaces, listErr = l.listNamespaces(ctx)
                return listErr
        })

        if err != nil {
                // Namespace listing is critical - fail fast if we can't get the list
                span.RecordError(err)
                span.SetAttributes(
                        attribute.String("error.type", "namespace_list_failed"),
                )
                return NewResourceError(
                        gvr.Group,
                        gvr.Version,
                        gvr.Resource,
                        "",
                        "",
                        "failed to list namespaces after retries",
                        err,
                )
        }

        span.SetAttributes(
                attribute.Int("namespaces.total", len(namespaces)),
        )

        // Process namespaces concurrently with a limit of 5
        sem := make(chan struct{}, 5)
        errChan := make(chan error, len(namespaces))
        successCount := 0
        failureCount := 0

        for _, ns := range namespaces {
                // Check for context cancellation before starting new goroutine
                select {
                case <-ctx.Done():
                        span.RecordError(ctx.Err())
                        return fmt.Errorf("sync cancelled for %s: %w", gvr.Resource, ctx.Err())
                default:
                }

                sem <- struct{}{} // Acquire semaphore
                go func(namespace string) {
                        defer func() { <-sem }() // Release semaphore

                        // Sync resources in this namespace
                        err := l.syncResourceInNamespace(ctx, gvr, namespace)
                        if err != nil {
                                // Log error with namespace context but continue with remaining namespaces
                                span.RecordError(err)
                                span.SetAttributes(
                                        attribute.String("error.namespace", namespace),
                                        attribute.String("error.type", "namespace_sync_failed"),
                                )
                        }
                        errChan <- err
                }(ns)
        }

        // Collect errors from all goroutines
        var errs []error
        for range namespaces {
                if err := <-errChan; err != nil {
                        errs = append(errs, err)
                        failureCount++
                } else {
                        successCount++
                }
        }

        // Add final span attributes with sync summary
        span.SetAttributes(
                attribute.Int("namespaces.success", successCount),
                attribute.Int("namespaces.failed", failureCount),
                attribute.Bool("sync.completed", true),
        )

        // If there were errors, return a summary error but don't fail the entire sync
        // This allows partial success - some namespaces synced successfully
        if len(errs) > 0 {
                return NewResourceError(
                        gvr.Group,
                        gvr.Version,
                        gvr.Resource,
                        "",
                        "",
                        fmt.Sprintf("failed to sync resources in %d/%d namespaces", len(errs), len(namespaces)),
                        errs[0], // Include first error as cause
                )
        }

        return nil
}

// syncResourceInNamespace synchronizes all resources of a given type in a specific namespace.
// It uses pagination to handle large resource lists efficiently.
// Resources are batched in groups of 40 vertices to respect Neptune transaction size limits.
//
// Error handling:
//   - API server connection errors: Retried with exponential backoff
//   - Resource conversion errors: Logged and skipped, sync continues
//   - Context cancellation: Respected and propagated
//
// Requirements: 3.2, 3.4, 9.5, 10.1, 10.2, 10.5
func (l *resourceLoader) syncResourceInNamespace(ctx context.Context, gvr schema.GroupVersionResource, namespace string) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.syncResourceInNamespace")
        defer span.End()

        // Add span attributes for resource type and namespace
        span.SetAttributes(
                attribute.String("resource.group", gvr.Group),
                attribute.String("resource.version", gvr.Version),
                attribute.String("resource.kind", gvr.Resource),
                attribute.String("resource.namespace", namespace),
        )

        var continueToken string
        resourceCount := 0
        errorCount := 0

        // Collect resources for batching
        var nodes []*graph.Node
        var relationships []graph.Relationship

        // Paginate through all resources with page size 500
        for {
                // Check for context cancellation
                select {
                case <-ctx.Done():
                        span.RecordError(ctx.Err())
                        return fmt.Errorf("sync cancelled for %s in namespace %s: %w", gvr.Resource, namespace, ctx.Err())
                default:
                }

                listOptions := metav1.ListOptions{
                        Limit:    500,
                        Continue: continueToken,
                }

                // List resources in the namespace with retry logic for transient errors
                var list *unstructured.UnstructuredList
                err := RetryWithBackoffContext(ctx, DefaultRetryConfig(), func(ctx context.Context) error {
                        var listErr error
                        list, listErr = l.dynamicClient.Resource(gvr).Namespace(namespace).List(ctx, listOptions)
                        return listErr
                })

                if err != nil {
                        // Log error with structured context
                        span.RecordError(err)
                        span.SetAttributes(
                                attribute.Int("resources.processed", resourceCount),
                                attribute.Int("errors.count", errorCount),
                                attribute.String("error.type", "list_failed"),
                        )
                        return NewResourceError(
                                gvr.Group,
                                gvr.Version,
                                gvr.Resource,
                                namespace,
                                "",
                                "failed to list namespaced resources after retries",
                                err,
                        )
                }

                // Process each resource in the current page
                for i := range list.Items {
                        resource, err := ConvertToKubernetesResource(&list.Items[i])
                        if err != nil {
                                // Log conversion error with resource details but continue with remaining resources
                                errorCount++
                                span.RecordError(err)
                                span.SetAttributes(
                                        attribute.String("error.resource.name", list.Items[i].GetName()),
                                        attribute.String("error.resource.uid", string(list.Items[i].GetUID())),
                                        attribute.String("error.type", "conversion_failed"),
                                )
                                // Continue with next resource - don't let one bad resource stop the entire sync
                                continue
                        }

                        // Convert resource to graph node and extract relationships
                        node := graph.KubernetesResourceToNode(*resource)

                        // Enrich node with field descriptions if enricher is enabled (Task 16.1)
                        if l.enricher != nil && l.enricher.IsEnabled() {
                                resourceGVK := schema.FromAPIVersionAndKind(resource.APIVersion, resource.Kind)
                                if _, enrichErr := l.enricher.EnrichNode(&node, resourceGVK); enrichErr != nil {
                                        // Log enrichment error but continue - enrichment is optional
                                        span.AddEvent("enrichment failed", trace.WithAttributes(
                                                attribute.String("resource.uid", resource.Metadata.UID),
                                                attribute.String("error", enrichErr.Error()),
                                        ))
                                }
                        }

                        rels := graph.ExtractRelationships(*resource, []kubeview.KubernetesResource{})

                        // Add to batch collections
                        nodes = append(nodes, &node)
                        relationships = append(relationships, rels...)

                        resourceCount++

                        // Batch insert when we reach 40 vertices (Neptune recommendation)
                        // ~200 records per transaction / 5 properties per vertex = 40 vertices
                        if len(nodes) >= 40 {
                                if err := l.batchInsertToGraph(ctx, nodes, relationships); err != nil {
                                        // Log error but continue with remaining resources
                                        errorCount++
                                        span.RecordError(err)
                                        span.SetAttributes(
                                                attribute.String("error.type", "batch_insert_failed"),
                                                attribute.Int("batch.nodes", len(nodes)),
                                                attribute.Int("batch.relationships", len(relationships)),
                                        )
                                        // Continue with next batch - don't let one batch failure stop the entire sync
                                }

                                // Clear batch collections
                                nodes = nil
                                relationships = nil
                        }
                }

                // Check if there are more pages
                continueToken = list.GetContinue()
                if continueToken == "" {
                        break
                }
        }

        // Insert any remaining resources in the final batch
        if len(nodes) > 0 {
                if err := l.batchInsertToGraph(ctx, nodes, relationships); err != nil {
                        errorCount++
                        span.RecordError(err)
                        span.SetAttributes(
                                attribute.String("error.type", "final_batch_insert_failed"),
                                attribute.Int("batch.nodes", len(nodes)),
                                attribute.Int("batch.relationships", len(relationships)),
                        )
                }
        }

        // Add final span attributes with sync summary
        span.SetAttributes(
                attribute.Int("resources.total", resourceCount),
                attribute.Int("errors.total", errorCount),
                attribute.Bool("sync.completed", true),
        )

        return nil
}

// listNamespaces returns a list of all namespace names in the cluster.
// This is a helper method used for iterating through namespaces when syncing namespaced resources.
func (l *resourceLoader) listNamespaces(ctx context.Context) ([]string, error) {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.listNamespaces")
        defer span.End()

        // Define the GVR for namespaces (core/v1 Namespace)
        namespaceGVR := schema.GroupVersionResource{
                Group:    "",
                Version:  "v1",
                Resource: "namespaces",
        }

        // List all namespaces using the dynamic client
        list, err := l.dynamicClient.Resource(namespaceGVR).List(ctx, metav1.ListOptions{})
        if err != nil {
                return nil, err
        }

        // Extract namespace names from the list
        namespaces := make([]string, 0, len(list.Items))
        for _, item := range list.Items {
                name := item.GetName()
                if name != "" {
                        namespaces = append(namespaces, name)
                }
        }

        // TODO: Add namespace filtering support (future enhancement)
        // This could filter namespaces based on labels, annotations, or a configured list

        return namespaces, nil
}

// shouldSyncResource checks if a resource should be synced based on the current configuration.
// It returns true if the ResourceSpec exists in the configured resources list, false otherwise.
// If an error occurs while getting the configuration, it logs the error and returns false.
//
// Requirements: 2.5
func (l *resourceLoader) shouldSyncResource(spec ResourceSpec) bool {
        _, span := l.tracer.Start(context.Background(), "resourceLoader.shouldSyncResource")
        defer span.End()

        // Get current configuration
        config, err := l.configMgr.GetResourceConfig()
        if err != nil {
                // Log error but don't fail - return false to skip this resource
                span.RecordError(err)
                return false
        }

        // Check if the ResourceSpec exists in the configured resources list
        for _, configuredResource := range config.Resources {
                if spec.Equals(configuredResource) {
                        return true
                }
        }

        return false
}

// processResource processes a single resource through the graph mapper and stores it in Neptune.
// It calls the existing graph processing functions to maintain backward compatibility:
// - graph.KubernetesResourceToNode() converts the resource to a graph node
// - graph.ExtractRelationships() extracts relationships from the resource
// - graphClient.MergeNode() and graphClient.MergeRelationship() store the node and relationships in Neptune
//
// Note: This method is kept for backward compatibility but is not used during initial sync.
// Initial sync uses batchInsertToGraph for better performance.
//
// Requirements: 7.3, 7.4, 3.5, 3.6
func (l *resourceLoader) processResource(ctx context.Context, resource *kubeview.KubernetesResource) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.processResource")
        defer span.End()

        // Add span attributes for resource identification
        span.SetAttributes(
                attribute.String("resource.kind", resource.Kind),
                attribute.String("resource.name", resource.Metadata.Name),
                attribute.String("resource.namespace", resource.Metadata.Namespace),
                attribute.String("resource.uid", resource.Metadata.UID),
        )

        // Convert resource to graph node using existing function
        // This maintains backward compatibility with the existing graph processing logic
        node := graph.KubernetesResourceToNode(*resource)

        // Extract relationships using existing function
        // Note: We pass an empty slice for the second parameter since relationship extraction
        // for most types (owner references) doesn't require the full resource list.
        // Service selectors and volume mounts will need the full resource list in a future enhancement.
        relationships := graph.ExtractRelationships(*resource, []kubeview.KubernetesResource{})

        // Store node in Neptune
        if err := l.graphClient.MergeNode(ctx, &node); err != nil {
                span.RecordError(err)
                return NewResourceError(
                        resource.APIVersion,
                        "",
                        resource.Kind,
                        resource.Metadata.Namespace,
                        resource.Metadata.Name,
                        "failed to merge node to Neptune",
                        err,
                )
        }

        // Store relationships in Neptune
        for _, rel := range relationships {
                if err := l.graphClient.MergeRelationship(ctx, rel); err != nil {
                        span.RecordError(err)
                        // Log error but continue with remaining relationships
                        span.SetAttributes(
                                attribute.String("error.relationship.type", rel.Type),
                                attribute.String("error.relationship.source", rel.SourceID),
                                attribute.String("error.relationship.target", rel.TargetID),
                        )
                        // Don't fail the entire operation if one relationship fails
                        continue
                }
        }

        span.SetAttributes(
                attribute.Int("relationships.count", len(relationships)),
                attribute.Bool("processing.success", true),
        )

        return nil
}

// batchInsertToGraph inserts a batch of nodes and relationships to the graph database.
// This method uses the BatchMergeNodesAndRelationships method which automatically
// handles batching according to Neptune's transaction size limits (40 vertices per batch).
//
// The method handles batch failures gracefully - if a batch fails, it logs the error
// but allows the sync to continue with remaining batches.
//
// Requirements: 3.7, 10.2, 10.5
func (l *resourceLoader) batchInsertToGraph(ctx context.Context, nodes []*graph.Node, relationships []graph.Relationship) error {
        ctx, span := l.tracer.Start(ctx, "resourceLoader.batchInsertToGraph")
        defer span.End()

        // Add span attributes for batch size
        span.SetAttributes(
                attribute.Int("batch.nodes", len(nodes)),
                attribute.Int("batch.relationships", len(relationships)),
        )

        // Use the graph client's batch merge method which handles Neptune transaction size limits
        // This method automatically splits operations into batches of 40 vertices and 50 edges
        if err := l.graphClient.BatchMergeNodesAndRelationships(ctx, nodes, relationships); err != nil {
                span.RecordError(err)
                span.SetAttributes(
                        attribute.String("error.type", "batch_merge_failed"),
                )
                return fmt.Errorf("failed to batch merge nodes and relationships: %w", err)
        }

        span.SetAttributes(
                attribute.Bool("batch.success", true),
        )

        return nil
}
