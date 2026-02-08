package controllers

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrl "sigs.k8s.io/controller-runtime"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiKueueRouterController_extractRequirements(t *testing.T) {
	controller := &MultiKueueRouterController{}

	tests := []struct {
		name                string
		workload            *kueuev1beta1.Workload
		expectedCPUCores    int
		expectedMemoryGB    int
		expectedGPUCount    int
		expectedGPUType     string
		expectedTPUCount    int
		expectedReplicas    int
	}{
		{
			name: "GPU workload",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-workload",
					Namespace: "default",
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{
						{
							Name:  "main",
							Count: 2,
							Template: corev1.PodTemplateSpec{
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
									NodeSelector: map[string]string{
										"gpu-type": "a100",
									},
								},
							},
						},
					},
				},
			},
			expectedCPUCores: 8,
			expectedMemoryGB: 32,
			expectedGPUCount: 4,
			expectedGPUType:  "a100",
			expectedReplicas: 2,
		},
		{
			name: "TPU workload",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-workload",
					Namespace: "default",
					Annotations: map[string]string{
						"quantum.io/tpu-version": "v5p",
					},
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{
						{
							Name:  "main",
							Count: 1,
							Template: corev1.PodTemplateSpec{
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
						},
					},
				},
			},
			expectedCPUCores: 8,
			expectedMemoryGB: 64,
			expectedTPUCount: 4,
			expectedReplicas: 1,
		},
		{
			name: "Inferentia workload",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-workload",
					Namespace: "default",
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{
						{
							Name:  "main",
							Count: 1,
							Template: corev1.PodTemplateSpec{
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
						},
					},
				},
			},
			expectedCPUCores: 4,
			expectedMemoryGB: 16,
			expectedReplicas: 1,
		},
		{
			name: "no PodSets",
			workload: &kueuev1beta1.Workload{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-workload",
					Namespace: "default",
				},
				Spec: kueuev1beta1.WorkloadSpec{
					PodSets: []kueuev1beta1.PodSet{},
				},
			},
			expectedReplicas: 1, // Default
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requirements := controller.extractRequirements(tt.workload)

			assert.Equal(t, tt.expectedCPUCores, requirements.CPUCores)
			assert.Equal(t, tt.expectedMemoryGB, requirements.MemoryGB)
			assert.Equal(t, tt.expectedGPUCount, requirements.GPUCount)
			assert.Equal(t, tt.expectedGPUType, requirements.GPUType)
			assert.Equal(t, tt.expectedTPUCount, requirements.TPUCount)
			assert.Equal(t, tt.expectedReplicas, requirements.Replicas)
		})
	}
}

