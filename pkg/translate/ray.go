package translate

import (
	"fmt"
	"strings"

	rayv1 "github.com/ray-project/kuberay/ray-operator/apis/ray/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// SlurmToRayJob converts a Slurm JobSpec to a KubeRay RayJob
func SlurmToRayJob(spec *slurm.JobSpec, workloadType slurm.WorkloadType) (runtime.Object, error) {
	// Calculate Ray cluster size
	workerGroupReplicas := int32(0)
	if spec.Nodes > 1 {
		workerGroupReplicas = int32(spec.Nodes - 1)
	}

	// Build resource requirements
	resources := buildRayResources(spec)

	// Environment variables for Ray
	envVars := buildRayEnvironment(spec, workloadType)

	job := &rayv1.RayJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "ray.io/v1",
			Kind:       "RayJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "ray",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: rayv1.RayJobSpec{
			RayClusterSpec: &rayv1.RayClusterSpec{
				HeadGroupSpec: rayv1.HeadGroupSpec{
					RayStartParams: map[string]string{
						"dashboard-host":    "0.0.0.0",
						"num-cpus":          "0", // Head node doesn't schedule tasks
						"block":             "true",
						"include-dashboard": "true",
					},
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:    "ray-head",
									Image:   getRayImage(spec),
									Command: []string{"/bin/bash", "-c"},
									Args:    []string{spec.Script},
									Resources: corev1.ResourceRequirements{
										Requests: resources,
										Limits:   resources,
									},
									Env: envVars,
									VolumeMounts: []corev1.VolumeMount{
										{
											Name:      "shared-scratch",
											MountPath: "/scratch",
										},
										{
											Name:      "dshm",
											MountPath: "/dev/shm",
										},
									},
								},
							},
							Volumes:      buildRayVolumes(),
							NodeSelector: buildNodeSelector(spec),
						},
					},
				},
				WorkerGroupSpecs: []rayv1.WorkerGroupSpec{
					{
						Replicas:    &workerGroupReplicas,
						MinReplicas: &workerGroupReplicas,
						MaxReplicas: &workerGroupReplicas,
						GroupName:   "worker-group",
						RayStartParams: map[string]string{
							"block": "true",
						},
						Template: corev1.PodTemplateSpec{
							Spec: corev1.PodSpec{
								Containers: []corev1.Container{
									{
										Name:  "ray-worker",
										Image: getRayImage(spec),
										Resources: corev1.ResourceRequirements{
											Requests: resources,
											Limits:   resources,
										},
										Env: envVars,
										VolumeMounts: []corev1.VolumeMount{
											{
												Name:      "shared-scratch",
												MountPath: "/scratch",
											},
											{
												Name:      "dshm",
												MountPath: "/dev/shm",
											},
										},
									},
								},
								Volumes:      buildRayVolumes(),
								NodeSelector: buildNodeSelector(spec),
							},
						},
					},
				},
			},
			Entrypoint:               spec.Script,
			ShutdownAfterJobFinishes: true,
			TTLSecondsAfterFinished:  86400, // 24 hours
		},
	}

	return job, nil
}

