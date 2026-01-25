package virtualkubelet

import (
	"context"
	"fmt"
	"io"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// AWSProvider implements Provider for AWS EKS worker clusters
type AWSProvider struct {
	config         *ProviderConfig
	clientset      *kubernetes.Clientset
	clusterName    string
	region         string
	capacity       corev1.ResourceList
	podCache       map[string]*corev1.Pod // Cache of pods we've created
}

// NewAWSProvider creates a new AWS provider
func NewAWSProvider(config *ProviderConfig) (*AWSProvider, error) {
	// Load kubeconfig for the remote EKS cluster
	var restConfig *rest.Config
	var err error

	if len(config.Kubeconfig) > 0 {
		// Load from raw kubeconfig bytes
		restConfig, err = clientcmd.RESTConfigFromKubeConfig(config.Kubeconfig)
	} else if config.KubeconfigPath != "" {
		// Load from file
		restConfig, err = clientcmd.BuildConfigFromFlags("", config.KubeconfigPath)
	} else {
		return nil, fmt.Errorf("either Kubeconfig or KubeconfigPath must be provided")
	}

	if err != nil {
		return nil, fmt.Errorf("failed to load kubeconfig for AWS worker cluster: %w", err)
	}

	// Create clientset for remote cluster
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create clientset for AWS worker: %w", err)
	}

	capacity := config.Capacity
	if capacity == nil {
		capacity = DefaultCapacity()
	}

	return &AWSProvider{
		config:      config,
		clientset:   clientset,
		clusterName: config.ClusterName,
		region:      config.Region,
		capacity:    capacity,
		podCache:    make(map[string]*corev1.Pod),
	}, nil
}

// CreatePod creates a pod in the remote EKS cluster
func (p *AWSProvider) CreatePod(ctx context.Context, pod *corev1.Pod) error {
	// Remove virtual kubelet metadata that shouldn't be in the real cluster
	workerPod := pod.DeepCopy()
	workerPod.Spec.NodeName = "" // Let real K8s scheduler pick a node
	delete(workerPod.Labels, "virtual-kubelet.io/provider")

	// Add label to track that this came from management cluster
	if workerPod.Labels == nil {
		workerPod.Labels = make(map[string]string)
	}
	workerPod.Labels["quantum.io/source"] = "management"
	workerPod.Labels["quantum.io/cluster"] = p.clusterName

	// Create in remote EKS cluster
	createdPod, err := p.clientset.CoreV1().Pods(pod.Namespace).Create(ctx, workerPod, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("failed to create pod in AWS worker cluster %s: %w", p.clusterName, err)
	}

	// Cache the pod
	key := fmt.Sprintf("%s/%s", pod.Namespace, pod.Name)
	p.podCache[key] = createdPod

	return nil
}

// UpdatePod updates a pod in the remote cluster
func (p *AWSProvider) UpdatePod(ctx context.Context, pod *corev1.Pod) error {
	workerPod := pod.DeepCopy()
	workerPod.Spec.NodeName = ""

	_, err := p.clientset.CoreV1().Pods(pod.Namespace).Update(ctx, workerPod, metav1.UpdateOptions{})
	if err != nil {
		return fmt.Errorf("failed to update pod in AWS worker cluster %s: %w", p.clusterName, err)
	}

	key := fmt.Sprintf("%s/%s", pod.Namespace, pod.Name)
	p.podCache[key] = workerPod

	return nil
}

