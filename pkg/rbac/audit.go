package rbac

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// ============================================================================
// AUDIT EVENT
// ============================================================================

// AuditEvent represents an authorization decision for audit logging
type AuditEvent struct {
	Timestamp   time.Time `json:"timestamp"`
	UserID      string    `json:"user_id"`
	Username    string    `json:"username"`
	Action      Action    `json:"action"`
	Resource    Resource  `json:"resource"`
	ResourceID  string    `json:"resource_id,omitempty"`
	Namespace   string    `json:"namespace,omitempty"`
	ClusterID   string    `json:"cluster_id,omitempty"`
	Allowed     bool      `json:"allowed"`
	Denied      bool      `json:"denied"`
	Reason      string    `json:"reason,omitempty"`
	GrantedBy   string    `json:"granted_by,omitempty"`
	DeniedBy    string    `json:"denied_by,omitempty"`
	CacheHit    bool      `json:"cache_hit"`
	RequestID   string    `json:"request_id,omitempty"`
	IPAddress   string    `json:"ip_address,omitempty"`
	UserAgent   string    `json:"user_agent,omitempty"`
	SessionID   string    `json:"session_id,omitempty"`
	Duration    int64     `json:"duration_ms,omitempty"`
	Metadata    Metadata  `json:"metadata,omitempty"`
}

// IsDenied returns true if the request was denied
func (e *AuditEvent) IsDenied() bool {
	return e.Denied || !e.Allowed
}

// String returns a string representation of the audit event
func (e *AuditEvent) String() string {
	status := "ALLOWED"
	if e.IsDenied() {
		status = "DENIED"
	}
	return fmt.Sprintf("[%s] %s %s:%s by %s (%s) - %s",
		e.Timestamp.Format(time.RFC3339),
		status,
		e.Resource,
		e.Action,
		e.Username,
		e.IPAddress,
		e.Reason,
	)
}

// ============================================================================
// AUDIT LOGGER INTERFACE
// ============================================================================

// AuditLogger defines the interface for audit logging
type AuditLogger interface {
	// Log logs an audit event
	Log(event *AuditEvent) error

	// Close closes the audit logger and flushes any buffered events
	Close() error

	// Flush flushes any buffered events
	Flush() error
}

// ============================================================================
// DEFAULT AUDIT LOGGER
// ============================================================================

// DefaultAuditLogger logs audit events to a file
type DefaultAuditLogger struct {
	mu       sync.Mutex
	logger   *logrus.Logger
	file     *os.File
	filePath string
	buffer   chan *AuditEvent
	stopChan chan struct{}
	wg       sync.WaitGroup
}

// AuditLoggerConfig represents the configuration for the audit logger
type AuditLoggerConfig struct {
	FilePath       string
	MaxFileSize    int64
	MaxBackups     int
	MaxAge         int
	BufferSize     int
	FlushInterval  time.Duration
	EnableConsole  bool
	EnableJSON     bool
	EnableSyslog   bool
	RemoteEndpoint string // For remote logging
}

// DefaultAuditLoggerConfig returns the default audit logger configuration
func DefaultAuditLoggerConfig() *AuditLoggerConfig {
	return &AuditLoggerConfig{
		FilePath:      "/var/log/quantumhpc/audit.log",
		MaxFileSize:   100 * 1024 * 1024, // 100 MB
		MaxBackups:    10,
		MaxAge:        30, // days
		BufferSize:    1000,
		FlushInterval: 5 * time.Second,
		EnableConsole: false,
		EnableJSON:    true,
	}
}

// NewDefaultAuditLogger creates a new default audit logger
func NewDefaultAuditLogger() *DefaultAuditLogger {
	return NewAuditLoggerWithConfig(DefaultAuditLoggerConfig())
}

// NewAuditLoggerWithConfig creates a new audit logger with the given configuration
func NewAuditLoggerWithConfig(config *AuditLoggerConfig) *DefaultAuditLogger {
	logger := logrus.New()
	logger.SetLevel(logrus.InfoLevel)

	if config.EnableJSON {
		logger.SetFormatter(&logrus.JSONFormatter{
			TimestampFormat: time.RFC3339,
		})
	} else {
		logger.SetFormatter(&logrus.TextFormatter{
			FullTimestamp:   true,
			TimestampFormat: time.RFC3339,
		})
	}

	al := &DefaultAuditLogger{
		logger:   logger,
		filePath: config.FilePath,
		buffer:   make(chan *AuditEvent, config.BufferSize),
		stopChan: make(chan struct{}),
	}

	// Open log file
	if config.FilePath != "" {
		if err := al.openFile(config.FilePath); err != nil {
			logger.WithError(err).Error("failed to open audit log file")
		}
	}

	// Start background goroutine
	al.wg.Add(1)
	go al.run(config.FlushInterval)

	return al
}

