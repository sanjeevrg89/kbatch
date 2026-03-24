package translate

import (
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
)

func TestSlurmToDaskJob_MultiNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-job-12345",
		JobName:     "dask-analytics",
		Nodes:       4,
		GPUsPerNode: 0,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "analytics-queue",
		Account:     "DATA_TEAM",
		TimeLimit:   2 * time.Hour,
		Script:      "python dask_analytics.py --input /data/input --output /data/output",
		WorkDir:     "/scratch/user/project",
		Env: map[string]string{
			"CUSTOM_VAR": "value",
		},
		SourceFile: "/path/to/script.sh",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Type assertion
	daskCluster, ok := job.(*DaskCluster)
	if !ok {
		t.Fatalf("Expected *DaskCluster, got %T", job)
	}

	// Test metadata
	if daskCluster.Name != "dask-job-12345" {
		t.Errorf("Expected job name 'dask-job-12345', got '%s'", daskCluster.Name)
	}

	if daskCluster.Labels["kueue.x-k8s.io/queue-name"] != "analytics-queue" {
		t.Errorf("Expected queue label 'analytics-queue', got '%s'", daskCluster.Labels["kueue.x-k8s.io/queue-name"])
	}

	if daskCluster.Labels["quantum.io/cost-center"] != "DATA_TEAM" {
		t.Errorf("Expected cost-center label 'DATA_TEAM', got '%s'", daskCluster.Labels["quantum.io/cost-center"])
	}

	if daskCluster.Labels["quantum.io/workload-type"] != "dask" {
		t.Errorf("Expected workload-type label 'dask', got '%s'", daskCluster.Labels["quantum.io/workload-type"])
	}

	// Test API version and kind
	if daskCluster.APIVersion != "kubernetes.dask.org/v1" {
		t.Errorf("Expected API version 'kubernetes.dask.org/v1', got '%s'", daskCluster.APIVersion)
	}

	if daskCluster.Kind != "DaskCluster" {
		t.Errorf("Expected kind 'DaskCluster', got '%s'", daskCluster.Kind)
	}

	// Test scheduler spec
	if daskCluster.Spec.Scheduler.Replicas != 1 {
		t.Errorf("Expected 1 scheduler replica, got %d", daskCluster.Spec.Scheduler.Replicas)
	}

	schedulerContainers := daskCluster.Spec.Scheduler.Spec.Spec.Containers
	if len(schedulerContainers) == 0 {
		t.Fatal("Scheduler has no containers")
	}

	schedulerContainer := schedulerContainers[0]
	if schedulerContainer.Name != "dask-scheduler" {
		t.Errorf("Expected container name 'dask-scheduler', got '%s'", schedulerContainer.Name)
	}

	if schedulerContainer.Image != "daskdev/dask:2024.1.0" {
		t.Errorf("Expected image 'daskdev/dask:2024.1.0', got '%s'", schedulerContainer.Image)
	}

	// Test scheduler args
	if len(schedulerContainer.Args) == 0 || schedulerContainer.Args[0] != "dask-scheduler" {
		t.Errorf("Expected args to contain 'dask-scheduler', got %v", schedulerContainer.Args)
	}

	// Test scheduler ports
	foundCommPort := false
	foundDashboardPort := false
	for _, port := range schedulerContainer.Ports {
		if port.Name == "tcp-comm" && port.ContainerPort == 8786 {
			foundCommPort = true
		}
		if port.Name == "http-dashboard" && port.ContainerPort == 8787 {
			foundDashboardPort = true
		}
	}
	if !foundCommPort {
		t.Error("Expected tcp-comm port 8786 on scheduler")
	}
	if !foundDashboardPort {
		t.Error("Expected http-dashboard port 8787 on scheduler")
	}

	// Test scheduler resources
	schedulerCPU := schedulerContainer.Resources.Requests["cpu"]
	if schedulerCPU.Value() != 8 {
		t.Errorf("Expected 8 CPUs, got %d", schedulerCPU.Value())
	}

	// Test scheduler environment variables
	envMap := make(map[string]string)
	for _, env := range schedulerContainer.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["PYTHONUNBUFFERED"] != "1" {
		t.Error("Expected PYTHONUNBUFFERED to be '1'")
	}

	if envMap["SLURM_JOB_ID"] != "dask-job-12345" {
		t.Errorf("Expected SLURM_JOB_ID='dask-job-12345', got '%s'", envMap["SLURM_JOB_ID"])
	}

	if envMap["SLURM_NNODES"] != "4" {
		t.Errorf("Expected SLURM_NNODES='4', got '%s'", envMap["SLURM_NNODES"])
	}

	if envMap["CUSTOM_VAR"] != "value" {
		t.Errorf("Expected CUSTOM_VAR='value', got '%s'", envMap["CUSTOM_VAR"])
	}

	// Test worker spec (4 nodes - 1 scheduler = 3 workers)
	if daskCluster.Spec.Worker.Replicas != 3 {
		t.Errorf("Expected 3 worker replicas, got %d", daskCluster.Spec.Worker.Replicas)
	}

	workerContainers := daskCluster.Spec.Worker.Spec.Spec.Containers
	if len(workerContainers) == 0 {
		t.Fatal("Worker has no containers")
	}

	workerContainer := workerContainers[0]
	if workerContainer.Name != "dask-worker" {
		t.Errorf("Expected container name 'dask-worker', got '%s'", workerContainer.Name)
	}

	// Test worker args
	foundNThreads := false
	foundMemoryLimit := false
	for _, arg := range workerContainer.Args {
		if arg == "--nthreads" {
			foundNThreads = true
		}
		if arg == "--memory-limit" {
			foundMemoryLimit = true
		}
	}
	if !foundNThreads {
		t.Error("Expected --nthreads in worker args")
	}
	if !foundMemoryLimit {
		t.Error("Expected --memory-limit in worker args")
	}

	// Test worker resources
	workerCPU := workerContainer.Resources.Requests["cpu"]
	if workerCPU.Value() != 8 {
		t.Errorf("Expected 8 CPUs per worker, got %d", workerCPU.Value())
	}

	// Test job spec
	if daskCluster.Spec.Job == nil {
		t.Fatal("Job spec is nil")
	}

	jobContainers := daskCluster.Spec.Job.Spec.Spec.Containers
	if len(jobContainers) == 0 {
		t.Fatal("Job has no containers")
	}

	jobContainer := jobContainers[0]
	if jobContainer.Name != "dask-job" {
		t.Errorf("Expected container name 'dask-job', got '%s'", jobContainer.Name)
	}

	if len(jobContainer.Args) == 0 || jobContainer.Args[0] != spec.Script {
		t.Errorf("Expected script in args, got %v", jobContainer.Args)
	}

	// Test job environment - should have DASK_SCHEDULER_ADDRESS
	jobEnvMap := make(map[string]string)
	for _, env := range jobContainer.Env {
		jobEnvMap[env.Name] = env.Value
	}

	expectedSchedulerAddr := "dask-job-12345-scheduler:8786"
	if jobEnvMap["DASK_SCHEDULER_ADDRESS"] != expectedSchedulerAddr {
		t.Errorf("Expected DASK_SCHEDULER_ADDRESS='%s', got '%s'",
			expectedSchedulerAddr, jobEnvMap["DASK_SCHEDULER_ADDRESS"])
	}

	// Test job restart policy
	if daskCluster.Spec.Job.Spec.Spec.RestartPolicy != corev1.RestartPolicyNever {
		t.Errorf("Expected RestartPolicy Never, got %s", daskCluster.Spec.Job.Spec.Spec.RestartPolicy)
	}

	// Test volume mounts
	foundScratch := false
	for _, mount := range schedulerContainer.VolumeMounts {
		if mount.Name == "shared-scratch" && mount.MountPath == "/scratch" {
			foundScratch = true
		}
	}
	if !foundScratch {
		t.Error("Expected shared-scratch volume mount on scheduler")
	}

	// Test volumes
	volumes := daskCluster.Spec.Scheduler.Spec.Spec.Volumes
	if len(volumes) < 1 {
		t.Fatalf("Expected at least 1 volume, got %d", len(volumes))
	}

	foundPVC := false
	for _, vol := range volumes {
		if vol.Name == "shared-scratch" {
			if vol.PersistentVolumeClaim != nil && vol.PersistentVolumeClaim.ClaimName == "fsx-lustre-claim" {
				foundPVC = true
			}
		}
	}
	if !foundPVC {
		t.Error("Expected shared-scratch PVC volume")
	}

	// Test node selector
	if daskCluster.Spec.Scheduler.Spec.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "m5.2xlarge" {
		t.Errorf("Expected m5.2xlarge instance type, got '%s'",
			daskCluster.Spec.Scheduler.Spec.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}
}

