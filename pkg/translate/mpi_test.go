package translate

import (
	"testing"
	"time"

	tfjobv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
)

func TestSlurmToMPIJob_MultiNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-job-12345",
		JobName:      "mpi-simulation",
		Nodes:        4,
		GPUsPerNode:  8,
		CPUsPerTask:  16,
		TasksPerNode: 8,
		Memory:       "256G",
		Partition:    "hpc-queue",
		Account:      "HPC_TEAM",
		TimeLimit:    2 * time.Hour,
		Script:       "mpirun -np 32 ./simulation --config config.yaml",
		WorkDir:      "/scratch/user/project",
		Env: map[string]string{
			"CUSTOM_VAR": "value",
		},
		SourceFile: "/path/to/script.sh",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Type assertion
	mpiJob, ok := job.(*tfjobv1.MPIJob)
	if !ok {
		t.Fatalf("Expected *tfjobv1.MPIJob, got %T", job)
	}

	// Test metadata
	if mpiJob.Name != "mpi-job-12345" {
		t.Errorf("Expected job name 'mpi-job-12345', got '%s'", mpiJob.Name)
	}

	if mpiJob.Labels["kueue.x-k8s.io/queue-name"] != "hpc-queue" {
		t.Errorf("Expected queue label 'hpc-queue', got '%s'", mpiJob.Labels["kueue.x-k8s.io/queue-name"])
	}

	if mpiJob.Labels["kbatch.io/cost-center"] != "HPC_TEAM" {
		t.Errorf("Expected cost-center label 'HPC_TEAM', got '%s'", mpiJob.Labels["kbatch.io/cost-center"])
	}

	if mpiJob.Labels["kbatch.io/workload-type"] != "mpi" {
		t.Errorf("Expected workload-type label 'mpi', got '%s'", mpiJob.Labels["kbatch.io/workload-type"])
	}

	// Test SlotsPerWorker
	if mpiJob.Spec.SlotsPerWorker == nil {
		t.Fatal("SlotsPerWorker is nil")
	}

	if *mpiJob.Spec.SlotsPerWorker != 8 {
		t.Errorf("Expected 8 slots per worker (GPUsPerNode), got %d", *mpiJob.Spec.SlotsPerWorker)
	}

	// Test replica specs
	if mpiJob.Spec.MPIReplicaSpecs == nil {
		t.Fatal("MPIReplicaSpecs is nil")
	}

	// Test Launcher
	launcherSpec := mpiJob.Spec.MPIReplicaSpecs["Launcher"]
	if launcherSpec == nil {
		t.Fatal("Launcher replica spec is nil")
	}

	if *launcherSpec.Replicas != 1 {
		t.Errorf("Expected 1 launcher replica, got %d", *launcherSpec.Replicas)
	}

	launcherContainers := launcherSpec.Template.Spec.Containers
	if len(launcherContainers) == 0 {
		t.Fatal("Launcher has no containers")
	}

	launcherContainer := launcherContainers[0]
	if launcherContainer.Name != "mpi-container" {
		t.Errorf("Expected container name 'mpi-container', got '%s'", launcherContainer.Name)
	}

	if launcherContainer.Image != "mpioperator/mpi-pi:latest-gpu" {
		t.Errorf("Expected GPU image, got '%s'", launcherContainer.Image)
	}

	if len(launcherContainer.Args) == 0 || launcherContainer.Args[0] != spec.Script {
		t.Errorf("Expected script in args, got %v", launcherContainer.Args)
	}

	// Test launcher resources
	gpuRequest := launcherContainer.Resources.Requests["nvidia.com/gpu"]
	if gpuRequest.Value() != 8 {
		t.Errorf("Expected 8 GPUs, got %d", gpuRequest.Value())
	}

	cpuRequest := launcherContainer.Resources.Requests["cpu"]
	if cpuRequest.Value() != 16 {
		t.Errorf("Expected 16 CPUs, got %d", cpuRequest.Value())
	}

	// Generic profile should not require AWS EFA devices
	if _, hasEFA := launcherContainer.Resources.Requests["vpc.amazonaws.com/efa"]; hasEFA {
		t.Error("Expected no AWS EFA resource in generic cloud profile")
	}

	// Test launcher environment variables
	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["OMPI_ALLOW_RUN_AS_ROOT"] != "1" {
		t.Error("Expected OMPI_ALLOW_RUN_AS_ROOT to be '1'")
	}

	if envMap["OMPI_ALLOW_RUN_AS_ROOT_CONFIRM"] != "1" {
		t.Error("Expected OMPI_ALLOW_RUN_AS_ROOT_CONFIRM to be '1'")
	}

	if envMap["PYTHONUNBUFFERED"] != "1" {
		t.Error("Expected PYTHONUNBUFFERED to be '1'")
	}

	if envMap["NCCL_DEBUG"] != "INFO" {
		t.Error("Expected NCCL_DEBUG for GPU job")
	}

	if envMap["FI_PROVIDER"] != "efa" {
		t.Error("Expected FI_PROVIDER to be 'efa'")
	}

	if envMap["SLURM_JOB_ID"] != "mpi-job-12345" {
		t.Errorf("Expected SLURM_JOB_ID='mpi-job-12345', got '%s'", envMap["SLURM_JOB_ID"])
	}

	if envMap["SLURM_NNODES"] != "4" {
		t.Errorf("Expected SLURM_NNODES='4', got '%s'", envMap["SLURM_NNODES"])
	}

	expectedNTasks := "32" // 4 nodes * 8 tasks per node
	if envMap["SLURM_NTASKS"] != expectedNTasks {
		t.Errorf("Expected SLURM_NTASKS='%s', got '%s'", expectedNTasks, envMap["SLURM_NTASKS"])
	}

	if envMap["CUSTOM_VAR"] != "value" {
		t.Errorf("Expected CUSTOM_VAR='value', got '%s'", envMap["CUSTOM_VAR"])
	}

	// Test launcher volume mounts
	if len(launcherContainer.VolumeMounts) < 2 {
		t.Errorf("Expected at least 2 volume mounts, got %d", len(launcherContainer.VolumeMounts))
	}

	foundScratch := false
	foundShm := false
	for _, mount := range launcherContainer.VolumeMounts {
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

	// Test Workers
	workerSpec := mpiJob.Spec.MPIReplicaSpecs["Worker"]
	if workerSpec == nil {
		t.Fatal("Worker replica spec is nil")
	}

	if *workerSpec.Replicas != 4 {
		t.Errorf("Expected 4 worker replicas (same as nodes), got %d", *workerSpec.Replicas)
	}

	workerContainers := workerSpec.Template.Spec.Containers
	if len(workerContainers) == 0 {
		t.Fatal("Worker has no containers")
	}

	workerContainer := workerContainers[0]
	if workerContainer.Name != "mpi-container" {
		t.Errorf("Expected container name 'mpi-container', got '%s'", workerContainer.Name)
	}

	// Test worker resources
	workerGPU := workerContainer.Resources.Requests["nvidia.com/gpu"]
	if workerGPU.Value() != 8 {
		t.Errorf("Expected 8 GPUs per worker, got %d", workerGPU.Value())
	}

	// Test volumes
	volumes := launcherSpec.Template.Spec.Volumes
	if len(volumes) < 2 {
		t.Fatalf("Expected at least 2 volumes, got %d", len(volumes))
	}

	foundPVC := false
	foundShmVol := false
	for _, vol := range volumes {
		if vol.Name == "shared-scratch" {
			if vol.PersistentVolumeClaim != nil && vol.PersistentVolumeClaim.ClaimName == "fsx-lustre-claim" {
				foundPVC = true
			}
		}
		if vol.Name == "dshm" {
			if vol.EmptyDir != nil && vol.EmptyDir.Medium == corev1.StorageMediumMemory {
				foundShmVol = true
			}
		}
	}
	if !foundPVC {
		t.Error("Expected shared-scratch PVC volume")
	}
	if !foundShmVol {
		t.Error("Expected dshm emptyDir volume with memory medium")
	}

	// Test node selector
	if launcherSpec.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			launcherSpec.Template.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}

	// Test restart policy
	if launcherSpec.Template.Spec.RestartPolicy != corev1.RestartPolicyNever {
		t.Errorf("Expected RestartPolicy Never, got %s", launcherSpec.Template.Spec.RestartPolicy)
	}
}

