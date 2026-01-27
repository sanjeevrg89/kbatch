// Package intelligence provides ML-powered resource prediction and optimization
package intelligence

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// ResourcePredictor predicts optimal resource allocation based on historical data
type ResourcePredictor struct {
	mu sync.RWMutex

	// Historical job data
	history     []JobMetrics
	maxHistory  int

	// Learned patterns
	patterns    map[string]*ResourcePattern

	// Model weights (simple linear model)
	weights     *PredictionWeights

	// Configuration
	config      *PredictorConfig
}

// PredictorConfig configures the resource predictor
type PredictorConfig struct {
	MaxHistorySize    int
	MinSamplesForPrediction int
	ConfidenceThreshold     float64
	LearningRate            float64
	EnableAutoTuning        bool
}

// JobMetrics represents historical job execution metrics
type JobMetrics struct {
	// Job identification
	JobID       string    `json:"job_id"`
	JobName     string    `json:"job_name"`
	User        string    `json:"user"`
	Framework   string    `json:"framework"`
	Timestamp   time.Time `json:"timestamp"`

	// Requested resources
	RequestedGPUs    int     `json:"requested_gpus"`
	RequestedCPUs    int     `json:"requested_cpus"`
	RequestedMemoryGB float64 `json:"requested_memory_gb"`
	RequestedTimeHrs float64 `json:"requested_time_hrs"`

	// Actual usage
	ActualGPUUtilization  float64 `json:"actual_gpu_utilization"`   // 0-100%
	ActualGPUMemoryGB     float64 `json:"actual_gpu_memory_gb"`
	ActualCPUUtilization  float64 `json:"actual_cpu_utilization"`   // 0-100%
	ActualMemoryGB        float64 `json:"actual_memory_gb"`
	ActualRuntimeHrs      float64 `json:"actual_runtime_hrs"`

	// Peak usage
	PeakGPUUtilization    float64 `json:"peak_gpu_utilization"`
	PeakGPUMemoryGB       float64 `json:"peak_gpu_memory_gb"`
	PeakMemoryGB          float64 `json:"peak_memory_gb"`

	// Efficiency metrics
	GPUEfficiency         float64 `json:"gpu_efficiency"`          // actual/requested
	MemoryEfficiency      float64 `json:"memory_efficiency"`
	TimeEfficiency        float64 `json:"time_efficiency"`

	// Outcome
	Success              bool    `json:"success"`
	ExitCode             int     `json:"exit_code"`
	FailureReason        string  `json:"failure_reason,omitempty"`

	// Cost
	ActualCostUSD        float64 `json:"actual_cost_usd"`

	// Workload fingerprint (for pattern matching)
	ScriptHash           string  `json:"script_hash"`
	ModelSize            string  `json:"model_size,omitempty"`
	BatchSize            int     `json:"batch_size,omitempty"`
	DatasetSize          string  `json:"dataset_size,omitempty"`
}

// ResourcePattern represents a learned resource usage pattern
type ResourcePattern struct {
	Name           string
	Framework      string
	SampleCount    int
	LastUpdated    time.Time

	// Average utilization
	AvgGPUUtil     float64
	AvgCPUUtil     float64
	AvgMemoryUtil  float64
	AvgTimeRatio   float64 // actual/requested time

	// Standard deviation
	StdGPUUtil     float64
	StdCPUUtil     float64
	StdMemoryUtil  float64
	StdTimeRatio   float64

	// Confidence
	Confidence     float64
}

// PredictionWeights holds learned model weights
type PredictionWeights struct {
	// GPU prediction
	GPUBaseMultiplier     float64
	GPUFrameworkAdjust    map[string]float64
	GPUModelSizeAdjust    map[string]float64

	// Memory prediction
	MemoryBaseMultiplier  float64
	MemoryPerGPU          float64
	MemoryPerBatchSize    float64

	// Time prediction
	TimeBaseMultiplier    float64
	TimeScalingFactor     float64

	// Last updated
	LastTrained           time.Time
}

