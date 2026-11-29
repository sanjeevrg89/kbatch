package translate

import (
	"testing"
	"time"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
)

func TestSlurmToRayJob_MultiNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-job-12345",
		JobName:     "ray-training",
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		Memory:      "256G",
		Partition:   "gpu-queue",
		Account:     "ML_TEAM",
		TimeLimit:   2 * time.Hour,
		Script:      "python ray_train.py --epochs 10",
		WorkDir:     "/scratch/user/project",
		Env: map[string]string{
			"CUSTOM_VAR": "value",
		},
		SourceFile: "/path/to/script.sh",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRayTrain)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Type assertion
	rayJob, ok := job.(*rayv1.RayJob)
	if !ok {
		t.Fatalf("Expected *rayv1.RayJob, got %T", job)
	}

	// Test metadata
	if rayJob.Name != "ray-job-12345" {
		t.Errorf("Expected job name 'ray-job-12345', got '%s'", rayJob.Name)
	}

	if rayJob.Labels["kueue.x-k8s.io/queue-name"] != "gpu-queue" {
		t.Errorf("Expected queue label 'gpu-queue', got '%s'", rayJob.Labels["kueue.x-k8s.io/queue-name"])
	}

	if rayJob.Labels["kbatch.io/cost-center"] != "ML_TEAM" {
		t.Errorf("Expected cost-center label 'ML_TEAM', got '%s'", rayJob.Labels["kbatch.io/cost-center"])
	}

	if rayJob.Labels["kbatch.io/workload-type"] != "ray" {
		t.Errorf("Expected workload-type label 'ray', got '%s'", rayJob.Labels["kbatch.io/workload-type"])
	}

	// Test entrypoint
	if rayJob.Spec.Entrypoint != spec.Script {
		t.Errorf("Expected entrypoint '%s', got '%s'", spec.Script, rayJob.Spec.Entrypoint)
	}

	// Test shutdown behavior
	if !rayJob.Spec.ShutdownAfterJobFinishes {
		t.Error("Expected ShutdownAfterJobFinishes to be true")
	}

	if rayJob.Spec.TTLSecondsAfterFinished != 86400 {
		t.Errorf("Expected TTL 86400, got %d", rayJob.Spec.TTLSecondsAfterFinished)
	}

	// Test RayClusterSpec
	if rayJob.Spec.RayClusterSpec == nil {
		t.Fatal("RayClusterSpec is nil")
	}

	// Test Head Group
	headGroup := rayJob.Spec.RayClusterSpec.HeadGroupSpec
	if headGroup.RayStartParams == nil {
		t.Fatal("HeadGroupSpec RayStartParams is nil")
	}

	if headGroup.RayStartParams["dashboard-host"] != "0.0.0.0" {
		t.Errorf("Expected dashboard-host '0.0.0.0', got '%s'", headGroup.RayStartParams["dashboard-host"])
	}

	if headGroup.RayStartParams["block"] != "true" {
		t.Errorf("Expected block 'true', got '%s'", headGroup.RayStartParams["block"])
	}

	// Test head container
	headContainers := headGroup.Template.Spec.Containers
	if len(headContainers) == 0 {
		t.Fatal("Head group has no containers")
	}

	headContainer := headContainers[0]
	if headContainer.Name != "ray-head" {
		t.Errorf("Expected container name 'ray-head', got '%s'", headContainer.Name)
	}

	if headContainer.Image != "rayproject/ray:2.9.0-gpu" {
		t.Errorf("Expected GPU image, got '%s'", headContainer.Image)
	}

	// Test head GPU resources
	gpuRequest := headContainer.Resources.Requests["nvidia.com/gpu"]
	if gpuRequest.Value() != 8 {
		t.Errorf("Expected 8 GPUs, got %d", gpuRequest.Value())
	}

	cpuRequest := headContainer.Resources.Requests["cpu"]
	if cpuRequest.Value() != 16 {
		t.Errorf("Expected 16 CPUs, got %d", cpuRequest.Value())
	}

	// Generic profile should not require AWS EFA devices
	if _, hasEFA := headContainer.Resources.Requests["vpc.amazonaws.com/efa"]; hasEFA {
		t.Error("Expected no AWS EFA resource in generic cloud profile")
	}

	// Test head environment variables
	envMap := make(map[string]string)
	for _, env := range headContainer.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["RAY_ADDRESS"] != "auto" {
		t.Errorf("Expected RAY_ADDRESS='auto', got '%s'", envMap["RAY_ADDRESS"])
	}

	if envMap["NCCL_DEBUG"] != "INFO" {
		t.Error("Expected NCCL_DEBUG environment variable for GPU training")
	}

	if envMap["CUSTOM_VAR"] != "value" {
		t.Errorf("Expected custom env CUSTOM_VAR='value', got '%s'", envMap["CUSTOM_VAR"])
	}

	if envMap["SLURM_NNODES"] != "4" {
		t.Errorf("Expected SLURM_NNODES='4', got '%s'", envMap["SLURM_NNODES"])
	}

	// Test head volume mounts
	if len(headContainer.VolumeMounts) < 2 {
		t.Errorf("Expected at least 2 volume mounts, got %d", len(headContainer.VolumeMounts))
	}

	foundScratch := false
	foundShm := false
	for _, mount := range headContainer.VolumeMounts {
		if mount.Name == "shared-scratch" && mount.MountPath == "/scratch" {
			foundScratch = true
		}
		if mount.Name == "dshm" && mount.MountPath == "/dev/shm" {
			foundShm = true
		}
	}
	if !foundScratch {
		t.Error("Expected shared-scratch volume mount")
	}
	if !foundShm {
		t.Error("Expected /dev/shm volume mount")
	}

	// Test Worker Groups
	if len(rayJob.Spec.RayClusterSpec.WorkerGroupSpecs) == 0 {
		t.Fatal("No worker groups found")
	}

	workerGroup := rayJob.Spec.RayClusterSpec.WorkerGroupSpecs[0]
	if workerGroup.GroupName != "worker-group" {
		t.Errorf("Expected group name 'worker-group', got '%s'", workerGroup.GroupName)
	}

	// Test worker replicas (4 nodes - 1 head = 3 workers)
	if *workerGroup.Replicas != 3 {
		t.Errorf("Expected 3 worker replicas, got %d", *workerGroup.Replicas)
	}

	if *workerGroup.MinReplicas != 3 {
		t.Errorf("Expected 3 min replicas, got %d", *workerGroup.MinReplicas)
	}

	if *workerGroup.MaxReplicas != 3 {
		t.Errorf("Expected 3 max replicas, got %d", *workerGroup.MaxReplicas)
	}

	// Test worker container
	workerContainers := workerGroup.Template.Spec.Containers
	if len(workerContainers) == 0 {
		t.Fatal("Worker group has no containers")
	}

	workerContainer := workerContainers[0]
	if workerContainer.Name != "ray-worker" {
		t.Errorf("Expected container name 'ray-worker', got '%s'", workerContainer.Name)
	}

	// Test worker GPU resources
	workerGPU := workerContainer.Resources.Requests["nvidia.com/gpu"]
	if workerGPU.Value() != 8 {
		t.Errorf("Expected 8 GPUs per worker, got %d", workerGPU.Value())
	}

	// Test node selector
	if headGroup.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			headGroup.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}
}