func TestSlurmToMPIJob_CPUOnly(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-cpu-12345",
		Nodes:        4,
		GPUsPerNode:  0,
		CPUsPerTask:  32,
		TasksPerNode: 16,
		Memory:       "128G",
		Partition:    "cpu-queue",
		Script:       "mpirun -np 64 ./cpu_simulation",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)
	launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]

	// Should use CPU image
	if launcherContainer.Image != "mpioperator/mpi-pi:latest" {
		t.Errorf("Expected CPU image 'mpioperator/mpi-pi:latest', got '%s'", launcherContainer.Image)
	}

	// Should not request GPUs
	if _, hasGPU := launcherContainer.Resources.Requests["nvidia.com/gpu"]; hasGPU {
		t.Error("CPU-only job should not request GPUs")
	}

	// Should not request EFA
	if _, hasEFA := launcherContainer.Resources.Requests["vpc.amazonaws.com/efa"]; hasEFA {
		t.Error("CPU-only job should not request EFA")
	}

	// Should request CPUs
	if cpuRequest := launcherContainer.Resources.Requests["cpu"]; cpuRequest.Value() != 32 {
		t.Errorf("Expected 32 CPUs, got %d", cpuRequest.Value())
	}

	// Should use CPU instance type
	nodeSelector := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.NodeSelector
	if nodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			nodeSelector["node.kubernetes.io/instance-type"])
	}

	// Check NCCL vars are NOT present
	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	if _, hasNCCL := envMap["NCCL_DEBUG"]; hasNCCL {
		t.Error("CPU-only job should not have NCCL environment variables")
	}
}