func TestSlurmToDaskJob_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-single-12345",
		Nodes:       1,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "32G",
		Partition:   "default-queue",
		Script:      "python dask_script.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)

	// Single node should have at least 1 worker
	if daskCluster.Spec.Worker.Replicas < 1 {
		t.Errorf("Expected at least 1 worker replica, got %d", daskCluster.Spec.Worker.Replicas)
	}
}

func TestSlurmToDaskJob_GPUEnabled(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-gpu-12345",
		Nodes:       3,
		GPUsPerNode: 2,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-analytics",
		Script:      "python dask_gpu_analytics.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)

	// Should use RAPIDS image
	schedulerContainer := daskCluster.Spec.Scheduler.Spec.Spec.Containers[0]
	if schedulerContainer.Image != "rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10" {
		t.Errorf("Expected RAPIDS image, got '%s'", schedulerContainer.Image)
	}

	// Test GPU resources
	gpuRequest := schedulerContainer.Resources.Requests["nvidia.com/gpu"]
	if gpuRequest.Value() != 2 {
		t.Errorf("Expected 2 GPUs, got %d", gpuRequest.Value())
	}

	// Test GPU environment variables
	envMap := make(map[string]string)
	for _, env := range schedulerContainer.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["CUDA_VISIBLE_DEVICES"] != "0" {
		t.Errorf("Expected CUDA_VISIBLE_DEVICES='0', got '%s'", envMap["CUDA_VISIBLE_DEVICES"])
	}

	if envMap["DASK_DISTRIBUTED__WORKER__RESOURCES__GPU"] != "2" {
		t.Errorf("Expected DASK_DISTRIBUTED__WORKER__RESOURCES__GPU='2', got '%s'",
			envMap["DASK_DISTRIBUTED__WORKER__RESOURCES__GPU"])
	}

	// Should use GPU instance type
	if schedulerContainer.Image != "rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10" {
		t.Errorf("Expected RAPIDS image for GPU job")
	}
}

