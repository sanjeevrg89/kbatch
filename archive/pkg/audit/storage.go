//go:build ignore

package audit

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"
)

// Storage interface for audit log storage
type Storage interface {
	Store(ctx context.Context, event *AuditEvent) error
	StoreBatch(ctx context.Context, events []*AuditEvent) error
	Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error)
	Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error)
	Close() error
}

// DatabaseConfig represents database configuration
type DatabaseConfig struct {
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	Database        string        `json:"database"`
	User            string        `json:"user"`
	Password        string        `json:"password"`
	SSLMode         string        `json:"ssl_mode"`
	MaxConnections  int           `json:"max_connections"`
	MinConnections  int           `json:"min_connections"`
	MaxConnLifetime time.Duration `json:"max_conn_lifetime"`
	MaxConnIdleTime time.Duration `json:"max_conn_idle_time"`
	HealthCheckPeriod time.Duration `json:"health_check_period"`
}

// PostgreSQLStorage implements Storage interface for PostgreSQL
type PostgreSQLStorage struct {
	config *DatabaseConfig
	pool   *pgxpool.Pool
	logger *zap.Logger
	mu     sync.RWMutex
}

// NewPostgreSQLStorage creates a new PostgreSQL storage
func NewPostgreSQLStorage(config *DatabaseConfig, logger *zap.Logger) (*PostgreSQLStorage, error) {
	if config == nil {
		return nil, fmt.Errorf("config cannot be nil")
	}

	// Build connection string
	connString := fmt.Sprintf(
		"host=%s port=%d dbname=%s user=%s password=%s sslmode=%s",
		config.Host,
		config.Port,
		config.Database,
		config.User,
		config.Password,
		config.SSLMode,
	)

	// Parse config
	poolConfig, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("failed to parse connection string: %w", err)
	}

	// Set pool parameters
	if config.MaxConnections > 0 {
		poolConfig.MaxConns = int32(config.MaxConnections)
	}
	if config.MinConnections > 0 {
		poolConfig.MinConns = int32(config.MinConnections)
	}
	if config.MaxConnLifetime > 0 {
		poolConfig.MaxConnLifetime = config.MaxConnLifetime
	}
	if config.MaxConnIdleTime > 0 {
		poolConfig.MaxConnIdleTime = config.MaxConnIdleTime
	}
	if config.HealthCheckPeriod > 0 {
		poolConfig.HealthCheckPeriod = config.HealthCheckPeriod
	}

	// Create pool
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Test connection
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	storage := &PostgreSQLStorage{
		config: config,
		pool:   pool,
		logger: logger,
	}

	// Initialize schema
	if err := storage.initSchema(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return storage, nil
}

// initSchema initializes the database schema
func (s *PostgreSQLStorage) initSchema(ctx context.Context) error {
	s.logger.Info("Initializing audit log schema")

	// Create audit_events table
	createTableSQL := `
	CREATE TABLE IF NOT EXISTS audit_events (
		id UUID PRIMARY KEY,
		timestamp TIMESTAMPTZ NOT NULL,
		event_type VARCHAR(100) NOT NULL,
		severity VARCHAR(20) NOT NULL,
		result VARCHAR(20) NOT NULL,
		user_id VARCHAR(255),
		username VARCHAR(255),
		subject_id VARCHAR(255),
		subject_type VARCHAR(100),
		resource_id VARCHAR(255),
		resource_type VARCHAR(100),
		action VARCHAR(100),
		ip_address INET,
		user_agent TEXT,
		request_id VARCHAR(255),
		message TEXT,
		details JSONB,
		metadata JSONB,
		signature TEXT,
		prev_hash TEXT,
		event_hash TEXT,
		duration INTERVAL,
		cluster_id VARCHAR(255),
		node_id VARCHAR(255),
		namespace VARCHAR(255)
	);`

	if _, err := s.pool.Exec(ctx, createTableSQL); err != nil {
		return fmt.Errorf("failed to create audit_events table: %w", err)
	}

	// Create indexes for common queries
	indexes := []string{
		"CREATE INDEX IF NOT EXISTS idx_audit_events_timestamp ON audit_events(timestamp DESC);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_event_type ON audit_events(event_type);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_severity ON audit_events(severity);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_result ON audit_events(result);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_user_id ON audit_events(user_id);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_username ON audit_events(username);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_resource_id ON audit_events(resource_id);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_cluster_id ON audit_events(cluster_id);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_ip_address ON audit_events(ip_address);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_gin_details ON audit_events USING GIN(details);",
		"CREATE INDEX IF NOT EXISTS idx_audit_events_gin_metadata ON audit_events USING GIN(metadata);",
	}

	for _, indexSQL := range indexes {
		if _, err := s.pool.Exec(ctx, indexSQL); err != nil {
			s.logger.Warn("Failed to create index", zap.String("index", indexSQL), zap.Error(err))
		}
	}

	// Create TimescaleDB hypertable if available
	s.initTimescaleDB(ctx)

	return nil
}

