// Package workflows provides Argo Workflows integration for orchestrating
// complex ML pipelines, training jobs, and data processing workflows.
//
// Key capabilities:
// - Workflow templates for common ML patterns
// - DAG-based pipeline orchestration
// - GPU-aware scheduling integration
// - Artifact management
// - Parameter sweeps and hyperparameter tuning
// - Cron workflows for scheduled jobs
// - Event-driven workflow triggers
package workflows

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ============================================================================
// ARGO WORKFLOW MANAGER
// ============================================================================

// ArgoWorkflowManager manages Argo Workflows
type ArgoWorkflowManager struct {
	config    *ArgoConfig
	k8sClient client.Client
	namespace string

	// Templates
	templates   map[string]*WorkflowTemplate
	templateMu  sync.RWMutex

	// Active workflows
	workflows   map[string]*WorkflowStatus
	workflowMu  sync.RWMutex

	// Event handlers
	eventHandlers []WorkflowEventHandler

	ctx    context.Context
	cancel context.CancelFunc
}

// ArgoConfig configures the Argo Workflow manager
type ArgoConfig struct {
	Namespace            string `json:"namespace"`
	ServiceAccount       string `json:"service_account"`
	DefaultTimeout       time.Duration `json:"default_timeout"`
	DefaultRetries       int    `json:"default_retries"`
	ArtifactRepository   string `json:"artifact_repository"` // s3, gcs, minio
	ArtifactBucket       string `json:"artifact_bucket"`

	// GPU scheduling
	EnableGPUScheduling  bool   `json:"enable_gpu_scheduling"`
	DefaultGPUType       string `json:"default_gpu_type"`

	// Resource defaults
	DefaultCPU           string `json:"default_cpu"`
	DefaultMemory        string `json:"default_memory"`

	// Parallelism limits
	MaxParallelWorkflows int `json:"max_parallel_workflows"`
	MaxParallelPods      int `json:"max_parallel_pods"`
}

// WorkflowTemplate represents a reusable workflow template
type WorkflowTemplate struct {
	Name          string                 `json:"name"`
	Description   string                 `json:"description"`
	Category      string                 `json:"category"` // training, inference, data, etc.
	Version       string                 `json:"version"`
	Parameters    []TemplateParameter    `json:"parameters"`
	Templates     []StepTemplate         `json:"templates"`
	DAG           *DAGTemplate           `json:"dag,omitempty"`
	Artifacts     []ArtifactSpec         `json:"artifacts,omitempty"`
	Metrics       []MetricSpec           `json:"metrics,omitempty"`
	Labels        map[string]string      `json:"labels,omitempty"`
	Annotations   map[string]string      `json:"annotations,omitempty"`
}

// TemplateParameter defines a workflow parameter
type TemplateParameter struct {
	Name         string      `json:"name"`
	Description  string      `json:"description,omitempty"`
	Type         string      `json:"type"` // string, number, boolean, json
	Default      interface{} `json:"default,omitempty"`
	Required     bool        `json:"required"`
	Enum         []string    `json:"enum,omitempty"`
}

// StepTemplate defines a workflow step
type StepTemplate struct {
	Name          string            `json:"name"`
	Container     *ContainerSpec    `json:"container,omitempty"`
	Script        *ScriptSpec       `json:"script,omitempty"`
	Resource      *ResourceSpec     `json:"resource,omitempty"`
	Inputs        *StepInputs       `json:"inputs,omitempty"`
	Outputs       *StepOutputs      `json:"outputs,omitempty"`
	Retries       int               `json:"retries,omitempty"`
	Timeout       string            `json:"timeout,omitempty"`
	NodeSelector  map[string]string `json:"nodeSelector,omitempty"`
	Tolerations   []Toleration      `json:"tolerations,omitempty"`
	GPU           *GPUSpec          `json:"gpu,omitempty"`
}

// ContainerSpec defines a container step
type ContainerSpec struct {
	Image           string            `json:"image"`
	Command         []string          `json:"command,omitempty"`
	Args            []string          `json:"args,omitempty"`
	Env             []EnvVar          `json:"env,omitempty"`
	Resources       ResourceRequirements `json:"resources,omitempty"`
	VolumeMounts    []VolumeMount     `json:"volumeMounts,omitempty"`
	WorkingDir      string            `json:"workingDir,omitempty"`
}

