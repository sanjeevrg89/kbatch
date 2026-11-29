package translate

import (
	"fmt"
	"strings"

	tfjobv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// SlurmToTensorFlowJob converts a Slurm JobSpec to a Kubeflow TFJob
func SlurmToTensorFlowJob(spec *slurm.JobSpec) (runtime.Object, error) {
	// Calculate chief, worker, and PS replicas
	chiefReplicas := int32(1)
	workerReplicas := int32(0)
	psReplicas := int32(0)

	if spec.Nodes > 1 {
		// For multi-node: 1 chief, N-1 workers, optionally parameter servers
		workerReplicas = int32(spec.Nodes - 1)
		// If we have many nodes, use parameter servers (rule of thumb: 1 PS per 4 workers)
		if spec.Nodes > 8 {
			psReplicas = int32((spec.Nodes - 1) / 4)
			if psReplicas > 0 {
				workerReplicas = int32(spec.Nodes - 1 - int(psReplicas))
			}
		}
	}

	resources := buildKubeflowResources(spec)
	envVars := buildTensorFlowEnvironment(spec)

	job := &tfjobv1.TFJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "TFJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "tensorflow",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: tfjobv1.TFJobSpec{
			TFReplicaSpecs: map[tfjobv1.ReplicaType]*tfjobv1.ReplicaSpec{
				"Chief": {
					Replicas: &chiefReplicas,
					Template: createKubeflowPodTemplate(spec, envVars, resources, "tensorflow"),
				},
			},
		},
	}

	// Add workers if multi-node
	if workerReplicas > 0 {
		job.Spec.TFReplicaSpecs["Worker"] = &tfjobv1.ReplicaSpec{
			Replicas: &workerReplicas,
			Template: createKubeflowPodTemplate(spec, envVars, resources, "tensorflow"),
		}
	}

	// Add parameter servers if needed
	if psReplicas > 0 {
		job.Spec.TFReplicaSpecs["PS"] = &tfjobv1.ReplicaSpec{
			Replicas: &psReplicas,
			Template: createKubeflowPodTemplate(spec, envVars, resources, "tensorflow"),
		}
	}

	return job, nil
}

// SlurmToJAXJob converts a Slurm JobSpec to a Kubeflow JAXJob
func SlurmToJAXJob(spec *slurm.JobSpec) (runtime.Object, error) {
	// JAX uses a simpler model: 1 master, N-1 workers
	masterReplicas := int32(1)
	workerReplicas := int32(0)

	if spec.Nodes > 1 {
		workerReplicas = int32(spec.Nodes - 1)
	}

	resources := buildKubeflowResources(spec)
	envVars := buildJAXEnvironment(spec)

	job := &tfjobv1.JAXJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "JAXJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "jax",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: tfjobv1.JAXJobSpec{
			JAXReplicaSpecs: map[tfjobv1.ReplicaType]*tfjobv1.ReplicaSpec{
				"Master": {
					Replicas: &masterReplicas,
					Template: createKubeflowPodTemplate(spec, envVars, resources, "jax"),
				},
			},
		},
	}

	// Add workers if multi-node
	if workerReplicas > 0 {
		job.Spec.JAXReplicaSpecs["Worker"] = &tfjobv1.ReplicaSpec{
			Replicas: &workerReplicas,
			Template: createKubeflowPodTemplate(spec, envVars, resources, "jax"),
		}
	}

	return job, nil
}

// SlurmToXGBoostJob converts a Slurm JobSpec to a Kubeflow XGBoostJob
func SlurmToXGBoostJob(spec *slurm.JobSpec) (runtime.Object, error) {
	masterReplicas := int32(1)
	workerReplicas := int32(0)

	if spec.Nodes > 1 {
		workerReplicas = int32(spec.Nodes - 1)
	}

	resources := buildKubeflowResources(spec)
	envVars := buildXGBoostEnvironment(spec)

	job := &tfjobv1.XGBoostJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "XGBoostJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "xgboost",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: tfjobv1.XGBoostJobSpec{
			XGBReplicaSpecs: map[tfjobv1.ReplicaType]*tfjobv1.ReplicaSpec{
				"Master": {
					Replicas: &masterReplicas,
					Template: createKubeflowPodTemplate(spec, envVars, resources, "xgboost"),
				},
			},
		},
	}

	if workerReplicas > 0 {
		job.Spec.XGBReplicaSpecs["Worker"] = &tfjobv1.ReplicaSpec{
			Replicas: &workerReplicas,
			Template: createKubeflowPodTemplate(spec, envVars, resources, "xgboost"),
		}
	}

	return job, nil
}

// SlurmToMPIJob converts a Slurm JobSpec to an MPI Operator MPIJob
func SlurmToMPIJob(spec *slurm.JobSpec) (runtime.Object, error) {
	// MPI uses launcher + worker pattern
	launcherReplicas := int32(1)
	workerReplicas := int32(spec.Nodes)

	resources := buildKubeflowResources(spec)
	envVars := buildMPIEnvironment(spec)

	job := &tfjobv1.MPIJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubeflow.org/v1",
			Kind:       "MPIJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "mpi",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: tfjobv1.MPIJobSpec{
			SlotsPerWorker: func() *int32 { v := int32(spec.GPUsPerNode); return &v }(),
			MPIReplicaSpecs: map[tfjobv1.ReplicaType]*tfjobv1.ReplicaSpec{
				"Launcher": {
					Replicas: &launcherReplicas,
					Template: createKubeflowPodTemplate(spec, envVars, resources, "mpi"),
				},
				"Worker": {
					Replicas: &workerReplicas,
					Template: createKubeflowPodTemplate(spec, envVars, resources, "mpi"),
				},
			},
		},
	}

	return job, nil
}

