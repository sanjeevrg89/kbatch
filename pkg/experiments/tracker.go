// Package experiments provides experiment tracking and hyperparameter search
// Implements Hassabis's requirements for research-grade experiment management
package experiments

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"time"
)

// ExperimentTracker manages ML experiments and hyperparameter searches
type ExperimentTracker struct {
	mu sync.RWMutex

	// Experiments by ID
	experiments map[string]*Experiment

	// Runs by experiment
	runs map[string][]*Run

	// HPO jobs
	hpoJobs map[string]*HPOJob

	// Configuration
	config *TrackerConfig

	ctx    context.Context
	cancel context.CancelFunc
}

// TrackerConfig configures the experiment tracker
type TrackerConfig struct {
	// Storage
	StorageBackend string // "postgres", "sqlite", "memory"
	StoragePath    string

	// MLflow integration
	MLflowEnabled  bool
	MLflowEndpoint string

	// W&B integration
	WandBEnabled   bool
	WandBProject   string
	WandBAPIKey    string
}

// Experiment represents an ML experiment
type Experiment struct {
	// Identity
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Hypothesis  string    `json:"hypothesis,omitempty"`

	// Ownership
	Owner       string    `json:"owner"`
	Team        string    `json:"team"`
	Project     string    `json:"project"`

	// Tags for filtering
	Tags        []string  `json:"tags,omitempty"`

	// Status
	Status      string    `json:"status"` // created, running, completed, failed, stopped

	// Runs
	TotalRuns   int       `json:"total_runs"`
	ActiveRuns  int       `json:"active_runs"`
	BestRunID   string    `json:"best_run_id,omitempty"`

	// Best metrics
	BestMetrics map[string]float64 `json:"best_metrics,omitempty"`

	// Time tracking
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	StartedAt   time.Time `json:"started_at,omitempty"`
	EndedAt     time.Time `json:"ended_at,omitempty"`

	// Conclusion
	Conclusion  string    `json:"conclusion,omitempty"`
}

// Run represents a single experiment run (training job)
type Run struct {
	// Identity
	ID           string    `json:"id"`
	ExperimentID string    `json:"experiment_id"`
	Name         string    `json:"name"`

	// Quantum job link
	JobID        string    `json:"job_id"`
	JobName      string    `json:"job_name"`

	// Hyperparameters
	Hyperparams  map[string]interface{} `json:"hyperparams"`

	// Metrics (updated during training)
	Metrics      map[string]float64 `json:"metrics"`
	MetricHistory map[string][]MetricPoint `json:"metric_history,omitempty"`

	// Final metrics
	FinalLoss       *float64 `json:"final_loss,omitempty"`
	FinalAccuracy   *float64 `json:"final_accuracy,omitempty"`
	BestEpoch       int      `json:"best_epoch,omitempty"`

	// Artifacts
	Artifacts    []Artifact `json:"artifacts,omitempty"`
	ModelPath    string     `json:"model_path,omitempty"`
	CheckpointPath string   `json:"checkpoint_path,omitempty"`

	// Git info for reproducibility
	GitCommit    string    `json:"git_commit,omitempty"`
	GitBranch    string    `json:"git_branch,omitempty"`
	GitRepo      string    `json:"git_repo,omitempty"`
	GitDirty     bool      `json:"git_dirty,omitempty"`

	// Environment
	Framework    string    `json:"framework"`      // pytorch, tensorflow, jax
	FrameworkVersion string `json:"framework_version,omitempty"`
	PythonVersion string   `json:"python_version,omitempty"`
	CUDAVersion  string    `json:"cuda_version,omitempty"`

	// Resources used
	GPUs         int       `json:"gpus"`
	GPUType      string    `json:"gpu_type,omitempty"`
	Nodes        int       `json:"nodes"`

	// Status
	Status       string    `json:"status"` // pending, running, completed, failed, stopped

	// Time tracking
	CreatedAt    time.Time `json:"created_at"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	EndedAt      time.Time `json:"ended_at,omitempty"`
	Duration     time.Duration `json:"duration,omitempty"`

	// Notes
	Notes        string    `json:"notes,omitempty"`
}

// MetricPoint represents a single metric value at a point in time
type MetricPoint struct {
	Value     float64   `json:"value"`
	Step      int       `json:"step"`
	Epoch     int       `json:"epoch,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

// Artifact represents an output artifact from a run
type Artifact struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"`  // model, checkpoint, log, plot, data
	Path     string    `json:"path"`
	Size     int64     `json:"size"`
	Checksum string    `json:"checksum,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// HPOJob represents a hyperparameter optimization job
type HPOJob struct {
	// Identity
	ID           string    `json:"id"`
	ExperimentID string    `json:"experiment_id"`
	Name         string    `json:"name"`

	// HPO configuration
	Algorithm    string    `json:"algorithm"` // grid, random, bayesian, hyperband
	SearchSpace  map[string]SearchRange `json:"search_space"`
	Objective    string    `json:"objective"` // "minimize:loss" or "maximize:accuracy"
	MaxTrials    int       `json:"max_trials"`
	Parallelism  int       `json:"parallelism"`

	// Trial tracking
	Trials       []*HPOTrial `json:"trials"`
	CompletedTrials int     `json:"completed_trials"`
	BestTrialID  string    `json:"best_trial_id,omitempty"`
	BestValue    float64   `json:"best_value,omitempty"`

	// Status
	Status       string    `json:"status"`

	// Time
	CreatedAt    time.Time `json:"created_at"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	EndedAt      time.Time `json:"ended_at,omitempty"`
}

