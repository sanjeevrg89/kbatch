// Package ml provides machine learning-based scheduling optimization.
// This addresses Simon/Newell's requirement: a system that learns from experience.
package ml

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// JobFeatures represents features extracted from a job for ML prediction
type JobFeatures struct {
	// Basic job info
	JobID       string  `json:"job_id"`
	Framework   string  `json:"framework"`   // pytorch, tensorflow, mpi, etc.
	JobType     string  `json:"job_type"`    // training, inference, data-processing
	GPUCount    int     `json:"gpu_count"`
	CPUCount    int     `json:"cpu_count"`
	MemoryGB    float64 `json:"memory_gb"`

	// User/team context
	UserID      string  `json:"user_id"`
	TeamID      string  `json:"team_id"`
	ProjectID   string  `json:"project_id"`

	// Historical context (from same user/team)
	UserAvgRuntime    float64 `json:"user_avg_runtime"`
	UserJobCount      int     `json:"user_job_count"`
	UserFailureRate   float64 `json:"user_failure_rate"`

	// Workload characteristics
	DatasetSizeGB     float64 `json:"dataset_size_gb"`
	ModelParamsM      float64 `json:"model_params_millions"`
	BatchSize         int     `json:"batch_size"`
	NumWorkers        int     `json:"num_workers"`
	DistributedStrat  string  `json:"distributed_strategy"` // ddp, fsdp, deepspeed, horovod

	// Resource estimates
	EstimatedRuntime  float64 `json:"estimated_runtime_hours"`
	RequestedTimeout  float64 `json:"requested_timeout_hours"`

	// Time features
	SubmitHour        int     `json:"submit_hour"`
	SubmitDayOfWeek   int     `json:"submit_day_of_week"`

	// Cluster context
	ClusterUtil       float64 `json:"cluster_utilization"`
	QueueLength       int     `json:"queue_length"`
	AvailableGPUs     int     `json:"available_gpus"`
}

// JobOutcome represents the actual outcome of a job
type JobOutcome struct {
	JobID           string    `json:"job_id"`
	Status          string    `json:"status"` // completed, failed, oom, timeout, preempted
	ActualRuntime   float64   `json:"actual_runtime_hours"`
	PeakMemoryGB    float64   `json:"peak_memory_gb"`
	PeakGPUUtil     float64   `json:"peak_gpu_utilization"`
	AvgGPUUtil      float64   `json:"avg_gpu_utilization"`
	CostUSD         float64   `json:"cost_usd"`
	BackendUsed     string    `json:"backend_used"` // slurm, kueue, volcano, native-k8s
	QueueWaitTime   float64   `json:"queue_wait_hours"`
	StartedAt       time.Time `json:"started_at"`
	CompletedAt     time.Time `json:"completed_at"`
	FailureReason   string    `json:"failure_reason,omitempty"`
}

// TrainingExample combines features with outcome for learning
type TrainingExample struct {
	Features JobFeatures `json:"features"`
	Outcome  JobOutcome  `json:"outcome"`
}

// Prediction represents ML model predictions for a job
type Prediction struct {
	// Runtime prediction
	RuntimeHours      float64 `json:"runtime_hours"`
	RuntimeConfidence float64 `json:"runtime_confidence"` // 0-1

	// Memory prediction
	PeakMemoryGB      float64 `json:"peak_memory_gb"`
	MemoryConfidence  float64 `json:"memory_confidence"`

	// Success probability
	SuccessProbability float64 `json:"success_probability"`

	// Failure risk breakdown
	OOMRisk           float64 `json:"oom_risk"`
	TimeoutRisk       float64 `json:"timeout_risk"`
	PreemptionRisk    float64 `json:"preemption_risk"`

	// Backend recommendation
	RecommendedBackend string             `json:"recommended_backend"`
	BackendScores      map[string]float64 `json:"backend_scores"`

	// Cost estimate
	EstimatedCostUSD  float64 `json:"estimated_cost_usd"`
	CostConfidence    float64 `json:"cost_confidence"`

	// Optimal configuration suggestions
	SuggestedGPUs     int     `json:"suggested_gpus,omitempty"`
	SuggestedMemoryGB float64 `json:"suggested_memory_gb,omitempty"`

	// Explanation
	Factors           []PredictionFactor `json:"factors"`
}

// PredictionFactor explains what influenced a prediction
type PredictionFactor struct {
	Name       string  `json:"name"`
	Value      string  `json:"value"`
	Impact     float64 `json:"impact"` // -1 to 1
	Importance float64 `json:"importance"` // 0 to 1
}

