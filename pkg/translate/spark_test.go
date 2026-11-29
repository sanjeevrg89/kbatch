package translate

import (
	"testing"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

func TestSlurmToSparkJob_MultiNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-job-12345",
		JobName:     "spark-analytics",
		Nodes:       5,
		GPUsPerNode: 0,
		CPUsPerTask: 8,
		Memory:      "32G",
		Partition:   "analytics-queue",
		Account:     "DATA_TEAM",
		TimeLimit:   2 * time.Hour,
		Script:      "spark-submit analytics.py --input /data/input --output /data/output",
		WorkDir:     "/scratch/user/project",
		Env: map[string]string{
			"SPARK_CUSTOM_VAR": "value",
		},
		SourceFile: "/path/to/script.sh",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	// Type assertion
	sparkApp, ok := job.(*SparkApplication)
	if !ok {
		t.Fatalf("Expected *SparkApplication, got %T", job)
	}

	// Test metadata
	if sparkApp.Name != "spark-job-12345" {
		t.Errorf("Expected job name 'spark-job-12345', got '%s'", sparkApp.Name)
	}

	if sparkApp.Labels["kueue.x-k8s.io/queue-name"] != "analytics-queue" {
		t.Errorf("Expected queue label 'analytics-queue', got '%s'", sparkApp.Labels["kueue.x-k8s.io/queue-name"])
	}

	if sparkApp.Labels["kbatch.io/cost-center"] != "DATA_TEAM" {
		t.Errorf("Expected cost-center label 'DATA_TEAM', got '%s'", sparkApp.Labels["kbatch.io/cost-center"])
	}

	if sparkApp.Labels["kbatch.io/workload-type"] != "spark" {
		t.Errorf("Expected workload-type label 'spark', got '%s'", sparkApp.Labels["kbatch.io/workload-type"])
	}

	// Test API version and kind
	if sparkApp.APIVersion != "sparkoperator.k8s.io/v1beta2" {
		t.Errorf("Expected API version 'sparkoperator.k8s.io/v1beta2', got '%s'", sparkApp.APIVersion)
	}

	if sparkApp.Kind != "SparkApplication" {
		t.Errorf("Expected kind 'SparkApplication', got '%s'", sparkApp.Kind)
	}

	// Test spec
	if sparkApp.Spec.Type != "Python" {
		t.Errorf("Expected type 'Python', got '%s'", sparkApp.Spec.Type)
	}

	if sparkApp.Spec.Mode != "cluster" {
		t.Errorf("Expected mode 'cluster', got '%s'", sparkApp.Spec.Mode)
	}

	if sparkApp.Spec.Image != "apache/spark:3.5.0-python3" {
		t.Errorf("Expected image 'apache/spark:3.5.0-python3', got '%s'", sparkApp.Spec.Image)
	}

	if sparkApp.Spec.SparkVersion != "3.5.0" {
		t.Errorf("Expected SparkVersion '3.5.0', got '%s'", sparkApp.Spec.SparkVersion)
	}

	if sparkApp.Spec.RestartPolicy.Type != "Never" {
		t.Errorf("Expected restart policy 'Never', got '%s'", sparkApp.Spec.RestartPolicy.Type)
	}

	// Test driver configuration
	if sparkApp.Spec.Driver.Cores != 8 {
		t.Errorf("Expected driver cores 8, got %d", sparkApp.Spec.Driver.Cores)
	}

	if sparkApp.Spec.Driver.Memory != "32G" {
		t.Errorf("Expected driver memory '32G', got '%s'", sparkApp.Spec.Driver.Memory)
	}

	if sparkApp.Spec.Driver.Labels["kbatch.io/role"] != "driver" {
		t.Errorf("Expected driver role label, got '%s'", sparkApp.Spec.Driver.Labels["kbatch.io/role"])
	}

	// Test driver environment variables
	envMap := make(map[string]string)
	for _, env := range sparkApp.Spec.Driver.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["SPARK_EXECUTOR_MEMORY"] != "32G" {
		t.Errorf("Expected SPARK_EXECUTOR_MEMORY='32G', got '%s'", envMap["SPARK_EXECUTOR_MEMORY"])
	}

	if envMap["SPARK_DRIVER_MEMORY"] != "32G" {
		t.Errorf("Expected SPARK_DRIVER_MEMORY='32G', got '%s'", envMap["SPARK_DRIVER_MEMORY"])
	}

	if envMap["PYTHONUNBUFFERED"] != "1" {
		t.Error("Expected PYTHONUNBUFFERED to be '1'")
	}

	if envMap["SLURM_JOB_ID"] != "spark-job-12345" {
		t.Errorf("Expected SLURM_JOB_ID='spark-job-12345', got '%s'", envMap["SLURM_JOB_ID"])
	}

	if envMap["SLURM_NNODES"] != "5" {
		t.Errorf("Expected SLURM_NNODES='5', got '%s'", envMap["SLURM_NNODES"])
	}

	if envMap["SPARK_CUSTOM_VAR"] != "value" {
		t.Errorf("Expected SPARK_CUSTOM_VAR='value', got '%s'", envMap["SPARK_CUSTOM_VAR"])
	}

	// Test driver volume mounts
	if len(sparkApp.Spec.Driver.VolumeMounts) < 1 {
		t.Errorf("Expected at least 1 volume mount, got %d", len(sparkApp.Spec.Driver.VolumeMounts))
	}

	foundScratch := false
	for _, mount := range sparkApp.Spec.Driver.VolumeMounts {
		if mount.Name == "shared-scratch" && mount.MountPath == "/scratch" {
			foundScratch = true
		}
	}
	if !foundScratch {
		t.Error("Expected shared-scratch volume mount")
	}

	// Test executor configuration (5 nodes - 1 driver = 4 executors)
	if sparkApp.Spec.Executor.Instances != 4 {
		t.Errorf("Expected 4 executor instances, got %d", sparkApp.Spec.Executor.Instances)
	}

	if sparkApp.Spec.Executor.Cores != 8 {
		t.Errorf("Expected executor cores 8, got %d", sparkApp.Spec.Executor.Cores)
	}

	if sparkApp.Spec.Executor.Memory != "32G" {
		t.Errorf("Expected executor memory '32G', got '%s'", sparkApp.Spec.Executor.Memory)
	}

	if sparkApp.Spec.Executor.Labels["kbatch.io/role"] != "executor" {
		t.Errorf("Expected executor role label, got '%s'", sparkApp.Spec.Executor.Labels["kbatch.io/role"])
	}

	// Test volumes
	if len(sparkApp.Spec.Volumes) < 1 {
		t.Fatalf("Expected at least 1 volume, got %d", len(sparkApp.Spec.Volumes))
	}

	foundPVC := false
	for _, vol := range sparkApp.Spec.Volumes {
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
	// Generic profile should not lock Spark jobs to AWS instance types
	if sparkApp.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			sparkApp.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}
}

