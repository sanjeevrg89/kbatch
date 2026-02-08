// Package intelligence provides ML-powered optimization for HPC workloads
package intelligence

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler"
)

// PreemptionPolicy defines when and how jobs can be preempted
type PreemptionPolicy string

const (
	PolicyNever      PreemptionPolicy = "never"      // Job cannot be preempted
	PolicyGraceful   PreemptionPolicy = "graceful"   // Job gets grace period to checkpoint
	PolicyImmediate  PreemptionPolicy = "immediate"  // Job can be killed immediately
	PolicySuspend    PreemptionPolicy = "suspend"    // Job can be suspended and resumed
	PolicyCheckpoint PreemptionPolicy = "checkpoint" // Job checkpoints before preemption
)

// PreemptionReason explains why a job was selected for preemption
type PreemptionReason string

const (
	ReasonHigherPriority   PreemptionReason = "higher_priority_job"
	ReasonResourcePressure PreemptionReason = "resource_pressure"
	ReasonFairShare        PreemptionReason = "fair_share_violation"
	ReasonCostOptimization PreemptionReason = "cost_optimization"
	ReasonDeadlineUrgent   PreemptionReason = "deadline_urgent"
	ReasonMaintenanceEvent PreemptionReason = "maintenance_event"
	ReasonSpotEviction     PreemptionReason = "spot_eviction"
)

// PreemptionCandidate represents a job that could be preempted
type PreemptionCandidate struct {
	JobID           string
	JobName         string
	Priority        int
	Runtime         time.Duration
	RemainingTime   time.Duration
	GPUs            int
	CPUs            int
	MemoryGB        int
	Policy          PreemptionPolicy
	CheckpointReady bool
	LastCheckpoint  time.Time
	Owner           string
	Team            string
	CostSoFar       float64
	Score           float64 // Lower score = more likely to preempt
	Reasons         []PreemptionReason
}

// PreemptionDecision contains the decision and plan for preemption
type PreemptionDecision struct {
	ShouldPreempt     bool
	Candidates        []PreemptionCandidate
	SelectedJobs      []string
	TotalGPUsFreed    int
	TotalCPUsFreed    int
	TotalMemoryFreed  int
	EstimatedSavings  float64
	ImpactScore       float64
	GracePeriod       time.Duration
	RequiresApproval  bool
	ApprovalReason    string
	CheckpointActions []CheckpointAction
}

// CheckpointAction describes how to checkpoint a job before preemption
type CheckpointAction struct {
	JobID            string
	CheckpointPath   string
	CheckpointMethod string // "manual", "pytorch", "tensorflow", "deepspeed"
	TimeoutSeconds   int
	SignalToSend     string // SIGUSR1, SIGTERM, etc.
}

// PreemptionEvent records a preemption occurrence
type PreemptionEvent struct {
	Timestamp       time.Time
	PreemptedJobID  string
	PreemptingJobID string
	Reason          PreemptionReason
	ResourcesFreed  PreemptionResourceSet
	WasCheckpointed bool
	RestoredLater   bool
	UserNotified    bool
}

// PreemptionResourceSet represents a set of resources for preemption tracking
type PreemptionResourceSet struct {
	GPUs     int
	CPUs     int
	MemoryGB int
	Nodes    int
}

// FairShareConfig defines fair share scheduling parameters
type FairShareConfig struct {
	WindowDays     int                // How far back to look
	DecayHalfLife  time.Duration      // How fast usage decays
	TeamShares     map[string]float64 // Team -> target share
	MinGuarantee   float64            // Minimum guaranteed share
	MaxBurst       float64            // Maximum burst above share
	PriorityBoost  map[string]int     // Team -> priority boost
}