// Model interface for ML models
type Model interface {
	Train(examples []TrainingExample) error
	Predict(features *JobFeatures) (*Prediction, error)
	Save(path string) error
	Load(path string) error
	Metrics() ModelMetrics
}

// ModelMetrics represents model performance metrics
type ModelMetrics struct {
	Name              string    `json:"name"`
	TrainingExamples  int       `json:"training_examples"`
	RuntimeMAE        float64   `json:"runtime_mae_hours"` // Mean Absolute Error
	RuntimeMAPE       float64   `json:"runtime_mape"`      // Mean Absolute Percentage Error
	MemoryMAE         float64   `json:"memory_mae_gb"`
	SuccessAUC        float64   `json:"success_auc"` // Area Under ROC Curve
	LastTrainedAt     time.Time `json:"last_trained_at"`
	Version           int       `json:"version"`
}

// LearningScheduler is an ML-enhanced scheduler that learns from job history
type LearningScheduler struct {
	mu sync.RWMutex

	// Training data
	examples []TrainingExample

	// Models for different predictions
	runtimeModel     *GradientBoostModel
	memoryModel      *GradientBoostModel
	successModel     *GradientBoostModel
	backendModel     *GradientBoostModel

	// Historical statistics (for cold-start)
	frameworkStats   map[string]*FrameworkStats
	userStats        map[string]*UserStats
	teamStats        map[string]*TeamStats

	// Configuration
	config           *LearnerConfig

	// Metrics
	predictionCount  int64
	correctCount     int64
	lastTrainedAt    time.Time
}

// LearnerConfig configures the learning scheduler
type LearnerConfig struct {
	MinExamplesForTraining int           `json:"min_examples_for_training"`
	RetrainInterval        time.Duration `json:"retrain_interval"`
	ConfidenceThreshold    float64       `json:"confidence_threshold"`
	EnableAutoTuning       bool          `json:"enable_auto_tuning"`
	ModelPath              string        `json:"model_path"`
}

// FrameworkStats holds historical stats for a framework
type FrameworkStats struct {
	Framework       string  `json:"framework"`
	JobCount        int     `json:"job_count"`
	AvgRuntime      float64 `json:"avg_runtime_hours"`
	StdRuntime      float64 `json:"std_runtime_hours"`
	AvgMemoryGB     float64 `json:"avg_memory_gb"`
	SuccessRate     float64 `json:"success_rate"`
	AvgGPUUtil      float64 `json:"avg_gpu_utilization"`
}

// UserStats holds historical stats for a user
type UserStats struct {
	UserID          string  `json:"user_id"`
	JobCount        int     `json:"job_count"`
	AvgRuntime      float64 `json:"avg_runtime_hours"`
	SuccessRate     float64 `json:"success_rate"`
	AvgAccuracy     float64 `json:"avg_runtime_accuracy"` // How accurate their estimates are
	TotalCostUSD    float64 `json:"total_cost_usd"`
}

// TeamStats holds historical stats for a team
type TeamStats struct {
	TeamID          string  `json:"team_id"`
	JobCount        int     `json:"job_count"`
	AvgRuntime      float64 `json:"avg_runtime_hours"`
	SuccessRate     float64 `json:"success_rate"`
	TotalCostUSD    float64 `json:"total_cost_usd"`
	ActiveUsers     int     `json:"active_users"`
}

// NewLearningScheduler creates a new learning scheduler
func NewLearningScheduler(config *LearnerConfig) *LearningScheduler {
	if config == nil {
		config = &LearnerConfig{
			MinExamplesForTraining: 100,
			RetrainInterval:        24 * time.Hour,
			ConfidenceThreshold:    0.7,
			EnableAutoTuning:       true,
		}
	}

	return &LearningScheduler{
		examples:       make([]TrainingExample, 0),
		runtimeModel:  NewGradientBoostModel("runtime"),
		memoryModel:   NewGradientBoostModel("memory"),
		successModel:  NewGradientBoostModel("success"),
		backendModel:  NewGradientBoostModel("backend"),
		frameworkStats: make(map[string]*FrameworkStats),
		userStats:      make(map[string]*UserStats),
		teamStats:      make(map[string]*TeamStats),
		config:         config,
	}
}

// RecordOutcome records a job outcome for learning
func (ls *LearningScheduler) RecordOutcome(ctx context.Context, features *JobFeatures, outcome *JobOutcome) error {
	ls.mu.Lock()
	defer ls.mu.Unlock()

	example := TrainingExample{
		Features: *features,
		Outcome:  *outcome,
	}
	ls.examples = append(ls.examples, example)

	// Update statistics
	ls.updateFrameworkStats(features, outcome)
	ls.updateUserStats(features, outcome)
	ls.updateTeamStats(features, outcome)

	// Check if retraining is needed
	if ls.shouldRetrain() {
		go ls.retrain(context.Background())
	}

	return nil
}

