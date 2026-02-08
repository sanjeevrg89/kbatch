// Package scheduler provides advanced scheduling features
package scheduler

import (
	"context"
	"fmt"
	"sort"
	"time"
)

// CheckpointManager handles job checkpointing and restart
type CheckpointManager struct {
	checkpoints map[string]*Checkpoint
	storage     CheckpointStorage
}

// Checkpoint represents a job checkpoint
type Checkpoint struct {
	JobID       string            `json:"job_id"`
	Timestamp   time.Time         `json:"timestamp"`
	State       CheckpointJobState          `json:"state"`
	Resources   JobResources      `json:"resources"`
	Nodes       []string          `json:"nodes"`
	Metadata    map[string]string `json:"metadata"`
	CheckpointPath string         `json:"checkpoint_path"`
}

// CheckpointStorage stores and retrieves checkpoints
type CheckpointStorage interface {
	Save(ctx context.Context, checkpoint *Checkpoint) error
	Load(ctx context.Context, jobID string) (*Checkpoint, error)
	List(ctx context.Context) ([]*Checkpoint, error)
	Delete(ctx context.Context, jobID string) error
}

// NewCheckpointManager creates a new checkpoint manager
func NewCheckpointManager(storage CheckpointStorage) *CheckpointManager {
	return &CheckpointManager{
		checkpoints: make(map[string]*Checkpoint),
		storage:     storage,
	}
}

// CreateCheckpoint creates a checkpoint for a running job
func (m *CheckpointManager) CreateCheckpoint(ctx context.Context, jobID string, state CheckpointJobState, path string) (*Checkpoint, error) {
	checkpoint := &Checkpoint{
		JobID:         jobID,
		Timestamp:     time.Now(),
		State:         state,
		CheckpointPath: path,
		Metadata:      make(map[string]string),
	}

	// Store in memory
	m.checkpoints[jobID] = checkpoint

	// Persist to storage
	if err := m.storage.Save(ctx, checkpoint); err != nil {
		return nil, fmt.Errorf("failed to save checkpoint: %w", err)
	}

	return checkpoint, nil
}

// RestoreFromCheckpoint restores a job from a checkpoint
func (m *CheckpointManager) RestoreFromCheckpoint(ctx context.Context, jobID string) (*Checkpoint, error) {
	// Check memory first
	if checkpoint, ok := m.checkpoints[jobID]; ok {
		return checkpoint, nil
	}

	// Load from storage
	checkpoint, err := m.storage.Load(ctx, jobID)
	if err != nil {
		return nil, fmt.Errorf("failed to load checkpoint: %w", err)
	}

	m.checkpoints[jobID] = checkpoint
	return checkpoint, nil
}

// DeleteCheckpoint removes a checkpoint
func (m *CheckpointManager) DeleteCheckpoint(ctx context.Context, jobID string) error {
	delete(m.checkpoints, jobID)
	return m.storage.Delete(ctx, jobID)
}

// PreemptionManager handles job preemption based on priority
type PreemptionManager struct {
	topologyManager *TopologyManager
	priorityQueue   []*PreemptionCandidate
}

// PreemptionCandidate represents a job that can be preempted
type PreemptionCandidate struct {
	JobID          string
	Priority       int32
	SubmitTime     time.Time
	Resources      JobResources
	Nodes          []string
	CanPreempt     bool
	PreemptionCost float64
}

// CheckpointJobState represents the state of a job for checkpointing
type CheckpointJobState struct {
	Status      string
	Progress    float64
	Checkpointed bool
}

// NewPreemptionManager creates a new preemption manager
func NewPreemptionManager(tm *TopologyManager) *PreemptionManager {
	return &PreemptionManager{
		topologyManager: tm,
		priorityQueue:   make([]*PreemptionCandidate, 0),
	}
}

// AddCandidate adds a job as a preemption candidate
func (m *PreemptionManager) AddCandidate(candidate *PreemptionCandidate) {
	m.priorityQueue = append(m.priorityQueue, candidate)
	m.sortQueue()
}

// SelectPreemptionTarget selects the best target for preemption
func (m *PreemptionManager) SelectPreemptionTarget(ctx context.Context, requiredResources JobResources) (*PreemptionCandidate, error) {
	for _, candidate := range m.priorityQueue {
		if candidate.CanPreempt && m.sufficientResources(candidate.Resources, requiredResources) {
			return candidate, nil
		}
	}
	return nil, fmt.Errorf("no suitable preemption target found")
}