func TestMultiKueueRouterController_findAWSInstanceType(t *testing.T) {
	controller := &MultiKueueRouterController{}

	tests := []struct {
		name           string
		requirements   *ResourceRequirements
		expectedResult string
	}{
		{
			name: "8x H100",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "h100",
			},
			expectedResult: "p5.48xlarge",
		},
		{
			name: "8x A100 80GB",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "a100",
				MemoryGB: 641, // > 640GB
			},
			expectedResult: "p4de.24xlarge",
		},
		{
			name: "8x A100 40GB",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "a100",
				MemoryGB: 500, // < 640GB
			},
			expectedResult: "p4d.24xlarge",
		},
		{
			name: "4x A10G",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "a10g",
			},
			expectedResult: "g5.24xlarge",
		},
		{
			name: "1x A10G",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "a10g",
			},
			expectedResult: "g5.6xlarge",
		},
		{
			name: "4x T4",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "t4",
			},
			expectedResult: "g4dn.12xlarge",
		},
		{
			name: "16x Inferentia",
			requirements: &ResourceRequirements{
				InferentiaCount: 16,
				AcceleratorType: "inferentia",
			},
			expectedResult: "inf2.48xlarge",
		},
		{
			name: "6x Inferentia",
			requirements: &ResourceRequirements{
				InferentiaCount: 6,
				AcceleratorType: "inferentia",
			},
			expectedResult: "inf2.24xlarge",
		},
		{
			name: "Trainium",
			requirements: &ResourceRequirements{
				AcceleratorType: "trainium",
			},
			expectedResult: "trn1.32xlarge",
		},
		{
			name: "unknown GPU",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "unknown-gpu",
			},
			expectedResult: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := controller.findAWSInstanceType(tt.requirements)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestMultiKueueRouterController_findGCPInstanceType(t *testing.T) {
	controller := &MultiKueueRouterController{}

	tests := []struct {
		name           string
		requirements   *ResourceRequirements
		expectedResult string
	}{
		{
			name: "TPU v5p",
			requirements: &ResourceRequirements{
				TPUCount: 4,
				Annotations: map[string]string{
					"quantum.io/tpu-version": "v5p",
				},
			},
			expectedResult: "tpu-v5p-4",
		},
		{
			name: "TPU v5e",
			requirements: &ResourceRequirements{
				TPUCount: 8,
				Annotations: map[string]string{
					"quantum.io/tpu-version": "v5e",
				},
			},
			expectedResult: "tpu-v5-litepod-8",
		},
		{
			name: "TPU v4 default",
			requirements: &ResourceRequirements{
				TPUCount: 4,
			},
			expectedResult: "tpu-v4-4",
		},
		{
			name: "H100 on GCP",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "h100",
			},
			expectedResult: "a3-highgpu-8g",
		},
		{
			name: "A100 80GB on GCP",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "a100",
				MemoryGB: 641, // > 640GB
			},
			expectedResult: "a2-ultragpu-4g",
		},
		{
			name: "A100 40GB on GCP",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "a100",
				MemoryGB: 500, // < 640GB
			},
			expectedResult: "a2-highgpu-4g",
		},
		{
			name: "L4 on GCP",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "l4",
				CPUCores: 16,
			},
			expectedResult: "g2-standard-16",
		},
		{
			name: "unknown GCP accelerator",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "unknown-gpu",
			},
			expectedResult: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := controller.findGCPInstanceType(tt.requirements)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestMultiKueueRouterController_findAzureInstanceType(t *testing.T) {
	controller := &MultiKueueRouterController{}

	tests := []struct {
		name           string
		requirements   *ResourceRequirements
		expectedResult string
	}{
		{
			name: "H100 on Azure",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "h100",
			},
			expectedResult: "Standard_ND96isr_H100_v5",
		},
		{
			name: "A100 on Azure",
			requirements: &ResourceRequirements{
				GPUCount: 8,
				GPUType:  "a100",
			},
			expectedResult: "Standard_ND96asr_v4",
		},
		{
			name: "4x V100 on Azure",
			requirements: &ResourceRequirements{
				GPUCount: 4,
				GPUType:  "v100",
			},
			expectedResult: "Standard_NC24s_v3",
		},
		{
			name: "1x V100 on Azure",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "v100",
			},
			expectedResult: "Standard_NC6s_v3",
		},
		{
			name: "T4 on Azure",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "t4",
			},
			expectedResult: "Standard_NC4as_T4_v3",
		},
		{
			name: "unknown Azure accelerator",
			requirements: &ResourceRequirements{
				GPUCount: 1,
				GPUType:  "unknown-gpu",
			},
			expectedResult: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := controller.findAzureInstanceType(tt.requirements)
			assert.Equal(t, tt.expectedResult, result)
		})
	}
}

