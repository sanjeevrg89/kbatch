// Package translator provides bidirectional translation between Kubernetes manifests and Slurm jobs
// This is critical for the "write once, run anywhere" experience
package translator

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"text/template"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes"
)

// K8sToSlurmTranslator converts Kubernetes manifests to Slurm job scripts
type K8sToSlurmTranslator struct {
	mu            sync.RWMutex
	logger        *zap.Logger
	k8sClient     kubernetes.Interface
	config        *TranslatorConfig

	// Template cache
	sbatchTemplate *template.Template
}

// TranslatorConfig holds translator configuration
type TranslatorConfig struct {
	// Slurm defaults
	DefaultPartition      string `json:"default_partition" default:"gpu"`
	DefaultTime           string `json:"default_time" default:"1:00:00"`
	DefaultQOS           string `json:"default_qos" default:"normal"`

	// Translation options
	PreserveAnnotations   bool   `json:"preserve_annotations" default:"true"`
	PreserveLabels        bool   `json:"preserve_labels" default:"true"`
	EnablePrologEpilog    bool   `json:"enable_prolog_epilog" default:"true"`

	// Resource translation
	GPUsPerNode           int    `json:"gpus_per_node" default:"8"`
	CPUsPerGPU           int    `json:"cpus_per_gpu" default:"4"`
	MemoryPerGPU         string `json:"memory_per_gpu" default:"16Gi"`

	// Container runtime
	ContainerRuntime     string `json:"container_runtime" default:"apptainer"` // apptainer, enroot, podman
	ImagePullPolicy      string `json:"image_pull_policy" default:"always"`
}

// NewK8sToSlurmTranslator creates a new translator
func NewK8sToSlurmTranslator(config *TranslatorConfig, k8sClient kubernetes.Interface, logger *zap.Logger) (*K8sToSlurmTranslator, error) {
	if config == nil {
		config = &TranslatorConfig{}
	}

	t := &K8sToSlurmTranslator{
		config:    config,
		k8sClient: k8sClient,
		logger:    logger.Named("k8s_to_slurm_translator"),
	}

	// Parse templates
	if err := t.initTemplates(); err != nil {
		return nil, fmt.Errorf("failed to initialize templates: %w", err)
	}

	return t, nil
}

// TranslatePod translates a K8s Pod to Slurm job script
func (t *K8sToSlurmTranslator) TranslatePod(ctx context.Context, pod *corev1.Pod) (string, error) {
	t.logger.Info("Translating Pod to Slurm",
		zap.String("pod_name", pod.Name),
		zap.String("namespace", pod.Namespace),
	)

	// Build SBATCH parameters
	params := t.buildSlurmParamsFromPod(pod)

	// Render script
	script, err := t.renderSbatchScript(params)
	if err != nil {
		return "", fmt.Errorf("failed to render sbatch script: %w", err)
	}

	return script, nil
}

// TranslateJob translates a K8s Job to Slurm job script
func (t *K8sToSlurmTranslator) TranslateJob(ctx context.Context, job *unstructured.Unstructured) (string, error) {
	t.logger.Info("Translating Job to Slurm",
		zap.String("job_name", job.GetName()),
	)

	// Extract pod template from Job
	podTemplate, _, err := unstructured.NestedMap(job.Object, "spec", "template", "spec")
	if err != nil {
		return "", fmt.Errorf("failed to extract pod template: %w", err)
	}

	// Convert to Pod-like structure
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:        job.GetName(),
			Namespace:   job.GetNamespace(),
			Labels:      job.GetLabels(),
			Annotations: job.GetAnnotations(),
		},
	}

	// Parse pod spec
	if err := t.parsePodSpec(pod, podTemplate); err != nil {
		return "", fmt.Errorf("failed to parse pod spec: %w", err)
	}

	return t.TranslatePod(ctx, pod)
}

