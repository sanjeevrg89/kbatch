package translate

import (
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// DaskCluster represents a Dask cluster Custom Resource
// Based on dask-kubernetes operator
type DaskCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              DaskClusterSpec   `json:"spec"`
	Status            DaskClusterStatus `json:"status,omitempty"`
}

type DaskClusterSpec struct {
	Worker    DaskWorkerSpec    `json:"worker"`
	Scheduler DaskSchedulerSpec `json:"scheduler"`
	Job       *DaskJobSpec      `json:"job,omitempty"`
}

type DaskSchedulerSpec struct {
	Replicas int32                `json:"replicas"`
	Spec     corev1.PodTemplateSpec `json:"spec"`
}

type DaskWorkerSpec struct {
	Replicas int32                `json:"replicas"`
	Spec     corev1.PodTemplateSpec `json:"spec"`
}

type DaskJobSpec struct {
	Spec corev1.PodTemplateSpec `json:"spec"`
}

type DaskClusterStatus struct {
	Phase string `json:"phase,omitempty"`
}

// DeepCopyObject implements runtime.Object interface
func (in *DaskCluster) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(DaskCluster)
	*out = *in
	return out
}

// SlurmToDaskJob converts a Slurm JobSpec to a Dask DaskCluster with job
func SlurmToDaskJob(spec *slurm.JobSpec) (runtime.Object, error) {
	schedulerReplicas := int32(1)
	workerReplicas := int32(spec.Nodes - 1)
	if workerReplicas < 1 {
		workerReplicas = 1
	}

	resources := buildDaskResources(spec)
	envVars := buildDaskEnvironment(spec)

	cluster := &DaskCluster{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "kubernetes.dask.org/v1",
			Kind:       "DaskCluster",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"quantum.io/cost-center":    spec.Account,
				"quantum.io/user":           getCurrentUser(),
				"quantum.io/workload-type":  "dask",
			},
			Annotations: map[string]string{
				"quantum.io/submission-time": getCurrentTime(),
				"quantum.io/original-script": spec.Script,
			},
		},
		Spec: DaskClusterSpec{
			Scheduler: DaskSchedulerSpec{
				Replicas: schedulerReplicas,
				Spec: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:  "dask-scheduler",
								Image: getDaskImage(spec),
								Args:  []string{"dask-scheduler"},
								Ports: []corev1.ContainerPort{
									{
										Name:          "tcp-comm",
										ContainerPort: 8786,
										Protocol:      corev1.ProtocolTCP,
									},
									{
										Name:          "http-dashboard",
										ContainerPort: 8787,
										Protocol:      corev1.ProtocolTCP,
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
						Volumes:      buildDaskVolumes(),
						NodeSelector: buildNodeSelector(spec),
					},
				},
			},
			Worker: DaskWorkerSpec{
				Replicas: workerReplicas,
				Spec: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:  "dask-worker",
								Image: getDaskImage(spec),
								Args: []string{
									"dask-worker",
									"--nthreads", fmt.Sprintf("%d", spec.CPUsPerTask),
									"--memory-limit", spec.Memory,
									"--death-timeout", "60",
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
						Volumes:      buildDaskVolumes(),
						NodeSelector: buildNodeSelector(spec),
					},
				},
			},
			Job: &DaskJobSpec{
				Spec: corev1.PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:    "dask-job",
								Image:   getDaskImage(spec),
								Command: []string{"/bin/bash", "-c"},
								Args:    []string{spec.Script},
								Resources: corev1.ResourceRequirements{
									Requests: resources,
									Limits:   resources,
								},
								Env: append(envVars, corev1.EnvVar{
									Name:  "DASK_SCHEDULER_ADDRESS",
									Value: fmt.Sprintf("%s-scheduler:8786", spec.Name),
								}),
								VolumeMounts: []corev1.VolumeMount{
									{
										Name:      "shared-scratch",
										MountPath: "/scratch",
									},
								},
							},
						},
						Volumes:       buildDaskVolumes(),
						NodeSelector:  buildNodeSelector(spec),
						RestartPolicy: corev1.RestartPolicyNever,
					},
				},
			},
		},
	}

	return cluster, nil
}

func buildDaskResources(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d", spec.CPUsPerTask)),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	// Dask can use GPUs via RAPIDS
	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
	}

	return resources
}

func buildDaskEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// Dask configuration
		{Name: "DASK_DISTRIBUTED__WORKER__DAEMON", Value: "False"},
		{Name: "DASK_DISTRIBUTED__SCHEDULER__ALLOWED_FAILURES", Value: "3"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	// GPU configuration for RAPIDS
	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, []corev1.EnvVar{
			{Name: "CUDA_VISIBLE_DEVICES", Value: "0"},
			{Name: "DASK_DISTRIBUTED__WORKER__RESOURCES__GPU", Value: fmt.Sprintf("%d", spec.GPUsPerNode)},
		}...)
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildDaskVolumes() []corev1.Volume {
	return []corev1.Volume{
		{
			Name: "shared-scratch",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: "fsx-lustre-claim",
				},
			},
		},
	}
}

func getDaskImage(spec *slurm.JobSpec) string {
	// Use RAPIDS image if GPUs are present
	if spec.GPUsPerNode > 0 {
		return "rapidsai/rapidsai:23.10-cuda12.0-runtime-ubuntu22.04-py3.10"
	}
	return "daskdev/dask:2024.1.0"
}
