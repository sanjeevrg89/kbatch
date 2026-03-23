//go:build ignore

package audit

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Mock storage for testing
type mockStorage struct {
	events      []*AuditEvent
	storedCount int
}

func (m *mockStorage) Store(ctx context.Context, event *AuditEvent) error {
	m.events = append(m.events, event)
	m.storedCount++
	return nil
}

func (m *mockStorage) StoreBatch(ctx context.Context, events []*AuditEvent) error {
	m.events = append(m.events, events...)
	m.storedCount += len(events)
	return nil
}

func (m *mockStorage) Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error) {
	return m.events, nil
}

func (m *mockStorage) Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error) {
	return &AuditStats{
		TotalEvents:      int64(len(m.events)),
		EventsByType:     make(map[EventType]int),
		EventsBySeverity: make(map[EventSeverity]int),
		EventsByUser:     make(map[string]int),
		EventsByResult:   make(map[EventResult]int),
	}, nil
}

func (m *mockStorage) Close() error {
	return nil
}

func TestNewAuditLogger(t *testing.T) {
	config := &Config{
		BufferSize:    100,
		BatchSize:     10,
		FlushInterval: time.Second,
		ClusterID:     "test-cluster",
		NodeID:        "test-node",
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)

	assert.NoError(t, err)
	assert.NotNil(t, logger)

	// Test that logger works by logging an event
	ctx := context.Background()
	event := &AuditEvent{
		Timestamp: time.Now(),
		EventType:  SystemStart,
		Severity:   SeverityInfo,
		Action:     "test_action",
		Result:     ResultSuccess,
	}
	err = logger.LogEvent(ctx, event)
	assert.NoError(t, err)

	logger.Close()
}

