// Package server implements the Quantum Relay Server
// This runs in the Quantum Control Plane and accepts connections from agents
package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/lifeiscrazy/quantumhpc/pkg/relay"
)

// RelayServer manages connections from Quantum Agents
type RelayServer struct {
	// Configuration
	config *ServerConfig

	// Connected agents
	agents   map[string]*relay.AgentInfo // agentID -> AgentInfo
	agentsMu sync.RWMutex

	// Cluster index (for routing)
	clusters   map[string]*relay.AgentInfo // clusterID -> AgentInfo
	clustersMu sync.RWMutex

	// Job tracking
	jobs   map[string]*JobTracker // quantumJobID -> tracker
	jobsMu sync.RWMutex

	// Pending requests (waiting for response from agent)
	pending   map[string]chan *relay.AgentMessage // requestID -> response channel
	pendingMu sync.RWMutex

	// Registration tokens
	regTokens   map[string]*RegistrationToken
	regTokensMu sync.RWMutex

	// WebSocket upgrader
	upgrader websocket.Upgrader

	// Callbacks
	onAgentConnected    func(agent *relay.AgentInfo)
	onAgentDisconnected func(agent *relay.AgentInfo)
	onJobStatusUpdate   func(update *relay.JobStatusUpdate)

	// Lifecycle
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// ServerConfig configures the relay server
type ServerConfig struct {
	// Network
	ListenAddr string // e.g., ":8443"
	TLSCert    string // Path to TLS cert
	TLSKey     string // Path to TLS key

	// Timeouts
	HandshakeTimeout time.Duration
	PingInterval     time.Duration
	PongTimeout      time.Duration

	// Limits
	MaxAgents           int
	MaxMessageSize      int64
	MaxPendingRequests  int
	RequestTimeout      time.Duration

	// Authentication
	JWTSecret []byte
}

// DefaultServerConfig returns sensible defaults
func DefaultServerConfig() *ServerConfig {
	return &ServerConfig{
		ListenAddr:         ":8443",
		HandshakeTimeout:   10 * time.Second,
		PingInterval:       30 * time.Second,
		PongTimeout:        60 * time.Second,
		MaxAgents:          1000,
		MaxMessageSize:     10 * 1024 * 1024, // 10MB
		MaxPendingRequests: 10000,
		RequestTimeout:     60 * time.Second,
	}
}

// JobTracker tracks a job submitted to an agent
type JobTracker struct {
	QuantumJobID string
	SlurmJobID   string
	AgentID      string
	ClusterID    string
	State        relay.JobState
	SubmittedAt  time.Time
	StartedAt    time.Time
	CompletedAt  time.Time
	LastUpdate   time.Time
}

// RegistrationToken allows one-time agent registration
type RegistrationToken struct {
	Token       string
	ClusterID   string
	ClusterName string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	Used        bool
}

// NewRelayServer creates a new relay server
func NewRelayServer(config *ServerConfig) *RelayServer {
	if config == nil {
		config = DefaultServerConfig()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &RelayServer{
		config:    config,
		agents:    make(map[string]*relay.AgentInfo),
		clusters:  make(map[string]*relay.AgentInfo),
		jobs:      make(map[string]*JobTracker),
		pending:   make(map[string]chan *relay.AgentMessage),
		regTokens: make(map[string]*RegistrationToken),
		upgrader: websocket.Upgrader{
			HandshakeTimeout: config.HandshakeTimeout,
			ReadBufferSize:   1024,
			WriteBufferSize:  1024,
			CheckOrigin: func(r *http.Request) bool {
				return true // Allow all origins (agents connect from anywhere)
			},
		},
		ctx:    ctx,
		cancel: cancel,
	}
}

// Start starts the relay server
func (s *RelayServer) Start() error {
	mux := http.NewServeMux()

	// WebSocket endpoint for agent connections
	mux.HandleFunc("/relay/connect", s.handleConnect)

	// REST endpoints for management
	mux.HandleFunc("/relay/register", s.handleRegister)
	mux.HandleFunc("/relay/agents", s.handleListAgents)
	mux.HandleFunc("/relay/agents/", s.handleAgentStatus)

	server := &http.Server{
		Addr:    s.config.ListenAddr,
		Handler: mux,
	}

	// Start cleanup goroutine
	s.wg.Add(1)
	go s.cleanupLoop()

	log.Printf("Relay server listening on %s", s.config.ListenAddr)

	if s.config.TLSCert != "" && s.config.TLSKey != "" {
		return server.ListenAndServeTLS(s.config.TLSCert, s.config.TLSKey)
	}
	return server.ListenAndServe()
}

// Stop stops the relay server
func (s *RelayServer) Stop() {
	s.cancel()

	// Close all agent connections
	s.agentsMu.Lock()
	for _, agent := range s.agents {
		agent.Close()
	}
	s.agentsMu.Unlock()

	s.wg.Wait()
}

// handleConnect handles WebSocket connections from agents
func (s *RelayServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	// Authenticate agent
	agentToken := r.Header.Get("X-Agent-Token")
	agentID := r.Header.Get("X-Agent-ID")

	if agentID == "" || agentToken == "" {
		http.Error(w, "Missing authentication", http.StatusUnauthorized)
		return
	}

	// Verify token (in production, validate JWT)
	if !s.validateAgentToken(agentID, agentToken) {
		http.Error(w, "Invalid token", http.StatusUnauthorized)
		return
	}

	// Upgrade to WebSocket
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade failed: %v", err)
		return
	}

	// Set connection limits
	conn.SetReadLimit(s.config.MaxMessageSize)

	// Handle the connection
	s.handleAgentConnection(conn, agentID)
}

// handleAgentConnection manages a connected agent
func (s *RelayServer) handleAgentConnection(conn *websocket.Conn, agentID string) {
	defer conn.Close()

	// Get or create agent info
	agent := s.getOrCreateAgent(agentID)
	if agent == nil {
		log.Printf("Failed to get agent info for %s", agentID)
		return
	}

	log.Printf("Agent connected: %s (cluster: %s)", agentID, agent.ClusterID)

	// Notify callback
	if s.onAgentConnected != nil {
		s.onAgentConnected(agent)
	}

	// Setup ping/pong
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(s.config.PongTimeout))
		return nil
	})

	// Start writer goroutine
	writerDone := make(chan struct{})
	go s.agentWriter(conn, agent, writerDone)

	// Read messages from agent
	for {
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Agent %s connection error: %v", agentID, err)
			}
			break
		}

		// Parse message
		var msg relay.AgentMessage
		if err := json.Unmarshal(msgBytes, &msg); err != nil {
			log.Printf("Failed to parse message from agent %s: %v", agentID, err)
			continue
		}

		// Process message
		s.processAgentMessage(agent, &msg)
	}

	// Cleanup
	agent.Close()
	<-writerDone

	s.removeAgent(agentID)

	log.Printf("Agent disconnected: %s", agentID)

	// Notify callback
	if s.onAgentDisconnected != nil {
		s.onAgentDisconnected(agent)
	}
}

