// Native Kubernetes backend for inference workloads
// Uses Deployments + HPA + Karpenter + DRA (not Kueue queuing)
package meta

import (
	"context"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// NativeK8sDriver implements BackendDriver for native Kubernetes
// Best for: inference workloads that need autoscaling, low latency
// Uses: Deployments, HPA, Karpenter, MIG, time-slicing, DRA
type NativeK8sDriver struct {
	client    client.Client
	namespace string
}

// NewNativeK8sDriver creates a native K8s backend driver
func NewNativeK8sDriver(k8sClient client.Client, namespace string) *NativeK8sDriver {
	return &NativeK8sDriver{
		client:    k8sClient,
		namespace: namespace,
	}
}

// Name returns the backend name
func (d *NativeK8sDriver) Name() SchedulerBackend {
	return BackendNativeK8s
}

// Capabilities returns native K8s capabilities
func (d *NativeK8sDriver) Capabilities() *BackendCapabilities {
	return &BackendCapabilities{
		Backend:                BackendNativeK8s,
		SupportsGangScheduling: false, // Not native
		SupportsTopologyAware:  false, // Limited
		SupportsPreemption:     true,  // Via priority classes
		SupportsCheckpointing:  false,
		SupportsFairShare:      false,
		SupportsBackfill:       false,
		SupportsMultiCluster:   false,
		SupportsDRA:            true,  // K8s 1.30+
		SupportsMIG:            true,  // NVIDIA MIG
		SupportsTimeSlicing:    true,  // GPU time-slicing
		SupportsKarpenter:      true,  // Node autoscaling
		MaxNodesPerJob:         100,   // Per deployment
		MaxGPUsPerJob:          64,    // Per deployment
		SchedulingLatencyP99:   50 * time.Millisecond, // Fast for inference
		OptimalWorkloadClasses: []WorkloadClass{
			ClassRealtimeInference,
			ClassBatchInference,
			ClassStreamInference,
		},
	}
}

// Health checks native K8s health
func (d *NativeK8sDriver) Health(ctx context.Context) (*BackendHealth, error) {
	// List deployments to check health
	var deployments appsv1.DeploymentList
	if err := d.client.List(ctx, &deployments, client.InNamespace(d.namespace)); err != nil {
		return &BackendHealth{
			Backend: BackendNativeK8s,
			Healthy: false,
		}, err
	}

	return &BackendHealth{
		Backend:       BackendNativeK8s,
		Healthy:       true,
		QueueDepth:    0, // No queue - deployments run immediately
		PendingJobs:   0,
		AvailableGPUs: 0, // Would need node API to calculate
		LastHeartbeat: time.Now(),
	}, nil
}

// InferenceConfig holds inference-specific configuration
type InferenceConfig struct {
	// Autoscaling
	MinReplicas     int32
	MaxReplicas     int32
	TargetCPUUtil   int32  // Target CPU utilization percentage
	TargetMemoryUtil int32 // Target memory utilization percentage

	// GPU configuration
	GPUType         string // h100, a100, l4, t4
	GPUsPerReplica  int
	UseMIG          bool   // Use Multi-Instance GPU
	MIGProfile      string // e.g., "1g.5gb", "2g.10gb", "3g.20gb"
	UseTimeSlicing  bool   // Share GPU across pods
	UseDRA          bool   // Use Dynamic Resource Allocation

	// Karpenter hints
	NodePoolHints   map[string]string // e.g., "karpenter.sh/capacity-type": "spot"

	// Service configuration
	ServiceType     corev1.ServiceType // ClusterIP, LoadBalancer, NodePort
	Port            int32
	TargetPort      int32
}

// Submit creates a Deployment + Service + HPA for inference
func (d *NativeK8sDriver) Submit(ctx context.Context, workload interface{}, config map[string]interface{}) (string, error) {
	// Extract inference config from config map
	inferenceConfig := d.parseInferenceConfig(config)

	// Type assertion to get the container spec or deployment
	var deployment *appsv1.Deployment
	var err error

	switch w := workload.(type) {
	case *appsv1.Deployment:
		deployment = w
	case *corev1.PodTemplateSpec:
		deployment = d.createDeploymentFromTemplate(w, inferenceConfig)
	default:
		return "", fmt.Errorf("unsupported workload type for native K8s: %T", workload)
	}

	// Add Karpenter annotations for autoscaling
	if deployment.Spec.Template.Annotations == nil {
		deployment.Spec.Template.Annotations = make(map[string]string)
	}

	// Add GPU resource requests based on config
	d.configureGPUResources(deployment, inferenceConfig)

	// Add Karpenter hints
	for k, v := range inferenceConfig.NodePoolHints {
		deployment.Spec.Template.Annotations[k] = v
	}

	// Create the deployment
	if err = d.client.Create(ctx, deployment); err != nil {
		return "", fmt.Errorf("failed to create deployment: %w", err)
	}

	// Create HPA for autoscaling
	hpa := d.createHPA(deployment, inferenceConfig)
	if err = d.client.Create(ctx, hpa); err != nil {
		// Deployment created but HPA failed - log but continue
		fmt.Printf("Warning: HPA creation failed: %v\n", err)
	}

	// Create Service if port specified
	if inferenceConfig.Port > 0 {
		svc := d.createService(deployment, inferenceConfig)
		if err = d.client.Create(ctx, svc); err != nil {
			fmt.Printf("Warning: Service creation failed: %v\n", err)
		}
	}

	return fmt.Sprintf("%s/%s", deployment.Namespace, deployment.Name), nil
}

// parseInferenceConfig extracts inference config from map
func (d *NativeK8sDriver) parseInferenceConfig(config map[string]interface{}) *InferenceConfig {
	ic := &InferenceConfig{
		MinReplicas:    1,
		MaxReplicas:    10,
		TargetCPUUtil:  80,
		GPUsPerReplica: 1,
		ServiceType:    corev1.ServiceTypeClusterIP,
		Port:           8080,
		TargetPort:     8080,
		NodePoolHints:  make(map[string]string),
	}

	if v, ok := config["min_replicas"].(int32); ok {
		ic.MinReplicas = v
	}
	if v, ok := config["max_replicas"].(int32); ok {
		ic.MaxReplicas = v
	}
	if v, ok := config["gpu_type"].(string); ok {
		ic.GPUType = v
	}
	if v, ok := config["gpus_per_replica"].(int); ok {
		ic.GPUsPerReplica = v
	}
	if v, ok := config["use_mig"].(bool); ok {
		ic.UseMIG = v
	}
	if v, ok := config["mig_profile"].(string); ok {
		ic.MIGProfile = v
	}
	if v, ok := config["use_time_slicing"].(bool); ok {
		ic.UseTimeSlicing = v
	}
	if v, ok := config["use_dra"].(bool); ok {
		ic.UseDRA = v
	}
	if v, ok := config["use_spot"].(bool); ok && v {
		ic.NodePoolHints["karpenter.sh/capacity-type"] = "spot"
	}
	if v, ok := config["service_type"].(corev1.ServiceType); ok {
		ic.ServiceType = v
	}
	if v, ok := config["port"].(int32); ok {
		ic.Port = v
	}

	return ic
}

// createDeploymentFromTemplate creates a Deployment from a PodTemplate
func (d *NativeK8sDriver) createDeploymentFromTemplate(template *corev1.PodTemplateSpec, config *InferenceConfig) *appsv1.Deployment {
	replicas := config.MinReplicas

	return &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      template.Name,
			Namespace: d.namespace,
			Labels:    template.Labels,
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: template.Labels,
			},
			Template: *template,
		},
	}
}