// SearchRange defines the search space for a hyperparameter
type SearchRange struct {
	Type     string        `json:"type"`   // float, int, categorical, log_uniform
	Min      float64       `json:"min,omitempty"`
	Max      float64       `json:"max,omitempty"`
	Values   []interface{} `json:"values,omitempty"` // For categorical
	LogScale bool          `json:"log_scale,omitempty"`
}

// HPOTrial represents a single hyperparameter trial
type HPOTrial struct {
	ID          string                 `json:"id"`
	RunID       string                 `json:"run_id"`
	Hyperparams map[string]interface{} `json:"hyperparams"`
	Value       float64                `json:"value"`
	Status      string                 `json:"status"`
	StartedAt   time.Time              `json:"started_at"`
	EndedAt     time.Time              `json:"ended_at,omitempty"`
}

// NewExperimentTracker creates an experiment tracker
func NewExperimentTracker(config *TrackerConfig) *ExperimentTracker {
	if config == nil {
		config = &TrackerConfig{StorageBackend: "memory"}
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &ExperimentTracker{
		experiments: make(map[string]*Experiment),
		runs:        make(map[string][]*Run),
		hpoJobs:     make(map[string]*HPOJob),
		config:      config,
		ctx:         ctx,
		cancel:      cancel,
	}
}

// CreateExperiment creates a new experiment
func (t *ExperimentTracker) CreateExperiment(exp *Experiment) (*Experiment, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if exp.ID == "" {
		exp.ID = fmt.Sprintf("exp-%d", time.Now().UnixNano())
	}

	exp.CreatedAt = time.Now()
	exp.UpdatedAt = time.Now()
	exp.Status = "created"

	t.experiments[exp.ID] = exp
	t.runs[exp.ID] = make([]*Run, 0)

	return exp, nil
}

// GetExperiment retrieves an experiment
func (t *ExperimentTracker) GetExperiment(id string) (*Experiment, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	exp, exists := t.experiments[id]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", id)
	}

	return exp, nil
}

// ListExperiments lists experiments with optional filtering
func (t *ExperimentTracker) ListExperiments(filter ExperimentFilter) ([]*Experiment, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	results := make([]*Experiment, 0)

	for _, exp := range t.experiments {
		if filter.Matches(exp) {
			results = append(results, exp)
		}
	}

	// Sort by creation time, newest first
	sort.Slice(results, func(i, j int) bool {
		return results[i].CreatedAt.After(results[j].CreatedAt)
	})

	return results, nil
}

// ExperimentFilter filters experiments
type ExperimentFilter struct {
	Owner   string
	Team    string
	Project string
	Status  string
	Tags    []string
}