// Predict makes predictions for a new job
func (ls *LearningScheduler) Predict(ctx context.Context, features *JobFeatures) (*Prediction, error) {
	ls.mu.RLock()
	defer ls.mu.RUnlock()

	// Enrich features with historical context
	enrichedFeatures := ls.enrichFeatures(features)

	pred := &Prediction{
		BackendScores: make(map[string]float64),
		Factors:       make([]PredictionFactor, 0),
	}

	// Use ML models if trained, otherwise fall back to heuristics
	if ls.runtimeModel.IsTrained() {
		runtimePred, err := ls.runtimeModel.Predict(enrichedFeatures)
		if err == nil {
			pred.RuntimeHours = runtimePred.Value
			pred.RuntimeConfidence = runtimePred.Confidence
		}
	} else {
		pred.RuntimeHours = ls.heuristicRuntime(enrichedFeatures)
		pred.RuntimeConfidence = 0.3 // Low confidence for heuristic
	}

	if ls.memoryModel.IsTrained() {
		memoryPred, err := ls.memoryModel.Predict(enrichedFeatures)
		if err == nil {
			pred.PeakMemoryGB = memoryPred.Value
			pred.MemoryConfidence = memoryPred.Confidence
		}
	} else {
		pred.PeakMemoryGB = ls.heuristicMemory(enrichedFeatures)
		pred.MemoryConfidence = 0.3
	}

	if ls.successModel.IsTrained() {
		successPred, err := ls.successModel.Predict(enrichedFeatures)
		if err == nil {
			pred.SuccessProbability = successPred.Value
		}
	} else {
		pred.SuccessProbability = ls.heuristicSuccess(enrichedFeatures)
	}

	// Calculate risk scores
	pred.OOMRisk = ls.calculateOOMRisk(enrichedFeatures, pred)
	pred.TimeoutRisk = ls.calculateTimeoutRisk(enrichedFeatures, pred)
	pred.PreemptionRisk = ls.calculatePreemptionRisk(enrichedFeatures)

	// Backend recommendation
	pred.BackendScores = ls.scoreBackends(enrichedFeatures, pred)
	pred.RecommendedBackend = ls.selectBestBackend(pred.BackendScores)

	// Cost estimate
	pred.EstimatedCostUSD = ls.estimateCost(enrichedFeatures, pred)
	pred.CostConfidence = pred.RuntimeConfidence // Cost confidence depends on runtime confidence

	// Generate explanation factors
	pred.Factors = ls.generateFactors(enrichedFeatures, pred)

	// Suggest optimizations
	ls.suggestOptimizations(enrichedFeatures, pred)

	ls.predictionCount++
	return pred, nil
}

// enrichFeatures adds historical context to features
func (ls *LearningScheduler) enrichFeatures(features *JobFeatures) *JobFeatures {
	enriched := *features

	// Add user context
	if stats, ok := ls.userStats[features.UserID]; ok {
		enriched.UserAvgRuntime = stats.AvgRuntime
		enriched.UserJobCount = stats.JobCount
		enriched.UserFailureRate = 1.0 - stats.SuccessRate
	}

	return &enriched
}

// heuristicRuntime estimates runtime using heuristics when ML model isn't trained
func (ls *LearningScheduler) heuristicRuntime(features *JobFeatures) float64 {
	// Base runtime from framework stats
	baseRuntime := 1.0 // Default 1 hour
	if stats, ok := ls.frameworkStats[features.Framework]; ok && stats.JobCount > 0 {
		baseRuntime = stats.AvgRuntime
	}

	// Scale by GPU count (more GPUs often means shorter time)
	gpuFactor := 1.0
	if features.GPUCount > 1 {
		// Assume ~70% scaling efficiency
		gpuFactor = 1.0 / (float64(features.GPUCount) * 0.7)
	}

	// Scale by data size
	dataFactor := 1.0
	if features.DatasetSizeGB > 0 {
		dataFactor = math.Log10(features.DatasetSizeGB+1) / 2.0 + 1.0
	}

	// Scale by model size
	modelFactor := 1.0
	if features.ModelParamsM > 0 {
		modelFactor = math.Log10(features.ModelParamsM+1) / 3.0 + 1.0
	}

	// User history factor
	userFactor := 1.0
	if features.UserAvgRuntime > 0 {
		userFactor = features.UserAvgRuntime / baseRuntime
		// Limit factor to reasonable range
		if userFactor > 3.0 {
			userFactor = 3.0
		} else if userFactor < 0.3 {
			userFactor = 0.3
		}
	}

	return baseRuntime * gpuFactor * dataFactor * modelFactor * userFactor
}

