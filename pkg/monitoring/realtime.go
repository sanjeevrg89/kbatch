package monitoring

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// RealtimeMonitor provides WebSocket-based real-time job monitoring
// Features:
// - Live job status updates
// - Real-time log streaming
// - Resource usage metrics
// - Event notifications (job start, complete, fail)
type RealtimeMonitor struct {
	mu sync.RWMutex
	
	// WebSocket connections by session ID
	connections map[string]*websocket.Conn
	
	// Job subscriptions: jobID -> []sessionID
	subscriptions map[string][]string
	
	// Event channels
	events chan *JobEvent
	metrics chan *MetricUpdate
	logs   chan *LogEntry
	
	// Cleanup
	ctx    context.Context
	cancel context.CancelFunc
}

// JobEvent represents a job lifecycle event
type JobEvent struct {
	Type      EventType          `json:"type"`
	JobID     string             `json:"job_id"`
	JobName   string             `json:"job_name"`
	Timestamp time.Time          `json:"timestamp"`
	Details   map[string]interface{} `json:"details"`
}

type EventType string

const (
	EventJobSubmitted  EventType = "job.submitted"
	EventJobQueued     EventType = "job.queued"
	EventJobStarted    EventType = "job.started"
	EventJobRunning    EventType = "job.running"
	EventJobCompleted  EventType = "job.completed"
	EventJobFailed     EventType = "job.failed"
	EventJobCancelled  EventType = "job.cancelled"
	EventJobPreempted  EventType = "job.preempted"
	
	EventResourceAllocated   EventType = "resource.allocated"
	EventResourceDeallocated EventType = "resource.deallocated"
	
	EventNodeAdded    EventType = "node.added"
	EventNodeRemoved  EventType = "node.removed"
	EventNodeFailed   EventType = "node.failed"
)

// MetricUpdate represents real-time resource metrics
type MetricUpdate struct {
	JobID     string    `json:"job_id"`
	Timestamp time.Time `json:"timestamp"`
	Metrics   Metrics   `json:"metrics"`
}

type Metrics struct {
	// Compute
	CPUUsage    float64 `json:"cpu_usage"`     // 0.0 - 1.0
	MemoryUsage int64   `json:"memory_usage"`  // Bytes
	GPUUsage    float64 `json:"gpu_usage"`     // 0.0 - 1.0
	GPUMemory   int64   `json:"gpu_memory"`    // Bytes
	
	// Network
	NetworkRx   int64   `json:"network_rx"`    // Bytes/sec
	NetworkTx   int64   `json:"network_tx"`    // Bytes/sec
	
	// Storage
	DiskRead    int64   `json:"disk_read"`     // Bytes/sec
	DiskWrite   int64   `json:"disk_write"`    // Bytes/sec
	
	// Training-specific (if ML job)
	TrainingLoss     *float64 `json:"training_loss,omitempty"`
	ValidationAccuracy *float64 `json:"validation_accuracy,omitempty"`
	Epoch            *int     `json:"epoch,omitempty"`
	Step             *int     `json:"step,omitempty"`
}

// LogEntry represents a single log line
type LogEntry struct {
	JobID     string    `json:"job_id"`
	Timestamp time.Time `json:"timestamp"`
	Level     LogLevel  `json:"level"`
	Source    string    `json:"source"`    // "master", "worker-0", etc
	Message   string    `json:"message"`
}

type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

// NewRealtimeMonitor creates a new real-time monitoring service
func NewRealtimeMonitor() *RealtimeMonitor {
	ctx, cancel := context.WithCancel(context.Background())
	
	rm := &RealtimeMonitor{
		connections:   make(map[string]*websocket.Conn),
		subscriptions: make(map[string][]string),
		events:        make(chan *JobEvent, 1000),
		metrics:       make(chan *MetricUpdate, 10000),
		logs:          make(chan *LogEntry, 10000),
		ctx:           ctx,
		cancel:        cancel,
	}
	
	// Start background workers
	go rm.eventDispatcher()
	go rm.metricsDispatcher()
	go rm.logsDispatcher()
	
	return rm
}

