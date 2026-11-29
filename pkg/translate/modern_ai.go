package translate

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// =============================================================================
// Kubernetes JobSet (jobset.x-k8s.io/v1alpha2)
// =============================================================================

// JobSet represents a Kubernetes JobSet CR (sigs.k8s.io/jobset).
type JobSet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              JobSetSpec `json:"spec"`
}

type JobSetSpec struct {
	SuccessPolicy  *JobSetSuccessPolicy `json:"successPolicy,omitempty"`
	FailurePolicy  *JobSetFailurePolicy `json:"failurePolicy,omitempty"`
	Network        *JobSetNetwork       `json:"network,omitempty"`
	ReplicatedJobs []ReplicatedJob      `json:"replicatedJobs"`
}

type JobSetSuccessPolicy struct {
	Operator             string   `json:"operator"`
	TargetReplicatedJobs []string `json:"targetReplicatedJobs,omitempty"`
}

type JobSetFailurePolicy struct {
	MaxRestarts int32 `json:"maxRestarts,omitempty"`
}

type JobSetNetwork struct {
	EnableDNSHostnames *bool `json:"enableDNSHostnames,omitempty"`
}

type ReplicatedJob struct {
	Name     string                  `json:"name"`
	Replicas int32                   `json:"replicas,omitempty"`
	Template batchv1.JobTemplateSpec `json:"template"`
}

func (in *JobSet) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(JobSet)
	*out = *in
	return out
}

// SlurmToJobSet converts a JobSpec into a Kubernetes JobSet (jobset.x-k8s.io/v1alpha2)
// suitable for multi-node distributed training, JAX/PyTorch SPMD, or MPI workloads.
func SlurmToJobSet(spec *slurm.JobSpec) (*JobSet, error) {
	nodes := spec.Nodes
	if nodes < 1 {
		nodes = 1
	}
	completions := int32(nodes)
	parallelism := int32(nodes)
	indexed := batchv1.IndexedCompletion
	enableDNS := true
	backoff := int32(0)

	name := sanitizeK8sName(spec.Name)
	image := getContainerImage(spec, "pytorch", spec.GPUsPerNode > 0)
	res := buildResourceRequirements(spec)
	envVars := buildEnvironmentVariables(spec)
	envVars = append(envVars,
		corev1.EnvVar{Name: "MASTER_ADDR", Value: fmt.Sprintf("%s-workers-0-0.%s", name, name)},
		corev1.EnvVar{Name: "MASTER_PORT", Value: "29500"},
	)

	var tolerations []corev1.Toleration
	if spec.GPUsPerNode > 0 {
		tolerations = buildTolerations()
	}

	labels := map[string]string{
		"kbatch.io/workload-type": "jobset",
	}
	if spec.Partition != "" {
		labels["kueue.x-k8s.io/queue-name"] = sanitizeK8sName(spec.Partition)
	}
	if spec.Account != "" {
		labels["kbatch.io/cost-center"] = sanitizeK8sName(spec.Account)
	}
	if spec.QOS != "" {
		labels["kueue.x-k8s.io/workload-priority-class"] = sanitizeK8sName(spec.QOS)
	}

	js := &JobSet{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "jobset.x-k8s.io/v1alpha2",
			Kind:       "JobSet",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: DefaultFrameworkConfig().Namespace,
			Labels:    labels,
			Annotations: map[string]string{
				"kbatch.io/original-script": spec.Script,
				"kbatch.io/submission-time": getCurrentTime(),
			},
		},
		Spec: JobSetSpec{
			SuccessPolicy: &JobSetSuccessPolicy{
				Operator:             "All",
				TargetReplicatedJobs: []string{"workers"},
			},
			FailurePolicy: &JobSetFailurePolicy{
				MaxRestarts: 3,
			},
			Network: &JobSetNetwork{
				EnableDNSHostnames: &enableDNS,
			},
			ReplicatedJobs: []ReplicatedJob{
				{
					Name:     "workers",
					Replicas: 1,
					Template: batchv1.JobTemplateSpec{
						Spec: batchv1.JobSpec{
							Parallelism:    &parallelism,
							Completions:    &completions,
							CompletionMode: &indexed,
							BackoffLimit:   &backoff,
							Template: corev1.PodTemplateSpec{
								ObjectMeta: metav1.ObjectMeta{
									Labels: map[string]string{
										"kbatch.io/workload-type": "jobset",
									},
								},
								Spec: corev1.PodSpec{
									RestartPolicy: corev1.RestartPolicyOnFailure,
									Containers: []corev1.Container{
										{
											Name:         "worker",
											Image:        image,
											Command:      []string{"/bin/bash", "-c"},
											Args:         []string{sanitizeScriptForContainer(spec.Script)},
											Resources:    res,
											Env:          envVars,
											VolumeMounts: buildVolumeMounts(spec),
										},
									},
									Volumes:      buildVolumes(spec),
									NodeSelector: buildNodeSelector(spec),
									Tolerations:  tolerations,
								},
							},
						},
					},
				},
			},
		},
	}

	if spec.WorkDir != "" {
		js.Spec.ReplicatedJobs[0].Template.Spec.Template.Spec.Containers[0].WorkingDir = spec.WorkDir
	}

	return js, nil
}