// agentWriter writes messages to the agent
func (s *RelayServer) agentWriter(conn *websocket.Conn, agent *relay.AgentInfo, done chan struct{}) {
	defer close(done)

	pingTicker := time.NewTicker(s.config.PingInterval)
	defer pingTicker.Stop()

	for {
		select {
		case msg, ok := <-agent.SendChan:
			if !ok {
				return
			}

			msgBytes, err := json.Marshal(msg)
			if err != nil {
				log.Printf("Failed to marshal message: %v", err)
				continue
			}

			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msgBytes); err != nil {
				log.Printf("Failed to send message to agent %s: %v", agent.AgentID, err)
				return
			}

		case <-pingTicker.C:
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}

		case <-agent.CloseChan:
			return

		case <-s.ctx.Done():
			return
		}
	}
}

// processAgentMessage processes a message from an agent
func (s *RelayServer) processAgentMessage(agent *relay.AgentInfo, msg *relay.AgentMessage) {
	switch {
	case msg.Heartbeat != nil:
		agent.UpdateHeartbeat(msg.Heartbeat)

	case msg.JobSubmitResult != nil:
		s.handleJobSubmitResult(agent, msg.JobSubmitResult)

	case msg.StatusUpdate != nil:
		s.handleJobStatusUpdate(agent, msg.StatusUpdate)

	case msg.CancelResult != nil:
		s.handleJobCancelResult(agent, msg.CancelResult)

	case msg.Metrics != nil:
		agent.UpdateMetrics(msg.Metrics)

	case msg.Error != nil:
		log.Printf("Agent %s error: %s - %s", agent.AgentID, msg.Error.ErrorCode, msg.Error.ErrorMessage)
		if msg.Error.Fatal {
			agent.Close()
		}

	case msg.ClusterInfo != nil:
		agent.ClusterInfo = msg.ClusterInfo

	case msg.LogChunk != nil:
		s.handleLogChunk(agent, msg.LogChunk)
	}
}

