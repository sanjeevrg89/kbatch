package events

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// JobState represents the current state of a job
type JobState string

const (
	StateSubmitted  JobState = "submitted"
	StateQueued     JobState = "queued"
	StateScheduled  JobState = "scheduled"
	StateStarting   JobState = "starting"
	StateRunning    JobState = "running"
	StateCompleted  JobState = "completed"
	StateFailed     JobState = "failed"
	StateCancelled  JobState = "cancelled"
	StatePreempted  JobState = "preempted"
	StateRestarting JobState = "restarting"
)

// StateTransition represents a valid state transition
type StateTransition struct {
	From      JobState
	To        JobState
	EventType EventType
}

// Valid state transitions
var validTransitions = []StateTransition{
	// From Submitted
	{StateSubmitted, StateQueued, EventJobQueued},
	{StateSubmitted, StateScheduled, EventJobScheduled}, // Direct scheduling
	{StateSubmitted, StateFailed, EventJobFailed},
	{StateSubmitted, StateCancelled, EventJobCancelled},

	// From Queued
	{StateQueued, StateScheduled, EventJobScheduled},
	{StateQueued, StateCancelled, EventJobCancelled},
	{StateQueued, StateFailed, EventJobFailed},

	// From Scheduled
	{StateScheduled, StateStarting, EventJobStarted},
	{StateScheduled, StateCancelled, EventJobCancelled},
	{StateScheduled, StateFailed, EventJobFailed},

	// From Starting
	{StateStarting, StateRunning, EventJobRunning},
	{StateStarting, StateFailed, EventJobFailed},
	{StateStarting, StateCancelled, EventJobCancelled},

	// From Running
	{StateRunning, StateCompleted, EventJobCompleted},
	{StateRunning, StateFailed, EventJobFailed},
	{StateRunning, StateCancelled, EventJobCancelled},
	{StateRunning, StatePreempted, EventJobPreempted},

	// From Preempted
	{StatePreempted, StateQueued, EventJobQueued},     // Re-queue
	{StatePreempted, StateRestarting, EventJobRestarted},
	{StatePreempted, StateCancelled, EventJobCancelled},
	{StatePreempted, StateFailed, EventJobFailed},

	// From Restarting
	{StateRestarting, StateRunning, EventJobRunning},
	{StateRestarting, StateFailed, EventJobFailed},
	{StateRestarting, StateCancelled, EventJobCancelled},
}

// isValidTransition checks if a state transition is valid
func isValidTransition(from, to JobState, eventType EventType) bool {
	for _, t := range validTransitions {
		if t.From == from && t.To == to && t.EventType == eventType {
			return true
		}
	}
	return false
}

// JobStateMachine manages job state transitions with event emission
type JobStateMachine struct {
	jobID     string
	state     JobState
	eventBus  EventBus
	source    string
	mu        sync.RWMutex
	history   []StateHistoryEntry
	callbacks map[JobState][]StateCallback
}

// StateHistoryEntry records a state transition
type StateHistoryEntry struct {
	From      JobState  `json:"from"`
	To        JobState  `json:"to"`
	Event     EventType `json:"event"`
	Timestamp time.Time `json:"timestamp"`
	Metadata  map[string]string `json:"metadata,omitempty"`
}

// StateCallback is called when entering a state
type StateCallback func(ctx context.Context, jobID string, from, to JobState) error

// NewJobStateMachine creates a new state machine for a job
func NewJobStateMachine(jobID string, eventBus EventBus, source string) *JobStateMachine {
	return &JobStateMachine{
		jobID:     jobID,
		state:     StateSubmitted,
		eventBus:  eventBus,
		source:    source,
		history:   make([]StateHistoryEntry, 0),
		callbacks: make(map[JobState][]StateCallback),
	}
}

// State returns the current state
func (sm *JobStateMachine) State() JobState {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	return sm.state
}

// History returns the state transition history
func (sm *JobStateMachine) History() []StateHistoryEntry {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	history := make([]StateHistoryEntry, len(sm.history))
	copy(history, sm.history)
	return history
}

// OnEnter registers a callback for when entering a state
func (sm *JobStateMachine) OnEnter(state JobState, callback StateCallback) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.callbacks[state] = append(sm.callbacks[state], callback)
}

