//go:build ignore

// Package db provides metrics repository for time-series data
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MetricsRepository handles all job metrics database operations
type MetricsRepository struct {
	client *Client
}

// NewMetricsRepository creates a new metrics repository
func NewMetricsRepository(client *Client) *MetricsRepository {
	return &MetricsRepository{client: client}
}

// JobMetric represents a time-series metric for a job
type JobMetric struct {
	Time        time.Time              `json:"time"`
	JobID       uuid.UUID              `json:"job_id"`
	MetricName  string                 `json:"metric_name"`
	MetricValue float64                `json:"metric_value"`
	Labels      map[string]interface{} `json:"labels,omitempty"`
	Unit        string                 `json:"unit,omitempty"`
}

// MetricAggregate represents aggregated metric data
type MetricAggregate struct {
	Bucket      time.Time `json:"bucket"`
	JobID       uuid.UUID `json:"job_id"`
	MetricName  string    `json:"metric_name"`
	AvgValue    float64   `json:"avg_value"`
	MaxValue    float64   `json:"max_value"`
	MinValue    float64   `json:"min_value"`
	SampleCount int64     `json:"sample_count"`
}

// RecordJobMetric records a single metric data point
func (r *MetricsRepository) RecordJobMetric(ctx context.Context, metric *JobMetric) error {
	query := `
		INSERT INTO job_metrics (time, job_id, metric_name, metric_value, labels, unit)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.client.Exec(ctx, query,
		metric.Time, metric.JobID, metric.MetricName, metric.MetricValue,
		metric.Labels, metric.Unit,
	)

	if err != nil {
		return fmt.Errorf("failed to record job metric: %w", err)
	}

	return nil
}

// RecordJobMetrics records multiple metrics efficiently using batch insert
func (r *MetricsRepository) RecordJobMetrics(ctx context.Context, metrics []*JobMetric) error {
	if len(metrics) == 0 {
		return nil
	}

	batch := r.client.Batch()

	query := `
		INSERT INTO job_metrics (time, job_id, metric_name, metric_value, labels, unit)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	for _, metric := range metrics {
		batch.Queue(query,
			metric.Time, metric.JobID, metric.MetricName, metric.MetricValue,
			metric.Labels, metric.Unit,
		)
	}

	br := r.client.SendBatch(ctx, batch)
	defer br.Close()

	for i := 0; i < len(metrics); i++ {
		_, err := br.Exec()
		if err != nil {
			return fmt.Errorf("failed to record metric %d: %w", i, err)
		}
	}

	return nil
}

// RecordJobMetricsCopy uses COPY protocol for bulk inserts (faster for 1000+ rows)
func (r *MetricsRepository) RecordJobMetricsCopy(ctx context.Context, metrics []*JobMetric) error {
	if len(metrics) == 0 {
		return nil
	}

	// Prepare data for COPY
	rows := make([][]interface{}, len(metrics))
	for i, m := range metrics {
		rows[i] = []interface{}{m.Time, m.JobID, m.MetricName, m.MetricValue, m.Labels, m.Unit}
	}

	// Use CopyFrom for bulk insert
	copyCount, err := r.client.CopyFrom(
		ctx,
		pgx.Identifier{"job_metrics"},
		[]string{"time", "job_id", "metric_name", "metric_value", "labels", "unit"},
		pgx.CopyFromRows(rows),
	)

	if err != nil {
		return fmt.Errorf("failed to bulk insert metrics: %w", err)
	}

	if copyCount != int64(len(metrics)) {
		return fmt.Errorf("expected to insert %d metrics, but inserted %d", len(metrics), copyCount)
	}

	return nil
}

// GetJobMetrics retrieves metrics for a job within a time range
func (r *MetricsRepository) GetJobMetrics(ctx context.Context, jobID uuid.UUID, startTime, endTime time.Time) ([]*JobMetric, error) {
	query := `
		SELECT time, job_id, metric_name, metric_value, labels, unit
		FROM job_metrics
		WHERE job_id = $1
		  AND time >= $2
		  AND time <= $3
		ORDER BY time ASC
	`

	rows, err := r.client.Query(ctx, query, jobID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get job metrics: %w", err)
	}
	defer rows.Close()

	metrics := []*JobMetric{}
	for rows.Next() {
		metric := &JobMetric{}
		err := rows.Scan(
			&metric.Time, &metric.JobID, &metric.MetricName,
			&metric.MetricValue, &metric.Labels, &metric.Unit,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric: %w", err)
		}
		metrics = append(metrics, metric)
	}

	return metrics, nil
}

// GetJobMetricsByName retrieves specific metrics for a job
func (r *MetricsRepository) GetJobMetricsByName(ctx context.Context, jobID uuid.UUID, metricNames []string, startTime, endTime time.Time) ([]*JobMetric, error) {
	query := `
		SELECT time, job_id, metric_name, metric_value, labels, unit
		FROM job_metrics
		WHERE job_id = $1
		  AND metric_name = ANY($2)
		  AND time >= $3
		  AND time <= $4
		ORDER BY time ASC
	`

	rows, err := r.client.Query(ctx, query, jobID, metricNames, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to get job metrics by name: %w", err)
	}
	defer rows.Close()

	metrics := []*JobMetric{}
	for rows.Next() {
		metric := &JobMetric{}
		err := rows.Scan(
			&metric.Time, &metric.JobID, &metric.MetricName,
			&metric.MetricValue, &metric.Labels, &metric.Unit,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric: %w", err)
		}
		metrics = append(metrics, metric)
	}

	return metrics, nil
}

