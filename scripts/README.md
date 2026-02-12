# Build Scripts

This directory contains scripts for building and deploying kube-kg.

## build-and-push-ecr.sh

Builds a multi-architecture Docker image and pushes it to Amazon ECR.

### Prerequisites

1. **Docker with buildx support**
   - Docker Desktop (includes buildx by default)
   - Or Docker Engine with buildx plugin installed

2. **AWS CLI configured**
   - Valid AWS credentials
   - Permissions to create/push to ECR repositories

3. **Git** (optional, for commit SHA tagging)

### Usage

Basic usage (uses defaults):

```bash
./scripts/build-and-push-ecr.sh
```

### Configuration

The script supports the following environment variables:

| Variable | Description | Default |
|----------|-------------|---------|
| `AWS_REGION` | AWS region for ECR | `us-west-2` |
| `AWS_ACCOUNT_ID` | AWS account ID | Auto-detected from AWS CLI |
| `ECR_REPOSITORY` | ECR repository name | `kube-kg` |
| `IMAGE_TAG` | Docker image tag | `latest` |
| `PLATFORMS` | Target platforms | `linux/amd64,linux/arm64` |

### Examples

**Build with custom tag:**

```bash
IMAGE_TAG=v1.0.0 ./scripts/build-and-push-ecr.sh
```

**Build for specific region:**

```bash
AWS_REGION=us-east-1 ./scripts/build-and-push-ecr.sh
```

**Build with custom repository name:**

```bash
ECR_REPOSITORY=my-kube-kg ./scripts/build-and-push-ecr.sh
```

**Build for single architecture (faster for testing):**

```bash
PLATFORMS=linux/amd64 ./scripts/build-and-push-ecr.sh
```

**Build with all custom settings:**

```bash
AWS_REGION=eu-west-1 \
ECR_REPOSITORY=kube-kg \
IMAGE_TAG=v1.2.3 \
./scripts/build-and-push-ecr.sh
```

### What the Script Does

1. **Checks/Creates ECR Repository**
   - Verifies the ECR repository exists
   - Creates it if missing with:
     - Image scanning enabled
     - AES256 encryption

2. **Authenticates Docker to ECR**
   - Uses AWS CLI to get ECR login credentials
   - Authenticates Docker client

3. **Sets up Docker buildx**
   - Creates or uses existing buildx builder
   - Configures for multi-architecture builds

4. **Builds Multi-Arch Image**
   - Builds for `linux/amd64` and `linux/arm64`
   - Tags with specified tag (default: `latest`)
   - Also tags with git commit SHA if available

5. **Pushes to ECR**
   - Pushes multi-arch manifest
   - Pushes all architecture-specific images

6. **Verifies Manifest**
   - Inspects the pushed manifest
   - Confirms all architectures are present

### Output

The script provides:
- Colored status messages for each step
- Final image URIs
- Example Helm commands for deployment

Example output:

```
=== Build and Push Complete ===

Image URI: 820537372947.dkr.ecr.us-west-2.amazonaws.com/kube-kg:latest
Image URI: 820537372947.dkr.ecr.us-west-2.amazonaws.com/kube-kg:a1b2c3d

Supported Architectures:
  - linux/amd64
  - linux/arm64

To use this image in your Helm chart, update values.yaml:

  image:
    repository: 820537372947.dkr.ecr.us-west-2.amazonaws.com/kube-kg
    tag: latest
```

### Troubleshooting

**Error: Docker buildx is not available**

Install Docker Desktop or enable buildx:

```bash
# For Docker Engine on Linux
docker buildx install
```

**Error: AWS credentials not configured**

Configure AWS CLI:

```bash
aws configure
```

**Error: Permission denied**

Ensure your AWS credentials have the following permissions:
- `ecr:CreateRepository`
- `ecr:GetAuthorizationToken`
- `ecr:BatchCheckLayerAvailability`
- `ecr:PutImage`
- `ecr:InitiateLayerUpload`
- `ecr:UploadLayerPart`
- `ecr:CompleteLayerUpload`

**Build is slow**

Multi-architecture builds take longer because they build for multiple platforms. For faster local testing, build for a single platform:

```bash
PLATFORMS=linux/amd64 ./scripts/build-and-push-ecr.sh
```

### CI/CD Integration

This script can be integrated into CI/CD pipelines:

**GitHub Actions Example:**

```yaml
- name: Build and push to ECR
  env:
    AWS_REGION: us-west-2
    IMAGE_TAG: ${{ github.sha }}
  run: ./scripts/build-and-push-ecr.sh
```

**GitLab CI Example:**

```yaml
build:
  script:
    - export IMAGE_TAG=$CI_COMMIT_SHORT_SHA
    - ./scripts/build-and-push-ecr.sh
```

### Security Best Practices

1. **Use specific image tags** instead of `latest` in production
2. **Enable image scanning** (automatically enabled by the script)
3. **Use encryption at rest** (automatically enabled by the script)
4. **Regularly update base images** to get security patches
5. **Scan images for vulnerabilities** before deployment

### Related Documentation

- [Dockerfile](../Dockerfile) - Multi-stage build configuration
- [Helm Chart](../charts/kube-kg/) - Kubernetes deployment
- [Neptune Deployment Guide](../charts/kube-kg/NEPTUNE-DEPLOYMENT.md) - AWS Neptune setup
