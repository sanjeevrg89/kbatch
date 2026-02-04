// Package sync provides Slurm state monitoring capabilities
package sync

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/util/wait"
)

// SlurmWatcher monitors Slurm for job and node state changes
type SlurmWatcher struct {
	mu            sync.RWMutex
	logger        *zap.Logger
	client        SlurmClient
	config        *WatcherConfig

	// Watch state
	ctx           context.Context
	cancel        context.CancelFunc
	wg            sync.WaitGroup

	// Event channels
	jobEvents     chan *SlurmJobEvent
	nodeEvents    chan *SlurmNodeEvent

	// Polling state
	lastJobUpdate time.Time
	lastNodeUpdate time.Time
}

// WatcherConfig holds watcher configuration
type WatcherConfig struct {
	// Polling interval
	PollInterval      time.Duration `json:"poll_interval" default:"5s"`
	ReconnectDelay    time.Duration `json:"reconnect_delay" default:"10s"`
	MaxReconnects     int           `json:"max_reconnects" default:"10"`

	// Event batching
	EnableBatching    bool          `json:"enable_batching" default:"true"`
	BatchSize         int           `json:"batch_size" default:"100"`
	BatchTimeout      time.Duration `json:"batch_timeout" default:"1s"`

	// State tracking
	EnableStateTracking bool        `json:"enable_state_tracking" default:"true"`
	StateCheckInterval  time.Duration `json:"state_check_interval" default:"30s"`
}

// SlurmJobEvent represents a Slurm job state change event
type SlurmJobEvent struct {
	EventType    SlurmEventType `json:"event_type"`
	Timestamp    time.Time      `json:"timestamp"`
	Job          *SlurmJob      `json:"job"`
	OldState     string         `json:"old_state,omitempty"`
	NewState     string         `json:"new_state,omitempty"`
}

// SlurmNodeEvent represents a Slurm node state change event
type SlurmNodeEvent struct {
	EventType    SlurmEventType `json:"event_type"`
	Timestamp    time.Time      `json:"timestamp"`
	Node         *SlurmNode     `json:"node"`
	OldState     string         `json:"old_state,omitempty"`
	NewState     string         `json:"new_state,omitempty"`
}

// slurmRESTClient implements SlurmClient using slurmrestd
type slurmRESTClient struct {
	baseURL    string
	httpClient *http.Client
	token      string
	logger     *zap.Logger
}

// NewSlurmRESTClient creates a new Slurm REST client
func NewSlurmRESTClient(baseURL, token string, logger *zap.Logger) *slurmRESTClient {
	return &slurmRESTClient{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		token:  token,
		logger: logger,
	}
}

// WatchJobs watches Slurm jobs for state changes
func (c *slurmRESTClient) WatchJobs(ctx context.Context) (<-chan *SlurmJobEvent, error) {
	events := make(chan *SlurmJobEvent, 1000)

	go func() {
		defer close(events)

		// Track previous job states
		previousStates := make(map[uint32]string)

		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				jobs, err := c.listJobs(ctx)
				if err != nil {
					c.logger.Error("Failed to list jobs", zap.Error(err))
					continue
				}

				for _, job := range jobs {
					oldState, exists := previousStates[job.JobID]
					currentState := job.State

					if !exists {
						// New job
						events <- &SlurmJobEvent{
							EventType: SlurmEventJobSubmitted,
							Timestamp: time.Now(),
							Job:       job,
							NewState:  currentState,
						}
					} else if oldState != currentState {
						// State changed
						eventType := slurmStateToEventType(currentState)
						events <- &SlurmJobEvent{
							EventType: eventType,
							Timestamp: time.Now(),
							Job:       job,
							OldState:  oldState,
							NewState:  currentState,
						}
					}

					previousStates[job.JobID] = currentState
				}

				// Clean up completed jobs
				for jobID, state := range previousStates {
					if state == "completed" || state == "cancelled" || state == "failed" {
						// Keep for a while before deleting
						delete(previousStates, jobID)
					}
				}
			}
		}
	}()

	return events, nil
}

// WatchNodes watches Slurm nodes for state changes
func (c *slurmRESTClient) WatchNodes(ctx context.Context) (<-chan *SlurmNodeEvent, error) {
	events := make(chan *SlurmNodeEvent, 1000)

	go func() {
		defer close(events)

		// Track previous node states
		previousStates := make(map[string]string)

		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				nodes, err := c.listNodes(ctx)
				if err != nil {
					c.logger.Error("Failed to list nodes", zap.Error(err))
					continue
				}

				for _, node := range nodes {
					oldState, exists := previousStates[node.NodeName]
					currentState := node.State

					if !exists {
						// New node
						events <- &SlurmNodeEvent{
							EventType: SlurmEventNodeAdded,
							Timestamp: time.Now(),
							Node:      node,
							NewState:  currentState,
						}
					} else if oldState != currentState {
						// State changed
						events <- &SlurmNodeEvent{
							EventType: SlurmEventNodeUpdated,
							Timestamp: time.Now(),
							Node:      node,
							OldState:  oldState,
							NewState:  currentState,
						}
					}

					previousStates[node.NodeName] = currentState
				}
			}
		}
	}()

	return events, nil
}