// Matches checks if an experiment matches the filter
func (f *ExperimentFilter) Matches(exp *Experiment) bool {
	if f.Owner != "" && exp.Owner != f.Owner {
		return false
	}
	if f.Team != "" && exp.Team != f.Team {
		return false
	}
	if f.Project != "" && exp.Project != f.Project {
		return false
	}
	if f.Status != "" && exp.Status != f.Status {
		return false
	}
	if len(f.Tags) > 0 {
		for _, tag := range f.Tags {
			found := false
			for _, expTag := range exp.Tags {
				if expTag == tag {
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

// CreateRun creates a new run for an experiment
func (t *ExperimentTracker) CreateRun(run *Run) (*Run, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	exp, exists := t.experiments[run.ExperimentID]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", run.ExperimentID)
	}

	if run.ID == "" {
		run.ID = fmt.Sprintf("run-%d", time.Now().UnixNano())
	}

	run.CreatedAt = time.Now()
	run.Status = "pending"
	run.Metrics = make(map[string]float64)
	run.MetricHistory = make(map[string][]MetricPoint)

	t.runs[run.ExperimentID] = append(t.runs[run.ExperimentID], run)

	// Update experiment
	exp.TotalRuns++
	exp.UpdatedAt = time.Now()
	if exp.Status == "created" {
		exp.Status = "running"
		exp.StartedAt = time.Now()
	}

	return run, nil
}

// UpdateRunMetrics updates metrics for a run
func (t *ExperimentTracker) UpdateRunMetrics(runID, experimentID string, metrics map[string]float64, step int) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	runs, exists := t.runs[experimentID]
	if !exists {
		return fmt.Errorf("experiment %s not found", experimentID)
	}

	for _, run := range runs {
		if run.ID == runID {
			// Update current metrics
			for k, v := range metrics {
				run.Metrics[k] = v

				// Add to history
				if run.MetricHistory == nil {
					run.MetricHistory = make(map[string][]MetricPoint)
				}
				run.MetricHistory[k] = append(run.MetricHistory[k], MetricPoint{
					Value:     v,
					Step:      step,
					Timestamp: time.Now(),
				})
			}

			// Update status if needed
			if run.Status == "pending" {
				run.Status = "running"
				run.StartedAt = time.Now()
			}

			return nil
		}
	}

	return fmt.Errorf("run %s not found", runID)
}

// CompleteRun marks a run as completed
func (t *ExperimentTracker) CompleteRun(runID, experimentID string, finalMetrics map[string]float64) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	runs, exists := t.runs[experimentID]
	if !exists {
		return fmt.Errorf("experiment %s not found", experimentID)
	}

	exp := t.experiments[experimentID]

	for _, run := range runs {
		if run.ID == runID {
			run.Status = "completed"
			run.EndedAt = time.Now()
			run.Duration = run.EndedAt.Sub(run.StartedAt)

			// Update final metrics
			for k, v := range finalMetrics {
				run.Metrics[k] = v
			}

			if loss, ok := finalMetrics["loss"]; ok {
				run.FinalLoss = &loss
			}
			if acc, ok := finalMetrics["accuracy"]; ok {
				run.FinalAccuracy = &acc
			}

			// Update experiment's best run
			t.updateBestRun(exp)

			return nil
		}
	}

	return fmt.Errorf("run %s not found", runID)
}

func (t *ExperimentTracker) updateBestRun(exp *Experiment) {
	runs := t.runs[exp.ID]

	var bestRun *Run
	var bestLoss float64 = 1e9

	for _, run := range runs {
		if run.Status != "completed" {
			continue
		}
		if run.FinalLoss != nil && *run.FinalLoss < bestLoss {
			bestLoss = *run.FinalLoss
			bestRun = run
		}
	}

	if bestRun != nil {
		exp.BestRunID = bestRun.ID
		exp.BestMetrics = bestRun.Metrics
	}
}

// GetRun retrieves a specific run
func (t *ExperimentTracker) GetRun(runID, experimentID string) (*Run, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	runs, exists := t.runs[experimentID]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", experimentID)
	}

	for _, run := range runs {
		if run.ID == runID {
			return run, nil
		}
	}

	return nil, fmt.Errorf("run %s not found", runID)
}

// ListRuns lists all runs for an experiment
func (t *ExperimentTracker) ListRuns(experimentID string) ([]*Run, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	runs, exists := t.runs[experimentID]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", experimentID)
	}

	return runs, nil
}

