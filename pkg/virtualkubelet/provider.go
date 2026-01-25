package virtualkubelet

import (
	"context"
	"io"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// Provider is the interface for Virtual Kubelet providers
// Each provider represents a connection to a remote Kubernetes worker cluster
type Provider interface {
	// CreatePod creates a pod in the remote cluster
	CreatePod(ctx context.Context, pod *corev1.Pod) error

	// UpdatePod updates a pod in the remote cluster
	UpdatePod(ctx context.Context, pod *corev1.Pod) error

	// DeletePod deletes a pod from the remote cluster
	DeletePod(ctx context.Context, namespace, name string) error

	// GetPod retrieves pod status from the remote cluster
	GetPod(ctx context.Context, namespace, name string) (*corev1.Pod, error)

	// GetPodStatus retrieves only the status of a pod
	GetPodStatus(ctx context.Context, namespace, name string) (*corev1.PodStatus, error)

	// GetPods returns all pods running in the remote cluster
	GetPods(ctx context.Context) ([]*corev1.Pod, error)

	// GetPodLogs streams logs from a pod in the remote cluster
	GetPodLogs(ctx context.Context, namespace, name, container string, opts *corev1.PodLogOptions) (io.ReadCloser, error)

	// NodeCapacity returns the capacity of this virtual node (aggregate of remote cluster)
	NodeCapacity() corev1.ResourceList

	// NodeConditions returns the conditions of this virtual node
	NodeConditions() []corev1.NodeCondition

	// NodeAddresses returns the addresses of this virtual node
	NodeAddresses() []corev1.NodeAddress

	// OperatingSystem returns the operating system for this provider
	OperatingSystem() string
}

// NodeConfig contains configuration for a virtual node
type NodeConfig struct {
	// Name of the virtual node (e.g., "aws-worker-1", "gcp-worker-1")
	Name string

	// Cloud provider (aws, gcp, azure)
	Cloud string

	// Region where the worker cluster is located
	Region string

	// Capacity of the worker cluster (aggregate resources)
	Capacity corev1.ResourceList

	// Labels to apply to the virtual node
	Labels map[string]string

	// Taints to apply to the virtual node
	Taints []corev1.Taint
}

// ClusterInfo contains information about a worker cluster
type ClusterInfo struct {
	// Name of the cluster
	Name string

	// Cloud provider
	Cloud string

	// Region
	Region string

	// Endpoint of the cluster API server
	Endpoint string

	// Available resources
	AvailableCPU int64
	AvailableGPU int64
	AvailableMemory int64

	// Total resources
	TotalCPU int64
	TotalGPU int64
	TotalMemory int64

	// Cost per hour
	CPUCostPerHour float64
	GPUCostPerHour float64

	// GPU types available
	GPUTypes []string

	// Queue depth (number of pending pods)
	QueueDepth int
}

// ProviderConfig contains configuration for creating a provider
type ProviderConfig struct {
	// ClusterName is the name of the remote worker cluster
	ClusterName string

	// Cloud is the cloud provider (aws, gcp)
	Cloud string

	// Region is the cloud region
	Region string

	// KubeconfigPath is the path to kubeconfig for the remote cluster
	KubeconfigPath string

	// Kubeconfig is the raw kubeconfig content (alternative to path)
	Kubeconfig []byte

	// NodeName is the name of the virtual node to register
	NodeName string

	// Capacity is the advertised capacity of the virtual node
	Capacity corev1.ResourceList

	// Labels for the virtual node
	Labels map[string]string
}

// DefaultCapacity returns default capacity for a virtual node
// This represents a large worker cluster with many GPUs
func DefaultCapacity() corev1.ResourceList {
	return corev1.ResourceList{
		corev1.ResourceCPU:    *resourceQuantity("1000000m"),    // 1000 CPUs
		corev1.ResourceMemory: *resourceQuantity("4Ti"),         // 4 TiB RAM
		corev1.ResourcePods:   *resourceQuantity("10000"),       // 10K pods
		"nvidia.com/gpu":      *resourceQuantity("200"),         // 200 GPUs
	}
}

// resourceQuantity is a helper to create resource quantities
func resourceQuantity(s string) *resource.Quantity {
	q := resource.MustParse(s)
	return &q
}
