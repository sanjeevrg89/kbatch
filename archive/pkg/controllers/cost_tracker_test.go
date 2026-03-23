//go:build ignore

package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/lifeiscrazy/quantumhpc/pkg/billing"
	"github.com/stretchr/testify/assert"
)

// mockPricingProvider implements billing.PricingProvider for testing
type mockPricingProvider struct{}

func (m *mockPricingProvider) GetComputePrice(ctx context.Context, cloud billing.CloudProvider, instanceType string, region string) (float64, error) {
	// Return mock pricing
	return 1.0, nil
}

func (m *mockPricingProvider) GetStoragePrice(ctx context.Context, cloud billing.CloudProvider, storageType string, region string) (float64, error) {
	return 0.1, nil
}

func (m *mockPricingProvider) GetNetworkPrice(ctx context.Context, cloud billing.CloudProvider, region string) (float64, error) {
	return 0.05, nil
}

func TestCostTrackerController_detectWorkloadType(t *testing.T) {
	controller := &CostTrackerController{}

	tests := []struct {
		name         string
		labels       map[string]string
		annotations  map[string]string
		expectedType billing.Framework
		expectedBool bool
	}{
		{
			name: "PyTorch training job",
			labels: map[string]string{
				"training.kubeflow.org/job-name":     "pytorch-job",
				"training.kubeflow.org/operator-name": "pytorchjob-controller",
			},
			expectedType: billing.FrameworkPyTorch,
			expectedBool: true,
		},
		{
			name: "TensorFlow training job",
			labels: map[string]string{
				"training.kubeflow.org/job-name":     "tf-job",
				"training.kubeflow.org/operator-name": "tfjob-controller",
			},
			expectedType: billing.FrameworkTensorFlow,
			expectedBool: true,
		},
		{
			name: "Ray cluster",
			labels: map[string]string{
				"ray.io/cluster": "ray-cluster-1",
			},
			expectedType: billing.FrameworkRay,
			expectedBool: true,
		},
		{
			name: "MPI job",
			labels: map[string]string{
				"mpi-job-name": "mpi-job-1",
			},
			expectedType: billing.FrameworkMPI,
			expectedBool: true,
		},
		{
			name: "Spark job",
			labels: map[string]string{
				"spark-app-selector": "spark-app-1",
			},
			expectedType: billing.FrameworkSpark,
			expectedBool: true,
		},
		{
			name: "Dask cluster",
			labels: map[string]string{
				"dask.org/cluster-name": "dask-cluster-1",
			},
			expectedType: billing.FrameworkDask,
			expectedBool: true,
		},
		{
			name: "JAX job via annotation",
			labels: map[string]string{
				"training.kubeflow.org/job-name": "jax-job",
			},
			annotations: map[string]string{
				"quantum.io/framework": "jax",
			},
			expectedType: billing.FrameworkJAX,
			expectedBool: true,
		},
		{
			name: "vLLM inference",
			labels: map[string]string{
				"app": "vllm",
			},
			expectedType: billing.FrameworkVLLM,
			expectedBool: true,
		},
		{
			name: "Generic Kubernetes Job",
			labels: map[string]string{
				"job-name": "generic-job",
			},
			annotations: map[string]string{
				"quantum.io/original-scheduler": "slurm",
			},
			expectedType: billing.FrameworkGeneric,
			expectedBool: true,
		},
		{
			name:         "non-workload pod",
			labels:       map[string]string{},
			expectedType: billing.FrameworkGeneric,
			expectedBool: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      tt.labels,
					Annotations: tt.annotations,
				},
			}

			framework, isWorkload := controller.detectWorkloadType(pod)
			assert.Equal(t, tt.expectedType, framework)
			assert.Equal(t, tt.expectedBool, isWorkload)
		})
	}
}

