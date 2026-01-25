// Package observability provides training observability, metrics, and anomaly detection
// Implements Hinton's requirements for catching training failures early
package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sync"
	"time"
)

// TrainingObserver monitors training jobs in real-time
type TrainingObserver struct {
	mu sync.RWMutex

	// Active training jobs
	jobs map[string]*TrainingJobMetrics

	// Anomaly detection
	detector *AnomalyDetector

	// Alert manager
	alertManager *TrainingAlertManager

	// Configuration
	config *ObserverConfig

	ctx    context.Context
	cancel context.CancelFunc
}

// ObserverConfig configures the training observer
type ObserverConfig struct {
	// Metrics collection
	MetricsPort        int           // Port to receive metrics (default 9090)
	CollectionInterval time.Duration

	// Anomaly detection thresholds
	MaxGradientNorm        float64 // Default 1000 - gradient explosion
	MinGradientNorm        float64 // Default 1e-7 - vanishing gradients
	MaxLossSpike           float64 // % increase that triggers alert
	NaNCheckEnabled        bool
	DivergenceWindowSteps  int // Steps to detect divergence trend

	// Alerting
	AlertWebhooks   []string
	SlackWebhook    string
	PagerDutyKey    string
	AlertCooldown   time.Duration // Don't repeat same alert within this window

	// Integration
	TensorBoardEnabled bool
	WandBEnabled       bool
	MLflowEnabled      bool
}

// DefaultObserverConfig returns production-ready defaults
func DefaultObserverConfig() *ObserverConfig {
	return &ObserverConfig{
		MetricsPort:            9090,
		CollectionInterval:     10 * time.Second,
		MaxGradientNorm:        1000.0,
		MinGradientNorm:        1e-7,
		MaxLossSpike:           50.0, // 50% increase
		NaNCheckEnabled:        true,
		DivergenceWindowSteps:  100,
		AlertCooldown:          5 * time.Minute,
		TensorBoardEnabled:     true,
		WandBEnabled:           false,
		MLflowEnabled:          false,
	}
}

// TrainingMetrics represents a single metrics snapshot from a training job
type TrainingMetrics struct {
	// Identification
	JobID     string `json:"job_id"`
	JobName   string `json:"job_name"`
	Framework string `json:"framework"` // pytorch, tensorflow, jax

	// Training progress
	Epoch       int   `json:"epoch"`
	Step        int   `json:"step"`
	GlobalStep  int64 `json:"global_step"`
	TotalSteps  int64 `json:"total_steps,omitempty"`

	// Loss metrics
	Loss            float64  `json:"loss"`
	TrainingLoss    float64  `json:"training_loss"`
	ValidationLoss  *float64 `json:"validation_loss,omitempty"`
	LossHistory     []float64 `json:"-"` // Internal, not serialized

	// Accuracy metrics
	Accuracy           *float64 `json:"accuracy,omitempty"`
	ValidationAccuracy *float64 `json:"validation_accuracy,omitempty"`
	TopKAccuracy       *float64 `json:"top_k_accuracy,omitempty"`

	// Gradient metrics (critical for detecting issues)
	GradientNorm     float64            `json:"gradient_norm"`
	GradientNormPerLayer map[string]float64 `json:"gradient_norm_per_layer,omitempty"`
	GradientClipped  bool               `json:"gradient_clipped"`
	GradientScale    float64            `json:"gradient_scale,omitempty"` // For mixed precision

	// Learning rate
	LearningRate     float64 `json:"learning_rate"`
	LRSchedulerStep  int     `json:"lr_scheduler_step,omitempty"`

	// Throughput
	SamplesPerSecond   float64 `json:"samples_per_second"`
	TokensPerSecond    float64 `json:"tokens_per_second,omitempty"` // For LLMs
	BatchSize          int     `json:"batch_size"`
	EffectiveBatchSize int     `json:"effective_batch_size,omitempty"` // With gradient accumulation

	// GPU metrics (aggregated across all GPUs)
	GPUUtilization    float64 `json:"gpu_utilization"`     // Average 0-1
	GPUMemoryUsed     int64   `json:"gpu_memory_used"`     // Bytes
	GPUMemoryTotal    int64   `json:"gpu_memory_total"`    // Bytes
	GPUMemoryUtil     float64 `json:"gpu_memory_util"`     // 0-1

	// Communication (for distributed training)
	AllReduceTime     float64 `json:"all_reduce_time_ms,omitempty"`
	DataLoadTime      float64 `json:"data_load_time_ms,omitempty"`
	ForwardTime       float64 `json:"forward_time_ms,omitempty"`
	BackwardTime      float64 `json:"backward_time_ms,omitempty"`

	// Timestamps
	Timestamp   time.Time `json:"timestamp"`
	StepTime    float64   `json:"step_time_ms"`
	EpochTime   float64   `json:"epoch_time_seconds,omitempty"`

	// Custom metrics
	CustomMetrics map[string]float64 `json:"custom_metrics,omitempty"`
}

