# Neptune Deployment Guide

## Overview

This guide provides step-by-step instructions for deploying kube-kg with AWS Neptune as the graph database backend.

## Prerequisites

- AWS Neptune cluster provisioned and accessible
- EKS cluster with network access to Neptune
- kubectl configured for your EKS cluster
- Helm 3.x installed
- AWS CLI configured

## Neptune Cluster Prerequisites

### 1. Neptune Cluster Setup

Ensure your Neptune cluster meets these requirements:

- **Engine Version**: Neptune 1.2.1.0 or later (for mergeV/mergeE support)
- **Instance Type**: Appropriate for your workload (e.g., db.r5.large for production)
- **VPC Configuration**: Same VPC as EKS cluster or VPC peering configured
- **Security Groups**: Allow inbound traffic from EKS cluster on port 8182

### 2. Network Connectivity Verification

Test connectivity from your EKS cluster to Neptune:

```bash
# Deploy a test pod
kubectl run neptune-test \
  --image=curlimages/curl:latest \
  --rm -it --restart=Never \
  -- sh -c "curl -v http://<neptune-endpoint>:8182/status"
```

Expected output should show HTTP 200 OK response.

### 3. Security Group Configuration

Ensure the Neptune security group allows inbound traffic:

```bash
# Get Neptune security group ID
NEPTUNE_SG=$(aws neptune describe-db-clusters \
  --db-cluster-identifier <cluster-id> \
  --query 'DBClusters[0].VpcSecurityGroups[0].VpcSecurityGroupId' \
  --output text)

# Get EKS cluster security group
EKS_SG=$(aws eks describe-cluster \
  --name <cluster-name> \
  --query 'cluster.resourcesVpcConfig.clusterSecurityGroupId' \
  --output text)

# Add ingress rule
aws ec2 authorize-security-group-ingress \
  --group-id $NEPTUNE_SG \
  --protocol tcp \
  --port 8182 \
  --source-group $EKS_SG
```

## IAM Role and Policy Setup

### 1. Create IAM Policy for Neptune Access

Create a file `neptune-policy.json`:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "NeptuneReadWrite",
      "Effect": "Allow",
      "Action": [
        "neptune-db:ReadDataViaQuery",
        "neptune-db:WriteDataViaQuery",
        "neptune-db:DeleteDataViaQuery",
        "neptune-db:connect"
      ],
      "Resource": "arn:aws:neptune-db:${AWS_REGION}:${AWS_ACCOUNT_ID}:cluster-${NEPTUNE_CLUSTER_ID}/*"
    },
    {
      "Sid": "NeptuneDescribe",
      "Effect": "Allow",
      "Action": [
        "neptune-db:GetQueryStatus",
        "neptune-db:CancelQuery"
      ],
      "Resource": "arn:aws:neptune-db:${AWS_REGION}:${AWS_ACCOUNT_ID}:cluster-${NEPTUNE_CLUSTER_ID}/*"
    }
  ]
}
```

Replace placeholders:
- `${AWS_REGION}`: Your AWS region (e.g., us-west-2)
- `${AWS_ACCOUNT_ID}`: Your AWS account ID
- `${NEPTUNE_CLUSTER_ID}`: Your Neptune cluster resource ID

Create the policy:

```bash
aws iam create-policy \
  --policy-name KubeKGNeptuneAccess \
  --policy-document file://neptune-policy.json \
  --description "Policy for kube-kg service to access Neptune"
```

### 2. Create IAM Role for Service Account (IRSA)

Create a trust policy file `trust-policy.json`:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {
        "Federated": "arn:aws:iam::${AWS_ACCOUNT_ID}:oidc-provider/${OIDC_PROVIDER}"
      },
      "Action": "sts:AssumeRoleWithWebIdentity",
      "Condition": {
        "StringEquals": {
          "${OIDC_PROVIDER}:sub": "system:serviceaccount:${NAMESPACE}:kube-kg",
          "${OIDC_PROVIDER}:aud": "sts.amazonaws.com"
        }
      }
    }
  ]
}
```

Get your OIDC provider:

```bash
aws eks describe-cluster \
  --name <cluster-name> \
  --query "cluster.identity.oidc.issuer" \
  --output text | sed 's|https://||'
```

Create the role:

```bash
aws iam create-role \
  --role-name KubeKGNeptuneRole \
  --assume-role-policy-document file://trust-policy.json \
  --description "IAM role for kube-kg service to access Neptune"
```

### 3. Attach Policy to Role

```bash
aws iam attach-role-policy \
  --role-name KubeKGNeptuneRole \
  --policy-arn arn:aws:iam::${AWS_ACCOUNT_ID}:policy/KubeKGNeptuneAccess
```

### 4. Example Policies

#### Minimal Policy (Read-Only)

