package audit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Logger is the main audit logger interface
type Logger interface {
	LogEvent(ctx context.Context, event *AuditEvent) error
	LogEventAsync(ctx context.Context, event *AuditEvent) <-chan error
	Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error)
	Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error)
	Close() error
}

// OutputType represents the type of output destination
type OutputType string

const (
	OutputTypeFile     OutputType = "file"
	OutputTypeDatabase OutputType = "database"
	OutputTypeSyslog   OutputType = "syslog"
	OutputTypeSIEM     OutputType = "siem"
)

// Config represents the audit logger configuration
type Config struct {
	// Outputs
	Outputs         []OutputType `json:"outputs"`
	FilePath        string       `json:"file_path"`
	DatabaseConfig  *DatabaseConfig `json:"database_config"`
	SyslogConfig    *SyslogConfig `json:"syslog_config"`
	SIEMConfig      *SIEMConfig   `json:"siem_config"`

	// Performance
	BufferSize      int           `json:"buffer_size"`
	BatchSize       int           `json:"batch_size"`
	FlushInterval   time.Duration `json:"flush_interval"`
	MaxRetries      int           `json:"max_retries"`

	// Security
	EnableHashChain bool          `json:"enable_hash_chain"`
	SigningKey      string        `json:"signing_key"`
	Immutable       bool          `json:"immutable"`

	// Retention
	RetentionPolicy  *RetentionPolicy `json:"retention_policy"`

	// Cluster info
	ClusterID       string `json:"cluster_id"`
	NodeID          string `json:"node_id"`
}

// SyslogConfig represents syslog configuration
type SyslogConfig struct {
	Network string `json:"network"`
	RAddr   string `json:"raddr"`
	Tag     string `json:"tag"`
}

// AuditLogger implements the Logger interface
type AuditLogger struct {
	config      *Config
	logger      *zap.Logger
	storage     Storage
	eventChan   chan *AuditEvent
	errorChan   chan error
	wg          sync.WaitGroup
	ctx         context.Context
	cancel      context.CancelFunc
	prevHash    string
	hashChainMu sync.Mutex
	metrics     *Metrics
}

// Metrics tracks audit logger metrics
type Metrics struct {
	mu              sync.RWMutex
	eventsLogged    int64
	eventsFailed    int64
	totalLatency    time.Duration
	lastEventTime   time.Time
	throughputPerSec float64
}

// NewAuditLogger creates a new audit logger
func NewAuditLogger(config *Config, storage Storage) (*AuditLogger, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}
	if storage == nil {
		return nil, fmt.Errorf("storage cannot be nil")
	}

	// Set defaults
	if config.BufferSize == 0 {
		config.BufferSize = 10000
	}
	if config.BatchSize == 0 {
		config.BatchSize = 100
	}
	if config.FlushInterval == 0 {
		config.FlushInterval = 5 * time.Second
	}
	if config.MaxRetries == 0 {
		config.MaxRetries = 3
	}

	// Setup zap logger
	zapConfig := zap.NewProductionConfig()
	zapConfig.OutputPaths = []string{"stdout"}
	zapConfig.ErrorOutputPaths = []string{"stderr"}
	zapConfig.EncoderConfig.TimeKey = "timestamp"
	zapConfig.EncoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder

	zapLogger, err := zapConfig.Build()
	if err != nil {
		return nil, fmt.Errorf("failed to create zap logger: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	auditLogger := &AuditLogger{
		config:    config,
		logger:    zapLogger,
		storage:   storage,
		eventChan: make(chan *AuditEvent, config.BufferSize),
		errorChan: make(chan error, 100),
		ctx:       ctx,
		cancel:    cancel,
		metrics:   &Metrics{},
	}

	// Start background workers
	auditLogger.wg.Add(1)
	go auditLogger.processEvents()

	return auditLogger, nil
}

// LogEvent logs an audit event synchronously
func (l *AuditLogger) LogEvent(ctx context.Context, event *AuditEvent) error {
	startTime := time.Now()

	// Validate event
	if err := l.validateEvent(event); err != nil {
		l.logger.Error("Invalid audit event", zap.Error(err))
		return fmt.Errorf("invalid event: %w", err)
	}

	// Enrich event
	if err := l.enrichEvent(event); err != nil {
		l.logger.Error("Failed to enrich event", zap.Error(err))
		return fmt.Errorf("failed to enrich event: %w", err)
	}

	// Generate hash chain if enabled
	if l.config.EnableHashChain {
		if err := l.generateHashChain(event); err != nil {
			l.logger.Error("Failed to generate hash chain", zap.Error(err))
			return fmt.Errorf("failed to generate hash chain: %w", err)
		}
	}

	// Log to zap for structured logging
	l.logToZap(event)

	// Store event
	if err := l.storage.Store(ctx, event); err != nil {
		l.updateMetrics(false, time.Since(startTime))
		return fmt.Errorf("failed to store event: %w", err)
	}

	l.updateMetrics(true, time.Since(startTime))
	return nil
}