func TestSlurmToSparkJob_SingleNode(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-single-12345",
		Nodes:       1,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "16G",
		Partition:   "default-queue",
		Script:      "spark-submit script.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Single node should have at least 1 executor
	if sparkApp.Spec.Executor.Instances < 1 {
		t.Errorf("Expected at least 1 executor instance, got %d", sparkApp.Spec.Executor.Instances)
	}
}

func TestSlurmToSparkJob_GPUEnabled(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-gpu-12345",
		Nodes:       3,
		GPUsPerNode: 2,
		CPUsPerTask: 8,
		Memory:      "64G",
		Partition:   "gpu-analytics",
		Script:      "spark-submit gpu_analytics.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Should use RAPIDS GPU image
	if sparkApp.Spec.Image != "nvcr.io/nvidia/spark:3.5.0-rapids-23.10-cuda12.0" {
		t.Errorf("Expected RAPIDS image, got '%s'", sparkApp.Spec.Image)
	}

	// Test GPU environment variables
	envMap := make(map[string]string)
	for _, env := range sparkApp.Spec.Driver.Env {
		envMap[env.Name] = env.Value
	}

	if envMap["SPARK_RAPIDS_ENABLED"] != "true" {
		t.Error("Expected SPARK_RAPIDS_ENABLED to be 'true'")
	}

	if envMap["SPARK_EXECUTOR_RESOURCE_GPU_AMOUNT"] != "2" {
		t.Errorf("Expected SPARK_EXECUTOR_RESOURCE_GPU_AMOUNT='2', got '%s'",
			envMap["SPARK_EXECUTOR_RESOURCE_GPU_AMOUNT"])
	}

	// Should use GPU instance type
	if sparkApp.Spec.NodeSelector["node.kubernetes.io/instance-type"] != "" {
		t.Errorf("Expected no hardcoded instance-type in generic profile, got '%s'",
			sparkApp.Spec.NodeSelector["node.kubernetes.io/instance-type"])
	}
}

func TestSlurmToSparkJob_MemoryParsing(t *testing.T) {
	tests := []struct {
		name          string
		memory        string
		expectedValue string
	}{
		{"64GB format", "64G", "64G"},
		{"128GB format", "128GB", "128GB"},
		{"Empty defaults to 4G", "", "4G"},
		{"256000M format", "256000M", "256000M"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				Name:        "spark-memory-test",
				Nodes:       2,
				GPUsPerNode: 0,
				CPUsPerTask: 4,
				Memory:      tt.memory,
				Partition:   "default",
				Script:      "spark-submit test.py",
			}

			job, err := SlurmToSparkJob(spec)
			if err != nil {
				t.Fatalf("Failed to translate: %v", err)
			}

			sparkApp := job.(*SparkApplication)

			if sparkApp.Spec.Driver.Memory != tt.expectedValue {
				t.Errorf("Expected driver memory '%s', got '%s'", tt.expectedValue, sparkApp.Spec.Driver.Memory)
			}

			if sparkApp.Spec.Executor.Memory != tt.expectedValue {
				t.Errorf("Expected executor memory '%s', got '%s'", tt.expectedValue, sparkApp.Spec.Executor.Memory)
			}
		})
	}
}