// TrainingJobMetrics tracks all metrics for a training job
type TrainingJobMetrics struct {
	JobID        string
	JobName      string
	Framework    string
	StartTime    time.Time
	LastUpdate   time.Time

	// Current metrics
	Current *TrainingMetrics

	// History for trend analysis
	LossHistory          []float64
	GradientNormHistory  []float64
	LearningRateHistory  []float64
	ThroughputHistory    []float64

	// Statistics
	MinLoss      float64
	MaxLoss      float64
	AvgLoss      float64
	BestEpoch    int
	TotalSteps   int64

	// Anomalies detected
	Anomalies []TrainingAnomaly
}

// NewTrainingObserver creates a training observer
func NewTrainingObserver(config *ObserverConfig) *TrainingObserver {
	if config == nil {
		config = DefaultObserverConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	observer := &TrainingObserver{
		jobs:         make(map[string]*TrainingJobMetrics),
		detector:     NewAnomalyDetector(config),
		alertManager: NewTrainingAlertManager(config),
		config:       config,
		ctx:          ctx,
		cancel:       cancel,
	}

	return observer
}

// Start starts the training observer
func (o *TrainingObserver) Start() error {
	// Start metrics HTTP server
	go o.startMetricsServer()

	// Start anomaly detection loop
	go o.anomalyDetectionLoop()

	return nil
}

// Stop stops the observer
func (o *TrainingObserver) Stop() {
	o.cancel()
}

func (o *TrainingObserver) startMetricsServer() {
	mux := http.NewServeMux()

	// Endpoint for receiving metrics from training jobs
	mux.HandleFunc("/metrics", o.handleMetricsPost)

	// Endpoint for TensorBoard callback
	mux.HandleFunc("/tensorboard", o.handleTensorBoard)

	// Endpoint for W&B webhook
	mux.HandleFunc("/wandb", o.handleWandB)

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", o.config.MetricsPort),
		Handler: mux,
	}

	fmt.Printf("[Training Observer] Listening on port %d\n", o.config.MetricsPort)

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Printf("[Training Observer] Server error: %v\n", err)
	}
}

func (o *TrainingObserver) handleMetricsPost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var metrics TrainingMetrics
	if err := json.NewDecoder(r.Body).Decode(&metrics); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	metrics.Timestamp = time.Now()

	// Process metrics
	o.RecordMetrics(&metrics)

	w.WriteHeader(http.StatusOK)
}

func (o *TrainingObserver) handleTensorBoard(w http.ResponseWriter, r *http.Request) {
	// Parse TensorBoard scalar data and convert to TrainingMetrics
	// TensorBoard sends data in a specific format

	w.WriteHeader(http.StatusOK)
}

func (o *TrainingObserver) handleWandB(w http.ResponseWriter, r *http.Request) {
	// Parse W&B webhook payload
	// W&B can send real-time metrics via webhooks

	w.WriteHeader(http.StatusOK)
}