// LogEventAsync logs an audit event asynchronously
func (l *AuditLogger) LogEventAsync(ctx context.Context, event *AuditEvent) <-chan error {
	errChan := make(chan error, 1)

	go func() {
		defer close(errChan)

		// Validate event
		if err := l.validateEvent(event); err != nil {
			l.logger.Error("Invalid audit event", zap.Error(err))
			errChan <- fmt.Errorf("invalid event: %w", err)
			return
		}

		// Enrich event
		if err := l.enrichEvent(event); err != nil {
			l.logger.Error("Failed to enrich event", zap.Error(err))
			errChan <- fmt.Errorf("failed to enrich event: %w", err)
			return
		}

		// Generate hash chain if enabled
		if l.config.EnableHashChain {
			if err := l.generateHashChain(event); err != nil {
				l.logger.Error("Failed to generate hash chain", zap.Error(err))
				errChan <- fmt.Errorf("failed to generate hash chain: %w", err)
				return
			}
		}

		// Send to event channel
		select {
		case l.eventChan <- event:
			errChan <- nil
		case <-ctx.Done():
			errChan <- ctx.Err()
		case <-time.After(5 * time.Second):
			errChan <- fmt.Errorf("timeout waiting for event channel")
		}
	}()

	return errChan
}

// Query queries audit events
func (l *AuditLogger) Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error) {
	return l.storage.Query(ctx, options)
}

// Stats returns audit statistics
func (l *AuditLogger) Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error) {
	return l.storage.Stats(ctx, filter)
}

// Close closes the audit logger
func (l *AuditLogger) Close() error {
	l.cancel()

	// Close event channel
	close(l.eventChan)

	// Wait for workers to finish
	l.wg.Wait()

	// Flush storage
	if err := l.storage.Close(); err != nil {
		return fmt.Errorf("failed to close storage: %w", err)
	}

	// Sync logger
	l.logger.Sync()
	return nil
}

// processEvents processes events from the channel
func (l *AuditLogger) processEvents() {
	defer l.wg.Done()

	batch := make([]*AuditEvent, 0, l.config.BatchSize)
	ticker := time.NewTicker(l.config.FlushInterval)
	defer ticker.Stop()

	flushBatch := func() {
		if len(batch) == 0 {
			return
		}

		ctx, cancel := context.WithTimeout(l.ctx, 30*time.Second)
		defer cancel()

		if err := l.storage.StoreBatch(ctx, batch); err != nil {
			l.logger.Error("Failed to store batch",
				zap.Int("batch_size", len(batch)),
				zap.Error(err))
			l.metrics.mu.Lock()
			l.metrics.eventsFailed += int64(len(batch))
			l.metrics.mu.Unlock()
		} else {
			for _, event := range batch {
				l.logToZap(event)
			}
			l.metrics.mu.Lock()
			l.metrics.eventsLogged += int64(len(batch))
			l.metrics.mu.Unlock()
		}

		batch = batch[:0]
	}

	for {
		select {
		case event, ok := <-l.eventChan:
			if !ok {
				flushBatch()
				return
			}
			batch = append(batch, event)
			if len(batch) >= l.config.BatchSize {
				flushBatch()
			}

		case <-ticker.C:
			flushBatch()

		case <-l.ctx.Done():
			flushBatch()
			return
		}
	}
}

// validateEvent validates an audit event
func (l *AuditLogger) validateEvent(event *AuditEvent) error {
	if event == nil {
		return fmt.Errorf("event cannot be nil")
	}
	if event.EventType == "" {
		return fmt.Errorf("event_type is required")
	}
	if event.Severity == "" {
		return fmt.Errorf("severity is required")
	}
	if event.Result == "" {
		return fmt.Errorf("result is required")
	}
	if event.Timestamp.IsZero() {
		return fmt.Errorf("timestamp is required")
	}
	return nil
}

// enrichEvent enriches an audit event with additional information
func (l *AuditLogger) enrichEvent(event *AuditEvent) error {
	// Generate ID if not present
	if event.ID == "" {
		event.ID = uuid.New().String()
	}

	// Add cluster info
	if l.config.ClusterID != "" && event.ClusterID == "" {
		event.ClusterID = l.config.ClusterID
	}
	if l.config.NodeID != "" && event.NodeID == "" {
		event.NodeID = l.config.NodeID
	}

	// Ensure timestamp is set
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}

	return nil
}

