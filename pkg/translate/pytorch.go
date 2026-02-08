package translate

import (
	"fmt"
	"os"
	"time"

	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	// Default container image for PyTorch jobs
	DefaultPyTorchImage = "pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime"

	// FSx Lustre PVC name (created during cluster setup)
	FSxLustrePVCName = "fsx-lustre-claim"

	// Default shared memory size for distributed training
	DefaultShmSize = "64Gi"
)

// SlurmToPyTorchJob converts a Slurm JobSpec to a Kubeflow PyTorchJob
func SlurmToPyTorchJob(spec *slurm.JobSpec) (*pytorchv1.PyTorchJob, error) {
	if spec.Nodes == 0 {
		spec.Nodes = 1
	}

	// Calculate master and worker replicas
	masterReplicas := int32(1)
	workerReplicas := int32(0)
	if spec.Nodes > 1 {
		workerReplicas = int32(spec.Nodes - 1)
	}

	fc := GetFrameworkConfig()

	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: fc.GetNamespace(),
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"quantum.io/workload-type":  "pytorch",
			},
			Annotations: map[string]string{
				"quantum.io/original-script": spec.Script,
				"quantum.io/submission-time": time.Now().Format(time.RFC3339),
				"quantum.io/source-file":     spec.SourceFile,
			},
		},
		Spec: pytorchv1.PyTorchJobSpec{
			PyTorchReplicaSpecs: map[pytorchv1.ReplicaType]*pytorchv1.ReplicaSpec{
				pytorchv1.PyTorchJobReplicaTypeMaster: {
					Replicas: &masterReplicas,
					Template: createPodTemplate(spec, true),
				},
			},
		},
	}

	// Add cost tracking labels
	if spec.Account != "" {
		job.Labels["quantum.io/cost-center"] = spec.Account
	}
	if user := os.Getenv("USER"); user != "" {
		job.Labels["quantum.io/user"] = user
	}

	// Add worker replicas if multi-node
	if workerReplicas > 0 {
		job.Spec.PyTorchReplicaSpecs[pytorchv1.PyTorchJobReplicaTypeWorker] = &pytorchv1.ReplicaSpec{
			Replicas: &workerReplicas,
			Template: createPodTemplate(spec, false),
		}
	}

	return job, nil
}

// createPodTemplate creates a pod template for master or worker
func createPodTemplate(spec *slurm.JobSpec, isMaster bool) corev1.PodTemplateSpec {
	fc := GetFrameworkConfig()

	// Determine container image from framework config
	image := fc.GetFrameworkImage("pytorch", spec.GPUsPerNode > 0)

	// Build environment variables
	envVars := buildEnvironmentVariables(spec)

	// Build resource requirements
	resources := buildResourceRequirements(spec)

	// Build volume mounts
	volumeMounts := buildVolumeMounts(spec)

	// Build volumes
	volumes := buildVolumes(spec)

	// Node selector for instance type
	nodeSelector := buildNodeSelector(spec)

	// Tolerations for GPU nodes
	tolerations := buildTolerations()

	template := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"quantum.io/workload-type": "pytorch",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:    "pytorch",
					Image:   image,
					Command: []string{"/bin/bash", "-c"},
					Args:    []string{spec.Script},
					Resources: resources,
					Env:       envVars,
					VolumeMounts: volumeMounts,
				},
			},
			Volumes:      volumes,
			NodeSelector: nodeSelector,
			Tolerations:  tolerations,
			RestartPolicy: corev1.RestartPolicyOnFailure,
		},
	}

	// Set working directory if specified
	if spec.WorkDir != "" {
		template.Spec.Containers[0].WorkingDir = spec.WorkDir
	}

	return template
}