func TestSlurmToMPIJob_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-single-12345",
		Nodes:        1,
		GPUsPerNode:  4,
		CPUsPerTask:  8,
		TasksPerNode: 4,
		Memory:       "64G",
		Partition:    "default-queue",
		Script:       "mpirun -np 4 ./program",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)

	// Launcher should always be 1
	if *mpiJob.Spec.MPIReplicaSpecs["Launcher"].Replicas != 1 {
		t.Errorf("Expected 1 launcher replica, got %d", *mpiJob.Spec.MPIReplicaSpecs["Launcher"].Replicas)
	}

	// Workers should be same as nodes (1 in this case)
	if *mpiJob.Spec.MPIReplicaSpecs["Worker"].Replicas != 1 {
		t.Errorf("Expected 1 worker replica, got %d", *mpiJob.Spec.MPIReplicaSpecs["Worker"].Replicas)
	}
}

func TestSlurmToMPIJob_LargeCluster(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-large-12345",
		Nodes:        16,
		GPUsPerNode:  8,
		CPUsPerTask:  16,
		TasksPerNode: 8,
		Memory:       "256G",
		Partition:    "large-hpc",
		Script:       "mpirun -np 128 ./simulation",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)

	// Should have 16 workers (same as nodes)
	if *mpiJob.Spec.MPIReplicaSpecs["Worker"].Replicas != 16 {
		t.Errorf("Expected 16 worker replicas, got %d", *mpiJob.Spec.MPIReplicaSpecs["Worker"].Replicas)
	}

	// Total tasks: 16 nodes * 8 tasks per node = 128
	launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]
	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	expectedNTasks := "128"
	if envMap["SLURM_NTASKS"] != expectedNTasks {
		t.Errorf("Expected SLURM_NTASKS='%s', got '%s'", expectedNTasks, envMap["SLURM_NTASKS"])
	}
}

func TestSlurmToMPIJob_SlotsPerWorker(t *testing.T) {
	tests := []struct {
		name          string
		gpusPerNode   int
		expectedSlots int32
	}{
		{"No GPUs", 0, 0},
		{"2 GPUs per node", 2, 2},
		{"4 GPUs per node", 4, 4},
		{"8 GPUs per node", 8, 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:        "mpi-slots-test",
				Nodes:       2,
				GPUsPerNode: tt.gpusPerNode,
				CPUsPerTask: 8,
				Memory:      "64G",
				Partition:   "default",
				Script:      "mpirun -np 16 ./program",
			}

			job, err := SlurmToMPIJob(spec)
			if err != nil {
				t.Fatalf("Failed to translate: %v", err)
			}

			mpiJob := job.(*tfjobv1.MPIJob)

			if mpiJob.Spec.SlotsPerWorker == nil {
				t.Fatal("SlotsPerWorker is nil")
			}

			if *mpiJob.Spec.SlotsPerWorker != tt.expectedSlots {
				t.Errorf("Expected %d slots per worker, got %d", tt.expectedSlots, *mpiJob.Spec.SlotsPerWorker)
			}
		})
	}
}