// initTimescaleDB initializes TimescaleDB for time-series optimization
func (s *PostgreSQLStorage) initTimescaleDB(ctx context.Context) error {
	// Check if TimescaleDB extension is available
	var extensionExists bool
	err := s.pool.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_extension WHERE extname = 'timescaledb')").Scan(&extensionExists)
	if err != nil || !extensionExists {
		s.logger.Info("TimescaleDB extension not available, using standard PostgreSQL")
		return nil
	}

	// Create hypertable
	createHypertableSQL := `
	DO $$
	BEGIN
		IF NOT EXISTS (
			SELECT 1 FROM timescaledb_information.hypertables
			WHERE hypertable_name = 'audit_events'
		) THEN
			PERFORM create_hypertable('audit_events', 'timestamp', chunk_time_interval => INTERVAL '1 day');
		END IF;
	END $$;`

	if _, err := s.pool.Exec(ctx, createHypertableSQL); err != nil {
		s.logger.Warn("Failed to create TimescaleDB hypertable", zap.Error(err))
		return err
	}

	s.logger.Info("TimescaleDB hypertable created successfully")
	return nil
}

// Store stores a single audit event
func (s *PostgreSQLStorage) Store(ctx context.Context, event *AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	query := `
	INSERT INTO audit_events (
		id, timestamp, event_type, severity, result,
		user_id, username, subject_id, subject_type,
		resource_id, resource_type, action,
		ip_address, user_agent, request_id, message,
		details, metadata, signature, prev_hash, event_hash,
		duration, cluster_id, node_id, namespace
	) VALUES (
		$1, $2, $3, $4, $5,
		$6, $7, $8, $9,
		$10, $11, $12,
		$13, $14, $15, $16,
		$17, $18, $19, $20, $21,
		$22, $23, $24, $25
	)`

	_, err := s.pool.Exec(ctx, query,
		event.ID,
		event.Timestamp,
		event.EventType,
		event.Severity,
		event.Result,
		event.UserID,
		event.Username,
		event.SubjectID,
		event.SubjectType,
		event.ResourceID,
		event.ResourceType,
		event.Action,
		event.IPAddress,
		event.UserAgent,
		event.RequestID,
		event.Message,
		event.Details,
		event.Metadata,
		event.Signature,
		event.PrevHash,
		event.EventHash,
		event.Duration,
		event.ClusterID,
		event.NodeID,
		event.Namespace,
	)

	return err
}