func TestCostTrackerController_extractJobID(t *testing.T) {
	controller := &CostTrackerController{}

	tests := []struct {
		name         string
		labels       map[string]string
		namespace    string
		podName      string
		expectedID   string
	}{
		{
			name: "Kubeflow PyTorch job",
			labels: map[string]string{
				"training.kubeflow.org/job-name": "pytorch-job-1",
			},
			namespace:  "default",
			podName:    "pytorch-job-1-worker-0",
			expectedID: "default-pytorch-job-1",
		},
		{
			name: "Ray cluster",
			labels: map[string]string{
				"ray.io/cluster": "ray-cluster-1",
			},
			namespace:  "production",
			podName:    "ray-head",
			expectedID: "production-ray-cluster-1",
		},
		{
			name: "MPI job",
			labels: map[string]string{
				"mpi-job-name": "mpi-job-1",
			},
			namespace:  "default",
			podName:    "mpi-worker-0",
			expectedID: "default-mpi-job-1",
		},
		{
			name:      "fallback to pod name",
			labels:    map[string]string{},
			namespace: "default",
			podName:   "my-pod-12345",
			expectedID: "default-my-pod-12345",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name:      tt.podName,
					Namespace: tt.namespace,
					Labels:    tt.labels,
				},
			}

			jobID := controller.extractJobID(pod)
			assert.Equal(t, tt.expectedID, jobID)
		})
	}
}

func TestCostTrackerController_extractCustomerID(t *testing.T) {
	controller := &CostTrackerController{}

	tests := []struct {
		name           string
		annotations    map[string]string
		labels         map[string]string
		namespace      string
		expectedID     string
	}{
		{
			name: "customer from annotation",
			annotations: map[string]string{
				"quantum.io/customer-id": "customer-123",
			},
			labels:     map[string]string{},
			namespace:  "default",
			expectedID: "customer-123",
		},
		{
			name:       "customer from label",
			annotations: map[string]string{},
			labels: map[string]string{
				"quantum.io/customer-id": "customer-456",
			},
			namespace:  "production",
			expectedID: "customer-456",
		},
		{
			name:        "fallback to namespace",
			annotations: map[string]string{},
			labels:      map[string]string{},
			namespace:   "customer-789",
			expectedID:  "customer-789",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Namespace:   tt.namespace,
					Annotations: tt.annotations,
					Labels:      tt.labels,
				},
			}

			customerID := controller.extractCustomerID(pod)
			assert.Equal(t, tt.expectedID, customerID)
		})
	}
}

func TestCostTrackerController_extractResources(t *testing.T) {
	controller := &CostTrackerController{}

	tests := []struct {
		name               string
		pod                *corev1.Pod
		expectedCPUCores   int
		expectedMemoryGB   int
		expectedGPUCount   int
		expectedInferentia int
		expectedTPUCount   int
	}{
		{
			name: "GPU workload",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "gpu-pod",
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: "worker",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:                      resource.MustParse("8"),
									corev1.ResourceMemory:                   resource.MustParse("32Gi"),
									corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("4"),
								},
							},
						},
					},
				},
			},
			expectedCPUCores: 8,
			expectedMemoryGB: 32,
			expectedGPUCount: 4,
		},
		{
			name: "Inferentia workload",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "inferentia-pod",
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: "worker",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:                            resource.MustParse("4"),
									corev1.ResourceMemory:                         resource.MustParse("16Gi"),
									corev1.ResourceName("aws.amazon.com/neuron"): resource.MustParse("8"),
								},
							},
						},
					},
				},
			},
			expectedCPUCores:   4,
			expectedMemoryGB:   16,
			expectedInferentia: 8,
		},
		{
			name: "TPU workload",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "tpu-pod",
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: "worker",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:                      resource.MustParse("8"),
									corev1.ResourceMemory:                   resource.MustParse("64Gi"),
									corev1.ResourceName("google.com/tpu"): resource.MustParse("4"),
								},
							},
						},
					},
				},
			},
			expectedCPUCores: 8,
			expectedMemoryGB: 64,
			expectedTPUCount: 4,
		},
		{
			name: "multi-container aggregation",
			pod: &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "multi-container-pod",
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name: "worker-1",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:                      resource.MustParse("4"),
									corev1.ResourceMemory:                   resource.MustParse("16Gi"),
									corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("2"),
								},
							},
						},
						{
							Name: "worker-2",
							Resources: corev1.ResourceRequirements{
								Requests: corev1.ResourceList{
									corev1.ResourceCPU:                      resource.MustParse("4"),
									corev1.ResourceMemory:                   resource.MustParse("16Gi"),
									corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("2"),
								},
							},
						},
					},
				},
			},
			expectedCPUCores: 8,
			expectedMemoryGB: 32,
			expectedGPUCount: 4,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resources := controller.extractResources(tt.pod)

			assert.Equal(t, tt.expectedCPUCores, resources.CPUCores)
			assert.Equal(t, tt.expectedMemoryGB, resources.MemoryGB)
			assert.Equal(t, tt.expectedGPUCount, resources.GPUCount)
			assert.Equal(t, tt.expectedInferentia, resources.InferentiaCount)
			assert.Equal(t, tt.expectedTPUCount, resources.TPUCount)
		})
	}
}

