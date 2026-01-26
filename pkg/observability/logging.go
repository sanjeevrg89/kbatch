// Package observability provides world-class logging, tracing, and metrics
// Structured JSON logging with correlation IDs - required for production at scale
package observability

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"time"
)

// LogLevel represents the severity of a log entry
type LogLevel string

const (
	LogLevelDebug LogLevel = "DEBUG"
	LogLevelInfo  LogLevel = "INFO"
	LogLevelWarn  LogLevel = "WARN"
	LogLevelError LogLevel = "ERROR"
	LogLevelFatal LogLevel = "FATAL"
)

// ContextKey for storing logger context
type contextKey string

const (
	loggerContextKey contextKey = "quantum_logger"
	traceIDKey       contextKey = "trace_id"
	spanIDKey        contextKey = "span_id"
	userIDKey        contextKey = "user_id"
	jobIDKey         contextKey = "job_id"
	clusterIDKey     contextKey = "cluster_id"
	requestIDKey     contextKey = "request_id"
)

// LogEntry represents a structured log entry (JSON format)
type LogEntry struct {
	// Standard fields (always present)
	Timestamp string   `json:"timestamp"`
	Level     LogLevel `json:"level"`
	Message   string   `json:"message"`
	Service   string   `json:"service"`
	Version   string   `json:"version"`

	// Correlation fields (for distributed tracing)
	TraceID   string `json:"trace_id,omitempty"`
	SpanID    string `json:"span_id,omitempty"`
	ParentID  string `json:"parent_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`

	// Context fields
	UserID    string `json:"user_id,omitempty"`
	JobID     string `json:"job_id,omitempty"`
	ClusterID string `json:"cluster_id,omitempty"`
	Namespace string `json:"namespace,omitempty"`

	// Error fields
	Error      string `json:"error,omitempty"`
	ErrorCode  string `json:"error_code,omitempty"`
	StackTrace string `json:"stack_trace,omitempty"`

	// Performance fields
	DurationMs float64 `json:"duration_ms,omitempty"`
	StatusCode int     `json:"status_code,omitempty"`

	// Source location
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Function string `json:"function,omitempty"`

	// Additional structured fields
	Fields map[string]interface{} `json:"fields,omitempty"`
}

// Logger is a structured JSON logger with context propagation
type Logger struct {
	mu       sync.RWMutex
	output   io.Writer
	level    LogLevel
	service  string
	version  string
	fields   map[string]interface{}
	hooks    []LogHook
	sampling *SamplingConfig
}

// LogHook is called for each log entry (for audit trail, alerting, etc.)
type LogHook interface {
	Fire(entry *LogEntry) error
	Levels() []LogLevel
}

// SamplingConfig controls log sampling for high-volume logs
type SamplingConfig struct {
	Enabled     bool
	Rate        float64 // 0.0-1.0, percentage of logs to keep
	BurstSize   int     // Number of logs to always keep per second
	PerSecond   int     // Maximum logs per second after burst
}

// LoggerConfig configures the logger
type LoggerConfig struct {
	Output   io.Writer
	Level    LogLevel
	Service  string
	Version  string
	Sampling *SamplingConfig
}

// DefaultLoggerConfig returns sensible defaults
func DefaultLoggerConfig() *LoggerConfig {
	return &LoggerConfig{
		Output:  os.Stdout,
		Level:   LogLevelInfo,
		Service: "quantum",
		Version: "1.0.0",
	}
}

// NewLogger creates a new structured logger
func NewLogger(config *LoggerConfig) *Logger {
	if config == nil {
		config = DefaultLoggerConfig()
	}
	if config.Output == nil {
		config.Output = os.Stdout
	}

	return &Logger{
		output:   config.Output,
		level:    config.Level,
		service:  config.Service,
		version:  config.Version,
		fields:   make(map[string]interface{}),
		sampling: config.Sampling,
	}
}

// Global logger instance
var (
	globalLogger *Logger
	globalMu     sync.RWMutex
)

func init() {
	globalLogger = NewLogger(DefaultLoggerConfig())
}

// SetGlobalLogger sets the global logger instance
func SetGlobalLogger(l *Logger) {
	globalMu.Lock()
	defer globalMu.Unlock()
	globalLogger = l
}

// GetGlobalLogger returns the global logger instance
func GetGlobalLogger() *Logger {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return globalLogger
}