// TranslateJobSet translates a K8s JobSet to Slurm job script
func (t *K8sToSlurmTranslator) TranslateJobSet(ctx context.Context, jobSet *unstructured.Unstructured) (string, error) {
	t.logger.Info("Translating JobSet to Slurm",
		zap.String("jobset_name", jobSet.GetName()),
	)

	// Extract replicas
	replicas, _, err := unstructured.NestedInt64(jobSet.Object, "spec", "replicas")
	if err != nil || replicas == 0 {
		replicas = 1
	}

	// Extract jobs from JobSet
	jobs, _, err := unstructured.NestedSlice(jobSet.Object, "spec", "jobs")
	if err != nil {
		return "", fmt.Errorf("failed to extract jobs: %w", err)
	}

	if len(jobs) == 0 {
		return "", fmt.Errorf("JobSet has no jobs")
	}

	// For JobSet, create a Slurm job array
	params := &SlurmParams{
		JobName:       jobSet.GetName(),
		Partition:     t.config.DefaultPartition,
		Nodes:         int(replicas),
		NTasks:        int(replicas),
		CPUsPerTask:   t.config.CPUsPerGPU,
		Time:          t.config.DefaultTime,
		IsJobArray:    true,
		JobArraySize:  int(replicas),
		QOS:           t.config.DefaultQOS,
		Commands:      []string{},
		Prolog:        "",
		Epilog:        "",
		Environment:   make(map[string]string),
	}

	// Parse each job in the JobSet
	for i, job := range jobs {
		jobMap, ok := job.(map[string]interface{})
		if !ok {
			continue
		}

		// Extract pod template
		podTemplate, _, err := unstructured.NestedMap(jobMap, "template", "spec")
		if err != nil {
			continue
		}

		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name:      fmt.Sprintf("%s-%d", jobSet.GetName(), i),
				Namespace: jobSet.GetNamespace(),
			},
		}

		if err := t.parsePodSpec(pod, podTemplate); err != nil {
			continue
		}

		// Add commands from this job
		for _, container := range pod.Spec.Containers {
			cmd := t.buildContainerCommand(container, i)
			params.Commands = append(params.Commands, cmd)
		}
	}

	// Render script
	script, err := t.renderSbatchScript(params)
	if err != nil {
		return "", fmt.Errorf("failed to render sbatch script: %w", err)
	}

	return script, nil
}

// TranslateMPIJob translates an MPIJob to Slurm job script
func (t *K8sToSlurmTranslator) TranslateMPIJob(ctx context.Context, mpiJob *unstructured.Unstructured) (string, error) {
	t.logger.Info("Translating MPIJob to Slurm",
		zap.String("mpijob_name", mpiJob.GetName()),
	)

	// MPIJobs map naturally to Slurm
	// Extract replicas
	replicas := int64(1)
	if r, _, err := unstructured.NestedInt64(mpiJob.Object, "spec", "replicas"); err == nil {
		replicas = r
	}

	// Extract MPI spec
	mpiSpec, _, err := unstructured.NestedMap(mpiJob.Object, "spec", "mpiReplicaSpec", "Launcher")
	if err != nil {
		return "", fmt.Errorf("failed to extract MPI spec: %w", err)
	}

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      mpiJob.GetName(),
			Namespace: mpiJob.GetNamespace(),
		},
	}

	if err := t.parsePodSpec(pod, mpiSpec); err != nil {
		return "", fmt.Errorf("failed to parse pod spec: %w", err)
	}

	// Build Slurm params with MPI-specific settings
	params := t.buildSlurmParamsFromPod(pod)
	params.Nodes = int(replicas)
	params.NTasks = int(replicas)
	params.Distribution = "block"  // MPI typically uses block distribution
	params.MPIProcs = int(replicas)

	// Add mpirun command
	if len(pod.Spec.Containers) > 0 {
		container := pod.Spec.Containers[0]
		params.MPICommand = fmt.Sprintf("mpirun -np %d %s", replicas, strings.Join(container.Command, " "))
	}

	return t.renderSbatchScript(params)
}