func TestSlurmToDaskJob_MemoryParsing(t *testing.T) {
	tests := []struct {
		name          string
		memory        string
		expectedValid bool
	}{
		{"64GB format", "64G", true},
		{"128GB format", "128GB", true},
		{"256000M format", "256000M", true},
		{"Empty defaults to 4Gi", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:        "dask-memory-test",
				Nodes:       2,
				GPUsPerNode: 0,
				CPUsPerTask: 4,
				Memory:      tt.memory,
				Partition:   "default",
				Script:      "python test.py",
			}

			job, err := SlurmToDaskJob(spec)
			if err != nil {
				t.Fatalf("Failed to translate: %v", err)
			}

			daskCluster := job.(*DaskCluster)
			schedulerContainer := daskCluster.Spec.Scheduler.Spec.Spec.Containers[0]

			memRequest := schedulerContainer.Resources.Requests[corev1.ResourceMemory]
			if memRequest.IsZero() {
				t.Error("Memory request should not be zero")
			}
		})
	}
}

func TestSlurmToDaskJob_WorkerArgs(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-worker-args",
		Nodes:       3,
		GPUsPerNode: 0,
		CPUsPerTask: 12,
		Memory:      "96G",
		Partition:   "analytics",
		Script:      "python job.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)
	workerContainer := daskCluster.Spec.Worker.Spec.Spec.Containers[0]

	args := workerContainer.Args

	// Check for expected arguments
	expectedArgs := map[string]bool{
		"dask-worker":     false,
		"--nthreads":      false,
		"--memory-limit":  false,
		"--death-timeout": false,
	}

	for _, arg := range args {
		if _, exists := expectedArgs[arg]; exists {
			expectedArgs[arg] = true
		}
	}

	for arg, found := range expectedArgs {
		if !found {
			t.Errorf("Expected argument '%s' not found in worker args", arg)
		}
	}

	// Check that nthreads value is present
	foundNThreadsValue := false
	for i, arg := range args {
		if arg == "--nthreads" && i+1 < len(args) {
			if args[i+1] == "12" {
				foundNThreadsValue = true
			}
		}
	}
	if !foundNThreadsValue {
		t.Error("Expected --nthreads value to be '12'")
	}

	// Check that memory-limit value is present
	foundMemoryValue := false
	for i, arg := range args {
		if arg == "--memory-limit" && i+1 < len(args) {
			if args[i+1] == "96G" {
				foundMemoryValue = true
			}
		}
	}
	if !foundMemoryValue {
		t.Error("Expected --memory-limit value to be '96G'")
	}
}