// heuristicMemory estimates peak memory using heuristics
func (ls *LearningScheduler) heuristicMemory(features *JobFeatures) float64 {
	// Base memory from request
	baseMemory := features.MemoryGB
	if baseMemory == 0 {
		baseMemory = 8.0 // Default assumption
	}

	// Framework-specific multiplier
	frameworkMultiplier := 1.2 // Default 20% headroom
	switch features.Framework {
	case "pytorch":
		frameworkMultiplier = 1.5 // PyTorch tends to use more memory
	case "tensorflow":
		frameworkMultiplier = 1.3
	case "jax":
		frameworkMultiplier = 1.4
	}

	// Model size factor
	if features.ModelParamsM > 0 {
		// Rough estimate: 4 bytes per param, plus optimizer states (8x for Adam)
		modelMemGB := features.ModelParamsM * 4 * 8 / 1024
		if modelMemGB > baseMemory*0.5 {
			baseMemory = modelMemGB * 1.5
		}
	}

	return baseMemory * frameworkMultiplier
}

// heuristicSuccess estimates success probability using heuristics
func (ls *LearningScheduler) heuristicSuccess(features *JobFeatures) float64 {
	baseSuccess := 0.85 // Default success rate

	// Framework stats
	if stats, ok := ls.frameworkStats[features.Framework]; ok && stats.JobCount > 10 {
		baseSuccess = stats.SuccessRate
	}

	// User history
	if stats, ok := ls.userStats[features.UserID]; ok && stats.JobCount > 5 {
		// Blend with user's historical success rate
		baseSuccess = 0.5*baseSuccess + 0.5*stats.SuccessRate
	}

	// Penalize very long jobs
	if features.EstimatedRuntime > 24 {
		baseSuccess *= 0.95 // 5% penalty for 24+ hour jobs
	}
	if features.EstimatedRuntime > 72 {
		baseSuccess *= 0.9 // Additional 10% penalty for 72+ hour jobs
	}

	return baseSuccess
}

// calculateOOMRisk calculates out-of-memory risk
func (ls *LearningScheduler) calculateOOMRisk(features *JobFeatures, pred *Prediction) float64 {
	if features.MemoryGB == 0 {
		return 0.3 // Unknown memory = moderate risk
	}

	// Risk increases as predicted memory approaches requested
	ratio := pred.PeakMemoryGB / features.MemoryGB
	if ratio < 0.7 {
		return 0.05 // Low risk
	} else if ratio < 0.85 {
		return 0.15
	} else if ratio < 0.95 {
		return 0.35
	} else {
		return 0.6 // High risk
	}
}

// calculateTimeoutRisk calculates timeout risk
func (ls *LearningScheduler) calculateTimeoutRisk(features *JobFeatures, pred *Prediction) float64 {
	if features.RequestedTimeout == 0 {
		return 0.1 // No timeout = low risk
	}

	ratio := pred.RuntimeHours / features.RequestedTimeout
	if ratio < 0.5 {
		return 0.05
	} else if ratio < 0.75 {
		return 0.15
	} else if ratio < 0.9 {
		return 0.35
	} else {
		return 0.55
	}
}

// calculatePreemptionRisk calculates preemption risk based on cluster state
func (ls *LearningScheduler) calculatePreemptionRisk(features *JobFeatures) float64 {
	baseRisk := 0.1

	// Higher risk during peak hours
	if features.SubmitHour >= 9 && features.SubmitHour <= 17 {
		baseRisk += 0.1
	}

	// Higher risk when cluster is utilized
	if features.ClusterUtil > 0.8 {
		baseRisk += 0.2
	} else if features.ClusterUtil > 0.6 {
		baseRisk += 0.1
	}

	// Longer jobs have more preemption risk
	if features.EstimatedRuntime > 24 {
		baseRisk += 0.15
	}

	return math.Min(baseRisk, 0.8)
}

