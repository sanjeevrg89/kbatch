// Package agent implements the Quantum Agent that runs on Slurm clusters
// The agent connects OUTBOUND to the Quantum Control Plane
// Key features:
// - No inbound firewall rules required
// - Jobs submitted locally via sbatch (zero network latency)
// - Script caching (minimal egress)
// - Automatic reconnection
package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/lifeiscrazy/quantumhpc/pkg/relay"
)

// Agent is the Quantum Agent that runs on a Slurm cluster
type Agent struct {
	// Configuration
	config *AgentConfig

	// Connection to control plane
	conn      *websocket.Conn
	connMu    sync.Mutex
	connected atomic.Bool

	// Identity
	agentID    string
	agentToken string

	// Script cache (avoid re-transferring large scripts)
	scriptCache   map[string]string // hash -> script content
	scriptCacheMu sync.RWMutex

	// Job tracking
	activeJobs   map[string]*LocalJob // slurmJobID -> job info
	activeJobsMu sync.RWMutex

	// Metrics
	metrics   *AgentMetrics
	metricsMu sync.RWMutex

	// Message sequencing
	sequenceNum atomic.Int64

	// Lifecycle
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// AgentConfig configures the agent
type AgentConfig struct {
	// Control plane connection
	ControlPlaneURL   string // e.g., "wss://quantum.example.com/relay/connect"
	RegistrationURL   string // e.g., "https://quantum.example.com/relay/register"
	RegistrationToken string // One-time registration token

	// Identity
	ClusterID   string
	ClusterName string

	// Reconnection
	ReconnectDelay    time.Duration
	ReconnectMaxDelay time.Duration
	ReconnectJitter   float64

	// Intervals
	HeartbeatInterval   time.Duration
	StatusPollInterval  time.Duration
	MetricsInterval     time.Duration

	// Limits
	MaxConcurrentSubmits int
	ScriptCacheSize      int

	// Slurm configuration
	SbatchPath   string // Path to sbatch binary
	SqueuePath   string // Path to squeue binary
	ScancelPath  string // Path to scancel binary
	SinfoPath    string // Path to sinfo binary
	SacctPath    string // Path to sacct binary

	// Partitions
	AllowedPartitions []string
	BlockedPartitions []string

	// Logging
	LogLevel string
}

// DefaultAgentConfig returns sensible defaults
func DefaultAgentConfig() *AgentConfig {
	return &AgentConfig{
		ReconnectDelay:       time.Second,
		ReconnectMaxDelay:    5 * time.Minute,
		ReconnectJitter:      0.1,
		HeartbeatInterval:    30 * time.Second,
		StatusPollInterval:   10 * time.Second,
		MetricsInterval:      60 * time.Second,
		MaxConcurrentSubmits: 100,
		ScriptCacheSize:      1000,
		SbatchPath:           "sbatch",
		SqueuePath:           "squeue",
		ScancelPath:          "scancel",
		SinfoPath:            "sinfo",
		SacctPath:            "sacct",
		LogLevel:             "info",
	}
}

// LocalJob tracks a job submitted by this agent
type LocalJob struct {
	SlurmJobID   string
	QuantumJobID string
	State        relay.JobState
	SubmittedAt  time.Time
	StartedAt    time.Time
	CompletedAt  time.Time
	NodeList     string
	ExitCode     int
}

// AgentMetrics tracks agent performance
type AgentMetrics struct {
	JobsSubmitted    int64
	JobsCompleted    int64
	JobsFailed       int64
	SubmitLatencyMs  []float64
	MessagesSent     int64
	MessagesReceived int64
	ReconnectCount   int64
}

// NewAgent creates a new Quantum Agent
func NewAgent(config *AgentConfig) *Agent {
	if config == nil {
		config = DefaultAgentConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Agent{
		config:      config,
		scriptCache: make(map[string]string),
		activeJobs:  make(map[string]*LocalJob),
		metrics:     &AgentMetrics{},
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Run starts the agent and blocks until stopped
func (a *Agent) Run() error {
	log.Printf("Quantum Agent starting for cluster %s (%s)", a.config.ClusterID, a.config.ClusterName)

	// Register if we don't have credentials
	if a.agentID == "" || a.agentToken == "" {
		if err := a.register(); err != nil {
			return fmt.Errorf("registration failed: %w", err)
		}
	}

	// Start background tasks
	a.wg.Add(3)
	go a.heartbeatLoop()
	go a.statusPollLoop()
	go a.metricsLoop()

	// Main connection loop with reconnection
	for {
		select {
		case <-a.ctx.Done():
			a.wg.Wait()
			return nil
		default:
		}

		err := a.connect()
		if err != nil {
			log.Printf("Connection failed: %v", err)
		}

		// Wait before reconnecting
		delay := a.calculateReconnectDelay()
		log.Printf("Reconnecting in %v", delay)

		select {
		case <-time.After(delay):
			a.metricsMu.Lock()
			a.metrics.ReconnectCount++
			a.metricsMu.Unlock()
		case <-a.ctx.Done():
			a.wg.Wait()
			return nil
		}
	}
}

// Stop stops the agent gracefully
func (a *Agent) Stop() {
	log.Println("Agent stopping...")
	a.cancel()

	// Close connection
	a.connMu.Lock()
	if a.conn != nil {
		a.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
		a.conn.Close()
	}
	a.connMu.Unlock()
}

// register registers this agent with the control plane
func (a *Agent) register() error {
	log.Printf("Registering agent with control plane...")

	// Gather cluster info
	clusterInfo, err := a.gatherClusterInfo()
	if err != nil {
		log.Printf("Warning: failed to gather cluster info: %v", err)
	}

	req := relay.RegisterAgentRequest{
		ClusterID:         a.config.ClusterID,
		ClusterName:       a.config.ClusterName,
		AgentVersion:      "1.0.0",
		ClusterInfo:       clusterInfo,
		RegistrationToken: a.config.RegistrationToken,
		Capabilities:      []string{"slurm"},
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return err
	}

	resp, err := http.Post(a.config.RegistrationURL, "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("registration failed: %s", resp.Status)
	}

	var regResp relay.RegisterAgentResponse
	if err := json.NewDecoder(resp.Body).Decode(&regResp); err != nil {
		return err
	}

	if !regResp.Success {
		return fmt.Errorf("registration failed: %s", regResp.ErrorMessage)
	}

	a.agentID = regResp.AgentID
	a.agentToken = regResp.AgentToken

	// Apply initial config
	if regResp.InitialConfig != nil {
		a.applyConfig(regResp.InitialConfig)
	}

	log.Printf("Registration successful. Agent ID: %s", a.agentID)
	return nil
}

// connect establishes a WebSocket connection to the control plane
func (a *Agent) connect() error {
	log.Printf("Connecting to control plane: %s", a.config.ControlPlaneURL)

	header := http.Header{}
	header.Set("X-Agent-ID", a.agentID)
	header.Set("X-Agent-Token", a.agentToken)

	conn, _, err := websocket.DefaultDialer.Dial(a.config.ControlPlaneURL, header)
	if err != nil {
		return err
	}

	a.connMu.Lock()
	a.conn = conn
	a.connMu.Unlock()
	a.connected.Store(true)

	log.Printf("Connected to control plane")

	// Send initial cluster info
	clusterInfo, _ := a.gatherClusterInfo()
	a.sendMessage(&relay.AgentMessage{
		ClusterInfo: clusterInfo,
	})

	// Read messages
	for {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			a.connected.Store(false)
			return err
		}

		a.metricsMu.Lock()
		a.metrics.MessagesReceived++
		a.metricsMu.Unlock()

		var msg relay.ControlPlaneMessage
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			log.Printf("Failed to parse message: %v", err)
			continue
		}

		a.handleMessage(&msg)
	}
}

// handleMessage processes a message from the control plane
func (a *Agent) handleMessage(msg *relay.ControlPlaneMessage) {
	switch {
	case msg.SubmitJob != nil:
		go a.handleSubmitJob(msg.RequestID, msg.SubmitJob)

	case msg.CancelJob != nil:
		go a.handleCancelJob(msg.RequestID, msg.CancelJob)

	case msg.GetStatus != nil:
		go a.handleGetStatus(msg.RequestID, msg.GetStatus)

	case msg.GetLogs != nil:
		go a.handleGetLogs(msg.RequestID, msg.GetLogs)

	case msg.ConfigUpdate != nil:
		a.applyConfig(msg.ConfigUpdate)

	case msg.Ping != nil:
		// Already handled by WebSocket ping/pong

	case msg.Shutdown != nil:
		log.Printf("Received shutdown request: %s", msg.Shutdown.Reason)
		if msg.Shutdown.Graceful {
			a.Stop()
		} else {
			os.Exit(1)
		}
	}
}

// handleSubmitJob submits a job to Slurm
func (a *Agent) handleSubmitJob(requestID string, req *relay.SubmitJobRequest) {
	start := time.Now()

	// Get script content
	script := req.ScriptContent
	if script == "" && req.ScriptHash != "" {
		// Try cache
		a.scriptCacheMu.RLock()
		script = a.scriptCache[req.ScriptHash]
		a.scriptCacheMu.RUnlock()

		if script == "" {
			a.sendJobResult(requestID, "", false, "Script not in cache", "CACHE_MISS")
			return
		}
	}

	// Cache the script
	if script != "" && req.ScriptContent != "" {
		hash := hashScript(script)
		a.scriptCacheMu.Lock()
		a.scriptCache[hash] = script
		a.scriptCacheMu.Unlock()
	}

	// Apply overrides
	if req.Overrides != nil {
		script = a.applyOverrides(script, req.Overrides)
	}

	// Write script to temp file
	tmpFile, err := os.CreateTemp("", "quantum-job-*.sh")
	if err != nil {
		a.sendJobResult(requestID, "", false, err.Error(), "TEMP_FILE_ERROR")
		return
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(script); err != nil {
		tmpFile.Close()
		a.sendJobResult(requestID, "", false, err.Error(), "WRITE_ERROR")
		return
	}
	tmpFile.Close()

	// Make executable
	os.Chmod(tmpFile.Name(), 0755)

	// Submit via sbatch
	cmd := exec.CommandContext(a.ctx, a.config.SbatchPath, tmpFile.Name())

	// Set environment
	cmd.Env = os.Environ()
	for k, v := range req.Environment {
		cmd.Env = append(cmd.Env, fmt.Sprintf("%s=%s", k, v))
	}

	output, err := cmd.Output()
	if err != nil {
		errMsg := err.Error()
		if exitErr, ok := err.(*exec.ExitError); ok {
			errMsg = string(exitErr.Stderr)
		}
		a.sendJobResult(requestID, "", false, errMsg, "SBATCH_ERROR")
		return
	}

	// Parse job ID from output: "Submitted batch job 12345"
	jobID := a.parseSbatchOutput(string(output))
	if jobID == "" {
		a.sendJobResult(requestID, "", false, "Failed to parse job ID from: "+string(output), "PARSE_ERROR")
		return
	}

	// Track the job
	a.activeJobsMu.Lock()
	a.activeJobs[jobID] = &LocalJob{
		SlurmJobID:   jobID,
		QuantumJobID: req.QuantumJobID,
		State:        relay.JobStatePending,
		SubmittedAt:  time.Now(),
	}
	a.activeJobsMu.Unlock()

	// Update metrics
	latency := float64(time.Since(start).Milliseconds())
	a.metricsMu.Lock()
	a.metrics.JobsSubmitted++
	a.metrics.SubmitLatencyMs = append(a.metrics.SubmitLatencyMs, latency)
	if len(a.metrics.SubmitLatencyMs) > 1000 {
		a.metrics.SubmitLatencyMs = a.metrics.SubmitLatencyMs[1:]
	}
	a.metricsMu.Unlock()

	// Send success
	a.sendJobResult(requestID, jobID, true, "", "")

	log.Printf("Submitted job %s (Slurm ID: %s) in %.2fms", req.QuantumJobID, jobID, latency)
}

// handleCancelJob cancels a Slurm job
func (a *Agent) handleCancelJob(requestID string, req *relay.CancelJobRequest) {
	args := []string{req.SlurmJobID}
	if req.Force {
		args = append([]string{"-f"}, args...)
	}

	cmd := exec.CommandContext(a.ctx, a.config.ScancelPath, args...)
	output, err := cmd.CombinedOutput()

	result := &relay.JobCancelResult{
		RequestID:  requestID,
		SlurmJobID: req.SlurmJobID,
		Success:    err == nil,
	}

	if err != nil {
		result.ErrorMessage = string(output)
	}

	// Update local tracking
	a.activeJobsMu.Lock()
	if job, ok := a.activeJobs[req.SlurmJobID]; ok {
		job.State = relay.JobStateCancelled
		job.CompletedAt = time.Now()
	}
	a.activeJobsMu.Unlock()

	a.sendMessage(&relay.AgentMessage{
		CancelResult: result,
	})

	log.Printf("Cancel job %s: success=%v", req.SlurmJobID, result.Success)
}

// handleGetStatus gets status of jobs
func (a *Agent) handleGetStatus(requestID string, req *relay.GetStatusRequest) {
	jobIDs := req.SlurmJobIDs
	if len(jobIDs) == 0 {
		// Get all active jobs
		a.activeJobsMu.RLock()
		for id := range a.activeJobs {
			jobIDs = append(jobIDs, id)
		}
		a.activeJobsMu.RUnlock()
	}

	for _, jobID := range jobIDs {
		status := a.getJobStatus(jobID)
		if status != nil {
			a.sendMessage(&relay.AgentMessage{
				StatusUpdate: status,
			})
		}
	}
}

// handleGetLogs gets logs for a job
func (a *Agent) handleGetLogs(requestID string, req *relay.GetLogsRequest) {
	// Find job output file
	a.activeJobsMu.RLock()
	job, ok := a.activeJobs[req.SlurmJobID]
	a.activeJobsMu.RUnlock()

	if !ok {
		return
	}

	// Default Slurm output file pattern
	outputFile := fmt.Sprintf("slurm-%s.out", job.SlurmJobID)
	if req.LogType == relay.LogTypeStderr {
		outputFile = fmt.Sprintf("slurm-%s.err", job.SlurmJobID)
	}

	// Read file
	data, err := os.ReadFile(outputFile)
	if err != nil {
		return
	}

	// Apply offset and limit
	if req.Offset > 0 && int(req.Offset) < len(data) {
		data = data[req.Offset:]
	}
	if req.Limit > 0 && len(data) > req.Limit {
		data = data[:req.Limit]
	}

	a.sendMessage(&relay.AgentMessage{
		LogChunk: &relay.JobLogChunk{
			SlurmJobID: req.SlurmJobID,
			LogType:    req.LogType,
			Data:       data,
			Offset:     req.Offset,
			EOF:        true, // Simplified - not implementing follow
		},
	})
}

// applyConfig applies configuration updates
func (a *Agent) applyConfig(config *relay.ConfigUpdate) {
	if config.HeartbeatIntervalSec > 0 {
		a.config.HeartbeatInterval = time.Duration(config.HeartbeatIntervalSec) * time.Second
	}
	if config.StatusPollIntervalSec > 0 {
		a.config.StatusPollInterval = time.Duration(config.StatusPollIntervalSec) * time.Second
	}
	if config.MetricsIntervalSec > 0 {
		a.config.MetricsInterval = time.Duration(config.MetricsIntervalSec) * time.Second
	}
	if config.MaxConcurrentSubmits > 0 {
		a.config.MaxConcurrentSubmits = config.MaxConcurrentSubmits
	}
	if len(config.AllowedPartitions) > 0 {
		a.config.AllowedPartitions = config.AllowedPartitions
	}
	if len(config.BlockedPartitions) > 0 {
		a.config.BlockedPartitions = config.BlockedPartitions
	}

	log.Printf("Configuration updated")
}

// ============================================================================
// BACKGROUND LOOPS
// ============================================================================

func (a *Agent) heartbeatLoop() {
	defer a.wg.Done()

	ticker := time.NewTicker(a.config.HeartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if a.connected.Load() {
				a.sendHeartbeat()
			}
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *Agent) statusPollLoop() {
	defer a.wg.Done()

	ticker := time.NewTicker(a.config.StatusPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if a.connected.Load() {
				a.pollJobStatuses()
			}
		case <-a.ctx.Done():
			return
		}
	}
}

func (a *Agent) metricsLoop() {
	defer a.wg.Done()

	ticker := time.NewTicker(a.config.MetricsInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if a.connected.Load() {
				a.sendMetrics()
			}
		case <-a.ctx.Done():
			return
		}
	}
}

// ============================================================================
// SLURM INTERACTION
// ============================================================================

func (a *Agent) sendHeartbeat() {
	resources := a.getResourceUtilization()

	a.activeJobsMu.RLock()
	activeJobs := 0
	pendingJobs := 0
	for _, job := range a.activeJobs {
		if job.State == relay.JobStateRunning {
			activeJobs++
		} else if job.State == relay.JobStatePending {
			pendingJobs++
		}
	}
	a.activeJobsMu.RUnlock()

	a.sendMessage(&relay.AgentMessage{
		Heartbeat: &relay.AgentHeartbeat{
			State:       relay.AgentStateHealthy,
			ActiveJobs:  activeJobs,
			PendingJobs: pendingJobs,
			QueueDepth:  activeJobs + pendingJobs,
			Resources:   resources,
		},
	})
}

func (a *Agent) pollJobStatuses() {
	a.activeJobsMu.RLock()
	jobIDs := make([]string, 0, len(a.activeJobs))
	for id := range a.activeJobs {
		jobIDs = append(jobIDs, id)
	}
	a.activeJobsMu.RUnlock()

	for _, jobID := range jobIDs {
		status := a.getJobStatus(jobID)
		if status == nil {
			continue
		}

		// Update local state
		a.activeJobsMu.Lock()
		if job, ok := a.activeJobs[jobID]; ok {
			oldState := job.State
			job.State = status.State
			job.NodeList = status.NodeList

			if status.StartTimeMs > 0 && job.StartedAt.IsZero() {
				job.StartedAt = time.UnixMilli(status.StartTimeMs)
			}

			// Send update if state changed
			if oldState != status.State {
				a.activeJobsMu.Unlock()
				a.sendMessage(&relay.AgentMessage{
					StatusUpdate: status,
				})

				// Update metrics for completed jobs
				if status.State == relay.JobStateCompleted ||
					status.State == relay.JobStateFailed ||
					status.State == relay.JobStateCancelled {
					a.metricsMu.Lock()
					if status.State == relay.JobStateCompleted {
						a.metrics.JobsCompleted++
					} else {
						a.metrics.JobsFailed++
					}
					a.metricsMu.Unlock()
				}

				continue
			}
		}
		a.activeJobsMu.Unlock()
	}
}

func (a *Agent) getJobStatus(jobID string) *relay.JobStatusUpdate {
	// Try squeue first (for running jobs)
	cmd := exec.CommandContext(a.ctx, a.config.SqueuePath,
		"-j", jobID,
		"-h",
		"-o", "%i|%T|%D|%N|%S|%e|%r")

	output, err := cmd.Output()
	if err == nil && len(output) > 0 {
		return a.parseSqueueOutput(jobID, string(output))
	}

	// Fall back to sacct (for completed jobs)
	cmd = exec.CommandContext(a.ctx, a.config.SacctPath,
		"-j", jobID,
		"-n",
		"-o", "JobID,State,ExitCode,NNodes,NodeList,Start,End",
		"--parsable2")

	output, err = cmd.Output()
	if err != nil {
		return nil
	}

	return a.parseSacctOutput(jobID, string(output))
}

func (a *Agent) parseSqueueOutput(jobID, output string) *relay.JobStatusUpdate {
	output = strings.TrimSpace(output)
	if output == "" {
		return nil
	}

	parts := strings.Split(output, "|")
	if len(parts) < 7 {
		return nil
	}

	// Get quantum job ID from our tracking
	a.activeJobsMu.RLock()
	quantumJobID := ""
	if job, ok := a.activeJobs[jobID]; ok {
		quantumJobID = job.QuantumJobID
	}
	a.activeJobsMu.RUnlock()

	nodes, _ := strconv.Atoi(parts[2])

	return &relay.JobStatusUpdate{
		SlurmJobID:     jobID,
		QuantumJobID:   quantumJobID,
		State:          mapSlurmState(parts[1]),
		NodesAllocated: nodes,
		NodeList:       parts[3],
		Reason:         parts[6],
	}
}

func (a *Agent) parseSacctOutput(jobID, output string) *relay.JobStatusUpdate {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) == 0 {
		return nil
	}

	// Take first line (main job, not steps)
	parts := strings.Split(lines[0], "|")
	if len(parts) < 7 {
		return nil
	}

	// Get quantum job ID
	a.activeJobsMu.RLock()
	quantumJobID := ""
	if job, ok := a.activeJobs[jobID]; ok {
		quantumJobID = job.QuantumJobID
	}
	a.activeJobsMu.RUnlock()

	nodes, _ := strconv.Atoi(parts[3])

	exitCode := 0
	if ec := parts[2]; ec != "" {
		// Format is "0:0" (exit:signal)
		ecParts := strings.Split(ec, ":")
		if len(ecParts) > 0 {
			exitCode, _ = strconv.Atoi(ecParts[0])
		}
	}

	return &relay.JobStatusUpdate{
		SlurmJobID:     jobID,
		QuantumJobID:   quantumJobID,
		State:          mapSlurmState(parts[1]),
		ExitCode:       exitCode,
		NodesAllocated: nodes,
		NodeList:       parts[4],
	}
}

func (a *Agent) getResourceUtilization() *relay.ResourceUtilization {
	// Get cluster utilization via sinfo
	cmd := exec.CommandContext(a.ctx, a.config.SinfoPath,
		"-h",
		"-o", "%C|%G")

	output, err := cmd.Output()
	if err != nil {
		return nil
	}

	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) == 0 {
		return nil
	}

	// Parse first line: "allocated/idle/other/total|gres"
	parts := strings.Split(lines[0], "|")
	if len(parts) < 1 {
		return nil
	}

	cpuParts := strings.Split(parts[0], "/")
	if len(cpuParts) < 4 {
		return nil
	}

	allocated, _ := strconv.Atoi(cpuParts[0])
	_, _ = strconv.Atoi(cpuParts[1]) // idle nodes (not used)
	total, _ := strconv.Atoi(cpuParts[3])

	return &relay.ResourceUtilization{
		CPUPercent:     float64(allocated) / float64(total) * 100,
		NodesTotal:     total,
		NodesAllocated: allocated,
	}
}

