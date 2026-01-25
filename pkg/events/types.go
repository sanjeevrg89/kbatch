// Package events provides event-driven architecture primitives for Quantum.
//
// This implements a publish/subscribe event system using NATS JetStream for
// reliable, persistent messaging across the distributed system. Events are
// the primary mechanism for state changes and inter-component communication.
package events

import (
	"context"
	"encoding/json"
	"time"
)

// EventType defines the type of event
type EventType string

// Event types for the Quantum system
const (
	// Job lifecycle events
	EventJobSubmitted   EventType = "job.submitted"
	EventJobQueued      EventType = "job.queued"
	EventJobScheduled   EventType = "job.scheduled"
	EventJobStarted     EventType = "job.started"
	EventJobRunning     EventType = "job.running"
	EventJobCompleted   EventType = "job.completed"
	EventJobFailed      EventType = "job.failed"
	EventJobCancelled   EventType = "job.cancelled"
	EventJobPreempted   EventType = "job.preempted"
	EventJobCheckpoint  EventType = "job.checkpoint"
	EventJobRestarted   EventType = "job.restarted"

	// Cluster events
	EventClusterRegistered   EventType = "cluster.registered"
	EventClusterDeregistered EventType = "cluster.deregistered"
	EventClusterHealthy      EventType = "cluster.healthy"
	EventClusterUnhealthy    EventType = "cluster.unhealthy"
	EventClusterCapacity     EventType = "cluster.capacity"

	// Resource events
	EventNodeAdded      EventType = "node.added"
	EventNodeRemoved    EventType = "node.removed"
	EventNodeDrained    EventType = "node.drained"
	EventGPUAvailable   EventType = "gpu.available"
	EventGPUUnavailable EventType = "gpu.unavailable"

	// Scheduling events
	EventSchedulingDecision EventType = "scheduling.decision"
	EventBackendSelected    EventType = "scheduling.backend_selected"
	EventQueueUpdated       EventType = "scheduling.queue_updated"

	// Cost events
	EventCostUpdate      EventType = "cost.update"
	EventBudgetAlert     EventType = "cost.budget_alert"
	EventBudgetExceeded  EventType = "cost.budget_exceeded"
	EventSpotInterruption EventType = "cost.spot_interruption"

	// System events
	EventSystemStartup  EventType = "system.startup"
	EventSystemShutdown EventType = "system.shutdown"
	EventConfigReload   EventType = "system.config_reload"
	EventMetricExport   EventType = "system.metric_export"
)

// Event represents a system event with full metadata
type Event struct {
	// ID is the unique identifier for this event
	ID string `json:"id"`

	// Type is the event type
	Type EventType `json:"type"`

	// Source identifies where the event originated
	Source string `json:"source"`

	// Timestamp is when the event occurred
	Timestamp time.Time `json:"timestamp"`

	// Subject is the primary entity the event relates to (e.g., job ID)
	Subject string `json:"subject"`

	// Data contains the event-specific payload
	Data json.RawMessage `json:"data"`

	// Metadata contains additional key-value pairs
	Metadata map[string]string `json:"metadata,omitempty"`

	// TraceID for distributed tracing correlation
	TraceID string `json:"trace_id,omitempty"`

	// SpanID for distributed tracing correlation
	SpanID string `json:"span_id,omitempty"`

	// Version of the event schema
	Version string `json:"version"`
}

// NewEvent creates a new event with the given type and data
func NewEvent(eventType EventType, source, subject string, data interface{}) (*Event, error) {
	dataBytes, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	return &Event{
		ID:        generateEventID(),
		Type:      eventType,
		Source:    source,
		Timestamp: time.Now().UTC(),
		Subject:   subject,
		Data:      dataBytes,
		Metadata:  make(map[string]string),
		Version:   "1.0",
	}, nil
}

// ParseData unmarshals the event data into the provided struct
func (e *Event) ParseData(v interface{}) error {
	return json.Unmarshal(e.Data, v)
}

// WithMetadata adds metadata to the event
func (e *Event) WithMetadata(key, value string) *Event {
	if e.Metadata == nil {
		e.Metadata = make(map[string]string)
	}
	e.Metadata[key] = value
	return e
}