// Transition attempts a state transition and emits the corresponding event
func (sm *JobStateMachine) Transition(ctx context.Context, to JobState, eventType EventType, payload interface{}) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	from := sm.state

	// Validate transition
	if !isValidTransition(from, to, eventType) {
		return fmt.Errorf("invalid state transition: %s -> %s via %s", from, to, eventType)
	}

	// Create and publish event
	event, err := NewEvent(eventType, sm.source, sm.jobID, payload)
	if err != nil {
		return fmt.Errorf("failed to create event: %w", err)
	}
	event.Metadata["from_state"] = string(from)
	event.Metadata["to_state"] = string(to)

	if _, err := sm.eventBus.Publish(ctx, event, nil); err != nil {
		return fmt.Errorf("failed to publish event: %w", err)
	}

	// Record history
	sm.history = append(sm.history, StateHistoryEntry{
		From:      from,
		To:        to,
		Event:     eventType,
		Timestamp: time.Now().UTC(),
	})

	// Update state
	sm.state = to

	// Call callbacks (unlock first to avoid deadlock)
	callbacks := sm.callbacks[to]
	sm.mu.Unlock()
	for _, cb := range callbacks {
		if err := cb(ctx, sm.jobID, from, to); err != nil {
			sm.mu.Lock()
			return fmt.Errorf("callback error for state %s: %w", to, err)
		}
	}
	sm.mu.Lock()

	return nil
}

// ForceState sets the state without validation (for recovery)
func (sm *JobStateMachine) ForceState(state JobState) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.state = state
}

// IsTerminal returns true if the current state is terminal
func (sm *JobStateMachine) IsTerminal() bool {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	switch sm.state {
	case StateCompleted, StateFailed, StateCancelled:
		return true
	default:
		return false
	}
}

// Duration returns time since the job was submitted
func (sm *JobStateMachine) Duration() time.Duration {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if len(sm.history) == 0 {
		return 0
	}

	// Find first and last timestamps
	first := sm.history[0].Timestamp
	last := sm.history[len(sm.history)-1].Timestamp
	return last.Sub(first)
}

// TimeInState returns how long the job has been in the current state
func (sm *JobStateMachine) TimeInState() time.Duration {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if len(sm.history) == 0 {
		return 0
	}

	last := sm.history[len(sm.history)-1].Timestamp
	return time.Since(last)
}

// JobStateMachineManager manages state machines for multiple jobs
type JobStateMachineManager struct {
	eventBus EventBus
	source   string
	machines map[string]*JobStateMachine
	mu       sync.RWMutex
}

// NewJobStateMachineManager creates a new manager
func NewJobStateMachineManager(eventBus EventBus, source string) *JobStateMachineManager {
	return &JobStateMachineManager{
		eventBus: eventBus,
		source:   source,
		machines: make(map[string]*JobStateMachine),
	}
}

// Create creates a new state machine for a job
func (m *JobStateMachineManager) Create(jobID string) *JobStateMachine {
	m.mu.Lock()
	defer m.mu.Unlock()

	sm := NewJobStateMachine(jobID, m.eventBus, m.source)
	m.machines[jobID] = sm
	return sm
}

// Get returns the state machine for a job
func (m *JobStateMachineManager) Get(jobID string) (*JobStateMachine, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sm, ok := m.machines[jobID]
	return sm, ok
}

// GetOrCreate returns an existing state machine or creates a new one
func (m *JobStateMachineManager) GetOrCreate(jobID string) *JobStateMachine {
	m.mu.Lock()
	defer m.mu.Unlock()

	if sm, ok := m.machines[jobID]; ok {
		return sm
	}

	sm := NewJobStateMachine(jobID, m.eventBus, m.source)
	m.machines[jobID] = sm
	return sm
}

// Remove removes a state machine
func (m *JobStateMachineManager) Remove(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.machines, jobID)
}

// Cleanup removes state machines for terminal jobs older than maxAge
func (m *JobStateMachineManager) Cleanup(maxAge time.Duration) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	removed := 0
	for jobID, sm := range m.machines {
		if sm.IsTerminal() && sm.TimeInState() > maxAge {
			delete(m.machines, jobID)
			removed++
		}
	}
	return removed
}

// Stats returns statistics about managed state machines
func (m *JobStateMachineManager) Stats() map[JobState]int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := make(map[JobState]int)
	for _, sm := range m.machines {
		stats[sm.State()]++
	}
	return stats
}