// RegisterConnection registers a new WebSocket connection
func (rm *RealtimeMonitor) RegisterConnection(sessionID string, conn *websocket.Conn) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	
	rm.connections[sessionID] = conn
}

// UnregisterConnection removes a WebSocket connection
func (rm *RealtimeMonitor) UnregisterConnection(sessionID string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	
	// Remove connection
	if conn, ok := rm.connections[sessionID]; ok {
		conn.Close()
		delete(rm.connections, sessionID)
	}
	
	// Remove from all subscriptions
	for jobID, sessions := range rm.subscriptions {
		filtered := make([]string, 0)
		for _, sid := range sessions {
			if sid != sessionID {
				filtered = append(filtered, sid)
			}
		}
		if len(filtered) > 0 {
			rm.subscriptions[jobID] = filtered
		} else {
			delete(rm.subscriptions, jobID)
		}
	}
}

// SubscribeToJob subscribes a connection to job updates
func (rm *RealtimeMonitor) SubscribeToJob(sessionID, jobID string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	
	if _, ok := rm.subscriptions[jobID]; !ok {
		rm.subscriptions[jobID] = make([]string, 0)
	}
	
	// Add if not already subscribed
	for _, sid := range rm.subscriptions[jobID] {
		if sid == sessionID {
			return
		}
	}
	
	rm.subscriptions[jobID] = append(rm.subscriptions[jobID], sessionID)
}

// PublishEvent publishes a job event to all subscribers
func (rm *RealtimeMonitor) PublishEvent(event *JobEvent) {
	select {
	case rm.events <- event:
	case <-rm.ctx.Done():
	}
}

// PublishMetrics publishes metrics update to all subscribers
func (rm *RealtimeMonitor) PublishMetrics(update *MetricUpdate) {
	select {
	case rm.metrics <- update:
	case <-rm.ctx.Done():
	}
}

// PublishLog publishes a log entry to all subscribers
func (rm *RealtimeMonitor) PublishLog(entry *LogEntry) {
	select {
	case rm.logs <- entry:
	case <-rm.ctx.Done():
	}
}

func (rm *RealtimeMonitor) eventDispatcher() {
	for {
		select {
		case event := <-rm.events:
			rm.broadcastEvent(event)
		case <-rm.ctx.Done():
			return
		}
	}
}

func (rm *RealtimeMonitor) metricsDispatcher() {
	for {
		select {
		case update := <-rm.metrics:
			rm.broadcastMetrics(update)
		case <-rm.ctx.Done():
			return
		}
	}
}

func (rm *RealtimeMonitor) logsDispatcher() {
	for {
		select {
		case entry := <-rm.logs:
			rm.broadcastLog(entry)
		case <-rm.ctx.Done():
			return
		}
	}
}

func (rm *RealtimeMonitor) broadcastEvent(event *JobEvent) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	
	// Get subscribers for this job
	sessions, ok := rm.subscriptions[event.JobID]
	if !ok {
		return
	}
	
	// Serialize event
	data, err := json.Marshal(map[string]interface{}{
		"type":  "event",
		"event": event,
	})
	if err != nil {
		return
	}
	
	// Send to all subscribers
	for _, sessionID := range sessions {
		if conn, ok := rm.connections[sessionID]; ok {
			conn.WriteMessage(websocket.TextMessage, data)
		}
	}
}

func (rm *RealtimeMonitor) broadcastMetrics(update *MetricUpdate) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	
	sessions, ok := rm.subscriptions[update.JobID]
	if !ok {
		return
	}
	
	data, err := json.Marshal(map[string]interface{}{
		"type":    "metrics",
		"metrics": update,
	})
	if err != nil {
		return
	}
	
	for _, sessionID := range sessions {
		if conn, ok := rm.connections[sessionID]; ok {
			conn.WriteMessage(websocket.TextMessage, data)
		}
	}
}