// ScriptSpec defines a script step
type ScriptSpec struct {
	Image   string   `json:"image"`
	Command []string `json:"command"`
	Source  string   `json:"source"`
}

// ResourceSpec defines a K8s resource step (create/patch/delete)
type ResourceSpec struct {
	Action           string `json:"action"` // create, patch, delete
	Manifest         string `json:"manifest"`
	SuccessCondition string `json:"successCondition,omitempty"`
	FailureCondition string `json:"failureCondition,omitempty"`
}

// StepInputs defines step inputs
type StepInputs struct {
	Parameters []ParameterRef  `json:"parameters,omitempty"`
	Artifacts  []ArtifactRef   `json:"artifacts,omitempty"`
}

// StepOutputs defines step outputs
type StepOutputs struct {
	Parameters []ParameterDef  `json:"parameters,omitempty"`
	Artifacts  []ArtifactDef   `json:"artifacts,omitempty"`
}

// DAGTemplate defines a DAG-based workflow
type DAGTemplate struct {
	Tasks []DAGTask `json:"tasks"`
}

// DAGTask defines a task in a DAG
type DAGTask struct {
	Name         string            `json:"name"`
	Template     string            `json:"template"`
	Dependencies []string          `json:"dependencies,omitempty"`
	Arguments    *TaskArguments    `json:"arguments,omitempty"`
	When         string            `json:"when,omitempty"`
	ContinueOn   *ContinueOn       `json:"continueOn,omitempty"`
	WithItems    []interface{}     `json:"withItems,omitempty"`
	WithParam    string            `json:"withParam,omitempty"`
}

// TaskArguments defines task arguments
type TaskArguments struct {
	Parameters []ParameterRef `json:"parameters,omitempty"`
	Artifacts  []ArtifactRef  `json:"artifacts,omitempty"`
}

// ContinueOn defines when to continue
type ContinueOn struct {
	Failed bool `json:"failed,omitempty"`
	Error  bool `json:"error,omitempty"`
}

// Supporting types
type ParameterRef struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

type ParameterDef struct {
	Name      string `json:"name"`
	ValueFrom *ValueFrom `json:"valueFrom,omitempty"`
}

type ValueFrom struct {
	Path       string `json:"path,omitempty"`
	Expression string `json:"expression,omitempty"`
}

type ArtifactRef struct {
	Name string `json:"name"`
	From string `json:"from,omitempty"`
}

type ArtifactDef struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type ArtifactSpec struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	S3       *S3Artifact `json:"s3,omitempty"`
	GCS      *GCSArtifact `json:"gcs,omitempty"`
	Optional bool   `json:"optional,omitempty"`
}

type S3Artifact struct {
	Bucket string `json:"bucket"`
	Key    string `json:"key"`
}

type GCSArtifact struct {
	Bucket string `json:"bucket"`
	Key    string `json:"key"`
}

type MetricSpec struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
	Gauge  *GaugeMetric      `json:"gauge,omitempty"`
	Counter *CounterMetric   `json:"counter,omitempty"`
}

type GaugeMetric struct {
	Value string `json:"value"`
}

type CounterMetric struct {
	Value string `json:"value"`
}

type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value,omitempty"`
}

type ResourceRequirements struct {
	Limits   map[string]string `json:"limits,omitempty"`
	Requests map[string]string `json:"requests,omitempty"`
}

type VolumeMount struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
}

type Toleration struct {
	Key      string `json:"key"`
	Operator string `json:"operator"`
	Value    string `json:"value,omitempty"`
	Effect   string `json:"effect"`
}

type GPUSpec struct {
	Count int    `json:"count"`
	Type  string `json:"type,omitempty"` // h100, a100, etc.
}

// WorkflowStatus tracks workflow execution status
type WorkflowStatus struct {
	Name          string            `json:"name"`
	Namespace     string            `json:"namespace"`
	TemplateName  string            `json:"template_name"`
	Phase         string            `json:"phase"` // Pending, Running, Succeeded, Failed, Error
	StartedAt     time.Time         `json:"started_at"`
	FinishedAt    *time.Time        `json:"finished_at,omitempty"`
	Progress      string            `json:"progress"` // e.g., "3/5"
	Message       string            `json:"message,omitempty"`
	Nodes         map[string]*NodeStatus `json:"nodes,omitempty"`
	Parameters    map[string]string `json:"parameters,omitempty"`
	Outputs       map[string]string `json:"outputs,omitempty"`
}