// SmartPreemptionEngine handles intelligent preemption decisions
type SmartPreemptionEngine struct {
	mu sync.RWMutex

	// Configuration
	config       PreemptionConfig
	fairShare    FairShareConfig
	scheduler    scheduler.Scheduler
	predictor    *ResourcePredictor

	// State tracking
	runningJobs     map[string]*PreemptionCandidate
	preemptionQueue []*PreemptionCandidate
	eventHistory    []PreemptionEvent
	teamUsage       map[string]*TeamUsageStats

	// Callbacks
	onPreemption    func(event PreemptionEvent)
	onCheckpoint    func(jobID string, path string) error
	onNotify        func(userID string, message string) error
}

// PreemptionConfig configures the preemption engine
type PreemptionConfig struct {
	Enabled              bool
	DefaultPolicy        PreemptionPolicy
	DefaultGracePeriod   time.Duration
	MaxPreemptionsPerHour int
	MinJobRuntime        time.Duration // Jobs running less than this are protected
	ProtectedQueues      []string
	ProtectedUsers       []string
	CostWeight           float64 // How much to weight cost in decisions
	FairnessWeight       float64 // How much to weight fair share
	PriorityWeight       float64 // How much to weight priority
	CheckpointStorage    string  // Path for checkpoint storage
	RequireApprovalAbove float64 // Require approval if impact > this
}

// TeamUsageStats tracks usage statistics per team
type TeamUsageStats struct {
	TeamID           string
	CurrentGPUs      int
	CurrentCPUs      int
	AccumulatedUsage float64 // GPU-hours in window
	TargetShare      float64
	ActualShare      float64
	QueuedJobs       int
	PriorityBoost    int
	LastUpdated      time.Time
}

// NewSmartPreemptionEngine creates a new preemption engine
func NewSmartPreemptionEngine(config PreemptionConfig, fairShare FairShareConfig) *SmartPreemptionEngine {
	return &SmartPreemptionEngine{
		config:      config,
		fairShare:   fairShare,
		runningJobs: make(map[string]*PreemptionCandidate),
		teamUsage:   make(map[string]*TeamUsageStats),
	}
}

// SetScheduler sets the scheduler backend
func (e *SmartPreemptionEngine) SetScheduler(s scheduler.Scheduler) {
	e.scheduler = s
}

// SetPredictor sets the resource predictor for intelligent decisions
func (e *SmartPreemptionEngine) SetPredictor(p *ResourcePredictor) {
	e.predictor = p
}

// RegisterJob registers a job for preemption tracking
func (e *SmartPreemptionEngine) RegisterJob(candidate PreemptionCandidate) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.runningJobs[candidate.JobID] = &candidate

	// Update team usage
	if stats, ok := e.teamUsage[candidate.Team]; ok {
		stats.CurrentGPUs += candidate.GPUs
		stats.CurrentCPUs += candidate.CPUs
	} else {
		e.teamUsage[candidate.Team] = &TeamUsageStats{
			TeamID:      candidate.Team,
			CurrentGPUs: candidate.GPUs,
			CurrentCPUs: candidate.CPUs,
			TargetShare: e.fairShare.TeamShares[candidate.Team],
		}
	}
}

// UnregisterJob removes a job from preemption tracking
func (e *SmartPreemptionEngine) UnregisterJob(jobID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if candidate, ok := e.runningJobs[jobID]; ok {
		if stats, ok := e.teamUsage[candidate.Team]; ok {
			stats.CurrentGPUs -= candidate.GPUs
			stats.CurrentCPUs -= candidate.CPUs
		}
		delete(e.runningJobs, jobID)
	}
}