func TestSlurmToRayJob_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-single-12345",
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "default-queue",
		Script:      "python ray_script.py",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRay)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)

	// Single node should have no workers
	if len(rayJob.Spec.RayClusterSpec.WorkerGroupSpecs) == 0 {
		t.Fatal("No worker groups found")
	}

	workerGroup := rayJob.Spec.RayClusterSpec.WorkerGroupSpecs[0]
	if *workerGroup.Replicas != 0 {
		t.Errorf("Expected 0 worker replicas for single node, got %d", *workerGroup.Replicas)
	}
}

func TestSlurmToRayJob_CPUOnly(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-cpu-12345",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 32,
		Memory:      "128G",
		Partition:   "cpu-queue",
		Script:      "python ray_analytics.py",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRay)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)
	headContainer := rayJob.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Containers[0]

	// Should use CPU image
	if headContainer.Image != "rayproject/ray:2.9.0" {
		t.Errorf("Expected CPU image 'rayproject/ray:2.9.0', got '%s'", headContainer.Image)
	}

	// Should not request GPUs
	if _, hasGPU := headContainer.Resources.Requests["nvidia.com/gpu"]; hasGPU {
		t.Error("CPU-only job should not request GPUs")
	}

	// Should not request EFA
	if _, hasEFA := headContainer.Resources.Requests["vpc.amazonaws.com/efa"]; hasEFA {
		t.Error("CPU-only job should not request EFA")
	}

	// Should request CPUs
	if cpuRequest := headContainer.Resources.Requests["cpu"]; cpuRequest.Value() != 32 {
		t.Errorf("Expected 32 CPUs, got %d", cpuRequest.Value())
	}

	// Should use CPU instance type
	nodeSelector := rayJob.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.NodeSelector
	if nodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			nodeSelector["node.kubernetes.io/instance-type"])
	}
}

