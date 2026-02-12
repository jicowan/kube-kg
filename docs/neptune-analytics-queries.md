# Neptune Analytics Query Examples

## Overview

This document provides example openCypher queries for common use cases with Neptune Analytics. Neptune Analytics is optimized for complex graph queries and graph RAG (Retrieval-Augmented Generation) applications.

## Prerequisites

- Neptune Analytics graph created and populated
- Data exported from Neptune database to Analytics
- Neptune Analytics endpoint configured
- IAM permissions for Neptune Analytics

## Query Basics

### Connection

```python
import boto3

client = boto3.client('neptune-graph', region_name='us-west-2')

response = client.execute_query(
    graphIdentifier='kube-kg-analytics',
    queryString='MATCH (n) RETURN count(n) as nodeCount',
    language='OPEN_CYPHER'
)
```

### Query Syntax

Neptune Analytics uses openCypher query language:

```cypher
// Basic pattern matching
MATCH (n:Pod)
WHERE n.namespace = 'production'
RETURN n.name, n.status

// Relationship traversal
MATCH (d:Deployment)-[:OWNS]->(rs:ReplicaSet)-[:OWNS]->(p:Pod)
RETURN d.name, rs.name, p.name

// Aggregation
MATCH (n:Pod)
WHERE n.namespace = 'production'
RETURN count(n) as podCount
```

## Common Use Cases

### 1. Resource Inventory

#### Count Resources by Type

```cypher
// Count all resource types
MATCH (n)
RETURN n.kind as resourceType, count(n) as count
ORDER BY count DESC
```

#### List All Namespaces with Resource Counts

```cypher
// Resources per namespace
MATCH (n)
WHERE n.namespace IS NOT NULL
RETURN n.namespace as namespace, 
       n.kind as resourceType, 
       count(n) as count
ORDER BY namespace, count DESC
```

#### Find Resources by Label

```cypher
// Find all resources with specific label
MATCH (n)
WHERE n.`label.app` = 'nginx'
RETURN n.kind, n.name, n.namespace
```

### 2. Ownership and Dependencies

#### Find Complete Ownership Chain

```cypher
// Find all resources owned by a Deployment
MATCH path = (d:Deployment {name: 'nginx-deployment'})-[:OWNS*]->(resource)
WHERE d.namespace = 'production'
RETURN d.name as deployment,
       [node in nodes(path) | node.kind + ':' + node.name] as ownershipChain
```

#### Find Root Owners

```cypher
// Find resources with no owners (root resources)
MATCH (n)
WHERE NOT (n)<-[:OWNS]-()
  AND n.namespace = 'production'
RETURN n.kind, n.name
ORDER BY n.kind, n.name
```

#### Find Orphaned Resources

```cypher
// Find Pods without owner references
MATCH (p:Pod)
WHERE NOT (p)<-[:OWNS]-()
  AND p.namespace = 'production'
RETURN p.name, p.namespace, p.`status.phase`
```

### 3. Service Discovery

#### Find Service Endpoints

```cypher
// Find all Pods behind a Service
MATCH (s:Service {name: 'nginx-service'})-[:SELECTS]->(p:Pod)
WHERE s.namespace = 'production'
RETURN s.name as service,
       p.name as pod,
       p.`status.podIP` as podIP,
       p.`status.phase` as status
```

#### Find Services Exposing Pods

```cypher
// Find all Services selecting a specific Pod
MATCH (s:Service)-[:SELECTS]->(p:Pod {name: 'nginx-pod-abc123'})
WHERE p.namespace = 'production'
RETURN s.name as service,
       s.`spec.type` as serviceType,
       s.`spec.clusterIP` as clusterIP
```

#### Map Service to Deployment

```cypher
// Find Deployment behind a Service
MATCH (s:Service)-[:SELECTS]->(p:Pod)<-[:OWNS*]-(d:Deployment)
WHERE s.name = 'nginx-service'
  AND s.namespace = 'production'
RETURN DISTINCT d.name as deployment,
       d.`spec.replicas` as desiredReplicas,
       count(p) as actualPods
```

### 4. Node and Scheduling

