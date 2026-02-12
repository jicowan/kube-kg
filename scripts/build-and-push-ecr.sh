#!/bin/bash
set -e

# Configuration
AWS_REGION="${AWS_REGION:-us-west-2}"
AWS_ACCOUNT_ID="${AWS_ACCOUNT_ID:-$(aws sts get-caller-identity --query Account --output text)}"
ECR_REPOSITORY="${ECR_REPOSITORY:-kube-kg}"
IMAGE_TAG="${IMAGE_TAG:-latest}"
PLATFORMS="${PLATFORMS:-linux/amd64,linux/arm64}"

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}=== Building and Pushing Multi-Arch kube-kg to ECR ===${NC}"
echo ""
echo "Configuration:"
echo "  AWS Account ID: ${AWS_ACCOUNT_ID}"
echo "  AWS Region: ${AWS_REGION}"
echo "  ECR Repository: ${ECR_REPOSITORY}"
echo "  Image Tag: ${IMAGE_TAG}"
echo "  Platforms: ${PLATFORMS}"
echo ""

# Full ECR repository URI
ECR_URI="${AWS_ACCOUNT_ID}.dkr.ecr.${AWS_REGION}.amazonaws.com/${ECR_REPOSITORY}"

# Step 1: Check if ECR repository exists, create if it doesn't
echo -e "${YELLOW}Step 1: Checking ECR repository...${NC}"
if ! aws ecr describe-repositories --repository-names "${ECR_REPOSITORY}" --region "${AWS_REGION}" >/dev/null 2>&1; then
    echo "Repository ${ECR_REPOSITORY} does not exist. Creating..."
    aws ecr create-repository \
        --repository-name "${ECR_REPOSITORY}" \
        --region "${AWS_REGION}" \
        --image-scanning-configuration scanOnPush=true \
        --encryption-configuration encryptionType=AES256
    echo -e "${GREEN}✓ Repository created${NC}"
else
    echo -e "${GREEN}✓ Repository exists${NC}"
fi
echo ""

# Step 2: Authenticate Docker to ECR
echo -e "${YELLOW}Step 2: Authenticating Docker to ECR...${NC}"
aws ecr get-login-password --region "${AWS_REGION}" | \
    docker login --username AWS --password-stdin "${AWS_ACCOUNT_ID}.dkr.ecr.${AWS_REGION}.amazonaws.com"
echo -e "${GREEN}✓ Docker authenticated${NC}"
echo ""

# Step 3: Set up Docker buildx for multi-arch builds
echo -e "${YELLOW}Step 3: Setting up Docker buildx...${NC}"
# Check if buildx is available
if ! docker buildx version >/dev/null 2>&1; then
    echo -e "${RED}Error: Docker buildx is not available. Please install Docker Desktop or enable buildx.${NC}"
    exit 1
fi

# Create or use existing builder
BUILDER_NAME="kube-kg-builder"
if ! docker buildx inspect "${BUILDER_NAME}" >/dev/null 2>&1; then
    echo "Creating new buildx builder: ${BUILDER_NAME}"
    docker buildx create --name "${BUILDER_NAME}" --use --bootstrap
else
    echo "Using existing buildx builder: ${BUILDER_NAME}"
    docker buildx use "${BUILDER_NAME}"
fi
echo -e "${GREEN}✓ Buildx configured${NC}"
echo ""

# Step 4: Build and push multi-arch image
echo -e "${YELLOW}Step 4: Building and pushing multi-arch image...${NC}"
echo "This may take several minutes as we're building for multiple architectures..."

# Build command with primary tag
BUILD_CMD="docker buildx build --platform ${PLATFORMS} --tag ${ECR_URI}:${IMAGE_TAG}"

# Add git SHA tag if available
if git rev-parse --git-dir > /dev/null 2>&1; then
    GIT_SHA=$(git rev-parse --short HEAD)
    BUILD_CMD="${BUILD_CMD} --tag ${ECR_URI}:${GIT_SHA}"
fi

# Add push flag and build
BUILD_CMD="${BUILD_CMD} --push ."

# Execute the build
eval "${BUILD_CMD}"

echo -e "${GREEN}✓ Multi-arch image built and pushed${NC}"
echo ""

# Step 5: Verify the image manifest
echo -e "${YELLOW}Step 5: Verifying multi-arch manifest...${NC}"
docker buildx imagetools inspect "${ECR_URI}:${IMAGE_TAG}"
echo -e "${GREEN}✓ Manifest verified${NC}"
echo ""

# Step 6: Display summary
echo -e "${GREEN}=== Build and Push Complete ===${NC}"
echo ""
echo "Image URI: ${ECR_URI}:${IMAGE_TAG}"
if git rev-parse --git-dir > /dev/null 2>&1; then
    echo "Image URI: ${ECR_URI}:${GIT_SHA}"
fi
echo ""
echo "Supported Architectures:"
echo "  - linux/amd64"
echo "  - linux/arm64"
echo ""
echo "To use this image in your Helm chart, update values.yaml:"
echo ""
echo "  image:"
echo "    repository: ${ECR_URI}"
echo "    tag: ${IMAGE_TAG}"
echo ""
echo "Or use with helm install:"
echo ""
echo "  helm install kube-kg ./charts/kube-kg \\"
echo "    --set image.repository=${ECR_URI} \\"
echo "    --set image.tag=${IMAGE_TAG}"
echo ""