// RecordMetrics records metrics from a training job
func (o *TrainingObserver) RecordMetrics(metrics *TrainingMetrics) {
	o.mu.Lock()
	defer o.mu.Unlock()

	job, exists := o.jobs[metrics.JobID]
	if !exists {
		job = &TrainingJobMetrics{
			JobID:     metrics.JobID,
			JobName:   metrics.JobName,
			Framework: metrics.Framework,
			StartTime: time.Now(),
			MinLoss:   math.MaxFloat64,
			MaxLoss:   -math.MaxFloat64,
		}
		o.jobs[metrics.JobID] = job
	}

	job.Current = metrics
	job.LastUpdate = time.Now()
	job.TotalSteps = int64(metrics.Step)

	// Update history
	job.LossHistory = append(job.LossHistory, metrics.Loss)
	job.GradientNormHistory = append(job.GradientNormHistory, metrics.GradientNorm)
	job.LearningRateHistory = append(job.LearningRateHistory, metrics.LearningRate)
	job.ThroughputHistory = append(job.ThroughputHistory, metrics.SamplesPerSecond)

	// Keep history bounded
	maxHistory := 10000
	if len(job.LossHistory) > maxHistory {
		job.LossHistory = job.LossHistory[len(job.LossHistory)-maxHistory:]
		job.GradientNormHistory = job.GradientNormHistory[len(job.GradientNormHistory)-maxHistory:]
	}

	// Update statistics
	if metrics.Loss < job.MinLoss {
		job.MinLoss = metrics.Loss
		job.BestEpoch = metrics.Epoch
	}
	if metrics.Loss > job.MaxLoss {
		job.MaxLoss = metrics.Loss
	}

	// Calculate running average
	sum := 0.0
	for _, l := range job.LossHistory {
		sum += l
	}
	job.AvgLoss = sum / float64(len(job.LossHistory))

	// Check for anomalies
	anomalies := o.detector.DetectAnomalies(job, metrics)
	for _, anomaly := range anomalies {
		job.Anomalies = append(job.Anomalies, anomaly)
		o.alertManager.SendAlert(anomaly)
	}
}

// GetJobMetrics returns metrics for a specific job
func (o *TrainingObserver) GetJobMetrics(jobID string) (*TrainingJobMetrics, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()

	job, exists := o.jobs[jobID]
	if !exists {
		return nil, fmt.Errorf("job %s not found", jobID)
	}

	return job, nil
}

// GetAllJobs returns all tracked training jobs
func (o *TrainingObserver) GetAllJobs() []*TrainingJobMetrics {
	o.mu.RLock()
	defer o.mu.RUnlock()

	jobs := make([]*TrainingJobMetrics, 0, len(o.jobs))
	for _, job := range o.jobs {
		jobs = append(jobs, job)
	}
	return jobs
}

func (o *TrainingObserver) anomalyDetectionLoop() {
	ticker := time.NewTicker(o.config.CollectionInterval)
	defer ticker.Stop()

	for {
		select {
		case <-o.ctx.Done():
			return
		case <-ticker.C:
			o.checkAllJobsForAnomalies()
		}
	}
}

func (o *TrainingObserver) checkAllJobsForAnomalies() {
	o.mu.RLock()
	defer o.mu.RUnlock()

	for _, job := range o.jobs {
		if job.Current == nil {
			continue
		}

		// Check for stalled training (no updates)
		if time.Since(job.LastUpdate) > 5*time.Minute {
			anomaly := TrainingAnomaly{
				Type:      AnomalyTrainingStalled,
				Severity:  "warning",
				JobID:     job.JobID,
				Message:   fmt.Sprintf("No metrics received for %v", time.Since(job.LastUpdate)),
				Timestamp: time.Now(),
			}
			o.alertManager.SendAlert(anomaly)
		}
	}
}

// AnomalyDetector detects training anomalies
type AnomalyDetector struct {
	config *ObserverConfig

	// Alert cooldowns to prevent spam
	lastAlerts map[string]time.Time
	mu         sync.Mutex
}

// NewAnomalyDetector creates an anomaly detector
func NewAnomalyDetector(config *ObserverConfig) *AnomalyDetector {
	return &AnomalyDetector{
		config:     config,
		lastAlerts: make(map[string]time.Time),
	}
}