#### Find Node Workload Distribution

```cypher
// Count Pods per Node
MATCH (n:Node)<-[:SCHEDULES]-(p:Pod)
RETURN n.name as node,
       count(p) as podCount,
       n.`status.capacity.cpu` as cpuCapacity,
       n.`status.capacity.memory` as memoryCapacity
ORDER BY podCount DESC
```

#### Find Pods on Specific Node

```cypher
// List all Pods on a Node
MATCH (n:Node {name: 'ip-10-0-1-100.ec2.internal'})<-[:SCHEDULES]-(p:Pod)
RETURN p.name as pod,
       p.namespace as namespace,
       p.`status.phase` as status
ORDER BY p.namespace, p.name
```

#### Find Nodes with High Pod Density

```cypher
// Nodes with most Pods
MATCH (n:Node)<-[:SCHEDULES]-(p:Pod)
WITH n, count(p) as podCount
WHERE podCount > 50
RETURN n.name as node,
       podCount,
       n.`status.capacity.cpu` as cpu,
       n.`status.capacity.memory` as memory
ORDER BY podCount DESC
```

### 5. Configuration and Secrets

#### Find ConfigMap Usage

```cypher
// Find all Pods using a ConfigMap
MATCH (cm:ConfigMap {name: 'app-config'})<-[:MOUNTS]-(p:Pod)
WHERE cm.namespace = 'production'
RETURN p.name as pod,
       p.namespace as namespace,
       p.`status.phase` as status
```

#### Find Secret Usage

```cypher
// Find all Pods using a Secret
MATCH (s:Secret {name: 'db-credentials'})<-[:MOUNTS]-(p:Pod)
WHERE s.namespace = 'production'
RETURN p.name as pod,
       p.`spec.serviceAccountName` as serviceAccount
```

#### Find Unused ConfigMaps

```cypher
// ConfigMaps not mounted by any Pod
MATCH (cm:ConfigMap)
WHERE NOT (cm)<-[:MOUNTS]-(:Pod)
  AND cm.namespace = 'production'
RETURN cm.name as configMap,
       cm.creationTimestamp as created
ORDER BY created
```

### 6. Security and RBAC

#### Find ServiceAccount Usage

```cypher
// Find all Pods using a ServiceAccount
MATCH (sa:ServiceAccount {name: 'app-sa'})<-[:REFERENCES]-(p:Pod)
WHERE sa.namespace = 'production'
RETURN p.name as pod,
       p.`status.phase` as status
```

#### Find Role Bindings

```cypher
// Find all RoleBindings for a Role
MATCH (rb:RoleBinding)-[:BINDS]->(r:Role {name: 'pod-reader'})
WHERE r.namespace = 'production'
RETURN rb.name as roleBinding,
       rb.namespace as namespace
```

#### Find ClusterRole Bindings

```cypher
// Find all ClusterRoleBindings for a ClusterRole
MATCH (crb:ClusterRoleBinding)-[:BINDS]->(cr:ClusterRole {name: 'cluster-admin'})
RETURN crb.name as clusterRoleBinding
```

### 7. Ingress and Routing

#### Find Ingress Routes

```cypher
// Find all Services exposed by an Ingress
MATCH (i:Ingress {name: 'main-ingress'})-[:ROUTES_TO]->(s:Service)
WHERE i.namespace = 'production'
RETURN i.name as ingress,
       s.name as service,
       s.`spec.type` as serviceType
```

#### Find Ingress to Pod Path

```cypher
// Complete path from Ingress to Pods
MATCH path = (i:Ingress)-[:ROUTES_TO]->(s:Service)-[:SELECTS]->(p:Pod)
WHERE i.name = 'main-ingress'
  AND i.namespace = 'production'
RETURN i.name as ingress,
       s.name as service,
       p.name as pod,
       p.`status.podIP` as podIP
```

### 8. Network Policies

#### Find Pods Affected by NetworkPolicy

```cypher
// Find all Pods selected by a NetworkPolicy
MATCH (np:NetworkPolicy {name: 'deny-all'})-[:APPLIES_TO]->(p:Pod)
WHERE np.namespace = 'production'
RETURN p.name as pod,
       p.`label.app` as app
```

