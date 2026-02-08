package security

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewFileAuditLogger tests creating a new file audit logger
func TestNewFileAuditLogger(t *testing.T) {
	t.Run("create new logger successfully", func(t *testing.T) {
		tmpDir := t.TempDir()
		logPath := filepath.Join(tmpDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)
		assert.NotNil(t, logger)
		assert.Equal(t, logPath, logger.path)
		assert.NotNil(t, logger.file)

		logger.Close()
	})

	t.Run("create logger with invalid path", func(t *testing.T) {
		invalidPath := "/nonexistent/directory/audit.log"
		logger, err := NewFileAuditLogger(invalidPath)
		assert.Error(t, err)
		assert.Nil(t, logger)
		assert.Contains(t, err.Error(), "failed to open audit log file")
	})
}

// TestFileAuditLogger_SetCallback tests setting a callback
func TestFileAuditLogger_SetCallback(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	callbackCalled := false
	var capturedEvent AuditEvent

	callback := func(event AuditEvent) {
		callbackCalled = true
		capturedEvent = event
	}

	logger.SetCallback(callback)

	// Trigger an event to verify callback is called
	ctx := context.Background()
	logger.LogAuthz(ctx, AuditEvent{
		Username: "testuser",
		Action:   "create",
		Resource: "job",
		Allowed:  true,
	})

	assert.True(t, callbackCalled)
	assert.Equal(t, "testuser", capturedEvent.Username)
	assert.Equal(t, "create", capturedEvent.Action)
	assert.Equal(t, "job", capturedEvent.Resource)
}

// TestFileAuditLogger_LogAuthz tests authorization logging
func TestFileAuditLogger_LogAuthz(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	event := AuditEvent{
		Username:  "alice",
		Action:    "delete",
		Resource:  "job-123",
		Allowed:   false,
		Reason:    "insufficient permissions",
		IPAddress: "192.168.1.100",
	}

	logger.LogAuthz(ctx, event)

	// Verify the log file was written
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "authorization")
	assert.Contains(t, string(content), "alice")
	assert.Contains(t, string(content), "delete")
	assert.Contains(t, string(content), "job-123")
}

// TestFileAuditLogger_LogAuthn tests authentication logging
func TestFileAuditLogger_LogAuthn(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	event := AuditEvent{
		Username:  "bob",
		Action:    "login",
		Allowed:   true,
		IPAddress: "10.0.0.5",
		UserAgent: "Mozilla/5.0",
	}

	logger.LogAuthn(ctx, event)

	// Verify the log file
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "authentication")
	assert.Contains(t, string(content), "bob")
	assert.Contains(t, string(content), "login")
}

// TestFileAuditLogger_LogModification tests modification logging
func TestFileAuditLogger_LogModification(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	event := AuditEvent{
		Username: "admin",
		Action:   "update",
		Resource: "config",
		Allowed:  true,
		Metadata: map[string]string{
			"field":     "timeout",
			"old_value": "30",
			"new_value": "60",
		},
	}

	logger.LogModification(ctx, event)

	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "modification")
	assert.Contains(t, string(content), "admin")
	assert.Contains(t, string(content), "config")
}

// TestFileAuditLogger_LogSystem tests system event logging
func TestFileAuditLogger_LogSystem(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	event := AuditEvent{
		Action:   "startup",
		Resource: "api-server",
		Allowed:  true,
		Metadata: map[string]string{
			"version": "1.0.0",
			"port":    "8080",
		},
	}

	logger.LogSystem(ctx, event)

	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "system")
	assert.Contains(t, string(content), "startup")
	assert.Contains(t, string(content), "api-server")
}