// GetLatestJobMetrics retrieves the most recent value for each metric of a job
func (r *MetricsRepository) GetLatestJobMetrics(ctx context.Context, jobID uuid.UUID, metricNames []string) ([]*JobMetric, error) {
	query := `
		SELECT DISTINCT ON (metric_name)
			time, job_id, metric_name, metric_value, labels, unit
		FROM job_metrics
		WHERE job_id = $1
		  AND ($2::TEXT[] IS NULL OR metric_name = ANY($2))
		ORDER BY metric_name, time DESC
	`

	rows, err := r.client.Query(ctx, query, jobID, metricNames)
	if err != nil {
		return nil, fmt.Errorf("failed to get latest job metrics: %w", err)
	}
	defer rows.Close()

	metrics := []*JobMetric{}
	for rows.Next() {
		metric := &JobMetric{}
		err := rows.Scan(
			&metric.Time, &metric.JobID, &metric.MetricName,
			&metric.MetricValue, &metric.Labels, &metric.Unit,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric: %w", err)
		}
		metrics = append(metrics, metric)
	}

	return metrics, nil
}

// AggregateMetrics retrieves aggregated metrics (using continuous aggregate)
func (r *MetricsRepository) AggregateMetrics(ctx context.Context, jobID uuid.UUID, startTime, endTime time.Time, interval string) ([]*MetricAggregate, error) {
	// Use hourly or daily continuous aggregate based on interval
	view := "job_metrics_hourly"
	if interval == "1 day" {
		view = "job_metrics_daily"
	}

	query := fmt.Sprintf(`
		SELECT bucket, job_id, metric_name, avg_value, max_value, min_value, sample_count
		FROM %s
		WHERE job_id = $1
		  AND bucket >= $2
		  AND bucket <= $3
		ORDER BY bucket ASC, metric_name
	`, view)

	rows, err := r.client.Query(ctx, query, jobID, startTime, endTime)
	if err != nil {
		return nil, fmt.Errorf("failed to aggregate metrics: %w", err)
	}
	defer rows.Close()

	aggregates := []*MetricAggregate{}
	for rows.Next() {
		agg := &MetricAggregate{}
		err := rows.Scan(
			&agg.Bucket, &agg.JobID, &agg.MetricName,
			&agg.AvgValue, &agg.MaxValue, &agg.MinValue, &agg.SampleCount,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan aggregate: %w", err)
		}
		aggregates = append(aggregates, agg)
	}

	return aggregates, nil
}

// GetMetricStatistics calculates statistics for a metric over a time range
func (r *MetricsRepository) GetMetricStatistics(ctx context.Context, jobID uuid.UUID, metricName string, startTime, endTime time.Time) (map[string]interface{}, error) {
	query := `
		SELECT
			AVG(metric_value) AS avg_value,
			MAX(metric_value) AS max_value,
			MIN(metric_value) AS min_value,
			PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY metric_value) AS median,
			PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY metric_value) AS p95,
			PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY metric_value) AS p99,
			COUNT(*) AS sample_count
		FROM job_metrics
		WHERE job_id = $1
		  AND metric_name = $2
		  AND time >= $3
		  AND time <= $4
	`

	var stats struct {
		Avg         float64
		Max         float64
		Min         float64
		Median      float64
		P95         float64
		P99         float64
		SampleCount int64
	}

	err := r.client.QueryRow(ctx, query, jobID, metricName, startTime, endTime).Scan(
		&stats.Avg, &stats.Max, &stats.Min, &stats.Median,
		&stats.P95, &stats.P99, &stats.SampleCount,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get metric statistics: %w", err)
	}

	return map[string]interface{}{
		"avg":          stats.Avg,
		"max":          stats.Max,
		"min":          stats.Min,
		"median":       stats.Median,
		"p95":          stats.P95,
		"p99":          stats.P99,
		"sample_count": stats.SampleCount,
	}, nil
}

// CompareJobMetrics compares a metric across multiple jobs
func (r *MetricsRepository) CompareJobMetrics(ctx context.Context, jobIDs []uuid.UUID, metricName string, startTime time.Time) (map[uuid.UUID][]*JobMetric, error) {
	query := `
		SELECT time, job_id, metric_name, metric_value, labels
		FROM job_metrics
		WHERE job_id = ANY($1)
		  AND metric_name = $2
		  AND time >= $3
		ORDER BY time ASC, job_id
	`

	rows, err := r.client.Query(ctx, query, jobIDs, metricName, startTime)
	if err != nil {
		return nil, fmt.Errorf("failed to compare job metrics: %w", err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]*JobMetric)
	for rows.Next() {
		metric := &JobMetric{}
		err := rows.Scan(
			&metric.Time, &metric.JobID, &metric.MetricName,
			&metric.MetricValue, &metric.Labels,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan metric: %w", err)
		}

		result[metric.JobID] = append(result[metric.JobID], metric)
	}

	return result, nil
}

// DeleteJobMetrics deletes all metrics for a job
func (r *MetricsRepository) DeleteJobMetrics(ctx context.Context, jobID uuid.UUID) error {
	query := `DELETE FROM job_metrics WHERE job_id = $1`

	_, err := r.client.Exec(ctx, query, jobID)
	if err != nil {
		return fmt.Errorf("failed to delete job metrics: %w", err)
	}

	return nil
}

// GetMetricNames retrieves all unique metric names for a job
func (r *MetricsRepository) GetMetricNames(ctx context.Context, jobID uuid.UUID) ([]string, error) {
	query := `
		SELECT DISTINCT metric_name
		FROM job_metrics
		WHERE job_id = $1
		ORDER BY metric_name
	`

	rows, err := r.client.Query(ctx, query, jobID)
	if err != nil {
		return nil, fmt.Errorf("failed to get metric names: %w", err)
	}
	defer rows.Close()

	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("failed to scan metric name: %w", err)
		}
		names = append(names, name)
	}

	return names, nil
}