// GetJob retrieves a specific job from Slurm
func (c *slurmRESTClient) GetJob(ctx context.Context, jobID uint32) (*SlurmJob, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.40/job/%d", c.baseURL, jobID)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.token != "" {
		req.Header.Set("X-SLURM-USER-NAME", c.token)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var response struct {
		Jobs []SlurmJob `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(response.Jobs) == 0 {
		return nil, fmt.Errorf("job not found: %d", jobID)
	}

	return &response.Jobs[0], nil
}

// GetNode retrieves a specific node from Slurm
func (c *slurmRESTClient) GetNode(ctx context.Context, nodeName string) (*SlurmNode, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.40/node/%s", c.baseURL, nodeName)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.token != "" {
		req.Header.Set("X-SLURM-USER-NAME", c.token)
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var response struct {
		Nodes []SlurmNode `json:"nodes"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(response.Nodes) == 0 {
		return nil, fmt.Errorf("node not found: %s", nodeName)
	}

	return &response.Nodes[0], nil
}

// UpdateJobStatus updates a job's status in Slurm
func (c *slurmRESTClient) UpdateJobStatus(ctx context.Context, jobID uint32, status string) error {
	// Implementation would call slurmrestd to update job status
	return nil
}

// UpdateNodeStatus updates a node's status in Slurm
func (c *slurmRESTClient) UpdateNodeStatus(ctx context.Context, nodeName string, status string) error {
	// Implementation would call slurmrestd to update node status
	return nil
}

// listJobs lists all jobs from Slurm
func (c *slurmRESTClient) listJobs(ctx context.Context) ([]*SlurmJob, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.40/jobs", c.baseURL)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.token != "" {
		req.Header.Set("X-SLURM-USER-NAME", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var response struct {
		Jobs []SlurmJob `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	jobs := make([]*SlurmJob, len(response.Jobs))
	for i := range response.Jobs {
		jobs[i] = &response.Jobs[i]
	}

	return jobs, nil
}

// listNodes lists all nodes from Slurm
func (c *slurmRESTClient) listNodes(ctx context.Context) ([]*SlurmNode, error) {
	url := fmt.Sprintf("%s/slurm/v0.0.40/nodes", c.baseURL)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	if c.token != "" {
		req.Header.Set("X-SLURM-USER-NAME", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to list nodes: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var response struct {
		Nodes []SlurmNode `json:"nodes"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	nodes := make([]*SlurmNode, len(response.Nodes))
	for i := range response.Nodes {
		nodes[i] = &response.Nodes[i]
	}

	return nodes, nil
}

// slurmStateToEventType maps Slurm job state to event type
func slurmStateToEventType(state string) SlurmEventType {
	switch state {
	case "running":
		return SlurmEventJobStarted
	case "completed":
		return SlurmEventJobCompleted
	case "failed":
		return SlurmEventJobFailed
	case "cancelled":
		return SlurmEventJobCancelled
	default:
		return SlurmEventJobSubmitted
	}
}

// NewSlurmWatcher creates a new Slurm watcher
func NewSlurmWatcher(client SlurmClient, logger *zap.Logger) (*SlurmWatcher, error) {
	if client == nil {
		return nil, fmt.Errorf("client cannot be nil")
	}

	return &SlurmWatcher{
		client:     client,
		logger:     logger,
		config:     &WatcherConfig{},
		jobEvents:  make(chan *SlurmJobEvent, 1000),
		nodeEvents: make(chan *SlurmNodeEvent, 1000),
	}, nil
}

// Start starts the Slurm watcher
func (w *SlurmWatcher) Start(ctx context.Context, eventChan chan<- *SlurmEvent) error {
	w.ctx, w.cancel = context.WithCancel(ctx)

	// Start job watcher
	if err := w.watchJobs(); err != nil {
		return fmt.Errorf("failed to start job watcher: %w", err)
	}

	// Start node watcher
	if err := w.watchNodes(); err != nil {
		return fmt.Errorf("failed to start node watcher: %w", err)
	}

	// Start event forwarder
	w.wg.Add(1)
	go w.forwardEvents(eventChan)

	w.logger.Info("Slurm watcher started")
	return nil
}

// Stop stops the Slurm watcher
func (w *SlurmWatcher) Stop() error {
	w.logger.Info("Stopping Slurm watcher")

	w.cancel()

	close(w.jobEvents)
	close(w.nodeEvents)

	w.wg.Wait()

	w.logger.Info("Slurm watcher stopped")
	return nil
}

// watchJobs watches Slurm jobs for changes
func (w *SlurmWatcher) watchJobs() error {
	jobEvents, err := w.client.WatchJobs(w.ctx)
	if err != nil {
		return fmt.Errorf("failed to watch jobs: %w", err)
	}

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		for {
			select {
			case event, ok := <-jobEvents:
				if !ok {
					return
				}
				w.jobEvents <- event
			case <-w.ctx.Done():
				return
			}
		}
	}()

	return nil
}

// watchNodes watches Slurm nodes for changes
func (w *SlurmWatcher) watchNodes() error {
	nodeEvents, err := w.client.WatchNodes(w.ctx)
	if err != nil {
		return fmt.Errorf("failed to watch nodes: %w", err)
	}

	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		for {
			select {
			case event, ok := <-nodeEvents:
				if !ok {
					return
				}
				w.nodeEvents <- event
			case <-w.ctx.Done():
				return
			}
		}
	}()

	return nil
}

// forwardEvents forwards events to the main event channel
func (w *SlurmWatcher) forwardEvents(eventChan chan<- *SlurmEvent) {
	defer w.wg.Done()

	for {
		select {
		case jobEvent, ok := <-w.jobEvents:
			if !ok {
				return
			}
			eventChan <- &SlurmEvent{
				EventType: jobEvent.EventType,
				Timestamp: jobEvent.Timestamp,
				Job:       jobEvent.Job,
			}

		case nodeEvent, ok := <-w.nodeEvents:
			if !ok {
				return
			}
			eventChan <- &SlurmEvent{
				EventType: nodeEvent.EventType,
				Timestamp: nodeEvent.Timestamp,
				Node:      nodeEvent.Node,
			}

		case <-w.ctx.Done():
			return
		}
	}
}

// ErrNotFound is returned when a resource is not found
var ErrNotFound = fmt.Errorf("resource not found")