// NodeStatus tracks individual node status
type NodeStatus struct {
	Name       string     `json:"name"`
	Phase      string     `json:"phase"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Message    string     `json:"message,omitempty"`
	PodName    string     `json:"pod_name,omitempty"`
}

// WorkflowEventHandler handles workflow events
type WorkflowEventHandler func(event *WorkflowEvent)

// WorkflowEvent represents a workflow event
type WorkflowEvent struct {
	Type          string    `json:"type"` // started, completed, failed, step_completed
	WorkflowName  string    `json:"workflow_name"`
	Namespace     string    `json:"namespace"`
	Phase         string    `json:"phase"`
	Message       string    `json:"message,omitempty"`
	Timestamp     time.Time `json:"timestamp"`
}

// NewArgoWorkflowManager creates a new Argo Workflow manager
func NewArgoWorkflowManager(k8sClient client.Client, config *ArgoConfig) *ArgoWorkflowManager {
	if config == nil {
		config = defaultArgoConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	mgr := &ArgoWorkflowManager{
		config:     config,
		k8sClient:  k8sClient,
		namespace:  config.Namespace,
		templates:  make(map[string]*WorkflowTemplate),
		workflows:  make(map[string]*WorkflowStatus),
		ctx:        ctx,
		cancel:     cancel,
	}

	// Register built-in templates
	mgr.registerBuiltInTemplates()

	return mgr
}

func defaultArgoConfig() *ArgoConfig {
	return &ArgoConfig{
		Namespace:            "argo",
		ServiceAccount:       "argo-workflow",
		DefaultTimeout:       24 * time.Hour,
		DefaultRetries:       3,
		ArtifactRepository:   "s3",
		EnableGPUScheduling:  true,
		DefaultGPUType:       "nvidia.com/gpu",
		DefaultCPU:           "1",
		DefaultMemory:        "4Gi",
		MaxParallelWorkflows: 100,
		MaxParallelPods:      500,
	}
}

// Start begins watching workflows
func (m *ArgoWorkflowManager) Start() {
	go m.watchWorkflows()
}

// Stop halts the manager
func (m *ArgoWorkflowManager) Stop() {
	m.cancel()
}

// RegisterTemplate registers a workflow template
func (m *ArgoWorkflowManager) RegisterTemplate(template *WorkflowTemplate) error {
	m.templateMu.Lock()
	defer m.templateMu.Unlock()

	m.templates[template.Name] = template
	return nil
}

// GetTemplate gets a workflow template
func (m *ArgoWorkflowManager) GetTemplate(name string) (*WorkflowTemplate, error) {
	m.templateMu.RLock()
	defer m.templateMu.RUnlock()

	template, ok := m.templates[name]
	if !ok {
		return nil, fmt.Errorf("template not found: %s", name)
	}
	return template, nil
}

// ListTemplates lists all templates
func (m *ArgoWorkflowManager) ListTemplates(category string) []*WorkflowTemplate {
	m.templateMu.RLock()
	defer m.templateMu.RUnlock()

	var result []*WorkflowTemplate
	for _, t := range m.templates {
		if category == "" || t.Category == category {
			result = append(result, t)
		}
	}
	return result
}

// SubmitWorkflow submits a workflow from a template
func (m *ArgoWorkflowManager) SubmitWorkflow(ctx context.Context, req *SubmitWorkflowRequest) (*WorkflowStatus, error) {
	template, err := m.GetTemplate(req.TemplateName)
	if err != nil {
		return nil, err
	}

	// Validate parameters
	if err := m.validateParameters(template, req.Parameters); err != nil {
		return nil, fmt.Errorf("parameter validation failed: %w", err)
	}

	// Generate workflow name
	name := req.Name
	if name == "" {
		name = fmt.Sprintf("%s-%d", template.Name, time.Now().Unix())
	}

	// Build Argo Workflow spec
	workflow := m.buildWorkflowSpec(template, name, req.Parameters)

	// Apply GPU scheduling if enabled
	if m.config.EnableGPUScheduling {
		m.applyGPUScheduling(workflow, template)
	}

	// Submit to Kubernetes
	if err := m.k8sClient.Create(ctx, workflow); err != nil {
		return nil, fmt.Errorf("failed to create workflow: %w", err)
	}

	status := &WorkflowStatus{
		Name:         name,
		Namespace:    m.namespace,
		TemplateName: template.Name,
		Phase:        "Pending",
		StartedAt:    time.Now(),
		Parameters:   req.Parameters,
	}

	m.workflowMu.Lock()
	m.workflows[name] = status
	m.workflowMu.Unlock()

	// Fire event
	m.fireEvent(&WorkflowEvent{
		Type:         "started",
		WorkflowName: name,
		Namespace:    m.namespace,
		Phase:        "Pending",
		Timestamp:    time.Now(),
	})

	return status, nil
}

// SubmitWorkflowRequest contains workflow submission info
type SubmitWorkflowRequest struct {
	Name         string
	TemplateName string
	Parameters   map[string]string
	Labels       map[string]string
}

func (m *ArgoWorkflowManager) validateParameters(template *WorkflowTemplate, params map[string]string) error {
	for _, param := range template.Parameters {
		if param.Required {
			if _, ok := params[param.Name]; !ok {
				if param.Default == nil {
					return fmt.Errorf("required parameter missing: %s", param.Name)
				}
			}
		}
	}
	return nil
}

func (m *ArgoWorkflowManager) buildWorkflowSpec(template *WorkflowTemplate, name string, params map[string]string) *unstructured.Unstructured {
	// Build parameters
	arguments := make([]interface{}, 0)
	for _, p := range template.Parameters {
		value := params[p.Name]
		if value == "" && p.Default != nil {
			value = fmt.Sprintf("%v", p.Default)
		}
		arguments = append(arguments, map[string]interface{}{
			"name":  p.Name,
			"value": value,
		})
	}

	// Build templates
	templates := make([]interface{}, 0)
	for _, t := range template.Templates {
		templates = append(templates, m.buildTemplateSpec(t))
	}

	// Build spec
	spec := map[string]interface{}{
		"entrypoint":          template.Templates[0].Name,
		"serviceAccountName":  m.config.ServiceAccount,
		"arguments": map[string]interface{}{
			"parameters": arguments,
		},
		"templates": templates,
	}

	// Add DAG if present
	if template.DAG != nil {
		dagTemplate := m.buildDAGTemplate(template.DAG)
		templates = append(templates, dagTemplate)
		spec["entrypoint"] = "dag"
	}

	// Add parallelism
	if m.config.MaxParallelPods > 0 {
		spec["parallelism"] = int64(m.config.MaxParallelPods)
	}

	workflow := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "Workflow",
			"metadata": map[string]interface{}{
				"name":        name,
				"namespace":   m.namespace,
				"labels":      template.Labels,
				"annotations": template.Annotations,
			},
			"spec": spec,
		},
	}

	return workflow
}

func (m *ArgoWorkflowManager) buildTemplateSpec(t StepTemplate) map[string]interface{} {
	spec := map[string]interface{}{
		"name": t.Name,
	}

	if t.Container != nil {
		container := map[string]interface{}{
			"image": t.Container.Image,
		}
		if len(t.Container.Command) > 0 {
			container["command"] = t.Container.Command
		}
		if len(t.Container.Args) > 0 {
			container["args"] = t.Container.Args
		}
		if t.Container.WorkingDir != "" {
			container["workingDir"] = t.Container.WorkingDir
		}

		// Resources
		resources := map[string]interface{}{}
		if len(t.Container.Resources.Limits) > 0 {
			resources["limits"] = t.Container.Resources.Limits
		}
		if len(t.Container.Resources.Requests) > 0 {
			resources["requests"] = t.Container.Resources.Requests
		}
		if len(resources) > 0 {
			container["resources"] = resources
		}

		spec["container"] = container
	}

	if t.Script != nil {
		spec["script"] = map[string]interface{}{
			"image":   t.Script.Image,
			"command": t.Script.Command,
			"source":  t.Script.Source,
		}
	}

	// GPU spec
	if t.GPU != nil && t.GPU.Count > 0 {
		gpuType := t.GPU.Type
		if gpuType == "" {
			gpuType = m.config.DefaultGPUType
		}

		container := spec["container"].(map[string]interface{})
		resources := container["resources"].(map[string]interface{})
		limits := resources["limits"].(map[string]interface{})
		limits[gpuType] = fmt.Sprintf("%d", t.GPU.Count)
	}

	// Retries
	if t.Retries > 0 {
		spec["retryStrategy"] = map[string]interface{}{
			"limit": int64(t.Retries),
		}
	}

	// Timeout
	if t.Timeout != "" {
		spec["activeDeadlineSeconds"] = t.Timeout
	}

	// Node selector
	if len(t.NodeSelector) > 0 {
		spec["nodeSelector"] = t.NodeSelector
	}

	return spec
}

func (m *ArgoWorkflowManager) buildDAGTemplate(dag *DAGTemplate) map[string]interface{} {
	tasks := make([]interface{}, 0)
	for _, task := range dag.Tasks {
		t := map[string]interface{}{
			"name":     task.Name,
			"template": task.Template,
		}
		if len(task.Dependencies) > 0 {
			t["dependencies"] = task.Dependencies
		}
		if task.When != "" {
			t["when"] = task.When
		}
		if task.Arguments != nil {
			args := map[string]interface{}{}
			if len(task.Arguments.Parameters) > 0 {
				params := make([]interface{}, 0)
				for _, p := range task.Arguments.Parameters {
					params = append(params, map[string]interface{}{
						"name":  p.Name,
						"value": p.Value,
					})
				}
				args["parameters"] = params
			}
			t["arguments"] = args
		}
		tasks = append(tasks, t)
	}

	return map[string]interface{}{
		"name": "dag",
		"dag": map[string]interface{}{
			"tasks": tasks,
		},
	}
}

func (m *ArgoWorkflowManager) applyGPUScheduling(workflow *unstructured.Unstructured, template *WorkflowTemplate) {
	// Add Kueue/Volcano annotations for GPU scheduling
	annotations := workflow.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}

	// Count total GPUs needed
	totalGPUs := 0
	for _, t := range template.Templates {
		if t.GPU != nil {
			totalGPUs += t.GPU.Count
		}
	}

	if totalGPUs > 0 {
		annotations["kueue.x-k8s.io/queue-name"] = "gpu-queue"
		annotations["scheduling.volcano.sh/group-name"] = workflow.GetName()
	}

	workflow.SetAnnotations(annotations)
}

// GetWorkflowStatus gets workflow status
func (m *ArgoWorkflowManager) GetWorkflowStatus(ctx context.Context, name string) (*WorkflowStatus, error) {
	// Get from cache first
	m.workflowMu.RLock()
	status, ok := m.workflows[name]
	m.workflowMu.RUnlock()

	if ok {
		return status, nil
	}

	// Fetch from Kubernetes
	workflow := &unstructured.Unstructured{}
	workflow.SetAPIVersion("argoproj.io/v1alpha1")
	workflow.SetKind("Workflow")

	key := client.ObjectKey{Namespace: m.namespace, Name: name}
	if err := m.k8sClient.Get(ctx, key, workflow); err != nil {
		return nil, fmt.Errorf("workflow not found: %s", name)
	}

	return m.parseWorkflowStatus(workflow), nil
}

func (m *ArgoWorkflowManager) parseWorkflowStatus(workflow *unstructured.Unstructured) *WorkflowStatus {
	status := &WorkflowStatus{
		Name:      workflow.GetName(),
		Namespace: workflow.GetNamespace(),
		Phase:     "Unknown",
	}

	statusObj, found, _ := unstructured.NestedMap(workflow.Object, "status")
	if !found {
		return status
	}

	phase, _, _ := unstructured.NestedString(statusObj, "phase")
	status.Phase = phase

	message, _, _ := unstructured.NestedString(statusObj, "message")
	status.Message = message

	progress, _, _ := unstructured.NestedString(statusObj, "progress")
	status.Progress = progress

	startedAt, found, _ := unstructured.NestedString(statusObj, "startedAt")
	if found {
		if t, err := time.Parse(time.RFC3339, startedAt); err == nil {
			status.StartedAt = t
		}
	}

	finishedAt, found, _ := unstructured.NestedString(statusObj, "finishedAt")
	if found {
		if t, err := time.Parse(time.RFC3339, finishedAt); err == nil {
			status.FinishedAt = &t
		}
	}

	return status
}

// CancelWorkflow cancels a running workflow
func (m *ArgoWorkflowManager) CancelWorkflow(ctx context.Context, name string) error {
	// Patch workflow to terminate
	workflow := &unstructured.Unstructured{}
	workflow.SetAPIVersion("argoproj.io/v1alpha1")
	workflow.SetKind("Workflow")
	workflow.SetName(name)
	workflow.SetNamespace(m.namespace)

	patch := []byte(`{"spec":{"shutdown":"Terminate"}}`)

	if err := m.k8sClient.Patch(ctx, workflow, client.RawPatch(
		"application/merge-patch+json", patch)); err != nil {
		return fmt.Errorf("failed to cancel workflow: %w", err)
	}

	m.workflowMu.Lock()
	if status, ok := m.workflows[name]; ok {
		status.Phase = "Terminated"
	}
	m.workflowMu.Unlock()

	return nil
}

// DeleteWorkflow deletes a workflow
func (m *ArgoWorkflowManager) DeleteWorkflow(ctx context.Context, name string) error {
	workflow := &unstructured.Unstructured{}
	workflow.SetAPIVersion("argoproj.io/v1alpha1")
	workflow.SetKind("Workflow")
	workflow.SetName(name)
	workflow.SetNamespace(m.namespace)

	if err := m.k8sClient.Delete(ctx, workflow); err != nil {
		return fmt.Errorf("failed to delete workflow: %w", err)
	}

	m.workflowMu.Lock()
	delete(m.workflows, name)
	m.workflowMu.Unlock()

	return nil
}

// ListWorkflows lists workflows
func (m *ArgoWorkflowManager) ListWorkflows(ctx context.Context, filter *WorkflowFilter) ([]*WorkflowStatus, error) {
	list := &unstructured.UnstructuredList{}
	list.SetAPIVersion("argoproj.io/v1alpha1")
	list.SetKind("WorkflowList")

	opts := []client.ListOption{client.InNamespace(m.namespace)}
	if filter != nil && len(filter.Labels) > 0 {
		opts = append(opts, client.MatchingLabels(filter.Labels))
	}

	if err := m.k8sClient.List(ctx, list, opts...); err != nil {
		return nil, fmt.Errorf("failed to list workflows: %w", err)
	}

	var results []*WorkflowStatus
	for _, item := range list.Items {
		status := m.parseWorkflowStatus(&item)

		// Apply filters
		if filter != nil {
			if filter.Phase != "" && status.Phase != filter.Phase {
				continue
			}
		}

		results = append(results, status)
	}

	return results, nil
}

// WorkflowFilter for listing workflows
type WorkflowFilter struct {
	Phase  string
	Labels map[string]string
}

// OnWorkflowEvent registers an event handler
func (m *ArgoWorkflowManager) OnWorkflowEvent(handler WorkflowEventHandler) {
	m.eventHandlers = append(m.eventHandlers, handler)
}

func (m *ArgoWorkflowManager) fireEvent(event *WorkflowEvent) {
	for _, handler := range m.eventHandlers {
		go handler(event)
	}
}

func (m *ArgoWorkflowManager) watchWorkflows() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			m.syncWorkflowStatuses()
		}
	}
}

func (m *ArgoWorkflowManager) syncWorkflowStatuses() {
	ctx := context.Background()

	m.workflowMu.RLock()
	names := make([]string, 0, len(m.workflows))
	for name := range m.workflows {
		names = append(names, name)
	}
	m.workflowMu.RUnlock()

	for _, name := range names {
		status, err := m.GetWorkflowStatus(ctx, name)
		if err != nil {
			continue
		}

		m.workflowMu.Lock()
		oldStatus := m.workflows[name]
		if oldStatus != nil && oldStatus.Phase != status.Phase {
			// Fire event on phase change
			m.fireEvent(&WorkflowEvent{
				Type:         "phase_changed",
				WorkflowName: name,
				Namespace:    m.namespace,
				Phase:        status.Phase,
				Timestamp:    time.Now(),
			})
		}
		m.workflows[name] = status
		m.workflowMu.Unlock()
	}
}

// ============================================================================
// BUILT-IN TEMPLATES
// ============================================================================

func (m *ArgoWorkflowManager) registerBuiltInTemplates() {
	// Training pipeline template
	m.RegisterTemplate(&WorkflowTemplate{
		Name:        "distributed-training",
		Description: "Distributed training pipeline with data prep, training, and evaluation",
		Category:    "training",
		Version:     "1.0.0",
		Parameters: []TemplateParameter{
			{Name: "model_name", Type: "string", Required: true},
			{Name: "dataset_path", Type: "string", Required: true},
			{Name: "epochs", Type: "number", Default: 10},
			{Name: "batch_size", Type: "number", Default: 32},
			{Name: "learning_rate", Type: "number", Default: 0.001},
			{Name: "num_gpus", Type: "number", Default: 8},
		},
		Templates: []StepTemplate{
			{
				Name: "data-prep",
				Container: &ContainerSpec{
					Image:   "python:3.10",
					Command: []string{"python", "-c"},
					Args:    []string{"print('Data preparation')"},
				},
			},
			{
				Name: "train",
				Container: &ContainerSpec{
					Image:   "nvcr.io/nvidia/pytorch:24.01-py3",
					Command: []string{"torchrun"},
					Args:    []string{"--nproc_per_node={{inputs.parameters.num_gpus}}", "train.py"},
				},
				GPU: &GPUSpec{Count: 8, Type: "nvidia.com/gpu"},
			},
			{
				Name: "evaluate",
				Container: &ContainerSpec{
					Image:   "nvcr.io/nvidia/pytorch:24.01-py3",
					Command: []string{"python", "evaluate.py"},
				},
				GPU: &GPUSpec{Count: 1},
			},
		},
		DAG: &DAGTemplate{
			Tasks: []DAGTask{
				{Name: "prep", Template: "data-prep"},
				{Name: "train", Template: "train", Dependencies: []string{"prep"}},
				{Name: "eval", Template: "evaluate", Dependencies: []string{"train"}},
			},
		},
	})

	// Hyperparameter tuning template
	m.RegisterTemplate(&WorkflowTemplate{
		Name:        "hyperparameter-tuning",
		Description: "Hyperparameter sweep with parallel trials",
		Category:    "training",
		Version:     "1.0.0",
		Parameters: []TemplateParameter{
			{Name: "model_name", Type: "string", Required: true},
			{Name: "search_space", Type: "json", Required: true},
			{Name: "num_trials", Type: "number", Default: 10},
			{Name: "max_parallel", Type: "number", Default: 5},
		},
		Templates: []StepTemplate{
			{
				Name: "generate-trials",
				Script: &ScriptSpec{
					Image:   "python:3.10",
					Command: []string{"python"},
					Source:  "# Generate trial configurations\nimport json\nprint(json.dumps([{'lr': 0.001}, {'lr': 0.01}]))",
				},
			},
			{
				Name: "run-trial",
				Container: &ContainerSpec{
					Image: "nvcr.io/nvidia/pytorch:24.01-py3",
					Args:  []string{"--config={{inputs.parameters.config}}"},
				},
				GPU: &GPUSpec{Count: 1},
			},
			{
				Name: "aggregate-results",
				Script: &ScriptSpec{
					Image:   "python:3.10",
					Command: []string{"python"},
					Source:  "# Aggregate and select best\nprint('Best trial: ...')",
				},
			},
		},
	})

	// Data processing pipeline
	m.RegisterTemplate(&WorkflowTemplate{
		Name:        "data-pipeline",
		Description: "Data processing pipeline with ETL steps",
		Category:    "data",
		Version:     "1.0.0",
		Parameters: []TemplateParameter{
			{Name: "input_path", Type: "string", Required: true},
			{Name: "output_path", Type: "string", Required: true},
			{Name: "format", Type: "string", Default: "parquet"},
		},
		Templates: []StepTemplate{
			{
				Name: "extract",
				Container: &ContainerSpec{
					Image: "python:3.10",
					Args:  []string{"extract.py", "--input={{inputs.parameters.input_path}}"},
				},
			},
			{
				Name: "transform",
				Container: &ContainerSpec{
					Image: "python:3.10",
					Args:  []string{"transform.py"},
				},
			},
			{
				Name: "load",
				Container: &ContainerSpec{
					Image: "python:3.10",
					Args:  []string{"load.py", "--output={{inputs.parameters.output_path}}"},
				},
			},
		},
		DAG: &DAGTemplate{
			Tasks: []DAGTask{
				{Name: "extract", Template: "extract"},
				{Name: "transform", Template: "transform", Dependencies: []string{"extract"}},
				{Name: "load", Template: "load", Dependencies: []string{"transform"}},
			},
		},
	})

	// Model inference batch
	m.RegisterTemplate(&WorkflowTemplate{
		Name:        "batch-inference",
		Description: "Batch inference processing",
		Category:    "inference",
		Version:     "1.0.0",
		Parameters: []TemplateParameter{
			{Name: "model_path", Type: "string", Required: true},
			{Name: "input_path", Type: "string", Required: true},
			{Name: "output_path", Type: "string", Required: true},
			{Name: "batch_size", Type: "number", Default: 32},
		},
		Templates: []StepTemplate{
			{
				Name: "load-model",
				Container: &ContainerSpec{
					Image: "nvcr.io/nvidia/pytorch:24.01-py3",
					Args:  []string{"--model={{inputs.parameters.model_path}}"},
				},
				GPU: &GPUSpec{Count: 1},
			},
			{
				Name: "inference",
				Container: &ContainerSpec{
					Image: "nvcr.io/nvidia/pytorch:24.01-py3",
					Args:  []string{"inference.py", "--batch={{inputs.parameters.batch_size}}"},
				},
				GPU: &GPUSpec{Count: 1},
			},
		},
	})
}

// ============================================================================
// CRON WORKFLOWS
// ============================================================================

// CronWorkflow represents a scheduled workflow
type CronWorkflow struct {
	Name           string
	Schedule       string // Cron expression
	TemplateName   string
	Parameters     map[string]string
	Timezone       string
	Suspend        bool
	ConcurrencyPolicy string // Allow, Forbid, Replace
}

// CreateCronWorkflow creates a cron workflow
func (m *ArgoWorkflowManager) CreateCronWorkflow(ctx context.Context, cron *CronWorkflow) error {
	template, err := m.GetTemplate(cron.TemplateName)
	if err != nil {
		return err
	}

	// Build workflow spec
	workflowSpec := m.buildWorkflowSpec(template, cron.Name, cron.Parameters)

	cronWorkflow := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "argoproj.io/v1alpha1",
			"kind":       "CronWorkflow",
			"metadata": map[string]interface{}{
				"name":      cron.Name,
				"namespace": m.namespace,
			},
			"spec": map[string]interface{}{
				"schedule":          cron.Schedule,
				"timezone":          cron.Timezone,
				"suspend":           cron.Suspend,
				"concurrencyPolicy": cron.ConcurrencyPolicy,
				"workflowSpec":      workflowSpec.Object["spec"],
			},
		},
	}

	return m.k8sClient.Create(ctx, cronWorkflow)
}

// ============================================================================
// UTILITY FUNCTIONS
// ============================================================================

// SerializeTemplate serializes a template to JSON
func SerializeTemplate(template *WorkflowTemplate) ([]byte, error) {
	return json.Marshal(template)
}

// DeserializeTemplate deserializes a template from JSON
func DeserializeTemplate(data []byte) (*WorkflowTemplate, error) {
	var template WorkflowTemplate
	err := json.Unmarshal(data, &template)
	return &template, err
}

// ValidateWorkflowTemplate validates a workflow template
func ValidateWorkflowTemplate(template *WorkflowTemplate) error {
	if template.Name == "" {
		return fmt.Errorf("template name is required")
	}
	if len(template.Templates) == 0 && template.DAG == nil {
		return fmt.Errorf("template must have at least one step or DAG")
	}

	// Validate DAG references
	if template.DAG != nil {
		templateNames := make(map[string]bool)
		for _, t := range template.Templates {
			templateNames[t.Name] = true
		}

		for _, task := range template.DAG.Tasks {
			if !templateNames[task.Template] {
				return fmt.Errorf("DAG task %s references unknown template %s", task.Name, task.Template)
			}
		}
	}

	return nil
}

// EscapeArgoParameter escapes a parameter value for Argo
func EscapeArgoParameter(value string) string {
	// Escape special characters
	value = strings.ReplaceAll(value, "{{", "\\{\\{")
	value = strings.ReplaceAll(value, "}}", "\\}\\}")
	return value
}
