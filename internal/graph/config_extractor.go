package graph

import (
	"encoding/json"
	"kube-kg/internal/kubeview"
)

// ExtractConfigMetadata extracts key configuration details from resource spec.
// This makes configuration searchable and queryable for Graph RAG applications.
func ExtractConfigMetadata(resource kubeview.KubernetesResource) map[string]interface{} {
	config := make(map[string]interface{})

	switch resource.Kind {
	case "Pod":
		extractPodConfig(resource, config)
	case "Deployment", "StatefulSet", "DaemonSet":
		extractWorkloadConfig(resource, config)
	case "Service":
		extractServiceConfig(resource, config)
	case "ConfigMap":
		extractConfigMapInfo(resource, config)
	case "Secret":
		extractSecretInfo(resource, config)
	case "Ingress":
		extractIngressConfig(resource, config)
	case "PersistentVolumeClaim":
		extractPVCConfig(resource, config)
	case "PersistentVolume":
		extractPVConfig(resource, config)
	}

	return config
}

// extractPodConfig extracts configuration metadata from Pod resources.
func extractPodConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		Containers []struct {
			Name      string `json:"name"`
			Image     string `json:"image"`
			Resources struct {
				Requests map[string]string `json:"requests"`
				Limits   map[string]string `json:"limits"`
			} `json:"resources"`
			Ports []struct {
				ContainerPort int32  `json:"containerPort"`
				Protocol      string `json:"protocol"`
			} `json:"ports"`
		} `json:"containers"`
		ServiceAccountName string `json:"serviceAccountName"`
		NodeName           string `json:"nodeName"`
		RestartPolicy      string `json:"restartPolicy"`
		Volumes            []struct {
			Name string `json:"name"`
		} `json:"volumes"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	// Extract searchable config
	config["container_count"] = len(spec.Containers)
	config["service_account"] = spec.ServiceAccountName
	config["restart_policy"] = spec.RestartPolicy
	config["volume_count"] = len(spec.Volumes)

	if spec.NodeName != "" {
		config["scheduled_node"] = spec.NodeName
	}

	// Extract primary container info
	if len(spec.Containers) > 0 {
		primaryContainer := spec.Containers[0]
		config["primary_image"] = primaryContainer.Image
		config["primary_container_name"] = primaryContainer.Name

		if req := primaryContainer.Resources.Requests; req != nil {
			if mem, ok := req["memory"]; ok {
				config["memory_request"] = mem
			}
			if cpu, ok := req["cpu"]; ok {
				config["cpu_request"] = cpu
			}
		}

		if lim := primaryContainer.Resources.Limits; lim != nil {
			if mem, ok := lim["memory"]; ok {
				config["memory_limit"] = mem
			}
			if cpu, ok := lim["cpu"]; ok {
				config["cpu_limit"] = cpu
			}
		}

		// Extract port info
		if len(primaryContainer.Ports) > 0 {
			config["primary_port"] = primaryContainer.Ports[0].ContainerPort
			config["primary_protocol"] = primaryContainer.Ports[0].Protocol
		}
	}
}

// extractWorkloadConfig extracts configuration from Deployment, StatefulSet, DaemonSet.
func extractWorkloadConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		Replicas *int32 `json:"replicas"`
		Strategy struct {
			Type string `json:"type"`
		} `json:"strategy"`
		Template struct {
			Spec struct {
				Containers []struct {
					Name      string `json:"name"`
					Image     string `json:"image"`
					Resources struct {
						Requests map[string]string `json:"requests"`
						Limits   map[string]string `json:"limits"`
					} `json:"resources"`
				} `json:"containers"`
			} `json:"spec"`
		} `json:"template"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	if spec.Replicas != nil {
		config["replicas"] = *spec.Replicas
	}

	if spec.Strategy.Type != "" {
		config["strategy_type"] = spec.Strategy.Type
	}

	// Extract template container info
	if len(spec.Template.Spec.Containers) > 0 {
		primaryContainer := spec.Template.Spec.Containers[0]
		config["primary_image"] = primaryContainer.Image
		config["primary_container_name"] = primaryContainer.Name
		config["container_count"] = len(spec.Template.Spec.Containers)

		if req := primaryContainer.Resources.Requests; req != nil {
			if mem, ok := req["memory"]; ok {
				config["memory_request"] = mem
			}
			if cpu, ok := req["cpu"]; ok {
				config["cpu_request"] = cpu
			}
		}

		if lim := primaryContainer.Resources.Limits; lim != nil {
			if mem, ok := lim["memory"]; ok {
				config["memory_limit"] = mem
			}
			if cpu, ok := lim["cpu"]; ok {
				config["cpu_limit"] = cpu
			}
		}
	}
}