// EvaluatePreemption determines if preemption is needed and selects targets
func (e *SmartPreemptionEngine) EvaluatePreemption(ctx context.Context, request ResourceRequest) (*PreemptionDecision, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if !e.config.Enabled {
		return &PreemptionDecision{ShouldPreempt: false}, nil
	}

	// Calculate available resources
	available := e.calculateAvailableResources()
	needed := PreemptionResourceSet{
		GPUs:     request.GPUs - available.GPUs,
		CPUs:     request.CPUs - available.CPUs,
		MemoryGB: request.MemoryGB - available.MemoryGB,
	}

	// If we have enough resources, no preemption needed
	if needed.GPUs <= 0 && needed.CPUs <= 0 && needed.MemoryGB <= 0 {
		return &PreemptionDecision{ShouldPreempt: false}, nil
	}

	// Score all running jobs for preemption
	candidates := e.scorePreemptionCandidates(request)

	// Select minimum set of jobs to preempt
	selected := e.selectMinimumPreemptionSet(candidates, needed, request.Priority)

	if len(selected) == 0 {
		return &PreemptionDecision{ShouldPreempt: false}, nil
	}

	// Calculate impact and prepare decision
	decision := e.buildPreemptionDecision(selected, request)

	return decision, nil
}

// ResourceRequest represents a request for resources that may trigger preemption
type ResourceRequest struct {
	JobID      string
	JobName    string
	Priority   int
	GPUs       int
	CPUs       int
	MemoryGB   int
	Owner      string
	Team       string
	Deadline   *time.Time
	IsUrgent   bool
}

func (e *SmartPreemptionEngine) calculateAvailableResources() PreemptionResourceSet {
	// This would query the actual cluster state
	// For now, return a placeholder
	return PreemptionResourceSet{
		GPUs:     0,
		CPUs:     0,
		MemoryGB: 0,
	}
}

func (e *SmartPreemptionEngine) scorePreemptionCandidates(request ResourceRequest) []PreemptionCandidate {
	var candidates []PreemptionCandidate

	for _, job := range e.runningJobs {
		// Skip protected jobs
		if e.isProtected(job) {
			continue
		}

		// Skip jobs with higher priority
		if job.Priority > request.Priority {
			continue
		}

		// Calculate preemption score (lower = more likely to preempt)
		score := e.calculatePreemptionScore(job, request)

		candidate := *job
		candidate.Score = score
		candidate.Reasons = e.determinePreemptionReasons(job, request)

		candidates = append(candidates, candidate)
	}

	// Sort by score (lowest first - most suitable for preemption)
	sort.Slice(candidates, func(i, j int) bool {
		return candidates[i].Score < candidates[j].Score
	})

	return candidates
}

func (e *SmartPreemptionEngine) calculatePreemptionScore(job *PreemptionCandidate, request ResourceRequest) float64 {
	score := 0.0

	// Priority component (lower priority = lower score = more likely to preempt)
	priorityScore := float64(100-job.Priority) / 100.0
	score += priorityScore * e.config.PriorityWeight

	// Runtime component (shorter runtime = lower score = more likely to preempt)
	// Rationale: less work lost
	runtimeMinutes := job.Runtime.Minutes()
	if runtimeMinutes < 5 {
		score += 0.1 * e.config.CostWeight
	} else if runtimeMinutes < 30 {
		score += 0.3 * e.config.CostWeight
	} else if runtimeMinutes < 120 {
		score += 0.5 * e.config.CostWeight
	} else {
		score += 0.8 * e.config.CostWeight
	}

	// Cost efficiency component
	if job.CostSoFar > 0 {
		// Higher cost already spent = higher score = less likely to preempt
		costScore := job.CostSoFar / 100.0
		if costScore > 1.0 {
			costScore = 1.0
		}
		score += costScore * e.config.CostWeight
	}

	// Fair share component
	if teamStats, ok := e.teamUsage[job.Team]; ok {
		// If team is over their fair share, lower score (more likely to preempt)
		if teamStats.ActualShare > teamStats.TargetShare {
			overUsage := (teamStats.ActualShare - teamStats.TargetShare) / teamStats.TargetShare
			score -= overUsage * e.config.FairnessWeight
		}
	}

	// Checkpoint readiness component
	if job.CheckpointReady {
		// Checkpoint ready = lower score = more likely to preempt (can resume)
		score -= 0.2
	}

	// Same team bonus (prefer preempting jobs from the same team as requester)
	if job.Team == request.Team {
		score += 0.1
	}

	return score
}