// With creates a new logger with additional fields
func (l *Logger) With(fields map[string]interface{}) *Logger {
	l.mu.RLock()
	defer l.mu.RUnlock()

	newFields := make(map[string]interface{}, len(l.fields)+len(fields))
	for k, v := range l.fields {
		newFields[k] = v
	}
	for k, v := range fields {
		newFields[k] = v
	}

	return &Logger{
		output:   l.output,
		level:    l.level,
		service:  l.service,
		version:  l.version,
		fields:   newFields,
		hooks:    l.hooks,
		sampling: l.sampling,
	}
}

// WithContext creates a logger with context values
func (l *Logger) WithContext(ctx context.Context) *Logger {
	fields := make(map[string]interface{})

	if traceID := ctx.Value(traceIDKey); traceID != nil {
		fields["trace_id"] = traceID
	}
	if spanID := ctx.Value(spanIDKey); spanID != nil {
		fields["span_id"] = spanID
	}
	if userID := ctx.Value(userIDKey); userID != nil {
		fields["user_id"] = userID
	}
	if jobID := ctx.Value(jobIDKey); jobID != nil {
		fields["job_id"] = jobID
	}
	if clusterID := ctx.Value(clusterIDKey); clusterID != nil {
		fields["cluster_id"] = clusterID
	}
	if requestID := ctx.Value(requestIDKey); requestID != nil {
		fields["request_id"] = requestID
	}

	return l.With(fields)
}

// AddHook adds a log hook
func (l *Logger) AddHook(hook LogHook) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.hooks = append(l.hooks, hook)
}

// SetLevel sets the minimum log level
func (l *Logger) SetLevel(level LogLevel) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

// shouldLog returns true if the level should be logged
func (l *Logger) shouldLog(level LogLevel) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()

	levels := map[LogLevel]int{
		LogLevelDebug: 0,
		LogLevelInfo:  1,
		LogLevelWarn:  2,
		LogLevelError: 3,
		LogLevelFatal: 4,
	}

	return levels[level] >= levels[l.level]
}

// log writes a log entry
func (l *Logger) log(level LogLevel, msg string, fields map[string]interface{}) {
	if !l.shouldLog(level) {
		return
	}

	entry := &LogEntry{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Level:     level,
		Message:   msg,
		Service:   l.service,
		Version:   l.version,
		Fields:    make(map[string]interface{}),
	}

	// Add logger fields
	l.mu.RLock()
	for k, v := range l.fields {
		switch k {
		case "trace_id":
			entry.TraceID = fmt.Sprintf("%v", v)
		case "span_id":
			entry.SpanID = fmt.Sprintf("%v", v)
		case "user_id":
			entry.UserID = fmt.Sprintf("%v", v)
		case "job_id":
			entry.JobID = fmt.Sprintf("%v", v)
		case "cluster_id":
			entry.ClusterID = fmt.Sprintf("%v", v)
		case "request_id":
			entry.RequestID = fmt.Sprintf("%v", v)
		default:
			entry.Fields[k] = v
		}
	}
	l.mu.RUnlock()

	// Add call-site fields
	for k, v := range fields {
		switch k {
		case "error":
			if err, ok := v.(error); ok {
				entry.Error = err.Error()
			} else {
				entry.Error = fmt.Sprintf("%v", v)
			}
		case "error_code":
			entry.ErrorCode = fmt.Sprintf("%v", v)
		case "duration_ms":
			if d, ok := v.(float64); ok {
				entry.DurationMs = d
			}
		case "status_code":
			if sc, ok := v.(int); ok {
				entry.StatusCode = sc
			}
		default:
			entry.Fields[k] = v
		}
	}

	// Add source location for errors
	if level == LogLevelError || level == LogLevelFatal {
		if pc, file, line, ok := runtime.Caller(2); ok {
			entry.File = file
			entry.Line = line
			if fn := runtime.FuncForPC(pc); fn != nil {
				entry.Function = fn.Name()
			}
		}
	}

	// Fire hooks
	l.mu.RLock()
	hooks := l.hooks
	l.mu.RUnlock()

	for _, hook := range hooks {
		for _, lvl := range hook.Levels() {
			if lvl == level {
				hook.Fire(entry)
				break
			}
		}
	}

	// Serialize and write
	data, err := json.Marshal(entry)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to marshal log entry: %v\n", err)
		return
	}

	l.mu.Lock()
	l.output.Write(data)
	l.output.Write([]byte("\n"))
	l.mu.Unlock()
}

// Debug logs a debug message
func (l *Logger) Debug(msg string, fields ...map[string]interface{}) {
	f := mergeFields(fields...)
	l.log(LogLevelDebug, msg, f)
}

// Info logs an info message
func (l *Logger) Info(msg string, fields ...map[string]interface{}) {
	f := mergeFields(fields...)
	l.log(LogLevelInfo, msg, f)
}