// =============================================================================
// Kubernetes LeaderWorkerSet (leaderworkerset.x-k8s.io/v1)
// =============================================================================

// LeaderWorkerSet represents a Kubernetes LeaderWorkerSet CR for multi-host LLM serving.
type LeaderWorkerSet struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              LeaderWorkerSetSpec `json:"spec"`
}

type LeaderWorkerSetSpec struct {
	Replicas             *int32               `json:"replicas,omitempty"`
	StartupPolicy        string               `json:"startupPolicy,omitempty"`
	LeaderWorkerTemplate LeaderWorkerTemplate `json:"leaderWorkerTemplate"`
}

type LeaderWorkerTemplate struct {
	Size           *int32                  `json:"size,omitempty"`
	RestartPolicy  string                  `json:"restartPolicy,omitempty"`
	LeaderTemplate *corev1.PodTemplateSpec `json:"leaderTemplate,omitempty"`
	WorkerTemplate corev1.PodTemplateSpec  `json:"workerTemplate"`
}

func (in *LeaderWorkerSet) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(LeaderWorkerSet)
	*out = *in
	return out
}

// SlurmToLeaderWorkerSet converts a multi-node serving JobSpec into a Kubernetes
// LeaderWorkerSet (leaderworkerset.x-k8s.io/v1) for multi-host vLLM / SGLang inference.
func SlurmToLeaderWorkerSet(spec *slurm.JobSpec) (*LeaderWorkerSet, error) {
	size := int32(spec.Nodes)
	if size < 1 {
		size = 1
	}
	replicas := int32(1)
	name := sanitizeK8sName(spec.Name)
	image := getContainerImage(spec, "vllm", spec.GPUsPerNode > 0)
	res := buildResourceRequirements(spec)
	envVars := buildVLLMEnvironment(spec)
	if size > 1 {
		envVars = append(envVars, corev1.EnvVar{
			Name:  "VLLM_PIPELINE_PARALLEL_SIZE",
			Value: fmt.Sprintf("%d", size),
		})
	}

	var tolerations []corev1.Toleration
	if spec.GPUsPerNode > 0 {
		tolerations = buildTolerations()
	}

	leaderTmpl := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"kbatch.io/workload-type": "leaderworkerset",
				"kbatch.io/role":          "leader",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:    "vllm-leader",
					Image:   image,
					Command: []string{"/bin/bash", "-c"},
					Args:    []string{sanitizeScriptForContainer(spec.Script)},
					Ports: []corev1.ContainerPort{
						{Name: "http", ContainerPort: 8000, Protocol: corev1.ProtocolTCP},
					},
					Resources:    res,
					Env:          envVars,
					VolumeMounts: buildVolumeMounts(spec),
				},
			},
			Volumes:      buildVolumes(spec),
			NodeSelector: buildNodeSelector(spec),
			Tolerations:  tolerations,
		},
	}

	workerTmpl := corev1.PodTemplateSpec{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				"kbatch.io/workload-type": "leaderworkerset",
				"kbatch.io/role":          "worker",
			},
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{
					Name:         "vllm-worker",
					Image:        image,
					Command:      []string{"/bin/bash", "-c"},
					Args:         []string{"ray start --address=${LWS_LEADER_ADDRESS}:6379 --block"},
					Resources:    res,
					Env:          envVars,
					VolumeMounts: buildVolumeMounts(spec),
				},
			},
			Volumes:      buildVolumes(spec),
			NodeSelector: buildNodeSelector(spec),
			Tolerations:  tolerations,
		},
	}

	labels := map[string]string{
		"kbatch.io/workload-type": "leaderworkerset",
	}
	if spec.Partition != "" {
		labels["kueue.x-k8s.io/queue-name"] = sanitizeK8sName(spec.Partition)
	}

	return &LeaderWorkerSet{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "leaderworkerset.x-k8s.io/v1",
			Kind:       "LeaderWorkerSet",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: DefaultFrameworkConfig().Namespace,
			Labels:    labels,
			Annotations: map[string]string{
				"kbatch.io/original-script": spec.Script,
				"kbatch.io/submission-time": getCurrentTime(),
			},
		},
		Spec: LeaderWorkerSetSpec{
			Replicas:      &replicas,
			StartupPolicy: "LeaderCreated",
			LeaderWorkerTemplate: LeaderWorkerTemplate{
				Size:           &size,
				RestartPolicy:  "RecreateGroupOnPodRestart",
				LeaderTemplate: &leaderTmpl,
				WorkerTemplate: workerTmpl,
			},
		},
	}, nil
}