For read-only access (query API only):

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "neptune-db:ReadDataViaQuery",
        "neptune-db:connect"
      ],
      "Resource": "arn:aws:neptune-db:*:*:cluster-*/*"
    }
  ]
}
```

#### Full Access Policy

For development/testing with full access:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "neptune-db:*"
      ],
      "Resource": "arn:aws:neptune-db:*:*:cluster-*/*"
    }
  ]
}
```

#### Production Policy (Recommended)

For production with least privilege:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "NeptuneDataAccess",
      "Effect": "Allow",
      "Action": [
        "neptune-db:ReadDataViaQuery",
        "neptune-db:WriteDataViaQuery",
        "neptune-db:DeleteDataViaQuery",
        "neptune-db:connect"
      ],
      "Resource": [
        "arn:aws:neptune-db:us-west-2:123456789012:cluster-XXXXX/*"
      ]
    },
    {
      "Sid": "NeptuneQueryManagement",
      "Effect": "Allow",
      "Action": [
        "neptune-db:GetQueryStatus",
        "neptune-db:CancelQuery"
      ],
      "Resource": [
        "arn:aws:neptune-db:us-west-2:123456789012:cluster-XXXXX/*"
      ]
    }
  ]
}
```

## Helm Chart Configuration

### 1. Update values.yaml

Create a `values-neptune.yaml` file:

```yaml
# Neptune configuration
neptune:
  enabled: true
  endpoint: "<neptune-cluster-endpoint>"
  port: 8182
  region: "us-west-2"
  enableIAMAuth: true
  maxConnections: 10
  connectionTimeout: 30s
  queryTimeout: 60s
  retryAttempts: 3
  retryBackoff: 1s

# AWS configuration
aws:
  region: "us-west-2"

# Service account configuration
serviceAccount:
  create: true
  annotations:
    eks.amazonaws.com/role-arn: "arn:aws:iam::${AWS_ACCOUNT_ID}:role/KubeKGNeptuneRole"
  name: "kube-kg"

# Environment variables
env:
  - name: GRAPH_DB_TYPE
    value: "neptune"
  - name: NEPTUNE_ENDPOINT
    value: "<neptune-cluster-endpoint>"
  - name: NEPTUNE_PORT
    value: "8182"
  - name: AWS_REGION
    value: "us-west-2"
  - name: ENABLE_IAM_AUTH
    value: "true"

# KubeView configuration (unchanged)
kubeview:
  endpoint: "http://kubeview-api:8080"
```

### 2. Deploy with Helm

```bash
# Add the repository (if using a chart repository)
helm repo add kube-kg https://your-repo-url
helm repo update

# Install
helm install kube-kg ./charts/kube-kg \
  --namespace kube-kg \
  --create-namespace \
  --values values-neptune.yaml

# Or upgrade existing installation
helm upgrade kube-kg ./charts/kube-kg \
  --namespace kube-kg \
  --values values-neptune.yaml
```

### 3. Verify Deployment

```bash
# Check pod status
kubectl get pods -n kube-kg

# Check logs
kubectl logs -n kube-kg -l app=kube-kg --tail=100

# Check service account annotation
kubectl get sa kube-kg -n kube-kg -o yaml | grep eks.amazonaws.com/role-arn
```

## Configuration Options

### Environment Variables

| Variable | Description | Default | Required |
|----------|-------------|---------|----------|
| `GRAPH_DB_TYPE` | Database type (neptune or neo4j) | neptune | Yes |
| `NEPTUNE_ENDPOINT` | Neptune cluster endpoint | - | Yes |
| `NEPTUNE_PORT` | Neptune port | 8182 | No |
| `AWS_REGION` | AWS region | - | Yes |
| `ENABLE_IAM_AUTH` | Enable IAM authentication | true | No |
| `MAX_CONNECTIONS` | Connection pool size | 10 | No |
| `CONNECTION_TIMEOUT` | Connection timeout | 30s | No |
| `QUERY_TIMEOUT` | Query timeout | 60s | No |
| `RETRY_ATTEMPTS` | Number of retry attempts | 3 | No |
| `RETRY_BACKOFF` | Retry backoff duration | 1s | No |

### CRD/CR Configuration

```yaml
# Enable CRD/CR support
crd:
  enabled: true
  syncMode: "all"  # all, whitelist, blacklist
  whitelist: []
  blacklist: []
  batchSize: 50
  concurrency: 5

# Relationship extraction
relationships:
  autoDetect: true
  configFile: "/config/cr-relationship-rules.yaml"
```

### Field Description Configuration (Optional)

```yaml
# Field descriptions
fieldDescriptions:
  enabled: false
  source: "openapi"  # openapi or embedded
  cacheTTL: "1h"
  storagePattern: "property"  # property or metadata-vertex
