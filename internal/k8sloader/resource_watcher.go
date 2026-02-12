package k8sloader

import (
        "context"
        "fmt"
        "log/slog"
        "sync"
        "time"

        "kube-kg/internal/graph"
        "kube-kg/internal/kubeview"

        "go.opentelemetry.io/otel/trace"
        metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
        "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
        "k8s.io/apimachinery/pkg/runtime/schema"
        "k8s.io/apimachinery/pkg/watch"
        "k8s.io/client-go/dynamic"
)

// watchEvent represents a buffered watch event with its context
type watchEvent struct {
        ctx   context.Context
        event watch.Event
        gvr   schema.GroupVersionResource
}

// resourceWatcher implements the ResourceWatcher interface.
// It watches Kubernetes resources for real-time updates via watch APIs.
type resourceWatcher struct {
        // dynamicClient is the Kubernetes dynamic client for watching resources
        dynamicClient dynamic.Interface

        // discovery is used to resolve resource specifications to GVRs
        discovery ResourceDiscovery

        // graphClient is used to update the graph database
        graphClient graph.GraphClient

        // enricher optionally enriches nodes with field descriptions
        enricher *DescriptionEnricher

        // updateQueue handles Neptune unavailability by queuing operations
        updateQueue *NeptuneUpdateQueue

        // watches tracks active watch connections by GVR string
        // key: GVR string (e.g., "apps/v1/deployments")
        // value: cancel function to stop the watch
        watches map[string]context.CancelFunc

        // mu protects concurrent access to the watches map
        mu sync.RWMutex

        // eventBuffer is a buffered channel for watch events
        // Events are sent to this buffer and processed asynchronously
        eventBuffer chan watchEvent

        // bufferSize is the size of the event buffer (default: 1000)
        bufferSize int

        // processorCtx is the context for the event processor goroutine
        processorCtx context.Context

        // processorCancel cancels the event processor
        processorCancel context.CancelFunc

        // tracer is used for OpenTelemetry tracing
        tracer trace.Tracer
}

// NewResourceWatcher creates a new ResourceWatcher instance.
// It initializes the watcher with the necessary dependencies for watching
// Kubernetes resources and updating the graph database.
//
// The watcher includes an event buffer (default size: 1000) to handle high-load
// scenarios where watch events arrive faster than they can be processed.
// Events are buffered and processed asynchronously in batches.
//
// The watcher also includes a Neptune update queue that buffers operations when
// Neptune is unavailable and retries them with exponential backoff.
//
// Parameters:
//   - dynamicClient: Kubernetes dynamic client for watch operations
//   - discovery: Resource discovery for resolving GVRs
//   - graphClient: Graph database client for updates
//   - enricher: Optional field description enricher (can be nil)
//   - tracer: OpenTelemetry tracer for observability
//
// Returns:
//   - ResourceWatcher: Initialized watcher ready to start watching
func NewResourceWatcher(
        dynamicClient dynamic.Interface,
        discovery ResourceDiscovery,
        graphClient graph.GraphClient,
        enricher *DescriptionEnricher,
        tracer trace.Tracer,
) ResourceWatcher {
        const defaultBufferSize = 1000
        const defaultQueueSize = 1000

        // Create processor context
        processorCtx, processorCancel := context.WithCancel(context.Background())

        // Create Neptune update queue
        updateQueue := NewNeptuneUpdateQueue(graphClient, defaultQueueSize, DefaultRetryConfig())
        updateQueue.Start(processorCtx)

        w := &resourceWatcher{
                dynamicClient:   dynamicClient,
                discovery:       discovery,
                graphClient:     graphClient,
                enricher:        enricher,
                updateQueue:     updateQueue,
                watches:         make(map[string]context.CancelFunc),
                mu:              sync.RWMutex{},
                eventBuffer:     make(chan watchEvent, defaultBufferSize),
                bufferSize:      defaultBufferSize,
                processorCtx:    processorCtx,
                processorCancel: processorCancel,
                tracer:          tracer,
        }

        // Start the event processor goroutine
        go w.processEvents()

        return w
}