// ResourceRecommendation represents predicted optimal resources
type ResourceRecommendation struct {
	// Recommended resources
	GPUs              int     `json:"gpus"`
	CPUs              int     `json:"cpus"`
	MemoryGB          int     `json:"memory_gb"`
	TimeHrs           float64 `json:"time_hrs"`

	// Confidence and rationale
	Confidence        float64 `json:"confidence"`
	Rationale         string  `json:"rationale"`

	// Comparison to request
	GPUSavings        float64 `json:"gpu_savings_percent"`
	MemorySavings     float64 `json:"memory_savings_percent"`
	TimeSavings       float64 `json:"time_savings_percent"`
	CostSavings       float64 `json:"cost_savings_percent"`

	// Risk assessment
	OOMRisk           float64 `json:"oom_risk"`         // 0-1
	TimeoutRisk       float64 `json:"timeout_risk"`     // 0-1
	UnderutilizationRisk float64 `json:"underutilization_risk"` // 0-1

	// Alternative recommendations
	Conservative      *ResourceSet `json:"conservative,omitempty"`
	Aggressive        *ResourceSet `json:"aggressive,omitempty"`
}

// ResourceSet represents a set of resources
type ResourceSet struct {
	GPUs      int     `json:"gpus"`
	CPUs      int     `json:"cpus"`
	MemoryGB  int     `json:"memory_gb"`
	TimeHrs   float64 `json:"time_hrs"`
}

// NewResourcePredictor creates a new resource predictor
func NewResourcePredictor(config *PredictorConfig) *ResourcePredictor {
	if config == nil {
		config = &PredictorConfig{
			MaxHistorySize:          10000,
			MinSamplesForPrediction: 5,
			ConfidenceThreshold:     0.6,
			LearningRate:            0.01,
			EnableAutoTuning:        true,
		}
	}

	return &ResourcePredictor{
		history:    make([]JobMetrics, 0),
		maxHistory: config.MaxHistorySize,
		patterns:   make(map[string]*ResourcePattern),
		weights:    defaultWeights(),
		config:     config,
	}
}

func defaultWeights() *PredictionWeights {
	return &PredictionWeights{
		GPUBaseMultiplier:  0.85, // Most jobs over-request by ~15%
		GPUFrameworkAdjust: map[string]float64{
			"pytorch":    1.0,
			"tensorflow": 0.95,
			"jax":        0.90,
			"ray":        1.05,
		},
		GPUModelSizeAdjust: map[string]float64{
			"small":  0.7,
			"medium": 0.85,
			"large":  0.95,
			"xlarge": 1.0,
		},
		MemoryBaseMultiplier: 0.75, // Memory often over-requested by 25%
		MemoryPerGPU:         80,   // GB per GPU for ML workloads
		MemoryPerBatchSize:   0.1,  // GB per batch size unit
		TimeBaseMultiplier:   1.2,  // Add 20% buffer for time
		TimeScalingFactor:    0.9,  // Jobs often finish faster than estimated
		LastTrained:          time.Now(),
	}
}

// RecordJobMetrics records completed job metrics for learning
func (p *ResourcePredictor) RecordJobMetrics(metrics JobMetrics) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// Calculate efficiency metrics
	if metrics.RequestedGPUs > 0 {
		metrics.GPUEfficiency = metrics.ActualGPUUtilization / 100.0
	}
	if metrics.RequestedMemoryGB > 0 {
		metrics.MemoryEfficiency = metrics.ActualMemoryGB / metrics.RequestedMemoryGB
	}
	if metrics.RequestedTimeHrs > 0 {
		metrics.TimeEfficiency = metrics.ActualRuntimeHrs / metrics.RequestedTimeHrs
	}

	// Add to history
	p.history = append(p.history, metrics)

	// Trim history if needed
	if len(p.history) > p.maxHistory {
		p.history = p.history[len(p.history)-p.maxHistory:]
	}

	// Update patterns
	p.updatePatterns(metrics)

	// Periodically retrain weights
	if len(p.history)%100 == 0 && p.config.EnableAutoTuning {
		p.trainWeights()
	}
}