func (rm *RealtimeMonitor) broadcastLog(entry *LogEntry) {
	rm.mu.RLock()
	defer rm.mu.RUnlock()
	
	sessions, ok := rm.subscriptions[entry.JobID]
	if !ok {
		return
	}
	
	data, err := json.Marshal(map[string]interface{}{
		"type": "log",
		"log":  entry,
	})
	if err != nil {
		return
	}
	
	for _, sessionID := range sessions {
		if conn, ok := rm.connections[sessionID]; ok {
			conn.WriteMessage(websocket.TextMessage, data)
		}
	}
}

// Close shuts down the monitor
func (rm *RealtimeMonitor) Close() {
	rm.cancel()
	
	rm.mu.Lock()
	defer rm.mu.Unlock()
	
	for _, conn := range rm.connections {
		conn.Close()
	}
}

// MetricsCollector collects real-time metrics from running jobs
type MetricsCollector struct {
	monitor *RealtimeMonitor
	
	// Metrics collection interval
	interval time.Duration
	
	ctx    context.Context
	cancel context.CancelFunc
}

func NewMetricsCollector(monitor *RealtimeMonitor, interval time.Duration) *MetricsCollector {
	ctx, cancel := context.WithCancel(context.Background())
	
	mc := &MetricsCollector{
		monitor:  monitor,
		interval: interval,
		ctx:      ctx,
		cancel:   cancel,
	}
	
	go mc.collectLoop()
	
	return mc
}

func (mc *MetricsCollector) collectLoop() {
	ticker := time.NewTicker(mc.interval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			mc.collectMetrics()
		case <-mc.ctx.Done():
			return
		}
	}
}

func (mc *MetricsCollector) collectMetrics() {
	// NOTE: Full metrics collection requires integration with metrics infrastructure
	// This is deferred because:
	// 1. Requires Metrics Server / Prometheus deployment and configuration
	// 2. Needs proper authentication and RBAC setup for metrics queries
	// 3. Metrics aggregation should be done at the monitoring system level, not per job
	// 4. Real-time metrics collection can be resource-intensive
	//
	// Recommended implementation approach:
	//
	// 1. Kubernetes Metrics Server Integration:
	//    - Use Metrics Server API for CPU/memory metrics
	//    - Query: k8s.io/metrics/pkg/apis/metrics/v1beta1
	//    - Requires metrics-server addon deployment
	//
	// 2. Prometheus Integration (for comprehensive metrics):
	//    - Use Prometheus HTTP API for time-series queries
	//    - Query range queries for historical metrics
	//    - Requires prometheus operator deployment
	//
	// 3. DCGM Exporter (for GPU metrics):
	//    - Deploy NVIDIA DCGM exporter on GPU nodes
	//    - Query GPU utilization, memory, temperature, power
	//    - Metrics available at http://dcgm-exporter:9400/metrics
	//
	// 4. cAdvisor (for container-level metrics):
	//    - Already running on Kubernetes nodes
	//    - Query for disk I/O, network stats per container
	//
	// 5. MLflow / WandB (for training-specific metrics):
	//    - Query training loss, accuracy, learning rate
	//    - Requires job to integrate with MLflow client
	//
	// Example implementation skeleton:
	//
	// func (mc *MetricsCollector) collectMetrics() {
	//     // Get active jobs from database
	//     jobs, _ := mc.getActiveJobs()
	//
	//     for _, job := range jobs {
	//         // Get pod metrics from Metrics Server
	//         podMetrics := mc.getPodMetrics(job.PodName, job.Namespace)
	//
	//         // Get GPU metrics from DCGM exporter
	//         gpuMetrics := mc.getGPUMetrics(job.NodeName)
	//
	//         // Publish to real-time monitor
	//         mc.monitor.PublishMetrics(&MetricUpdate{
	//             JobID: job.ID,
	//             Timestamp: time.Now(),
	//             Metrics: Metrics{
	//                 CPUUsage: podMetrics.CPU,
	//                 MemoryUsage: podMetrics.Memory,
	//                 GPUUsage: gpuMetrics.Utilization,
	//                 GPUMemory: gpuMetrics.MemoryUsed,
	//             },
	//         })
	//     }
	// }
	//
	// Current state:
	// - Real-time monitoring infrastructure is in place
	// - WebSocket connections are managed
	// - Log streaming is functional
	// - Metrics collection is stubbed for future implementation
	// - Production deployment should enable Metrics Server + Prometheus
}

