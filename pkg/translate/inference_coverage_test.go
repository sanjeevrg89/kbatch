package translate

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	"github.com/stretchr/testify/assert"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
)

// TestInferenceService_DeepCopyObject tests the DeepCopyObject method
func TestInferenceService_DeepCopyObject(t *testing.T) {
	t.Run("copy nil service", func(t *testing.T) {
		var svc *InferenceService
		result := svc.DeepCopyObject()
		assert.Nil(t, result)
	})

	t.Run("copy valid service", func(t *testing.T) {
		original := &InferenceService{
			Spec: InferenceServiceSpec{
				Predictor: PredictorSpec{
					MaxReplicas: 3,
				},
			},
		}
		result := original.DeepCopyObject()
		assert.NotNil(t, result)
		copied, ok := result.(*InferenceService)
		assert.True(t, ok)
		assert.Equal(t, original.Spec.Predictor.MaxReplicas, copied.Spec.Predictor.MaxReplicas)
	})
}

// TestSlurmToInferenceService tests the SlurmToInferenceService function
func TestSlurmToInferenceService(t *testing.T) {
	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		validate func(*testing.T, interface{})
	}{
		{
			name: "basic inference service",
			spec: &slurm.JobSpec{
				Name:        "test-inference",
				JobName:     "inference-job",
				Nodes:       2,
				Partition:   "default",
				Account:     "research",
				CPUsPerTask: 4,
				Memory:      "8G",
				GPUsPerNode: 0,
				Script:      "#!/bin/bash\npython inference.py",
				Env:         map[string]string{"MODEL_PATH": "/models/gpt"},
			},
			validate: func(t *testing.T, obj interface{}) {
				svc, ok := obj.(*InferenceService)
				assert.True(t, ok)
				assert.Equal(t, "serving.kserve.io/v1beta1", svc.APIVersion)
				assert.Equal(t, "InferenceService", svc.Kind)
				assert.Equal(t, "test-inference", svc.Name)
				assert.Equal(t, "kserve-container", svc.Spec.Predictor.Containers[0].Name)
				assert.NotNil(t, svc.Spec.Predictor.MinReplicas)
				assert.Equal(t, int32(1), *svc.Spec.Predictor.MinReplicas)
				assert.Equal(t, int32(2), svc.Spec.Predictor.MaxReplicas)
			},
		},
		{
			name: "inference service with GPUs",
			spec: &slurm.JobSpec{
				Name:        "gpu-inference",
				Nodes:       4,
				CPUsPerTask: 8,
				Memory:      "16G",
				GPUsPerNode: 2,
				Partition:   "gpu-queue",
			},
			validate: func(t *testing.T, obj interface{}) {
				svc, ok := obj.(*InferenceService)
				assert.True(t, ok)
				assert.Equal(t, int32(4), svc.Spec.Predictor.MaxReplicas)
				resources := svc.Spec.Predictor.Containers[0].Resources.Requests
				_, cpuFound := resources[corev1.ResourceCPU]
				_, gpuFound := resources["nvidia.com/gpu"]
				assert.True(t, cpuFound, "CPU resource should be present")
				assert.True(t, gpuFound, "GPU resource should be present")
			},
		},
		{
			name: "inference service with single node (min 1)",
			spec: &slurm.JobSpec{
				Name:        "single-inference",
				Nodes:       0,
				CPUsPerTask: 2,
				Memory:      "4G",
			},
			validate: func(t *testing.T, obj interface{}) {
				svc, ok := obj.(*InferenceService)
				assert.True(t, ok)
				assert.Equal(t, int32(1), svc.Spec.Predictor.MaxReplicas)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := SlurmToInferenceService(tt.spec)
			assert.NoError(t, err)
			assert.NotNil(t, result)
			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestSlurmToVLLMDeployment tests the SlurmToVLLMDeployment function
func TestSlurmToVLLMDeployment(t *testing.T) {
	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		validate func(*testing.T, interface{})
	}{
		{
			name: "basic vLLM deployment",
			spec: &slurm.JobSpec{
				Name:        "vllm-deployment",
				Nodes:       3,
				CPUsPerTask: 16,
				Memory:      "32G",
				GPUsPerNode: 4,
				Partition:   " inference",
				Account:     "ml-team",
				Script:      "vllm serve model",
			},
			validate: func(t *testing.T, obj interface{}) {
				deploy, ok := obj.(*appsv1.Deployment)
				assert.True(t, ok)
				assert.Equal(t, "apps/v1", deploy.APIVersion)
				assert.Equal(t, "Deployment", deploy.Kind)
				assert.Equal(t, "vllm-deployment", deploy.Name)
				assert.NotNil(t, deploy.Spec.Replicas)
				assert.Equal(t, int32(3), *deploy.Spec.Replicas)
				assert.Equal(t, "vllm-server", deploy.Spec.Template.Spec.Containers[0].Name)
				assert.Equal(t, "vllm/vllm-openai:latest", deploy.Spec.Template.Spec.Containers[0].Image)
				assert.Len(t, deploy.Spec.Template.Spec.Containers[0].Ports, 1)
				assert.Equal(t, int32(8000), deploy.Spec.Template.Spec.Containers[0].Ports[0].ContainerPort)
			},
		},
		{
			name: "vLLM with memory volumes",
			spec: &slurm.JobSpec{
				Name:        "vllm-with-volumes",
				Nodes:       1,
				CPUsPerTask: 8,
				Memory:      "16G",
			},
			validate: func(t *testing.T, obj interface{}) {
				deploy, ok := obj.(*appsv1.Deployment)
				assert.True(t, ok)
				volumes := deploy.Spec.Template.Spec.Volumes
				assert.Len(t, volumes, 2)
				assert.Equal(t, "shared-scratch", volumes[0].Name)
				assert.Equal(t, "dshm", volumes[1].Name)
				assert.NotNil(t, volumes[1].EmptyDir)
				assert.Equal(t, corev1.StorageMediumMemory, volumes[1].EmptyDir.Medium)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := SlurmToVLLMDeployment(tt.spec)
			assert.NoError(t, err)
			assert.NotNil(t, result)
			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestSlurmToBatchJob tests the SlurmToBatchJob function
func TestSlurmToBatchJob(t *testing.T) {
	tests := []struct {
		name     string
		spec     *slurm.JobSpec
		validate func(*testing.T, interface{})
	}{
		{
			name: "basic batch job",
			spec: &slurm.JobSpec{
				Name:        "batch-job",
				Nodes:       5,
				CPUsPerTask: 2,
				Memory:      "4G",
				Partition:   "batch",
				Account:     "analytics",
				Script:      "#!/bin/bash\necho 'Hello World'",
			},
			validate: func(t *testing.T, obj interface{}) {
				job, ok := obj.(*batchv1.Job)
				assert.True(t, ok)
				assert.Equal(t, "batch/v1", job.APIVersion)
				assert.Equal(t, "Job", job.Kind)
				assert.Equal(t, "batch-job", job.Name)
				assert.NotNil(t, job.Spec.Parallelism)
				assert.Equal(t, int32(5), *job.Spec.Parallelism)
				assert.Equal(t, int32(5), *job.Spec.Completions)
				assert.NotNil(t, job.Spec.BackoffLimit)
				assert.Equal(t, int32(3), *job.Spec.BackoffLimit)
			},
		},
		{
			name: "batch job with GPUs",
			spec: &slurm.JobSpec{
				Name:        "gpu-batch",
				Nodes:       2,
				CPUsPerTask: 4,
				Memory:      "8G",
				GPUsPerNode: 2,
				Script:      "python train.py",
			},
			validate: func(t *testing.T, obj interface{}) {
				job, ok := obj.(*batchv1.Job)
				assert.True(t, ok)
				container := job.Spec.Template.Spec.Containers[0]
				assert.Equal(t, "batch-job", container.Name)
				assert.Equal(t, "ubuntu:22.04", container.Image)
				resources := container.Resources.Requests
				_, gpuFound := resources["nvidia.com/gpu"]
				assert.True(t, gpuFound, "GPU resource should be present")
			},
		},
		{
			name: "batch job with single node",
			spec: &slurm.JobSpec{
				Name:        "single-batch",
				Nodes:       0,
				CPUsPerTask: 1,
				Memory:      "2G",
			},
			validate: func(t *testing.T, obj interface{}) {
				job, ok := obj.(*batchv1.Job)
				assert.True(t, ok)
				assert.Equal(t, int32(1), *job.Spec.Parallelism)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := SlurmToBatchJob(tt.spec)
			assert.NoError(t, err)
			assert.NotNil(t, result)
			if tt.validate != nil {
				tt.validate(t, result)
			}
		})
	}
}

// TestBuildInferenceResources tests the buildInferenceResources function
func TestBuildInferenceResources(t *testing.T) {
	t.Run("resources with CPU and memory", func(t *testing.T) {
		spec := &slurm.JobSpec{
			CPUsPerTask: 8,
			Memory:      "16G",
		}
		resources := buildInferenceResources(spec)
		assert.Contains(t, resources, corev1.ResourceCPU)
		assert.Contains(t, resources, corev1.ResourceMemory)
		cpu := resources[corev1.ResourceCPU]
		assert.Equal(t, "8", cpu.String())
	})

	t.Run("resources with GPU", func(t *testing.T) {
		spec := &slurm.JobSpec{
			CPUsPerTask: 4,
			Memory:      "8G",
			GPUsPerNode: 2,
		}
		resources := buildInferenceResources(spec)
		// Check GPU resource exists
		gpu, found := resources["nvidia.com/gpu"]
		assert.True(t, found, "GPU resource should be present")
		assert.Equal(t, int64(2), gpu.Value())
	})

	t.Run("resources without GPU", func(t *testing.T) {
		spec := &slurm.JobSpec{
			CPUsPerTask: 2,
			Memory:      "4G",
			GPUsPerNode: 0,
		}
		resources := buildInferenceResources(spec)
		_, found := resources["nvidia.com/gpu"]
		assert.False(t, found, "GPU resource should not be present")
	})
}

// TestBuildBatchResources tests the buildBatchResources function
func TestBuildBatchResources(t *testing.T) {
	t.Run("batch resources with CPU and memory", func(t *testing.T) {
		spec := &slurm.JobSpec{
			CPUsPerTask: 16,
			Memory:      "32G",
		}
		resources := buildBatchResources(spec)
		_, cpuFound := resources[corev1.ResourceCPU]
		_, memFound := resources[corev1.ResourceMemory]
		assert.True(t, cpuFound, "CPU resource should be present")
		assert.True(t, memFound, "Memory resource should be present")
	})

	t.Run("batch resources with GPU", func(t *testing.T) {
		spec := &slurm.JobSpec{
			CPUsPerTask: 8,
			Memory:      "16G",
			GPUsPerNode: 4,
		}
		resources := buildBatchResources(spec)
		gpu, found := resources["nvidia.com/gpu"]
		assert.True(t, found, "GPU resource should be present")
		assert.Equal(t, int64(4), gpu.Value())
	})
}

// TestBuildInferenceEnvironment tests the buildInferenceEnvironment function
func TestBuildInferenceEnvironment(t *testing.T) {
	t.Run("basic inference environment", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "test-job",
			JobName: "inference-test",
			Env:     map[string]string{"MODEL": "gpt-4"},
		}
		envVars := buildInferenceEnvironment(spec)
		assert.Len(t, envVars, 4) // PYTHONUNBUFFERED, SLURM_JOB_ID, SLURM_JOB_NAME, MODEL

		envMap := make(map[string]string)
		for _, env := range envVars {
			envMap[env.Name] = env.Value
		}
		assert.Equal(t, "1", envMap["PYTHONUNBUFFERED"])
		assert.Equal(t, "test-job", envMap["SLURM_JOB_ID"])
		assert.Equal(t, "inference-test", envMap["SLURM_JOB_NAME"])
		assert.Equal(t, "gpt-4", envMap["MODEL"])
	})

	t.Run("inference environment without custom env", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "basic-job",
			JobName: "basic",
			Env:     map[string]string{},
		}
		envVars := buildInferenceEnvironment(spec)
		assert.Len(t, envVars, 3)
	})
}

// TestBuildVLLMEnvironment tests the buildVLLMEnvironment function
func TestBuildVLLMEnvironment(t *testing.T) {
	t.Run("vLLM environment with GPUs", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:       "vllm-job",
			JobName:    "vllm-test",
			GPUsPerNode: 4,
			Env:        map[string]string{"MODEL_PATH": "/models"},
		}
		envVars := buildVLLMEnvironment(spec)

		envMap := make(map[string]string)
		for _, env := range envVars {
			envMap[env.Name] = env.Value
		}

		assert.Equal(t, "spawn", envMap["VLLM_WORKER_MULTIPROC_METHOD"])
		assert.Equal(t, "1", envMap["PYTHONUNBUFFERED"])
		assert.Equal(t, "vllm-job", envMap["SLURM_JOB_ID"])
		assert.Equal(t, "4", envMap["VLLM_TENSOR_PARALLEL_SIZE"])
		assert.Equal(t, "/models", envMap["MODEL_PATH"])
	})

	t.Run("vLLM environment without GPUs", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:       "vllm-cpu",
			JobName:    "vllm-cpu-test",
			GPUsPerNode: 0,
		}
		envVars := buildVLLMEnvironment(spec)

		envMap := make(map[string]string)
		for _, env := range envVars {
			envMap[env.Name] = env.Value
		}

		assert.NotContains(t, envMap, "VLLM_TENSOR_PARALLEL_SIZE")
	})
}