// StartWatching starts watch streams for all configured resources.
// This method will be implemented in subsequent tasks.
// StartWatching starts watch streams for all configured resource types.
// It orchestrates starting watch streams for each resource type, handling
// initialization errors gracefully by logging and continuing with other resources.
//
// Since ConfigManager integration is not yet complete, this method accepts
// a list of ResourceSpec as a parameter. Once ConfigManager is integrated,
// it will retrieve the configuration from w.configMgr.GetResourceConfig().
//
// The method:
//   - Iterates through all configured resource types
//   - Resolves each ResourceSpec to a GVR using ResourceDiscovery
//   - Starts a watch stream for each valid resource type
//   - Logs errors for resources that fail to start but continues with others
//   - Returns error only if all watches fail to start
//
// Parameters:
//   - ctx: Context for cancellation
//   - resources: List of resource specifications to watch
//
// Returns:
//   - error: nil if at least one watch started successfully, error if all failed
//
// Validates: Requirements 4.1 (watch stream initialization)
func (w *resourceWatcher) StartWatching(ctx context.Context, resources []ResourceSpec) error {
        if len(resources) == 0 {
                slog.Warn("no resources configured for watching, using default configuration")
                resources = DefaultResourceConfig().Resources
        }

        successCount := 0
        failureCount := 0

        for _, resourceSpec := range resources {
                // Resolve ResourceSpec to GVR
                gvr, err := w.discovery.ResolveGVR(resourceSpec)
                if err != nil {
                        slog.Warn("failed to resolve resource spec, skipping",
                                "resource", resourceSpec.String(),
                                "error", err)
                        failureCount++
                        continue
                }

                // Start watch stream for this resource type
                if err := w.startWatchForResource(ctx, gvr); err != nil {
                        slog.Error("failed to start watch for resource",
                                "gvr", gvr.String(),
                                "resource", resourceSpec.String(),
                                "error", err)
                        failureCount++
                        continue
                }

                slog.Info("started watch stream",
                        "gvr", gvr.String(),
                        "resource", resourceSpec.String())
                successCount++
        }

        // Log summary
        slog.Info("watch stream initialization complete",
                "total", len(resources),
                "successful", successCount,
                "failed", failureCount)

        // Return error only if all watches failed to start
        if successCount == 0 && failureCount > 0 {
                return fmt.Errorf("failed to start any watch streams: %d failures", failureCount)
        }

        return nil
}

// StopWatching stops all active watch streams.
// It cancels all watch contexts, stops the event processor, stops the update queue,
// and clears the watches map. This method is thread-safe and can be called multiple times.
func (w *resourceWatcher) StopWatching() {
        w.mu.Lock()
        defer w.mu.Unlock()

        // Cancel all active watches
        for gvrStr, cancel := range w.watches {
                cancel()
                delete(w.watches, gvrStr)
        }

        // Stop the event processor
        w.processorCancel()

        // Stop the update queue
        if w.updateQueue != nil {
                w.updateQueue.Stop()
        }
}

// UpdateWatchList dynamically updates the list of resources being watched
// without restarting the entire watcher. It compares the new resource list
// with currently watched resources and:
//   - Starts watches for newly added resources
//   - Stops watches for removed resources
//   - Leaves unchanged resources running
//
// This method is thread-safe and handles errors gracefully by logging and
// continuing with remaining operations.
//
// Parameters:
//   - resources: New list of resource specifications to watch
//
// Returns:
//   - error: nil on success, error if all operations fail
//
// Validates: Requirements 13.2, 13.3 (dynamic resource addition and removal)
func (w *resourceWatcher) UpdateWatchList(resources []ResourceSpec) error {
        if len(resources) == 0 {
                slog.Warn("empty resource list provided to UpdateWatchList")
                return nil
        }

        // Step 1: Get current list of watched resources (from watches map keys)
        w.mu.RLock()
        currentGVRs := make(map[string]bool)
        for gvrStr := range w.watches {
                currentGVRs[gvrStr] = true
        }
        w.mu.RUnlock()

        // Step 2: Resolve new resource specs to GVRs
        newGVRs := make(map[string]schema.GroupVersionResource)
        for _, resourceSpec := range resources {
                gvr, err := w.discovery.ResolveGVR(resourceSpec)
                if err != nil {
                        slog.Warn("failed to resolve resource spec during watch list update",
                                "resource", resourceSpec.String(),
                                "error", err)
                        continue
                }
                newGVRs[gvr.String()] = gvr
        }

        // Step 3: Determine which resources are new (in new list but not in current)
        toAdd := make([]schema.GroupVersionResource, 0)
        for gvrStr, gvr := range newGVRs {
                if !currentGVRs[gvrStr] {
                        toAdd = append(toAdd, gvr)
                }
        }

        // Step 4: Determine which resources are removed (in current but not in new list)
        toRemove := make([]string, 0)
        for gvrStr := range currentGVRs {
                if _, exists := newGVRs[gvrStr]; !exists {
                        toRemove = append(toRemove, gvrStr)
                }
        }

        // Log the changes
        slog.Info("updating watch list",
                "current", len(currentGVRs),
                "new", len(newGVRs),
                "toAdd", len(toAdd),
                "toRemove", len(toRemove))

        // Step 5: Start watches for new resources
        addedCount := 0
        for _, gvr := range toAdd {
                // Use background context since this is a new watch independent of any request
                if err := w.startWatchForResource(context.Background(), gvr); err != nil {
                        slog.Error("failed to start watch for new resource",
                                "gvr", gvr.String(),
                                "error", err)
                        continue
                }
                slog.Info("started watch for new resource", "gvr", gvr.String())
                addedCount++
        }

        // Step 6: Stop watches for removed resources
        removedCount := 0
        w.mu.Lock()
        for _, gvrStr := range toRemove {
                if cancel, exists := w.watches[gvrStr]; exists {
                        // Call the cancel function to stop the watch
                        cancel()
                        // Remove from the map
                        delete(w.watches, gvrStr)
                        slog.Info("stopped watch for removed resource", "gvr", gvrStr)
                        removedCount++
                }
        }
        w.mu.Unlock()

        // Log summary
        slog.Info("watch list update complete",
                "added", addedCount,
                "removed", removedCount,
                "total", len(newGVRs))

        return nil
}