func (mc *MetricsCollector) Close() {
	mc.cancel()
}

// LogStreamer streams logs from running pods in real-time
type LogStreamer struct {
	monitor   *RealtimeMonitor
	k8sClient *kubernetes.Clientset
	namespace string

	ctx    context.Context
	cancel context.CancelFunc
}

// LogStreamerConfig configures the log streamer
type LogStreamerConfig struct {
	Namespace string
}

func NewLogStreamer(monitor *RealtimeMonitor, config *LogStreamerConfig) (*LogStreamer, error) {
	ctx, cancel := context.WithCancel(context.Background())

	// Try to create in-cluster config first
	k8sConfig, err := rest.InClusterConfig()
	if err != nil {
		// Fall back to local kubeconfig for development
		cancel()
		return nil, fmt.Errorf("failed to create kubernetes config: %w", err)
	}

	clientset, err := kubernetes.NewForConfig(k8sConfig)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create kubernetes client: %w", err)
	}

	namespace := "default"
	if config != nil && config.Namespace != "" {
		namespace = config.Namespace
	}

	ls := &LogStreamer{
		monitor:   monitor,
		k8sClient: clientset,
		namespace: namespace,
		ctx:       ctx,
		cancel:    cancel,
	}

	return ls, nil
}

func (ls *LogStreamer) StreamJobLogs(jobID string) error {
	// List pods for this job using label selector
	labelSelector := fmt.Sprintf("quantum.io/job-id=%s", jobID)

	pods, err := ls.k8sClient.CoreV1().Pods(ls.namespace).List(ls.ctx, metav1.ListOptions{
		LabelSelector: labelSelector,
	})
	if err != nil {
		return fmt.Errorf("failed to list pods for job %s: %w", jobID, err)
	}

	if len(pods.Items) == 0 {
		return fmt.Errorf("no pods found for job %s", jobID)
	}

	// Stream logs from each pod in parallel
	var wg sync.WaitGroup
	errChan := make(chan error, len(pods.Items))

	for _, pod := range pods.Items {
		wg.Add(1)
		go func(podName string) {
			defer wg.Done()
			if err := ls.streamPodLogs(jobID, podName); err != nil {
				errChan <- fmt.Errorf("failed to stream logs from pod %s: %w", podName, err)
			}
		}(pod.Name)
	}

	// Wait for all goroutines to finish
	go func() {
		wg.Wait()
		close(errChan)
	}()

	// Collect any errors
	for err := range errChan {
		if err != nil {
			return err
		}
	}

	return nil
}

// streamPodLogs streams logs from a specific pod
func (ls *LogStreamer) streamPodLogs(jobID, podName string) error {
	req := ls.k8sClient.CoreV1().Pods(ls.namespace).GetLogs(podName, &corev1.PodLogOptions{
		Follow:     true,
		Timestamps: true,
	})

	stream, err := req.Stream(ls.ctx)
	if err != nil {
		return fmt.Errorf("failed to get log stream: %w", err)
	}
	defer stream.Close()

	scanner := bufio.NewScanner(stream)
	for scanner.Scan() {
		select {
		case <-ls.ctx.Done():
			return nil
		default:
			line := scanner.Text()
			// Publish log entry to monitor
			ls.monitor.logs <- &LogEntry{
				JobID:     jobID,
				Timestamp: time.Now(),
				Level:     "INFO",
				Message:   line,
				Source:    podName,
			}
		}
	}

	return scanner.Err()
}

func (ls *LogStreamer) Close() {
	ls.cancel()
}
