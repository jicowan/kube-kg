# kube-kg Helm Chart

This chart deploys the `kube-kg` service to a Kubernetes cluster with support for both Neo4j and AWS Neptune as graph database backends.

## Graph Database Support

kube-kg supports two graph database backends:

- **Neo4j** (default): Deployed as part of the Helm chart
- **AWS Neptune**: Managed AWS graph database service

For Neptune deployment instructions, see [NEPTUNE-DEPLOYMENT.md](./NEPTUNE-DEPLOYMENT.md).

## Dependencies

This chart has optional dependencies on the following charts:

* `kubeview` - Required for Kubernetes cluster data
* `jaeger` - Optional distributed tracing
* `neo4j` - Optional (only when using Neo4j as graph database)

These dependencies can be enabled or disabled in the `values.yaml` file.

## Installation

### Default Installation (with Neo4j)

To install the chart with Neo4j:

```sh
helm install kube-kg ./charts/kube-kg --namespace kube-kg --create-namespace
```

### Installation with AWS Neptune

To install the chart with AWS Neptune:

1. Configure your Neptune cluster and IAM role (see [NEPTUNE-DEPLOYMENT.md](./NEPTUNE-DEPLOYMENT.md))
2. Update `values-neptune.yaml` with your configuration
3. Install:

```sh
helm install kube-kg ./charts/kube-kg \
  -f charts/kube-kg/values-neptune.yaml \
  --namespace kube-kg \
  --create-namespace
```

## Configuration

The following table lists the configurable parameters of the `kube-kg` chart and their default values.

### Common Parameters

| Parameter | Description | Default |
| :--- | :--- | :--- |
| `replicaCount` | Number of replicas to deploy | `1` |
| `image.repository` | Image repository | `ghcr.io/sre-spaghetti/kube-kg` |
| `image.pullPolicy` | Image pull policy | `IfNotPresent` |
| `image.tag` | Image tag | `latest` |
| `service.type` | Service type | `ClusterIP` |
| `service.port` | Service port | `80` |
| `serviceAccount.create` | Create service account | `true` |
| `serviceAccount.annotations` | Service account annotations | `{}` |

### Graph Database Configuration

| Parameter | Description | Default |
| :--- | :--- | :--- |
| `graphDB.type` | Graph database type (`neo4j` or `neptune`) | `neo4j` |

### Neptune Configuration

| Parameter | Description | Default |
| :--- | :--- | :--- |
| `neptune.endpoint` | Neptune cluster endpoint | `""` |
| `neptune.port` | Neptune port | `8182` |
| `neptune.region` | AWS region | `""` |
| `neptune.iam.enabled` | Enable IAM authentication | `true` |
| `neptune.iam.roleArn` | IAM role ARN for IRSA | `""` |
| `neptune.maxConnections` | Connection pool size | `10` |
| `neptune.retryAttempts` | Retry attempts | `3` |

### Dependency Configuration

| Parameter | Description | Default |
| :--- | :--- | :--- |
| `kubeview.enabled` | Enable the kubeview dependency | `true` |
| `jaeger.enabled` | Enable the jaeger dependency | `false` |
| `neo4j.enabled` | Enable the neo4j dependency | `true` |

## Examples

### Using Neo4j (Default)

```yaml
graphDB:
  type: neo4j

neo4j:
  enabled: true
```

### Using AWS Neptune

```yaml
graphDB:
  type: neptune

neptune:
  endpoint: "my-neptune.cluster-xxxxx.us-west-2.neptune.amazonaws.com"
  region: "us-west-2"
  iam:
    enabled: true
    roleArn: "arn:aws:iam::123456789012:role/kube-kg-neptune-access"

neo4j:
  enabled: false
```

## Upgrading

To upgrade an existing release:

```sh
helm upgrade kube-kg ./charts/kube-kg --namespace kube-kg
```

## Uninstalling

To uninstall the chart:

```sh
helm uninstall kube-kg --namespace kube-kg
```