#### Find NetworkPolicies for Pod

```cypher
// Find all NetworkPolicies affecting a Pod
MATCH (np:NetworkPolicy)-[:APPLIES_TO]->(p:Pod {name: 'nginx-pod-abc123'})
WHERE p.namespace = 'production'
RETURN np.name as networkPolicy,
       np.namespace as namespace
```

### 9. Custom Resources

#### Find CRD Instances

```cypher
// Find all instances of a CRD
MATCH (cr)-[:INSTANCE_OF]->(crd:CustomResourceDefinition)
WHERE crd.`spec.names.kind` = 'Certificate'
RETURN cr.name as certificate,
       cr.namespace as namespace,
       cr.apiVersion as apiVersion
```

#### Find Certificate Dependencies

```cypher
// Find Secrets created by Certificates (cert-manager)
MATCH (cert)-[:INSTANCE_OF]->(crd:CustomResourceDefinition)
WHERE crd.`spec.names.kind` = 'Certificate'
MATCH (cert)-[:CREATES]->(s:Secret)
RETURN cert.name as certificate,
       cert.namespace as namespace,
       s.name as secret
```

#### Find Issuer Usage

```cypher
// Find all Certificates using an Issuer
MATCH (cert)-[:USES]->(issuer)
WHERE issuer.kind IN ['Issuer', 'ClusterIssuer']
  AND issuer.name = 'letsencrypt-prod'
RETURN cert.name as certificate,
       cert.namespace as namespace,
       issuer.kind as issuerType
```

### 10. Troubleshooting

#### Find Failed Pods

```cypher
// Find all Pods in Failed state
MATCH (p:Pod)
WHERE p.`status.phase` = 'Failed'
RETURN p.name as pod,
       p.namespace as namespace,
       p.creationTimestamp as created
ORDER BY created DESC
LIMIT 20
```

#### Find Pending Pods

```cypher
// Find Pods stuck in Pending state
MATCH (p:Pod)
WHERE p.`status.phase` = 'Pending'
RETURN p.name as pod,
       p.namespace as namespace,
       p.creationTimestamp as created
ORDER BY created
```

#### Find Pods Without Nodes

```cypher
// Find Pods not scheduled to any Node
MATCH (p:Pod)
WHERE NOT (p)-[:SCHEDULES]->(:Node)
  AND p.`status.phase` <> 'Succeeded'
RETURN p.name as pod,
       p.namespace as namespace,
       p.`status.phase` as status
```

#### Find Deployment Scaling Issues

```cypher
// Find Deployments with replica mismatches
MATCH (d:Deployment)
WHERE d.`spec.replicas` <> d.`status.readyReplicas`
RETURN d.name as deployment,
       d.namespace as namespace,
       d.`spec.replicas` as desired,
       d.`status.readyReplicas` as ready,
       d.`status.replicas` as current
```

## Graph RAG Patterns

### Vector Search Integration

Neptune Analytics supports vector search for semantic queries:

```cypher
// Find similar resources using vector embeddings
CALL neptune.algo.vectors.topKByNode(
  'resource-uid',
  {
    topK: 10,
    vectorProperty: 'embedding'
  }
)
YIELD node, score
RETURN node.kind as kind,
       node.name as name,
       node.namespace as namespace,
       score
ORDER BY score DESC
```

### Semantic Resource Discovery

```cypher
// Find resources semantically similar to a query
CALL neptune.algo.vectors.topKByVector(
  [0.1, 0.2, ..., 0.9],  // Query embedding vector
  {
    topK: 10,
    vectorProperty: 'embedding'
  }
)
YIELD node, score
RETURN node.kind as kind,
       node.name as name,
       node.namespace as namespace,
       node.`annotation.description` as description,
       score
ORDER BY score DESC
```

### Context Retrieval for RAG

```cypher
// Get full context for a resource (for LLM prompt)
MATCH (n {uid: 'resource-uid'})
OPTIONAL MATCH (n)-[r]->(related)
RETURN n as resource,
       collect({
         relationship: type(r),
         target: {
           kind: related.kind,
           name: related.name,
           namespace: related.namespace
         }
       }) as relationships
```

