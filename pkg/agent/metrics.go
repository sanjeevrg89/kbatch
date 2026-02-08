// Package agent provides cluster agent functionality
package agent

import (
	"context"
	"log"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MetricsCollector collects GPU and job metrics from the cluster
type MetricsCollector struct {
	k8sClient *k8s.Client
	clusterID string
}

// NewMetricsCollector creates a new metrics collector
func NewMetricsCollector(k8sClient *k8s.Client, clusterID string) *MetricsCollector {
	return &MetricsCollector{
		k8sClient: k8sClient,
		clusterID: clusterID,
	}
}

// Collect collects current metrics from the cluster
func (m *MetricsCollector) Collect(ctx context.Context) (*MetricsReport, error) {
	report := &MetricsReport{
		ClusterID:  m.clusterID,
		Timestamp:  time.Now(),
		GPUMetrics: make([]GPUMetrics, 0),
		JobMetrics: make(map[string]JobMetrics),
	}

	// Collect GPU metrics from nodes
	gpuMetrics, err := m.collectGPUMetrics(ctx)
	if err != nil {
		log.Printf("Warning: Failed to collect GPU metrics: %v", err)
	} else {
		report.GPUMetrics = gpuMetrics
	}

	return report, nil
}

// collectGPUMetrics collects GPU metrics from all nodes
func (m *MetricsCollector) collectGPUMetrics(ctx context.Context) ([]GPUMetrics, error) {
	if m.k8sClient == nil {
		return nil, nil
	}

	clientset := m.k8sClient.GetClientset()
	if clientset == nil {
		return nil, nil
	}

	// List all nodes
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	var metrics []GPUMetrics

	for _, node := range nodes.Items {
		// Check if node has GPU resources
		gpuQuantity, hasGPU := node.Status.Capacity[corev1.ResourceName("nvidia.com/gpu")]
		if !hasGPU {
			continue
		}

		gpuCount := int(gpuQuantity.Value())
		gpuType := getGPUType(&node)

		// Create metrics for each GPU (simplified - in production, use DCGM)
		for i := 0; i < gpuCount; i++ {
			metrics = append(metrics, GPUMetrics{
				NodeName:    node.Name,
				GPUIndex:    i,
				GPUType:     gpuType,
				Utilization: 0, // Would come from DCGM in production
				MemoryUsed:  0,
				MemoryTotal: 0,
				Temperature: 0,
				PowerUsage:  0,
			})
		}
	}

	return metrics, nil
}

// getGPUType extracts GPU type from node labels
func getGPUType(node *corev1.Node) string {
	// Check common GPU type labels
	if gpuType, ok := node.Labels["nvidia.com/gpu.product"]; ok {
		return gpuType
	}
	if gpuType, ok := node.Labels["gpu-type"]; ok {
		return gpuType
	}
	if gpuType, ok := node.Labels["node.kubernetes.io/instance-type"]; ok {
		// Map instance types to GPU types
		return instanceTypeToGPU(gpuType)
	}
	return "unknown"
}

// instanceTypeToGPU maps cloud instance types to GPU types
func instanceTypeToGPU(instanceType string) string {
	// AWS instance types
	gpuMap := map[string]string{
		"p4d.24xlarge":  "A100",
		"p4de.24xlarge": "A100",
		"p5.48xlarge":   "H100",
		"g5.xlarge":     "A10G",
		"g5.2xlarge":    "A10G",
		"g5.4xlarge":    "A10G",
		"g5.8xlarge":    "A10G",
		"g5.12xlarge":   "A10G",
		"g5.16xlarge":   "A10G",
		"g5.24xlarge":   "A10G",
		"g5.48xlarge":   "A10G",
	}

	if gpu, ok := gpuMap[instanceType]; ok {
		return gpu
	}
	return instanceType
}

// CollectGPUCapacity returns the total GPU capacity of the cluster
func (m *MetricsCollector) CollectGPUCapacity(ctx context.Context) (*GPUCapacity, error) {
	if m.k8sClient == nil {
		return &GPUCapacity{GPUsByType: make(map[string]int)}, nil
	}

	clientset := m.k8sClient.GetClientset()
	if clientset == nil {
		return &GPUCapacity{GPUsByType: make(map[string]int)}, nil
	}

	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	capacity := &GPUCapacity{
		GPUsByType: make(map[string]int),
	}

	for _, node := range nodes.Items {
		// Get GPU capacity
		gpuQuantity, hasGPU := node.Status.Capacity[corev1.ResourceName("nvidia.com/gpu")]
		if !hasGPU {
			continue
		}

		gpuCount := int(gpuQuantity.Value())
		capacity.TotalGPUs += gpuCount

		// Get allocatable GPUs
		allocatableQuantity, hasAllocatable := node.Status.Allocatable[corev1.ResourceName("nvidia.com/gpu")]
		if hasAllocatable {
			capacity.AvailableGPUs += int(allocatableQuantity.Value())
		}

		// Track by GPU type
		gpuType := getGPUType(&node)
		capacity.GPUsByType[gpuType] += gpuCount
	}

	capacity.AllocatedGPUs = capacity.TotalGPUs - capacity.AvailableGPUs

	return capacity, nil
}