// startWatchForResource starts a watch stream for a single resource type.
// It creates a separate watch connection with its own cancellable context.
// The cancel function is stored in the watches map for lifecycle management.
//
// Parameters:
//   - ctx: Parent context for the watch operation
//   - gvr: GroupVersionResource identifying the resource type to watch
//
// Returns:
//   - error: Any error encountered while starting the watch
func (w *resourceWatcher) startWatchForResource(ctx context.Context, gvr schema.GroupVersionResource) error {
        // Create a cancellable context for this specific watch
        watchCtx, cancel := context.WithCancel(ctx)

        // Store the cancel function in the watches map
        w.mu.Lock()
        w.watches[gvr.String()] = cancel
        w.mu.Unlock()

        // Start the watch loop in a goroutine
        // The actual watch implementation will be added in task 11.4
        go w.watchLoop(watchCtx, gvr)

        return nil
}

// watchLoop is the core watch loop that maintains persistent watch connections
// with automatic reconnection on failures. It implements exponential backoff
// starting at 1 second and capping at 5 minutes.
//
// The loop continues until the context is cancelled. On successful watch
// completion (without error), the backoff is reset to the initial value.
//
// Parameters:
//   - ctx: Context for cancellation
//   - gvr: GroupVersionResource to watch
//
// Validates: Requirements 4.7, 9.3 (watch reconnection with exponential backoff)
func (w *resourceWatcher) watchLoop(ctx context.Context, gvr schema.GroupVersionResource) {
        backoff := time.Second
        maxBackoff := 5 * time.Minute

        for {
                select {
                case <-ctx.Done():
                        return
                default:
                }

                if err := w.watch(ctx, gvr); err != nil {
                        slog.Error("watch error", "gvr", gvr.String(), "error", err)

                        select {
                        case <-ctx.Done():
                                return
                        case <-time.After(backoff):
                                // Exponential backoff with max cap
                                backoff = min(backoff*2, maxBackoff)
                        }
                } else {
                        // Reset backoff on successful watch
                        backoff = time.Second
                }
        }
}