func TestMultiKueueRouterController_Reconcile_SkipAdmitted(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
		},
		Status: kueuev1beta1.WorkloadStatus{
			Admission: &kueuev1beta1.Admission{
				ClusterQueue: "cluster-queue-1",
			},
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &MultiKueueRouterController{
		Client:    fakeClient,
		Scheme:    scheme,
		Clusters:  make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestMultiKueueRouterController_Reconcile_NotMultiCloudQueue(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
		},
		Spec: kueuev1beta1.WorkloadSpec{
			QueueName: "other-queue",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &MultiKueueRouterController{
		Client:   fakeClient,
		Scheme:   scheme,
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.False(t, result.Requeue)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestMultiKueueRouterController_Reconcile_WorkloadNotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	controller := &MultiKueueRouterController{
		Client:   fakeClient,
		Scheme:   scheme,
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	ctx := context.Background()
	req := ctrl.Request{
		NamespacedName: types.NamespacedName{
			Name:      "non-existent-workload",
			Namespace: "default",
		},
	}

	result, err := controller.Reconcile(ctx, req)

	assert.NoError(t, err)
	assert.Equal(t, ctrl.Result{}, result)
}

func TestMultiKueueRouterController_assignToCluster(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-workload",
			Namespace: "default",
		},
	}

	fakeClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(workload).Build()
	controller := &MultiKueueRouterController{
		Client: fakeClient,
	}

	ctx := context.Background()

	decision := &RoutingDecision{
		Cluster:            "aws-worker-1",
		InstanceType:       "p4d.24xlarge",
		Cloud:              "aws",
		Score:              85.0,
		ComputeCostPerHour: 25.50,
		TotalCostPerHour:   28.05,
		Reason:             "Best option for cost and availability",
	}

	err := controller.assignToCluster(ctx, workload, decision)

	assert.NoError(t, err)

	// Verify annotations were set
	updatedWorkload := &kueuev1beta1.Workload{}
	err = fakeClient.Get(ctx, types.NamespacedName{
		Name:      "test-workload",
		Namespace: "default",
	}, updatedWorkload)

	assert.NoError(t, err)
	assert.Equal(t, "aws-worker-1", updatedWorkload.Annotations["kueue.x-k8s.io/multikueue-target"])
	assert.Equal(t, "Best option for cost and availability", updatedWorkload.Annotations["quantum.io/routing-decision"])
	assert.Equal(t, "p4d.24xlarge", updatedWorkload.Annotations["quantum.io/instance-type"])
	assert.Equal(t, "28.05", updatedWorkload.Annotations["quantum.io/estimated-cost"])
}

func TestMultiKueueRouterController_evaluateAWS(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	req := &ResourceRequirements{
		GPUCount:        8,
		GPUType:         "h100",
		PreferredCloud:  "aws",
	}

	ctx := context.Background()
	decision := controller.evaluateAWS(ctx, req)

	// Should return a decision for H100
	assert.NotNil(t, decision)
	assert.Equal(t, "aws-worker-1", decision.Cluster)
	assert.Equal(t, "p5.48xlarge", decision.InstanceType)
	assert.Equal(t, "aws", decision.Cloud)
	assert.Greater(t, decision.Score, 0.0)
	assert.Greater(t, decision.ComputeCostPerHour, 0.0)
}

func TestMultiKueueRouterController_evaluateGCP(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	req := &ResourceRequirements{
		GPUCount:        4,
		GPUType:         "a100",
		PreferredCloud:  "gcp",
	}

	ctx := context.Background()
	decision := controller.evaluateGCP(ctx, req)

	// Should return a decision for A100
	assert.NotNil(t, decision)
	assert.Equal(t, "gcp-worker-1", decision.Cluster)
	assert.Contains(t, decision.InstanceType, "a2")
	assert.Equal(t, "gcp", decision.Cloud)
	assert.Greater(t, decision.Score, 0.0)
}

func TestMultiKueueRouterController_evaluateAzure(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	req := &ResourceRequirements{
		GPUCount:        8,
		GPUType:         "h100",
		PreferredCloud:  "azure",
	}

	ctx := context.Background()
	decision := controller.evaluateAzure(ctx, req)

	// Should return a decision for H100
	assert.NotNil(t, decision)
	assert.Equal(t, "azure-worker-1", decision.Cluster)
	assert.Equal(t, "Standard_ND96isr_H100_v5", decision.InstanceType)
	assert.Equal(t, "azure", decision.Cloud)
	assert.Greater(t, decision.Score, 0.0)
}

func TestMultiKueueRouterController_MakeRoutingDecision_NoOptions(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	req := &ResourceRequirements{
		GPUCount: 1,
		GPUType:  "unknown-gpu",
	}

	ctx := context.Background()
	decision, err := controller.MakeRoutingDecision(ctx, req)

	// Should error when no suitable clusters available
	assert.Error(t, err)
	assert.Nil(t, decision)
	assert.Contains(t, err.Error(), "no suitable clusters available")
}

func TestMultiKueueRouterController_MakeRoutingDecision_AWSBest(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	req := &ResourceRequirements{
		GPUCount:       8,
		GPUType:        "h100",
		PreferredCloud: "aws",
		MemoryGB:       500,
		CPUCores:       32,
	}

	ctx := context.Background()
	decision, err := controller.MakeRoutingDecision(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, decision)
	assert.Equal(t, "aws", decision.Cloud)
	assert.Greater(t, decision.Score, 0.0)
}

func TestMultiKueueRouterController_getQueueDepth(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
	}

	depth, err := controller.getQueueDepth("aws-worker-1")

	assert.NoError(t, err)
	assert.Equal(t, 5, depth) // Mock implementation returns 5
}

func TestMultiKueueRouterController_getGPUAvailability(t *testing.T) {
	controller := &MultiKueueRouterController{
		Clusters: make(map[string]*kubernetes.Clientset),
	}

	available, err := controller.getGPUAvailability("aws-worker-1", "h100", 8)

	assert.NoError(t, err)
	assert.True(t, available) // Mock implementation returns true
}

func TestRoutingDecision_Structure(t *testing.T) {
	decision := &RoutingDecision{
		Cluster:            "aws-worker-1",
		InstanceType:       "p4d.24xlarge",
		Cloud:              "aws",
		Score:              85.5,
		Reason:             "Best option for cost and availability",
		ComputeCostPerHour: 25.50,
		StorageCostPerHour: 1.50,
		NetworkCostPerHour: 0.50,
		TotalCostPerHour:   27.50,
	}

	assert.Equal(t, "aws-worker-1", decision.Cluster)
	assert.Equal(t, "p4d.24xlarge", decision.InstanceType)
	assert.Equal(t, "aws", decision.Cloud)
	assert.Equal(t, 85.5, decision.Score)
	assert.Equal(t, "Best option for cost and availability", decision.Reason)
	assert.Equal(t, 25.50, decision.ComputeCostPerHour)
	assert.Equal(t, 1.50, decision.StorageCostPerHour)
	assert.Equal(t, 0.50, decision.NetworkCostPerHour)
	assert.Equal(t, 27.50, decision.TotalCostPerHour)
}

func TestResourceRequirements_Structure(t *testing.T) {
	req := &ResourceRequirements{
		Namespace:   "default",
		Name:        "test-workload",
		Annotations: map[string]string{"key": "value"},
		Labels:      map[string]string{"app": "test"},
		CPUCores:    32,
		MemoryGB:    128,
		GPUCount:    8,
		GPUType:     "h100",
		TPUCount:    0,
		InferentiaCount: 0,
		AcceleratorType: "gpu",
		StorageGB:   100,
		Replicas:    2,
		PreferredCloud: "aws",
	}

	assert.Equal(t, "default", req.Namespace)
	assert.Equal(t, "test-workload", req.Name)
	assert.Equal(t, "value", req.Annotations["key"])
	assert.Equal(t, "test", req.Labels["app"])
	assert.Equal(t, 32, req.CPUCores)
	assert.Equal(t, 128, req.MemoryGB)
	assert.Equal(t, 8, req.GPUCount)
	assert.Equal(t, "h100", req.GPUType)
	assert.Equal(t, 0, req.TPUCount)
	assert.Equal(t, 0, req.InferentiaCount)
	assert.Equal(t, "gpu", req.AcceleratorType)
	assert.Equal(t, 100, req.StorageGB)
	assert.Equal(t, 2, req.Replicas)
	assert.Equal(t, "aws", req.PreferredCloud)
}

func TestMultiKueueRouterController_SetupWithManager(t *testing.T) {
	scheme := runtime.NewScheme()
	kueuev1beta1.AddToScheme(scheme)

	controller := &MultiKueueRouterController{
		Scheme:   scheme,
		Clusters: make(map[string]*kubernetes.Clientset),
		CloudProviders: map[cloud.CloudProvider]cloud.ClusterProvider{},
	}

	err := controller.SetupWithManager(nil)
	assert.NoError(t, err)
}
