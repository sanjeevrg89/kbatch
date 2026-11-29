package translate

import (
	"fmt"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// InferenceService represents a KServe InferenceService CR
type InferenceService struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              InferenceServiceSpec   `json:"spec"`
	Status            InferenceServiceStatus `json:"status,omitempty"`
}

type InferenceServiceSpec struct {
	Predictor PredictorSpec `json:"predictor"`
}

type PredictorSpec struct {
	MinReplicas          *int32             `json:"minReplicas,omitempty"`
	MaxReplicas          int32              `json:"maxReplicas,omitempty"`
	ContainerConcurrency *int64             `json:"containerConcurrency,omitempty"`
	Containers           []corev1.Container `json:"containers,omitempty"`
	NodeSelector         map[string]string  `json:"nodeSelector,omitempty"`
}

type InferenceServiceStatus struct {
	Phase string `json:"phase,omitempty"`
}

// DeepCopyObject implements runtime.Object interface
func (in *InferenceService) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(InferenceService)
	*out = *in
	return out
}

// SlurmToInferenceService converts a Slurm JobSpec to a KServe InferenceService
func SlurmToInferenceService(spec *slurm.JobSpec) (runtime.Object, error) {
	minReplicas := int32(1)
	maxReplicas := int32(spec.Nodes)
	if maxReplicas < 1 {
		maxReplicas = 1
	}

	resources := buildInferenceResources(spec)
	envVars := buildInferenceEnvironment(spec)

	svc := &InferenceService{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "serving.kserve.io/v1beta1",
			Kind:       "InferenceService",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "kserve",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: InferenceServiceSpec{
			Predictor: PredictorSpec{
				MinReplicas: &minReplicas,
				MaxReplicas: maxReplicas,
				Containers: []corev1.Container{
					{
						Name:  "kserve-container",
						Image: "python:3.10-slim", // User should override
						Resources: corev1.ResourceRequirements{
							Requests: resources,
							Limits:   resources,
						},
						Env: envVars,
					},
				},
				NodeSelector: buildNodeSelector(spec),
			},
		},
	}

	return svc, nil
}

// SlurmToVLLMDeployment converts a Slurm JobSpec to a vLLM Deployment
func SlurmToVLLMDeployment(spec *slurm.JobSpec) (runtime.Object, error) {
	replicas := int32(spec.Nodes)
	if replicas < 1 {
		replicas = 1
	}

	resources := buildInferenceResources(spec)
	envVars := buildVLLMEnvironment(spec)

	deployment := &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: "default",
			Labels: map[string]string{
				"app":                       spec.Name,
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "vllm",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"app": spec.Name,
				},
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{
						"app": spec.Name,
					},
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "vllm-server",
							Image: "vllm/vllm-openai:latest",
							Ports: []corev1.ContainerPort{
								{
									Name:          "http",
									ContainerPort: 8000,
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
								{
									Name:      "dshm",
									MountPath: "/dev/shm",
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
					},
					NodeSelector: buildNodeSelector(spec),
				},
			},
		},
	}

	return deployment, nil
}

