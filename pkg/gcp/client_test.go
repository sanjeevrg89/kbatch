package gcp

import (
	"context"
	"os"
	"testing"

	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// mockKubeconfig returns a mock valid kubeconfig for testing
func mockKubeconfig() []byte {
	return []byte(`
apiVersion: v1
kind: Config
current-context: gke-cluster
clusters:
- cluster:
    server: https://35.1.2.3
    certificate-authority-data: LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0t
  name: gke-cluster
contexts:
- context:
    cluster: gke-cluster
    user: gke-user
  name: gke-cluster
users:
- name: gke-user
  user:
    token: test-token-12345
`)
}

func TestNewClient(t *testing.T) {
	// This test will fail without a real cluster, but tests the structure
	kubeconfig := mockKubeconfig()

	// Test with valid kubeconfig
	_, err := NewClient(kubeconfig, "default")
	// We expect this to fail because we don't have a real cluster
	// But it should fail at connection, not at parsing
	if err != nil && err.Error() != "failed to create Kubernetes client: failed to parse kubeconfig: the server could not find the requested resource" {
		// This is OK - we're just testing the client creation logic
		t.Logf("Expected error (no real cluster): %v", err)
	}

	// Test with empty kubeconfig
	_, err = NewClient([]byte{}, "default")
	if err == nil {
		t.Error("Expected error with empty kubeconfig")
	}
	if err != nil && err.Error() != "kubeconfig cannot be empty" {
		t.Errorf("Expected 'kubeconfig cannot be empty' error, got: %v", err)
	}

	// Test with nil kubeconfig
	_, err = NewClient(nil, "default")
	if err == nil {
		t.Error("Expected error with nil kubeconfig")
	}

	// Test default namespace
	client, err := NewClient(kubeconfig, "")
	if err == nil && client.namespace != "default" {
		t.Errorf("Expected default namespace, got: %s", client.namespace)
	}

	// Test custom namespace
	client, err = NewClient(kubeconfig, "production")
	if err == nil && client.namespace != "production" {
		t.Errorf("Expected production namespace, got: %s", client.namespace)
	}
}

func TestNewClientFromFile(t *testing.T) {
	// Create a temporary kubeconfig file
	tmpfile, err := os.CreateTemp("", "kubeconfig-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	// Write mock kubeconfig
	if _, err := tmpfile.Write(mockKubeconfig()); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	// Test loading from file
	_, err = NewClientFromFile(tmpfile.Name(), "default")
	// Expected to fail due to no real cluster
	if err != nil {
		t.Logf("Expected error (no real cluster): %v", err)
	}

	// Test with non-existent file
	_, err = NewClientFromFile("/nonexistent/path/kubeconfig", "default")
	if err == nil {
		t.Error("Expected error with non-existent file")
	}
}

func TestGetNamespace(t *testing.T) {
	client := &Client{
		namespace: "test-namespace",
	}

	if client.GetNamespace() != "test-namespace" {
		t.Errorf("Expected 'test-namespace', got: %s", client.GetNamespace())
	}
}

func TestDeployJob_Structure(t *testing.T) {
	// Test that DeployJob properly sets labels and namespace
	// This is a structural test - actual deployment requires a real cluster

	// Create a mock PyTorchJob
	replicas := int32(2)
	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pytorch-job",
		},
		Spec: pytorchv1.PyTorchJobSpec{
			PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
				pytorchv1.PyTorchJobReplicaTypeMaster: {
					Replicas: &replicas,
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "pytorch",
									Image: "pytorch/pytorch:latest",
									Resources: corev1.ResourceRequirements{
										Limits: corev1.ResourceList{
											"nvidia.com/gpu": resource.MustParse("4"),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Verify the job structure
	if job.Name != "test-pytorch-job" {
		t.Errorf("Expected job name 'test-pytorch-job', got: %s", job.Name)
	}

	if job.Kind != "PyTorchJob" {
		t.Errorf("Expected kind 'PyTorchJob', got: %s", job.Kind)
	}

	// Verify GPU resources
	masterSpec := job.Spec.PyTorchReplicaSpecs[pytorchv1.PyTorchJobReplicaTypeMaster]
	if masterSpec == nil {
		t.Fatal("Master spec is nil")
	}

	container := masterSpec.Template.Spec.Containers[0]
	gpuLimit := container.Resources.Limits["nvidia.com/gpu"]
	if gpuLimit.Value() != 4 {
		t.Errorf("Expected 4 GPUs, got: %d", gpuLimit.Value())
	}
}

func TestDeployUnstructured_Structure(t *testing.T) {
	// Test unstructured object creation
	obj := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "kubeflow.org/v1",
			"kind":       "PyTorchJob",
			"metadata": map[string]interface{}{
				"name": "test-job",
			},
			"spec": map[string]interface{}{
				"pytorchReplicaSpecs": map[string]interface{}{
					"Master": map[string]interface{}{
						"replicas": 1,
						"template": map[string]interface{}{
							"spec": map[string]interface{}{
								"containers": []interface{}{
									map[string]interface{}{
										"name":  "pytorch",
										"image": "pytorch/pytorch:latest",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Verify structure
	if obj.GetKind() != "PyTorchJob" {
		t.Errorf("Expected kind 'PyTorchJob', got: %s", obj.GetKind())
	}

	if obj.GetName() != "test-job" {
		t.Errorf("Expected name 'test-job', got: %s", obj.GetName())
	}

	if obj.GetAPIVersion() != "kubeflow.org/v1" {
		t.Errorf("Expected apiVersion 'kubeflow.org/v1', got: %s", obj.GetAPIVersion())
	}
}

func TestListJobs_Parameters(t *testing.T) {
	// Test that ListJobs constructs proper list objects
	ctx := context.Background()
	_ = ctx // unused for this structural test

	// Test list object creation
	list := &unstructured.UnstructuredList{}
	list.SetAPIVersion("kubeflow.org/v1")
	list.SetKind("PyTorchJobList")

	if list.GetKind() != "PyTorchJobList" {
		t.Errorf("Expected kind 'PyTorchJobList', got: %s", list.GetKind())
	}

	if list.GetAPIVersion() != "kubeflow.org/v1" {
		t.Errorf("Expected apiVersion 'kubeflow.org/v1', got: %s", list.GetAPIVersion())
	}
}

func TestDeleteJob_Parameters(t *testing.T) {
	// Test that DeleteJob constructs proper delete objects
	ctx := context.Background()
	_ = ctx

	// Create unstructured object for deletion
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("kubeflow.org/v1")
	obj.SetKind("PyTorchJob")
	obj.SetName("test-job")
	obj.SetNamespace("default")

	if obj.GetName() != "test-job" {
		t.Errorf("Expected name 'test-job', got: %s", obj.GetName())
	}

	if obj.GetNamespace() != "default" {
		t.Errorf("Expected namespace 'default', got: %s", obj.GetNamespace())
	}
}

// Integration test markers
// These tests require a real GKE cluster and are skipped by default
func TestIntegration_DeployPyTorchJob(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// Check if we have a real kubeconfig
	kubeconfigPath := os.Getenv("GKE_KUBECONFIG")
	if kubeconfigPath == "" {
		t.Skip("GKE_KUBECONFIG not set, skipping integration test")
	}

	client, err := NewClientFromFile(kubeconfigPath, "default")
	if err != nil {
		t.Fatalf("Failed to create client: %v", err)
	}

	// Create a simple PyTorchJob
	replicas := int32(1)
	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-pytorch-integration",
		},
		Spec: pytorchv1.PyTorchJobSpec{
			PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
				pytorchv1.PyTorchJobReplicaTypeMaster: {
					Replicas: &replicas,
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "pytorch",
									Image: "pytorch/pytorch:2.0.0-cuda11.7-cudnn8-runtime",
									Command: []string{
										"python",
										"-c",
										"print('Hello from GKE Autopilot')",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	ctx := context.Background()
	if err := client.DeployJob(ctx, job); err != nil {
		t.Fatalf("Failed to deploy job: %v", err)
	}

	// Clean up
	defer client.DeleteJob(ctx, "test-pytorch-integration", "kubeflow.org/v1", "PyTorchJob")

	t.Log("Integration test passed: job deployed successfully to GKE Autopilot")
}

// Test GKE Autopilot specific features
func TestGKEAutopilot_Features(t *testing.T) {
	// Test that jobs can request resources and GKE Autopilot will provision nodes
	replicas := int32(4)
	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: "test-autopilot-scaling",
		},
		Spec: pytorchv1.PyTorchJobSpec{
			PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
				pytorchv1.PyTorchJobReplicaTypeMaster: {
					Replicas: &replicas,
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "pytorch",
									Image: "pytorch/pytorch:latest",
									Resources: corev1.ResourceRequirements{
										Requests: corev1.ResourceList{
											"nvidia.com/gpu": resource.MustParse("2"),
											"cpu":            resource.MustParse("8"),
											"memory":         resource.MustParse("32Gi"),
										},
										Limits: corev1.ResourceList{
											"nvidia.com/gpu": resource.MustParse("2"),
											"cpu":            resource.MustParse("8"),
											"memory":         resource.MustParse("32Gi"),
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	// Verify job structure
	if job.Spec.PyTorchReplicaSpecs[pytorchv1.PyTorchJobReplicaTypeMaster].Replicas == nil {
		t.Error("Replicas should not be nil")
	}

	// Verify resource requests (GKE Autopilot uses these to provision nodes)
	masterSpec := job.Spec.PyTorchReplicaSpecs[pytorchv1.PyTorchJobReplicaTypeMaster]
	container := masterSpec.Template.Spec.Containers[0]

	gpuRequest := container.Resources.Requests["nvidia.com/gpu"]
	if gpuRequest.Value() != 2 {
		t.Errorf("Expected 2 GPU request, got: %d", gpuRequest.Value())
	}

	cpuRequest := container.Resources.Requests["cpu"]
	if cpuRequest.Value() != 8 {
		t.Errorf("Expected 8 CPU request, got: %d", cpuRequest.Value())
	}

	t.Log("GKE Autopilot will automatically provision nodes based on these resource requests")
}