// configureGPUResources sets up GPU requests based on config
func (d *NativeK8sDriver) configureGPUResources(deployment *appsv1.Deployment, config *InferenceConfig) {
	if len(deployment.Spec.Template.Spec.Containers) == 0 {
		return
	}

	container := &deployment.Spec.Template.Spec.Containers[0]
	if container.Resources.Limits == nil {
		container.Resources.Limits = make(corev1.ResourceList)
	}
	if container.Resources.Requests == nil {
		container.Resources.Requests = make(corev1.ResourceList)
	}

	// Configure GPU resources based on mode
	if config.UseMIG && config.MIGProfile != "" {
		// MIG profile format: nvidia.com/mig-<profile>
		migResource := corev1.ResourceName(fmt.Sprintf("nvidia.com/mig-%s", config.MIGProfile))
		container.Resources.Limits[migResource] = resource.MustParse("1")
		container.Resources.Requests[migResource] = resource.MustParse("1")
	} else if config.UseTimeSlicing {
		// Time-slicing uses regular GPU resource but with scheduler config
		// The actual time-slicing is configured at the cluster level
		gpuQuantity := resource.MustParse(fmt.Sprintf("%d", config.GPUsPerReplica))
		container.Resources.Limits[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity
		container.Resources.Requests[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity

		// Add time-slicing annotation
		if deployment.Spec.Template.Annotations == nil {
			deployment.Spec.Template.Annotations = make(map[string]string)
		}
		deployment.Spec.Template.Annotations["nvidia.com/time-slicing.enabled"] = "true"
	} else {
		// Standard GPU allocation
		gpuQuantity := resource.MustParse(fmt.Sprintf("%d", config.GPUsPerReplica))
		container.Resources.Limits[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity
		container.Resources.Requests[corev1.ResourceName("nvidia.com/gpu")] = gpuQuantity
	}

	// Add GPU type node selector if specified
	if config.GPUType != "" {
		if deployment.Spec.Template.Spec.NodeSelector == nil {
			deployment.Spec.Template.Spec.NodeSelector = make(map[string]string)
		}
		deployment.Spec.Template.Spec.NodeSelector["nvidia.com/gpu.product"] = config.GPUType
	}
}

// createHPA creates a HorizontalPodAutoscaler
func (d *NativeK8sDriver) createHPA(deployment *appsv1.Deployment, config *InferenceConfig) *autoscalingv2.HorizontalPodAutoscaler {
	utilizationType := autoscalingv2.UtilizationMetricType
	return &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name:      deployment.Name,
			Namespace: deployment.Namespace,
		},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{
				APIVersion: "apps/v1",
				Kind:       "Deployment",
				Name:       deployment.Name,
			},
			MinReplicas: &config.MinReplicas,
			MaxReplicas: config.MaxReplicas,
			Metrics: []autoscalingv2.MetricSpec{
				{
					Type: autoscalingv2.ResourceMetricSourceType,
					Resource: &autoscalingv2.ResourceMetricSource{
						Name: corev1.ResourceCPU,
						Target: autoscalingv2.MetricTarget{
							Type:               utilizationType,
							AverageUtilization: &config.TargetCPUUtil,
						},
					},
				},
			},
		},
	}
}