// updatePatterns updates resource patterns from new metrics
func (p *ResourcePredictor) updatePatterns(metrics JobMetrics) {
	key := p.patternKey(metrics)
	pattern, exists := p.patterns[key]

	if !exists {
		pattern = &ResourcePattern{
			Name:      key,
			Framework: metrics.Framework,
		}
		p.patterns[key] = pattern
	}

	// Update running statistics (Welford's algorithm)
	pattern.SampleCount++
	n := float64(pattern.SampleCount)

	// GPU utilization
	deltaGPU := metrics.ActualGPUUtilization - pattern.AvgGPUUtil
	pattern.AvgGPUUtil += deltaGPU / n
	delta2GPU := metrics.ActualGPUUtilization - pattern.AvgGPUUtil
	pattern.StdGPUUtil = math.Sqrt((pattern.StdGPUUtil*pattern.StdGPUUtil*(n-1) + deltaGPU*delta2GPU) / n)

	// CPU utilization
	deltaCPU := metrics.ActualCPUUtilization - pattern.AvgCPUUtil
	pattern.AvgCPUUtil += deltaCPU / n
	delta2CPU := metrics.ActualCPUUtilization - pattern.AvgCPUUtil
	pattern.StdCPUUtil = math.Sqrt((pattern.StdCPUUtil*pattern.StdCPUUtil*(n-1) + deltaCPU*delta2CPU) / n)

	// Memory utilization
	memUtil := 0.0
	if metrics.RequestedMemoryGB > 0 {
		memUtil = metrics.ActualMemoryGB / metrics.RequestedMemoryGB * 100
	}
	deltaMem := memUtil - pattern.AvgMemoryUtil
	pattern.AvgMemoryUtil += deltaMem / n
	delta2Mem := memUtil - pattern.AvgMemoryUtil
	pattern.StdMemoryUtil = math.Sqrt((pattern.StdMemoryUtil*pattern.StdMemoryUtil*(n-1) + deltaMem*delta2Mem) / n)

	// Time ratio
	timeRatio := 1.0
	if metrics.RequestedTimeHrs > 0 {
		timeRatio = metrics.ActualRuntimeHrs / metrics.RequestedTimeHrs
	}
	deltaTime := timeRatio - pattern.AvgTimeRatio
	pattern.AvgTimeRatio += deltaTime / n
	delta2Time := timeRatio - pattern.AvgTimeRatio
	pattern.StdTimeRatio = math.Sqrt((pattern.StdTimeRatio*pattern.StdTimeRatio*(n-1) + deltaTime*delta2Time) / n)

	// Update confidence based on sample count
	pattern.Confidence = math.Min(1.0, float64(pattern.SampleCount)/float64(p.config.MinSamplesForPrediction*10))
	pattern.LastUpdated = time.Now()
}

// patternKey generates a key for pattern matching
func (p *ResourcePredictor) patternKey(metrics JobMetrics) string {
	return fmt.Sprintf("%s:%s:%s", metrics.Framework, metrics.ModelSize, metrics.User)
}

// trainWeights retrains prediction weights from historical data
func (p *ResourcePredictor) trainWeights() {
	if len(p.history) < p.config.MinSamplesForPrediction {
		return
	}

	// Calculate average efficiency by framework
	frameworkEfficiency := make(map[string][]float64)
	for _, m := range p.history {
		if m.Success && m.GPUEfficiency > 0 {
			frameworkEfficiency[m.Framework] = append(frameworkEfficiency[m.Framework], m.GPUEfficiency)
		}
	}

	// Update framework adjustments
	for framework, efficiencies := range frameworkEfficiency {
		if len(efficiencies) >= p.config.MinSamplesForPrediction {
			avg := mean(efficiencies)
			p.weights.GPUFrameworkAdjust[framework] = avg
		}
	}

	// Calculate overall base multiplier
	var allEfficiencies []float64
	for _, m := range p.history {
		if m.Success && m.GPUEfficiency > 0 {
			allEfficiencies = append(allEfficiencies, m.GPUEfficiency)
		}
	}
	if len(allEfficiencies) >= p.config.MinSamplesForPrediction {
		p.weights.GPUBaseMultiplier = mean(allEfficiencies)
	}

	// Calculate memory multiplier
	var memEfficiencies []float64
	for _, m := range p.history {
		if m.Success && m.MemoryEfficiency > 0 && m.MemoryEfficiency < 2.0 {
			memEfficiencies = append(memEfficiencies, m.MemoryEfficiency)
		}
	}
	if len(memEfficiencies) >= p.config.MinSamplesForPrediction {
		p.weights.MemoryBaseMultiplier = mean(memEfficiencies)
	}

	// Calculate time multiplier
	var timeEfficiencies []float64
	for _, m := range p.history {
		if m.Success && m.TimeEfficiency > 0 && m.TimeEfficiency < 3.0 {
			timeEfficiencies = append(timeEfficiencies, m.TimeEfficiency)
		}
	}
	if len(timeEfficiencies) >= p.config.MinSamplesForPrediction {
		p.weights.TimeScalingFactor = mean(timeEfficiencies)
	}

	p.weights.LastTrained = time.Now()
}