// Preempt preempts a job and optionally checkpoints it
func (m *PreemptionManager) Preempt(ctx context.Context, candidate *PreemptionCandidate, checkpoint bool) error {
	// TODO: Implement actual preemption logic
	// 1. Signal job to checkpoint if enabled
	// 2. Wait for checkpoint to complete
	// 3. Kill the job
	// 4. Release resources
	return nil
}

// sortQueue sorts the priority queue
func (m *PreemptionManager) sortQueue() {
	sort.Slice(m.priorityQueue, func(i, j int) bool {
		// Lower priority value = higher priority (can be preempted)
		return m.priorityQueue[i].Priority < m.priorityQueue[j].Priority
	})
}

// sufficientResources checks if candidate has sufficient resources
func (m *PreemptionManager) sufficientResources(available, required JobResources) bool {
	return available.GPUs >= required.GPUs &&
		available.CPU >= required.CPU &&
		available.MemoryMB >= required.MemoryMB
}

// FairShareScheduler implements fair-share scheduling
type FairShareScheduler struct {
	userShares     map[string]*UserShare
	decayFactor    float64
	shareInterval  time.Duration
}

// UserShare represents a user's fair-share state
type UserShare struct {
	Username       string
	UsedSeconds    float64
	QuotaSeconds   float64
	LastUpdateTime time.Time
	Priority       float64
}

// NewFairShareScheduler creates a new fair-share scheduler
func NewFairShareScheduler() *FairShareScheduler {
	return &FairShareScheduler{
		userShares:    make(map[string]*UserShare),
		decayFactor:   0.95,
		shareInterval: 10 * time.Minute,
	}
}

// GetUserPriority calculates priority based on fair-share usage
func (s *FairShareScheduler) GetUserPriority(username string) float64 {
	share, exists := s.userShares[username]
	if !exists {
		// New user gets maximum priority
		return 1.0
	}

	// Calculate priority based on usage vs quota
	if share.QuotaSeconds > 0 {
		// Priority decreases as usage approaches quota
		usedRatio := share.UsedSeconds / share.QuotaSeconds
		return 1.0 - usedRatio
	}

	// No quota set, use a default calculation
	return 1.0 / (1.0 + share.UsedSeconds/3600.0) // Decay per hour
}

// RecordUsage records resource usage for a user
func (s *FairShareScheduler) RecordUsage(username string, seconds float64) {
	share := s.userShares[username]
	if share == nil {
		share = &UserShare{
			Username:       username,
			UsedSeconds:    0,
			QuotaSeconds:   0,
			LastUpdateTime: time.Now(),
		}
		s.userShares[username] = share
	}

	share.UsedSeconds += seconds
	share.LastUpdateTime = time.Now()
}

// SetQuota sets a user's quota in seconds
func (s *FairShareScheduler) SetQuota(username string, quotaSeconds float64) {
	share := s.userShares[username]
	if share == nil {
		share = &UserShare{
			Username: username,
		}
		s.userShares[username] = share
	}
	share.QuotaSeconds = quotaSeconds
}

// DecayUsage decays historical usage over time
func (s *FairShareScheduler) DecayUsage() {
	for _, share := range s.userShares {
		share.UsedSeconds *= s.decayFactor
	}
}

// ResourceReservation handles resource reservations for jobs
type ResourceReservation struct {
	ReservationID string
	JobID          string
	Resources      JobResources
	StartTime      time.Time
	Duration       time.Duration
	Nodes          []string
	ExpiresAt      time.Time
	Active         bool
}

// ReservationManager manages resource reservations
type ReservationManager struct {
	reservations map[string]*ResourceReservation
}

// NewReservationManager creates a new reservation manager
func NewReservationManager() *ReservationManager {
	return &ReservationManager{
		reservations: make(map[string]*ResourceReservation),
	}
}

// CreateReservation creates a resource reservation
func (m *ReservationManager) CreateReservation(ctx context.Context, jobID string, resources JobResources, duration time.Duration) (*ResourceReservation, error) {
	reservationID := fmt.Sprintf("res-%d", time.Now().UnixNano())

	reservation := &ResourceReservation{
		ReservationID: reservationID,
		JobID:          jobID,
		Resources:      resources,
		StartTime:      time.Now(),
		Duration:       duration,
		ExpiresAt:      time.Now().Add(duration),
		Active:         true,
	}

	m.reservations[reservationID] = reservation
	return reservation, nil
}