// TrainingAnomaly represents a detected training anomaly
type TrainingAnomaly struct {
	Type      AnomalyType `json:"type"`
	Severity  string      `json:"severity"` // critical, warning, info
	JobID     string      `json:"job_id"`
	Message   string      `json:"message"`
	Metric    string      `json:"metric,omitempty"`
	Value     float64     `json:"value,omitempty"`
	Threshold float64     `json:"threshold,omitempty"`
	Timestamp time.Time   `json:"timestamp"`
	Step      int         `json:"step,omitempty"`
	Epoch     int         `json:"epoch,omitempty"`
}

// AnomalyType categorizes training anomalies
type AnomalyType string

const (
	AnomalyNaNLoss           AnomalyType = "nan_loss"
	AnomalyNaNGradient       AnomalyType = "nan_gradient"
	AnomalyGradientExplosion AnomalyType = "gradient_explosion"
	AnomalyGradientVanishing AnomalyType = "gradient_vanishing"
	AnomalyLossSpike         AnomalyType = "loss_spike"
	AnomalyLossDiverging     AnomalyType = "loss_diverging"
	AnomalyLossPlateaued     AnomalyType = "loss_plateaued"
	AnomalyLowThroughput     AnomalyType = "low_throughput"
	AnomalyTrainingStalled   AnomalyType = "training_stalled"
	AnomalyOOM               AnomalyType = "out_of_memory"
)