// TestFileAuditLogger_ConcurrentWrites tests thread safety
func TestFileAuditLogger_ConcurrentWrites(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	done := make(chan bool)

	// Write from multiple goroutines
	for i := 0; i < 10; i++ {
		go func(id int) {
			for j := 0; j < 10; j++ {
				logger.LogAuthz(ctx, AuditEvent{
					Username: "user",
					Action:   "action",
					Resource: "resource",
				})
			}
			done <- true
		}(i)
	}

	// Wait for all goroutines to complete
	for i := 0; i < 10; i++ {
		<-done
	}

	// Verify file has content
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Greater(t, len(content), 0)
}

// TestMemoryAuditLogger tests the in-memory audit logger
func TestMemoryAuditLogger(t *testing.T) {
	t.Run("create and log events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		assert.NotNil(t, logger)

		ctx := context.Background()
		event := AuditEvent{
			Username:  "testuser",
			Action:    "create",
			Resource:  "job",
			Allowed:   true,
			IPAddress: "127.0.0.1",
		}

		logger.LogAuthz(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "testuser", events[0].Username)
		assert.Equal(t, "create", events[0].Action)
	})

	t.Run("log multiple event types", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		ctx := context.Background()

		logger.LogAuthn(ctx, AuditEvent{Username: "alice", Action: "login", Allowed: true})
		logger.LogAuthz(ctx, AuditEvent{Username: "bob", Action: "delete", Resource: "job", Allowed: false})
		logger.LogModification(ctx, AuditEvent{Username: "admin", Action: "update", Resource: "config", Allowed: true})
		logger.LogSystem(ctx, AuditEvent{Action: "startup", Resource: "server", Allowed: true})

		events := logger.GetEvents()
		assert.Len(t, events, 4)

		assert.Equal(t, "authentication", events[0].EventType)
		assert.Equal(t, "authorization", events[1].EventType)
		assert.Equal(t, "modification", events[2].EventType)
		assert.Equal(t, "system", events[3].EventType)
	})
}

// TestMemoryAuditLogger_GetEventsByType tests filtering by event type
func TestMemoryAuditLogger_GetEventsByType(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	ctx := context.Background()

	logger.LogAuthn(ctx, AuditEvent{Username: "alice", Action: "login"})
	logger.LogAuthz(ctx, AuditEvent{Username: "bob", Action: "delete", Resource: "job"})
	logger.LogAuthz(ctx, AuditEvent{Username: "charlie", Action: "create", Resource: "config"})

	authzEvents := logger.GetEventsByType("authorization")
	assert.Len(t, authzEvents, 2)

	authnEvents := logger.GetEventsByType("authentication")
	assert.Len(t, authnEvents, 1)
	assert.Equal(t, "alice", authnEvents[0].Username)
}

// TestMemoryAuditLogger_GetEventsBySubject tests filtering by subject
func TestMemoryAuditLogger_GetEventsBySubject(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	ctx := context.Background()

	logger.LogAuthz(ctx, AuditEvent{
		SubjectID: "user-123",
		Username:  "alice",
		Action:    "create",
		Resource:  "job",
	})

	logger.LogAuthz(ctx, AuditEvent{
		SubjectID: "user-456",
		Username:  "bob",
		Action:    "delete",
		Resource:  "job",
	})

	logger.LogAuthz(ctx, AuditEvent{
		SubjectID: "user-123",
		Username:  "alice",
		Action:    "update",
		Resource:  "config",
	})

	events := logger.GetEventsBySubject("user-123")
	assert.Len(t, events, 2)
}

// TestMemoryAuditLogger_GetEventsByTimeRange tests time range filtering
func TestMemoryAuditLogger_GetEventsByTimeRange(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	now := time.Now()

	oldEvent := AuditEvent{
		Timestamp: now.Add(-2 * time.Hour),
		Username:  "olduser",
		Action:    "oldaction",
		EventType: "authorization",
	}

	recentEvent := AuditEvent{
		Timestamp: now.Add(-1 * time.Hour),
		Username:  "newuser",
		Action:    "newaction",
		EventType: "authentication",
	}

	logger.addEvent(oldEvent)
	logger.addEvent(recentEvent)

	// Query for recent events only
	startTime := now.Add(-90 * time.Minute)
	endTime := now.Add(30 * time.Minute)

	events := logger.GetEventsByTimeRange(startTime, endTime)
	assert.Len(t, events, 1)
	assert.Equal(t, "newuser", events[0].Username)
}