// WithTrace adds tracing context to the event
func (e *Event) WithTrace(traceID, spanID string) *Event {
	e.TraceID = traceID
	e.SpanID = spanID
	return e
}

// EventHandler is a function that handles events
type EventHandler func(ctx context.Context, event *Event) error

// EventFilter defines criteria for filtering events
type EventFilter struct {
	// Types filters events by type (empty means all types)
	Types []EventType

	// Sources filters events by source
	Sources []string

	// Subjects filters events by subject pattern (supports wildcards)
	Subjects []string

	// After filters events after this timestamp
	After time.Time

	// Before filters events before this timestamp
	Before time.Time
}

// Matches returns true if the event matches the filter
func (f *EventFilter) Matches(event *Event) bool {
	// Check type filter
	if len(f.Types) > 0 {
		found := false
		for _, t := range f.Types {
			if t == event.Type {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Check source filter
	if len(f.Sources) > 0 {
		found := false
		for _, s := range f.Sources {
			if s == event.Source {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	// Check timestamp filters
	if !f.After.IsZero() && event.Timestamp.Before(f.After) {
		return false
	}
	if !f.Before.IsZero() && event.Timestamp.After(f.Before) {
		return false
	}

	return true
}

// SubscriptionOptions configures event subscription behavior
type SubscriptionOptions struct {
	// DeliverPolicy determines where to start delivering messages
	DeliverPolicy DeliverPolicy

	// StartSequence for ReplayFrom policy
	StartSequence uint64

	// StartTime for ReplayFromTime policy
	StartTime time.Time

	// MaxDeliver is the maximum number of delivery attempts
	MaxDeliver int

	// AckWait is the time to wait for acknowledgment
	AckWait time.Duration

	// Filter to apply to events
	Filter *EventFilter

	// DurableName for durable subscriptions (survives restarts)
	DurableName string

	// QueueGroup for load-balanced consumption
	QueueGroup string

	// MaxPending limits unacknowledged messages
	MaxPending int

	// MaxAckPending limits unacknowledged messages
	MaxAckPending int
}

// DeliverPolicy determines where to start delivering messages
type DeliverPolicy int

const (
	// DeliverAll delivers all messages in the stream
	DeliverAll DeliverPolicy = iota

	// DeliverLast delivers the last message only
	DeliverLast

	// DeliverNew delivers only new messages from now
	DeliverNew

	// DeliverByStartSequence delivers from a specific sequence
	DeliverByStartSequence

	// DeliverByStartTime delivers from a specific time
	DeliverByStartTime

	// DeliverLastPerSubject delivers the last message per subject
	DeliverLastPerSubject
)

// DefaultSubscriptionOptions returns sensible defaults for subscriptions
func DefaultSubscriptionOptions() *SubscriptionOptions {
	return &SubscriptionOptions{
		DeliverPolicy: DeliverNew,
		MaxDeliver:    3,
		AckWait:       30 * time.Second,
		MaxPending:    1000,
		MaxAckPending: 100,
	}
}

// Subscription represents an active event subscription
type Subscription interface {
	// Unsubscribe stops the subscription
	Unsubscribe() error

	// Drain drains pending messages before unsubscribing
	Drain() error

	// Pending returns the number of pending messages
	Pending() (int, error)

	// Delivered returns the number of delivered messages
	Delivered() uint64
}

// PublishOptions configures event publishing behavior
type PublishOptions struct {
	// ExpectedLastMsgID for optimistic concurrency control
	ExpectedLastMsgID string

	// ExpectedLastSequence for ordering guarantees
	ExpectedLastSequence uint64

	// TTL for message expiration
	TTL time.Duration

	// MsgID for deduplication
	MsgID string
}

// DefaultPublishOptions returns sensible defaults for publishing
func DefaultPublishOptions() *PublishOptions {
	return &PublishOptions{}
}

// PublishResult contains information about a published event
type PublishResult struct {
	// Sequence is the stream sequence number
	Sequence uint64

	// Duplicate indicates if this was a duplicate publish
	Duplicate bool

	// Domain is the JetStream domain
	Domain string

	// Stream is the stream name
	Stream string
}