// DetectAnomalies checks metrics for anomalies
func (d *AnomalyDetector) DetectAnomalies(job *TrainingJobMetrics, metrics *TrainingMetrics) []TrainingAnomaly {
	var anomalies []TrainingAnomaly

	// NaN checks (most critical)
	if d.config.NaNCheckEnabled {
		if math.IsNaN(metrics.Loss) || math.IsInf(metrics.Loss, 0) {
			anomalies = append(anomalies, TrainingAnomaly{
				Type:      AnomalyNaNLoss,
				Severity:  "critical",
				JobID:     metrics.JobID,
				Message:   "Loss is NaN or Inf - training has diverged",
				Metric:    "loss",
				Value:     metrics.Loss,
				Timestamp: time.Now(),
				Step:      metrics.Step,
				Epoch:     metrics.Epoch,
			})
		}

		if math.IsNaN(metrics.GradientNorm) || math.IsInf(metrics.GradientNorm, 0) {
			anomalies = append(anomalies, TrainingAnomaly{
				Type:      AnomalyNaNGradient,
				Severity:  "critical",
				JobID:     metrics.JobID,
				Message:   "Gradient norm is NaN or Inf",
				Metric:    "gradient_norm",
				Value:     metrics.GradientNorm,
				Timestamp: time.Now(),
				Step:      metrics.Step,
				Epoch:     metrics.Epoch,
			})
		}
	}

	// Gradient explosion
	if metrics.GradientNorm > d.config.MaxGradientNorm {
		if d.shouldAlert(fmt.Sprintf("%s:gradient_explosion", metrics.JobID)) {
			anomalies = append(anomalies, TrainingAnomaly{
				Type:      AnomalyGradientExplosion,
				Severity:  "critical",
				JobID:     metrics.JobID,
				Message:   fmt.Sprintf("Gradient explosion detected: norm %.2f > threshold %.2f", metrics.GradientNorm, d.config.MaxGradientNorm),
				Metric:    "gradient_norm",
				Value:     metrics.GradientNorm,
				Threshold: d.config.MaxGradientNorm,
				Timestamp: time.Now(),
				Step:      metrics.Step,
				Epoch:     metrics.Epoch,
			})
		}
	}

	// Gradient vanishing
	if metrics.GradientNorm > 0 && metrics.GradientNorm < d.config.MinGradientNorm {
		if d.shouldAlert(fmt.Sprintf("%s:gradient_vanishing", metrics.JobID)) {
			anomalies = append(anomalies, TrainingAnomaly{
				Type:      AnomalyGradientVanishing,
				Severity:  "warning",
				JobID:     metrics.JobID,
				Message:   fmt.Sprintf("Vanishing gradients detected: norm %.2e < threshold %.2e", metrics.GradientNorm, d.config.MinGradientNorm),
				Metric:    "gradient_norm",
				Value:     metrics.GradientNorm,
				Threshold: d.config.MinGradientNorm,
				Timestamp: time.Now(),
				Step:      metrics.Step,
				Epoch:     metrics.Epoch,
			})
		}
	}

	// Loss spike detection
	if len(job.LossHistory) > 1 {
		prevLoss := job.LossHistory[len(job.LossHistory)-2]
		if prevLoss > 0 {
			percentChange := ((metrics.Loss - prevLoss) / prevLoss) * 100
			if percentChange > d.config.MaxLossSpike {
				if d.shouldAlert(fmt.Sprintf("%s:loss_spike", metrics.JobID)) {
					anomalies = append(anomalies, TrainingAnomaly{
						Type:      AnomalyLossSpike,
						Severity:  "warning",
						JobID:     metrics.JobID,
						Message:   fmt.Sprintf("Loss spiked by %.1f%% (%.4f -> %.4f)", percentChange, prevLoss, metrics.Loss),
						Metric:    "loss",
						Value:     metrics.Loss,
						Threshold: d.config.MaxLossSpike,
						Timestamp: time.Now(),
						Step:      metrics.Step,
						Epoch:     metrics.Epoch,
					})
				}
			}
		}
	}

	// Loss divergence detection (trend over window)
	if len(job.LossHistory) >= d.config.DivergenceWindowSteps {
		window := job.LossHistory[len(job.LossHistory)-d.config.DivergenceWindowSteps:]
		if d.isMonotonicallyIncreasing(window) {
			if d.shouldAlert(fmt.Sprintf("%s:loss_diverging", metrics.JobID)) {
				anomalies = append(anomalies, TrainingAnomaly{
					Type:      AnomalyLossDiverging,
					Severity:  "warning",
					JobID:     metrics.JobID,
					Message:   fmt.Sprintf("Loss has been increasing for %d steps", d.config.DivergenceWindowSteps),
					Metric:    "loss",
					Value:     metrics.Loss,
					Timestamp: time.Now(),
					Step:      metrics.Step,
					Epoch:     metrics.Epoch,
				})
			}
		}
	}

	// GPU memory (near OOM)
	if metrics.GPUMemoryUtil > 0.95 {
		if d.shouldAlert(fmt.Sprintf("%s:near_oom", metrics.JobID)) {
			anomalies = append(anomalies, TrainingAnomaly{
				Type:      AnomalyOOM,
				Severity:  "warning",
				JobID:     metrics.JobID,
				Message:   fmt.Sprintf("GPU memory utilization at %.1f%% - risk of OOM", metrics.GPUMemoryUtil*100),
				Metric:    "gpu_memory_util",
				Value:     metrics.GPUMemoryUtil,
				Threshold: 0.95,
				Timestamp: time.Now(),
				Step:      metrics.Step,
			})
		}
	}

	return anomalies
}

func (d *AnomalyDetector) shouldAlert(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	lastAlert, exists := d.lastAlerts[key]
	if exists && time.Since(lastAlert) < d.config.AlertCooldown {
		return false
	}

	d.lastAlerts[key] = time.Now()
	return true
}

func (d *AnomalyDetector) isMonotonicallyIncreasing(values []float64) bool {
	if len(values) < 2 {
		return false
	}

	increasingCount := 0
	for i := 1; i < len(values); i++ {
		if values[i] > values[i-1] {
			increasingCount++
		}
	}

	// Allow some noise: 80% of steps must be increasing
	return float64(increasingCount)/float64(len(values)-1) > 0.8
}

// TrainingAlertManager handles training alerts
type TrainingAlertManager struct {
	config   *ObserverConfig
	webhooks []string
}

// NewTrainingAlertManager creates an alert manager
func NewTrainingAlertManager(config *ObserverConfig) *TrainingAlertManager {
	return &TrainingAlertManager{
		config:   config,
		webhooks: config.AlertWebhooks,
	}
}