func buildKubeflowResources(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d", spec.CPUsPerTask)),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
		if strings.EqualFold(DefaultFrameworkConfig().CloudProfile, "aws") {
			resources["vpc.amazonaws.com/efa"] = resource.MustParse("1")
		}
	}

	return resources
}

func buildTensorFlowEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// TensorFlow distributed configuration
		{Name: "TF_CONFIG", Value: "auto"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			// NCCL configuration
			{Name: "NCCL_DEBUG", Value: "INFO"},
			{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			{Name: "FI_PROVIDER", Value: "efa"},
			{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
			// TensorFlow GPU options
			{Name: "TF_GPU_ALLOCATOR", Value: "cuda_malloc_async"},
		}...)
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildJAXEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// JAX configuration
		{Name: "JAX_PLATFORMS", Value: "gpu,cpu"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			// NCCL for JAX
			{Name: "NCCL_DEBUG", Value: "INFO"},
			{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			{Name: "FI_PROVIDER", Value: "efa"},
			{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
			// JAX GPU options
			{Name: "XLA_PYTHON_CLIENT_PREALLOCATE", Value: "false"},
			{Name: "XLA_PYTHON_CLIENT_ALLOCATOR", Value: "platform"},
		}...)
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildXGBoostEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{Name: "PYTHONUNBUFFERED", Value: "1"},
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildMPIEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// MPI configuration
		{Name: "OMPI_ALLOW_RUN_AS_ROOT", Value: "1"},
		{Name: "OMPI_ALLOW_RUN_AS_ROOT_CONFIRM", Value: "1"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
		{Name: "SLURM_NTASKS", Value: fmt.Sprintf("%d", spec.Nodes*spec.TasksPerNode)},
	}

	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			{Name: "NCCL_DEBUG", Value: "INFO"},
			{Name: "NCCL_SOCKET_IFNAME", Value: "eth0"},
			{Name: "NCCL_IB_HCA", Value: "efa0,efa1,efa2,efa3"},
			{Name: "FI_PROVIDER", Value: "efa"},
			{Name: "FI_EFA_USE_DEVICE_RDMA", Value: "1"},
		}...)
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func createKubeflowPodTemplate(spec *slurm.JobSpec, envVars []corev1.EnvVar, resources corev1.ResourceList, framework string) corev1.PodTemplateSpec {
	// Use user-specified image if provided, otherwise framework default
	image := getContainerImage(spec, framework, spec.GPUsPerNode > 0)

	// Inject module load env vars if any were detected in script
	if len(spec.ModuleLoads) > 0 {
		envVars = append(envVars, getModuleEnvVars(spec.ModuleLoads)...)
	}

	// Graceful preemption: give pods 120s to checkpoint before SIGKILL
	gracePeriod := int64(120)

	podSpec := corev1.PodSpec{
		Containers: []corev1.Container{
			{
				Name:    framework + "-container",
				Image:   image,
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
					{
						Name:      "checkpoint",
						MountPath: "/checkpoints",
					},
				},
			},
		},
		Volumes: []corev1.Volume{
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
						SizeLimit: resource.NewQuantity(64*1024*1024*1024, resource.BinarySI),
					},
				},
			},
			{
				Name: "checkpoint",
				VolumeSource: corev1.VolumeSource{
					EmptyDir: &corev1.EmptyDirVolumeSource{},
				},
			},
		},
		NodeSelector:                  buildNodeSelector(spec),
		RestartPolicy:                 corev1.RestartPolicyNever,
		TerminationGracePeriodSeconds: &gracePeriod,
	}

	// MPI jobs need hostIPC for shared memory communication between ranks
	if framework == "mpi" {
		podSpec.HostIPC = true
	}

	tmpl := corev1.PodTemplateSpec{Spec: podSpec}

	// Annotate GPU pods for DCGM exporter sidecar (Prometheus scraping)
	if spec.GPUsPerNode > 0 {
		tmpl.ObjectMeta.Annotations = map[string]string{
			"kbatch.io/dcgm-exporter":     "true",
			"kbatch.io/dcgm-metrics-port": "9400",
			"prometheus.io/scrape":        "true",
			"prometheus.io/port":          "9400",
			"prometheus.io/path":          "/metrics",
		}
	}

	return tmpl
}

func getFrameworkImage(framework string, gpu bool) string {
	// Default images - TODO: make configurable
	images := map[string]map[bool]string{
		"tensorflow": {
			true:  "tensorflow/tensorflow:2.15.0-gpu",
			false: "tensorflow/tensorflow:2.15.0",
		},
		"jax": {
			true:  "ghcr.io/google/jax:latest-gpu",
			false: "ghcr.io/google/jax:latest",
		},
		"xgboost": {
			true:  "dmlc/xgboost:latest-gpu",
			false: "dmlc/xgboost:latest",
		},
		"mpi": {
			true:  "mpioperator/mpi-pi:latest-gpu",
			false: "mpioperator/mpi-pi:latest",
		},
	}

	if fwImages, ok := images[framework]; ok {
		return fwImages[gpu]
	}

	// Fallback
	if gpu {
		return "nvidia/cuda:12.2.0-runtime-ubuntu22.04"
	}
	return "ubuntu:22.04"
}