// handleJobSubmitResult handles a job submission result
func (s *RelayServer) handleJobSubmitResult(agent *relay.AgentInfo, result *relay.JobSubmitResult) {
	// Find pending request
	s.pendingMu.Lock()
	ch, ok := s.pending[result.RequestID]
	if ok {
		delete(s.pending, result.RequestID)
	}
	s.pendingMu.Unlock()

	if ok {
		ch <- &relay.AgentMessage{JobSubmitResult: result}
		close(ch)
	}

	// Update job tracker
	if result.Success {
		s.jobsMu.Lock()
		// Find job by request ID pattern (quantum job ID)
		for qjID, tracker := range s.jobs {
			if tracker.AgentID == agent.AgentID && tracker.SlurmJobID == "" {
				tracker.SlurmJobID = result.SlurmJobID
				tracker.State = relay.JobStatePending
				log.Printf("Job %s submitted as Slurm job %s on cluster %s",
					qjID, result.SlurmJobID, agent.ClusterID)
				break
			}
		}
		s.jobsMu.Unlock()
	}
}

// handleJobStatusUpdate handles a job status update
func (s *RelayServer) handleJobStatusUpdate(agent *relay.AgentInfo, update *relay.JobStatusUpdate) {
	s.jobsMu.Lock()
	tracker, ok := s.jobs[update.QuantumJobID]
	if ok {
		tracker.State = update.State
		tracker.LastUpdate = time.Now()

		if update.StartTimeMs > 0 && tracker.StartedAt.IsZero() {
			tracker.StartedAt = time.UnixMilli(update.StartTimeMs)
		}
		if update.EndTimeMs > 0 && tracker.CompletedAt.IsZero() {
			tracker.CompletedAt = time.UnixMilli(update.EndTimeMs)
		}
	}
	s.jobsMu.Unlock()

	// Notify callback
	if s.onJobStatusUpdate != nil {
		s.onJobStatusUpdate(update)
	}
}

// handleJobCancelResult handles a job cancellation result
func (s *RelayServer) handleJobCancelResult(agent *relay.AgentInfo, result *relay.JobCancelResult) {
	// Find pending request
	s.pendingMu.Lock()
	ch, ok := s.pending[result.RequestID]
	if ok {
		delete(s.pending, result.RequestID)
	}
	s.pendingMu.Unlock()

	if ok {
		ch <- &relay.AgentMessage{CancelResult: result}
		close(ch)
	}
}

// handleLogChunk handles a log chunk from an agent
func (s *RelayServer) handleLogChunk(agent *relay.AgentInfo, chunk *relay.JobLogChunk) {
	// In production, stream to log aggregator or storage
	// For now, just log
	log.Printf("Log chunk from job %s (%s): %d bytes at offset %d",
		chunk.SlurmJobID, chunk.LogType, len(chunk.Data), chunk.Offset)
}

// ============================================================================
// PUBLIC API
// ============================================================================