func (e *SmartPreemptionEngine) determinePreemptionReasons(job *PreemptionCandidate, request ResourceRequest) []PreemptionReason {
	var reasons []PreemptionReason

	if request.Priority > job.Priority {
		reasons = append(reasons, ReasonHigherPriority)
	}

	if teamStats, ok := e.teamUsage[job.Team]; ok {
		if teamStats.ActualShare > teamStats.TargetShare*1.2 {
			reasons = append(reasons, ReasonFairShare)
		}
	}

	if request.IsUrgent {
		reasons = append(reasons, ReasonDeadlineUrgent)
	}

	if len(reasons) == 0 {
		reasons = append(reasons, ReasonResourcePressure)
	}

	return reasons
}

func (e *SmartPreemptionEngine) isProtected(job *PreemptionCandidate) bool {
	// Check minimum runtime protection
	if job.Runtime < e.config.MinJobRuntime {
		return true
	}

	// Check protected users
	for _, user := range e.config.ProtectedUsers {
		if job.Owner == user {
			return true
		}
	}

	// Check non-preemptable policy
	if job.Policy == PolicyNever {
		return true
	}

	return false
}

func (e *SmartPreemptionEngine) selectMinimumPreemptionSet(
	candidates []PreemptionCandidate,
	needed PreemptionResourceSet,
	requesterPriority int,
) []PreemptionCandidate {
	var selected []PreemptionCandidate
	remaining := needed

	for _, candidate := range candidates {
		// Skip if candidate has higher or equal priority
		if candidate.Priority >= requesterPriority {
			continue
		}

		selected = append(selected, candidate)

		// Update remaining needed resources
		remaining.GPUs -= candidate.GPUs
		remaining.CPUs -= candidate.CPUs
		remaining.MemoryGB -= candidate.MemoryGB

		// Check if we have enough
		if remaining.GPUs <= 0 && remaining.CPUs <= 0 && remaining.MemoryGB <= 0 {
			break
		}
	}

	// If we couldn't find enough resources to preempt
	if remaining.GPUs > 0 || remaining.CPUs > 0 || remaining.MemoryGB > 0 {
		return nil
	}

	return selected
}

func (e *SmartPreemptionEngine) buildPreemptionDecision(
	selected []PreemptionCandidate,
	request ResourceRequest,
) *PreemptionDecision {
	decision := &PreemptionDecision{
		ShouldPreempt: true,
		Candidates:    selected,
		GracePeriod:   e.config.DefaultGracePeriod,
	}

	// Calculate totals
	var totalImpact float64
	for _, job := range selected {
		decision.SelectedJobs = append(decision.SelectedJobs, job.JobID)
		decision.TotalGPUsFreed += job.GPUs
		decision.TotalCPUsFreed += job.CPUs
		decision.TotalMemoryFreed += job.MemoryGB
		decision.EstimatedSavings += job.CostSoFar * 0.1 // Estimate 10% waste prevention
		totalImpact += job.CostSoFar

		// Build checkpoint actions for checkpoint-ready jobs
		if job.CheckpointReady || job.Policy == PolicyCheckpoint {
			action := CheckpointAction{
				JobID:          job.JobID,
				CheckpointPath: fmt.Sprintf("%s/%s/checkpoint", e.config.CheckpointStorage, job.JobID),
				TimeoutSeconds: 300,
				SignalToSend:   "SIGUSR1",
			}
			decision.CheckpointActions = append(decision.CheckpointActions, action)
		}
	}

	decision.ImpactScore = totalImpact

	// Determine if approval is required
	if totalImpact > e.config.RequireApprovalAbove {
		decision.RequiresApproval = true
		decision.ApprovalReason = fmt.Sprintf(
			"Preemption would terminate %d jobs with total invested cost of $%.2f",
			len(selected), totalImpact,
		)
	}

	return decision
}

