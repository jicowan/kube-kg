package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
)

// ExtractStatusMetadata extracts health and status information from resource status.
// This makes status information searchable and queryable for Graph RAG applications.
func ExtractStatusMetadata(resource kubeview.KubernetesResource) map[string]interface{} {
	status := make(map[string]interface{})

	switch resource.Kind {
	case "Pod":
		extractPodStatus(resource, status)
	case "Deployment":
		extractDeploymentStatus(resource, status)
	case "StatefulSet":
		extractStatefulSetStatus(resource, status)
	case "DaemonSet":
		extractDaemonSetStatus(resource, status)
	case "Node":
		extractNodeStatus(resource, status)
	case "Service":
		extractServiceStatus(resource, status)
	case "PersistentVolumeClaim":
		extractPVCStatus(resource, status)
	}

	return status
}

// extractPodStatus extracts status information from Pod resources.
func extractPodStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var podStatus struct {
		Phase      string `json:"phase"`
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason,omitempty"`
		} `json:"conditions"`
		ContainerStatuses []struct {
			Ready        bool  `json:"ready"`
			RestartCount int32 `json:"restartCount"`
			State        struct {
				Running *struct{} `json:"running,omitempty"`
				Waiting *struct {
					Reason string `json:"reason"`
				} `json:"waiting,omitempty"`
				Terminated *struct {
					Reason string `json:"reason"`
				} `json:"terminated,omitempty"`
			} `json:"state"`
		} `json:"containerStatuses"`
		StartTime string `json:"startTime"`
		PodIP     string `json:"podIP"`
		HostIP    string `json:"hostIP"`
	}

	if err := json.Unmarshal(resource.Status, &podStatus); err != nil {
		return
	}

	status["phase"] = podStatus.Phase
	status["pod_ip"] = podStatus.PodIP
	status["host_ip"] = podStatus.HostIP
	status["start_time"] = podStatus.StartTime

	// Determine overall readiness
	ready := false
	for _, cond := range podStatus.Conditions {
		if cond.Type == "Ready" {
			status["ready"] = cond.Status == "True"
			ready = cond.Status == "True"
			if cond.Reason != "" {
				status["ready_reason"] = cond.Reason
			}
			break
		}
	}

	// Container health
	if len(podStatus.ContainerStatuses) > 0 {
		totalRestarts := int32(0)
		allContainersReady := true
		waitingReasons := []string{}

		for _, cs := range podStatus.ContainerStatuses {
			totalRestarts += cs.RestartCount
			if !cs.Ready {
				allContainersReady = false
			}
			if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
				waitingReasons = append(waitingReasons, cs.State.Waiting.Reason)
			}
		}

		status["total_restarts"] = totalRestarts
		status["all_containers_ready"] = allContainersReady
		status["container_count"] = len(podStatus.ContainerStatuses)

		if len(waitingReasons) > 0 {
			status["waiting_reason"] = waitingReasons[0] // Primary reason
		}
	}

	// Determine health status
	if podStatus.Phase == "Running" && ready {
		status["health_status"] = "Healthy"
	} else if podStatus.Phase == "Pending" {
		status["health_status"] = "Pending"
	} else if podStatus.Phase == "Succeeded" {
		status["health_status"] = "Completed"
	} else if podStatus.Phase == "Failed" {
		status["health_status"] = "Failed"
	} else {
		status["health_status"] = "Unhealthy"
	}
}

// extractDeploymentStatus extracts status information from Deployment resources.
func extractDeploymentStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var deployStatus struct {
		Replicas          int32 `json:"replicas"`
		UpdatedReplicas   int32 `json:"updatedReplicas"`
		ReadyReplicas     int32 `json:"readyReplicas"`
		AvailableReplicas int32 `json:"availableReplicas"`
		Conditions        []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason,omitempty"`
		} `json:"conditions"`
	}

	if err := json.Unmarshal(resource.Status, &deployStatus); err != nil {
		return
	}

	status["replicas"] = deployStatus.Replicas
	status["ready_replicas"] = deployStatus.ReadyReplicas
	status["available_replicas"] = deployStatus.AvailableReplicas
	status["updated_replicas"] = deployStatus.UpdatedReplicas

	// Check for Available condition
	for _, cond := range deployStatus.Conditions {
		if cond.Type == "Available" {
			status["available"] = cond.Status == "True"
			if cond.Reason != "" {
				status["available_reason"] = cond.Reason
			}
		}
	}

	// Determine health status
	if deployStatus.ReadyReplicas == deployStatus.Replicas && deployStatus.Replicas > 0 {
		status["health_status"] = "Healthy"
	} else if deployStatus.ReadyReplicas > 0 {
		status["health_status"] = "Degraded"
	} else if deployStatus.Replicas == 0 {
		status["health_status"] = "Scaled Down"
	} else {
		status["health_status"] = "Unhealthy"
	}
}

// extractStatefulSetStatus extracts status information from StatefulSet resources.
func extractStatefulSetStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var stsStatus struct {
		Replicas        int32 `json:"replicas"`
		ReadyReplicas   int32 `json:"readyReplicas"`
		CurrentReplicas int32 `json:"currentReplicas"`
		UpdatedReplicas int32 `json:"updatedReplicas"`
	}

	if err := json.Unmarshal(resource.Status, &stsStatus); err != nil {
		return
	}

	status["replicas"] = stsStatus.Replicas
	status["ready_replicas"] = stsStatus.ReadyReplicas
	status["current_replicas"] = stsStatus.CurrentReplicas
	status["updated_replicas"] = stsStatus.UpdatedReplicas

	// Determine health status
	if stsStatus.ReadyReplicas == stsStatus.Replicas && stsStatus.Replicas > 0 {
		status["health_status"] = "Healthy"
	} else if stsStatus.ReadyReplicas > 0 {
		status["health_status"] = "Degraded"
	} else {
		status["health_status"] = "Unhealthy"
	}
}

