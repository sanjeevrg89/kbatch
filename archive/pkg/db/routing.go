//go:build ignore

// Package db provides database operations for cloud routing
package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// CloudRoutingHistory represents a routing decision record
type CloudRoutingHistory struct {
	ID         int64     `json:"id"`
	JobID      uuid.UUID `json:"job_id"`

	// Routing decision
	SelectedCloud string  `json:"selected_cloud"`
	RoutingReason string  `json:"routing_reason"`
	RoutingScore  float64 `json:"routing_score"`

	// Factors
	WorkloadSizeScore  float64 `json:"workload_size_score,omitempty"`
	CostScore          float64 `json:"cost_score,omitempty"`
	PerformanceScore   float64 `json:"performance_score,omitempty"`
	ComplianceScore    float64 `json:"compliance_score,omitempty"`

	// Alternatives
	Alternatives interface{} `json:"alternatives,omitempty"` // JSONB

	// Metadata
	RoutingAlgorithmVersion string `json:"routing_algorithm_version"`
	RoutingTimeMs           int    `json:"routing_time_ms,omitempty"`

	// Outcomes
	ActualCostUSD         sql.NullFloat64 `json:"actual_cost_usd,omitempty"`
	ActualDurationSeconds sql.NullInt32   `json:"actual_duration_seconds,omitempty"`
	RoutingAccuracyScore  sql.NullFloat64 `json:"routing_accuracy_score,omitempty"`

	CreatedAt time.Time `json:"created_at"`
}

// RoutingRepository handles cloud routing database operations
type RoutingRepository struct {
	client *Client
}

// NewRoutingRepository creates a new routing repository
func NewRoutingRepository(client *Client) *RoutingRepository {
	return &RoutingRepository{client: client}
}

// RecordRoutingDecision records a cloud routing decision
func (r *RoutingRepository) RecordRoutingDecision(ctx context.Context, record *CloudRoutingHistory) error {
	query := `
		INSERT INTO cloud_routing_history (
			job_id, selected_cloud, routing_reason, routing_score,
			workload_size_score, cost_score, performance_score, compliance_score,
			alternatives, routing_algorithm_version, routing_time_ms
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
		)
		RETURNING id, created_at
	`

	// Encode alternatives to JSON for JSONB column (pgx can't marshal interface{} directly)
	var alternativesJSON []byte
	var err error
	if record.Alternatives != nil {
		alternativesJSON, err = json.Marshal(record.Alternatives)
		if err != nil {
			return fmt.Errorf("failed to marshal alternatives to JSON: %w", err)
		}
	}

	err = r.client.QueryRow(ctx, query,
		record.JobID, record.SelectedCloud, record.RoutingReason, record.RoutingScore,
		record.WorkloadSizeScore, record.CostScore, record.PerformanceScore, record.ComplianceScore,
		alternativesJSON, record.RoutingAlgorithmVersion, record.RoutingTimeMs,
	).Scan(&record.ID, &record.CreatedAt)

	if err != nil {
		return fmt.Errorf("failed to record routing decision: %w", err)
	}

	return nil
}

// UpdateRoutingOutcome updates the outcome of a routing decision after job completion
func (r *RoutingRepository) UpdateRoutingOutcome(ctx context.Context, jobID uuid.UUID, actualCost float64, actualDuration int, accuracyScore float64) error {
	query := `
		UPDATE cloud_routing_history
		SET
			actual_cost_usd = $2,
			actual_duration_seconds = $3,
			routing_accuracy_score = $4
		WHERE job_id = $1
	`

	tag, err := r.client.Exec(ctx, query, jobID, actualCost, actualDuration, accuracyScore)
	if err != nil {
		return fmt.Errorf("failed to update routing outcome: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return fmt.Errorf("routing history not found for job: %s", jobID)
	}

	return nil
}

// GetRoutingHistory retrieves routing history for a job
func (r *RoutingRepository) GetRoutingHistory(ctx context.Context, jobID uuid.UUID) (*CloudRoutingHistory, error) {
	query := `
		SELECT
			id, job_id, selected_cloud, routing_reason, routing_score,
			workload_size_score, cost_score, performance_score, compliance_score,
			alternatives, routing_algorithm_version, routing_time_ms,
			actual_cost_usd, actual_duration_seconds, routing_accuracy_score,
			created_at
		FROM cloud_routing_history
		WHERE job_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`

	record := &CloudRoutingHistory{}
	var alternativesJSON []byte
	err := r.client.QueryRow(ctx, query, jobID).Scan(
		&record.ID, &record.JobID, &record.SelectedCloud, &record.RoutingReason, &record.RoutingScore,
		&record.WorkloadSizeScore, &record.CostScore, &record.PerformanceScore, &record.ComplianceScore,
		&alternativesJSON, &record.RoutingAlgorithmVersion, &record.RoutingTimeMs,
		&record.ActualCostUSD, &record.ActualDurationSeconds, &record.RoutingAccuracyScore,
		&record.CreatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to get routing history: %w", err)
	}

	// Unmarshal alternatives from JSONB
	if len(alternativesJSON) > 0 {
		if err := json.Unmarshal(alternativesJSON, &record.Alternatives); err != nil {
			return nil, fmt.Errorf("failed to unmarshal alternatives: %w", err)
		}
	}

	return record, nil
}

// GetRoutingAnalytics retrieves routing analytics by cloud
func (r *RoutingRepository) GetRoutingAnalytics(ctx context.Context) ([]map[string]interface{}, error) {
	query := `
		SELECT
			selected_cloud,
			total_jobs,
			avg_routing_score,
			avg_cost_score,
			avg_performance_score,
			avg_actual_cost,
			avg_duration,
			avg_accuracy,
			accuracy_rate_percent
		FROM cloud_routing_analytics
	`

	rows, err := r.client.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get routing analytics: %w", err)
	}
	defer rows.Close()

	analytics := []map[string]interface{}{}
	for rows.Next() {
		var (
			cloud              string
			totalJobs          int64
			avgRoutingScore    sql.NullFloat64
			avgCostScore       sql.NullFloat64
			avgPerfScore       sql.NullFloat64
			avgActualCost      sql.NullFloat64
			avgDuration        sql.NullFloat64
			avgAccuracy        sql.NullFloat64
			accuracyRatePercent sql.NullFloat64
		)

		err := rows.Scan(
			&cloud, &totalJobs, &avgRoutingScore, &avgCostScore, &avgPerfScore,
			&avgActualCost, &avgDuration, &avgAccuracy, &accuracyRatePercent,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan analytics row: %w", err)
		}

		analytics = append(analytics, map[string]interface{}{
			"cloud":                  cloud,
			"total_jobs":             totalJobs,
			"avg_routing_score":      avgRoutingScore.Float64,
			"avg_cost_score":         avgCostScore.Float64,
			"avg_performance_score":  avgPerfScore.Float64,
			"avg_actual_cost":        avgActualCost.Float64,
			"avg_duration":           avgDuration.Float64,
			"avg_accuracy":           avgAccuracy.Float64,
			"accuracy_rate_percent":  accuracyRatePercent.Float64,
		})
	}

	return analytics, nil
}