func TestSlurmToRayJob_LargeCluster(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-large-12345",
		Nodes:       16,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		Memory:      "256G",
		Partition:   "large-gpu",
		Script:      "python large_training.py",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRayTrain)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)

	// Should have 15 workers (16 nodes - 1 head)
	workerGroup := rayJob.Spec.RayClusterSpec.WorkerGroupSpecs[0]
	if *workerGroup.Replicas != 15 {
		t.Errorf("Expected 15 worker replicas, got %d", *workerGroup.Replicas)
	}
}

func TestSlurmToRayJob_EnvironmentVariables(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-env-12345",
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-queue",
		Script:      "python train.py",
		Env: map[string]string{
			"CUSTOM_VAR1": "value1",
			"CUSTOM_VAR2": "value2",
		},
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRayTrain)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)
	headContainer := rayJob.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Containers[0]

	envMap := make(map[string]string)
	for _, env := range headContainer.Env {
		envMap[env.Name] = env.Value
	}

	// Check Ray environment variables
	if envMap["RAY_ADDRESS"] != "auto" {
		t.Error("Expected RAY_ADDRESS to be 'auto'")
	}

	if envMap["RAY_USAGE_STATS_ENABLED"] != "0" {
		t.Error("Expected RAY_USAGE_STATS_ENABLED to be '0'")
	}

	if envMap["PYTHONUNBUFFERED"] != "1" {
		t.Error("Expected PYTHONUNBUFFERED to be '1'")
	}

	// Check NCCL environment variables (GPU training)
	if envMap["NCCL_DEBUG"] != "INFO" {
		t.Error("Expected NCCL_DEBUG to be 'INFO'")
	}

	if envMap["FI_PROVIDER"] != "efa" {
		t.Error("Expected FI_PROVIDER to be 'efa'")
	}

	// Check custom environment variables
	if envMap["CUSTOM_VAR1"] != "value1" {
		t.Errorf("Expected CUSTOM_VAR1='value1', got '%s'", envMap["CUSTOM_VAR1"])
	}

	if envMap["CUSTOM_VAR2"] != "value2" {
		t.Errorf("Expected CUSTOM_VAR2='value2', got '%s'", envMap["CUSTOM_VAR2"])
	}
}

func TestSlurmToRayJob_MemoryParsing(t *testing.T) {
	tests := []struct {
		name          string
		memory        string
		expectedValid bool
	}{
		{"64GB format", "64G", true},
		{"128GB format", "128GB", true},
		{"256000M format", "256000M", true},
		{"1TB format", "1T", true},
		{"Empty defaults to 4Gi", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:        "ray-memory-test",
				Nodes:       1,
				GPUsPerNode: 4,
				CPUsPerTask: 8,
				Memory:      tt.memory,
				Partition:   "default",
				Script:      "python test.py",
			}

			job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRay)
			if err != nil {
				t.Fatalf("Failed to translate: %v", err)
			}

			rayJob := job.(*rayv1.RayJob)
			headContainer := rayJob.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Containers[0]

			memRequest := headContainer.Resources.Requests[corev1.ResourceMemory]
			if memRequest.IsZero() {
				t.Error("Memory request should not be zero")
			}
		})
	}
}

func TestSlurmToRayJob_RayStartParams(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-params-12345",
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-queue",
		Script:      "python train.py",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRayTrain)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)

	// Test head start params
	headParams := rayJob.Spec.RayClusterSpec.HeadGroupSpec.RayStartParams
	if headParams["dashboard-host"] != "0.0.0.0" {
		t.Error("Expected dashboard-host to be 0.0.0.0")
	}

	if headParams["num-cpus"] != "0" {
		t.Error("Expected head num-cpus to be 0 (no scheduling on head)")
	}

	if headParams["block"] != "true" {
		t.Error("Expected block to be true")
	}

	if headParams["include-dashboard"] != "true" {
		t.Error("Expected include-dashboard to be true")
	}

	// Test worker start params
	workerParams := rayJob.Spec.RayClusterSpec.WorkerGroupSpecs[0].RayStartParams
	if workerParams["block"] != "true" {
		t.Error("Expected worker block to be true")
	}
}

