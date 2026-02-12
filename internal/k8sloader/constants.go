package k8sloader

import "time"

const (
	// DefaultConfigMapName is the default name for the resource configuration ConfigMap.
	DefaultConfigMapName = "kube-kg-resource-config"

	// DefaultConfigMapKey is the default key in the ConfigMap for the configuration data.
	DefaultConfigMapKey = "config.yaml"

	// DefaultPageSize is the default page size for listing resources.
	DefaultPageSize = 500

	// DefaultBatchSize is the default batch size for Neptune operations.
	DefaultBatchSize = 40

	// DefaultMaxConcurrentNamespaces is the default maximum number of concurrent namespace operations.
	DefaultMaxConcurrentNamespaces = 5

	// DefaultWatchBufferSize is the default buffer size for watch event channels.
	DefaultWatchBufferSize = 1000

	// DefaultRetryAttempts is the default number of retry attempts for transient errors.
	DefaultRetryAttempts = 3

	// DefaultInitialBackoff is the default initial backoff duration for retries.
	DefaultInitialBackoff = 1 * time.Second

	// DefaultMaxBackoff is the default maximum backoff duration for retries.
	DefaultMaxBackoff = 5 * time.Minute

	// DefaultConfigWatchInterval is the default interval for checking ConfigMap changes.
	DefaultConfigWatchInterval = 30 * time.Second

	// DefaultSchemaCacheTTL is the default TTL for cached OpenAPI schemas.
	DefaultSchemaCacheTTL = 1 * time.Hour

	// DefaultSchemaFetchTimeout is the default timeout for fetching OpenAPI schemas.
	DefaultSchemaFetchTimeout = 30 * time.Second
)

// Core API group constants
const (
	// CoreAPIGroup represents the core Kubernetes API group (empty string).
	CoreAPIGroup = ""

	// CoreAPIVersion represents the core Kubernetes API version.
	CoreAPIVersion = "v1"
)

// Common resource kinds
const (
	// KindPod represents the Pod resource kind.
	KindPod = "Pod"

	// KindService represents the Service resource kind.
	KindService = "Service"

	// KindConfigMap represents the ConfigMap resource kind.
	KindConfigMap = "ConfigMap"

	// KindSecret represents the Secret resource kind.
	KindSecret = "Secret"

	// KindNamespace represents the Namespace resource kind.
	KindNamespace = "Namespace"

	// KindNode represents the Node resource kind.
	KindNode = "Node"

	// KindPersistentVolume represents the PersistentVolume resource kind.
	KindPersistentVolume = "PersistentVolume"

	// KindPersistentVolumeClaim represents the PersistentVolumeClaim resource kind.
	KindPersistentVolumeClaim = "PersistentVolumeClaim"

	// KindServiceAccount represents the ServiceAccount resource kind.
	KindServiceAccount = "ServiceAccount"
)

// Apps API group constants
const (
	// AppsAPIGroup represents the apps API group.
	AppsAPIGroup = "apps"

	// AppsAPIVersion represents the apps API version.
	AppsAPIVersion = "v1"

	// KindDeployment represents the Deployment resource kind.
	KindDeployment = "Deployment"

	// KindReplicaSet represents the ReplicaSet resource kind.
	KindReplicaSet = "ReplicaSet"

	// KindStatefulSet represents the StatefulSet resource kind.
	KindStatefulSet = "StatefulSet"

	// KindDaemonSet represents the DaemonSet resource kind.
	KindDaemonSet = "DaemonSet"
)

// RBAC API group constants
const (
	// RBACAPIGroup represents the RBAC API group.
	RBACAPIGroup = "rbac.authorization.k8s.io"

	// RBACAPIVersion represents the RBAC API version.
	RBACAPIVersion = "v1"

	// KindRole represents the Role resource kind.
	KindRole = "Role"

	// KindRoleBinding represents the RoleBinding resource kind.
	KindRoleBinding = "RoleBinding"

	// KindClusterRole represents the ClusterRole resource kind.
	KindClusterRole = "ClusterRole"

	// KindClusterRoleBinding represents the ClusterRoleBinding resource kind.
	KindClusterRoleBinding = "ClusterRoleBinding"
)

// Networking API group constants
const (
	// NetworkingAPIGroup represents the networking API group.
	NetworkingAPIGroup = "networking.k8s.io"

	// NetworkingAPIVersion represents the networking API version.
	NetworkingAPIVersion = "v1"

	// KindIngress represents the Ingress resource kind.
	KindIngress = "Ingress"

	// KindNetworkPolicy represents the NetworkPolicy resource kind.
	KindNetworkPolicy = "NetworkPolicy"
)

// Batch API group constants
const (
	// BatchAPIGroup represents the batch API group.
	BatchAPIGroup = "batch"

	// BatchAPIVersion represents the batch API version.
	BatchAPIVersion = "v1"

	// KindJob represents the Job resource kind.
	KindJob = "Job"

	// KindCronJob represents the CronJob resource kind.
	KindCronJob = "CronJob"
)