// buildEnvironmentVariables creates environment variables for distributed training
func buildEnvironmentVariables(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// NCCL configuration for EFA networking
		{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
		{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
		{Name: "NCCL_DEBUG", Value: "INFO"},
		{Name: "NCCL_ALGO", Value: "Ring"},
		{Name: "NCCL_PROTO", Value: "Simple"},

		// AWS EFA configuration
		{Name: "FI_PROVIDER", Value: "efa"},
		{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
		{Name: "FI_EFA_FORK_SAFE", Value: "1"},

		// PyTorch distributed training
		{Name: "TORCH_DISTRIBUTED_DEBUG", Value: "INFO"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// CUDA configuration
		{Name: "CUDA_DEVICE_ORDER", Value: "PCI_BUS_ID"},
	}

	// Add user-defined environment variables
	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	// Add Slurm-compatible environment variables
	// (for scripts that reference $SLURM_* variables)
	envVars = append(envVars, corev1.EnvVar{
		Name:  "SLURM_JOB_NAME",
		Value: spec.JobName,
	})
	envVars = append(envVars, corev1.EnvVar{
		Name:  "SLURM_JOB_ID",
		Value: spec.Name,
	})
	envVars = append(envVars, corev1.EnvVar{
		Name:  "SLURM_NNODES",
		Value: fmt.Sprintf("%d", spec.Nodes),
	})
	if spec.Account != "" {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "SLURM_ACCOUNT",
			Value: spec.Account,
		})
	}

	return envVars
}

// buildResourceRequirements creates resource requests and limits
func buildResourceRequirements(spec *slurm.JobSpec) corev1.ResourceRequirements {
	requests := corev1.ResourceList{}
	limits := corev1.ResourceList{}

	// GPUs
	if spec.GPUsPerNode > 0 {
		gpuQuantity := resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
		requests["nvidia.com/gpu"] = gpuQuantity
		limits["nvidia.com/gpu"] = gpuQuantity

		// Request EFA interfaces (1 per GPU for optimal performance)
		efaQuantity := resource.MustParse("1")
		requests["vpc.amazonaws.com/efa"] = efaQuantity
		limits["vpc.amazonaws.com/efa"] = efaQuantity
	}

	// CPUs
	if spec.CPUsPerTask > 0 {
		cpuQuantity := resource.MustParse(fmt.Sprintf("%d", spec.CPUsPerTask))
		requests["cpu"] = cpuQuantity
	} else {
		// Default: 16 CPUs
		requests["cpu"] = resource.MustParse("16")
	}

	// Memory
	if spec.Memory != "" {
		memQuantity, err := resource.ParseQuantity(spec.Memory)
		if err == nil {
			requests["memory"] = memQuantity
			limits["memory"] = memQuantity
		}
	} else {
		// Default: 128Gi
		requests["memory"] = resource.MustParse("128Gi")
	}

	return corev1.ResourceRequirements{
		Requests: requests,
		Limits:   limits,
	}
}

// buildVolumeMounts creates volume mounts for the container
func buildVolumeMounts(spec *slurm.JobSpec) []corev1.VolumeMount {
	mounts := []corev1.VolumeMount{
		{
			Name:      "shared-scratch",
			MountPath: "/scratch",
		},
		{
			Name:      "dshm",
			MountPath: "/dev/shm",
		},
	}

	// Add working directory mount if specified
	if spec.WorkDir != "" && spec.WorkDir != "/scratch" {
		// Map working directory to shared storage
		mounts = append(mounts, corev1.VolumeMount{
			Name:      "shared-scratch",
			MountPath: spec.WorkDir,
			SubPath:   "workdirs/" + spec.Name,
		})
	}

	return mounts
}

// buildVolumes creates volumes for the pod
func buildVolumes(spec *slurm.JobSpec) []corev1.Volume {
	fc := GetFrameworkConfig()

	// Parse shared memory size
	shmSize, err := resource.ParseQuantity(fc.SharedMemorySize)
	if err != nil {
		// Fall back to default if parsing fails
		shmSize = resource.MustParse("64Gi")
	}

	volumes := []corev1.Volume{
		{
			Name: "shared-scratch",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: fc.FSxLustrePVCName,
				},
			},
		},
		{
			Name: "dshm",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium:    corev1.StorageMediumMemory,
					SizeLimit: resource.NewQuantity(int64(shmSize.Value()), resource.BinarySI),
				},
			},
		},
	}

	return volumes
}

// Note: buildNodeSelector, buildTolerations, and Int32Ptr are now in helpers.go