func TestSlurmToRayService(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-serve-12345",
		JobName:     "inference-service",
		Nodes:       3,
		GPUsPerNode: 2,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "inference-queue",
		Account:     "INFERENCE_TEAM",
		Script:      "python serve_model.py",
	}

	job, err := SlurmToRayService(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Type assertion
	rayService, ok := job.(*rayv1.RayService)
	if !ok {
		t.Fatalf("Expected *rayv1.RayService, got %T", job)
	}

	// Test metadata
	if rayService.Name != "ray-serve-12345" {
		t.Errorf("Expected service name 'ray-serve-12345', got '%s'", rayService.Name)
	}

	if rayService.Labels["kbatch.io/workload-type"] != "rayserve" {
		t.Errorf("Expected workload-type 'rayserve', got '%s'", rayService.Labels["kbatch.io/workload-type"])
	}

	// Test cluster spec
	if rayService.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Containers == nil {
		t.Fatal("Head group containers is nil")
	}

	headContainer := rayService.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Containers[0]

	// Test ports for Ray Serve
	foundServePort := false
	foundDashboardPort := false
	for _, port := range headContainer.Ports {
		if port.Name == "serve" && port.ContainerPort == 8000 {
			foundServePort = true
		}
		if port.Name == "dashboard" && port.ContainerPort == 8265 {
			foundDashboardPort = true
		}
	}

	if !foundServePort {
		t.Error("Expected serve port 8000")
	}

	if !foundDashboardPort {
		t.Error("Expected dashboard port 8265")
	}

	// Test worker replicas (3 nodes - 1 head, but minimum 1 for serve)
	workerGroup := rayService.Spec.RayClusterSpec.WorkerGroupSpecs[0]
	if workerGroup.GroupName != "serve-worker-group" {
		t.Errorf("Expected group name 'serve-worker-group', got '%s'", workerGroup.GroupName)
	}

	if *workerGroup.Replicas != 2 {
		t.Errorf("Expected 2 worker replicas, got %d", *workerGroup.Replicas)
	}
}

func TestSlurmToRayService_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-serve-single",
		Nodes:       1,
		GPUsPerNode: 1,
		CPUsPerTask: 4,
		Memory:      "32G",
		Partition:   "inference",
		Script:      "python serve.py",
	}

	job, err := SlurmToRayService(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayService := job.(*rayv1.RayService)

	// Even single node should have at least 1 worker for serve
	workerGroup := rayService.Spec.RayClusterSpec.WorkerGroupSpecs[0]
	if *workerGroup.Replicas < 1 {
		t.Errorf("Expected at least 1 worker replica for serve, got %d", *workerGroup.Replicas)
	}
}

func TestSlurmToRayJob_Volumes(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "ray-volumes-test",
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-queue",
		Script:      "python train.py",
	}

	job, err := SlurmToRayJob(spec, slurm.WorkloadTypeRayTrain)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	rayJob := job.(*rayv1.RayJob)
	volumes := rayJob.Spec.RayClusterSpec.HeadGroupSpec.Template.Spec.Volumes

	if len(volumes) < 2 {
		t.Fatalf("Expected at least 2 volumes, got %d", len(volumes))
	}

	foundPVC := false
	foundShm := false

	for _, vol := range volumes {
		if vol.Name == "shared-scratch" {
			if vol.PersistentVolumeClaim != nil && vol.PersistentVolumeClaim.ClaimName == "fsx-lustre-claim" {
				foundPVC = true
			}
		}
		if vol.Name == "dshm" {
			if vol.EmptyDir != nil && vol.EmptyDir.Medium == corev1.StorageMediumMemory {
				foundShm = true
			}
		}
	}

	if !foundPVC {
		t.Error("Expected shared-scratch PVC volume")
	}

	if !foundShm {
		t.Error("Expected dshm emptyDir volume with memory medium")
	}
}
