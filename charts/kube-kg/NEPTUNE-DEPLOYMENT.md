# Deploying kube-kg with AWS Neptune

This guide explains how to deploy kube-kg with AWS Neptune as the graph database backend.

## Prerequisites

1. **EKS Cluster** with IRSA (IAM Roles for Service Accounts) enabled
2. **Neptune Cluster** in the same VPC as your EKS cluster
3. **Network Connectivity** between EKS and Neptune (security groups configured)
4. **IAM Role** with Neptune access permissions

## Step 1: Create IAM Role for Neptune Access

Create an IAM policy with Neptune permissions:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Action": [
        "neptune-db:ReadDataViaQuery",
        "neptune-db:WriteDataViaQuery",
        "neptune-db:connect"
      ],
      "Resource": "arn:aws:neptune-db:REGION:ACCOUNT_ID:cluster-CLUSTER_ID/*"
    }
  ]
}
```

Create an IAM role with trust relationship for IRSA:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Effect": "Allow",
      "Principal": {
        "Federated": "arn:aws:iam::ACCOUNT_ID:oidc-provider/oidc.eks.REGION.amazonaws.com/id/OIDC_ID"
      },
      "Action": "sts:AssumeRoleWithWebIdentity",
      "Condition": {
        "StringEquals": {
          "oidc.eks.REGION.amazonaws.com/id/OIDC_ID:sub": "system:serviceaccount:NAMESPACE:kube-kg-serviceaccount",
          "oidc.eks.REGION.amazonaws.com/id/OIDC_ID:aud": "sts.amazonaws.com"
        }
      }
    }
  ]
}
```

Using AWS CLI:

```bash
# Create the policy
aws iam create-policy \
  --policy-name kube-kg-neptune-policy \
  --policy-document file://neptune-policy.json

# Create the role with trust relationship
aws iam create-role \
  --role-name kube-kg-neptune-access \
  --assume-role-policy-document file://trust-policy.json

# Attach the policy to the role
aws iam attach-role-policy \
  --role-name kube-kg-neptune-access \
  --policy-arn arn:aws:iam::ACCOUNT_ID:policy/kube-kg-neptune-policy
```

## Step 2: Configure Network Access

Ensure your Neptune security group allows inbound traffic from your EKS cluster:

```bash
# Get your EKS cluster security group
EKS_SG=$(aws eks describe-cluster \
  --name YOUR_CLUSTER_NAME \
  --query 'cluster.resourcesVpcConfig.clusterSecurityGroupId' \
  --output text)

# Get your Neptune security group
NEPTUNE_SG=$(aws neptune describe-db-clusters \
  --db-cluster-identifier YOUR_NEPTUNE_CLUSTER \
  --query 'DBClusters[0].VpcSecurityGroups[0].VpcSecurityGroupId' \
  --output text)

# Add ingress rule to Neptune security group
aws ec2 authorize-security-group-ingress \
  --group-id $NEPTUNE_SG \
  --protocol tcp \
  --port 8182 \
  --source-group $EKS_SG
```

## Step 3: Get Neptune Endpoint

```bash
aws neptune describe-db-clusters \
  --db-cluster-identifier YOUR_NEPTUNE_CLUSTER \
  --query 'DBClusters[0].Endpoint' \
  --output text
```

## Step 4: Update Helm Values

Edit `values-neptune.yaml` with your configuration:

```yaml
graphDB:
  type: neptune

neptune:
  endpoint: "YOUR_NEPTUNE_ENDPOINT"  # From Step 3
  port: 8182
  region: "us-west-2"  # Your AWS region
  iam:
    enabled: true
    roleArn: "arn:aws:iam::ACCOUNT_ID:role/kube-kg-neptune-access"  # From Step 1
  maxConnections: 10
  retryAttempts: 3

neo4j:
  enabled: false  # Disable Neo4j when using Neptune
```

## Step 5: Deploy with Helm

```bash
# Add the repository (if using a Helm repo)
# helm repo add kube-kg https://your-repo-url
# helm repo update

# Install from local chart
helm install kube-kg ./charts/kube-kg \
  -f charts/kube-kg/values-neptune.yaml \
  --namespace kube-kg \
  --create-namespace

# Or upgrade existing installation
helm upgrade kube-kg ./charts/kube-kg \
  -f charts/kube-kg/values-neptune.yaml \
  --namespace kube-kg
```

## Step 6: Verify Deployment