// StoreBatch stores multiple audit events in a single transaction
func (s *PostgreSQLStorage) StoreBatch(ctx context.Context, events []*AuditEvent) error {
	if len(events) == 0 {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	query := `
	INSERT INTO audit_events (
		id, timestamp, event_type, severity, result,
		user_id, username, subject_id, subject_type,
		resource_id, resource_type, action,
		ip_address, user_agent, request_id, message,
		details, metadata, signature, prev_hash, event_hash,
		duration, cluster_id, node_id, namespace
	) VALUES (
		$1, $2, $3, $4, $5,
		$6, $7, $8, $9,
		$10, $11, $12,
		$13, $14, $15, $16,
		$17, $18, $19, $20, $21,
		$22, $23, $24, $25
	)`

	batch := &pgx.Batch{}
	for _, event := range events {
		batch.Queue(query,
			event.ID,
			event.Timestamp,
			event.EventType,
			event.Severity,
			event.Result,
			event.UserID,
			event.Username,
			event.SubjectID,
			event.SubjectType,
			event.ResourceID,
			event.ResourceType,
			event.Action,
			event.IPAddress,
			event.UserAgent,
			event.RequestID,
			event.Message,
			event.Details,
			event.Metadata,
			event.Signature,
			event.PrevHash,
			event.EventHash,
			event.Duration,
			event.ClusterID,
			event.NodeID,
			event.Namespace,
		)
	}

	br := tx.SendBatch(ctx, batch)
	defer br.Close()

	for i := 0; i < len(events); i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("failed to insert event %d: %w", i, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// Query queries audit events with filters
func (s *PostgreSQLStorage) Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `SELECT id, timestamp, event_type, severity, result,
		user_id, username, subject_id, subject_type,
		resource_id, resource_type, action,
		ip_address, user_agent, request_id, message,
		details, metadata, signature, prev_hash, event_hash,
		duration, cluster_id, node_id, namespace
		FROM audit_events`

	whereClause, args := s.buildWhereClause(options.Filter)
	if whereClause != "" {
		query += " WHERE " + whereClause
	}

	// Add ordering
	orderBy := "timestamp DESC"
	if options.OrderBy != "" {
		orderBy = options.OrderBy
	}
	if options.OrderDirection != "" {
		orderBy += " " + options.OrderDirection
	}
	query += " ORDER BY " + orderBy

	// Add limit and offset
	if options.Filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT %d", options.Filter.Limit)
	}
	if options.Filter.Offset > 0 {
		query += fmt.Sprintf(" OFFSET %d", options.Filter.Offset)
	}

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query events: %w", err)
	}
	defer rows.Close()

	events := make([]*AuditEvent, 0)
	for rows.Next() {
		event := &AuditEvent{}
		err := rows.Scan(
			&event.ID,
			&event.Timestamp,
			&event.EventType,
			&event.Severity,
			&event.Result,
			&event.UserID,
			&event.Username,
			&event.SubjectID,
			&event.SubjectType,
			&event.ResourceID,
			&event.ResourceType,
			&event.Action,
			&event.IPAddress,
			&event.UserAgent,
			&event.RequestID,
			&event.Message,
			&event.Details,
			&event.Metadata,
			&event.Signature,
			&event.PrevHash,
			&event.EventHash,
			&event.Duration,
			&event.ClusterID,
			&event.NodeID,
			&event.Namespace,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return events, nil
}

// Stats returns audit statistics
func (s *PostgreSQLStorage) Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	stats := &AuditStats{
		EventsByType:     make(map[EventType]int),
		EventsBySeverity: make(map[EventSeverity]int),
		EventsByUser:     make(map[string]int),
		EventsByResult:   make(map[EventResult]int),
	}

	whereClause, args := s.buildWhereClause(filter)

	// Get total events
	totalQuery := "SELECT COUNT(*) FROM audit_events"
	if whereClause != "" {
		totalQuery += " WHERE " + whereClause
	}
	var totalEvents int64
	if err := s.pool.QueryRow(ctx, totalQuery, args...).Scan(&totalEvents); err != nil {
		return nil, fmt.Errorf("failed to get total events: %w", err)
	}
	stats.TotalEvents = totalEvents

	// Get events by type
	typeQuery := "SELECT event_type, COUNT(*) FROM audit_events"
	if whereClause != "" {
		typeQuery += " WHERE " + whereClause
	}
	typeQuery += " GROUP BY event_type"
	rows, err := s.pool.Query(ctx, typeQuery, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var eventType EventType
			var count int
			if err := rows.Scan(&eventType, &count); err == nil {
				stats.EventsByType[eventType] = count
			}
		}
	}

	// Get events by severity
	severityQuery := "SELECT severity, COUNT(*) FROM audit_events"
	if whereClause != "" {
		severityQuery += " WHERE " + whereClause
	}
	severityQuery += " GROUP BY severity"
	rows, err = s.pool.Query(ctx, severityQuery, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var severity EventSeverity
			var count int
			if err := rows.Scan(&severity, &count); err == nil {
				stats.EventsBySeverity[severity] = count
			}
		}
	}

	// Get events by user
	userQuery := "SELECT username, COUNT(*) FROM audit_events"
	if whereClause != "" {
		userQuery += " WHERE " + whereClause
	}
	userQuery += " GROUP BY username"
	rows, err = s.pool.Query(ctx, userQuery, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var username string
			var count int
			if err := rows.Scan(&username, &count); err == nil {
				stats.EventsByUser[username] = count
			}
		}
	}

	// Get events by result
	resultQuery := "SELECT result, COUNT(*) FROM audit_events"
	if whereClause != "" {
		resultQuery += " WHERE " + whereClause
	}
	resultQuery += " GROUP BY result"
	rows, err = s.pool.Query(ctx, resultQuery, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var result EventResult
			var count int
			if err := rows.Scan(&result, &count); err == nil {
				stats.EventsByResult[result] = count
			}
		}
	}

	// Set time range
	if filter.StartTime != nil {
		stats.TimeRange.Start = *filter.StartTime
	}
	if filter.EndTime != nil {
		stats.TimeRange.End = *filter.EndTime
	}

	return stats, nil
}