func (a *Agent) gatherClusterInfo() (*relay.ClusterInfo, error) {
	info := &relay.ClusterInfo{}

	// Get Slurm version
	cmd := exec.CommandContext(a.ctx, a.config.SinfoPath, "--version")
	output, err := cmd.Output()
	if err == nil {
		info.SlurmVersion = strings.TrimSpace(string(output))
	}

	// Get partitions
	cmd = exec.CommandContext(a.ctx, a.config.SinfoPath,
		"-h",
		"-o", "%P|%a|%D|%G")

	output, err = cmd.Output()
	if err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
			parts := strings.Split(line, "|")
			if len(parts) >= 4 {
				nodes, _ := strconv.Atoi(parts[2])
				info.Partitions = append(info.Partitions, relay.PartitionInfo{
					Name:       strings.TrimSuffix(parts[0], "*"),
					State:      parts[1],
					TotalNodes: nodes,
				})
			}
		}
	}

	return info, nil
}

func (a *Agent) sendMetrics() {
	a.metricsMu.RLock()
	metrics := &relay.AgentMetrics{
		JobsSubmittedTotal: a.metrics.JobsSubmitted,
		JobsCompletedTotal: a.metrics.JobsCompleted,
		JobsFailedTotal:    a.metrics.JobsFailed,
		MessagesSent:       a.metrics.MessagesSent,
		MessagesReceived:   a.metrics.MessagesReceived,
		ReconnectCount:     a.metrics.ReconnectCount,
	}

	// Calculate latency percentiles
	if len(a.metrics.SubmitLatencyMs) > 0 {
		sorted := make([]float64, len(a.metrics.SubmitLatencyMs))
		copy(sorted, a.metrics.SubmitLatencyMs)
		// Simple percentile calculation
		metrics.SubmitLatencyP50Ms = sorted[len(sorted)/2]
		metrics.SubmitLatencyP99Ms = sorted[len(sorted)*99/100]
	}
	a.metricsMu.RUnlock()

	// Get cluster metrics
	resources := a.getResourceUtilization()
	if resources != nil {
		metrics.TotalNodes = resources.NodesTotal
		metrics.AllocatedNodes = resources.NodesAllocated
		metrics.IdleNodes = resources.NodesTotal - resources.NodesAllocated
	}

	a.activeJobsMu.RLock()
	for _, job := range a.activeJobs {
		if job.State == relay.JobStateRunning {
			metrics.RunningJobs++
		} else if job.State == relay.JobStatePending {
			metrics.PendingJobs++
		}
	}
	a.activeJobsMu.RUnlock()

	a.sendMessage(&relay.AgentMessage{
		Metrics: metrics,
	})
}