// SubmitJob submits a job to a specific cluster
func (s *RelayServer) SubmitJob(ctx context.Context, clusterID string, req *relay.SubmitJobRequest) (*relay.JobSubmitResult, error) {
	// Find agent for cluster
	agent := s.getAgentForCluster(clusterID)
	if agent == nil {
		return nil, fmt.Errorf("no agent connected for cluster %s", clusterID)
	}

	// Generate request ID
	requestID := generateRequestID()

	// Create response channel
	respChan := make(chan *relay.AgentMessage, 1)
	s.pendingMu.Lock()
	s.pending[requestID] = respChan
	s.pendingMu.Unlock()

	// Track the job
	s.jobsMu.Lock()
	s.jobs[req.QuantumJobID] = &JobTracker{
		QuantumJobID: req.QuantumJobID,
		AgentID:      agent.AgentID,
		ClusterID:    clusterID,
		State:        relay.JobStateUnknown,
		SubmittedAt:  time.Now(),
	}
	s.jobsMu.Unlock()

	// Send request to agent
	msg := &relay.ControlPlaneMessage{
		RequestID:   requestID,
		TimestampMs: time.Now().UnixMilli(),
		SubmitJob:   req,
	}

	if !agent.Send(msg) {
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return nil, fmt.Errorf("failed to send to agent %s", agent.AgentID)
	}

	// Wait for response
	select {
	case resp := <-respChan:
		if resp.JobSubmitResult != nil {
			return resp.JobSubmitResult, nil
		}
		return nil, fmt.Errorf("unexpected response type")

	case <-ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return nil, ctx.Err()

	case <-time.After(s.config.RequestTimeout):
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return nil, fmt.Errorf("request timeout")
	}
}

// CancelJob cancels a job on a cluster
func (s *RelayServer) CancelJob(ctx context.Context, clusterID, slurmJobID, quantumJobID, reason string) error {
	agent := s.getAgentForCluster(clusterID)
	if agent == nil {
		return fmt.Errorf("no agent connected for cluster %s", clusterID)
	}

	requestID := generateRequestID()
	respChan := make(chan *relay.AgentMessage, 1)

	s.pendingMu.Lock()
	s.pending[requestID] = respChan
	s.pendingMu.Unlock()

	msg := &relay.ControlPlaneMessage{
		RequestID:   requestID,
		TimestampMs: time.Now().UnixMilli(),
		CancelJob: &relay.CancelJobRequest{
			SlurmJobID:   slurmJobID,
			QuantumJobID: quantumJobID,
			Reason:       reason,
		},
	}

	if !agent.Send(msg) {
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return fmt.Errorf("failed to send to agent")
	}

	select {
	case resp := <-respChan:
		if resp.CancelResult != nil && !resp.CancelResult.Success {
			return fmt.Errorf("cancel failed: %s", resp.CancelResult.ErrorMessage)
		}
		return nil

	case <-ctx.Done():
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return ctx.Err()

	case <-time.After(s.config.RequestTimeout):
		s.pendingMu.Lock()
		delete(s.pending, requestID)
		s.pendingMu.Unlock()
		return fmt.Errorf("request timeout")
	}
}

// GetJobStatus gets the status of a job
func (s *RelayServer) GetJobStatus(quantumJobID string) (*JobTracker, error) {
	s.jobsMu.RLock()
	defer s.jobsMu.RUnlock()

	tracker, ok := s.jobs[quantumJobID]
	if !ok {
		return nil, fmt.Errorf("job not found: %s", quantumJobID)
	}

	return tracker, nil
}

// ListAgents returns all connected agents
func (s *RelayServer) ListAgents() []*relay.AgentInfo {
	s.agentsMu.RLock()
	defer s.agentsMu.RUnlock()

	agents := make([]*relay.AgentInfo, 0, len(s.agents))
	for _, agent := range s.agents {
		agents = append(agents, agent)
	}
	return agents
}

// GetAgent returns a specific agent
func (s *RelayServer) GetAgent(agentID string) *relay.AgentInfo {
	s.agentsMu.RLock()
	defer s.agentsMu.RUnlock()
	return s.agents[agentID]
}