// SlurmParams contains parameters for Slurm job script generation
type SlurmParams struct {
	// Job identification
	JobName          string
	Partition        string
	QOS              string
	Account          string

	// Resource allocation
	Nodes            int
	NTasks           int
	NTasksPerNode    int
	CPUsPerTask      int
	MemoryPerCPU     string
	MemoryPerNode    string
	GPUs             int
	GPUsPerTask      int
	GPUsPerNode      int

	// Time and scheduling
	Time             string
	StartTime        string
	Deadline         string

	// Job array
	IsJobArray       bool
	JobArraySize     int
	JobArrayTaskOffset int

	// MPI specific
	MPIProcs         int
	MPIHosts         []string
	MPICPUBind       string
	MPICommand       string
	Distribution     string

	// Constraints
	Constraints      []string
	Exclude          []string
	Contiguous       bool

	// Topology
	Overcommit       float64
	OverSubscribe    string

	// Container
	ContainerRuntime string
	ContainerImage   string
	ContainerMounts  []string

	// Execution
	WorkingDir       string
	Commands         []string
	Environment      map[string]string

	// Scripts
	Prolog           string
	Epilog           string

	// Output
	Output           string
	Error            string

	// Mail
	MailType         string
	MailUser         string

	// Dependencies
	Dependency       string

	// Labels and annotations (preserved from K8s)
	Labels           map[string]string
	Annotations      map[string]string
}

// buildSlurmParamsFromPod converts a Pod to SlurmParams
func (t *K8sToSlurmTranslator) buildSlurmParamsFromPod(pod *corev1.Pod) *SlurmParams {
	params := &SlurmParams{
		JobName:          pod.Name,
		Partition:        t.config.DefaultPartition,
		Time:             t.config.DefaultTime,
		QOS:              t.config.DefaultQOS,
		WorkingDir:       "/tmp",
		Commands:         []string{},
		Environment:      make(map[string]string),
		Labels:           pod.Labels,
		Annotations:      pod.Annotations,
	}

	// Extract resource requirements
	if len(pod.Spec.Containers) > 0 {
		container := pod.Spec.Containers[0]

		// CPU
		if cpuReq, ok := container.Resources.Requests[corev1.ResourceCPU]; ok {
			params.CPUsPerTask = int(cpuReq.MilliValue() / 1000)
		}

		// Memory
		if memReq, ok := container.Resources.Requests[corev1.ResourceMemory]; ok {
			params.MemoryPerCPU = memReq.String()
		}

		// GPU
		if gpuReq, ok := container.Resources.Requests["nvidia.com/gpu"]; ok {
			params.GPUs = int(gpuReq.Value())
			params.GPUsPerNode = params.GPUs
		}

		// Container image
		params.ContainerImage = container.Image
		params.ContainerRuntime = t.config.ContainerRuntime

		// Working directory
		if container.WorkingDir != "" {
			params.WorkingDir = container.WorkingDir
		}

		// Build command
		cmd := t.buildContainerCommand(container, 0)
		params.Commands = append(params.Commands, cmd)

		// Environment variables
		for _, env := range container.Env {
			value := env.Value
			if env.ValueFrom != nil {
				// Handle value from configmap/secret
				value = fmt.Sprintf("${%s}", env.Name)
			}
			params.Environment[env.Name] = value
		}
	}

	// Extract constraints from node selector
	if len(pod.Spec.NodeSelector) > 0 {
		for k, v := range pod.Spec.NodeSelector {
			params.Constraints = append(params.Constraints, fmt.Sprintf("%s=%s", k, v))
		}
	}

	// Extract topology spread constraints
	for _, tsc := range pod.Spec.TopologySpreadConstraints {
		if tsc.TopologyKey == "topology.kubernetes.io/zone" {
			// Could add zone-specific constraints
		}
	}

	// Extract tolerations
	for _, toleration := range pod.Spec.Tolerations {
		if toleration.Key == "nvidia.com/gpu" {
			params.GPUs = t.config.GPUsPerNode
		}
	}

	// Build output paths
	if params.JobName != "" {
		params.Output = fmt.Sprintf("slurm-%s-%%j.out", params.JobName)
		params.Error = fmt.Sprintf("slurm-%s-%%j.err", params.JobName)
	}

	return params
}