```

## Troubleshooting

### Connection Issues

**Problem**: Service cannot connect to Neptune

**Solutions**:
1. Verify security group rules allow traffic from EKS
2. Check VPC configuration and routing
3. Verify Neptune endpoint is correct
4. Test connectivity from a pod in the cluster

```bash
kubectl run -it --rm debug --image=curlimages/curl --restart=Never \
  -- curl -v http://<neptune-endpoint>:8182/status
```

### IAM Authentication Issues

**Problem**: IAM authentication fails

**Solutions**:
1. Verify service account has correct annotation
2. Check IAM role trust policy includes correct OIDC provider
3. Verify IAM policy has correct permissions
4. Check pod has AWS credentials mounted

```bash
# Check service account
kubectl describe sa kube-kg -n kube-kg

# Check pod environment
kubectl exec -it <pod-name> -n kube-kg -- env | grep AWS
```

### Query Timeout Issues

**Problem**: Queries timeout

**Solutions**:
1. Increase `QUERY_TIMEOUT` environment variable
2. Optimize queries to use indexes
3. Check Neptune instance size is appropriate
4. Review CloudWatch metrics for Neptune performance

### High Memory Usage

**Problem**: Service uses too much memory

**Solutions**:
1. Reduce `MAX_CONNECTIONS` pool size
2. Disable field descriptions if enabled
3. Reduce CRD batch size
4. Increase pod memory limits

## Monitoring and Observability

### CloudWatch Metrics

Monitor these Neptune metrics:
- `GremlinRequestsPerSec` - Query throughput
- `GremlinWebSocketOpenConnections` - Active connections
- `MainRequestQueuePendingRequests` - Queue depth
- `CPUUtilization` - CPU usage
- `VolumeBytesUsed` - Storage usage

### Service Metrics

The service exposes Prometheus metrics at `/metrics`:
- `neptune_connection_pool_size` - Connection pool size
- `neptune_connection_pool_active` - Active connections
- `neptune_operation_duration_seconds` - Operation latency
- `neptune_operation_errors_total` - Operation errors
- `neptune_query_duration_seconds` - Query latency

### Health Checks

Check service health:

```bash
kubectl port-forward -n kube-kg svc/kube-kg 8080:8080
curl http://localhost:8080/health
```

Expected response:
```json
{
  "status": "healthy",
  "components": {
    "kubeview": "healthy",
    "neptune": "healthy"
  }
}
```

## Neptune Analytics Integration

For advanced graph queries and RAG applications, integrate with Neptune Analytics:

### 1. Create Neptune Analytics Graph

```bash
aws neptune-graph create-graph \
  --graph-name kube-kg-analytics \
  --provisioned-memory 128 \
  --public-connectivity false \
  --vector-search-configuration '{"dimension": 1536}'
```

### 2. Export Data from Neptune to Analytics

```bash
aws neptune-graph create-graph-using-import-task \
  --graph-name kube-kg-analytics \
  --source s3://your-bucket/neptune-export/ \
  --format NTRIPLES
```

### 3. Query with openCypher

Neptune Analytics supports openCypher for complex queries:

```cypher
// Find all pods and their dependencies
MATCH (d:Deployment)-[:OWNS]->(rs:ReplicaSet)-[:OWNS]->(p:Pod)
WHERE d.namespace = 'production'
RETURN d.name, rs.name, p.name, p.status
```

## Security Best Practices

1. **Use IAM Authentication**: Always enable IAM auth in production
2. **Least Privilege**: Grant only necessary permissions
3. **Network Isolation**: Keep Neptune in private subnets
4. **Encryption**: Enable encryption at rest and in transit
5. **Audit Logging**: Enable CloudTrail for Neptune API calls
6. **Regular Updates**: Keep Neptune engine version up to date
7. **Query Validation**: Use query API security features to block destructive operations

## Rollback Procedure

If you need to rollback to Neo4j:

1. Update values.yaml:
```yaml
env:
  - name: GRAPH_DB_TYPE
    value: "neo4j"
```

2. Upgrade deployment:
```bash
helm upgrade kube-kg ./charts/kube-kg \
  --namespace kube-kg \
  --values values-neo4j.yaml
```

3. Verify service connects to Neo4j:
```bash
kubectl logs -n kube-kg -l app=kube-kg --tail=100 | grep "Connected to"
```

## References

- [Neptune Documentation](https://docs.aws.amazon.com/neptune/)
- [Neptune Gremlin Reference](https://docs.aws.amazon.com/neptune/latest/userguide/access-graph-gremlin.html)
- [Neptune IAM Authentication](https://docs.aws.amazon.com/neptune/latest/userguide/iam-auth.html)
- [Neptune Best Practices](https://docs.aws.amazon.com/neptune/latest/userguide/best-practices.html)
- [EKS IRSA Documentation](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html)