// Predict generates resource recommendations for a job
func (p *ResourcePredictor) Predict(ctx context.Context, request *PredictionRequest) (*ResourceRecommendation, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	rec := &ResourceRecommendation{}

	// Find similar historical jobs
	similar := p.findSimilarJobs(request)

	// Calculate confidence based on similar jobs
	if len(similar) >= p.config.MinSamplesForPrediction {
		rec.Confidence = math.Min(1.0, float64(len(similar))/50.0)
	} else {
		rec.Confidence = 0.3 // Low confidence without historical data
	}

	// Predict GPUs
	rec.GPUs = p.predictGPUs(request, similar)
	if request.RequestedGPUs > 0 {
		rec.GPUSavings = float64(request.RequestedGPUs-rec.GPUs) / float64(request.RequestedGPUs) * 100
	}

	// Predict Memory
	rec.MemoryGB = p.predictMemory(request, similar)
	if request.RequestedMemoryGB > 0 {
		rec.MemorySavings = (request.RequestedMemoryGB - float64(rec.MemoryGB)) / request.RequestedMemoryGB * 100
	}

	// Predict CPUs
	rec.CPUs = p.predictCPUs(request, similar)

	// Predict Time
	rec.TimeHrs = p.predictTime(request, similar)
	if request.RequestedTimeHrs > 0 {
		rec.TimeSavings = (request.RequestedTimeHrs - rec.TimeHrs) / request.RequestedTimeHrs * 100
	}

	// Calculate cost savings
	rec.CostSavings = rec.GPUSavings * 0.7 + rec.TimeSavings * 0.3 // GPUs dominate cost

	// Assess risks
	rec.OOMRisk = p.assessOOMRisk(request, rec, similar)
	rec.TimeoutRisk = p.assessTimeoutRisk(request, rec, similar)
	rec.UnderutilizationRisk = p.assessUnderutilizationRisk(request, rec, similar)

	// Generate rationale
	rec.Rationale = p.generateRationale(request, rec, similar)

	// Generate alternatives
	rec.Conservative = p.conservativeRecommendation(request, rec)
	rec.Aggressive = p.aggressiveRecommendation(request, rec)

	return rec, nil
}

// PredictionRequest represents a resource prediction request
type PredictionRequest struct {
	// Requested resources
	RequestedGPUs     int
	RequestedCPUs     int
	RequestedMemoryGB float64
	RequestedTimeHrs  float64

	// Workload info
	Framework         string
	ModelSize         string
	BatchSize         int
	DatasetSize       string
	User              string
	ScriptHash        string

	// Optional: script content for analysis
	Script            string
}

// findSimilarJobs finds similar historical jobs
func (p *ResourcePredictor) findSimilarJobs(request *PredictionRequest) []JobMetrics {
	var similar []JobMetrics

	for _, m := range p.history {
		if !m.Success {
			continue // Only learn from successful jobs
		}

		score := p.similarityScore(request, &m)
		if score > 0.5 {
			similar = append(similar, m)
		}
	}

	// Sort by similarity (most similar first)
	sort.Slice(similar, func(i, j int) bool {
		return p.similarityScore(request, &similar[i]) > p.similarityScore(request, &similar[j])
	})

	// Return top matches
	if len(similar) > 100 {
		similar = similar[:100]
	}

	return similar
}

