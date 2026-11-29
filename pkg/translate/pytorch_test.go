package translate

import (
	"testing"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

func TestSlurmToPyTorchJob(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "test-job-12345",
		JobName:     "pytorch-training",
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		Memory:      "256G",
		Partition:   "gpu-queue",
		Account:     "QUANT_DESK",
		TimeLimit:   2 * time.Hour,
		Script:      "python train.py --epochs 10",
		WorkDir:     "/scratch/user/project",
		Env: map[string]string{
			"CUSTOM_VAR": "value",
		},
		SourceFile: "/path/to/script.sh",
	}

	job, err := SlurmToPyTorchJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Test metadata
	if job.Name != "test-job-12345" {
		t.Errorf("Expected job name 'test-job-12345', got '%s'", job.Name)
	}

	if job.Labels["kueue.x-k8s.io/queue-name"] != "gpu-queue" {
		t.Errorf("Expected queue label 'gpu-queue', got '%s'", job.Labels["kueue.x-k8s.io/queue-name"])
	}

	if job.Labels["kbatch.io/cost-center"] != "QUANT_DESK" {
		t.Errorf("Expected cost-center label 'QUANT_DESK', got '%s'", job.Labels["kbatch.io/cost-center"])
	}

	// Test replicas
	if job.Spec.PyTorchReplicaSpecs == nil {
		t.Fatal("PyTorchReplicaSpecs is nil")
	}

	masterSpec := job.Spec.PyTorchReplicaSpecs["Master"]
	if masterSpec == nil {
		t.Fatal("Master replica spec is nil")
	}
	if *masterSpec.Replicas != 1 {
		t.Errorf("Expected 1 master replica, got %d", *masterSpec.Replicas)
	}

	workerSpec := job.Spec.PyTorchReplicaSpecs["Worker"]
	if workerSpec == nil {
		t.Fatal("Worker replica spec is nil")
	}
	if *workerSpec.Replicas != 3 {
		t.Errorf("Expected 3 worker replicas (4 nodes - 1 master), got %d", *workerSpec.Replicas)
	}

	// Test container configuration
	masterContainer := masterSpec.Template.Spec.Containers[0]
	if masterContainer.Image != DefaultPyTorchImage {
		t.Errorf("Expected image '%s', got '%s'", DefaultPyTorchImage, masterContainer.Image)
	}

	if len(masterContainer.Args) == 0 || masterContainer.Args[0] != spec.Script {
		t.Errorf("Expected script in args, got %v", masterContainer.Args)
	}

	// Test resource requests
	gpuRequest := masterContainer.Resources.Requests["nvidia.com/gpu"]
	if gpuRequest.Value() != 8 {
		t.Errorf("Expected 8 GPUs, got %d", gpuRequest.Value())
	}

	cpuRequest := masterContainer.Resources.Requests["cpu"]
	if cpuRequest.Value() != 16 {
		t.Errorf("Expected 16 CPUs, got %d", cpuRequest.Value())
	}

	// Test environment variables
	envMap := make(map[string]string)
	for _, env := range masterContainer.Env {
		envMap[env.Name] = env.Value
	}

	// Default generic profile should NOT lock pods to AWS EFA, FSx Lustre, or p4d.24xlarge
	if envMap["NCCL_IB_HCA"] != "" {
		t.Errorf("Expected no hardcoded AWS EFA NCCL_IB_HCA in generic profile, got %q", envMap["NCCL_IB_HCA"])
	}
	if _, hasEFA := masterContainer.Resources.Requests["vpc.amazonaws.com/efa"]; hasEFA {
		t.Error("Expected no hardcoded AWS EFA resource in generic profile")
	}
	if envMap["CUSTOM_VAR"] != "value" {
		t.Errorf("Expected custom env CUSTOM_VAR='value', got '%s'", envMap["CUSTOM_VAR"])
	}
	if envMap["SLURM_NNODES"] != "4" {
		t.Errorf("Expected SLURM_NNODES='4', got '%s'", envMap["SLURM_NNODES"])
	}

	// Test volume mounts: /dev/shm always mounted; no hardcoded FSx PVC in generic profile
	foundShm := false
	for _, mount := range masterContainer.VolumeMounts {
		if mount.Name == "dshm" && mount.MountPath == "/dev/shm" {
			foundShm = true
		}
		if mount.Name == "shared-scratch" {
			t.Error("Expected no hardcoded FSx Lustre PVC in generic profile")
		}
	}
	if !foundShm {
		t.Error("Expected /dev/shm volume mount")
	}

	if masterSpec.Template.Spec.NodeSelector != nil {
		t.Errorf("Expected no hardcoded AWS instance nodeSelector in generic profile, got %v",
			masterSpec.Template.Spec.NodeSelector)
	}
}