// ============================================================================
// HELPERS
// ============================================================================

func (a *Agent) sendMessage(msg *relay.AgentMessage) {
	msg.AgentID = a.agentID
	msg.ClusterID = a.config.ClusterID
	msg.SequenceNum = a.sequenceNum.Add(1)
	msg.TimestampMs = time.Now().UnixMilli()

	a.connMu.Lock()
	defer a.connMu.Unlock()

	if a.conn == nil {
		return
	}

	msgBytes, err := json.Marshal(msg)
	if err != nil {
		log.Printf("Failed to marshal message: %v", err)
		return
	}

	if err := a.conn.WriteMessage(websocket.TextMessage, msgBytes); err != nil {
		log.Printf("Failed to send message: %v", err)
		return
	}

	a.metricsMu.Lock()
	a.metrics.MessagesSent++
	a.metricsMu.Unlock()
}

func (a *Agent) sendJobResult(requestID, jobID string, success bool, errMsg, errCode string) {
	a.sendMessage(&relay.AgentMessage{
		JobSubmitResult: &relay.JobSubmitResult{
			RequestID:    requestID,
			Success:      success,
			SlurmJobID:   jobID,
			ErrorMessage: errMsg,
			ErrorCode:    errCode,
		},
	})
}

func (a *Agent) parseSbatchOutput(output string) string {
	// "Submitted batch job 12345"
	re := regexp.MustCompile(`Submitted batch job (\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) >= 2 {
		return matches[1]
	}
	return ""
}

func (a *Agent) applyOverrides(script string, overrides *relay.SlurmOverrides) string {
	if overrides.Partition != "" {
		script = addSbatchDirective(script, "partition", overrides.Partition)
	}
	if overrides.Account != "" {
		script = addSbatchDirective(script, "account", overrides.Account)
	}
	if overrides.QOS != "" {
		script = addSbatchDirective(script, "qos", overrides.QOS)
	}
	if overrides.Reservation != "" {
		script = addSbatchDirective(script, "reservation", overrides.Reservation)
	}
	if overrides.Nodes > 0 {
		script = addSbatchDirective(script, "nodes", strconv.Itoa(overrides.Nodes))
	}
	if overrides.GPUs > 0 {
		script = addSbatchDirective(script, "gpus", strconv.Itoa(overrides.GPUs))
	}
	if overrides.TimeLimit != "" {
		script = addSbatchDirective(script, "time", overrides.TimeLimit)
	}
	if overrides.Constraint != "" {
		script = addSbatchDirective(script, "constraint", overrides.Constraint)
	}
	return script
}

func (a *Agent) calculateReconnectDelay() time.Duration {
	delay := a.config.ReconnectDelay

	// Exponential backoff
	a.metricsMu.RLock()
	reconnects := a.metrics.ReconnectCount
	a.metricsMu.RUnlock()

	for i := int64(0); i < reconnects && delay < a.config.ReconnectMaxDelay; i++ {
		delay *= 2
	}

	if delay > a.config.ReconnectMaxDelay {
		delay = a.config.ReconnectMaxDelay
	}

	return delay
}

func addSbatchDirective(script, key, value string) string {
	directive := fmt.Sprintf("#SBATCH --%s=%s", key, value)
	existingPattern := fmt.Sprintf("#SBATCH --%s=", key)

	// Check if directive already exists
	if strings.Contains(script, existingPattern) {
		lines := strings.Split(script, "\n")
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), existingPattern) {
				lines[i] = directive
				break
			}
		}
		return strings.Join(lines, "\n")
	}

	// Add after shebang
	lines := strings.Split(script, "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "#!/") {
			return strings.Join(append(lines[:i+1], append([]string{directive}, lines[i+1:]...)...), "\n")
		}
	}

	return directive + "\n" + script
}

func mapSlurmState(state string) relay.JobState {
	switch strings.ToUpper(state) {
	case "PENDING", "PD":
		return relay.JobStatePending
	case "RUNNING", "R":
		return relay.JobStateRunning
	case "COMPLETING", "CG":
		return relay.JobStateCompleting
	case "COMPLETED", "CD":
		return relay.JobStateCompleted
	case "FAILED", "F":
		return relay.JobStateFailed
	case "CANCELLED", "CA":
		return relay.JobStateCancelled
	case "TIMEOUT", "TO":
		return relay.JobStateTimeout
	case "NODE_FAIL", "NF":
		return relay.JobStateNodeFail
	case "PREEMPTED", "PR":
		return relay.JobStatePreempted
	case "SUSPENDED", "S":
		return relay.JobStateSuspended
	default:
		return relay.JobStateUnknown
	}
}

func hashScript(script string) string {
	h := sha256.Sum256([]byte(script))
	return hex.EncodeToString(h[:])
}

// ============================================================================
// PERSISTENCE (for agent restart)
// ============================================================================

// AgentState persists agent state to disk
type AgentStateFile struct {
	AgentID    string `json:"agent_id"`
	AgentToken string `json:"agent_token"`
}

// LoadState loads persisted agent state
func (a *Agent) LoadState(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var state AgentStateFile
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}

	a.agentID = state.AgentID
	a.agentToken = state.AgentToken
	return nil
}

// SaveState saves agent state to disk
func (a *Agent) SaveState(path string) error {
	state := AgentStateFile{
		AgentID:    a.agentID,
		AgentToken: a.agentToken,
	}

	data, err := json.Marshal(state)
	if err != nil {
		return err
	}

	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0600)
}
