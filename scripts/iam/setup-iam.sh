#!/bin/bash

# Setup IAM role and policy for kube-kg Neptune access
# Usage: ./setup-iam.sh <cluster-name> <namespace> <neptune-cluster-id>

set -e

if [ "$#" -ne 3 ]; then
    echo "Usage: $0 <cluster-name> <namespace> <neptune-cluster-id>"
    echo "Example: $0 EKSClusterStack-cluster kube-kg db-neptune-1"
    exit 1
fi

CLUSTER_NAME=$1
NAMESPACE=$2
NEPTUNE_CLUSTER_ID=$3

# Get AWS account ID
AWS_ACCOUNT_ID=$(aws sts get-caller-identity --query Account --output text)
echo "AWS Account ID: $AWS_ACCOUNT_ID"

# Get AWS region
AWS_REGION=$(aws configure get region)
if [ -z "$AWS_REGION" ]; then
    AWS_REGION="us-west-2"
    echo "No region configured, using default: $AWS_REGION"
else
    echo "AWS Region: $AWS_REGION"
fi

# Get OIDC provider for EKS cluster
echo "Getting OIDC provider for cluster $CLUSTER_NAME..."
OIDC_PROVIDER=$(aws eks describe-cluster \
    --name "$CLUSTER_NAME" \
    --query "cluster.identity.oidc.issuer" \
    --output text | sed 's|https://||')

if [ -z "$OIDC_PROVIDER" ]; then
    echo "Error: Could not get OIDC provider for cluster $CLUSTER_NAME"
    exit 1
fi
echo "OIDC Provider: $OIDC_PROVIDER"

# Create Neptune policy
echo "Creating Neptune access policy..."
POLICY_DOC=$(cat neptune-policy.json | \
    sed "s/\${AWS_REGION}/$AWS_REGION/g" | \
    sed "s/\${AWS_ACCOUNT_ID}/$AWS_ACCOUNT_ID/g" | \
    sed "s/\${NEPTUNE_CLUSTER_ID}/$NEPTUNE_CLUSTER_ID/g")

POLICY_ARN=$(aws iam create-policy \
    --policy-name KubeKGNeptuneAccess \
    --policy-document "$POLICY_DOC" \
    --description "Policy for kube-kg service to access Neptune" \
    --query 'Policy.Arn' \
    --output text 2>/dev/null || \
    aws iam list-policies \
    --query "Policies[?PolicyName=='KubeKGNeptuneAccess'].Arn" \
    --output text)

echo "Policy ARN: $POLICY_ARN"

# Create trust policy
echo "Creating trust policy..."
TRUST_POLICY=$(cat trust-policy.json | \
    sed "s/\${AWS_ACCOUNT_ID}/$AWS_ACCOUNT_ID/g" | \
    sed "s|\${OIDC_PROVIDER}|$OIDC_PROVIDER|g" | \
    sed "s/\${NAMESPACE}/$NAMESPACE/g")

# Create IAM role
echo "Creating IAM role..."
ROLE_ARN=$(aws iam create-role \
    --role-name KubeKGNeptuneRole \
    --assume-role-policy-document "$TRUST_POLICY" \
    --description "IAM role for kube-kg service to access Neptune" \
    --query 'Role.Arn' \
    --output text 2>/dev/null || \
    aws iam get-role \
    --role-name KubeKGNeptuneRole \
    --query 'Role.Arn' \
    --output text)

echo "Role ARN: $ROLE_ARN"

# Attach policy to role
echo "Attaching policy to role..."
aws iam attach-role-policy \
    --role-name KubeKGNeptuneRole \
    --policy-arn "$POLICY_ARN" 2>/dev/null || true

echo ""
echo "✅ IAM setup complete!"
echo ""
echo "Next steps:"
echo "1. Update your Helm values.yaml with:"
echo "   serviceAccount:"
echo "     annotations:"
echo "       eks.amazonaws.com/role-arn: $ROLE_ARN"
echo ""
echo "2. Deploy kube-kg with:"
echo "   helm install kube-kg ./charts/kube-kg \\"
echo "     --namespace $NAMESPACE \\"
echo "     --create-namespace \\"
echo "     --values values-neptune.yaml"
echo ""