// ExecutePreemption carries out a preemption decision
func (e *SmartPreemptionEngine) ExecutePreemption(ctx context.Context, decision *PreemptionDecision) error {
	if !decision.ShouldPreempt {
		return nil
	}

	// Execute checkpoint actions first
	for _, action := range decision.CheckpointActions {
		if err := e.executeCheckpoint(ctx, action); err != nil {
			// Log but continue - checkpointing is best effort
			fmt.Printf("Warning: checkpoint failed for job %s: %v\n", action.JobID, err)
		}
	}

	// Wait for grace period
	time.Sleep(decision.GracePeriod)

	// Preempt jobs
	for _, jobID := range decision.SelectedJobs {
		if err := e.preemptJob(ctx, jobID); err != nil {
			return fmt.Errorf("failed to preempt job %s: %w", jobID, err)
		}

		// Record event
		event := PreemptionEvent{
			Timestamp:      time.Now(),
			PreemptedJobID: jobID,
			UserNotified:   true,
		}

		if candidate, ok := e.runningJobs[jobID]; ok {
			event.ResourcesFreed = PreemptionResourceSet{
				GPUs:     candidate.GPUs,
				CPUs:     candidate.CPUs,
				MemoryGB: candidate.MemoryGB,
			}
			for _, action := range decision.CheckpointActions {
				if action.JobID == jobID {
					event.WasCheckpointed = true
					break
				}
			}
		}

		e.mu.Lock()
		e.eventHistory = append(e.eventHistory, event)
		e.mu.Unlock()

		// Notify callback
		if e.onPreemption != nil {
			e.onPreemption(event)
		}
	}

	return nil
}

func (e *SmartPreemptionEngine) executeCheckpoint(ctx context.Context, action CheckpointAction) error {
	if e.onCheckpoint != nil {
		return e.onCheckpoint(action.JobID, action.CheckpointPath)
	}
	return nil
}

func (e *SmartPreemptionEngine) preemptJob(ctx context.Context, jobID string) error {
	if e.scheduler == nil {
		return fmt.Errorf("scheduler not configured")
	}

	return e.scheduler.CancelJob(jobID)
}

// GetPreemptionHistory returns recent preemption events
func (e *SmartPreemptionEngine) GetPreemptionHistory(limit int) []PreemptionEvent {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.eventHistory) <= limit {
		return e.eventHistory
	}
	return e.eventHistory[len(e.eventHistory)-limit:]
}

// GetFairShareStatus returns the current fair share status for all teams
func (e *SmartPreemptionEngine) GetFairShareStatus() map[string]*TeamUsageStats {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := make(map[string]*TeamUsageStats)
	for team, stats := range e.teamUsage {
		statsCopy := *stats
		result[team] = &statsCopy
	}
	return result
}

// UpdateFairShareStats recalculates fair share statistics
func (e *SmartPreemptionEngine) UpdateFairShareStats(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Calculate total current usage
	totalGPUs := 0
	for _, stats := range e.teamUsage {
		totalGPUs += stats.CurrentGPUs
	}

	if totalGPUs == 0 {
		return
	}

	// Update actual share for each team
	for _, stats := range e.teamUsage {
		stats.ActualShare = float64(stats.CurrentGPUs) / float64(totalGPUs)
		stats.LastUpdated = time.Now()
	}
}

// SetCallbacks configures event callbacks
func (e *SmartPreemptionEngine) SetCallbacks(
	onPreemption func(event PreemptionEvent),
	onCheckpoint func(jobID string, path string) error,
	onNotify func(userID string, message string) error,
) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onPreemption = onPreemption
	e.onCheckpoint = onCheckpoint
	e.onNotify = onNotify
}

// SpotEvictionHandler handles spot instance eviction notices
type SpotEvictionHandler struct {
	engine         *SmartPreemptionEngine
	evictionWindow time.Duration // Typically 2 minutes for AWS spot
}