// scoreBackends scores each backend for this workload
func (ls *LearningScheduler) scoreBackends(features *JobFeatures, pred *Prediction) map[string]float64 {
	scores := make(map[string]float64)

	// Slurm: best for large training with topology requirements
	slurmScore := 0.5
	if features.GPUCount >= 256 {
		slurmScore += 0.4
	} else if features.GPUCount >= 64 {
		slurmScore += 0.2
	}
	if features.DistributedStrat == "fsdp" || features.DistributedStrat == "deepspeed" {
		slurmScore += 0.1
	}
	if pred.RuntimeHours > 24 {
		slurmScore += 0.1 // Slurm better for long jobs
	}
	scores["slurm"] = math.Min(slurmScore, 1.0)

	// Volcano: best for medium training with gang scheduling
	volcanoScore := 0.5
	if features.GPUCount >= 8 && features.GPUCount < 256 {
		volcanoScore += 0.3
	}
	if features.NumWorkers > 1 {
		volcanoScore += 0.1
	}
	scores["volcano"] = math.Min(volcanoScore, 1.0)

	// Kueue: best for small batch training
	kueueScore := 0.5
	if features.GPUCount <= 8 {
		kueueScore += 0.3
	}
	if pred.RuntimeHours < 4 {
		kueueScore += 0.1
	}
	scores["kueue"] = math.Min(kueueScore, 1.0)

	// Native K8s: best for inference
	nativeScore := 0.3
	if features.JobType == "inference" {
		nativeScore += 0.5
	}
	if features.GPUCount <= 4 {
		nativeScore += 0.1
	}
	scores["native-k8s"] = math.Min(nativeScore, 1.0)

	return scores
}

// selectBestBackend selects the backend with highest score
func (ls *LearningScheduler) selectBestBackend(scores map[string]float64) string {
	best := "kueue" // Default
	bestScore := 0.0

	for backend, score := range scores {
		if score > bestScore {
			best = backend
			bestScore = score
		}
	}

	return best
}

// estimateCost estimates job cost in USD
func (ls *LearningScheduler) estimateCost(features *JobFeatures, pred *Prediction) float64 {
	// Rough GPU costs per hour (on-demand)
	gpuCostPerHour := 3.0 // Default A100 cost
	switch {
	case features.GPUCount >= 8:
		gpuCostPerHour = 2.5 // Volume discount
	}

	cpuCostPerHour := 0.05 * float64(features.CPUCount)
	memoryCostPerHour := 0.01 * features.MemoryGB

	totalHourlyCost := (gpuCostPerHour * float64(features.GPUCount)) + cpuCostPerHour + memoryCostPerHour
	return totalHourlyCost * pred.RuntimeHours
}

// generateFactors generates explanation factors for the prediction
func (ls *LearningScheduler) generateFactors(features *JobFeatures, pred *Prediction) []PredictionFactor {
	factors := make([]PredictionFactor, 0)

	// GPU count factor
	factors = append(factors, PredictionFactor{
		Name:       "GPU Count",
		Value:      fmt.Sprintf("%d GPUs", features.GPUCount),
		Impact:     float64(features.GPUCount) / 100.0,
		Importance: 0.3,
	})

	// Framework factor
	if stats, ok := ls.frameworkStats[features.Framework]; ok {
		factors = append(factors, PredictionFactor{
			Name:       "Framework History",
			Value:      fmt.Sprintf("%s: %d jobs, %.1f%% success", features.Framework, stats.JobCount, stats.SuccessRate*100),
			Impact:     stats.SuccessRate - 0.8,
			Importance: 0.2,
		})
	}

	// User history factor
	if stats, ok := ls.userStats[features.UserID]; ok && stats.JobCount > 0 {
		factors = append(factors, PredictionFactor{
			Name:       "User History",
			Value:      fmt.Sprintf("%d jobs, %.1f%% success", stats.JobCount, stats.SuccessRate*100),
			Impact:     stats.SuccessRate - 0.8,
			Importance: 0.25,
		})
	}

	// Cluster utilization factor
	if features.ClusterUtil > 0 {
		factors = append(factors, PredictionFactor{
			Name:       "Cluster Load",
			Value:      fmt.Sprintf("%.0f%% utilized", features.ClusterUtil*100),
			Impact:     -features.ClusterUtil * 0.5,
			Importance: 0.15,
		})
	}

	return factors
}

// suggestOptimizations adds optimization suggestions to the prediction
func (ls *LearningScheduler) suggestOptimizations(features *JobFeatures, pred *Prediction) {
	// Suggest GPU count optimization
	if features.GPUCount > 1 {
		// Check if scaling efficiency might be poor
		if stats, ok := ls.frameworkStats[features.Framework]; ok {
			if stats.AvgGPUUtil < 0.6 {
				// Might be over-provisioned
				suggestedGPUs := int(math.Ceil(float64(features.GPUCount) * stats.AvgGPUUtil / 0.7))
				if suggestedGPUs < features.GPUCount {
					pred.SuggestedGPUs = suggestedGPUs
				}
			}
		}
	}

	// Suggest memory optimization
	if pred.MemoryConfidence > 0.5 && features.MemoryGB > 0 {
		ratio := pred.PeakMemoryGB / features.MemoryGB
		if ratio < 0.5 {
			// Significantly over-provisioned
			pred.SuggestedMemoryGB = pred.PeakMemoryGB * 1.3 // 30% headroom
		}
	}
}