// SendAlert sends a training anomaly alert
func (m *TrainingAlertManager) SendAlert(anomaly TrainingAnomaly) {
	// Log alert
	emoji := "⚠️"
	if anomaly.Severity == "critical" {
		emoji = "🚨"
	}

	fmt.Printf("%s [TRAINING ALERT] %s: %s (job: %s, step: %d)\n",
		emoji, anomaly.Type, anomaly.Message, anomaly.JobID, anomaly.Step)

	// Send to webhooks
	for _, webhook := range m.webhooks {
		go m.sendToWebhook(webhook, anomaly)
	}

	// Send to Slack if configured
	if m.config.SlackWebhook != "" {
		go m.sendToSlack(anomaly)
	}

	// Send to PagerDuty if critical
	if anomaly.Severity == "critical" && m.config.PagerDutyKey != "" {
		go m.sendToPagerDuty(anomaly)
	}
}

func (m *TrainingAlertManager) sendToWebhook(url string, anomaly TrainingAnomaly) {
	// In production: HTTP POST JSON to webhook
	fmt.Printf("[Training Alert] Would POST to %s\n", url)
}

func (m *TrainingAlertManager) sendToSlack(anomaly TrainingAnomaly) {
	// Format Slack message
	color := "#ff9900" // warning
	if anomaly.Severity == "critical" {
		color = "#ff0000"
	}

	_ = color // Would use in Slack attachment

	fmt.Printf("[Training Alert] Would send to Slack: %s\n", anomaly.Message)
}

func (m *TrainingAlertManager) sendToPagerDuty(anomaly TrainingAnomaly) {
	// Create PagerDuty incident
	fmt.Printf("[Training Alert] Would create PagerDuty incident: %s\n", anomaly.Message)
}

// TrainingCallback is a Python-side callback helper
// Usage: from quantum.callbacks import QuantumCallback
type TrainingCallback struct {
	ObserverURL string
	JobID       string
	JobName     string
	Framework   string
}

// GeneratePythonCallback generates Python code for training callback
func GeneratePythonCallback(observerURL, jobID, jobName, framework string) string {
	return fmt.Sprintf(`
# Quantum Training Callback
# Add to your training script to enable real-time monitoring

import requests
import time
import torch  # or tensorflow, jax

class QuantumCallback:
    def __init__(self):
        self.observer_url = "%s"
        self.job_id = "%s"
        self.job_name = "%s"
        self.framework = "%s"
        self.step = 0

    def on_step_end(self, loss, model=None, optimizer=None):
        self.step += 1

        metrics = {
            "job_id": self.job_id,
            "job_name": self.job_name,
            "framework": self.framework,
            "step": self.step,
            "loss": float(loss),
        }

        # Get gradient norm
        if model is not None:
            total_norm = 0.0
            for p in model.parameters():
                if p.grad is not None:
                    param_norm = p.grad.data.norm(2)
                    total_norm += param_norm.item() ** 2
            metrics["gradient_norm"] = total_norm ** 0.5

        # Get learning rate
        if optimizer is not None:
            metrics["learning_rate"] = optimizer.param_groups[0]["lr"]

        # Send to Quantum observer
        try:
            requests.post(f"{self.observer_url}/metrics", json=metrics, timeout=1)
        except:
            pass  # Don't fail training if observer is down

    def on_epoch_end(self, epoch, train_loss, val_loss=None, val_accuracy=None):
        metrics = {
            "job_id": self.job_id,
            "job_name": self.job_name,
            "framework": self.framework,
            "epoch": epoch,
            "step": self.step,
            "training_loss": float(train_loss),
        }

        if val_loss is not None:
            metrics["validation_loss"] = float(val_loss)
        if val_accuracy is not None:
            metrics["validation_accuracy"] = float(val_accuracy)

        try:
            requests.post(f"{self.observer_url}/metrics", json=metrics, timeout=1)
        except:
            pass

# Usage:
# callback = QuantumCallback()
# for step, batch in enumerate(dataloader):
#     loss = model(batch)
#     loss.backward()
#     optimizer.step()
#     callback.on_step_end(loss, model, optimizer)
`, observerURL, jobID, jobName, framework)
}