// buildWhereClause builds SQL WHERE clause from filter
func (s *PostgreSQLStorage) buildWhereClause(filter AuditFilter) (string, []interface{}) {
	conditions := []string{}
	args := []interface{}{}
	argNum := 1

	if filter.StartTime != nil {
		conditions = append(conditions, fmt.Sprintf("timestamp >= $%d", argNum))
		args = append(args, *filter.StartTime)
		argNum++
	}

	if filter.EndTime != nil {
		conditions = append(conditions, fmt.Sprintf("timestamp <= $%d", argNum))
		args = append(args, *filter.EndTime)
		argNum++
	}

	if len(filter.EventTypes) > 0 {
		placeholders := make([]string, len(filter.EventTypes))
		for i, et := range filter.EventTypes {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, et)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("event_type IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.Severities) > 0 {
		placeholders := make([]string, len(filter.Severities))
		for i, s := range filter.Severities {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, s)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("severity IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.UserIDs) > 0 {
		placeholders := make([]string, len(filter.UserIDs))
		for i, uid := range filter.UserIDs {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, uid)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("user_id IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.Usernames) > 0 {
		placeholders := make([]string, len(filter.Usernames))
		for i, u := range filter.Usernames {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, u)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("username IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.ResourceIDs) > 0 {
		placeholders := make([]string, len(filter.ResourceIDs))
		for i, rid := range filter.ResourceIDs {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, rid)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("resource_id IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.ResourceTypes) > 0 {
		placeholders := make([]string, len(filter.ResourceTypes))
		for i, rt := range filter.ResourceTypes {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, rt)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("resource_type IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.Results) > 0 {
		placeholders := make([]string, len(filter.Results))
		for i, r := range filter.Results {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, r)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("result IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.IPAddresses) > 0 {
		placeholders := make([]string, len(filter.IPAddresses))
		for i, ip := range filter.IPAddresses {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, ip)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("ip_address IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if len(filter.ClusterIDs) > 0 {
		placeholders := make([]string, len(filter.ClusterIDs))
		for i, cid := range filter.ClusterIDs {
			placeholders[i] = fmt.Sprintf("$%d", argNum)
			args = append(args, cid)
			argNum++
		}
		conditions = append(conditions, fmt.Sprintf("cluster_id IN (%s)", fmt.Sprintf("%s", placeholders)))
	}

	if filter.SearchQuery != "" {
		conditions = append(conditions, fmt.Sprintf("message ILIKE $%d", argNum))
		args = append(args, "%"+filter.SearchQuery+"%")
		argNum++
	}

	if len(conditions) == 0 {
		return "", nil
	}

	return strings.Join(conditions, " AND "), args
}

// Close closes the storage connection
func (s *PostgreSQLStorage) Close() error {
	s.pool.Close()
	return nil
}

// Export exports audit events to a file
func (s *PostgreSQLStorage) Export(ctx context.Context, options ExportOptions, filePath string) error {
	events, err := s.Query(ctx, AuditQueryOptions{Filter: options.Filter})
	if err != nil {
		return fmt.Errorf("failed to query events: %w", err)
	}

	// Create directory
	if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	switch options.Format {
	case ExportFormatJSON:
		return s.exportJSON(events, filePath, options.Compress)
	case ExportFormatCSV:
		return s.exportCSV(events, filePath, options.IncludeHashes)
	default:
		return fmt.Errorf("unsupported export format: %s", options.Format)
	}
}

// exportJSON exports events to JSON format
func (s *PostgreSQLStorage) exportJSON(events []*AuditEvent, filePath string, compress bool) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(events); err != nil {
		return fmt.Errorf("failed to encode events: %w", err)
	}

	return nil
}

// exportCSV exports events to CSV format
func (s *PostgreSQLStorage) exportCSV(events []*AuditEvent, filePath string, includeHashes bool) error {
	file, err := os.Create(filePath)
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	// Write header
	headers := []string{
		"ID", "Timestamp", "EventType", "Severity", "Result",
		"UserID", "Username", "ResourceID", "ResourceType",
		"IPAddress", "Message", "ClusterID", "NodeID",
	}
	if includeHashes {
		headers = append(headers, "EventHash", "PrevHash", "Signature")
	}
	if err := writer.Write(headers); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}

	// Write rows
	for _, event := range events {
		row := []string{
			event.ID,
			event.Timestamp.Format(time.RFC3339),
			string(event.EventType),
			string(event.Severity),
			string(event.Result),
			event.UserID,
			event.Username,
			event.ResourceID,
			event.ResourceType,
			event.IPAddress,
			event.Message,
			event.ClusterID,
			event.NodeID,
		}
		if includeHashes {
			row = append(row, event.EventHash, event.PrevHash, event.Signature)
		}
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("failed to write row: %w", err)
		}
	}

	return nil
}