// ActivateReservation activates a reservation, allocating actual resources
func (m *ReservationManager) ActivateReservation(ctx context.Context, reservationID string, nodes []string) error {
	reservation, ok := m.reservations[reservationID]
	if !ok {
		return fmt.Errorf("reservation not found: %s", reservationID)
	}

	if !reservation.Active {
		return fmt.Errorf("reservation is expired or inactive")
	}

	reservation.Nodes = nodes
	return nil
}

// ReleaseReservation releases a reservation
func (m *ReservationManager) ReleaseReservation(ctx context.Context, reservationID string) error {
	reservation, ok := m.reservations[reservationID]
	if !ok {
		return fmt.Errorf("reservation not found: %s", reservationID)
	}

	reservation.Active = false
	delete(m.reservations, reservationID)
	return nil
}

// GetExpiredReservations returns all expired reservations
func (m *ReservationManager) GetExpiredReservations() []*ResourceReservation {
	var expired []*ResourceReservation
	now := time.Now()

	for _, reservation := range m.reservations {
		if reservation.Active && now.After(reservation.ExpiresAt) {
			expired = append(expired, reservation)
		}
	}

	return expired
}

// GangScheduler implements gang scheduling
type GangScheduler struct {
	minTaskCount int
	timeout       time.Duration
}

// GangSpec defines gang scheduling requirements
type GangSpec struct {
	JobID       string
	TaskCount   int
	MinTasks    int
	Timeout     time.Duration
	AllowPartial bool
}

// TaskInfo represents information about a task in the gang
type TaskInfo struct {
	TaskID   string
	Status   string
	NodeName string
	Ready    bool
}

// NewGangScheduler creates a new gang scheduler
func NewGangScheduler(minTasks int, timeout time.Duration) *GangScheduler {
	return &GangScheduler{
		minTaskCount: minTasks,
		timeout:      timeout,
	}
}

// ScheduleGang schedules a gang of tasks together
func (s *GangScheduler) ScheduleGang(ctx context.Context, spec *GangSpec, tasks []*TaskInfo) (bool, error) {
	if spec.MinTasks == 0 {
		spec.MinTasks = s.minTaskCount
	}

	// Count ready tasks
	readyCount := 0
	for _, task := range tasks {
		if task.Ready {
			readyCount++
		}
	}

	// Check if minimum tasks are ready
	if readyCount >= spec.MinTasks {
		return true, nil
	}

	// Check if we should allow partial start
	if spec.AllowPartial && readyCount > 0 {
		return true, nil
	}

	return false, fmt.Errorf("insufficient ready tasks: %d/%d", readyCount, spec.MinTasks)
}

// WaitForGang waits for the gang to be ready
func (s *GangScheduler) WaitForGang(ctx context.Context, spec *GangSpec, taskChan <-chan *TaskInfo) (map[string]*TaskInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	tasks := make(map[string]*TaskInfo)
	readyCount := 0

	for {
		select {
		case <-ctx.Done():
			if readyCount >= spec.MinTasks {
				return tasks, nil
			}
			return tasks, fmt.Errorf("timeout waiting for gang: %d/%d ready", readyCount, spec.MinTasks)

		case task, ok := <-taskChan:
			if !ok {
				// Channel closed
				if readyCount >= spec.MinTasks {
					return tasks, nil
				}
				continue
			}
			tasks[task.TaskID] = task
			if task.Ready {
				readyCount++
				if readyCount >= spec.MinTasks {
					return tasks, nil
				}
			}
		}
	}
}

// AdvancedScheduler combines all advanced scheduling features
type AdvancedScheduler struct {
	checkpointManager   *CheckpointManager
	preemptionManager   *PreemptionManager
	fairShareScheduler   *FairShareScheduler
	reservationManager  *ReservationManager
	gangScheduler       *GangScheduler
	topologyManager     *TopologyManager
}

// NewAdvancedScheduler creates an advanced scheduler with all features
func NewAdvancedScheduler(topologyManager *TopologyManager, checkpointStorage CheckpointStorage) *AdvancedScheduler {
	return &AdvancedScheduler{
		topologyManager:    topologyManager,
		checkpointManager:  NewCheckpointManager(checkpointStorage),
		preemptionManager:  NewPreemptionManager(topologyManager),
		fairShareScheduler:  NewFairShareScheduler(),
		reservationManager: NewReservationManager(),
		gangScheduler:     NewGangScheduler(2, 10*time.Minute),
	}
}