// TestMemoryAuditLogger_GetDeniedAuthzEvents tests filtering denied events
func TestMemoryAuditLogger_GetDeniedAuthzEvents(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	ctx := context.Background()

	logger.LogAuthz(ctx, AuditEvent{
		Username:  "alice",
		Action:    "create",
		Resource:  "job",
		Allowed:   true,
		EventType: "authorization",
	})

	logger.LogAuthz(ctx, AuditEvent{
		Username:  "bob",
		Action:    "delete",
		Resource:  "job",
		Allowed:   false,
		Reason:    "insufficient permissions",
		EventType: "authorization",
	})

	logger.LogAuthz(ctx, AuditEvent{
		Username:  "charlie",
		Action:    "update",
		Resource:  "config",
		Allowed:   false,
		Reason:    "not authorized",
		EventType: "authorization",
	})

	deniedEvents := logger.GetDeniedAuthzEvents()
	assert.Len(t, deniedEvents, 2)
	assert.Equal(t, "bob", deniedEvents[0].Username)
	assert.Equal(t, "charlie", deniedEvents[1].Username)
}

// TestMemoryAuditLogger_Clear tests clearing events
func TestMemoryAuditLogger_Clear(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	ctx := context.Background()

	logger.LogAuthz(ctx, AuditEvent{
		Username: "test",
		Action:   "create",
		Resource: "job",
		Allowed:  true,
	})

	assert.Len(t, logger.GetEvents(), 1)

	logger.Clear()

	assert.Len(t, logger.GetEvents(), 0)
}

// TestMemoryAuditLogger_MaxSize tests the max size limit
func TestMemoryAuditLogger_MaxSize(t *testing.T) {
	logger := NewMemoryAuditLogger(3)
	ctx := context.Background()

	logger.LogAuthz(ctx, AuditEvent{Username: "user1", Action: "action1"})
	logger.LogAuthz(ctx, AuditEvent{Username: "user2", Action: "action2"})
	logger.LogAuthz(ctx, AuditEvent{Username: "user3", Action: "action3"})
	logger.LogAuthz(ctx, AuditEvent{Username: "user4", Action: "action4"})

	events := logger.GetEvents()
	assert.Len(t, events, 3)
	assert.Equal(t, "user2", events[0].Username)
	assert.Equal(t, "user3", events[1].Username)
	assert.Equal(t, "user4", events[2].Username)
}

// TestCompositeAuditLogger tests composite audit logger
func TestCompositeAuditLogger(t *testing.T) {
	t.Run("create composite logger", func(t *testing.T) {
		logger1 := NewMemoryAuditLogger(10)
		logger2 := NewMemoryAuditLogger(10)

		composite := NewCompositeAuditLogger(logger1, logger2)
		assert.NotNil(t, composite)

		ctx := context.Background()
		event := AuditEvent{
			Username: "test",
			Action:   "create",
			Resource: "job",
			Allowed:  true,
		}

		composite.LogAuthz(ctx, event)

		// Both loggers should have the event
		assert.Len(t, logger1.GetEvents(), 1)
		assert.Len(t, logger2.GetEvents(), 1)
	})

	t.Run("log different event types to composite", func(t *testing.T) {
		logger1 := NewMemoryAuditLogger(10)
		logger2 := NewMemoryAuditLogger(10)

		composite := NewCompositeAuditLogger(logger1, logger2)
		ctx := context.Background()

		composite.LogAuthn(ctx, AuditEvent{Username: "alice", Action: "login"})
		composite.LogAuthz(ctx, AuditEvent{Username: "bob", Action: "delete", Allowed: false})
		composite.LogModification(ctx, AuditEvent{Username: "admin", Action: "update"})
		composite.LogSystem(ctx, AuditEvent{Action: "startup"})

		assert.Len(t, logger1.GetEvents(), 4)
		assert.Len(t, logger2.GetEvents(), 4)
	})
}