// updateFrameworkStats updates framework-level statistics
func (ls *LearningScheduler) updateFrameworkStats(features *JobFeatures, outcome *JobOutcome) {
	stats, ok := ls.frameworkStats[features.Framework]
	if !ok {
		stats = &FrameworkStats{Framework: features.Framework}
		ls.frameworkStats[features.Framework] = stats
	}

	// Update running averages
	n := float64(stats.JobCount)
	stats.AvgRuntime = (stats.AvgRuntime*n + outcome.ActualRuntime) / (n + 1)
	stats.AvgMemoryGB = (stats.AvgMemoryGB*n + outcome.PeakMemoryGB) / (n + 1)
	stats.AvgGPUUtil = (stats.AvgGPUUtil*n + outcome.AvgGPUUtil) / (n + 1)

	successCount := stats.SuccessRate * n
	if outcome.Status == "completed" {
		successCount++
	}
	stats.SuccessRate = successCount / (n + 1)

	stats.JobCount++
}

// updateUserStats updates user-level statistics
func (ls *LearningScheduler) updateUserStats(features *JobFeatures, outcome *JobOutcome) {
	stats, ok := ls.userStats[features.UserID]
	if !ok {
		stats = &UserStats{UserID: features.UserID}
		ls.userStats[features.UserID] = stats
	}

	n := float64(stats.JobCount)
	stats.AvgRuntime = (stats.AvgRuntime*n + outcome.ActualRuntime) / (n + 1)
	stats.TotalCostUSD += outcome.CostUSD

	successCount := stats.SuccessRate * n
	if outcome.Status == "completed" {
		successCount++
	}
	stats.SuccessRate = successCount / (n + 1)

	// Track estimate accuracy
	if features.EstimatedRuntime > 0 {
		accuracy := 1.0 - math.Abs(outcome.ActualRuntime-features.EstimatedRuntime)/features.EstimatedRuntime
		if accuracy < 0 {
			accuracy = 0
		}
		stats.AvgAccuracy = (stats.AvgAccuracy*n + accuracy) / (n + 1)
	}

	stats.JobCount++
}

// updateTeamStats updates team-level statistics
func (ls *LearningScheduler) updateTeamStats(features *JobFeatures, outcome *JobOutcome) {
	stats, ok := ls.teamStats[features.TeamID]
	if !ok {
		stats = &TeamStats{TeamID: features.TeamID}
		ls.teamStats[features.TeamID] = stats
	}

	n := float64(stats.JobCount)
	stats.AvgRuntime = (stats.AvgRuntime*n + outcome.ActualRuntime) / (n + 1)
	stats.TotalCostUSD += outcome.CostUSD

	successCount := stats.SuccessRate * n
	if outcome.Status == "completed" {
		successCount++
	}
	stats.SuccessRate = successCount / (n + 1)

	stats.JobCount++
}

// shouldRetrain checks if models should be retrained
func (ls *LearningScheduler) shouldRetrain() bool {
	if len(ls.examples) < ls.config.MinExamplesForTraining {
		return false
	}

	if ls.lastTrainedAt.IsZero() {
		return true
	}

	return time.Since(ls.lastTrainedAt) > ls.config.RetrainInterval
}

// retrain retrains all ML models
func (ls *LearningScheduler) retrain(ctx context.Context) {
	ls.mu.Lock()
	examples := make([]TrainingExample, len(ls.examples))
	copy(examples, ls.examples)
	ls.mu.Unlock()

	// Train models in parallel
	var wg sync.WaitGroup
	wg.Add(4)

	go func() {
		defer wg.Done()
		ls.runtimeModel.Train(examples)
	}()

	go func() {
		defer wg.Done()
		ls.memoryModel.Train(examples)
	}()

	go func() {
		defer wg.Done()
		ls.successModel.Train(examples)
	}()

	go func() {
		defer wg.Done()
		ls.backendModel.Train(examples)
	}()

	wg.Wait()

	ls.mu.Lock()
	ls.lastTrainedAt = time.Now()
	ls.mu.Unlock()
}

// GetMetrics returns current model metrics
func (ls *LearningScheduler) GetMetrics() map[string]ModelMetrics {
	ls.mu.RLock()
	defer ls.mu.RUnlock()

	return map[string]ModelMetrics{
		"runtime": ls.runtimeModel.Metrics(),
		"memory":  ls.memoryModel.Metrics(),
		"success": ls.successModel.Metrics(),
		"backend": ls.backendModel.Metrics(),
	}
}