// QueryRuns finds runs matching criteria
func (t *ExperimentTracker) QueryRuns(query RunQuery) ([]*Run, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	results := make([]*Run, 0)

	for _, runs := range t.runs {
		for _, run := range runs {
			if query.Matches(run) {
				results = append(results, run)
			}
		}
	}

	// Sort by metric if specified
	if query.SortBy != "" {
		sort.Slice(results, func(i, j int) bool {
			vi, oki := results[i].Metrics[query.SortBy]
			vj, okj := results[j].Metrics[query.SortBy]
			if !oki || !okj {
				return false
			}
			if query.SortDesc {
				return vi > vj
			}
			return vi < vj
		})
	}

	// Apply limit
	if query.Limit > 0 && len(results) > query.Limit {
		results = results[:query.Limit]
	}

	return results, nil
}

// RunQuery defines a query for runs
type RunQuery struct {
	ExperimentID string
	Status       string
	Framework    string

	// Metric filters
	MetricFilters map[string]MetricFilter

	// Hyperparam filters
	HyperparamFilters map[string]interface{}

	// Sorting
	SortBy   string
	SortDesc bool

	// Pagination
	Limit  int
	Offset int
}

// MetricFilter defines a filter on a metric
type MetricFilter struct {
	Op    string  // gt, lt, gte, lte, eq
	Value float64
}

// Matches checks if a run matches the query
func (q *RunQuery) Matches(run *Run) bool {
	if q.ExperimentID != "" && run.ExperimentID != q.ExperimentID {
		return false
	}
	if q.Status != "" && run.Status != q.Status {
		return false
	}
	if q.Framework != "" && run.Framework != q.Framework {
		return false
	}

	// Check metric filters
	for metric, filter := range q.MetricFilters {
		val, ok := run.Metrics[metric]
		if !ok {
			return false
		}
		if !filter.matches(val) {
			return false
		}
	}

	return true
}

func (f *MetricFilter) matches(val float64) bool {
	switch f.Op {
	case "gt":
		return val > f.Value
	case "lt":
		return val < f.Value
	case "gte":
		return val >= f.Value
	case "lte":
		return val <= f.Value
	case "eq":
		return val == f.Value
	default:
		return true
	}
}

// CreateHPOJob creates a hyperparameter optimization job
func (t *ExperimentTracker) CreateHPOJob(hpo *HPOJob) (*HPOJob, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, exists := t.experiments[hpo.ExperimentID]; !exists {
		return nil, fmt.Errorf("experiment %s not found", hpo.ExperimentID)
	}

	if hpo.ID == "" {
		hpo.ID = fmt.Sprintf("hpo-%d", time.Now().UnixNano())
	}

	hpo.CreatedAt = time.Now()
	hpo.Status = "created"
	hpo.Trials = make([]*HPOTrial, 0)

	t.hpoJobs[hpo.ID] = hpo

	return hpo, nil
}

// GenerateTrialParams generates hyperparameters for the next trial
func (t *ExperimentTracker) GenerateTrialParams(hpoID string) (map[string]interface{}, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	hpo, exists := t.hpoJobs[hpoID]
	if !exists {
		return nil, fmt.Errorf("HPO job %s not found", hpoID)
	}

	params := make(map[string]interface{})

	switch hpo.Algorithm {
	case "grid":
		params = t.gridSearchNext(hpo)
	case "random":
		params = t.randomSearchNext(hpo)
	case "bayesian":
		params = t.bayesianSearchNext(hpo)
	default:
		params = t.randomSearchNext(hpo)
	}

	return params, nil
}

func (t *ExperimentTracker) gridSearchNext(hpo *HPOJob) map[string]interface{} {
	// Simple grid search implementation
	params := make(map[string]interface{})
	trialIndex := len(hpo.Trials)

	for name, searchRange := range hpo.SearchSpace {
		if searchRange.Type == "categorical" && len(searchRange.Values) > 0 {
			idx := trialIndex % len(searchRange.Values)
			params[name] = searchRange.Values[idx]
		} else if searchRange.Type == "float" || searchRange.Type == "int" {
			// Linear interpolation
			steps := hpo.MaxTrials
			if steps <= 1 {
				steps = 10
			}
			ratio := float64(trialIndex) / float64(steps)
			val := searchRange.Min + ratio*(searchRange.Max-searchRange.Min)
			if searchRange.Type == "int" {
				params[name] = int(val)
			} else {
				params[name] = val
			}
		}
	}

	return params
}

