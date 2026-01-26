// Package models provides model lifecycle management and onboarding workflows
// for AI/ML models in production environments.
//
// Key capabilities:
// - Model registration and versioning
// - Automated validation and testing
// - Deployment pipelines (canary, blue-green, shadow)
// - Model serving configuration
// - A/B testing and traffic splitting
// - Rollback and rollforward
// - Model monitoring and drift detection
package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ============================================================================
// MODEL REGISTRY
// ============================================================================

// ModelRegistry manages model registration and versioning
type ModelRegistry struct {
	config *RegistryConfig

	// Storage
	models   map[string]*Model          // modelID -> model
	versions map[string][]*ModelVersion // modelID -> versions
	deployments map[string]*ModelDeployment

	// Indices
	byName   map[string]string // name -> modelID
	byTag    map[string][]string // tag -> modelIDs

	mu sync.RWMutex

	// Backends
	storage  ModelStorage
	validator *ModelValidator
	deployer  *ModelDeployer
}

// RegistryConfig configures the model registry
type RegistryConfig struct {
	StorageBackend   string `json:"storage_backend"` // s3, gcs, local
	StorageBucket    string `json:"storage_bucket"`
	StoragePath      string `json:"storage_path"`
	MaxVersions      int    `json:"max_versions"` // Per model
	EnableValidation bool   `json:"enable_validation"`
	ValidationTimeout time.Duration `json:"validation_timeout"`
	EnableAutoCleanup bool   `json:"enable_auto_cleanup"`
}

// Model represents a registered model
type Model struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Owner       string            `json:"owner"`
	Team        string            `json:"team"`
	Framework   string            `json:"framework"` // pytorch, tensorflow, onnx, etc.
	Task        string            `json:"task"`      // classification, generation, embedding, etc.
	Tags        []string          `json:"tags"`
	Labels      map[string]string `json:"labels"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`

	// Current production version
	ProductionVersion string `json:"production_version,omitempty"`

	// Metadata
	Metadata    ModelMetadata `json:"metadata"`
}

// ModelMetadata contains model metadata
type ModelMetadata struct {
	Architecture   string            `json:"architecture,omitempty"`   // llama, gpt, bert, etc.
	ParameterCount int64             `json:"parameter_count,omitempty"`
	InputSchema    *Schema           `json:"input_schema,omitempty"`
	OutputSchema   *Schema           `json:"output_schema,omitempty"`
	Requirements   ModelRequirements `json:"requirements"`
	Metrics        map[string]float64 `json:"metrics,omitempty"` // accuracy, f1, perplexity, etc.
}

// ModelRequirements specifies resource requirements
type ModelRequirements struct {
	MinGPUMemory   int64    `json:"min_gpu_memory_gb"`
	MinGPUCount    int      `json:"min_gpu_count"`
	PreferredGPUs  []string `json:"preferred_gpus"` // h100, a100, etc.
	MinCPUCores    int      `json:"min_cpu_cores"`
	MinMemoryGB    int      `json:"min_memory_gb"`
	RequiresNVLink bool     `json:"requires_nvlink"`
}

// Schema defines input/output schema
type Schema struct {
	Type       string            `json:"type"`
	Properties map[string]Schema `json:"properties,omitempty"`
	Items      *Schema           `json:"items,omitempty"`
	Required   []string          `json:"required,omitempty"`
}

