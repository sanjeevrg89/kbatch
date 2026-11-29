package translate

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	pytorchv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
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

	job := &pytorchv1.PyTorchJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "PyTorchJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: DefaultFrameworkConfig().Namespace,
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/workload-type":   "pytorch",
			},
			Annotations: map[string]string{
				"kbatch.io/original-script": spec.Script,
				"kbatch.io/submission-time": time.Now().Format(time.RFC3339),
				"kbatch.io/source-file":     spec.SourceFile,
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
		job.Labels["kbatch.io/cost-center"] = spec.Account
	}
	if user := os.Getenv("USER"); user != "" {
		job.Labels["kbatch.io/user"] = user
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
	// Determine container image (FrameworkConfig.Image -> spec.Image -> framework default)
	image := getContainerImage(spec, "pytorch", spec.GPUsPerNode > 0)

	// Build environment variables
	envVars := buildEnvironmentVariables(spec)

	// Build resource requirements
	resources := buildResourceRequirements(spec)

	// Build volume mounts
	volumeMounts := buildVolumeMounts(spec)

	// Build volumes
	volumes := buildVolumes(spec)

	// Node selector for instance type / cloud profile
	nodeSelector := buildNodeSelector(spec)

	// Tolerations for GPU nodes (only when GPUs requested)
	var tolerations []corev1.Toleration
	if spec.GPUsPerNode > 0 {
		tolerations = buildTolerations()
	}

	containerScript := sanitizeScriptForContainer(spec.Script)

	template := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"kbatch.io/workload-type": "pytorch",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:         "pytorch",
					Image:        image,
					Command:      []string{"/bin/bash", "-c"},
					Args:         []string{containerScript},
					Resources:    resources,
					Env:          envVars,
					VolumeMounts: volumeMounts,
				},
			},
			Volumes:       volumes,
			NodeSelector:  nodeSelector,
			Tolerations:   tolerations,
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
	profile := strings.ToLower(DefaultFrameworkConfig().CloudProfile)

	envVars := []corev1.EnvVar{
		// Standard NCCL / PyTorch distributed configuration
		{Name: "NCCL_DEBUG", Value: "INFO"},
		{Name: "TORCH_DISTRIBUTED_DEBUG", Value: "INFO"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},
		{Name: "CUDA_DEVICE_ORDER", Value: "PCI_BUS_ID"},
	}

	// Cloud-specific RDMA / high-speed fabric tuning
	switch profile {
	case "aws":
		envVars = append(envVars,
			corev1.EnvVar{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			corev1.EnvVar{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			corev1.EnvVar{Name: "NCCL_ALGO", Value: "Ring"},
			corev1.EnvVar{Name: "NCCL_PROTO", Value: "Simple"},
			corev1.EnvVar{Name: "FI_PROVIDER", Value: "efa"},
			corev1.EnvVar{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
			corev1.EnvVar{Name: "FI_EFA_FORK_SAFE", Value: "1"},
		)
	case "gcp":
		envVars = append(envVars,
			corev1.EnvVar{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			corev1.EnvVar{Name: "NCCL_CROSS_NIC", Value: "0"},
		)
	}

	// Add user-defined environment variables in deterministic sorted order
	if len(spec.Env) > 0 {
		keys := make([]string, 0, len(spec.Env))
		for k := range spec.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			envVars = append(envVars, corev1.EnvVar{Name: k, Value: spec.Env[k]})
		}
	}

	// Add Slurm-compatible environment variables
	// (for scripts that reference $SLURM_* variables)
	envVars = append(envVars,
		corev1.EnvVar{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		corev1.EnvVar{Name: "SLURM_JOB_ID", Value: spec.Name},
		corev1.EnvVar{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	)
	if spec.TasksPerNode > 0 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "SLURM_NTASKS_PER_NODE",
			Value: fmt.Sprintf("%d", spec.TasksPerNode),
		})
	}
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
	profile := strings.ToLower(DefaultFrameworkConfig().CloudProfile)

	// GPUs
	if spec.GPUsPerNode > 0 {
		gpuQuantity := resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
		requests["nvidia.com/gpu"] = gpuQuantity
		limits["nvidia.com/gpu"] = gpuQuantity

		// Request AWS EFA interfaces only when targeting AWS cloud profile
		if profile == "aws" {
			efaQuantity := resource.MustParse("1")
			requests["vpc.amazonaws.com/efa"] = efaQuantity
			limits["vpc.amazonaws.com/efa"] = efaQuantity
		}
	}

	// CPUs: respect TasksPerNode * CPUsPerTask when both are set
	effectiveCPUs := spec.CPUsPerTask
	if spec.TasksPerNode > 1 {
		if effectiveCPUs <= 1 {
			effectiveCPUs = spec.TasksPerNode
		} else {
			effectiveCPUs = spec.TasksPerNode * effectiveCPUs
		}
	}
	if effectiveCPUs > 0 {
		requests["cpu"] = resource.MustParse(fmt.Sprintf("%d", effectiveCPUs))
	} else {
		requests["cpu"] = resource.MustParse("4")
	}

	// Memory
	if spec.Memory != "" {
		memQuantity, err := resource.ParseQuantity(spec.Memory)
		if err == nil {
			requests["memory"] = memQuantity
			limits["memory"] = memQuantity
		} else {
			q := parseMemory(spec.Memory)
			requests["memory"] = q
			limits["memory"] = q
		}
	} else {
		requests["memory"] = resource.MustParse("16Gi")
	}

	return corev1.ResourceRequirements{
		Requests: requests,
		Limits:   limits,
	}
}

// resolveStoragePVC returns the PVC claim name to mount, or "" if none is configured.
func resolveStoragePVC() string {
	cfg := DefaultFrameworkConfig()
	if cfg.StoragePVC != "" {
		return cfg.StoragePVC
	}
	if strings.EqualFold(cfg.CloudProfile, "aws") {
		return FSxLustrePVCName
	}
	return ""
}

// buildVolumeMounts creates volume mounts for the container.
// Mounts /dev/shm only for GPU workloads (NCCL/PyTorch DataLoader shared memory)
// and mounts /scratch only when a PVC is configured (--pvc or --cloud aws).
func buildVolumeMounts(spec *slurm.JobSpec) []corev1.VolumeMount {
	var mounts []corev1.VolumeMount

	if pvc := resolveStoragePVC(); pvc != "" {
		mounts = append(mounts, corev1.VolumeMount{
			Name:      "shared-scratch",
			MountPath: "/scratch",
		})

		if spec.WorkDir != "" && spec.WorkDir != "/scratch" {
			mounts = append(mounts, corev1.VolumeMount{
				Name:      "shared-scratch",
				MountPath: spec.WorkDir,
				SubPath:   "workdirs/" + spec.Name,
			})
		}
	}

	if spec.GPUsPerNode > 0 {
		mounts = append(mounts, corev1.VolumeMount{
			Name:      "dshm",
			MountPath: "/dev/shm",
		})
	}

	return mounts
}

// buildVolumes creates volumes for the pod.
func buildVolumes(spec *slurm.JobSpec) []corev1.Volume {
	var volumes []corev1.Volume

	if pvc := resolveStoragePVC(); pvc != "" {
		volumes = append(volumes, corev1.Volume{
			Name: "shared-scratch",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvc,
				},
			},
		})
	}

	if spec.GPUsPerNode > 0 {
		shmSize := resource.MustParse(DefaultFrameworkConfig().SharedMemorySize)
		volumes = append(volumes, corev1.Volume{
			Name: "dshm",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium:    corev1.StorageMediumMemory,
					SizeLimit: &shmSize,
				},
			},
		})
	}

	return volumes
}

// Note: buildNodeSelector, buildTolerations, and Int32Ptr are now in helpers.go