// openFile opens the audit log file
func (al *DefaultAuditLogger) openFile(filePath string) error {
	// Ensure directory exists
	dir := filePath[:len(filePath)-len(filePath[len(filePath)-1:])]
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0640)
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}

	al.file = file
	al.logger.SetOutput(file)
	return nil
}

// Log logs an audit event
func (al *DefaultAuditLogger) Log(event *AuditEvent) error {
	select {
	case al.buffer <- event:
		return nil
	default:
		// Buffer is full, log directly
		return al.logDirect(event)
	}
}

// logDirect logs an event directly to the logger
func (al *DefaultAuditLogger) logDirect(event *AuditEvent) error {
	al.mu.Lock()
	defer al.mu.Unlock()

	// Log denied events with a higher level
	level := logrus.InfoLevel
	if event.IsDenied() {
		level = logrus.WarnLevel
	}

	al.logger.WithFields(logrus.Fields{
		"user_id":     event.UserID,
		"username":    event.Username,
		"action":      event.Action,
		"resource":    event.Resource,
		"resource_id": event.ResourceID,
		"namespace":   event.Namespace,
		"cluster_id":  event.ClusterID,
		"allowed":     event.Allowed,
		"denied":      event.Denied,
		"reason":      event.Reason,
		"granted_by":  event.GrantedBy,
		"denied_by":   event.DeniedBy,
		"cache_hit":   event.CacheHit,
		"request_id":  event.RequestID,
		"ip_address":  event.IPAddress,
		"user_agent":  event.UserAgent,
		"session_id":  event.SessionID,
		"duration_ms": event.Duration,
	}).Log(level, event.String())

	return nil
}

// run runs the background goroutine to flush buffered events
func (al *DefaultAuditLogger) run(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer al.wg.Done()

	for {
		select {
		case event := <-al.buffer:
			if err := al.logDirect(event); err != nil {
				// Log to stderr as fallback
				fmt.Fprintf(os.Stderr, "failed to log audit event: %v\n", err)
			}
		case <-ticker.C:
			al.flush()
		case <-al.stopChan:
			al.flush()
			return
		}
	}
}

// flush flushes all buffered events
func (al *DefaultAuditLogger) flush() {
	for {
		select {
		case event := <-al.buffer:
			if err := al.logDirect(event); err != nil {
				fmt.Fprintf(os.Stderr, "failed to log audit event: %v\n", err)
			}
		default:
			return
		}
	}
}

// Flush flushes any buffered events
func (al *DefaultAuditLogger) Flush() error {
	al.flush()
	return nil
}

// Close closes the audit logger
func (al *DefaultAuditLogger) Close() error {
	al.mu.Lock()

	select {
	case <-al.stopChan:
		// Already closed
		al.mu.Unlock()
		return nil
	default:
		close(al.stopChan)
	}
	al.mu.Unlock()

	al.wg.Wait()

	if al.file != nil {
		al.mu.Lock()
		defer al.mu.Unlock()
		return al.file.Close()
	}

	return nil
}

// ============================================================================
// ASYNC AUDIT LOGGER
// ============================================================================

// AsyncAuditLogger sends audit events asynchronously to multiple backends
type AsyncAuditLogger struct {
	backends  []AuditLogger
	buffer    chan *AuditEvent
	stopChan  chan struct{}
	wg        sync.WaitGroup
	batchSize int
}

// AsyncAuditLoggerConfig represents the configuration for async audit logger
type AsyncAuditLoggerConfig struct {
	BufferSize   int
	BatchSize    int
	FlushTimeout time.Duration
}

// DefaultAsyncAuditLoggerConfig returns the default configuration
func DefaultAsyncAuditLoggerConfig() *AsyncAuditLoggerConfig {
	return &AsyncAuditLoggerConfig{
		BufferSize:   10000,
		BatchSize:    100,
		FlushTimeout: 1 * time.Second,
	}
}

// NewAsyncAuditLogger creates a new async audit logger
func NewAsyncAuditLogger(backends ...AuditLogger) *AsyncAuditLogger {
	return NewAsyncAuditLoggerWithConfig(DefaultAsyncAuditLoggerConfig(), backends...)
}