// GetAgentForCluster returns the agent for a cluster
func (s *RelayServer) getAgentForCluster(clusterID string) *relay.AgentInfo {
	s.clustersMu.RLock()
	defer s.clustersMu.RUnlock()
	return s.clusters[clusterID]
}

// CreateRegistrationToken creates a one-time registration token
func (s *RelayServer) CreateRegistrationToken(clusterID, clusterName string, ttl time.Duration) string {
	token := generateToken()

	s.regTokensMu.Lock()
	s.regTokens[token] = &RegistrationToken{
		Token:       token,
		ClusterID:   clusterID,
		ClusterName: clusterName,
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(ttl),
	}
	s.regTokensMu.Unlock()

	return token
}

// ============================================================================
// INTERNAL HELPERS
// ============================================================================

func (s *RelayServer) getOrCreateAgent(agentID string) *relay.AgentInfo {
	s.agentsMu.Lock()
	defer s.agentsMu.Unlock()

	if agent, ok := s.agents[agentID]; ok {
		return agent
	}

	// Agent should have been registered first
	return nil
}

func (s *RelayServer) removeAgent(agentID string) {
	s.agentsMu.Lock()
	agent, ok := s.agents[agentID]
	if ok {
		delete(s.agents, agentID)
	}
	s.agentsMu.Unlock()

	if ok && agent.ClusterID != "" {
		s.clustersMu.Lock()
		delete(s.clusters, agent.ClusterID)
		s.clustersMu.Unlock()
	}
}

func (s *RelayServer) validateAgentToken(agentID, token string) bool {
	// In production, validate JWT
	// For now, simple validation
	s.agentsMu.RLock()
	defer s.agentsMu.RUnlock()

	_, ok := s.agents[agentID]
	return ok
}

func (s *RelayServer) cleanupLoop() {
	defer s.wg.Done()

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.cleanupExpiredTokens()
			s.cleanupStaleAgents()
			s.cleanupCompletedJobs()

		case <-s.ctx.Done():
			return
		}
	}
}

func (s *RelayServer) cleanupExpiredTokens() {
	s.regTokensMu.Lock()
	defer s.regTokensMu.Unlock()

	now := time.Now()
	for token, info := range s.regTokens {
		if now.After(info.ExpiresAt) || info.Used {
			delete(s.regTokens, token)
		}
	}
}

func (s *RelayServer) cleanupStaleAgents() {
	s.agentsMu.Lock()
	defer s.agentsMu.Unlock()

	staleThreshold := time.Now().Add(-5 * time.Minute)
	for agentID, agent := range s.agents {
		if agent.LastHeartbeat.Before(staleThreshold) {
			log.Printf("Removing stale agent: %s (last heartbeat: %v)", agentID, agent.LastHeartbeat)
			agent.Close()
			delete(s.agents, agentID)
		}
	}
}

func (s *RelayServer) cleanupCompletedJobs() {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()

	// Keep completed jobs for 24 hours
	cutoff := time.Now().Add(-24 * time.Hour)
	for jobID, tracker := range s.jobs {
		if !tracker.CompletedAt.IsZero() && tracker.CompletedAt.Before(cutoff) {
			delete(s.jobs, jobID)
		}
	}
}

// ============================================================================
// HTTP HANDLERS
// ============================================================================

func (s *RelayServer) handleRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req relay.RegisterAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Validate registration token
	s.regTokensMu.Lock()
	tokenInfo, ok := s.regTokens[req.RegistrationToken]
	if !ok || tokenInfo.Used || time.Now().After(tokenInfo.ExpiresAt) {
		s.regTokensMu.Unlock()
		http.Error(w, "Invalid or expired registration token", http.StatusUnauthorized)
		return
	}
	tokenInfo.Used = true
	s.regTokensMu.Unlock()

	// Generate agent credentials
	agentID := generateAgentID()
	agentToken := generateToken()

	// Create agent
	agent := relay.NewAgentInfo(agentID, req.ClusterID, req.ClusterName, req.AgentVersion)
	agent.Capabilities = req.Capabilities
	agent.ClusterInfo = req.ClusterInfo

	// Register agent
	s.agentsMu.Lock()
	s.agents[agentID] = agent
	s.agentsMu.Unlock()

	s.clustersMu.Lock()
	s.clusters[req.ClusterID] = agent
	s.clustersMu.Unlock()

	// Return response
	resp := relay.RegisterAgentResponse{
		Success:    true,
		AgentID:    agentID,
		AgentToken: agentToken,
		InitialConfig: &relay.ConfigUpdate{
			HeartbeatIntervalSec:  30,
			StatusPollIntervalSec: 10,
			MetricsIntervalSec:    60,
			MaxConcurrentSubmits:  100,
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)

	log.Printf("Agent registered: %s for cluster %s (%s)", agentID, req.ClusterID, req.ClusterName)
}