Check that the pods are running:

```bash
kubectl get pods -n kube-kg
```

Check the logs:

```bash
kubectl logs -n kube-kg deployment/kube-kg -f
```

You should see log messages indicating successful Neptune connection:

```
{"level":"info","msg":"Configuration loaded successfully","graph_db_type":"neptune"}
{"level":"info","msg":"Neptune client initialized successfully","endpoint":"YOUR_NEPTUNE_ENDPOINT"}
```

Check the health endpoint:

```bash
kubectl port-forward -n kube-kg svc/kube-kg 8080:80
curl http://localhost:8080/health
```

Expected response:

```json
{
  "kubeview": "ok",
  "graph_db": "ok"
}
```

## Troubleshooting

### Connection Timeout

If you see connection timeout errors:

1. Verify security group rules allow traffic from EKS to Neptune
2. Check that Neptune and EKS are in the same VPC or have VPC peering configured
3. Verify Neptune endpoint is correct

### IAM Authentication Errors

If you see IAM authentication errors:

1. Verify the IAM role ARN is correct in values.yaml
2. Check that the trust relationship includes the correct OIDC provider
3. Verify the service account name matches the trust policy condition
4. Check that the IAM role has the required Neptune permissions

### Pod Crashes or Restarts

Check pod logs for errors:

```bash
kubectl logs -n kube-kg deployment/kube-kg --previous
```

Common issues:
- Missing or incorrect Neptune endpoint
- Missing AWS_REGION environment variable
- IAM role not properly configured

## Configuration Reference

### Neptune Configuration Options

| Parameter | Description | Default |
|-----------|-------------|---------|
| `neptune.endpoint` | Neptune cluster endpoint (without protocol/port) | `""` |
| `neptune.port` | Neptune port | `8182` |
| `neptune.region` | AWS region | `""` |
| `neptune.iam.enabled` | Enable IAM authentication | `true` |
| `neptune.iam.roleArn` | IAM role ARN for IRSA | `""` |
| `neptune.maxConnections` | Maximum connection pool size | `10` |
| `neptune.retryAttempts` | Number of retry attempts for transient errors | `3` |

### Environment Variables

The following environment variables are automatically configured by the Helm chart:

- `GRAPH_DB_TYPE`: Set to "neptune"
- `NEPTUNE_ENDPOINT`: Neptune cluster endpoint
- `NEPTUNE_PORT`: Neptune port
- `AWS_REGION`: AWS region
- `NEPTUNE_ENABLE_IAM_AUTH`: Enable/disable IAM auth
- `NEPTUNE_MAX_CONNECTIONS`: Connection pool size
- `NEPTUNE_RETRY_ATTEMPTS`: Retry attempts

## Switching from Neo4j to Neptune

If you have an existing deployment with Neo4j:

1. **Backup your Neo4j data** (if needed for reference)
2. Update your values file to use Neptune configuration
3. Upgrade the Helm release:

```bash
helm upgrade kube-kg ./charts/kube-kg \
  -f charts/kube-kg/values-neptune.yaml \
  --namespace kube-kg
```

4. The application will perform an initial sync to populate Neptune with current cluster state

Note: There is no automatic data migration from Neo4j to Neptune. The application will rebuild the graph from the current Kubernetes cluster state.

## Performance Tuning

### Connection Pool Size

Adjust based on your workload:

```yaml
neptune:
  maxConnections: 20  # Increase for high-throughput scenarios
```

### Resource Limits

Adjust pod resources based on cluster size:

```yaml
resources:
  limits:
    cpu: 1000m
    memory: 1Gi
  requests:
    cpu: 500m
    memory: 512Mi
```

### Retry Configuration

Adjust retry behavior for your network conditions:

```yaml
neptune:
  retryAttempts: 5  # Increase for unreliable networks
```

## Security Best Practices

1. **Use IAM Authentication**: Always enable IAM authentication in production
2. **Least Privilege**: Grant only required Neptune permissions
3. **Network Isolation**: Use security groups to restrict Neptune access
4. **Encryption**: Enable encryption at rest and in transit for Neptune
5. **Audit Logging**: Enable Neptune audit logging for compliance

## Additional Resources

- [AWS Neptune Documentation](https://docs.aws.amazon.com/neptune/)
- [IRSA Documentation](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html)
- [Neptune Best Practices](https://docs.aws.amazon.com/neptune/latest/userguide/best-practices.html)