## Performance Optimization

### Use Indexes

Neptune Analytics automatically indexes:
- Node labels (kinds)
- Property keys
- Relationship types

Leverage these in WHERE clauses:

```cypher
// Good: Uses index on kind
MATCH (p:Pod)
WHERE p.namespace = 'production'
RETURN p

// Less optimal: Scans all nodes
MATCH (n)
WHERE n.kind = 'Pod' AND n.namespace = 'production'
RETURN n
```

### Limit Result Sets

Always use LIMIT for large result sets:

```cypher
// Limit results
MATCH (p:Pod)
RETURN p.name, p.namespace
LIMIT 100
```

### Use EXPLAIN for Query Planning

```cypher
// Analyze query execution plan
EXPLAIN MATCH (d:Deployment)-[:OWNS*]->(p:Pod)
WHERE d.namespace = 'production'
RETURN d.name, count(p)
```

### Optimize Relationship Traversal

```cypher
// Good: Specific relationship types
MATCH (d:Deployment)-[:OWNS]->(rs:ReplicaSet)-[:OWNS]->(p:Pod)
RETURN d, rs, p

// Less optimal: Any relationship
MATCH (d:Deployment)-[*2]->(p:Pod)
RETURN d, p
```

## Aggregation and Analytics

### Resource Statistics

```cypher
// Comprehensive cluster statistics
MATCH (n)
RETURN n.kind as resourceType,
       count(n) as total,
       count(DISTINCT n.namespace) as namespaceCount,
       collect(DISTINCT n.namespace)[0..5] as sampleNamespaces
ORDER BY total DESC
```

### Namespace Resource Distribution

```cypher
// Resource distribution across namespaces
MATCH (n)
WHERE n.namespace IS NOT NULL
WITH n.namespace as ns, n.kind as kind, count(n) as count
RETURN ns as namespace,
       collect({type: kind, count: count}) as resources,
       sum(count) as totalResources
ORDER BY totalResources DESC
```

### Deployment Health Summary

```cypher
// Health status of all Deployments
MATCH (d:Deployment)
RETURN d.namespace as namespace,
       d.name as deployment,
       d.`spec.replicas` as desired,
       d.`status.readyReplicas` as ready,
       CASE
         WHEN d.`spec.replicas` = d.`status.readyReplicas` THEN 'Healthy'
         WHEN d.`status.readyReplicas` = 0 THEN 'Critical'
         ELSE 'Degraded'
       END as health
ORDER BY health, namespace, deployment
```

## Advanced Patterns

### Shortest Path

```cypher
// Find shortest path between two resources
MATCH path = shortestPath(
  (source {uid: 'source-uid'})-[*]-(target {uid: 'target-uid'})
)
RETURN [node in nodes(path) | node.kind + ':' + node.name] as path,
       length(path) as pathLength
```

### Connected Components

```cypher
// Find isolated resource groups
CALL neptune.algo.connectedComponents()
YIELD nodeId, componentId
MATCH (n {uid: nodeId})
RETURN componentId,
       collect({kind: n.kind, name: n.name}) as resources,
       count(n) as size
ORDER BY size DESC
LIMIT 10
```

### PageRank for Important Resources

```cypher
// Find most referenced resources
CALL neptune.algo.pageRank()
YIELD nodeId, score
MATCH (n {uid: nodeId})
RETURN n.kind as kind,
       n.name as name,
       n.namespace as namespace,
       score
ORDER BY score DESC
LIMIT 20
```

## References

- [Neptune Analytics Documentation](https://docs.aws.amazon.com/neptune-analytics/)
- [openCypher Query Language](https://opencypher.org/)
- [Neptune Analytics Graph Algorithms](https://docs.aws.amazon.com/neptune-analytics/latest/userguide/neptune-analytics-algorithms.html)
- [Graph RAG Patterns](https://docs.aws.amazon.com/neptune-analytics/latest/userguide/neptune-analytics-vector-search.html)