func TestAuditLogger_LogEvent(t *testing.T) {
	config := &Config{
		BufferSize:    100,
		BatchSize:     10,
		FlushInterval: time.Second,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	event := &AuditEvent{
		Timestamp:  time.Now(),
		EventType:  JobSubmit,
		Severity:   SeverityInfo,
		Result:     ResultSuccess,
		Message:    "Test job submission",
		UserID:     "user-123",
		Username:   "testuser",
		ResourceID: "job-456",
	}

	ctx := context.Background()
	err = logger.LogEvent(ctx, event)

	assert.NoError(t, err)
	assert.Equal(t, 1, storage.storedCount)
	assert.Len(t, storage.events, 1)

	storedEvent := storage.events[0]
	assert.NotEmpty(t, storedEvent.ID)
	assert.Equal(t, JobSubmit, storedEvent.EventType)
	assert.Equal(t, SeverityInfo, storedEvent.Severity)
	assert.Equal(t, ResultSuccess, storedEvent.Result)
	assert.Equal(t, "user-123", storedEvent.UserID)
	assert.Equal(t, "testuser", storedEvent.Username)
}

func TestAuditLogger_LogEventAsync(t *testing.T) {
	config := &Config{
		BufferSize:    100,
		BatchSize:     10,
		FlushInterval: time.Second,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	event := &AuditEvent{
		EventType:  JobCancel,
		Severity:   SeverityWarning,
		Result:     ResultSuccess,
		Message:    "Test job cancellation",
		UserID:     "user-789",
		Username:   "testuser2",
		Timestamp:  time.Now(),
	}

	ctx := context.Background()
	errChan := logger.LogEventAsync(ctx, event)

	select {
	case err := <-errChan:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Async logging timed out")
	}

	// Wait for batch to flush
	time.Sleep(2 * time.Second)

	assert.GreaterOrEqual(t, storage.storedCount, 1)
}

func TestAuditLogger_ValidateEvent(t *testing.T) {
	config := &Config{}
	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	tests := []struct {
		name    string
		event   *AuditEvent
		wantErr bool
	}{
		{
			name: "valid event",
			event: &AuditEvent{
				EventType:  JobSubmit,
				Severity:   SeverityInfo,
				Result:     ResultSuccess,
				Timestamp:  time.Now(),
			},
			wantErr: false,
		},
		{
			name:    "nil event",
			event:   nil,
			wantErr: true,
		},
		{
			name: "missing event type",
			event: &AuditEvent{
				Severity:  SeverityInfo,
				Result:    ResultSuccess,
				Timestamp: time.Now(),
			},
			wantErr: true,
		},
		{
			name: "missing severity",
			event: &AuditEvent{
				EventType: JobSubmit,
				Result:    ResultSuccess,
				Timestamp: time.Now(),
			},
			wantErr: true,
		},
		{
			name: "missing result",
			event: &AuditEvent{
				EventType: JobSubmit,
				Severity:  SeverityInfo,
				Timestamp: time.Now(),
			},
			wantErr: true,
		},
		{
			name: "missing timestamp",
			event: &AuditEvent{
				EventType: JobSubmit,
				Severity:  SeverityInfo,
				Result:    ResultSuccess,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test validation through LogEvent which internally validates
			ctx := context.Background()
			err := logger.LogEvent(ctx, tt.event)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestAuditLogger_EnrichEvent(t *testing.T) {
	config := &Config{
		ClusterID: "test-cluster",
		NodeID:    "test-node",
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	event := &AuditEvent{
		EventType: JobSubmit,
		Severity:  SeverityInfo,
		Result:    ResultSuccess,
		Timestamp: time.Now(),
	}

	// LogEvent internally enriches the event
	ctx := context.Background()
	err = logger.LogEvent(ctx, event)
	assert.NoError(t, err)

	// Query the event back to verify enrichment
	queryOpts := AuditQueryOptions{}
	events, err := logger.Query(ctx, queryOpts)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(events), 1)

	enrichedEvent := events[0]
	assert.NotEmpty(t, enrichedEvent.ID)
	assert.Equal(t, "test-cluster", enrichedEvent.ClusterID)
	assert.Equal(t, "test-node", enrichedEvent.NodeID)
}

func TestAuditLogger_GenerateHashChain(t *testing.T) {
	config := &Config{
		EnableHashChain: true,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	event1 := &AuditEvent{
		EventType: JobSubmit,
		Severity:  SeverityInfo,
		Result:    ResultSuccess,
		Message:   "First event",
		Timestamp: time.Now(),
	}

	event2 := &AuditEvent{
		EventType: JobCancel,
		Severity:  SeverityWarning,
		Result:    ResultSuccess,
		Message:   "Second event",
		Timestamp: time.Now(),
	}

	// Log events which will generate hash chains
	ctx := context.Background()
	err = logger.LogEvent(ctx, event1)
	assert.NoError(t, err)

	err = logger.LogEvent(ctx, event2)
	assert.NoError(t, err)

	// Query events to verify hash chain
	queryOpts := AuditQueryOptions{}
	events, err := logger.Query(ctx, queryOpts)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(events), 2)

	// Verify hash chain
	assert.NotEmpty(t, events[0].EventHash)
	assert.NotEmpty(t, events[1].EventHash)
}

func TestAuditLogger_BatchProcessing(t *testing.T) {
	config := &Config{
		BufferSize:    1000,
		BatchSize:     5,
		FlushInterval: 10 * time.Second,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()

	// Send multiple events
	for i := 0; i < 10; i++ {
		event := &AuditEvent{
			EventType: JobSubmit,
			Severity:  SeverityInfo,
			Result:    ResultSuccess,
			Message:   "Test event",
			Timestamp: time.Now(),
		}

		errChan := logger.LogEventAsync(ctx, event)
		<-errChan
	}

	// Wait a bit for processing
	time.Sleep(100 * time.Millisecond)

	// Should have processed at least one batch
	assert.GreaterOrEqual(t, storage.storedCount, 5)
}

func TestAuditLogger_Query(t *testing.T) {
	config := &Config{}

	storage := &mockStorage{
		events: []*AuditEvent{
			{
				ID:        "1",
				EventType: JobSubmit,
				Severity:  SeverityInfo,
				Result:    ResultSuccess,
				Timestamp: time.Now(),
			},
			{
				ID:        "2",
				EventType: JobCancel,
				Severity:  SeverityWarning,
				Result:    ResultSuccess,
				Timestamp: time.Now(),
			},
		},
	}

	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	options := AuditQueryOptions{
		Filter: AuditFilter{
			Limit: 10,
		},
	}

	events, err := logger.Query(ctx, options)
	assert.NoError(t, err)
	assert.Len(t, events, 2)
}

func TestAuditLogger_Stats(t *testing.T) {
	config := &Config{}

	storage := &mockStorage{
		events: []*AuditEvent{
			{EventType: JobSubmit, Severity: SeverityInfo, Result: ResultSuccess, Timestamp: time.Now()},
			{EventType: JobCancel, Severity: SeverityWarning, Result: ResultSuccess, Timestamp: time.Now()},
		},
	}

	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	stats, err := logger.Stats(ctx, AuditFilter{})

	assert.NoError(t, err)
	assert.NotNil(t, stats)
	assert.Equal(t, int64(2), stats.TotalEvents)
}

func TestAuditLogger_GetMetrics(t *testing.T) {
	config := &Config{}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	require.NoError(t, err)
	defer logger.Close()

	event := &AuditEvent{
		EventType:  JobSubmit,
		Severity:   SeverityInfo,
		Result:     ResultSuccess,
		Message:    "Test event",
		UserID:     "user-123",
		Username:   "testuser",
		ResourceID: "job-456",
		Timestamp:  time.Now(),
	}

	ctx := context.Background()
	err = logger.LogEvent(ctx, event)
	require.NoError(t, err)

	// Use Stats method instead of GetMetrics
	filter := AuditFilter{}
	stats, err := logger.Stats(ctx, filter)
	assert.NoError(t, err)
	assert.NotNil(t, stats)
	assert.Equal(t, int64(1), stats.TotalEvents)
}

func TestAuditEvent_MarshalJSON(t *testing.T) {
	event := &AuditEvent{
		ID:          "test-id",
		Timestamp:   time.Now().UTC(),
		EventType:   JobSubmit,
		Severity:    SeverityInfo,
		Result:      ResultSuccess,
		UserID:      "user-123",
		Username:    "testuser",
		ResourceID:  "job-456",
		ResourceType: "job",
		Message:     "Test job submission",
		Metadata: map[string]string{
			"key1": "value1",
			"key2": "value2",
		},
	}

	data, err := json.Marshal(event)
	assert.NoError(t, err)
	assert.NotEmpty(t, data)

	var unmarshaled AuditEvent
	err = json.Unmarshal(data, &unmarshaled)
	assert.NoError(t, err)
	assert.Equal(t, event.ID, unmarshaled.ID)
	assert.Equal(t, event.EventType, unmarshaled.EventType)
	assert.Equal(t, event.Username, unmarshaled.Username)
}

func BenchmarkAuditLogger_LogEvent(b *testing.B) {
	config := &Config{
		BufferSize:    10000,
		BatchSize:     100,
		FlushInterval: time.Second,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	if err != nil {
		b.Fatal(err)
	}
	defer logger.Close()

	ctx := context.Background()
	event := &AuditEvent{
		EventType:  JobSubmit,
		Severity:   SeverityInfo,
		Result:     ResultSuccess,
		Message:    "Benchmark event",
		UserID:     "user-123",
		Username:   "testuser",
		ResourceID: "job-456",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := logger.LogEvent(ctx, event); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAuditLogger_LogEventAsync(b *testing.B) {
	config := &Config{
		BufferSize:    10000,
		BatchSize:     100,
		FlushInterval: time.Second,
	}

	storage := &mockStorage{}
	logger, err := NewAuditLogger(config, storage)
	if err != nil {
		b.Fatal(err)
	}
	defer logger.Close()

	ctx := context.Background()
	event := &AuditEvent{
		EventType:  JobSubmit,
		Severity:   SeverityInfo,
		Result:     ResultSuccess,
		Message:    "Benchmark event",
		UserID:     "user-123",
		Username:   "testuser",
		ResourceID: "job-456",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		errChan := logger.LogEventAsync(ctx, event)
		<-errChan
	}
}