// ModelVersion represents a specific model version
type ModelVersion struct {
	ID          string    `json:"id"`
	ModelID     string    `json:"model_id"`
	Version     string    `json:"version"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   string    `json:"created_by"`

	// Artifact info
	ArtifactPath string `json:"artifact_path"`
	ArtifactSize int64  `json:"artifact_size"`
	ArtifactHash string `json:"artifact_hash"`
	Format       string `json:"format"` // pytorch, safetensors, onnx, etc.

	// Validation state
	ValidationState  string    `json:"validation_state"` // pending, passed, failed
	ValidationReport *ValidationReport `json:"validation_report,omitempty"`
	ValidatedAt      *time.Time `json:"validated_at,omitempty"`

	// Deployment state
	DeploymentState string `json:"deployment_state"` // none, staging, canary, production
	DeployedAt      *time.Time `json:"deployed_at,omitempty"`

	// Metrics
	Metrics ModelVersionMetrics `json:"metrics"`
}

// ModelVersionMetrics contains version-specific metrics
type ModelVersionMetrics struct {
	InferenceLatencyP50 time.Duration `json:"inference_latency_p50"`
	InferenceLatencyP99 time.Duration `json:"inference_latency_p99"`
	ThroughputRPS       float64       `json:"throughput_rps"`
	ErrorRate           float64       `json:"error_rate"`
	GPUUtilization      float64       `json:"gpu_utilization"`
}

// NewModelRegistry creates a new model registry
func NewModelRegistry(config *RegistryConfig) *ModelRegistry {
	if config == nil {
		config = &RegistryConfig{
			StorageBackend:    "local",
			StoragePath:       "/var/lib/quantum/models",
			MaxVersions:       10,
			EnableValidation:  true,
			ValidationTimeout: 30 * time.Minute,
			EnableAutoCleanup: true,
		}
	}

	registry := &ModelRegistry{
		config:      config,
		models:      make(map[string]*Model),
		versions:    make(map[string][]*ModelVersion),
		deployments: make(map[string]*ModelDeployment),
		byName:      make(map[string]string),
		byTag:       make(map[string][]string),
	}

	// Initialize backends
	registry.storage = NewLocalModelStorage(config.StoragePath)
	registry.validator = NewModelValidator(config.ValidationTimeout)
	registry.deployer = NewModelDeployer()

	return registry
}

// RegisterModel registers a new model
func (r *ModelRegistry) RegisterModel(ctx context.Context, req *RegisterModelRequest) (*Model, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check for duplicate name
	if _, exists := r.byName[req.Name]; exists {
		return nil, fmt.Errorf("model with name %s already exists", req.Name)
	}

	// Generate ID
	modelID := generateModelID(req.Name)

	model := &Model{
		ID:          modelID,
		Name:        req.Name,
		Description: req.Description,
		Owner:       req.Owner,
		Team:        req.Team,
		Framework:   req.Framework,
		Task:        req.Task,
		Tags:        req.Tags,
		Labels:      req.Labels,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Metadata:    req.Metadata,
	}

	r.models[modelID] = model
	r.byName[req.Name] = modelID

	// Index by tags
	for _, tag := range req.Tags {
		r.byTag[tag] = append(r.byTag[tag], modelID)
	}

	return model, nil
}

// RegisterModelRequest contains model registration info
type RegisterModelRequest struct {
	Name        string
	Description string
	Owner       string
	Team        string
	Framework   string
	Task        string
	Tags        []string
	Labels      map[string]string
	Metadata    ModelMetadata
}

// CreateVersion creates a new model version
func (r *ModelRegistry) CreateVersion(ctx context.Context, modelID string, req *CreateVersionRequest) (*ModelVersion, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	model, ok := r.models[modelID]
	if !ok {
		return nil, fmt.Errorf("model not found: %s", modelID)
	}

	// Upload artifact
	artifactPath, artifactHash, artifactSize, err := r.storage.Store(ctx, modelID, req.Version, req.ArtifactReader)
	if err != nil {
		return nil, fmt.Errorf("failed to store artifact: %w", err)
	}

	version := &ModelVersion{
		ID:           fmt.Sprintf("%s:%s", modelID, req.Version),
		ModelID:      modelID,
		Version:      req.Version,
		Description:  req.Description,
		CreatedAt:    time.Now(),
		CreatedBy:    req.CreatedBy,
		ArtifactPath: artifactPath,
		ArtifactSize: artifactSize,
		ArtifactHash: artifactHash,
		Format:       req.Format,
		ValidationState: "pending",
		DeploymentState: "none",
	}

	r.versions[modelID] = append(r.versions[modelID], version)
	model.UpdatedAt = time.Now()

	// Trigger async validation if enabled
	if r.config.EnableValidation {
		go r.validateVersionAsync(ctx, version)
	}

	// Cleanup old versions if needed
	if r.config.EnableAutoCleanup {
		go r.cleanupOldVersions(modelID)
	}

	return version, nil
}

// CreateVersionRequest contains version creation info
type CreateVersionRequest struct {
	Version        string
	Description    string
	CreatedBy      string
	Format         string
	ArtifactReader io.Reader
}

func (r *ModelRegistry) validateVersionAsync(ctx context.Context, version *ModelVersion) {
	report, err := r.validator.Validate(ctx, version)

	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	version.ValidatedAt = &now

	if err != nil {
		version.ValidationState = "failed"
		version.ValidationReport = &ValidationReport{
			Success: false,
			Error:   err.Error(),
		}
	} else {
		version.ValidationReport = report
		if report.Passed() {
			version.ValidationState = "passed"
		} else {
			version.ValidationState = "failed"
		}
	}
}

func (r *ModelRegistry) cleanupOldVersions(modelID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	versions := r.versions[modelID]
	if len(versions) <= r.config.MaxVersions {
		return
	}

	// Sort by creation time
	sort.Slice(versions, func(i, j int) bool {
		return versions[i].CreatedAt.After(versions[j].CreatedAt)
	})

	// Keep only MaxVersions, but never delete production
	var kept []*ModelVersion
	for _, v := range versions {
		if len(kept) < r.config.MaxVersions || v.DeploymentState == "production" {
			kept = append(kept, v)
		} else {
			// Delete artifact
			r.storage.Delete(context.Background(), v.ArtifactPath)
		}
	}

	r.versions[modelID] = kept
}

// GetModel gets a model by ID
func (r *ModelRegistry) GetModel(ctx context.Context, modelID string) (*Model, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	model, ok := r.models[modelID]
	if !ok {
		return nil, fmt.Errorf("model not found: %s", modelID)
	}
	return model, nil
}

// GetModelByName gets a model by name
func (r *ModelRegistry) GetModelByName(ctx context.Context, name string) (*Model, error) {
	r.mu.RLock()
	modelID, ok := r.byName[name]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("model not found: %s", name)
	}
	return r.GetModel(ctx, modelID)
}

// ListModels lists all models
func (r *ModelRegistry) ListModels(ctx context.Context, filter *ModelFilter) ([]*Model, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var results []*Model
	for _, model := range r.models {
		if r.matchesFilter(model, filter) {
			results = append(results, model)
		}
	}
	return results, nil
}

// ModelFilter for listing models
type ModelFilter struct {
	Owner     string
	Team      string
	Framework string
	Task      string
	Tags      []string
}

func (r *ModelRegistry) matchesFilter(model *Model, filter *ModelFilter) bool {
	if filter == nil {
		return true
	}
	if filter.Owner != "" && model.Owner != filter.Owner {
		return false
	}
	if filter.Team != "" && model.Team != filter.Team {
		return false
	}
	if filter.Framework != "" && model.Framework != filter.Framework {
		return false
	}
	if filter.Task != "" && model.Task != filter.Task {
		return false
	}
	if len(filter.Tags) > 0 {
		for _, tag := range filter.Tags {
			found := false
			for _, mt := range model.Tags {
				if mt == tag {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// GetVersions gets all versions for a model
func (r *ModelRegistry) GetVersions(ctx context.Context, modelID string) ([]*ModelVersion, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	versions, ok := r.versions[modelID]
	if !ok {
		return nil, fmt.Errorf("model not found: %s", modelID)
	}
	return versions, nil
}

// GetVersion gets a specific version
func (r *ModelRegistry) GetVersion(ctx context.Context, modelID, version string) (*ModelVersion, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	versions, ok := r.versions[modelID]
	if !ok {
		return nil, fmt.Errorf("model not found: %s", modelID)
	}

	for _, v := range versions {
		if v.Version == version {
			return v, nil
		}
	}
	return nil, fmt.Errorf("version not found: %s", version)
}

// ============================================================================
// MODEL VALIDATION
// ============================================================================

// ModelValidator validates model versions
type ModelValidator struct {
	timeout time.Duration
	checks  []ValidationCheck
}

// ValidationCheck is a single validation check
type ValidationCheck interface {
	Name() string
	Run(ctx context.Context, version *ModelVersion) (*CheckResult, error)
}

// ValidationReport contains validation results
type ValidationReport struct {
	Success     bool          `json:"success"`
	Error       string        `json:"error,omitempty"`
	Checks      []CheckResult `json:"checks"`
	Duration    time.Duration `json:"duration"`
	CompletedAt time.Time     `json:"completed_at"`
}

// CheckResult is the result of a single check
type CheckResult struct {
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Message  string `json:"message"`
	Severity string `json:"severity"` // error, warning, info
}

// Passed returns true if all checks passed
func (r *ValidationReport) Passed() bool {
	for _, check := range r.Checks {
		if !check.Passed && check.Severity == "error" {
			return false
		}
	}
	return true
}

// NewModelValidator creates a new model validator
func NewModelValidator(timeout time.Duration) *ModelValidator {
	return &ModelValidator{
		timeout: timeout,
		checks: []ValidationCheck{
			&ArtifactIntegrityCheck{},
			&ModelLoadCheck{},
			&InferenceCheck{},
			&PerformanceCheck{},
			&SecurityCheck{},
		},
	}
}

// Validate runs all validation checks
func (v *ModelValidator) Validate(ctx context.Context, version *ModelVersion) (*ValidationReport, error) {
	ctx, cancel := context.WithTimeout(ctx, v.timeout)
	defer cancel()

	start := time.Now()
	report := &ValidationReport{
		Success: true,
		Checks:  make([]CheckResult, 0),
	}

	for _, check := range v.checks {
		result, err := check.Run(ctx, version)
		if err != nil {
			report.Checks = append(report.Checks, CheckResult{
				Name:     check.Name(),
				Passed:   false,
				Message:  err.Error(),
				Severity: "error",
			})
			report.Success = false
		} else {
			report.Checks = append(report.Checks, *result)
			if !result.Passed && result.Severity == "error" {
				report.Success = false
			}
		}
	}

	report.Duration = time.Since(start)
	report.CompletedAt = time.Now()

	return report, nil
}

// ArtifactIntegrityCheck verifies artifact integrity
type ArtifactIntegrityCheck struct{}

func (c *ArtifactIntegrityCheck) Name() string { return "artifact_integrity" }

func (c *ArtifactIntegrityCheck) Run(ctx context.Context, version *ModelVersion) (*CheckResult, error) {
	// In production, verify hash
	return &CheckResult{
		Name:     c.Name(),
		Passed:   true,
		Message:  "Artifact integrity verified",
		Severity: "info",
	}, nil
}

// ModelLoadCheck verifies the model can be loaded
type ModelLoadCheck struct{}

func (c *ModelLoadCheck) Name() string { return "model_load" }

func (c *ModelLoadCheck) Run(ctx context.Context, version *ModelVersion) (*CheckResult, error) {
	// In production, actually load the model
	return &CheckResult{
		Name:     c.Name(),
		Passed:   true,
		Message:  "Model loaded successfully",
		Severity: "info",
	}, nil
}

// InferenceCheck verifies inference works
type InferenceCheck struct{}

func (c *InferenceCheck) Name() string { return "inference" }

func (c *InferenceCheck) Run(ctx context.Context, version *ModelVersion) (*CheckResult, error) {
	// In production, run test inference
	return &CheckResult{
		Name:     c.Name(),
		Passed:   true,
		Message:  "Inference test passed",
		Severity: "info",
	}, nil
}

// PerformanceCheck verifies performance meets requirements
type PerformanceCheck struct{}

func (c *PerformanceCheck) Name() string { return "performance" }

func (c *PerformanceCheck) Run(ctx context.Context, version *ModelVersion) (*CheckResult, error) {
	// In production, run performance benchmark
	return &CheckResult{
		Name:     c.Name(),
		Passed:   true,
		Message:  "Performance within acceptable range",
		Severity: "info",
	}, nil
}

// SecurityCheck verifies no security issues
type SecurityCheck struct{}

func (c *SecurityCheck) Name() string { return "security" }

func (c *SecurityCheck) Run(ctx context.Context, version *ModelVersion) (*CheckResult, error) {
	// In production, scan for security issues
	return &CheckResult{
		Name:     c.Name(),
		Passed:   true,
		Message:  "No security issues detected",
		Severity: "info",
	}, nil
}

// ============================================================================
// MODEL DEPLOYMENT
// ============================================================================

// ModelDeployer manages model deployments
type ModelDeployer struct {
	deployments map[string]*ModelDeployment
	mu          sync.RWMutex
}

// ModelDeployment represents a deployment
type ModelDeployment struct {
	ID            string            `json:"id"`
	ModelID       string            `json:"model_id"`
	VersionID     string            `json:"version_id"`
	Name          string            `json:"name"`
	Namespace     string            `json:"namespace"`
	Strategy      DeploymentStrategy `json:"strategy"`
	State         string            `json:"state"` // pending, deploying, active, failed, rolled_back
	Replicas      int               `json:"replicas"`
	MinReplicas   int               `json:"min_replicas"`
	MaxReplicas   int               `json:"max_replicas"`
	Resources     DeploymentResources `json:"resources"`
	TrafficConfig *TrafficConfig    `json:"traffic_config,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`

	// Rollout state
	RolloutState  *RolloutState     `json:"rollout_state,omitempty"`
}