func TestSlurmToMPIJob_EnvironmentVariables(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-env-12345",
		Nodes:        2,
		GPUsPerNode:  4,
		CPUsPerTask:  8,
		TasksPerNode: 4,
		Memory:       "64G",
		Partition:    "gpu-queue",
		Script:       "mpirun -np 8 ./program",
		Env: map[string]string{
			"CUSTOM_VAR1":     "value1",
			"CUSTOM_VAR2":     "value2",
			"MPI_CUSTOM_FLAG": "true",
		},
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)
	launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]

	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	// Check MPI environment variables
	if envMap["OMPI_ALLOW_RUN_AS_ROOT"] != "1" {
		t.Error("Expected OMPI_ALLOW_RUN_AS_ROOT to be '1'")
	}

	if envMap["OMPI_ALLOW_RUN_AS_ROOT_CONFIRM"] != "1" {
		t.Error("Expected OMPI_ALLOW_RUN_AS_ROOT_CONFIRM to be '1'")
	}

	// Check NCCL environment variables (GPU job)
	if envMap["NCCL_DEBUG"] != "INFO" {
		t.Error("Expected NCCL_DEBUG to be 'INFO'")
	}

	if envMap["NCCL_IB_HCA"] != "efa0,efa1,efa2,efa3" {
		t.Error("Expected NCCL_IB_HCA to be set for EFA")
	}

	if envMap["FI_PROVIDER"] != "efa" {
		t.Error("Expected FI_PROVIDER to be 'efa'")
	}

	if envMap["FI_EFA_USE_DEVICE_RDMA"] != "1" {
		t.Error("Expected FI_EFA_USE_DEVICE_RDMA to be '1'")
	}

	// Check custom environment variables
	if envMap["CUSTOM_VAR1"] != "value1" {
		t.Errorf("Expected CUSTOM_VAR1='value1', got '%s'", envMap["CUSTOM_VAR1"])
	}

	if envMap["CUSTOM_VAR2"] != "value2" {
		t.Errorf("Expected CUSTOM_VAR2='value2', got '%s'", envMap["CUSTOM_VAR2"])
	}

	if envMap["MPI_CUSTOM_FLAG"] != "true" {
		t.Errorf("Expected MPI_CUSTOM_FLAG='true', got '%s'", envMap["MPI_CUSTOM_FLAG"])
	}
}

func TestSlurmToMPIJob_MemoryParsing(t *testing.T) {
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
				Name:        "mpi-memory-test",
				Nodes:       2,
				GPUsPerNode: 4,
				CPUsPerTask: 8,
				Memory:      tt.memory,
				Partition:   "default",
				Script:      "mpirun -np 16 ./program",
			}

			job, err := SlurmToMPIJob(spec)
			if err != nil {
				t.Fatalf("Failed to translate: %v", err)
			}

			mpiJob := job.(*tfjobv1.MPIJob)
			launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]

			memRequest := launcherContainer.Resources.Requests[corev1.ResourceMemory]
			if memRequest.IsZero() {
				t.Error("Memory request should not be zero")
			}
		})
	}
}

func TestSlurmToMPIJob_TasksPerNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-tasks-test",
		Nodes:        3,
		GPUsPerNode:  4,
		CPUsPerTask:  8,
		TasksPerNode: 6,
		Memory:       "64G",
		Partition:    "gpu-queue",
		Script:       "mpirun -np 18 ./program",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)
	launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]

	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	// Total tasks: 3 nodes * 6 tasks per node = 18
	expectedNTasks := "18"
	if envMap["SLURM_NTASKS"] != expectedNTasks {
		t.Errorf("Expected SLURM_NTASKS='%s', got '%s'", expectedNTasks, envMap["SLURM_NTASKS"])
	}
}