// buildContainerCommand builds the command for a container
func (t *K8sToSlurmTranslator) buildContainerCommand(container corev1.Container, index int) string {
	var cmd strings.Builder

	// Add container runtime wrapper
	switch t.config.ContainerRuntime {
	case "apptainer":
		cmd.WriteString(fmt.Sprintf("apptainer exec --nv %s", container.Image))
	case "enroot":
		cmd.WriteString(fmt.Sprintf("enroot start %s", container.Image))
	case "podman":
		cmd.WriteString(fmt.Sprintf("podman run --rm --gpus all %s", container.Image))
	default:
		// Direct command
	}

	// Add working directory
	if container.WorkingDir != "" {
		cmd.WriteString(fmt.Sprintf(" --cwd %s", container.WorkingDir))
	}

	// Add command
	if len(container.Command) > 0 {
		cmd.WriteString(" " + strings.Join(container.Command, " "))
	}

	// Add args
	if len(container.Args) > 0 {
		cmd.WriteString(" " + strings.Join(container.Args, " "))
	}

	return cmd.String()
}

// parsePodSpec parses pod spec from unstructured data
func (t *K8sToSlurmTranslator) parsePodSpec(pod *corev1.Pod, spec map[string]interface{}) error {
	// Parse containers
	containers, _, err := unstructured.NestedSlice(spec, "containers")
	if err != nil {
		return err
	}

	for _, c := range containers {
		containerMap, ok := c.(map[string]interface{})
		if !ok {
			continue
		}

		container := corev1.Container{
			Name: c.(map[string]interface{})["name"].(string),
		}

		// Image
		if image, ok := containerMap["image"].(string); ok {
			container.Image = image
		}

		// Command
		if cmd, ok := containerMap["command"].([]interface{}); ok {
			for _, c := range cmd {
				if str, ok := c.(string); ok {
					container.Command = append(container.Command, str)
				}
			}
		}

		// Args
		if args, ok := containerMap["args"].([]interface{}); ok {
			for _, a := range args {
				if str, ok := a.(string); ok {
					container.Args = append(container.Args, str)
				}
			}
		}

		// Resources
		if resources, ok := containerMap["resources"].(map[string]interface{}); ok {
			container.Resources = corev1.ResourceRequirements{
				Requests: make(corev1.ResourceList),
				Limits:   make(corev1.ResourceList),
			}

			if req, ok := resources["requests"].(map[string]interface{}); ok {
				for k, v := range req {
					if str, ok := v.(string); ok {
						if qty, err := resource.ParseQuantity(str); err == nil {
							container.Resources.Requests[corev1.ResourceName(k)] = qty
						}
					}
				}
			}
		}

		// Working dir
		if wd, ok := containerMap["workingDir"].(string); ok {
			container.WorkingDir = wd
		}

		pod.Spec.Containers = append(pod.Spec.Containers, container)
	}

	return nil
}

// renderSbatchScript renders the Slurm sbatch script
func (t *K8sToSlurmTranslator) renderSbatchScript(params *SlurmParams) (string, error) {
	var buf bytes.Buffer

	// Execute template
	if err := t.sbatchTemplate.Execute(&buf, params); err != nil {
		return "", err
	}

	return buf.String(), nil
}