// extractDaemonSetStatus extracts status information from DaemonSet resources.
func extractDaemonSetStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var dsStatus struct {
		DesiredNumberScheduled int32 `json:"desiredNumberScheduled"`
		CurrentNumberScheduled int32 `json:"currentNumberScheduled"`
		NumberReady            int32 `json:"numberReady"`
		NumberAvailable        int32 `json:"numberAvailable"`
	}

	if err := json.Unmarshal(resource.Status, &dsStatus); err != nil {
		return
	}

	status["desired_scheduled"] = dsStatus.DesiredNumberScheduled
	status["current_scheduled"] = dsStatus.CurrentNumberScheduled
	status["number_ready"] = dsStatus.NumberReady
	status["number_available"] = dsStatus.NumberAvailable

	// Determine health status
	if dsStatus.NumberReady == dsStatus.DesiredNumberScheduled && dsStatus.DesiredNumberScheduled > 0 {
		status["health_status"] = "Healthy"
	} else if dsStatus.NumberReady > 0 {
		status["health_status"] = "Degraded"
	} else {
		status["health_status"] = "Unhealthy"
	}
}

// extractNodeStatus extracts status information from Node resources.
func extractNodeStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var nodeStatus struct {
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason,omitempty"`
		} `json:"conditions"`
		Capacity struct {
			CPU              string `json:"cpu"`
			Memory           string `json:"memory"`
			Pods             string `json:"pods"`
			EphemeralStorage string `json:"ephemeral-storage,omitempty"`
		} `json:"capacity"`
		Allocatable struct {
			CPU              string `json:"cpu"`
			Memory           string `json:"memory"`
			Pods             string `json:"pods"`
			EphemeralStorage string `json:"ephemeral-storage,omitempty"`
		} `json:"allocatable"`
	}

	if err := json.Unmarshal(resource.Status, &nodeStatus); err != nil {
		return
	}

	// Check node conditions
	nodeReady := false
	for _, cond := range nodeStatus.Conditions {
		if cond.Type == "Ready" {
			nodeReady = cond.Status == "True"
			status["ready"] = nodeReady
			if cond.Reason != "" {
				status["ready_reason"] = cond.Reason
			}
		}
		// Track other important conditions
		if cond.Status == "True" {
			switch cond.Type {
			case "MemoryPressure":
				status["memory_pressure"] = true
			case "DiskPressure":
				status["disk_pressure"] = true
			case "PIDPressure":
				status["pid_pressure"] = true
			case "NetworkUnavailable":
				status["network_unavailable"] = true
			}
		}
	}

	// Resource capacity
	status["cpu_capacity"] = nodeStatus.Capacity.CPU
	status["memory_capacity"] = nodeStatus.Capacity.Memory
	status["pods_capacity"] = nodeStatus.Capacity.Pods

	// Resource allocatable
	status["cpu_allocatable"] = nodeStatus.Allocatable.CPU
	status["memory_allocatable"] = nodeStatus.Allocatable.Memory
	status["pods_allocatable"] = nodeStatus.Allocatable.Pods

	// Determine health status
	if nodeReady {
		// Check for pressure conditions
		if status["memory_pressure"] == true || status["disk_pressure"] == true {
			status["health_status"] = "Degraded"
		} else {
			status["health_status"] = "Healthy"
		}
	} else {
		status["health_status"] = "Unhealthy"
	}
}

// extractServiceStatus extracts status information from Service resources.
func extractServiceStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var svcStatus struct {
		LoadBalancer struct {
			Ingress []struct {
				IP       string `json:"ip,omitempty"`
				Hostname string `json:"hostname,omitempty"`
			} `json:"ingress"`
		} `json:"loadBalancer"`
	}

	if err := json.Unmarshal(resource.Status, &svcStatus); err != nil {
		return
	}

	if len(svcStatus.LoadBalancer.Ingress) > 0 {
		if svcStatus.LoadBalancer.Ingress[0].IP != "" {
			status["load_balancer_ip"] = svcStatus.LoadBalancer.Ingress[0].IP
		}
		if svcStatus.LoadBalancer.Ingress[0].Hostname != "" {
			status["load_balancer_hostname"] = svcStatus.LoadBalancer.Ingress[0].Hostname
		}
		status["load_balancer_ready"] = true
		status["health_status"] = "Healthy"
	}
}

// extractPVCStatus extracts status information from PersistentVolumeClaim resources.
func extractPVCStatus(resource kubeview.KubernetesResource, status map[string]interface{}) {
	var pvcStatus struct {
		Phase string `json:"phase"`
	}

	if err := json.Unmarshal(resource.Status, &pvcStatus); err != nil {
		return
	}

	status["phase"] = pvcStatus.Phase

	// Determine health status based on phase
	switch pvcStatus.Phase {
	case "Bound":
		status["health_status"] = "Healthy"
	case "Pending":
		status["health_status"] = "Pending"
	case "Lost":
		status["health_status"] = "Unhealthy"
	default:
		status["health_status"] = "Unknown"
	}
}