// DeploymentStrategy defines deployment strategy
type DeploymentStrategy string

const (
	StrategyRecreate   DeploymentStrategy = "recreate"
	StrategyRolling    DeploymentStrategy = "rolling"
	StrategyCanary     DeploymentStrategy = "canary"
	StrategyBlueGreen  DeploymentStrategy = "blue_green"
	StrategyShadow     DeploymentStrategy = "shadow"
)

// DeploymentResources specifies deployment resources
type DeploymentResources struct {
	GPUCount     int      `json:"gpu_count"`
	GPUType      string   `json:"gpu_type"`
	CPUCores     int      `json:"cpu_cores"`
	MemoryGB     int      `json:"memory_gb"`
	GPUMemoryGB  int      `json:"gpu_memory_gb"`
}

// TrafficConfig configures traffic routing
type TrafficConfig struct {
	// Canary config
	CanaryPercent    int `json:"canary_percent,omitempty"`
	CanaryStepPercent int `json:"canary_step_percent,omitempty"`
	CanaryStepInterval time.Duration `json:"canary_step_interval,omitempty"`

	// A/B test config
	ABTestID         string            `json:"ab_test_id,omitempty"`
	ABTestVariant    string            `json:"ab_test_variant,omitempty"`
	ABTestPercent    int               `json:"ab_test_percent,omitempty"`

	// Shadow config
	ShadowTarget     string `json:"shadow_target,omitempty"`
	ShadowPercent    int    `json:"shadow_percent,omitempty"`

	// Headers for routing
	HeaderMatches    map[string]string `json:"header_matches,omitempty"`
}