// TestBuildBatchEnvironment tests the buildBatchEnvironment function
func TestBuildBatchEnvironment(t *testing.T) {
	t.Run("batch environment variables", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:    "batch-job",
			JobName: "batch-test",
			Nodes:   4,
			Env:     map[string]string{"DATA_PATH": "/data"},
		}
		envVars := buildBatchEnvironment(spec)

		envMap := make(map[string]string)
		for _, env := range envVars {
			envMap[env.Name] = env.Value
		}

		assert.Equal(t, "batch-job", envMap["SLURM_JOB_ID"])
		assert.Equal(t, "batch-test", envMap["SLURM_JOB_NAME"])
		assert.Equal(t, "4", envMap["SLURM_NNODES"])
		assert.Equal(t, "4", envMap["SLURM_NTASKS"])
		assert.Equal(t, "/data", envMap["DATA_PATH"])
	})

	t.Run("batch environment with custom env vars", func(t *testing.T) {
		spec := &slurm.JobSpec{
			Name:  "env-test",
			Nodes: 2,
			Env: map[string]string{
				"VAR1": "value1",
				"VAR2": "value2",
				"VAR3": "value3",
			},
		}
		envVars := buildBatchEnvironment(spec)
		// 4 basic vars + 3 custom vars
		assert.Len(t, envVars, 7)
	})
}

// TestDaskDeepCopyObject tests the DeepCopyObject for DaskCluster
func TestDaskDeepCopyObject(t *testing.T) {
	t.Run("copy nil dask cluster", func(t *testing.T) {
		var cluster *DaskCluster
		result := cluster.DeepCopyObject()
		assert.Nil(t, result)
	})

	t.Run("copy valid dask cluster", func(t *testing.T) {
		original := &DaskCluster{
			Spec: DaskClusterSpec{
				Worker: DaskWorkerSpec{
					Replicas: 3,
				},
			},
		}
		result := original.DeepCopyObject()
		assert.NotNil(t, result)
		copied, ok := result.(*DaskCluster)
		assert.True(t, ok)
		assert.Equal(t, original.Spec.Worker.Replicas, copied.Spec.Worker.Replicas)
	})
}