// NewAsyncAuditLoggerWithConfig creates a new async audit logger with config
func NewAsyncAuditLoggerWithConfig(config *AsyncAuditLoggerConfig, backends ...AuditLogger) *AsyncAuditLogger {
	al := &AsyncAuditLogger{
		backends:  backends,
		buffer:    make(chan *AuditEvent, config.BufferSize),
		stopChan:  make(chan struct{}),
		batchSize: config.BatchSize,
	}

	al.wg.Add(1)
	go al.run(config.BatchSize, config.FlushTimeout)

	return al
}

// Log logs an audit event
func (al *AsyncAuditLogger) Log(event *AuditEvent) error {
	select {
	case al.buffer <- event:
		return nil
	default:
		// Buffer is full, log directly
		return al.logToAll(event)
	}
}

// run runs the background batch processor
func (al *AsyncAuditLogger) run(batchSize int, timeout time.Duration) {
	defer al.wg.Done()

	ticker := time.NewTicker(timeout)
	defer ticker.Stop()

	batch := make([]*AuditEvent, 0, batchSize)

	for {
		select {
		case event := <-al.buffer:
			batch = append(batch, event)
			if len(batch) >= batchSize {
				al.flushBatch(batch)
				batch = make([]*AuditEvent, 0, batchSize)
			}
		case <-ticker.C:
			if len(batch) > 0 {
				al.flushBatch(batch)
				batch = make([]*AuditEvent, 0, batchSize)
			}
		case <-al.stopChan:
			if len(batch) > 0 {
				al.flushBatch(batch)
			}
			return
		}
	}
}

// flushBatch flushes a batch of events
func (al *AsyncAuditLogger) flushBatch(batch []*AuditEvent) {
	for _, event := range batch {
		if err := al.logToAll(event); err != nil {
			// Log to stderr as fallback
			fmt.Fprintf(os.Stderr, "failed to log audit event: %v\n", err)
		}
	}
}