func (s *RelayServer) handleListAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	agents := s.ListAgents()

	type agentSummary struct {
		AgentID       string            `json:"agent_id"`
		ClusterID     string            `json:"cluster_id"`
		ClusterName   string            `json:"cluster_name"`
		State         relay.AgentState  `json:"state"`
		ConnectedAt   time.Time         `json:"connected_at"`
		LastHeartbeat time.Time         `json:"last_heartbeat"`
		ActiveJobs    int               `json:"active_jobs"`
	}

	summaries := make([]agentSummary, 0, len(agents))
	for _, agent := range agents {
		summaries = append(summaries, agentSummary{
			AgentID:       agent.AgentID,
			ClusterID:     agent.ClusterID,
			ClusterName:   agent.ClusterName,
			State:         agent.State,
			ConnectedAt:   agent.ConnectedAt,
			LastHeartbeat: agent.LastHeartbeat,
			ActiveJobs:    agent.ActiveJobs,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(summaries)
}

func (s *RelayServer) handleAgentStatus(w http.ResponseWriter, r *http.Request) {
	// Extract agent ID from path
	// /relay/agents/{agentID}
	agentID := r.URL.Path[len("/relay/agents/"):]
	if agentID == "" {
		http.Error(w, "Agent ID required", http.StatusBadRequest)
		return
	}

	agent := s.GetAgent(agentID)
	if agent == nil {
		http.Error(w, "Agent not found", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agent)
}

// ============================================================================
// UTILITIES
// ============================================================================

func generateRequestID() string {
	return fmt.Sprintf("req-%s", generateShortID())
}

func generateAgentID() string {
	return fmt.Sprintf("agent-%s", generateShortID())
}

func generateToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateShortID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// hashScript creates a hash of a script for caching
func hashScript(script string) string {
	h := sha256.Sum256([]byte(script))
	return hex.EncodeToString(h[:])
}

// ============================================================================
// CALLBACKS
// ============================================================================

// OnAgentConnected sets a callback for when an agent connects
func (s *RelayServer) OnAgentConnected(fn func(*relay.AgentInfo)) {
	s.onAgentConnected = fn
}

// OnAgentDisconnected sets a callback for when an agent disconnects
func (s *RelayServer) OnAgentDisconnected(fn func(*relay.AgentInfo)) {
	s.onAgentDisconnected = fn
}

// OnJobStatusUpdate sets a callback for job status updates
func (s *RelayServer) OnJobStatusUpdate(fn func(*relay.JobStatusUpdate)) {
	s.onJobStatusUpdate = fn
}

// ============================================================================
// LISTENER INTERFACE (for custom transports)
// ============================================================================

// Listener interface for custom transports (e.g., gRPC, QUIC)
type Listener interface {
	Accept() (net.Conn, error)
	Close() error
	Addr() net.Addr
}

// ServeListener serves on a custom listener
func (s *RelayServer) ServeListener(listener Listener) error {
	// For custom transport implementations
	// This allows using gRPC or QUIC instead of WebSocket
	return fmt.Errorf("not implemented - use Start() for WebSocket")
}

// Ensure RelayServer implements io.Closer
var _ io.Closer = (*RelayServer)(nil)

// Close implements io.Closer
func (s *RelayServer) Close() error {
	s.Stop()
	return nil
}