// TestAuditQuery tests the audit query builder
func TestAuditQuery(t *testing.T) {
	t.Run("create new query", func(t *testing.T) {
		query := NewAuditQuery()
		assert.NotNil(t, query)
		assert.Equal(t, 100, query.limit)
		assert.Equal(t, 0, query.offset)
	})

	t.Run("with filters", func(t *testing.T) {
		query := NewAuditQuery().
			WithEventType("authorization").
			WithResource("job").
			WithAction("create").
			WithSubjectID("user-123").
			WithLimit(10).
			WithOffset(5)

		assert.Equal(t, "authorization", query.eventType)
		assert.Equal(t, "job", query.resource)
		assert.Equal(t, "create", query.action)
		assert.Equal(t, "user-123", query.subjectID)
		assert.Equal(t, 10, query.limit)
		assert.Equal(t, 5, query.offset)
	})

	t.Run("with time range", func(t *testing.T) {
		now := time.Now()
		start := now.Add(-time.Hour)
		end := now.Add(time.Hour)

		query := NewAuditQuery().
			WithTimeRange(start, end)

		assert.NotNil(t, query.startTime)
		assert.NotNil(t, query.endTime)
		assert.Equal(t, start, *query.startTime)
		assert.Equal(t, end, *query.endTime)
	})

	t.Run("with IP address", func(t *testing.T) {
		query := NewAuditQuery().
			WithIPAddress("192.168.1.100")

		assert.Equal(t, "192.168.1.100", query.ipAddress)
	})
}

// TestMemoryAuditQueryer tests the in-memory audit queryer
func TestMemoryAuditQueryer(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	queryer := NewMemoryAuditQueryer(logger)
	ctx := context.Background()
	now := time.Now()

	// Add test events
	logger.LogAuthz(ctx, AuditEvent{
		Timestamp: now,
		Username:  "alice",
		Action:    "create",
		Resource:  "job",
		Allowed:   true,
		IPAddress: "192.168.1.100",
	})

	logger.LogAuthz(ctx, AuditEvent{
		Timestamp: now.Add(-time.Hour),
		Username:  "bob",
		Action:    "delete",
		Resource:  "config",
		Allowed:   false,
		IPAddress: "10.0.0.5",
	})

	t.Run("query all events", func(t *testing.T) {
		query := NewAuditQuery()
		events, err := queryer.Query(ctx, query)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, len(events), 2)
	})

	t.Run("query with event type filter", func(t *testing.T) {
		query := NewAuditQuery().WithEventType("authorization")
		events, err := queryer.Query(ctx, query)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, len(events), 2)
	})

	t.Run("query with resource filter", func(t *testing.T) {
		query := NewAuditQuery().WithResource("job")
		events, err := queryer.Query(ctx, query)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, len(events), 1)
		assert.Equal(t, "job", events[0].Resource)
	})

	t.Run("query with action filter", func(t *testing.T) {
		query := NewAuditQuery().WithAction("create")
		events, err := queryer.Query(ctx, query)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, len(events), 1)
		assert.Equal(t, "create", events[0].Action)
	})

	t.Run("query with limit", func(t *testing.T) {
		query := NewAuditQuery().WithLimit(1)
		events, err := queryer.Query(ctx, query)
		assert.NoError(t, err)
		assert.LessOrEqual(t, len(events), 1)
	})

	t.Run("query with offset", func(t *testing.T) {
		allQuery := NewAuditQuery()
		allEvents, _ := queryer.Query(ctx, allQuery)
		if len(allEvents) > 1 {
			offsetQuery := NewAuditQuery().WithOffset(1)
			offsetEvents, err := queryer.Query(ctx, offsetQuery)
			assert.NoError(t, err)
			assert.Equal(t, len(allEvents)-1, len(offsetEvents))
		}
	})

	t.Run("count matching events", func(t *testing.T) {
		query := NewAuditQuery().WithResource("job")
		count, err := queryer.Count(ctx, query)
		assert.NoError(t, err)
		assert.GreaterOrEqual(t, count, 1)
	})
}