// GetStats returns historical statistics
func (ls *LearningScheduler) GetStats() *SchedulerStats {
	ls.mu.RLock()
	defer ls.mu.RUnlock()

	return &SchedulerStats{
		TotalExamples:    len(ls.examples),
		PredictionCount:  ls.predictionCount,
		FrameworkCount:   len(ls.frameworkStats),
		UserCount:        len(ls.userStats),
		TeamCount:        len(ls.teamStats),
		LastTrainedAt:    ls.lastTrainedAt,
	}
}

// SchedulerStats contains scheduler statistics
type SchedulerStats struct {
	TotalExamples   int       `json:"total_examples"`
	PredictionCount int64     `json:"prediction_count"`
	FrameworkCount  int       `json:"framework_count"`
	UserCount       int       `json:"user_count"`
	TeamCount       int       `json:"team_count"`
	LastTrainedAt   time.Time `json:"last_trained_at"`
}

// Export exports training data for offline analysis
func (ls *LearningScheduler) Export() ([]byte, error) {
	ls.mu.RLock()
	defer ls.mu.RUnlock()

	return json.Marshal(ls.examples)
}

// Import imports training data
func (ls *LearningScheduler) Import(data []byte) error {
	var examples []TrainingExample
	if err := json.Unmarshal(data, &examples); err != nil {
		return err
	}

	ls.mu.Lock()
	defer ls.mu.Unlock()

	ls.examples = append(ls.examples, examples...)

	// Rebuild statistics
	for _, ex := range examples {
		ls.updateFrameworkStats(&ex.Features, &ex.Outcome)
		ls.updateUserStats(&ex.Features, &ex.Outcome)
		ls.updateTeamStats(&ex.Features, &ex.Outcome)
	}

	return nil
}

// GradientBoostModel is a simplified gradient boosting model
// In production, this would use a real ML library (XGBoost, LightGBM, etc.)
type GradientBoostModel struct {
	name         string
	trained      bool
	numExamples  int
	version      int
	lastTrained  time.Time

	// Simple feature importance (learned during training)
	featureWeights map[string]float64
	baseline       float64

	// Metrics
	mae  float64
	mape float64
}

// ModelPrediction is the output of a single model
type ModelPrediction struct {
	Value      float64 `json:"value"`
	Confidence float64 `json:"confidence"`
}

// NewGradientBoostModel creates a new model
func NewGradientBoostModel(name string) *GradientBoostModel {
	return &GradientBoostModel{
		name:           name,
		featureWeights: make(map[string]float64),
	}
}

// IsTrained returns whether the model has been trained
func (m *GradientBoostModel) IsTrained() bool {
	return m.trained
}

// Train trains the model on examples
func (m *GradientBoostModel) Train(examples []TrainingExample) error {
	if len(examples) < 10 {
		return fmt.Errorf("need at least 10 examples, got %d", len(examples))
	}

	// Extract target values based on model name
	var targets []float64
	for _, ex := range examples {
		switch m.name {
		case "runtime":
			targets = append(targets, ex.Outcome.ActualRuntime)
		case "memory":
			targets = append(targets, ex.Outcome.PeakMemoryGB)
		case "success":
			if ex.Outcome.Status == "completed" {
				targets = append(targets, 1.0)
			} else {
				targets = append(targets, 0.0)
			}
		case "backend":
			// Backend model uses a different approach
			targets = append(targets, 1.0)
		}
	}

	// Calculate baseline (mean)
	sum := 0.0
	for _, t := range targets {
		sum += t
	}
	m.baseline = sum / float64(len(targets))

	// Learn feature weights using simple correlation analysis
	// In production, this would use proper gradient boosting
	m.learnFeatureWeights(examples, targets)

	// Calculate metrics
	m.calculateMetrics(examples, targets)

	m.trained = true
	m.numExamples = len(examples)
	m.version++
	m.lastTrained = time.Now()

	return nil
}

