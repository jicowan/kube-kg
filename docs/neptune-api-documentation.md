# Neptune Graph API Documentation

## Overview

This document describes the graph schema, vertex and edge types, property naming conventions, and API patterns used in the kube-kg Neptune implementation.

## Graph Schema

### Vertex Types

The graph contains vertices representing Kubernetes resources. Each vertex type corresponds to a Kubernetes resource kind.

#### Core Kubernetes Resources

| Vertex Label | Description | Scope |
|--------------|-------------|-------|
| `Pod` | Kubernetes Pod | Namespaced |
| `Service` | Kubernetes Service | Namespaced |
| `Deployment` | Kubernetes Deployment | Namespaced |
| `ReplicaSet` | Kubernetes ReplicaSet | Namespaced |
| `StatefulSet` | Kubernetes StatefulSet | Namespaced |
| `DaemonSet` | Kubernetes DaemonSet | Namespaced |
| `Job` | Kubernetes Job | Namespaced |
| `CronJob` | Kubernetes CronJob | Namespaced |
| `ConfigMap` | Kubernetes ConfigMap | Namespaced |
| `Secret` | Kubernetes Secret | Namespaced |
| `PersistentVolume` | Kubernetes PersistentVolume | Cluster |
| `PersistentVolumeClaim` | Kubernetes PersistentVolumeClaim | Namespaced |
| `Node` | Kubernetes Node | Cluster |
| `Namespace` | Kubernetes Namespace | Cluster |
| `ServiceAccount` | Kubernetes ServiceAccount | Namespaced |
| `Role` | Kubernetes Role | Namespaced |
| `RoleBinding` | Kubernetes RoleBinding | Namespaced |
| `ClusterRole` | Kubernetes ClusterRole | Cluster |
| `ClusterRoleBinding` | Kubernetes ClusterRoleBinding | Cluster |
| `Ingress` | Kubernetes Ingress | Namespaced |
| `NetworkPolicy` | Kubernetes NetworkPolicy | Namespaced |

#### Custom Resource Definitions (CRDs)

| Vertex Label | Description | Scope |
|--------------|-------------|-------|
| `CustomResourceDefinition` | CRD metadata vertex | Cluster |
| `<CRD Kind>` | Custom resource instances (e.g., `Certificate`, `Issuer`) | Varies |

### Edge Types

Edges represent relationships between Kubernetes resources.

| Edge Label | Description | Source → Target Example |
|------------|-------------|-------------------------|
| `OWNS` | Owner reference relationship | Deployment → ReplicaSet |
| `SELECTS` | Label selector relationship | Service → Pod |
| `MOUNTS` | Volume mount relationship | Pod → ConfigMap, Pod → Secret |
| `REFERENCES` | Generic reference relationship | Pod → ServiceAccount |
| `USES` | Resource usage relationship | Pod → PersistentVolumeClaim |
| `SCHEDULES` | Scheduling relationship | Node → Pod |
| `INSTANCE_OF` | CR to CRD relationship | Certificate → CustomResourceDefinition |
| `BINDS` | Binding relationship | RoleBinding → Role |
| `ROUTES_TO` | Routing relationship | Ingress → Service |
| `APPLIES_TO` | Policy application | NetworkPolicy → Pod |

## Property Naming Conventions

### Standard Properties

All vertices have these standard properties:

| Property | Type | Description | Example |
|----------|------|-------------|---------|
| `uid` | String | Kubernetes UID (vertex ID) | `"550e8400-e29b-41d4-a716-446655440000"` |
| `kind` | String | Kubernetes resource kind | `"Pod"` |
| `name` | String | Resource name | `"nginx-deployment-7d64c8f5d9-abc12"` |
| `namespace` | String | Resource namespace (if namespaced) | `"production"` |
| `apiVersion` | String | API version | `"v1"` or `"apps/v1"` |
| `group` | String | API group (empty for core resources) | `""` or `"apps"` |
| `version` | String | API version without group | `"v1"` |
| `creationTimestamp` | String | ISO 8601 timestamp | `"2024-02-12T10:30:00Z"` |

### Label Properties

Kubernetes labels are stored with the `label.` prefix:

| Property Pattern | Example | Value |
|------------------|---------|-------|
| `label.<key>` | `label.app` | `"nginx"` |
| `label.<key>` | `label.environment` | `"production"` |
| `label.<key>` | `label.version` | `"1.0.0"` |

### Annotation Properties

Kubernetes annotations are stored with the `annotation.` prefix:

| Property Pattern | Example | Value |
|------------------|---------|-------|
| `annotation.<key>` | `annotation.description` | `"Main web server"` |
| `annotation.<key>` | `annotation.prometheus.io/scrape` | `"true"` |