// TestAuditEvent_Metadata tests metadata handling
func TestAuditEvent_Metadata(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)
	defer logger.Close()

	ctx := context.Background()
	event := AuditEvent{
		Username: "admin",
		Action:   "update",
		Resource: "config",
		Allowed:  true,
		Metadata: map[string]string{
			"field":      "timeout",
			"old_value":  "30",
			"new_value":  "60",
			"request_id": "req-12345",
			"client":     "cli",
		},
	}

	logger.LogModification(ctx, event)

	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Contains(t, string(content), "timeout")
	assert.Contains(t, string(content), "req-12345")
}

// TestGenerateEventID tests event ID generation
func TestGenerateEventID(t *testing.T) {
	// Test that IDs are generated and contain expected format
	for i := 0; i < 10; i++ {
		id := generateEventID()
		assert.NotEmpty(t, id)
		// IDs should have format: "timestamp-randomstring"
		assert.Contains(t, id, "-")
	}
}

// TestClose_ClosesFile tests that Close properly closes the file
func TestClose_ClosesFile(t *testing.T) {
	tmpDir := t.TempDir()
	logPath := filepath.Join(tmpDir, "audit.log")
	logger, err := NewFileAuditLogger(logPath)
	require.NoError(t, err)

	// Write some data
	ctx := context.Background()
	logger.LogAuthz(ctx, AuditEvent{
		Username: "test",
		Action:   "create",
		Resource: "job",
		Allowed:  true,
	})

	// Close the logger
	err = logger.Close()
	assert.NoError(t, err)

	// Verify file has content
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.NotEmpty(t, string(content))
}

// TestMatchesQuery tests query matching logic through the queryer
func TestMatchesQuery(t *testing.T) {
	logger := NewMemoryAuditLogger(100)
	queryer := NewMemoryAuditQueryer(logger)
	ctx := context.Background()

	// Add matching event
	logger.LogAuthz(ctx, AuditEvent{
		Username: "alice",
		Action:   "create",
		Resource: "job",
		Allowed:  true,
	})

	// Query all events (no filters)
	allQuery := NewAuditQuery()
	events, err := queryer.Query(ctx, allQuery)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(events), 1)

	// Query with matching criteria
	matchingQuery := NewAuditQuery().
		WithEventType("authorization").
		WithResource("job").
		WithAction("create")

	events, err = queryer.Query(ctx, matchingQuery)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(events), 1)

	// Query with mismatching event type
	mismatchQuery := NewAuditQuery().WithEventType("authentication")
	events, err = queryer.Query(ctx, mismatchQuery)
	assert.NoError(t, err)
	assert.Len(t, events, 0)
}

// TestMemoryAuditLogger_ThreadSafety tests concurrent access
func TestMemoryAuditLogger_ThreadSafety(t *testing.T) {
	logger := NewMemoryAuditLogger(1000)
	ctx := context.Background()
	var wg sync.WaitGroup

	// Concurrent writes
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			logger.LogAuthz(ctx, AuditEvent{
				Username: "user",
				Action:   "action",
				Resource: "resource",
			})
		}(i)
	}

	// Concurrent reads
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = logger.GetEvents()
		}()
	}

	wg.Wait()

	// Verify we have events (exact count may vary due to maxSize)
	events := logger.GetEvents()
	assert.Greater(t, len(events), 0)
}
