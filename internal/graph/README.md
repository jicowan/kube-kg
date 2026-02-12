# Graph Package

This package provides functionality for converting Kubernetes resources into graph nodes and extracting relationships between them.

## Overview

The graph package is responsible for:
1. Converting Kubernetes resources to graph nodes with properties
2. Extracting relationships between Kubernetes resources
3. Supporting the Neptune migration by providing a clean abstraction layer

## Components

### Node

A `Node` represents a vertex in the graph database. It contains:
- `ID`: Unique identifier (typically the Kubernetes UID)
- `Label`: Node type (e.g., "Pod", "Service", "Deployment")
- `Properties`: Map of key-value pairs representing resource metadata

### Relationship

A `Relationship` represents an edge between two nodes. It contains:
- `SourceID`: UID of the source resource
- `TargetID`: UID of the target resource
- `Type`: Relationship type (OWNS, SELECTS, MOUNTS)

### RelationshipExtractor

The `RelationshipExtractor` is the core component for extracting relationships from Kubernetes resources. It supports three types of relationships:

#### 1. OWNS Relationships (Owner References)

Extracts ownership relationships from `metadata.ownerReferences`:
- Deployment → ReplicaSet
- ReplicaSet → Pod
- Job → Pod
- StatefulSet → Pod

**Example:**
```go
pod := kubeview.KubernetesResource{
    Metadata: kubeview.ObjectMeta{
        UID: "pod-123",
        OwnerReferences: []json.RawMessage{
            json.RawMessage(`{"uid": "rs-456", "kind": "ReplicaSet"}`),
        },
    },
}
// Creates: Pod (pod-123) --OWNS--> ReplicaSet (rs-456)
```

#### 2. SELECTS Relationships (Service Selectors)

Extracts selector relationships from Service resources:
- Service → Pod (based on label matching)

**Requirements:**
- Service and Pod must be in the same namespace
- All selector labels must match Pod labels

**Example:**
```go
service := kubeview.KubernetesResource{
    Kind: "Service",
    Metadata: kubeview.ObjectMeta{
        UID: "svc-789",
        Namespace: "default",
    },
    Spec: json.RawMessage(`{"selector": {"app": "nginx"}}`),
}

pod := kubeview.KubernetesResource{
    Kind: "Pod",
    Metadata: kubeview.ObjectMeta{
        UID: "pod-123",
        Namespace: "default",
        Labels: map[string]string{"app": "nginx"},
    },
}
// Creates: Service (svc-789) --SELECTS--> Pod (pod-123)
```

#### 3. MOUNTS Relationships (Volume Mounts)

Extracts volume mount relationships from Pod resources:
- Pod → ConfigMap
- Pod → Secret

**Requirements:**
- Pod and ConfigMap/Secret must be in the same namespace
- ConfigMap/Secret must exist in the resource index

**Example:**
```go
pod := kubeview.KubernetesResource{
    Kind: "Pod",
    Metadata: kubeview.ObjectMeta{
        UID: "pod-123",
        Namespace: "default",
    },
    Spec: json.RawMessage(`{
        "volumes": [
            {"name": "config", "configMap": {"name": "app-config"}},
            {"name": "secret", "secret": {"secretName": "app-secret"}}
        ]
    }`),
}
// Creates:
// - Pod (pod-123) --MOUNTS--> ConfigMap (cm-456)
// - Pod (pod-123) --MOUNTS--> Secret (secret-789)
```

## Usage

### Basic Usage

```go
import "kube-kg/internal/graph"

// Convert resource to node
node := graph.KubernetesResourceToNode(resource)

// Extract relationships (backward compatible API)
relationships := graph.ExtractRelationships(resource, allResources)

// Extract relationships from all resources
allRelationships := graph.ExtractRelationshipsFromResources(allResources)
```

### Advanced Usage

```go
// Create extractor with resource index
extractor := graph.NewRelationshipExtractor(allResources)

// Extract all relationships from a single resource
relationships := extractor.ExtractAll(resource)

// Extract specific relationship types
ownsRels := extractor.extractOwnerReferences(resource)
selectsRels := extractor.extractServiceSelectors(resource)
mountsRels := extractor.extractVolumeMounts(resource)

// Validate relationships
for _, rel := range relationships {
    if err := graph.ValidateRelationship(rel); err != nil {
        log.Printf("Invalid relationship: %v", err)
    }
}
```

## Namespace Isolation

The relationship extractor respects Kubernetes namespace boundaries:

- **SELECTS relationships**: Service can only select Pods in the same namespace
- **MOUNTS relationships**: Pod can only mount ConfigMaps/Secrets in the same namespace
- **OWNS relationships**: No namespace restriction (owner references are cross-namespace safe)

## Performance Considerations

### Resource Indexing

The `RelationshipExtractor` builds an in-memory index of resources by UID for efficient lookups:

```go
extractor := NewRelationshipExtractor(resources)
// Index is built once, used for all relationship extractions
```

### Batch Processing

For large clusters, use batch processing:

```go
// Process resources in batches
const batchSize = 100
for i := 0; i < len(resources); i += batchSize {
    end := min(i+batchSize, len(resources))
    batch := resources[i:end]
    
    relationships := ExtractRelationshipsFromResources(batch)
    // Process relationships...
}
```

## Testing

The package includes comprehensive tests:

- **Unit tests**: Test individual extraction methods
- **Integration tests**: Test complete Kubernetes scenarios
- **Edge case tests**: Test error handling and boundary conditions

Run tests:
```bash
go test -v ./internal/graph/...
```

## Requirements Mapping

This implementation satisfies the following requirements from the Neptune migration spec:

- **Requirement 2.1.3.3**: Handle owner references (Deployment → ReplicaSet → Pod)
- **Requirement 2.1.3.4**: Handle service selectors (Service → Pod)
- **Requirement 2.1.3.5**: Handle volume mounts (Pod → ConfigMap/Secret)

## Future Enhancements

Potential future enhancements include:

1. **Custom Resource Relationships**: Extract relationships from CRDs
2. **Configurable Extraction Rules**: Allow custom relationship patterns
3. **Relationship Metadata**: Add properties to relationships (e.g., mount path, selector details)
4. **Performance Optimization**: Parallel extraction for large resource sets
5. **Relationship Validation**: Detect and report invalid relationships

## See Also

- [Neptune Migration Design](../../.kiro/specs/neptune-migration/design.md)
- [Neptune Migration Requirements](../../.kiro/specs/neptune-migration/requirements.md)
- [Neptune Client Implementation](../neptune/README.md)