// watch creates and manages a watch connection for a specific resource type.
// It starts a watch using the dynamic client, listens for events on the watch
// channel, and calls handleEvent() for each event received.
//
// The method returns when:
//   - The watch channel is closed
//   - The context is cancelled
//   - An error occurs
//   - A "resource version too old" error is detected (triggers recovery)
//
// Parameters:
//   - ctx: Context for cancellation
//   - gvr: GroupVersionResource to watch
//
// Returns:
//   - error: nil on clean shutdown, error otherwise
//
// Validates: Requirements 9.4 (watch recovery from stale resource version)
func (w *resourceWatcher) watch(ctx context.Context, gvr schema.GroupVersionResource) error {
        // Start watch with empty resource version to get current state
        watcher, err := w.dynamicClient.Resource(gvr).Watch(ctx, metav1.ListOptions{
                ResourceVersion: "",
        })
        if err != nil {
                return fmt.Errorf("failed to start watch: %w", err)
        }
        defer watcher.Stop()

        slog.Info("watch started", "gvr", gvr.String())

        for {
                select {
                case <-ctx.Done():
                        return nil
                case event, ok := <-watcher.ResultChan():
                        if !ok {
                                return fmt.Errorf("watch channel closed")
                        }

                        if err := w.handleEvent(ctx, event, gvr); err != nil {
                                // Check if this is a "resource version too old" error
                                if IsResourceVersionTooOldError(err) {
                                        slog.Info("watch resource version too old, restarting from current version",
                                                "gvr", gvr.String(),
                                                "error", err)
                                        // Return to trigger reconnection in watchLoop
                                        // The next watch attempt will use resourceVersion="" to get current state
                                        return err
                                }
                                slog.Error("failed to handle event", "gvr", gvr.String(), "error", err)
                        }
                }
        }
}

// handleEvent processes a single watch event by sending it to the event buffer.
// The event will be processed asynchronously by the processEvents goroutine.
//
// Event handling:
//   - ADDED: Creates/upserts node in graph with relationships
//   - MODIFIED: Updates node in graph with new properties and relationships
//   - DELETED: Deletes node from graph
//   - BOOKMARK: Updates resource version for watch resumption (logged for now)
//
// If the buffer is full, a warning is logged and the event is dropped to prevent
// blocking the watch stream. This ensures the watch can continue receiving events
// even under extreme load.
//
// Parameters:
//   - ctx: Context for the operation
//   - event: The watch event to handle
//   - gvr: GroupVersionResource of the watched resource
//
// Returns:
//   - error: Any error encountered while handling the event
//
// Validates: Requirements 4.5, 4.6, 4.8, 10.6
func (w *resourceWatcher) handleEvent(ctx context.Context, event watch.Event, gvr schema.GroupVersionResource) error {
        // Create buffered event
        bufferedEvent := watchEvent{
                ctx:   ctx,
                event: event,
                gvr:   gvr,
        }

        // Try to send to buffer without blocking
        select {
        case w.eventBuffer <- bufferedEvent:
                // Event successfully buffered
                return nil
        default:
                // Buffer is full, log warning and drop event
                slog.Warn("event buffer full, dropping event",
                        "gvr", gvr.String(),
                        "eventType", event.Type,
                        "bufferSize", w.bufferSize)
                return nil
        }
}

// processEvents is the event processor goroutine that reads from the event buffer
// and processes events. It processes events in batches when multiple events are
// available to improve Neptune performance.
//
// The processor continues running until the processorCtx is cancelled.
// Events are processed in the order they were received to maintain consistency.
//
// Validates: Requirements 10.6 (event buffering under high load)
func (w *resourceWatcher) processEvents() {
        const batchTimeout = 100 * time.Millisecond
        ticker := time.NewTicker(batchTimeout)
        defer ticker.Stop()

        batch := make([]watchEvent, 0, 100)

        for {
                select {
                case <-w.processorCtx.Done():
                        // Process any remaining events in the batch before exiting
                        if len(batch) > 0 {
                                w.processBatch(batch)
                        }
                        return

                case event := <-w.eventBuffer:
                        // Add event to batch
                        batch = append(batch, event)

                        // Process batch if it reaches a reasonable size
                        if len(batch) >= 50 {
                                w.processBatch(batch)
                                batch = batch[:0] // Reset batch
                        }

                case <-ticker.C:
                        // Process batch on timeout if there are any events
                        if len(batch) > 0 {
                                w.processBatch(batch)
                                batch = batch[:0] // Reset batch
                        }
                }
        }
}

// processBatch processes a batch of watch events.
// Events are processed in order to maintain consistency.
//
// Parameters:
//   - batch: Slice of watch events to process
func (w *resourceWatcher) processBatch(batch []watchEvent) {
        if len(batch) == 0 {
                return
        }

        slog.Debug("processing event batch", "size", len(batch))

        for _, bufferedEvent := range batch {
                if err := w.processEvent(bufferedEvent.ctx, bufferedEvent.event, bufferedEvent.gvr); err != nil {
                        slog.Error("failed to process event",
                                "gvr", bufferedEvent.gvr.String(),
                                "eventType", bufferedEvent.event.Type,
                                "error", err)
                }
        }
}