// ScheduleWithAdvancedOptions schedules a job with advanced features
func (s *AdvancedScheduler) ScheduleWithAdvancedOptions(ctx context.Context, job *JobSpec) (*SchedulingResult, error) {
	result := &SchedulingResult{
		JobID:      job.ID,
		StartTime:  time.Now(),
		MethodName: "advanced",
	}

	// 1. Check for existing reservation
	if job.ReservationID != "" {
		err := s.reservationManager.ActivateReservation(ctx, job.ReservationID, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to activate reservation: %w", err)
		}
		result.ReservationID = job.ReservationID
	}

	// 2. Apply fair-share priority
	if job.Username != "" {
		priority := s.fairShareScheduler.GetUserPriority(job.Username)
		result.PriorityScore = priority
	}

	// 3. Check for preemption candidates if needed
	if job.Priority > 1000 { // High priority job
		candidates := s.getPreemptionCandidates(ctx, job.Resources)
		if len(candidates) > 0 {
			target, err := s.preemptionManager.SelectPreemptionTarget(ctx, job.Resources)
			if err == nil {
				result.PreemptedJob = target.JobID
			}
		}
	}

	// 4. Apply topology-aware placement
	if job.RequireNVLink || job.RequireSameRack {
		placement, err := s.topologyManager.FindOptimalPlacement(ctx, &PlacementRequest{
			GPUCount:       job.GPUCount,
			GPUType:        job.GPUType,
			PreferNVLink:    job.RequireNVLink,
			PreferSameRack:  job.RequireSameRack,
			RequireRDMA:    job.RequireRDMA,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to find optimal placement: %w", err)
		}
		result.Nodes = placement.Nodes
		result.TopologyScore = placement.Score
	}

	// 5. Handle gang scheduling
	if job.GangScheduling {
		tasks := s.prepareGangTasks(ctx, job)
		ready, err := s.gangScheduler.ScheduleGang(ctx, &GangSpec{
			JobID:     job.ID,
			TaskCount:  job.TaskCount,
			MinTasks:   job.MinTasks,
			Timeout:   job.GangTimeout,
		}, tasks)
		if err != nil {
			return nil, fmt.Errorf("gang scheduling failed: %w", err)
		}
		result.GangReady = ready
	}

	// 6. Set up checkpointing if enabled
	if job.EnableCheckpointing {
		checkpoint, err := s.checkpointManager.CreateCheckpoint(ctx, job.ID, CheckpointJobState{
			Status: "starting",
		}, job.CheckpointPath)
		if err != nil {
			return nil, fmt.Errorf("failed to create checkpoint: %w", err)
		}
		result.CheckpointID = checkpoint.JobID
	}

	result.Success = true
	result.EndTime = time.Now()
	result.Duration = result.EndTime.Sub(result.StartTime)

	return result, nil
}

// getPreemptionCandidates gets candidates for preemption
func (s *AdvancedScheduler) getPreemptionCandidates(ctx context.Context, required JobResources) []*PreemptionCandidate {
	// TODO: Implement actual candidate lookup from running jobs
	return make([]*PreemptionCandidate, 0)
}

// prepareGangTasks prepares task info for gang scheduling
func (s *AdvancedScheduler) prepareGangTasks(ctx context.Context, job *JobSpec) []*TaskInfo {
	tasks := make([]*TaskInfo, job.TaskCount)
	for i := 0; i < job.TaskCount; i++ {
		tasks[i] = &TaskInfo{
			TaskID: fmt.Sprintf("%s-task-%d", job.ID, i),
			Status: "pending",
			Ready:  false,
		}
	}
	return tasks
}

// JobSpec represents an advanced job specification
type JobSpec struct {
	ID                 string
	Name               string
	Username           string
	GPUCount           int32
	CPUCount           int32
	MemoryMB           int64
	GPUType            string
	Priority           int32
	Resources          JobResources
	ReservationID      string
	RequireNVLink      bool
	RequireSameRack    bool
	RequireRDMA        bool
	GangScheduling     bool
	TaskCount          int
	MinTasks           int
	GangTimeout        time.Duration
	EnableCheckpointing bool
	CheckpointPath      string
}

// SchedulingResult represents the result of scheduling
type SchedulingResult struct {
	JobID           string
	Success         bool
	MethodName      string
	Nodes           []string
	PriorityScore   float64
	PreemptedJob    string
	ReservationID   string
	TopologyScore   *TopologyScore
	GangReady       bool
	CheckpointID    string
	StartTime       time.Time
	EndTime         time.Time
	Duration        time.Duration
	Reason          string
}
