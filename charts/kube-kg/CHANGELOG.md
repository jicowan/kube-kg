# Changelog

All notable changes to the kube-kg Helm chart will be documented in this file.

## [0.2.0] - 2024-XX-XX

### Added
- **AWS Neptune Support**: Added support for AWS Neptune as an alternative graph database backend
  - New `graphDB.type` configuration to select between `neo4j` and `neptune`
  - Neptune-specific configuration options in `values.yaml`
  - IRSA (IAM Roles for Service Accounts) support for Neptune authentication
  - ServiceAccount template with automatic IRSA annotation injection
  - Environment variables for Neptune configuration (endpoint, region, IAM auth, etc.)
  
- **Documentation**:
  - `NEPTUNE-DEPLOYMENT.md`: Comprehensive guide for deploying with Neptune
  - `values-neptune.yaml`: Example values file for Neptune deployment
  - Updated `README.md` with Neptune configuration options

### Changed
- Deployment template now conditionally configures environment variables based on `graphDB.type`
- ServiceAccount is now always created to support IRSA for Neptune
- Neo4j dependency is now optional and can be disabled when using Neptune

### Configuration Changes

#### New Parameters
- `graphDB.type`: Select graph database type (`neo4j` or `neptune`)
- `neptune.endpoint`: Neptune cluster endpoint
- `neptune.port`: Neptune port (default: 8182)
- `neptune.region`: AWS region
- `neptune.iam.enabled`: Enable IAM authentication
- `neptune.iam.roleArn`: IAM role ARN for IRSA
- `neptune.maxConnections`: Connection pool size
- `neptune.retryAttempts`: Retry attempts for transient errors

#### Environment Variables
When `graphDB.type` is set to `neptune`, the following environment variables are configured:
- `GRAPH_DB_TYPE=neptune`
- `NEPTUNE_ENDPOINT`
- `NEPTUNE_PORT`
- `AWS_REGION`
- `NEPTUNE_ENABLE_IAM_AUTH`
- `NEPTUNE_MAX_CONNECTIONS`
- `NEPTUNE_RETRY_ATTEMPTS`

When `graphDB.type` is set to `neo4j` (default), the following environment variables are configured:
- `GRAPH_DB_TYPE=neo4j`
- `NEO4J_URI`
- `NEO4J_AUTH`

### Migration Guide

#### From Neo4j to Neptune

1. Ensure your Neptune cluster is configured and accessible from your EKS cluster
2. Create an IAM role with Neptune permissions and IRSA trust relationship
3. Update your values file:
   ```yaml
   graphDB:
     type: neptune
   
   neptune:
     endpoint: "your-neptune-endpoint"
     region: "your-region"
     iam:
       enabled: true
       roleArn: "your-iam-role-arn"
   
   neo4j:
     enabled: false
   ```
4. Upgrade your Helm release:
   ```bash
   helm upgrade kube-kg ./charts/kube-kg -f your-values.yaml
   ```

Note: There is no automatic data migration. The application will rebuild the graph from the current Kubernetes cluster state.

## [0.1.0] - Initial Release

### Added
- Initial Helm chart for kube-kg
- Neo4j as default graph database
- KubeView integration for Kubernetes data
- Optional Jaeger integration for distributed tracing
- Basic deployment, service, and configuration templates