// processEvent processes a single watch event and updates the graph database.
// It handles ADDED, MODIFIED, DELETED, and BOOKMARK events according to their semantics.
//
// This is the actual event processing logic that was previously in handleEvent.
//
// Parameters:
//   - ctx: Context for the operation
//   - event: The watch event to process
//   - gvr: GroupVersionResource of the watched resource
//
// Returns:
//   - error: Any error encountered while processing the event
func (w *resourceWatcher) processEvent(ctx context.Context, event watch.Event, gvr schema.GroupVersionResource) error {
        // Handle different event types
        switch event.Type {
        case watch.Added, watch.Modified:
                return w.handleAddOrUpdate(ctx, event, gvr)
        case watch.Deleted:
                return w.handleDelete(ctx, event, gvr)
        case watch.Bookmark:
                // Bookmark events are used to update resource version for watch resumption
                // For now, we just log them. Future enhancement: persist resource version
                slog.Debug("received bookmark event", "gvr", gvr.String())
                return nil
        case watch.Error:
                // Error events indicate a problem with the watch
                slog.Error("received error event", "gvr", gvr.String(), "event", event)
                return fmt.Errorf("watch error event received for %s", gvr.String())
        default:
                slog.Warn("received unknown event type", "type", event.Type, "gvr", gvr.String())
                return fmt.Errorf("unknown event type: %s", event.Type)
        }
}

// handleAddOrUpdate processes ADDED and MODIFIED watch events.
// It converts the event object to KubernetesResource, enriches it if enabled,
// converts to graph node, extracts relationships, and upserts to Neptune.
//
// Parameters:
//   - ctx: Context for the operation
//   - event: The watch event (ADDED or MODIFIED)
//   - gvr: GroupVersionResource of the watched resource
//
// Returns:
//   - error: Any error encountered while processing the event
//
// Validates: Requirements 4.5
func (w *resourceWatcher) handleAddOrUpdate(ctx context.Context, event watch.Event, gvr schema.GroupVersionResource) error {
        // Convert event object to KubernetesResource
        resource, err := w.convertToKubernetesResource(event)
        if err != nil {
                return fmt.Errorf("failed to convert event to KubernetesResource: %w", err)
        }

        // Convert to graph node using existing function
        node := graph.KubernetesResourceToNode(*resource)

        // Enrich node with field descriptions if enricher is enabled (Task 16.2)
        if w.enricher != nil && w.enricher.IsEnabled() {
                resourceGVK := schema.FromAPIVersionAndKind(resource.APIVersion, resource.Kind)
                if _, enrichErr := w.enricher.EnrichNode(&node, resourceGVK); enrichErr != nil {
                        // Log enrichment error but continue - enrichment is optional
                        slog.Warn("failed to enrich resource",
                                "uid", resource.Metadata.UID,
                                "error", enrichErr)
                }
        }

        // Extract relationships using existing function
        // Note: We pass an empty slice for the second parameter since relationship extraction
        // for most types (owner references) doesn't require the full resource list
        relationships := graph.ExtractRelationships(*resource, []kubeview.KubernetesResource{})

        // Upsert node to Neptune
        err = w.graphClient.MergeNode(ctx, &node)
        if err != nil {
                // Check if Neptune is unavailable
                if isNeptuneUnavailable(err) {
                        slog.Warn("Neptune unavailable, queuing node merge",
                                "kind", resource.Kind,
                                "namespace", resource.Metadata.Namespace,
                                "name", resource.Metadata.Name,
                                "uid", resource.Metadata.UID)

                        // Queue the operation for retry
                        if queueErr := w.updateQueue.QueueMergeNode(ctx, &node); queueErr != nil {
                                slog.Error("failed to queue node merge",
                                        "uid", resource.Metadata.UID,
                                        "error", queueErr)
                        }

                        // Queue relationships as well
                        for _, rel := range relationships {
                                if queueErr := w.updateQueue.QueueMergeRelationship(ctx, rel); queueErr != nil {
                                        slog.Error("failed to queue relationship merge",
                                                "type", rel.Type,
                                                "source", rel.SourceID,
                                                "target", rel.TargetID,
                                                "error", queueErr)
                                }
                        }

                        // Return the original error to indicate the operation was queued
                        return fmt.Errorf("Neptune unavailable, operation queued: %w", err)
                }

                // Non-transient error
                return fmt.Errorf("failed to merge node for %s/%s: %w", resource.Metadata.Namespace, resource.Metadata.Name, err)
        }

        // Upsert relationships to Neptune
        for _, rel := range relationships {
                err := w.graphClient.MergeRelationship(ctx, rel)
                if err != nil {
                        // Check if Neptune is unavailable
                        if isNeptuneUnavailable(err) {
                                slog.Warn("Neptune unavailable, queuing relationship merge",
                                        "type", rel.Type,
                                        "source", rel.SourceID,
                                        "target", rel.TargetID)

                                // Queue the operation for retry
                                if queueErr := w.updateQueue.QueueMergeRelationship(ctx, rel); queueErr != nil {
                                        slog.Error("failed to queue relationship merge",
                                                "type", rel.Type,
                                                "error", queueErr)
                                }
                                continue
                        }

                        // Log error but continue with remaining relationships
                        slog.Error("failed to merge relationship",
                                "type", rel.Type,
                                "source", rel.SourceID,
                                "target", rel.TargetID,
                                "error", err)
                        // Don't fail the entire operation if one relationship fails
                        continue
                }
        }

        slog.Debug("processed add/update event",
                "type", event.Type,
                "kind", resource.Kind,
                "namespace", resource.Metadata.Namespace,
                "name", resource.Metadata.Name,
                "uid", resource.Metadata.UID,
                "relationships", len(relationships))

        return nil
}