func (t *ExperimentTracker) randomSearchNext(hpo *HPOJob) map[string]interface{} {
	params := make(map[string]interface{})

	// Use current time as seed component for variety
	seed := time.Now().UnixNano()

	for name, searchRange := range hpo.SearchSpace {
		if searchRange.Type == "categorical" && len(searchRange.Values) > 0 {
			idx := int(seed) % len(searchRange.Values)
			if idx < 0 {
				idx = -idx
			}
			params[name] = searchRange.Values[idx]
		} else if searchRange.Type == "float" {
			// Pseudo-random in range
			ratio := float64(seed%1000) / 1000.0
			if searchRange.LogScale {
				// Log-uniform sampling
				logMin := 0.0
				if searchRange.Min > 0 {
					logMin = float64(int(searchRange.Min * 1000))
				}
				logMax := float64(int(searchRange.Max * 1000))
				logVal := logMin + ratio*(logMax-logMin)
				params[name] = logVal / 1000.0
			} else {
				val := searchRange.Min + ratio*(searchRange.Max-searchRange.Min)
				params[name] = val
			}
		} else if searchRange.Type == "int" {
			rangeSize := int(searchRange.Max - searchRange.Min)
			if rangeSize > 0 {
				val := int(searchRange.Min) + (int(seed) % rangeSize)
				params[name] = val
			} else {
				params[name] = int(searchRange.Min)
			}
		}
		seed = seed * 1103515245 + 12345 // Simple LCG for variety
	}

	return params
}

func (t *ExperimentTracker) bayesianSearchNext(hpo *HPOJob) map[string]interface{} {
	// Simplified Bayesian optimization
	// In production, would use a GP surrogate model

	// If we have past trials, use them to guide search
	if len(hpo.Trials) > 0 {
		// Find best trial so far
		var bestTrial *HPOTrial
		bestValue := 1e9
		for _, trial := range hpo.Trials {
			if trial.Status == "completed" && trial.Value < bestValue {
				bestValue = trial.Value
				bestTrial = trial
			}
		}

		if bestTrial != nil {
			// Explore around best trial with some noise
			params := make(map[string]interface{})
			for name, val := range bestTrial.Hyperparams {
				searchRange := hpo.SearchSpace[name]
				if searchRange.Type == "float" {
					// Add noise around best value
					if fval, ok := val.(float64); ok {
						noise := (searchRange.Max - searchRange.Min) * 0.1
						newVal := fval + (float64(time.Now().UnixNano()%1000)/1000.0-0.5)*noise
						if newVal < searchRange.Min {
							newVal = searchRange.Min
						}
						if newVal > searchRange.Max {
							newVal = searchRange.Max
						}
						params[name] = newVal
					}
				} else {
					params[name] = val
				}
			}
			return params
		}
	}

	// Fall back to random for initial exploration
	return t.randomSearchNext(hpo)
}

// CompareRuns generates a comparison of multiple runs
func (t *ExperimentTracker) CompareRuns(runIDs []string, experimentID string) (*RunComparison, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	comparison := &RunComparison{
		Runs:    make([]*Run, 0),
		Metrics: make(map[string][]float64),
	}

	runs, exists := t.runs[experimentID]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", experimentID)
	}

	for _, runID := range runIDs {
		for _, run := range runs {
			if run.ID == runID {
				comparison.Runs = append(comparison.Runs, run)
				for metric, val := range run.Metrics {
					comparison.Metrics[metric] = append(comparison.Metrics[metric], val)
				}
				break
			}
		}
	}

	return comparison, nil
}

// RunComparison compares multiple runs
type RunComparison struct {
	Runs    []*Run
	Metrics map[string][]float64 // metric name -> values for each run
}

// Export exports an experiment to JSON
func (t *ExperimentTracker) Export(experimentID string) ([]byte, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	exp, exists := t.experiments[experimentID]
	if !exists {
		return nil, fmt.Errorf("experiment %s not found", experimentID)
	}

	export := struct {
		Experiment *Experiment `json:"experiment"`
		Runs       []*Run      `json:"runs"`
	}{
		Experiment: exp,
		Runs:       t.runs[experimentID],
	}

	return json.MarshalIndent(export, "", "  ")
}