// SlurmToRayService converts a Slurm JobSpec to a KubeRay RayService (for Ray Serve)
func SlurmToRayService(spec *slurm.JobSpec) (runtime.Object, error) {
	// For Ray Serve, we typically want a long-running service
	workerGroupReplicas := int32(spec.Nodes - 1)
	if workerGroupReplicas < 1 {
		workerGroupReplicas = 1
	}

	resources := buildRayResources(spec)
	envVars := buildRayEnvironment(spec, slurm.WorkloadTypeRayServe)

	service := &rayv1.RayService{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "ray.io/v1",
			Kind:       "RayService",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "rayserve",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: rayv1.RayServiceSpec{
			// Note: ServeDeploymentGraphSpec was removed in KubeRay v1.x
			// Serve configuration is now in the application code
			RayClusterSpec: rayv1.RayClusterSpec{
				HeadGroupSpec: rayv1.HeadGroupSpec{
					RayStartParams: map[string]string{
						"dashboard-host":    "0.0.0.0",
						"num-cpus":          "0",
						"block":             "true",
						"include-dashboard": "true",
					},
					Template: corev1.PodTemplateSpec{
						Spec: corev1.PodSpec{
							Containers: []corev1.Container{
								{
									Name:  "ray-head",
									Image: getRayImage(spec),
									Ports: []corev1.ContainerPort{
										{
											Name:          "client",
											ContainerPort: 10001,
										},
										{
											Name:          "dashboard",
											ContainerPort: 8265,
										},
										{
											Name:          "serve",
											ContainerPort: 8000,
										},
									},
									Resources: corev1.ResourceRequirements{
										Requests: resources,
										Limits:   resources,
									},
									Env: envVars,
									VolumeMounts: []corev1.VolumeMount{
										{
											Name:      "shared-scratch",
											MountPath: "/scratch",
										},
									},
								},
							},
							Volumes:      buildRayVolumes(),
							NodeSelector: buildNodeSelector(spec),
						},
					},
				},
				WorkerGroupSpecs: []rayv1.WorkerGroupSpec{
					{
						Replicas:    &workerGroupReplicas,
						MinReplicas: &workerGroupReplicas,
						MaxReplicas: &workerGroupReplicas,
						GroupName:   "serve-worker-group",
						RayStartParams: map[string]string{
							"block": "true",
						},
						Template: corev1.PodTemplateSpec{
							Spec: corev1.PodSpec{
								Containers: []corev1.Container{
									{
										Name:  "ray-worker",
										Image: getRayImage(spec),
										Resources: corev1.ResourceRequirements{
											Requests: resources,
											Limits:   resources,
										},
										Env: envVars,
										VolumeMounts: []corev1.VolumeMount{
											{
												Name:      "shared-scratch",
												MountPath: "/scratch",
											},
										},
									},
								},
								Volumes:      buildRayVolumes(),
								NodeSelector: buildNodeSelector(spec),
							},
						},
					},
				},
			},
		},
	}

	return service, nil
}

func buildRayResources(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d", spec.CPUsPerTask)),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	// Add GPU resources
	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
		// Add EFA only when targeting AWS cloud profile
		if strings.EqualFold(DefaultFrameworkConfig().CloudProfile, "aws") {
			resources["vpc.amazonaws.com/efa"] = resource.MustParse("1")
		}
	}

	return resources
}

func buildRayEnvironment(spec *slurm.JobSpec, workloadType slurm.WorkloadType) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// Ray configuration
		{Name: "RAY_ADDRESS", Value: "auto"},
		{Name: "RAY_USAGE_STATS_ENABLED", Value: "0"},
		{Name: "RAY_USAGE_STATS_REPORT_URL", Value: ""},

		// Python unbuffered output
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
		{Name: "SLURM_NTASKS", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	// Ray Train specific configuration
	if workloadType == slurm.WorkloadTypeRayTrain && spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			// NCCL configuration for distributed training
			{Name: "NCCL_DEBUG", Value: "INFO"},
			{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			{Name: "FI_PROVIDER", Value: "efa"},
			{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},

			// PyTorch distributed (Ray Train often uses PyTorch backend)
			{Name: "TORCH_DISTRIBUTED_DEBUG", Value: "INFO"},
			{Name: "TORCH_NCCL_ASYNC_ERROR_HANDLING", Value: "1"},
		}...)
	}

	// Add custom environment variables from spec
	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildRayVolumes() []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "shared-scratch",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: "fsx-lustre-claim",
				},
			},
		},
		{
			Name: "dshm",
			VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{
					Medium:    corev1.StorageMediumMemory,
					SizeLimit: resource.NewQuantity(64*1024*1024*1024, resource.BinarySI), // 64Gi
				},
			},
		},
	}
}

func getRayImage(spec *slurm.JobSpec) string {
	// Default to Ray 2.9.0 with GPU support
	// TODO: Make this configurable via environment or spec
	if spec.GPUsPerNode > 0 {
		return "rayproject/ray:2.9.0-gpu"
	}
	return "rayproject/ray:2.9.0"
}