// similarityScore calculates similarity between request and historical job
func (p *ResourcePredictor) similarityScore(request *PredictionRequest, metrics *JobMetrics) float64 {
	score := 0.0
	weights := 0.0

	// Framework match (high weight)
	if request.Framework != "" && request.Framework == metrics.Framework {
		score += 0.3
	}
	weights += 0.3

	// Model size match
	if request.ModelSize != "" && request.ModelSize == metrics.ModelSize {
		score += 0.2
	}
	weights += 0.2

	// User match (same user's jobs are more predictive)
	if request.User != "" && request.User == metrics.User {
		score += 0.15
	}
	weights += 0.15

	// Script hash match (exact same script)
	if request.ScriptHash != "" && request.ScriptHash == metrics.ScriptHash {
		score += 0.25
	}
	weights += 0.25

	// GPU count similarity
	if request.RequestedGPUs > 0 && metrics.RequestedGPUs > 0 {
		gpuRatio := float64(min(request.RequestedGPUs, metrics.RequestedGPUs)) /
			float64(max(request.RequestedGPUs, metrics.RequestedGPUs))
		score += 0.1 * gpuRatio
	}
	weights += 0.1

	return score / weights
}

// predictGPUs predicts optimal GPU count
func (p *ResourcePredictor) predictGPUs(request *PredictionRequest, similar []JobMetrics) int {
	if request.RequestedGPUs == 0 {
		return 0
	}

	// Start with requested
	predicted := float64(request.RequestedGPUs)

	// Apply base multiplier
	predicted *= p.weights.GPUBaseMultiplier

	// Apply framework adjustment
	if adj, ok := p.weights.GPUFrameworkAdjust[request.Framework]; ok {
		predicted *= adj
	}

	// Apply model size adjustment
	if adj, ok := p.weights.GPUModelSizeAdjust[request.ModelSize]; ok {
		predicted *= adj
	}

	// Learn from similar jobs
	if len(similar) >= p.config.MinSamplesForPrediction {
		var utilizations []float64
		for _, m := range similar {
			if m.ActualGPUUtilization > 0 {
				utilizations = append(utilizations, m.ActualGPUUtilization)
			}
		}
		if len(utilizations) > 0 {
			avgUtil := mean(utilizations)
			// If similar jobs only used X% of GPUs, we can reduce
			predicted *= (avgUtil / 100.0 * 1.2) // Add 20% buffer
		}
	}

	// Ensure minimum of 1 and not more than requested
	result := int(math.Ceil(predicted))
	if result < 1 {
		result = 1
	}
	if result > request.RequestedGPUs {
		result = request.RequestedGPUs
	}

	return result
}

// predictMemory predicts optimal memory
func (p *ResourcePredictor) predictMemory(request *PredictionRequest, similar []JobMetrics) int {
	if request.RequestedMemoryGB == 0 {
		// Estimate based on GPUs
		return request.RequestedGPUs * int(p.weights.MemoryPerGPU)
	}

	predicted := request.RequestedMemoryGB * p.weights.MemoryBaseMultiplier

	// Learn from similar jobs
	if len(similar) >= p.config.MinSamplesForPrediction {
		var peakMemories []float64
		for _, m := range similar {
			if m.PeakMemoryGB > 0 {
				peakMemories = append(peakMemories, m.PeakMemoryGB)
			}
		}
		if len(peakMemories) > 0 {
			avgPeak := mean(peakMemories)
			predicted = avgPeak * 1.25 // Add 25% buffer above peak
		}
	}

	// Ensure reasonable bounds
	result := int(math.Ceil(predicted))
	if result < 1 {
		result = 1
	}

	return result
}