func TestSlurmToSparkJob_LargeCluster(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-large-12345",
		Nodes:       20,
		GPUsPerNode: 0,
		CPUsPerTask: 16,
		Memory:      "128G",
		Partition:   "large-analytics",
		Script:      "spark-submit large_job.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Should have 19 executors (20 nodes - 1 driver)
	if sparkApp.Spec.Executor.Instances != 19 {
		t.Errorf("Expected 19 executor instances, got %d", sparkApp.Spec.Executor.Instances)
	}

	// Driver and executors should have same resource allocation
	if sparkApp.Spec.Driver.Cores != 16 {
		t.Errorf("Expected 16 driver cores, got %d", sparkApp.Spec.Driver.Cores)
	}

	if sparkApp.Spec.Executor.Cores != 16 {
		t.Errorf("Expected 16 executor cores, got %d", sparkApp.Spec.Executor.Cores)
	}
}

func TestSlurmToSparkJob_EnvironmentVariables(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-env-12345",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "16G",
		Partition:   "analytics",
		Script:      "spark-submit job.py",
		Env: map[string]string{
			"CUSTOM_VAR1": "value1",
			"CUSTOM_VAR2": "value2",
			"AWS_REGION":  "us-east-1",
		},
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Check driver environment
	driverEnvMap := make(map[string]string)
	for _, env := range sparkApp.Spec.Driver.Env {
		driverEnvMap[env.Name] = env.Value
	}

	if driverEnvMap["CUSTOM_VAR1"] != "value1" {
		t.Errorf("Expected CUSTOM_VAR1='value1', got '%s'", driverEnvMap["CUSTOM_VAR1"])
	}

	if driverEnvMap["AWS_REGION"] != "us-east-1" {
		t.Errorf("Expected AWS_REGION='us-east-1', got '%s'", driverEnvMap["AWS_REGION"])
	}

	// Check executor environment
	executorEnvMap := make(map[string]string)
	for _, env := range sparkApp.Spec.Executor.Env {
		executorEnvMap[env.Name] = env.Value
	}

	if executorEnvMap["CUSTOM_VAR2"] != "value2" {
		t.Errorf("Expected CUSTOM_VAR2='value2', got '%s'", executorEnvMap["CUSTOM_VAR2"])
	}
}

func TestSlurmToSparkJob_CoreLimit(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-cores-test",
		Nodes:       3,
		GPUsPerNode: 0,
		CPUsPerTask: 12,
		Memory:      "32G",
		Partition:   "analytics",
		Script:      "spark-submit job.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// CoreLimit should match Cores
	if sparkApp.Spec.Driver.CoreLimit != "12" {
		t.Errorf("Expected driver CoreLimit '12', got '%s'", sparkApp.Spec.Driver.CoreLimit)
	}

	if sparkApp.Spec.Executor.CoreLimit != "12" {
		t.Errorf("Expected executor CoreLimit '12', got '%s'", sparkApp.Spec.Executor.CoreLimit)
	}
}

func TestSlurmToSparkJob_MainApplicationFile(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-app-file",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "16G",
		Partition:   "analytics",
		Script:      "spark-submit job.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Default application file path
	expectedPath := "local:///opt/spark/work-dir/job.py"
	if sparkApp.Spec.MainApplicationFile != expectedPath {
		t.Errorf("Expected MainApplicationFile '%s', got '%s'",
			expectedPath, sparkApp.Spec.MainApplicationFile)
	}
}

func TestSlurmToSparkJob_Labels(t *testing.T) {
	spec := &slurm.JobSpec{
		Name:        "spark-labels-test",
		JobName:     "analytics-job",
		Nodes:       2,
		GPUsPerNode: 0,
		CPUsPerTask: 4,
		Memory:      "16G",
		Partition:   "analytics-queue",
		Account:     "ANALYTICS_TEAM",
		Script:      "spark-submit job.py",
	}

	job, err := SlurmToSparkJob(spec)
	if err != nil {
		t.Fatalf("Failed to translate: %v", err)
	}

	sparkApp := job.(*SparkApplication)

	// Test top-level labels
	if sparkApp.Labels["kueue.x-k8s.io/queue-name"] != "analytics-queue" {
		t.Error("Missing or incorrect queue label")
	}

	if sparkApp.Labels["kbatch.io/cost-center"] != "ANALYTICS_TEAM" {
		t.Error("Missing or incorrect cost-center label")
	}

	if sparkApp.Labels["kbatch.io/workload-type"] != "spark" {
		t.Error("Missing or incorrect workload-type label")
	}

	// Test annotations
	if sparkApp.Annotations["kbatch.io/original-script"] != spec.Script {
		t.Error("Missing or incorrect original-script annotation")
	}

	if sparkApp.Annotations["kbatch.io/submission-time"] == "" {
		t.Error("Missing submission-time annotation")
	}
}