// createService creates a Service for the deployment
func (d *NativeK8sDriver) createService(deployment *appsv1.Deployment, config *InferenceConfig) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      deployment.Name,
			Namespace: deployment.Namespace,
		},
		Spec: corev1.ServiceSpec{
			Selector: deployment.Spec.Selector.MatchLabels,
			Type:     config.ServiceType,
			Ports: []corev1.ServicePort{
				{
					Port:       config.Port,
					TargetPort: intstr.FromInt32(config.TargetPort),
				},
			},
		},
	}
}


// GetStatus gets deployment status
func (d *NativeK8sDriver) GetStatus(ctx context.Context, jobID string) (*JobStatus, error) {
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return nil, err
	}

	var deployment appsv1.Deployment
	if err := d.client.Get(ctx, types.NamespacedName{Namespace: namespace, Name: name}, &deployment); err != nil {
		return nil, err
	}

	status := &JobStatus{
		JobID:          jobID,
		Name:           deployment.Name,
		Backend:        BackendNativeK8s,
		NodesAllocated: int(deployment.Status.ReadyReplicas),
	}

	// Determine status from deployment conditions
	if deployment.Status.ReadyReplicas == *deployment.Spec.Replicas {
		status.Status = "running"
	} else if deployment.Status.ReadyReplicas > 0 {
		status.Status = "scaling"
	} else {
		status.Status = "pending"
	}

	return status, nil
}

// Cancel deletes the deployment and associated resources
func (d *NativeK8sDriver) Cancel(ctx context.Context, jobID string) error {
	namespace, name, err := parseJobID(jobID)
	if err != nil {
		return err
	}

	// Delete deployment
	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	if err := d.client.Delete(ctx, deployment); err != nil {
		return err
	}

	// Delete HPA
	hpa := &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	_ = d.client.Delete(ctx, hpa) // Ignore error if HPA doesn't exist

	// Delete Service
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
	}
	_ = d.client.Delete(ctx, svc) // Ignore error if Service doesn't exist

	return nil
}

// ListJobs lists deployments
func (d *NativeK8sDriver) ListJobs(ctx context.Context, filter JobFilter) ([]*JobStatus, error) {
	var deployments appsv1.DeploymentList

	listOpts := []client.ListOption{}
	if filter.Cluster != nil {
		listOpts = append(listOpts, client.InNamespace(*filter.Cluster))
	}

	if err := d.client.List(ctx, &deployments, listOpts...); err != nil {
		return nil, err
	}

	var jobs []*JobStatus
	for _, d := range deployments.Items {
		status := &JobStatus{
			JobID:          fmt.Sprintf("%s/%s", d.Namespace, d.Name),
			Name:           d.Name,
			Backend:        BackendNativeK8s,
			NodesAllocated: int(d.Status.ReadyReplicas),
		}

		if d.Status.ReadyReplicas == *d.Spec.Replicas {
			status.Status = "running"
		} else {
			status.Status = "scaling"
		}

		if filter.Status != nil && status.Status != *filter.Status {
			continue
		}

		jobs = append(jobs, status)
	}

	return jobs, nil
}