// DeletePod deletes a pod from the remote cluster
func (p *AWSProvider) DeletePod(ctx context.Context, namespace, name string) error {
	err := p.clientset.CoreV1().Pods(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if err != nil {
		return fmt.Errorf("failed to delete pod from AWS worker cluster %s: %w", p.clusterName, err)
	}

	key := fmt.Sprintf("%s/%s", namespace, name)
	delete(p.podCache, key)

	return nil
}

// GetPod retrieves a pod from the remote cluster
func (p *AWSProvider) GetPod(ctx context.Context, namespace, name string) (*corev1.Pod, error) {
	pod, err := p.clientset.CoreV1().Pods(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to get pod from AWS worker cluster %s: %w", p.clusterName, err)
	}

	// Update cache
	key := fmt.Sprintf("%s/%s", namespace, name)
	p.podCache[key] = pod

	return pod, nil
}

// GetPodStatus retrieves only the status of a pod
func (p *AWSProvider) GetPodStatus(ctx context.Context, namespace, name string) (*corev1.PodStatus, error) {
	pod, err := p.GetPod(ctx, namespace, name)
	if err != nil {
		return nil, err
	}
	return &pod.Status, nil
}

// GetPods returns all pods running in the remote cluster (that we created)
func (p *AWSProvider) GetPods(ctx context.Context) ([]*corev1.Pod, error) {
	// List pods with our label
	listOptions := metav1.ListOptions{
		LabelSelector: fmt.Sprintf("quantum.io/cluster=%s", p.clusterName),
	}

	podList, err := p.clientset.CoreV1().Pods("").List(ctx, listOptions)
	if err != nil {
		return nil, fmt.Errorf("failed to list pods from AWS worker cluster %s: %w", p.clusterName, err)
	}

	pods := make([]*corev1.Pod, len(podList.Items))
	for i := range podList.Items {
		pods[i] = &podList.Items[i]

		// Update cache
		key := fmt.Sprintf("%s/%s", podList.Items[i].Namespace, podList.Items[i].Name)
		p.podCache[key] = &podList.Items[i]
	}

	return pods, nil
}

// GetPodLogs streams logs from a pod in the remote cluster
func (p *AWSProvider) GetPodLogs(ctx context.Context, namespace, name, container string, opts *corev1.PodLogOptions) (io.ReadCloser, error) {
	if opts == nil {
		opts = &corev1.PodLogOptions{}
	}
	if container != "" {
		opts.Container = container
	}

	req := p.clientset.CoreV1().Pods(namespace).GetLogs(name, opts)
	stream, err := req.Stream(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to stream logs from AWS worker cluster %s: %w", p.clusterName, err)
	}

	return stream, nil
}

// NodeCapacity returns the capacity of this virtual node
func (p *AWSProvider) NodeCapacity() corev1.ResourceList {
	return p.capacity
}

// NodeConditions returns the conditions of this virtual node
func (p *AWSProvider) NodeConditions() []corev1.NodeCondition {
	return []corev1.NodeCondition{
		{
			Type:               corev1.NodeReady,
			Status:             corev1.ConditionTrue,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "KubeletReady",
			Message:            fmt.Sprintf("AWS worker cluster %s is ready", p.clusterName),
		},
		{
			Type:               corev1.NodeMemoryPressure,
			Status:             corev1.ConditionFalse,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "KubeletHasSufficientMemory",
			Message:            "kubelet has sufficient memory available",
		},
		{
			Type:               corev1.NodeDiskPressure,
			Status:             corev1.ConditionFalse,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "KubeletHasNoDiskPressure",
			Message:            "kubelet has no disk pressure",
		},
		{
			Type:               corev1.NodePIDPressure,
			Status:             corev1.ConditionFalse,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "KubeletHasSufficientPID",
			Message:            "kubelet has sufficient PID available",
		},
		{
			Type:               corev1.NodeNetworkUnavailable,
			Status:             corev1.ConditionFalse,
			LastHeartbeatTime:  metav1.Now(),
			LastTransitionTime: metav1.Now(),
			Reason:             "RouteCreated",
			Message:            "Cilium Cluster Mesh configured",
		},
	}
}

// NodeAddresses returns the addresses of this virtual node
func (p *AWSProvider) NodeAddresses() []corev1.NodeAddress {
	return []corev1.NodeAddress{
		{
			Type:    corev1.NodeHostName,
			Address: p.config.NodeName,
		},
		{
			Type:    corev1.NodeInternalIP,
			Address: "10.1.0.1", // Cilium Cluster Mesh will handle routing
		},
	}
}

// OperatingSystem returns the operating system for this provider
func (p *AWSProvider) OperatingSystem() string {
	return "linux"
}

// GetClusterInfo returns information about the AWS worker cluster
func (p *AWSProvider) GetClusterInfo(ctx context.Context) (*ClusterInfo, error) {
	// Query cluster resources
	nodes, err := p.clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list nodes in AWS cluster: %w", err)
	}

	var totalCPU, totalMemory, totalGPU int64
	var availableCPU, availableMemory, availableGPU int64
	gpuTypesMap := make(map[string]bool)

	for _, node := range nodes.Items {
		// Total capacity
		if cpu := node.Status.Capacity[corev1.ResourceCPU]; !cpu.IsZero() {
			totalCPU += cpu.MilliValue()
		}
		if mem := node.Status.Capacity[corev1.ResourceMemory]; !mem.IsZero() {
			totalMemory += mem.Value()
		}
		if gpu := node.Status.Capacity["nvidia.com/gpu"]; !gpu.IsZero() {
			totalGPU += gpu.Value()
		}

		// Available (allocatable)
		if cpu := node.Status.Allocatable[corev1.ResourceCPU]; !cpu.IsZero() {
			availableCPU += cpu.MilliValue()
		}
		if mem := node.Status.Allocatable[corev1.ResourceMemory]; !mem.IsZero() {
			availableMemory += mem.Value()
		}
		if gpu := node.Status.Allocatable["nvidia.com/gpu"]; !gpu.IsZero() {
			availableGPU += gpu.Value()
		}

		// GPU types
		if gpuType, ok := node.Labels["node.kubernetes.io/instance-type"]; ok {
			gpuTypesMap[gpuType] = true
		}
	}

	gpuTypes := make([]string, 0, len(gpuTypesMap))
	for gpuType := range gpuTypesMap {
		gpuTypes = append(gpuTypes, gpuType)
	}

	// Query pending pods (queue depth)
	pods, err := p.clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{
		FieldSelector: "status.phase=Pending",
	})
	queueDepth := 0
	if err == nil {
		queueDepth = len(pods.Items)
	}

	return &ClusterInfo{
		Name:            p.clusterName,
		Cloud:           "aws",
		Region:          p.region,
		Endpoint:        p.clientset.RESTClient().Get().URL().Host,
		AvailableCPU:    availableCPU,
		AvailableGPU:    availableGPU,
		AvailableMemory: availableMemory,
		TotalCPU:        totalCPU,
		TotalGPU:        totalGPU,
		TotalMemory:     totalMemory,
		GPUTypes:        gpuTypes,
		QueueDepth:      queueDepth,
		// Pricing would be queried from AWS Pricing API
		CPUCostPerHour: 0.05,  // Placeholder
		GPUCostPerHour: 8.50,  // Placeholder for p4d.24xlarge spot
	}, nil
}