// predictCPUs predicts optimal CPU count
func (p *ResourcePredictor) predictCPUs(request *PredictionRequest, similar []JobMetrics) int {
	if request.RequestedCPUs == 0 {
		// Estimate: 4-8 CPUs per GPU for data loading
		return request.RequestedGPUs * 6
	}

	// CPUs are usually over-provisioned
	predicted := float64(request.RequestedCPUs) * 0.7

	// Learn from similar jobs
	if len(similar) >= p.config.MinSamplesForPrediction {
		var cpuUtils []float64
		for _, m := range similar {
			if m.ActualCPUUtilization > 0 {
				cpuUtils = append(cpuUtils, m.ActualCPUUtilization)
			}
		}
		if len(cpuUtils) > 0 {
			avgUtil := mean(cpuUtils)
			// Scale based on utilization
			predicted = float64(request.RequestedCPUs) * (avgUtil / 100.0) * 1.3
		}
	}

	result := int(math.Ceil(predicted))
	if result < 1 {
		result = 1
	}

	return result
}

// predictTime predicts optimal time limit
func (p *ResourcePredictor) predictTime(request *PredictionRequest, similar []JobMetrics) float64 {
	if request.RequestedTimeHrs == 0 {
		return 1.0 // Default 1 hour
	}

	// Start with requested time adjusted by scaling factor
	predicted := request.RequestedTimeHrs * p.weights.TimeScalingFactor

	// Learn from similar jobs
	if len(similar) >= p.config.MinSamplesForPrediction {
		var timeRatios []float64
		for _, m := range similar {
			if m.TimeEfficiency > 0 && m.TimeEfficiency < 2.0 {
				timeRatios = append(timeRatios, m.TimeEfficiency)
			}
		}
		if len(timeRatios) > 0 {
			avgRatio := mean(timeRatios)
			predicted = request.RequestedTimeHrs * avgRatio * p.weights.TimeBaseMultiplier
		}
	}

	// Minimum 10 minutes
	if predicted < 0.17 {
		predicted = 0.17
	}

	return predicted
}

// assessOOMRisk assesses risk of out-of-memory failure
func (p *ResourcePredictor) assessOOMRisk(request *PredictionRequest, rec *ResourceRecommendation, similar []JobMetrics) float64 {
	if len(similar) == 0 {
		return 0.3 // Unknown risk
	}

	// Count OOM failures in similar jobs
	oomCount := 0
	for _, m := range similar {
		if !m.Success && (m.FailureReason == "OOM" || m.ExitCode == 137) {
			oomCount++
		}
	}

	baseRisk := float64(oomCount) / float64(len(similar))

	// Increase risk if recommending less memory than peak usage
	if len(similar) > 0 {
		var peakMemories []float64
		for _, m := range similar {
			if m.PeakMemoryGB > 0 {
				peakMemories = append(peakMemories, m.PeakMemoryGB)
			}
		}
		if len(peakMemories) > 0 {
			maxPeak := maxFloat(peakMemories...)
			if float64(rec.MemoryGB) < maxPeak*1.1 {
				baseRisk += 0.2
			}
		}
	}

	return math.Min(1.0, baseRisk)
}

// assessTimeoutRisk assesses risk of timeout
func (p *ResourcePredictor) assessTimeoutRisk(request *PredictionRequest, rec *ResourceRecommendation, similar []JobMetrics) float64 {
	if len(similar) == 0 {
		return 0.2
	}

	// Count timeouts
	timeoutCount := 0
	for _, m := range similar {
		if !m.Success && m.FailureReason == "TIMEOUT" {
			timeoutCount++
		}
	}

	baseRisk := float64(timeoutCount) / float64(len(similar))

	// Increase risk if recommending less time than similar jobs took
	var runtimes []float64
	for _, m := range similar {
		if m.ActualRuntimeHrs > 0 {
			runtimes = append(runtimes, m.ActualRuntimeHrs)
		}
	}
	if len(runtimes) > 0 {
		maxRuntime := maxFloat(runtimes...)
		if rec.TimeHrs < maxRuntime*1.1 {
			baseRisk += 0.3
		}
	}

	return math.Min(1.0, baseRisk)
}