// logToAll logs to all backends
func (al *AsyncAuditLogger) logToAll(event *AuditEvent) error {
	var firstErr error
	for _, backend := range al.backends {
		if err := backend.Log(event); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Flush flushes any buffered events
func (al *AsyncAuditLogger) Flush() error {
	// Drain the buffer
	for {
		select {
		case event := <-al.buffer:
			al.logToAll(event)
		default:
			return nil
		}
	}
}

// Close closes the audit logger
func (al *AsyncAuditLogger) Close() error {
	close(al.stopChan)
	al.wg.Wait()

	// Close all backends
	var firstErr error
	for _, backend := range al.backends {
		if err := backend.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

// ============================================================================
// DATABASE AUDIT LOGGER
// ============================================================================

// DatabaseAuditLogger stores audit events in a database
type DatabaseAuditLogger struct {
	db    AuditDatabase
	batch []*AuditEvent
	mu    sync.Mutex
	size  int
}

// AuditDatabase defines the interface for audit database storage
type AuditDatabase interface {
	StoreAuditEvent(ctx context.Context, event *AuditEvent) error
	StoreAuditEventsBatch(ctx context.Context, events []*AuditEvent) error
	QueryAuditEvents(ctx context.Context, filter AuditFilter) ([]*AuditEvent, error)
}

// AuditFilter represents a filter for querying audit events
type AuditFilter struct {
	UserID      string
	Username    string
	Action      Action
	Resource    Resource
	Namespace   string
	ClusterID   string
	Allowed     *bool
	StartTime   time.Time
	EndTime     time.Time
	Limit       int
	Offset      int
	IPAddress   string
	SessionID   string
}

// NewDatabaseAuditLogger creates a new database audit logger
func NewDatabaseAuditLogger(db AuditDatabase, batchSize int) *DatabaseAuditLogger {
	return &DatabaseAuditLogger{
		db:   db,
		batch: make([]*AuditEvent, 0, batchSize),
		size: batchSize,
	}
}

// Log logs an audit event
func (al *DatabaseAuditLogger) Log(event *AuditEvent) error {
	al.mu.Lock()
	defer al.mu.Unlock()

	al.batch = append(al.batch, event)

	if len(al.batch) >= al.size {
		return al.flush(context.Background())
	}

	return nil
}

// flush flushes the batch to the database
func (al *DatabaseAuditLogger) flush(ctx context.Context) error {
	if len(al.batch) == 0 {
		return nil
	}

	err := al.db.StoreAuditEventsBatch(ctx, al.batch)
	al.batch = make([]*AuditEvent, 0, al.size)
	return err
}

// Flush flushes any buffered events
func (al *DatabaseAuditLogger) Flush() error {
	al.mu.Lock()
	defer al.mu.Unlock()
	return al.flush(context.Background())
}

// Close closes the audit logger
func (al *DatabaseAuditLogger) Close() error {
	return al.Flush()
}

// Query queries audit events from the database
func (al *DatabaseAuditLogger) Query(ctx context.Context, filter AuditFilter) ([]*AuditEvent, error) {
	return al.db.QueryAuditEvents(ctx, filter)
}

// ============================================================================
// STREAMING AUDIT LOGGER
// ============================================================================

// StreamingAuditLogger streams audit events to external systems
type StreamingAuditLogger struct {
	streamers []AuditStreamer
}

// AuditStreamer defines the interface for streaming audit events
type AuditStreamer interface {
	Stream(ctx context.Context, event *AuditEvent) error
	Close() error
}

// NewStreamingAuditLogger creates a new streaming audit logger
func NewStreamingAuditLogger(streamers ...AuditStreamer) *StreamingAuditLogger {
	return &StreamingAuditLogger{
		streamers: streamers,
	}
}

// Log logs an audit event
func (al *StreamingAuditLogger) Log(event *AuditEvent) error {
	ctx := context.Background()
	var firstErr error

	for _, streamer := range al.streamers {
		if err := streamer.Stream(ctx, event); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

// Flush is a no-op for streaming logger
func (al *StreamingAuditLogger) Flush() error {
	return nil
}

// Close closes all streamers
func (al *StreamingAuditLogger) Close() error {
	var firstErr error
	for _, streamer := range al.streamers {
		if err := streamer.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// ============================================================================
// KAFKA AUDIT STREAMER
// ============================================================================

// KafkaAuditStreamer streams audit events to Kafka
type KafkaAuditStreamer struct {
	producer  KafkaProducer
	topic     string
	marshaler func(*AuditEvent) ([]byte, error)
}

// KafkaProducer defines the interface for Kafka producer
type KafkaProducer interface {
	Produce(topic string, key []byte, value []byte) error
	Close() error
}

// NewKafkaAuditStreamer creates a new Kafka audit streamer
func NewKafkaAuditStreamer(producer KafkaProducer, topic string) *KafkaAuditStreamer {
	return &KafkaAuditStreamer{
		producer:  producer,
		topic:     topic,
		marshaler: JSONMarshaler,
	}
}

// JSONMarshaler marshals an audit event to JSON
func JSONMarshaler(event *AuditEvent) ([]byte, error) {
	return json.Marshal(event)
}

// Stream streams an audit event to Kafka
func (s *KafkaAuditStreamer) Stream(ctx context.Context, event *AuditEvent) error {
	data, err := s.marshaler(event)
	if err != nil {
		return fmt.Errorf("failed to marshal audit event: %w", err)
	}

	// Use user ID as key for partitioning
	key := []byte(event.UserID)

	return s.producer.Produce(s.topic, key, data)
}

// Close closes the streamer
func (s *KafkaAuditStreamer) Close() error {
	return s.producer.Close()
}

// ============================================================================
// COMPOSITE AUDIT LOGGER
// ============================================================================

// CompositeAuditLogger combines multiple audit loggers
type CompositeAuditLogger struct {
	loggers []AuditLogger
}

// NewCompositeAuditLogger creates a new composite audit logger
func NewCompositeAuditLogger(loggers ...AuditLogger) *CompositeAuditLogger {
	return &CompositeAuditLogger{
		loggers: loggers,
	}
}

// Log logs to all underlying loggers
func (al *CompositeAuditLogger) Log(event *AuditEvent) error {
	var firstErr error
	for _, logger := range al.loggers {
		if err := logger.Log(event); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Flush flushes all underlying loggers
func (al *CompositeAuditLogger) Flush() error {
	var firstErr error
	for _, logger := range al.loggers {
		if err := logger.Flush(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Close closes all underlying loggers
func (al *CompositeAuditLogger) Close() error {
	var firstErr error
	for _, logger := range al.loggers {
		if err := logger.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// AddLogger adds a logger to the composite
func (al *CompositeAuditLogger) AddLogger(logger AuditLogger) {
	al.loggers = append(al.loggers, logger)
}