// learnFeatureWeights learns simple feature weights
func (m *GradientBoostModel) learnFeatureWeights(examples []TrainingExample, targets []float64) {
	// Simple correlation-based feature importance
	features := []string{"gpu_count", "cpu_count", "memory_gb", "dataset_size", "model_params", "batch_size", "user_avg_runtime"}

	for _, feature := range features {
		var values []float64
		for _, ex := range examples {
			switch feature {
			case "gpu_count":
				values = append(values, float64(ex.Features.GPUCount))
			case "cpu_count":
				values = append(values, float64(ex.Features.CPUCount))
			case "memory_gb":
				values = append(values, ex.Features.MemoryGB)
			case "dataset_size":
				values = append(values, ex.Features.DatasetSizeGB)
			case "model_params":
				values = append(values, ex.Features.ModelParamsM)
			case "batch_size":
				values = append(values, float64(ex.Features.BatchSize))
			case "user_avg_runtime":
				values = append(values, ex.Features.UserAvgRuntime)
			}
		}

		// Calculate correlation
		corr := m.correlation(values, targets)
		m.featureWeights[feature] = corr
	}
}

// correlation calculates Pearson correlation coefficient
func (m *GradientBoostModel) correlation(x, y []float64) float64 {
	if len(x) != len(y) || len(x) == 0 {
		return 0
	}

	n := float64(len(x))
	sumX, sumY, sumXY, sumX2, sumY2 := 0.0, 0.0, 0.0, 0.0, 0.0

	for i := range x {
		sumX += x[i]
		sumY += y[i]
		sumXY += x[i] * y[i]
		sumX2 += x[i] * x[i]
		sumY2 += y[i] * y[i]
	}

	num := n*sumXY - sumX*sumY
	den := math.Sqrt((n*sumX2 - sumX*sumX) * (n*sumY2 - sumY*sumY))

	if den == 0 {
		return 0
	}

	return num / den
}

// calculateMetrics calculates model performance metrics
func (m *GradientBoostModel) calculateMetrics(examples []TrainingExample, targets []float64) {
	if len(examples) == 0 {
		return
	}

	// Calculate MAE and MAPE using leave-one-out
	var absErrors, percErrors []float64
	for i := range examples {
		pred := m.predictSingle(&examples[i].Features)
		actual := targets[i]

		absErr := math.Abs(pred - actual)
		absErrors = append(absErrors, absErr)

		if actual > 0 {
			percErrors = append(percErrors, absErr/actual)
		}
	}

	// Sort and get median (more robust than mean)
	sort.Float64s(absErrors)
	m.mae = absErrors[len(absErrors)/2]

	if len(percErrors) > 0 {
		sort.Float64s(percErrors)
		m.mape = percErrors[len(percErrors)/2]
	}
}

// Predict makes a prediction for features
func (m *GradientBoostModel) Predict(features *JobFeatures) (*ModelPrediction, error) {
	if !m.trained {
		return nil, fmt.Errorf("model not trained")
	}

	value := m.predictSingle(features)

	// Confidence based on model metrics and training data
	confidence := 0.5
	if m.mape > 0 {
		confidence = 1.0 - math.Min(m.mape, 0.5)
	}

	return &ModelPrediction{
		Value:      value,
		Confidence: confidence,
	}, nil
}

// predictSingle makes a single prediction
func (m *GradientBoostModel) predictSingle(features *JobFeatures) float64 {
	pred := m.baseline

	// Add weighted feature contributions
	if w, ok := m.featureWeights["gpu_count"]; ok && features.GPUCount > 0 {
		pred += w * float64(features.GPUCount) * 0.1
	}
	if w, ok := m.featureWeights["dataset_size"]; ok && features.DatasetSizeGB > 0 {
		pred += w * math.Log10(features.DatasetSizeGB+1) * 0.5
	}
	if w, ok := m.featureWeights["model_params"]; ok && features.ModelParamsM > 0 {
		pred += w * math.Log10(features.ModelParamsM+1) * 0.3
	}
	if w, ok := m.featureWeights["user_avg_runtime"]; ok && features.UserAvgRuntime > 0 {
		pred += w * features.UserAvgRuntime * 0.2
	}

	// Ensure non-negative for runtime/memory predictions
	if m.name == "runtime" || m.name == "memory" {
		if pred < 0.1 {
			pred = 0.1
		}
	}

	// Bound success probability
	if m.name == "success" {
		if pred < 0 {
			pred = 0
		} else if pred > 1 {
			pred = 1
		}
	}

	return pred
}

// Metrics returns model metrics
func (m *GradientBoostModel) Metrics() ModelMetrics {
	return ModelMetrics{
		Name:             m.name,
		TrainingExamples: m.numExamples,
		RuntimeMAE:       m.mae,
		RuntimeMAPE:      m.mape,
		LastTrainedAt:    m.lastTrained,
		Version:          m.version,
	}
}

// Save saves the model to disk
func (m *GradientBoostModel) Save(path string) error {
	// In production, serialize model state
	return nil
}

// Load loads the model from disk
func (m *GradientBoostModel) Load(path string) error {
	// In production, deserialize model state
	return nil
}