// initTemplates initializes the Slurm script templates
func (t *K8sToSlurmTranslator) initTemplates() error {
	sbatchTemplate := `#!/bin/bash
{{- if .JobName }}#SBATCH --job-name={{ .JobName }}{{ end }}
{{- if .Partition }}#SBATCH --partition={{ .Partition }}{{ end }}
{{- if .QOS }}#SBATCH --qos={{ .QOS }}{{ end }}
{{- if .Account }}#SBATCH --account={{ .Account }}{{ end }}
{{- if .Nodes }}#SBATCH --nodes={{ .Nodes }}{{ end }}
{{- if .NTasks }}#SBATCH --ntasks={{ .NTasks }}{{ end }}
{{- if .NTasksPerNode }}#SBATCH --ntasks-per-node={{ .NTasksPerNode }}{{ end }}
{{- if .CPUsPerTask }}#SBATCH --cpus-per-task={{ .CPUsPerTask }}{{ end }}
{{- if .MemoryPerCPU }}#SBATCH --mem-per-cpu={{ .MemoryPerCPU }}{{ end }}
{{- if .MemoryPerNode }}#SBATCH --mem={{ .MemoryPerNode }}{{ end }}
{{- if .GPUs }}#SBATCH --gpus={{ .GPUs }}{{ end }}
{{- if .GPUsPerTask }}#SBATCH --gpus-per-task={{ .GPUsPerTask }}{{ end }}
{{- if .GPUsPerNode }}#SBATCH --gpus-per-node={{ .GPUsPerNode }}{{ end }}
{{- if .Time }}#SBATCH --time={{ .Time }}{{ end }}
{{- if .Output }}#SBATCH --output={{ .Output }}{{ end }}
{{- if .Error }}#SBATCH --error={{ .Error }}{{ end }}
{{- if .IsJobArray }}#SBATCH --array=0-{{ .JobArraySize }}{{ end }}
{{- if .Distribution }}#SBATCH --distribution={{ .Distribution }}{{ end }}
{{- if .Contiguous }}#SBATCH --contiguous{{ end }}
{{- if .MailType }}#SBATCH --mail-type={{ .MailType }}{{ end }}
{{- if .MailUser }}#SBATCH --mail-user={{ .MailUser }}{{ end }}
{{- if .Dependency }}#SBATCH --dependency={{ .Dependency }}{{ end }}
{{- range $constraint := .Constraints }}#SBATCH --constraint={{ $constraint }}
{{- end }}
{{- if .Exclude }}#SBATCH --exclude={{ join "," .Exclude }}{{ end }}

# Generated from Kubernetes manifest by QuantumLink
{{- range $key, $value := .Labels }}
# {{ $key }}: {{ $value }}
{{- end }}

set -euo pipefail

{{- if .Prolog }}
# Prolog
{{ .Prolog }}
{{- end }}

# Environment variables
{{- range $key, $value := .Environment }}
export {{ $key }}="{{ $value }}"
{{- end }}

# Change to working directory
cd {{ .WorkingDir }}

{{- if .MPICommand }}
# MPI execution
{{ .MPICommand }}
{{- else if .ContainerImage }}
# Container execution ({{ .ContainerRuntime }})
{{- range $cmd := .Commands }}
{{ $cmd }}
{{- end }}
{{- else }}
# Direct command execution
{{- range $cmd := .Commands }}
{{ $cmd }}
{{- end }}
{{- end }}

{{- if .Epilog }}
# Epilog
{{ .Epilog }}
{{- end }}
`

	tmpl, err := template.New("sbatch").Parse(sbatchTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse sbatch template: %w", err)
	}

	t.sbatchTemplate = tmpl
	return nil
}

// GetSupportedTypes returns the list of supported K8s resource types
func (t *K8sToSlurmTranslator) GetSupportedTypes() []string {
	return []string{
		"Pod",
		"Job",
		"JobSet",
		"MPIJob",
		"PyTorchJob",
		"TFJob",
	}
}