// SlurmToBatchJob converts a Slurm JobSpec to a Kubernetes Batch Job.
// When spec.ArraySpec is present (e.g., "1-100%10"), it compiles natively into
// a Kubernetes Indexed Job with completions, parallelism throttle, and
// SLURM_ARRAY_TASK_ID wired to JOB_COMPLETION_INDEX.
func SlurmToBatchJob(spec *slurm.JobSpec) (runtime.Object, error) {
	parallelism := int32(spec.Nodes)
	if parallelism < 1 {
		parallelism = 1
	}
	completions := parallelism
	var completionMode *batchv1.CompletionMode

	resources := buildBatchResources(spec)
	envVars := buildBatchEnvironment(spec)

	if spec.ArraySpec != "" {
		if parsed, err := ir.ParseArraySpec(spec.ArraySpec); err == nil {
			total := parsed.Count()
			if total > 0 {
				completions = int32(total)
				if parsed.Throttle > 0 {
					parallelism = int32(parsed.Throttle)
				} else if completions > 10 {
					parallelism = 10
				} else {
					parallelism = completions
				}
				indexed := batchv1.IndexedCompletion
				completionMode = &indexed
				envVars = append(envVars,
					corev1.EnvVar{Name: "KBATCH_ARRAY_SPEC", Value: spec.ArraySpec},
					corev1.EnvVar{Name: "SLURM_ARRAY_TASK_COUNT", Value: fmt.Sprintf("%d", total)},
				)
			}
		}
	}

	image := getContainerImage(spec, "batch", spec.GPUsPerNode > 0)
	if image == "" {
		image = "ubuntu:22.04"
	}

	var volumeMounts []corev1.VolumeMount
	var volumes []corev1.Volume
	if pvc := resolveStoragePVC(); pvc != "" {
		volumeMounts = append(volumeMounts, corev1.VolumeMount{
			Name:      "shared-scratch",
			MountPath: "/scratch",
		})
		volumes = append(volumes, corev1.Volume{
			Name: "shared-scratch",
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: pvc,
				},
			},
		})
	}

	var tolerations []corev1.Toleration
	if spec.GPUsPerNode > 0 {
		tolerations = buildTolerations()
	}

	job := &batchv1.Job{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "batch/v1",
			Kind:       "Job",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      sanitizeK8sName(spec.Name),
			Namespace: DefaultFrameworkConfig().Namespace,
			Labels: map[string]string{
				"kueue.x-k8s.io/queue-name": spec.Partition,
				"kbatch.io/cost-center":     spec.Account,
				"kbatch.io/user":            getCurrentUser(),
				"kbatch.io/workload-type":   "batch",
			},
			Annotations: map[string]string{
				"kbatch.io/submission-time": getCurrentTime(),
				"kbatch.io/original-script": spec.Script,
			},
		},
		Spec: batchv1.JobSpec{
			Parallelism:    &parallelism,
			Completions:    &completions,
			CompletionMode: completionMode,
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:    "batch-job",
							Image:   image,
							Command: []string{"/bin/bash", "-c"},
							Args:    []string{sanitizeScriptForContainer(spec.Script)},
							Resources: corev1.ResourceRequirements{
								Requests: resources,
								Limits:   resources,
							},
							Env:          envVars,
							VolumeMounts: volumeMounts,
						},
					},
					Volumes:       volumes,
					NodeSelector:  buildNodeSelector(spec),
					Tolerations:   tolerations,
					RestartPolicy: corev1.RestartPolicyNever,
				},
			},
			BackoffLimit: func() *int32 { v := int32(3); return &v }(),
		},
	}

	return job, nil
}

func buildInferenceResources(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    safeCPUQuantity(spec.CPUsPerTask),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
	}

	return resources
}

func buildBatchResources(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    safeCPUQuantity(spec.CPUsPerTask),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
	}

	return resources
}

func buildInferenceEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{Name: "PYTHONUNBUFFERED", Value: "1"},
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildVLLMEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		// vLLM configuration
		{Name: "VLLM_WORKER_MULTIPROC_METHOD", Value: "spawn"},
		{Name: "PYTHONUNBUFFERED", Value: "1"},

		// Slurm compatibility
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
	}

	// GPU configuration
	if spec.GPUsPerNode > 0 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "VLLM_TENSOR_PARALLEL_SIZE",
			Value: fmt.Sprintf("%d", spec.GPUsPerNode),
		})
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}

func buildBatchEnvironment(spec *slurm.JobSpec) []corev1.EnvVar {
	envVars := []corev1.EnvVar{
		{Name: "SLURM_JOB_ID", Value: spec.Name},
		{Name: "SLURM_JOB_NAME", Value: spec.JobName},
		{Name: "SLURM_NNODES", Value: fmt.Sprintf("%d", spec.Nodes)},
		{Name: "SLURM_NTASKS", Value: fmt.Sprintf("%d", spec.Nodes)},
	}

	for k, v := range spec.Env {
		envVars = append(envVars, corev1.EnvVar{Name: k, Value: v})
	}

	return envVars
}