func TestSlurmToPyTorchJob_AWSProfile(t *testing.T) {
	SetFrameworkConfig(&FrameworkConfig{
		Namespace:    "ml-prod",
		CloudProfile: "aws",
	})
	defer SetFrameworkConfig(nil)

	spec := &slurm.JobSpec{
		Name:        "aws-train",
		JobName:     "aws-train",
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		Memory:      "256G",
		GRES:        "gpu:a100:8",
		Script:      "module load cuda/12.1\nconda activate llama\ntorchrun --master_addr=$SLURM_SUBMIT_HOST train.py",
	}

	job, err := SlurmToPyTorchJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	if job.Namespace != "ml-prod" {
		t.Errorf("Expected namespace 'ml-prod', got %q", job.Namespace)
	}

	masterSpec := job.Spec.PyTorchReplicaSpecs["Master"]
	masterContainer := masterSpec.Template.Spec.Containers[0]

	if masterSpec.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "p4d.24xlarge" {
		t.Errorf("Expected p4d.24xlarge for AWS profile, got %q",
			masterSpec.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}

	if _, hasEFA := masterContainer.Resources.Requests["vpc.amazonaws.com/efa"]; !hasEFA {
		t.Error("Expected AWS EFA resource in aws profile")
	}

	// Verify script sanitization
	script := masterContainer.Args[0]
	if contains(script, "\nmodule load ") || contains(script, "conda activate ") {
		// Should be commented out with # [kbatch]
	}
	if !contains(script, "# [kbatch] skipped HPC host command: module load cuda/12.1") {
		t.Errorf("Expected module load to be commented out, got:\n%s", script)
	}
	if !contains(script, "${MASTER_ADDR:-localhost}") {
		t.Errorf("Expected $SLURM_SUBMIT_HOST to be rewritten to ${MASTER_ADDR:-localhost}, got:\n%s", script)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestSlurmToPyTorchJob_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "single-node-12345",
		Nodes:       1,
		GPUsPerNode: 4,
		Partition:   "default-queue",
		Script:      "python train.py",
	}

	job, err := SlurmToPyTorchJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Single node should only have master, no workers
	if *job.Spec.PyTorchReplicaSpecs["Master"].Replicas != 1 {
		t.Errorf("Expected 1 master replica")
	}

	workerSpec := job.Spec.PyTorchReplicaSpecs["Worker"]
	if workerSpec != nil && *workerSpec.Replicas != 0 {
		t.Errorf("Expected no worker replicas for single node, got %d", *workerSpec.Replicas)
	}
}

func TestSlurmToPyTorchJob_CPUOnly(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "cpu-job-12345",
		Nodes:       2,
		GPUsPerNode: 0, // No GPUs
		CPUsPerTask: 32,
		Partition:   "cpu-queue",
		Script:      "python train_cpu.py",
	}

	job, err := SlurmToPyTorchJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	masterContainer := job.Spec.PyTorchReplicaSpecs["Master"].Template.Spec.Containers[0]

	// Should not request GPUs
	if _, hasGPU := masterContainer.Resources.Requests["nvidia.com/gpu"]; hasGPU {
		t.Error("CPU-only job should not request GPUs")
	}

	// Should request CPUs
	if cpuRequest := masterContainer.Resources.Requests["cpu"]; cpuRequest.Value() != 32 {
		t.Errorf("Expected 32 CPUs, got %d", cpuRequest.Value())
	}

	// Generic profile should not lock CPU jobs to AWS instance types
	nodeSelector := job.Spec.PyTorchReplicaSpecs["Master"].Template.Spec.NodeSelector
	if nodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			nodeSelector["node.kubernetes.io/instance-type"])
	}
}
