// Package db provides job events repository
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EventRepository handles all job event database operations
type EventRepository struct {
	client *Client
}

// NewEventRepository creates a new event repository
func NewEventRepository(client *Client) *EventRepository {
	return &EventRepository{client: client}
}

// JobEvent represents a job event in the database
type JobEvent struct {
	ID            int64                  `json:"id"`
	JobID         uuid.UUID              `json:"job_id"`
	EventType     string                 `json:"event_type"`
	EventCategory string                 `json:"event_category,omitempty"`
	Message       string                 `json:"message,omitempty"`
	Details       map[string]interface{} `json:"details,omitempty"`
	Source        string                 `json:"source,omitempty"`
	NodeName      string                 `json:"node_name,omitempty"`
	PodName       string                 `json:"pod_name,omitempty"`
	Timestamp     time.Time              `json:"timestamp"`
}

// RecordEvent records a new job event
func (r *EventRepository) RecordEvent(ctx context.Context, event *JobEvent) error {
	query := `
		INSERT INTO job_events (
			job_id, event_type, event_category, message, details,
			source, node_name, pod_name
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, timestamp
	`

	err := r.client.QueryRow(ctx, query,
		event.JobID, event.EventType, event.EventCategory, event.Message,
		event.Details, event.Source, event.NodeName, event.PodName,
	).Scan(&event.ID, &event.Timestamp)

	if err != nil {
		return fmt.Errorf("failed to record event: %w", err)
	}

	return nil
}

// RecordEventBatch records multiple events efficiently
func (r *EventRepository) RecordEventBatch(ctx context.Context, events []*JobEvent) error {
	if len(events) == 0 {
		return nil
	}

	batch := r.client.Batch()

	query := `
		INSERT INTO job_events (
			job_id, event_type, event_category, message, details,
			source, node_name, pod_name
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`

	for _, event := range events {
		batch.Queue(query,
			event.JobID, event.EventType, event.EventCategory, event.Message,
			event.Details, event.Source, event.NodeName, event.PodName,
		)
	}

	br := r.client.SendBatch(ctx, batch)
	defer br.Close()

	for i := 0; i < len(events); i++ {
		_, err := br.Exec()
		if err != nil {
			return fmt.Errorf("failed to record event %d: %w", i, err)
		}
	}

	return nil
}

// GetJobEvents retrieves all events for a job
func (r *EventRepository) GetJobEvents(ctx context.Context, jobID uuid.UUID) ([]*JobEvent, error) {
	query := `
		SELECT
			id, job_id, event_type, event_category, message, details,
			source, node_name, pod_name, timestamp
		FROM job_events
		WHERE job_id = $1
		ORDER BY timestamp ASC
	`

	rows, err := r.client.Query(ctx, query, jobID)
	if err != nil {
		return nil, fmt.Errorf("failed to get job events: %w", err)
	}
	defer rows.Close()

	events := []*JobEvent{}
	for rows.Next() {
		event := &JobEvent{}
		err := rows.Scan(
			&event.ID, &event.JobID, &event.EventType, &event.EventCategory,
			&event.Message, &event.Details, &event.Source, &event.NodeName,
			&event.PodName, &event.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetJobEventsByType retrieves events of a specific type for a job
func (r *EventRepository) GetJobEventsByType(ctx context.Context, jobID uuid.UUID, eventType string) ([]*JobEvent, error) {
	query := `
		SELECT
			id, job_id, event_type, event_category, message, details,
			source, node_name, pod_name, timestamp
		FROM job_events
		WHERE job_id = $1 AND event_type = $2
		ORDER BY timestamp ASC
	`

	rows, err := r.client.Query(ctx, query, jobID, eventType)
	if err != nil {
		return nil, fmt.Errorf("failed to get job events by type: %w", err)
	}
	defer rows.Close()

	events := []*JobEvent{}
	for rows.Next() {
		event := &JobEvent{}
		err := rows.Scan(
			&event.ID, &event.JobID, &event.EventType, &event.EventCategory,
			&event.Message, &event.Details, &event.Source, &event.NodeName,
			&event.PodName, &event.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetJobErrors retrieves error events for a job
func (r *EventRepository) GetJobErrors(ctx context.Context, jobID uuid.UUID, limit int) ([]*JobEvent, error) {
	query := `
		SELECT
			id, job_id, event_type, event_category, message, details,
			source, node_name, pod_name, timestamp
		FROM job_events
		WHERE job_id = $1 AND event_category = 'error'
		ORDER BY timestamp DESC
		LIMIT $2
	`

	rows, err := r.client.Query(ctx, query, jobID, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to get job errors: %w", err)
	}
	defer rows.Close()

	events := []*JobEvent{}
	for rows.Next() {
		event := &JobEvent{}
		err := rows.Scan(
			&event.ID, &event.JobID, &event.EventType, &event.EventCategory,
			&event.Message, &event.Details, &event.Source, &event.NodeName,
			&event.PodName, &event.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// StreamJobLogs streams log events for a job after a given timestamp
func (r *EventRepository) StreamJobLogs(ctx context.Context, jobID uuid.UUID, since time.Time) ([]*JobEvent, error) {
	query := `
		SELECT
			id, job_id, event_type, message, timestamp
		FROM job_events
		WHERE job_id = $1
		  AND event_category = 'log'
		  AND timestamp > $2
		ORDER BY timestamp ASC
	`

	rows, err := r.client.Query(ctx, query, jobID, since)
	if err != nil {
		return nil, fmt.Errorf("failed to stream job logs: %w", err)
	}
	defer rows.Close()

	events := []*JobEvent{}
	for rows.Next() {
		event := &JobEvent{}
		err := rows.Scan(
			&event.ID, &event.JobID, &event.EventType, &event.Message, &event.Timestamp,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan event: %w", err)
		}
		events = append(events, event)
	}

	return events, nil
}

// GetLatestEvent retrieves the most recent event for a job
func (r *EventRepository) GetLatestEvent(ctx context.Context, jobID uuid.UUID) (*JobEvent, error) {
	query := `
		SELECT
			id, job_id, event_type, event_category, message, details,
			source, node_name, pod_name, timestamp
		FROM job_events
		WHERE job_id = $1
		ORDER BY timestamp DESC
		LIMIT 1
	`

	event := &JobEvent{}
	err := r.client.QueryRow(ctx, query, jobID).Scan(
		&event.ID, &event.JobID, &event.EventType, &event.EventCategory,
		&event.Message, &event.Details, &event.Source, &event.NodeName,
		&event.PodName, &event.Timestamp,
	)

	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, fmt.Errorf("no events found for job: %s", jobID)
		}
		return nil, fmt.Errorf("failed to get latest event: %w", err)
	}

	return event, nil
}

// DeleteJobEvents deletes all events for a job
func (r *EventRepository) DeleteJobEvents(ctx context.Context, jobID uuid.UUID) error {
	query := `DELETE FROM job_events WHERE job_id = $1`

	_, err := r.client.Exec(ctx, query, jobID)
	if err != nil {
		return fmt.Errorf("failed to delete job events: %w", err)
	}

	return nil
}

// CountJobEvents counts events for a job
func (r *EventRepository) CountJobEvents(ctx context.Context, jobID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM job_events WHERE job_id = $1`

	var count int64
	err := r.client.QueryRow(ctx, query, jobID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count job events: %w", err)
	}

	return count, nil
}