// NewSpotEvictionHandler creates a handler for spot evictions
func NewSpotEvictionHandler(engine *SmartPreemptionEngine, window time.Duration) *SpotEvictionHandler {
	return &SpotEvictionHandler{
		engine:         engine,
		evictionWindow: window,
	}
}

// HandleEvictionNotice processes a spot eviction notice
func (h *SpotEvictionHandler) HandleEvictionNotice(ctx context.Context, nodeID string, evictionTime time.Time) error {
	// Find all jobs on the evicting node
	h.engine.mu.RLock()
	var affectedJobs []PreemptionCandidate
	for _, job := range h.engine.runningJobs {
		// In a real implementation, we'd check if job is on this node
		// For now, we assume this info is tracked
		affectedJobs = append(affectedJobs, *job)
	}
	h.engine.mu.RUnlock()

	// Create urgent checkpoint actions
	var checkpointActions []CheckpointAction
	for _, job := range affectedJobs {
		if job.CheckpointReady || job.Policy == PolicyCheckpoint {
			checkpointActions = append(checkpointActions, CheckpointAction{
				JobID:          job.JobID,
				CheckpointPath: fmt.Sprintf("%s/%s/spot-eviction-%d", h.engine.config.CheckpointStorage, job.JobID, time.Now().Unix()),
				TimeoutSeconds: int(h.evictionWindow.Seconds()) - 30, // Leave 30s buffer
				SignalToSend:   "SIGUSR1",
			})
		}
	}

	// Execute checkpoints immediately
	for _, action := range checkpointActions {
		if err := h.engine.executeCheckpoint(ctx, action); err != nil {
			fmt.Printf("Spot eviction checkpoint failed for %s: %v\n", action.JobID, err)
		}
	}

	// Record events
	h.engine.mu.Lock()
	for _, job := range affectedJobs {
		h.engine.eventHistory = append(h.engine.eventHistory, PreemptionEvent{
			Timestamp:       time.Now(),
			PreemptedJobID:  job.JobID,
			Reason:          ReasonSpotEviction,
			ResourcesFreed:  PreemptionResourceSet{GPUs: job.GPUs, CPUs: job.CPUs, MemoryGB: job.MemoryGB},
			WasCheckpointed: job.CheckpointReady,
			UserNotified:    true,
		})
	}
	h.engine.mu.Unlock()

	return nil
}

// PreemptionAnalytics provides analytics on preemption patterns
type PreemptionAnalytics struct {
	engine *SmartPreemptionEngine
}

// NewPreemptionAnalytics creates an analytics instance
func NewPreemptionAnalytics(engine *SmartPreemptionEngine) *PreemptionAnalytics {
	return &PreemptionAnalytics{engine: engine}
}

// GetPreemptionStats returns statistics about preemptions
func (a *PreemptionAnalytics) GetPreemptionStats(window time.Duration) PreemptionStats {
	a.engine.mu.RLock()
	defer a.engine.mu.RUnlock()

	cutoff := time.Now().Add(-window)
	stats := PreemptionStats{
		ReasonBreakdown: make(map[PreemptionReason]int),
	}

	for _, event := range a.engine.eventHistory {
		if event.Timestamp.Before(cutoff) {
			continue
		}

		stats.TotalPreemptions++
		stats.TotalGPUsFreed += event.ResourcesFreed.GPUs
		stats.ReasonBreakdown[event.Reason]++

		if event.WasCheckpointed {
			stats.CheckpointedJobs++
		}
		if event.RestoredLater {
			stats.RestoredJobs++
		}
	}

	return stats
}

// PreemptionStats contains preemption statistics
type PreemptionStats struct {
	TotalPreemptions int
	TotalGPUsFreed   int
	CheckpointedJobs int
	RestoredJobs     int
	ReasonBreakdown  map[PreemptionReason]int
}