**Note**: Annotation keys with special characters (`.`, `/`, `-`) are escaped:
- `.` → `_dot_`
- `/` → `_slash_`
- `-` → `_dash_`

Example: `annotation.prometheus.io/scrape` → `annotation.prometheus_dot_io_slash_scrape`

### Resource-Specific Properties

#### Pod Properties

| Property | Type | Description |
|----------|------|-------------|
| `status.phase` | String | Pod phase (Pending, Running, Succeeded, Failed, Unknown) |
| `status.podIP` | String | Pod IP address |
| `spec.nodeName` | String | Node where pod is scheduled |
| `spec.serviceAccountName` | String | Service account name |
| `spec.restartPolicy` | String | Restart policy |

#### Service Properties

| Property | Type | Description |
|----------|------|-------------|
| `spec.type` | String | Service type (ClusterIP, NodePort, LoadBalancer) |
| `spec.clusterIP` | String | Cluster IP address |
| `spec.selector` | String | JSON-encoded selector |

#### Deployment Properties

| Property | Type | Description |
|----------|------|-------------|
| `spec.replicas` | Integer | Desired replica count |
| `status.replicas` | Integer | Current replica count |
| `status.readyReplicas` | Integer | Ready replica count |
| `status.availableReplicas` | Integer | Available replica count |

#### Node Properties

| Property | Type | Description |
|----------|------|-------------|
| `status.capacity.cpu` | String | CPU capacity |
| `status.capacity.memory` | String | Memory capacity |
| `status.allocatable.cpu` | String | Allocatable CPU |
| `status.allocatable.memory` | String | Allocatable memory |
| `spec.providerID` | String | Cloud provider ID |

### CRD Properties

CustomResourceDefinition vertices have these properties:

| Property | Type | Description |
|----------|------|-------------|
| `spec.group` | String | API group |
| `spec.names.kind` | String | Resource kind |
| `spec.names.plural` | String | Plural name |
| `spec.scope` | String | Resource scope (Namespaced or Cluster) |
| `spec.versions` | String | JSON-encoded version list |

### Custom Resource Properties

Custom resource vertices have:

- All standard properties (uid, kind, name, namespace, etc.)
- `apiVersion` with full group/version (e.g., `"cert-manager.io/v1"`)
- `spec.*` properties (flattened or JSON-encoded)
- `status.*` properties (flattened or JSON-encoded)
- Label and annotation properties with standard prefixes

## Property Storage Patterns

### Flat Properties

Simple scalar values are stored as direct properties:

```gremlin
g.V('pod-uid').property('name', 'nginx-pod')
g.V('pod-uid').property('namespace', 'default')
g.V('pod-uid').property('status.phase', 'Running')
```

### JSON-Encoded Properties

Complex nested structures are JSON-encoded:

```gremlin
g.V('service-uid').property('spec.selector', '{"app":"nginx","tier":"frontend"}')
g.V('crd-uid').property('spec.versions', '[{"name":"v1","served":true,"storage":true}]')
```

### Label and Annotation Prefixes

Labels and annotations use prefixed property names:

```gremlin
g.V('pod-uid').property('label.app', 'nginx')
g.V('pod-uid').property('label.version', '1.0.0')
g.V('pod-uid').property('annotation.description', 'Web server pod')
```

## Field Descriptions (Optional Feature)

When field descriptions are enabled, property descriptions are stored with `_desc` suffix:

| Property | Description Property | Example Value |
|----------|---------------------|---------------|
| `name` | `name_desc` | `"Name must be unique within a namespace"` |
| `namespace` | `namespace_desc` | `"Namespace defines the space within which each name must be unique"` |
| `status.phase` | `status.phase_desc` | `"The phase of a Pod is a simple, high-level summary"` |

## Query Patterns

### Find Resource by UID

```gremlin
g.V('550e8400-e29b-41d4-a716-446655440000')
```

### Find Resources by Kind

```gremlin
g.V().has('kind', 'Pod')
```

### Find Resources by Namespace

```gremlin
g.V().has('namespace', 'production')
```

### Find Resources by Label

```gremlin
g.V().has('label.app', 'nginx')
```

### Find Ownership Chain

```gremlin
// Find all resources owned by a Deployment
g.V('deployment-uid').repeat(out('OWNS')).emit()

// Find owner of a Pod
g.V('pod-uid').repeat(in('OWNS')).emit()
```

### Find Service Endpoints

```gremlin
// Find all Pods selected by a Service
g.V('service-uid').out('SELECTS')
```

### Find Pod Dependencies

```gremlin
// Find all resources a Pod depends on
g.V('pod-uid').out('MOUNTS', 'REFERENCES', 'USES')
```

### Find Node Workload

```gremlin
// Find all Pods on a Node
g.V('node-uid').in('SCHEDULES')
```