// Warn logs a warning message
func (l *Logger) Warn(msg string, fields ...map[string]interface{}) {
	f := mergeFields(fields...)
	l.log(LogLevelWarn, msg, f)
}

// Error logs an error message
func (l *Logger) Error(msg string, fields ...map[string]interface{}) {
	f := mergeFields(fields...)
	l.log(LogLevelError, msg, f)
}

// Fatal logs a fatal message and exits
func (l *Logger) Fatal(msg string, fields ...map[string]interface{}) {
	f := mergeFields(fields...)
	l.log(LogLevelFatal, msg, f)
	os.Exit(1)
}

// WithError adds an error to the log fields
func WithError(err error) map[string]interface{} {
	return map[string]interface{}{"error": err}
}

// WithDuration adds a duration to the log fields
func WithDuration(d time.Duration) map[string]interface{} {
	return map[string]interface{}{"duration_ms": float64(d.Milliseconds())}
}

// WithFields creates a fields map
func WithFields(fields map[string]interface{}) map[string]interface{} {
	return fields
}

func mergeFields(fields ...map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for _, f := range fields {
		for k, v := range f {
			result[k] = v
		}
	}
	return result
}

// ============================================================================
// CONTEXT HELPERS
// ============================================================================

// ContextWithTraceID adds a trace ID to the context
func ContextWithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

// ContextWithSpanID adds a span ID to the context
func ContextWithSpanID(ctx context.Context, spanID string) context.Context {
	return context.WithValue(ctx, spanIDKey, spanID)
}

// ContextWithUserID adds a user ID to the context
func ContextWithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// ContextWithJobID adds a job ID to the context
func ContextWithJobID(ctx context.Context, jobID string) context.Context {
	return context.WithValue(ctx, jobIDKey, jobID)
}

// ContextWithClusterID adds a cluster ID to the context
func ContextWithClusterID(ctx context.Context, clusterID string) context.Context {
	return context.WithValue(ctx, clusterIDKey, clusterID)
}

// ContextWithRequestID adds a request ID to the context
func ContextWithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

// TraceIDFromContext extracts trace ID from context
func TraceIDFromContext(ctx context.Context) string {
	if v := ctx.Value(traceIDKey); v != nil {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// ============================================================================
// GLOBAL LOGGING FUNCTIONS
// ============================================================================

// Debug logs a debug message to the global logger
func Debug(msg string, fields ...map[string]interface{}) {
	GetGlobalLogger().Debug(msg, fields...)
}

// Info logs an info message to the global logger
func Info(msg string, fields ...map[string]interface{}) {
	GetGlobalLogger().Info(msg, fields...)
}

// Warn logs a warning message to the global logger
func Warn(msg string, fields ...map[string]interface{}) {
	GetGlobalLogger().Warn(msg, fields...)
}

// Error logs an error message to the global logger
func Error(msg string, fields ...map[string]interface{}) {
	GetGlobalLogger().Error(msg, fields...)
}

// Fatal logs a fatal message to the global logger and exits
func Fatal(msg string, fields ...map[string]interface{}) {
	GetGlobalLogger().Fatal(msg, fields...)
}

// ============================================================================
// AUDIT LOG HOOK
// ============================================================================

// AuditLogHook sends audit-worthy logs to an audit trail
type AuditLogHook struct {
	writer io.Writer
	mu     sync.Mutex
}

// NewAuditLogHook creates a new audit log hook
func NewAuditLogHook(w io.Writer) *AuditLogHook {
	return &AuditLogHook{writer: w}
}

// Fire writes the log entry to the audit trail
func (h *AuditLogHook) Fire(entry *LogEntry) error {
	// Only audit state-changing operations
	if entry.Fields == nil {
		return nil
	}

	action, hasAction := entry.Fields["action"]
	if !hasAction {
		return nil
	}

	auditEntry := map[string]interface{}{
		"timestamp":  entry.Timestamp,
		"action":     action,
		"user_id":    entry.UserID,
		"job_id":     entry.JobID,
		"cluster_id": entry.ClusterID,
		"request_id": entry.RequestID,
		"trace_id":   entry.TraceID,
		"result":     entry.Fields["result"],
		"details":    entry.Fields,
	}

	data, err := json.Marshal(auditEntry)
	if err != nil {
		return err
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	_, err = h.writer.Write(data)
	if err != nil {
		return err
	}
	_, err = h.writer.Write([]byte("\n"))
	return err
}

// Levels returns the levels this hook fires for
func (h *AuditLogHook) Levels() []LogLevel {
	return []LogLevel{LogLevelInfo, LogLevelWarn, LogLevelError}
}