// assessUnderutilizationRisk assesses risk of resource underutilization
func (p *ResourcePredictor) assessUnderutilizationRisk(request *PredictionRequest, rec *ResourceRecommendation, similar []JobMetrics) float64 {
	// If we're recommending similar to what was requested, low risk
	if rec.GPUSavings < 10 && rec.MemorySavings < 20 {
		return 0.1
	}

	// Higher savings = higher risk of underutilization
	return math.Min(1.0, (rec.GPUSavings+rec.MemorySavings)/200.0)
}

// generateRationale generates human-readable rationale
func (p *ResourcePredictor) generateRationale(request *PredictionRequest, rec *ResourceRecommendation, similar []JobMetrics) string {
	parts := []string{}

	if len(similar) >= p.config.MinSamplesForPrediction {
		parts = append(parts, fmt.Sprintf("Based on %d similar historical jobs", len(similar)))
	} else {
		parts = append(parts, "Limited historical data - using default estimates")
	}

	if rec.GPUSavings > 10 {
		parts = append(parts, fmt.Sprintf("Similar jobs used only %.0f%% of requested GPUs on average", 100-rec.GPUSavings))
	}

	if rec.MemorySavings > 20 {
		parts = append(parts, fmt.Sprintf("Peak memory usage was %.0f%% below request", rec.MemorySavings))
	}

	if rec.OOMRisk > 0.3 {
		parts = append(parts, "Note: Some similar jobs experienced OOM - recommendation includes safety margin")
	}

	return fmt.Sprintf("%s.", joinWithAnd(parts))
}

func (p *ResourcePredictor) conservativeRecommendation(request *PredictionRequest, rec *ResourceRecommendation) *ResourceSet {
	return &ResourceSet{
		GPUs:     min(request.RequestedGPUs, int(float64(rec.GPUs)*1.2)),
		CPUs:     min(request.RequestedCPUs, int(float64(rec.CPUs)*1.2)),
		MemoryGB: min(int(request.RequestedMemoryGB), int(float64(rec.MemoryGB)*1.3)),
		TimeHrs:  minFloat(request.RequestedTimeHrs, rec.TimeHrs*1.3),
	}
}

func (p *ResourcePredictor) aggressiveRecommendation(request *PredictionRequest, rec *ResourceRecommendation) *ResourceSet {
	return &ResourceSet{
		GPUs:     maxInt(1, int(float64(rec.GPUs)*0.8)),
		CPUs:     maxInt(1, int(float64(rec.CPUs)*0.7)),
		MemoryGB: maxInt(1, int(float64(rec.MemoryGB)*0.8)),
		TimeHrs:  maxFloat(0.1, rec.TimeHrs*0.8),
	}
}

// GetPatterns returns current learned patterns
func (p *ResourcePredictor) GetPatterns() map[string]*ResourcePattern {
	p.mu.RLock()
	defer p.mu.RUnlock()

	result := make(map[string]*ResourcePattern)
	for k, v := range p.patterns {
		result[k] = v
	}
	return result
}

// GetWeights returns current model weights
func (p *ResourcePredictor) GetWeights() *PredictionWeights {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.weights
}

// ExportHistory exports history for backup/transfer
func (p *ResourcePredictor) ExportHistory() ([]byte, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return json.Marshal(p.history)
}

// ImportHistory imports history from backup
func (p *ResourcePredictor) ImportHistory(data []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	var history []JobMetrics
	if err := json.Unmarshal(data, &history); err != nil {
		return err
	}

	p.history = append(p.history, history...)
	if len(p.history) > p.maxHistory {
		p.history = p.history[len(p.history)-p.maxHistory:]
	}

	// Rebuild patterns
	for _, m := range history {
		p.updatePatterns(m)
	}

	// Retrain
	p.trainWeights()

	return nil
}

// Helper functions
func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxFloat(values ...float64) float64 {
	if len(values) == 0 {
		return 0
	}
	m := values[0]
	for _, v := range values[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func joinWithAnd(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return fmt.Sprintf("%s, and %s",
		strings.Join(parts[:len(parts)-1], ", "),
		parts[len(parts)-1])
}
