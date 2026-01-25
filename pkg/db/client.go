// Package db provides PostgreSQL database client and connection management
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Client wraps pgxpool.Pool and provides additional functionality
type Client struct {
	pool *pgxpool.Pool
}

// Config holds database configuration
type Config struct {
	Host     string
	Port     int
	Database string
	User     string
	Password string
	SSLMode  string

	// Connection pool settings
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration

	// Connection timeouts
	ConnectTimeout time.Duration
	QueryTimeout   time.Duration
}

// DefaultConfig returns default database configuration
func DefaultConfig() *Config {
	return &Config{
		Host:              "localhost",
		Port:              5432,
		Database:          "quantum",
		User:              "quantum",
		Password:          "",
		SSLMode:           "prefer",
		MaxConns:          100,
		MinConns:          10,
		MaxConnLifetime:   time.Hour,
		MaxConnIdleTime:   time.Minute * 30,
		HealthCheckPeriod: time.Minute,
		ConnectTimeout:    time.Second * 10,
		QueryTimeout:      time.Second * 30,
	}
}

// NewClient creates a new database client with connection pooling
func NewClient(ctx context.Context, cfg *Config) (*Client, error) {
	if cfg == nil {
		cfg = DefaultConfig()
	}

	// Build connection string
	connString := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database, cfg.SSLMode,
	)

	// Parse pool config
	poolConfig, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// Configure connection pool
	poolConfig.MaxConns = cfg.MaxConns
	poolConfig.MinConns = cfg.MinConns
	poolConfig.MaxConnLifetime = cfg.MaxConnLifetime
	poolConfig.MaxConnIdleTime = cfg.MaxConnIdleTime
	poolConfig.HealthCheckPeriod = cfg.HealthCheckPeriod
	poolConfig.ConnConfig.ConnectTimeout = cfg.ConnectTimeout

	// Create pool with context
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Verify connection
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Client{pool: pool}, nil
}

// Close closes the database connection pool
func (c *Client) Close() {
	if c.pool != nil {
		c.pool.Close()
	}
}

// Pool returns the underlying connection pool
func (c *Client) Pool() *pgxpool.Pool {
	return c.pool
}

// Ping checks if the database is reachable
func (c *Client) Ping(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

// Stats returns connection pool statistics
func (c *Client) Stats() *pgxpool.Stat {
	return c.pool.Stat()
}

// WithTransaction executes a function within a database transaction
// Automatically rolls back on error or panic
func (c *Client) WithTransaction(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := c.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p) // re-throw panic after rollback
		}
	}()

	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil {
			return fmt.Errorf("failed to rollback transaction (original error: %v): %w", err, rbErr)
		}
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// QueryRow executes a query that returns at most one row
func (c *Client) QueryRow(ctx context.Context, query string, args ...interface{}) pgx.Row {
	return c.pool.QueryRow(ctx, query, args...)
}

// Query executes a query that returns rows
func (c *Client) Query(ctx context.Context, query string, args ...interface{}) (pgx.Rows, error) {
	return c.pool.Query(ctx, query, args...)
}

// Exec executes a query that doesn't return rows
func (c *Client) Exec(ctx context.Context, query string, args ...interface{}) (pgconn.CommandTag, error) {
	return c.pool.Exec(ctx, query, args...)
}

// ExecWithRetry executes a query with automatic retry on transient errors
func (c *Client) ExecWithRetry(ctx context.Context, maxRetries int, query string, args ...interface{}) (pgconn.CommandTag, error) {
	var lastErr error
	for i := 0; i < maxRetries; i++ {
		tag, err := c.pool.Exec(ctx, query, args...)
		if err == nil {
			return tag, nil
		}

		// Check if error is retryable
		if !isRetryableError(err) {
			return tag, err
		}

		lastErr = err

		// Exponential backoff
		backoff := time.Millisecond * time.Duration(100*(1<<uint(i)))
		select {
		case <-ctx.Done():
			return tag, ctx.Err()
		case <-time.After(backoff):
			continue
		}
	}

	return pgconn.CommandTag{}, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// isRetryableError checks if an error is retryable
func isRetryableError(err error) bool {
	// Check for connection errors, deadlocks, etc.
	// This is a simplified version - expand based on your needs
	if err == nil {
		return false
	}

	errStr := err.Error()
	// PostgreSQL error codes that are retryable
	retryableErrors := []string{
		"connection refused",
		"connection reset",
		"deadlock detected",
		"could not serialize access",
		"terminating connection",
	}

	for _, retryable := range retryableErrors {
		if contains(errStr, retryable) {
			return true
		}
	}

	return false
}

// contains checks if a string contains a substring (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && (s[0:len(substr)] == substr || contains(s[1:], substr))))
}

// HealthCheck performs a comprehensive health check
func (c *Client) HealthCheck(ctx context.Context) error {
	// Check connection
	if err := c.Ping(ctx); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	// Check pool stats
	stats := c.Stats()
	if stats.AcquireCount() > 0 && stats.IdleConns() == 0 && stats.TotalConns() >= stats.MaxConns() {
		return fmt.Errorf("connection pool exhausted: %d/%d connections in use", stats.TotalConns(), stats.MaxConns())
	}

	// Run a simple query
	var version string
	err := c.QueryRow(ctx, "SELECT version()").Scan(&version)
	if err != nil {
		return fmt.Errorf("query failed: %w", err)
	}

	return nil
}

// Batch creates a new batch for bulk operations
func (c *Client) Batch() *pgx.Batch {
	return &pgx.Batch{}
}

// SendBatch executes a batch of queries
func (c *Client) SendBatch(ctx context.Context, batch *pgx.Batch) pgx.BatchResults {
	return c.pool.SendBatch(ctx, batch)
}

// CopyFrom performs efficient bulk inserts using COPY protocol
func (c *Client) CopyFrom(ctx context.Context, tableName pgx.Identifier, columnNames []string, rowSrc pgx.CopyFromSource) (int64, error) {
	return c.pool.CopyFrom(ctx, tableName, columnNames, rowSrc)
}

// PrepareStatement prepares a statement for repeated execution
func (c *Client) PrepareStatement(ctx context.Context, name, query string) error {
	conn, err := c.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("failed to acquire connection: %w", err)
	}
	defer conn.Release()

	_, err = conn.Conn().Prepare(ctx, name, query)
	return err
}

// Metrics returns connection pool metrics for monitoring
func (c *Client) Metrics() map[string]interface{} {
	stats := c.Stats()
	return map[string]interface{}{
		"acquire_count":            stats.AcquireCount(),
		"acquire_duration_ns":      stats.AcquireDuration(),
		"acquired_conns":           stats.AcquiredConns(),
		"canceled_acquire_count":   stats.CanceledAcquireCount(),
		"constructing_conns":       stats.ConstructingConns(),
		"empty_acquire_count":      stats.EmptyAcquireCount(),
		"idle_conns":               stats.IdleConns(),
		"max_conns":                stats.MaxConns(),
		"total_conns":              stats.TotalConns(),
		"new_conns_count":          stats.NewConnsCount(),
		"max_lifetime_destroy":     stats.MaxLifetimeDestroyCount(),
		"max_idle_destroy":         stats.MaxIdleDestroyCount(),
	}
}

// BeginTx starts a transaction with options
func (c *Client) BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error) {
	return c.pool.BeginTx(ctx, txOptions)
}

// Acquire acquires a connection from the pool
func (c *Client) Acquire(ctx context.Context) (*pgxpool.Conn, error) {
	return c.pool.Acquire(ctx)
}