// extractServiceConfig extracts configuration from Service resources.
func extractServiceConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		Type      string `json:"type"`
		ClusterIP string `json:"clusterIP"`
		Ports     []struct {
			Port       int32  `json:"port"`
			TargetPort interface{} `json:"targetPort"`
			Protocol   string `json:"protocol"`
			Name       string `json:"name"`
		} `json:"ports"`
		Selector map[string]string `json:"selector"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	config["service_type"] = spec.Type
	config["cluster_ip"] = spec.ClusterIP
	config["port_count"] = len(spec.Ports)

	if len(spec.Ports) > 0 {
		config["primary_port"] = spec.Ports[0].Port
		config["primary_protocol"] = spec.Ports[0].Protocol
		if spec.Ports[0].Name != "" {
			config["primary_port_name"] = spec.Ports[0].Name
		}
	}

	// Format selector as string for searchability
	if len(spec.Selector) > 0 {
		selectorStr := ""
		for k, v := range spec.Selector {
			if selectorStr != "" {
				selectorStr += ","
			}
			selectorStr += k + "=" + v
		}
		config["selector_string"] = selectorStr
		config["selector_label_count"] = len(spec.Selector)
	}
}

// extractConfigMapInfo extracts information from ConfigMap resources.
func extractConfigMapInfo(resource kubeview.KubernetesResource, config map[string]interface{}) {
	// ConfigMaps store data in a Data field at the root level, not in Spec
	var data struct {
		Data map[string]string `json:"data"`
	}

	// Parse the full resource JSON to get data
	fullJSON, err := json.Marshal(resource)
	if err != nil {
		return
	}

	if err := json.Unmarshal(fullJSON, &data); err != nil {
		return
	}

	if data.Data != nil {
		config["key_count"] = len(data.Data)
	}
}

// extractSecretInfo extracts information from Secret resources.
func extractSecretInfo(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var secret struct {
		Type string            `json:"type"`
		Data map[string]string `json:"data"`
	}

	// Parse the full resource JSON
	fullJSON, err := json.Marshal(resource)
	if err != nil {
		return
	}

	if err := json.Unmarshal(fullJSON, &secret); err != nil {
		return
	}

	if secret.Type != "" {
		config["secret_type"] = secret.Type
	}

	if secret.Data != nil {
		config["key_count"] = len(secret.Data)
	}
}

// extractIngressConfig extracts configuration from Ingress resources.
func extractIngressConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		IngressClassName *string `json:"ingressClassName"`
		Rules            []struct {
			Host string `json:"host"`
			HTTP struct {
				Paths []struct {
					Path     string `json:"path"`
					PathType string `json:"pathType"`
				} `json:"paths"`
			} `json:"http"`
		} `json:"rules"`
		TLS []struct {
			Hosts []string `json:"hosts"`
		} `json:"tls"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	if spec.IngressClassName != nil {
		config["ingress_class"] = *spec.IngressClassName
	}

	config["rule_count"] = len(spec.Rules)
	config["tls_enabled"] = len(spec.TLS) > 0

	// Extract first host for searchability
	if len(spec.Rules) > 0 && spec.Rules[0].Host != "" {
		config["primary_host"] = spec.Rules[0].Host

		// Count total paths
		totalPaths := 0
		for _, rule := range spec.Rules {
			totalPaths += len(rule.HTTP.Paths)
		}
		config["path_count"] = totalPaths
	}
}

// extractPVCConfig extracts configuration from PersistentVolumeClaim resources.
func extractPVCConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		AccessModes      []string `json:"accessModes"`
		StorageClassName *string  `json:"storageClassName"`
		Resources        struct {
			Requests map[string]string `json:"requests"`
		} `json:"resources"`
		VolumeName string `json:"volumeName"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	if len(spec.AccessModes) > 0 {
		config["access_mode"] = spec.AccessModes[0]
	}

	if spec.StorageClassName != nil {
		config["storage_class"] = *spec.StorageClassName
	}

	if storage, ok := spec.Resources.Requests["storage"]; ok {
		config["storage_request"] = storage
	}

	if spec.VolumeName != "" {
		config["bound_volume"] = spec.VolumeName
	}
}

// extractPVConfig extracts configuration from PersistentVolume resources.
func extractPVConfig(resource kubeview.KubernetesResource, config map[string]interface{}) {
	var spec struct {
		Capacity          map[string]string `json:"capacity"`
		AccessModes       []string          `json:"accessModes"`
		StorageClassName  string            `json:"storageClassName"`
		PersistentVolumeReclaimPolicy string `json:"persistentVolumeReclaimPolicy"`
	}

	if err := json.Unmarshal(resource.Spec, &spec); err != nil {
		return
	}

	if storage, ok := spec.Capacity["storage"]; ok {
		config["storage_capacity"] = storage
	}

	if len(spec.AccessModes) > 0 {
		config["access_mode"] = spec.AccessModes[0]
	}

	if spec.StorageClassName != "" {
		config["storage_class"] = spec.StorageClassName
	}

	if spec.PersistentVolumeReclaimPolicy != "" {
		config["reclaim_policy"] = spec.PersistentVolumeReclaimPolicy
	}
}