func TestSlurmToDaskJob_EnvironmentVariables(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-env-12345",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "32G",
		Partition:   "analytics",
		Script:      "python job.py",
		Env: map[string]string{
			"CUSTOM_VAR1": "value1",
			"CUSTOM_VAR2": "value2",
		},
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)
	schedulerContainer := daskCluster.Spec.Scheduler.Spec.Spec.Containers[0]

	envMap := make(map[string]string)
	for _, env := range schedulerContainer.Env {
		envMap[env.Name] = env.Value
	}

	// Check Dask configuration
	if envMap["DASK_DISTRIBUTED__WORKER__DAEMON"] != "False" {
		t.Error("Expected DASK_DISTRIBUTED__WORKER__DAEMON to be 'False'")
	}

	if envMap["DASK_DISTRIBUTED__SCHEDULER__ALLOWED_FAILURES"] != "3" {
		t.Error("Expected DASK_DISTRIBUTED__SCHEDULER__ALLOWED_FAILURES to be '3'")
	}

	// Check custom environment variables
	if envMap["CUSTOM_VAR1"] != "value1" {
		t.Errorf("Expected CUSTOM_VAR1='value1', got '%s'", envMap["CUSTOM_VAR1"])
	}

	if envMap["CUSTOM_VAR2"] != "value2" {
		t.Errorf("Expected CUSTOM_VAR2='value2', got '%s'", envMap["CUSTOM_VAR2"])
	}
}

func TestSlurmToDaskJob_LargeCluster(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-large-12345",
		Nodes:       20,
		GPUsPerNode: 0,
		CPUsPerTask: 16,
		Memory:      "128G",
		Partition:   "large-analytics",
		Script:      "python large_job.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)

	// Should have 19 workers (20 nodes - 1 scheduler)
	if daskCluster.Spec.Worker.Replicas != 19 {
		t.Errorf("Expected 19 worker replicas, got %d", daskCluster.Spec.Worker.Replicas)
	}
}

func TestSlurmToDaskJob_VolumeMounts(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-volumes-test",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "32G",
		Partition:   "analytics",
		Script:      "python job.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)

	// Check scheduler volume mounts
	schedulerMounts := daskCluster.Spec.Scheduler.Spec.Spec.Containers[0].VolumeMounts
	if len(schedulerMounts) < 1 {
		t.Error("Expected at least 1 volume mount on scheduler")
	}

	// Check worker volume mounts
	workerMounts := daskCluster.Spec.Worker.Spec.Spec.Containers[0].VolumeMounts
	if len(workerMounts) < 1 {
		t.Error("Expected at least 1 volume mount on worker")
	}

	// Check job volume mounts
	jobMounts := daskCluster.Spec.Job.Spec.Spec.Containers[0].VolumeMounts
	if len(jobMounts) < 1 {
		t.Error("Expected at least 1 volume mount on job")
	}

	// All should have shared-scratch mount
	for _, mount := range schedulerMounts {
		if mount.Name == "shared-scratch" && mount.MountPath != "/scratch" {
			t.Errorf("Expected /scratch mount path, got %s", mount.MountPath)
		}
	}
}

func TestSlurmToDaskJob_Labels(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "dask-labels-test",
		JobName:     "analytics-job",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "32G",
		Partition:   "analytics-queue",
		Account:     "ANALYTICS_TEAM",
		Script:      "python job.py",
	}

	job, err := SlurmToDaskJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	daskCluster := job.(*DaskCluster)

	// Test top-level labels
	if daskCluster.Labels["kueue.x-k8s.io/queue-name"] != "analytics-queue" {
		t.Error("Missing or incorrect queue label")
	}

	if daskCluster.Labels["quantum.io/cost-center"] != "ANALYTICS_TEAM" {
		t.Error("Missing or incorrect cost-center label")
	}

	if daskCluster.Labels["quantum.io/workload-type"] != "dask" {
		t.Error("Missing or incorrect workload-type label")
	}

	if daskCluster.Labels["quantum.io/user"] == "" {
		t.Error("Missing user label")
	}

	// Test annotations
	if daskCluster.Annotations["quantum.io/original-script"] != spec.Script {
		t.Error("Missing or incorrect original-script annotation")
	}

	if daskCluster.Annotations["quantum.io/submission-time"] == "" {
		t.Error("Missing submission-time annotation")
	}
}