// =============================================================================
// Kubeflow Trainer v2 (trainer.kubeflow.org/v1alpha1, kind: TrainJob)
// =============================================================================

// TrainJob represents a Kubeflow Trainer v2 TrainJob CR.
type TrainJob struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              TrainJobSpec `json:"spec"`
}

type TrainJobSpec struct {
	RuntimeRef TrainJobRuntimeRef `json:"runtimeRef"`
	Trainer    *TrainerSpec       `json:"trainer,omitempty"`
}

type TrainJobRuntimeRef struct {
	APIGroup string `json:"apiGroup,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Name     string `json:"name"`
}

type TrainerSpec struct {
	Image            string                      `json:"image,omitempty"`
	Command          []string                    `json:"command,omitempty"`
	Args             []string                    `json:"args,omitempty"`
	Env              []corev1.EnvVar             `json:"env,omitempty"`
	NumNodes         *int32                      `json:"numNodes,omitempty"`
	NumProcPerNode   string                      `json:"numProcPerNode,omitempty"`
	ResourcesPerNode corev1.ResourceRequirements `json:"resourcesPerNode,omitempty"`
}

func (in *TrainJob) DeepCopyObject() runtime.Object {
	if in == nil {
		return nil
	}
	out := new(TrainJob)
	*out = *in
	return out
}

// SlurmToTrainJob converts a JobSpec into a Kubeflow Trainer v2 TrainJob
// (trainer.kubeflow.org/v1alpha1).
func SlurmToTrainJob(spec *slurm.JobSpec) (*TrainJob, error) {
	nodes := int32(spec.Nodes)
	if nodes < 1 {
		nodes = 1
	}
	procs := "auto"
	if spec.GPUsPerNode > 0 {
		procs = fmt.Sprintf("%d", spec.GPUsPerNode)
	} else if spec.TasksPerNode > 0 {
		procs = fmt.Sprintf("%d", spec.TasksPerNode)
	}

	name := sanitizeK8sName(spec.Name)
	image := getContainerImage(spec, "pytorch", spec.GPUsPerNode > 0)

	labels := map[string]string{
		"kbatch.io/workload-type": "trainjob",
	}
	if spec.Partition != "" {
		labels["kueue.x-k8s.io/queue-name"] = sanitizeK8sName(spec.Partition)
	}
	if spec.Account != "" {
		labels["kbatch.io/cost-center"] = sanitizeK8sName(spec.Account)
	}

	return &TrainJob{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "trainer.kubeflow.org/v1alpha1",
			Kind:       "TrainJob",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: DefaultFrameworkConfig().Namespace,
			Labels:    labels,
			Annotations: map[string]string{
				"kbatch.io/original-script": spec.Script,
				"kbatch.io/submission-time": getCurrentTime(),
			},
		},
		Spec: TrainJobSpec{
			RuntimeRef: TrainJobRuntimeRef{
				APIGroup: "trainer.kubeflow.org",
				Kind:     "ClusterTrainingRuntime",
				Name:     "torch-distributed",
			},
			Trainer: &TrainerSpec{
				Image:            image,
				Command:          []string{"/bin/bash", "-c"},
				Args:             []string{sanitizeScriptForContainer(spec.Script)},
				Env:              buildEnvironmentVariables(spec),
				NumNodes:         &nodes,
				NumProcPerNode:   procs,
				ResourcesPerNode: buildResourceRequirements(spec),
			},
		},
	}, nil
}

// =============================================================================
// RFC-1123 Kubernetes Name Sanitization
// =============================================================================

var reInvalidK8sChars = regexp.MustCompile(`[^a-z0-9-]+`)

// sanitizeK8sName normalizes an HPC job name or queue into a valid RFC-1123
// DNS-1123 subdomain label (lowercase alphanumeric + hyphens, <= 63 chars).
func sanitizeK8sName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.ReplaceAll(s, "_", "-")
	s = strings.ReplaceAll(s, ".", "-")
	s = reInvalidK8sChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 63 {
		s = strings.TrimRight(s[:63], "-")
	}
	if s == "" {
		return "kbatch-job"
	}
	return s
}

// safeCPUQuantity guarantees a valid non-zero CPU resource quantity.
func safeCPUQuantity(cpus int) resource.Quantity {
	if cpus < 1 {
		cpus = 1
	}
	return resource.MustParse(fmt.Sprintf("%d", cpus))
}