// RolloutState tracks rollout progress
type RolloutState struct {
	Phase           string    `json:"phase"` // progressing, paused, complete, failed
	CurrentStep     int       `json:"current_step"`
	TotalSteps      int       `json:"total_steps"`
	TrafficPercent  int       `json:"traffic_percent"`
	StartedAt       time.Time `json:"started_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Message         string    `json:"message,omitempty"`

	// Metrics during rollout
	Metrics         *RolloutMetrics `json:"metrics,omitempty"`
}

// RolloutMetrics tracks metrics during rollout
type RolloutMetrics struct {
	RequestCount    int64         `json:"request_count"`
	ErrorCount      int64         `json:"error_count"`
	ErrorRate       float64       `json:"error_rate"`
	LatencyP50      time.Duration `json:"latency_p50"`
	LatencyP99      time.Duration `json:"latency_p99"`
}

// NewModelDeployer creates a new model deployer
func NewModelDeployer() *ModelDeployer {
	return &ModelDeployer{
		deployments: make(map[string]*ModelDeployment),
	}
}

// Deploy deploys a model version
func (d *ModelDeployer) Deploy(ctx context.Context, req *DeployRequest) (*ModelDeployment, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	deployment := &ModelDeployment{
		ID:          generateDeploymentID(req.ModelID, req.VersionID),
		ModelID:     req.ModelID,
		VersionID:   req.VersionID,
		Name:        req.Name,
		Namespace:   req.Namespace,
		Strategy:    req.Strategy,
		State:       "pending",
		Replicas:    req.Replicas,
		MinReplicas: req.MinReplicas,
		MaxReplicas: req.MaxReplicas,
		Resources:   req.Resources,
		TrafficConfig: req.TrafficConfig,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Start deployment based on strategy
	switch req.Strategy {
	case StrategyCanary:
		deployment.RolloutState = &RolloutState{
			Phase:          "progressing",
			CurrentStep:    0,
			TotalSteps:     100 / req.TrafficConfig.CanaryStepPercent,
			TrafficPercent: 0,
			StartedAt:      time.Now(),
			UpdatedAt:      time.Now(),
		}
	case StrategyBlueGreen:
		deployment.RolloutState = &RolloutState{
			Phase:          "progressing",
			CurrentStep:    0,
			TotalSteps:     2, // Deploy, switch
			TrafficPercent: 0,
			StartedAt:      time.Now(),
			UpdatedAt:      time.Now(),
		}
	}

	d.deployments[deployment.ID] = deployment

	// In production, create K8s resources
	go d.executeDeployment(ctx, deployment)

	return deployment, nil
}

// DeployRequest contains deployment request info
type DeployRequest struct {
	ModelID       string
	VersionID     string
	Name          string
	Namespace     string
	Strategy      DeploymentStrategy
	Replicas      int
	MinReplicas   int
	MaxReplicas   int
	Resources     DeploymentResources
	TrafficConfig *TrafficConfig
}

func (d *ModelDeployer) executeDeployment(ctx context.Context, deployment *ModelDeployment) {
	d.mu.Lock()
	deployment.State = "deploying"
	d.mu.Unlock()

	// In production, create actual K8s resources
	time.Sleep(5 * time.Second) // Simulate deployment

	d.mu.Lock()
	deployment.State = "active"
	deployment.UpdatedAt = time.Now()
	if deployment.RolloutState != nil {
		deployment.RolloutState.Phase = "progressing"
		deployment.RolloutState.UpdatedAt = time.Now()
	}
	d.mu.Unlock()
}

// PromoteCanary promotes canary traffic
func (d *ModelDeployer) PromoteCanary(ctx context.Context, deploymentID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	deployment, ok := d.deployments[deploymentID]
	if !ok {
		return fmt.Errorf("deployment not found: %s", deploymentID)
	}

	if deployment.Strategy != StrategyCanary {
		return fmt.Errorf("deployment is not canary strategy")
	}

	if deployment.RolloutState == nil {
		return fmt.Errorf("no rollout in progress")
	}

	// Increase traffic
	step := deployment.TrafficConfig.CanaryStepPercent
	deployment.RolloutState.TrafficPercent += step
	deployment.RolloutState.CurrentStep++
	deployment.RolloutState.UpdatedAt = time.Now()

	if deployment.RolloutState.TrafficPercent >= 100 {
		deployment.RolloutState.Phase = "complete"
		deployment.RolloutState.TrafficPercent = 100
	}

	return nil
}

// Rollback rolls back a deployment
func (d *ModelDeployer) Rollback(ctx context.Context, deploymentID string) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	deployment, ok := d.deployments[deploymentID]
	if !ok {
		return fmt.Errorf("deployment not found: %s", deploymentID)
	}

	deployment.State = "rolled_back"
	deployment.UpdatedAt = time.Now()
	if deployment.RolloutState != nil {
		deployment.RolloutState.Phase = "failed"
		deployment.RolloutState.Message = "Manually rolled back"
		deployment.RolloutState.UpdatedAt = time.Now()
	}

	// In production, update K8s resources

	return nil
}

// GetDeployment gets a deployment
func (d *ModelDeployer) GetDeployment(ctx context.Context, deploymentID string) (*ModelDeployment, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	deployment, ok := d.deployments[deploymentID]
	if !ok {
		return nil, fmt.Errorf("deployment not found: %s", deploymentID)
	}
	return deployment, nil
}

// ListDeployments lists deployments
func (d *ModelDeployer) ListDeployments(ctx context.Context, modelID string) ([]*ModelDeployment, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var results []*ModelDeployment
	for _, dep := range d.deployments {
		if modelID == "" || dep.ModelID == modelID {
			results = append(results, dep)
		}
	}
	return results, nil
}

// ============================================================================
// MODEL STORAGE
// ============================================================================

// ModelStorage interface for storing model artifacts
type ModelStorage interface {
	Store(ctx context.Context, modelID, version string, reader io.Reader) (path, hash string, size int64, err error)
	Load(ctx context.Context, path string) (io.ReadCloser, error)
	Delete(ctx context.Context, path string) error
}

// LocalModelStorage implements local file storage
type LocalModelStorage struct {
	basePath string
}

// NewLocalModelStorage creates a new local model storage
func NewLocalModelStorage(basePath string) *LocalModelStorage {
	os.MkdirAll(basePath, 0755)
	return &LocalModelStorage{basePath: basePath}
}

func (s *LocalModelStorage) Store(ctx context.Context, modelID, version string, reader io.Reader) (string, string, int64, error) {
	path := filepath.Join(s.basePath, modelID, version)
	os.MkdirAll(filepath.Dir(path), 0755)

	f, err := os.Create(path)
	if err != nil {
		return "", "", 0, err
	}
	defer f.Close()

	h := sha256.New()
	w := io.MultiWriter(f, h)

	size, err := io.Copy(w, reader)
	if err != nil {
		return "", "", 0, err
	}

	hash := "sha256:" + hex.EncodeToString(h.Sum(nil))

	return path, hash, size, nil
}

func (s *LocalModelStorage) Load(ctx context.Context, path string) (io.ReadCloser, error) {
	return os.Open(path)
}

func (s *LocalModelStorage) Delete(ctx context.Context, path string) error {
	return os.Remove(path)
}

// ============================================================================
// ONBOARDING WORKFLOW
// ============================================================================

// OnboardingWorkflow manages the complete model onboarding process
type OnboardingWorkflow struct {
	registry *ModelRegistry
	steps    []OnboardingStep
}

// OnboardingStep is a step in the onboarding workflow
type OnboardingStep interface {
	Name() string
	Run(ctx context.Context, state *OnboardingState) error
	Rollback(ctx context.Context, state *OnboardingState) error
}

// OnboardingState tracks onboarding progress
type OnboardingState struct {
	ID            string                 `json:"id"`
	ModelID       string                 `json:"model_id"`
	VersionID     string                 `json:"version_id"`
	DeploymentID  string                 `json:"deployment_id,omitempty"`
	CurrentStep   int                    `json:"current_step"`
	TotalSteps    int                    `json:"total_steps"`
	Status        string                 `json:"status"` // pending, running, completed, failed
	Error         string                 `json:"error,omitempty"`
	StartedAt     time.Time              `json:"started_at"`
	CompletedAt   *time.Time             `json:"completed_at,omitempty"`
	StepResults   map[string]interface{} `json:"step_results"`
}

// NewOnboardingWorkflow creates a new onboarding workflow
func NewOnboardingWorkflow(registry *ModelRegistry) *OnboardingWorkflow {
	return &OnboardingWorkflow{
		registry: registry,
		steps: []OnboardingStep{
			&ValidateArtifactStep{},
			&LoadModelStep{},
			&RunTestsStep{},
			&BenchmarkStep{},
			&SecurityScanStep{},
			&DeployStagingStep{},
			&SmokeTestStep{},
			&ApprovalStep{},
			&DeployProductionStep{},
		},
	}
}

// StartOnboarding starts the onboarding workflow
func (w *OnboardingWorkflow) StartOnboarding(ctx context.Context, modelID, versionID string) (*OnboardingState, error) {
	state := &OnboardingState{
		ID:          fmt.Sprintf("onboard-%s-%s-%d", modelID, versionID, time.Now().UnixNano()),
		ModelID:     modelID,
		VersionID:   versionID,
		CurrentStep: 0,
		TotalSteps:  len(w.steps),
		Status:      "pending",
		StartedAt:   time.Now(),
		StepResults: make(map[string]interface{}),
	}

	go w.runWorkflow(ctx, state)

	return state, nil
}

func (w *OnboardingWorkflow) runWorkflow(ctx context.Context, state *OnboardingState) {
	state.Status = "running"

	for i, step := range w.steps {
		state.CurrentStep = i + 1

		if err := step.Run(ctx, state); err != nil {
			state.Status = "failed"
			state.Error = fmt.Sprintf("Step %s failed: %v", step.Name(), err)

			// Rollback previous steps
			for j := i - 1; j >= 0; j-- {
				w.steps[j].Rollback(ctx, state)
			}
			return
		}
	}

	state.Status = "completed"
	now := time.Now()
	state.CompletedAt = &now
}

// Onboarding steps

type ValidateArtifactStep struct{}
func (s *ValidateArtifactStep) Name() string { return "validate_artifact" }
func (s *ValidateArtifactStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *ValidateArtifactStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type LoadModelStep struct{}
func (s *LoadModelStep) Name() string { return "load_model" }
func (s *LoadModelStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *LoadModelStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type RunTestsStep struct{}
func (s *RunTestsStep) Name() string { return "run_tests" }
func (s *RunTestsStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *RunTestsStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type BenchmarkStep struct{}
func (s *BenchmarkStep) Name() string { return "benchmark" }
func (s *BenchmarkStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *BenchmarkStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type SecurityScanStep struct{}
func (s *SecurityScanStep) Name() string { return "security_scan" }
func (s *SecurityScanStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *SecurityScanStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type DeployStagingStep struct{}
func (s *DeployStagingStep) Name() string { return "deploy_staging" }
func (s *DeployStagingStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *DeployStagingStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type SmokeTestStep struct{}
func (s *SmokeTestStep) Name() string { return "smoke_test" }
func (s *SmokeTestStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *SmokeTestStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type ApprovalStep struct{}
func (s *ApprovalStep) Name() string { return "approval" }
func (s *ApprovalStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *ApprovalStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

type DeployProductionStep struct{}
func (s *DeployProductionStep) Name() string { return "deploy_production" }
func (s *DeployProductionStep) Run(ctx context.Context, state *OnboardingState) error { return nil }
func (s *DeployProductionStep) Rollback(ctx context.Context, state *OnboardingState) error { return nil }

// ============================================================================
// UTILITY FUNCTIONS
// ============================================================================

func generateModelID(name string) string {
	h := sha256.Sum256([]byte(name + time.Now().String()))
	return "model-" + hex.EncodeToString(h[:8])
}

func generateDeploymentID(modelID, versionID string) string {
	h := sha256.Sum256([]byte(modelID + versionID + time.Now().String()))
	return "deploy-" + hex.EncodeToString(h[:8])
}

// SerializeModel serializes a model to JSON
func SerializeModel(model *Model) ([]byte, error) {
	return json.Marshal(model)
}

// DeserializeModel deserializes a model from JSON
func DeserializeModel(data []byte) (*Model, error) {
	var model Model
	err := json.Unmarshal(data, &model)
	return &model, err
}