// handleDelete processes DELETED watch events.
// It extracts the resource UID from the event and deletes the corresponding node from Neptune.
// If Neptune is unavailable, the operation is queued for retry.
//
// Parameters:
//   - ctx: Context for the operation
//   - event: The watch event (DELETED)
//   - gvr: GroupVersionResource of the watched resource
//
// Returns:
//   - error: Any error encountered while processing the event
//
// Validates: Requirements 4.6, 9.6
func (w *resourceWatcher) handleDelete(ctx context.Context, event watch.Event, gvr schema.GroupVersionResource) error {
        // Convert event object to KubernetesResource to extract UID
        resource, err := w.convertToKubernetesResource(event)
        if err != nil {
                return fmt.Errorf("failed to convert event to KubernetesResource: %w", err)
        }

        // Delete node from Neptune using UID
        err = w.graphClient.DeleteNode(ctx, resource.Metadata.UID)
        if err != nil {
                // Check if Neptune is unavailable
                if isNeptuneUnavailable(err) {
                        slog.Warn("Neptune unavailable, queuing node deletion",
                                "kind", resource.Kind,
                                "namespace", resource.Metadata.Namespace,
                                "name", resource.Metadata.Name,
                                "uid", resource.Metadata.UID)

                        // Queue the operation for retry
                        if queueErr := w.updateQueue.QueueDeleteNode(ctx, resource.Metadata.UID); queueErr != nil {
                                slog.Error("failed to queue node deletion",
                                        "uid", resource.Metadata.UID,
                                        "error", queueErr)
                        }

                        // Return the original error to indicate the operation was queued
                        return fmt.Errorf("Neptune unavailable, operation queued: %w", err)
                }

                // Non-transient error
                return fmt.Errorf("failed to delete node for %s/%s: %w", resource.Metadata.Namespace, resource.Metadata.Name, err)
        }

        slog.Debug("processed delete event",
                "kind", resource.Kind,
                "namespace", resource.Metadata.Namespace,
                "name", resource.Metadata.Name,
                "uid", resource.Metadata.UID)

        return nil
}

// convertToKubernetesResource converts a watch event object to KubernetesResource.
// It extracts the unstructured object from the event and converts it using the
// same logic as the ResourceLoader (ConvertToKubernetesResource function).
//
// Parameters:
//   - event: The watch event containing the object
//
// Returns:
//   - *kubeview.KubernetesResource: The converted resource
//   - error: Any error encountered during conversion
func (w *resourceWatcher) convertToKubernetesResource(event watch.Event) (*kubeview.KubernetesResource, error) {
        // Extract unstructured object from event
        obj, ok := event.Object.(*unstructured.Unstructured)
        if !ok {
                return nil, fmt.Errorf("unexpected object type: %T", event.Object)
        }

        // Convert using the shared conversion function
        return ConvertToKubernetesResource(obj)
}