// generateHashChain generates a hash chain for tamper evidence
func (l *AuditLogger) generateHashChain(event *AuditEvent) error {
	l.hashChainMu.Lock()
	defer l.hashChainMu.Unlock()

	// Marshal event to JSON
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	// Calculate hash
	hash := sha256.Sum256(data)
	event.EventHash = hex.EncodeToString(hash[:])

	// Link to previous hash
	event.PrevHash = l.prevHash
	l.prevHash = event.EventHash

	return nil
}

// logToZap logs the event to zap for structured logging
func (l *AuditLogger) logToZap(event *AuditEvent) {
	fields := []zap.Field{
		zap.String("audit_id", event.ID),
		zap.String("event_type", string(event.EventType)),
		zap.String("severity", string(event.Severity)),
		zap.String("result", string(event.Result)),
		zap.Time("timestamp", event.Timestamp),
	}

	if event.UserID != "" {
		fields = append(fields, zap.String("user_id", event.UserID))
	}
	if event.Username != "" {
		fields = append(fields, zap.String("username", event.Username))
	}
	if event.ResourceID != "" {
		fields = append(fields, zap.String("resource_id", event.ResourceID))
	}
	if event.ResourceType != "" {
		fields = append(fields, zap.String("resource_type", event.ResourceType))
	}
	if event.IPAddress != "" {
		fields = append(fields, zap.String("ip_address", event.IPAddress))
	}
	if event.Message != "" {
		fields = append(fields, zap.String("message", event.Message))
	}

	switch event.Severity {
	case SeverityCritical:
		l.logger.Error("Audit event", fields...)
	case SeverityError:
		l.logger.Error("Audit event", fields...)
	case SeverityWarning:
		l.logger.Warn("Audit event", fields...)
	default:
		l.logger.Info("Audit event", fields...)
	}
}

// updateMetrics updates logger metrics
func (l *AuditLogger) updateMetrics(success bool, latency time.Duration) {
	l.metrics.mu.Lock()
	defer l.metrics.mu.Unlock()

	if success {
		l.metrics.eventsLogged++
	} else {
		l.metrics.eventsFailed++
	}
	l.metrics.totalLatency += latency
	l.metrics.lastEventTime = time.Now()

	// Calculate throughput over last minute
	if l.metrics.eventsLogged > 0 {
		l.metrics.throughputPerSec = float64(l.metrics.eventsLogged) / time.Since(l.metrics.lastEventTime).Seconds()
	}
}

// GetMetrics returns current metrics
func (l *AuditLogger) GetMetrics() *Metrics {
	l.metrics.mu.RLock()
	defer l.metrics.mu.RUnlock()

	return &Metrics{
		eventsLogged:     l.metrics.eventsLogged,
		eventsFailed:     l.metrics.eventsFailed,
		totalLatency:     l.metrics.totalLatency,
		lastEventTime:    l.metrics.lastEventTime,
		throughputPerSec: l.metrics.throughputPerSec,
	}
}

// FileOutput writes audit events to a file
type FileOutput struct {
	filePath string
	file     *os.File
	mu       sync.Mutex
	logger   *zap.Logger
}

// NewFileOutput creates a new file output
func NewFileOutput(filePath string, logger *zap.Logger) (*FileOutput, error) {
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create directory: %w", err)
	}

	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	return &FileOutput{
		filePath: filePath,
		file:     file,
		logger:   logger,
	}, nil
}

// Write writes an event to the file
func (fo *FileOutput) Write(event *AuditEvent) error {
	fo.mu.Lock()
	defer fo.mu.Unlock()

	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	if _, err := fo.file.Write(append(data, '\n')); err != nil {
		return fmt.Errorf("failed to write event: %w", err)
	}

	return nil
}

// Close closes the file output
func (fo *FileOutput) Close() error {
	return fo.file.Close()
}

// Rotate rotates the log file
func (fo *FileOutput) Rotate() error {
	fo.mu.Lock()
	defer fo.mu.Unlock()

	if err := fo.file.Close(); err != nil {
		return fmt.Errorf("failed to close file: %w", err)
	}

	// Rename current file
	timestamp := time.Now().Format("20060102-150405")
	oldPath := fo.filePath
	newPath := fmt.Sprintf("%s.%s", oldPath, timestamp)

	if err := os.Rename(oldPath, newPath); err != nil {
		return fmt.Errorf("failed to rename file: %w", err)
	}

	// Open new file
	file, err := os.OpenFile(fo.filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open new file: %w", err)
	}

	fo.file = file
	return nil
}