func TestCostTrackerController_detectCloud(t *testing.T) {
	controller := &CostTrackerController{}

	tests := []struct {
		name         string
		annotations  map[string]string
		labels       map[string]string
		nodeName     string
		expectedCloud billing.CloudProvider
	}{
		{
			name: "AWS from annotation",
			annotations: map[string]string{
				"quantum.io/cloud": "aws",
			},
			expectedCloud: billing.ProviderAWS,
		},
		{
			name: "GCP from annotation",
			annotations: map[string]string{
				"quantum.io/cloud": "gcp",
			},
			expectedCloud: billing.ProviderGCP,
		},
		{
			name: "Azure from annotation",
			annotations: map[string]string{
				"quantum.io/cloud": "azure",
			},
			expectedCloud: billing.ProviderAzure,
		},
		{
			name:     "AWS from node name",
			nodeName: "ip-10-0-1-23.ec2.internal",
			expectedCloud: billing.ProviderAWS,
		},
		{
			name:     "GKE node",
			nodeName: "gke-cluster-default-pool-abc123-def",
			expectedCloud: billing.ProviderGCP,
		},
		{
			name:     "AKS node",
			nodeName: "aks-nodepool-abc123-vmss000000",
			expectedCloud: billing.ProviderAzure,
		},
		{
			name:     "AWS from cluster label",
			labels: map[string]string{
				"quantum.io/cluster": "aws-prod-us-east-1",
			},
			expectedCloud: billing.ProviderAWS,
		},
		{
			name:     "GCP from cluster label",
			labels: map[string]string{
				"quantum.io/cluster": "gcp-prod-us-central1",
			},
			expectedCloud: billing.ProviderGCP,
		},
		{
			name:         "default to AWS",
			expectedCloud: billing.ProviderAWS,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Annotations: tt.annotations,
					Labels:      tt.labels,
				},
				Spec: corev1.PodSpec{
					NodeName: tt.nodeName,
				},
			}

			cloud := controller.detectCloud(pod)
			assert.Equal(t, tt.expectedCloud, cloud)
		})
	}
}

func TestCostTrackerController_Reconcile_NonWorkloadPod(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "non-workload-pod",
			Namespace: "default",
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()
	controller := &CostTrackerController{
		Client: fakeClient,
		Scheme: scheme,
		// Don't set CostTracker for this test as we're testing non-workload pods
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "non-workload-pod",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestCostTrackerController_Reconcile_PodNotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	corev1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	controller := &CostTrackerController{
		Client: fakeClient,
		Scheme: scheme,
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "non-existent-pod",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestCostTrackerController_extractResources_NodeSelectors(t *testing.T) {
	controller := &CostTrackerController{}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pod",
			Annotations: map[string]string{
				"quantum.io/instance-type": "p4d.24xlarge",
			},
		},
		Spec: corev1.PodSpec{
			NodeSelector: map[string]string{
				"gpu-type":         "a100-80gb",
				"accelerator-type": "a100",
			},
			Containers: []corev1.Container{
				{
					Name: "worker",
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{
							corev1.ResourceCPU:                      resource.MustParse("8"),
							corev1.ResourceMemory:                   resource.MustParse("32Gi"),
							corev1.ResourceName("nvidia.com/gpu"): resource.MustParse("8"),
						},
					},
				},
			},
		},
	}

	resources := controller.extractResources(pod)

	assert.Equal(t, "a100-80gb", resources.GPUType)
	assert.Equal(t, "a100", resources.AcceleratorType)
	assert.Equal(t, "p4d.24xlarge", resources.InstanceType)
	assert.Equal(t, 8, resources.GPUCount)
}