func TestSlurmToMPIJob_Volumes(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "mpi-volumes-test",
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-queue",
		Script:      "mpirun -np 16 ./program",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)
	volumes := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Volumes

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
				// Check size limit (64Gi)
				if vol.EmptyDir.SizeLimit != nil {
					expectedSize := int64(64 * 1024 * 1024 * 1024)
					if vol.EmptyDir.SizeLimit.Value() != expectedSize {
						t.Errorf("Expected SizeLimit %d, got %d", expectedSize, vol.EmptyDir.SizeLimit.Value())
					}
				}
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

func TestSlurmToMPIJob_WorkerConfiguration(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "mpi-worker-test",
		Nodes:       5,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		Memory:      "256G",
		Partition:   "gpu-queue",
		Script:      "mpirun -np 40 ./program",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)

	// Check worker replicas
	workerReplicas := *mpiJob.Spec.MPIReplicaSpecs["Worker"].Replicas
	if workerReplicas != 5 {
		t.Errorf("Expected 5 worker replicas, got %d", workerReplicas)
	}

	// Check worker container resources
	workerContainer := mpiJob.Spec.MPIReplicaSpecs["Worker"].Template.Spec.Containers[0]

	workerGPU := workerContainer.Resources.Requests["nvidia.com/gpu"]
	if workerGPU.Value() != 8 {
		t.Errorf("Expected 8 GPUs per worker, got %d", workerGPU.Value())
	}

	workerCPU := workerContainer.Resources.Requests["cpu"]
	if workerCPU.Value() != 16 {
		t.Errorf("Expected 16 CPUs per worker, got %d", workerCPU.Value())
	}

	// Workers should have same image as launcher
	launcherImage := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0].Image
	if workerContainer.Image != launcherImage {
		t.Errorf("Worker image '%s' should match launcher image '%s'", workerContainer.Image, launcherImage)
	}

	// Workers should have same node selector as launcher
	workerNodeSelector := mpiJob.Spec.MPIReplicaSpecs["Worker"].Template.Spec.NodeSelector
	launcherNodeSelector := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.NodeSelector

	if workerNodeSelector["node.kubernetes.io/instance-type"] != launcherNodeSelector["node.kubernetes.io/instance-type"] {
		t.Error("Worker and launcher should have same instance type")
	}
}

func TestSlurmToMPIJob_Labels(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "mpi-labels-test",
		JobName:     "hpc-simulation",
		Nodes:       2,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "hpc-queue",
		Account:     "HPC_TEAM",
		Script:      "mpirun -np 16 ./sim",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)

	// Test top-level labels
	if mpiJob.Labels["kueue.x-k8s.io/queue-name"] != "hpc-queue" {
		t.Error("Missing or incorrect queue label")
	}

	if mpiJob.Labels["kbatch.io/cost-center"] != "HPC_TEAM" {
		t.Error("Missing or incorrect cost-center label")
	}

	if mpiJob.Labels["kbatch.io/workload-type"] != "mpi" {
		t.Error("Missing or incorrect workload-type label")
	}

	if mpiJob.Labels["kbatch.io/user"] == "" {
		t.Error("Missing user label")
	}

	// Test annotations
	if mpiJob.Annotations["kbatch.io/original-script"] != spec.Script {
		t.Error("Missing or incorrect original-script annotation")
	}

	if mpiJob.Annotations["kbatch.io/submission-time"] == "" {
		t.Error("Missing submission-time annotation")
	}
}

func TestSlurmToMPIJob_ZeroTasksPerNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:         "mpi-notasks-test",
		Nodes:        2,
		GPUsPerNode:  4,
		CPUsPerTask:  8,
		TasksPerNode: 0, // Not specified
		Memory:       "64G",
		Partition:    "gpu-queue",
		Script:       "mpirun ./program",
	}

	job, err := SlurmToMPIJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	mpiJob := job.(*tfjobv1.MPIJob)
	launcherContainer := mpiJob.Spec.MPIReplicaSpecs["Launcher"].Template.Spec.Containers[0]

	envMap := make(map[string]string)
	for _, env := range launcherContainer.Env {
		envMap[env.Name] = env.Value
	}

	// When TasksPerNode is 0, SLURM_NTASKS should be 0
	expectedNTasks := "0"
	if envMap["SLURM_NTASKS"] != expectedNTasks {
		t.Errorf("Expected SLURM_NTASKS='%s', got '%s'", expectedNTasks, envMap["SLURM_NTASKS"])
	}
}