### Find CRD Instances

```gremlin
// Find all instances of a CRD
g.V('crd-uid').in('INSTANCE_OF')
```

## CRD/CR Support

### CRD Discovery

CRDs are automatically discovered and synchronized to the graph. Each CRD creates a vertex with label `CustomResourceDefinition`.

### CR Synchronization

Custom resources are synchronized based on configuration:

- **All Mode**: Sync all CRs from all discovered CRDs
- **Whitelist Mode**: Sync only CRs from whitelisted CRDs
- **Blacklist Mode**: Sync all CRs except blacklisted CRDs

### CR Relationship Extraction

Relationships are extracted from CRs using:

1. **Owner References**: Universal extraction from `metadata.ownerReferences`
2. **Label Selectors**: Extraction from fields like `spec.selector`
3. **Auto-Detection**: Pattern-based detection (fields ending in `Ref`, `secretName`, etc.)
4. **Configurable Rules**: Custom extraction rules per CRD

Example configuration:

```yaml
customRelationshipRules:
  - crdGroup: "cert-manager.io"
    crdKind: "Certificate"
    rules:
      - field: "spec.secretName"
        targetKind: "Secret"
        relationshipType: "CREATES"
        direction: "outbound"
      
      - field: "spec.issuerRef"
        targetKind: ["Issuer", "ClusterIssuer"]
        relationshipType: "USES"
        direction: "outbound"
```

## Vertex and Edge Lifecycle

### Vertex Creation/Update (Upsert)

Vertices are created or updated using the `mergeV` pattern:

```gremlin
g.mergeV([(T.id): 'resource-uid'])
  .option(onCreate, [
    (T.label): 'Pod',
    'name': 'my-pod',
    'namespace': 'default'
  ])
  .option(onMatch, [
    'name': 'my-pod',
    'namespace': 'default'
  ])
```

This ensures idempotent operations - running the same operation multiple times produces the same result.

### Edge Creation (Upsert)

Edges are created using the `mergeE` pattern:

```gremlin
g.mergeE([
    (Direction.OUT): 'source-uid',
    (Direction.IN): 'target-uid',
    (T.label): 'OWNS'
  ])
  .option(onCreate, [:])
  .option(onMatch, [:])
```

### Vertex Deletion

Vertices are deleted with cascade deletion of connected edges:

```gremlin
g.V('resource-uid').drop()
```

Neptune automatically removes all edges connected to the deleted vertex.

## Transaction Support

Operations can be batched in transactions for atomicity:

```go
tx := client.BeginTx(ctx)
defer tx.Rollback()

// Batch operations
for _, node := range nodes {
    if err := tx.MergeNode(ctx, node); err != nil {
        return err
    }
}

// Commit all at once
return tx.Commit()
```

Transaction limits:
- Maximum 40 vertex operations per transaction
- Maximum ~200 total operations per transaction
- Automatic batching for larger datasets

## Error Handling

### Error Categories

Errors are categorized for appropriate handling:

| Category | Description | Action |
|----------|-------------|--------|
| Transient | Temporary failures (connection, timeout) | Retry with backoff |
| RateLimit | Throttling errors | Retry with longer backoff |
| Permanent | Invalid queries, not found | Don't retry |
| Unknown | Uncategorized errors | Log and investigate |

### Retry Strategy

- **Initial Backoff**: 1 second
- **Max Attempts**: 3
- **Backoff Multiplier**: 2x (exponential)
- **Max Backoff**: 30 seconds

## Performance Considerations

### Indexing

Neptune automatically indexes these properties:
- Vertex ID (`uid`)
- Vertex label (`kind`)
- `namespace` property
- `name` property

Use indexed properties in queries for best performance.

### Batch Operations

Batch operations for better performance:
- Vertex merges: 40 per batch
- Edge creations: 100 per batch
- Query results: Use `limit()` to avoid large result sets

### Connection Pooling

Configure connection pool size based on workload:
- **Small clusters** (<100 nodes): 5-10 connections
- **Medium clusters** (100-500 nodes): 10-20 connections
- **Large clusters** (>500 nodes): 20-50 connections

## Security

### IAM Authentication

All operations use IAM authentication with temporary credentials:
- Credentials refresh every 15 minutes
- IRSA (IAM Roles for Service Accounts) for EKS
- Least privilege IAM policies

### Query Validation

Queries are validated before execution:
- Block destructive operations in query API
- Enforce query depth limits
- Enforce result size limits
- Timeout long-running queries

## References

- [Neptune Gremlin Documentation](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [TinkerPop Gremlin Reference](https://tinkerpop.apache.org/docs/current/reference/)
- [Kubernetes API Conventions](https://github.com/kubernetes/community/blob/master/contributors/devel/sig-architecture/api-conventions.md)

