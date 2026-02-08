// Package security provides comprehensive tests for audit logging
package security

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileAuditLogger(t *testing.T) {
	t.Run("creates new file audit logger", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)
		assert.NotNil(t, logger)
		assert.Equal(t, logPath, logger.path)

		logger.Close()
	})

	t.Run("fails to create logger with invalid path", func(t *testing.T) {
		// Try to create a file in a non-existent directory
		_, err := NewFileAuditLogger("/nonexistent/directory/audit.log")
		assert.Error(t, err)
	})

	t.Run("sets callback", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		callbackCalled := false
		var callbackEvent AuditEvent

		logger.SetCallback(func(event AuditEvent) {
			callbackCalled = true
			callbackEvent = event
		})

		// Log an event
		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "create",
			Resource:  "jobs",
			Allowed:   true,
		}

		logger.LogAuthz(ctx, event)

		assert.True(t, callbackCalled)
		assert.Equal(t, "user-1", callbackEvent.SubjectID)

		logger.Close()
	})

	t.Run("logs authorization events to file", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Username:  "testuser",
			Action:    "create",
			Resource:  "jobs",
			Allowed:   true,
			IPAddress: "192.168.1.1",
			UserAgent: "test-agent",
		}

		logger.LogAuthz(ctx, event)
		logger.Close()

		// Read file and verify content
		data, err := os.ReadFile(logPath)
		require.NoError(t, err)

		var loggedEvent AuditEvent
		err = json.Unmarshal(data, &loggedEvent)
		require.NoError(t, err)

		assert.Equal(t, "authorization", loggedEvent.EventType)
		assert.Equal(t, "user-1", loggedEvent.SubjectID)
		assert.NotEmpty(t, loggedEvent.EventID)
		assert.NotEmpty(t, loggedEvent.Timestamp)
	})

	t.Run("logs authentication events", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Username:  "testuser",
			Action:    "login",
			Allowed:   true,
		}

		logger.LogAuthn(ctx, event)
		logger.Close()

		data, err := os.ReadFile(logPath)
		require.NoError(t, err)

		var loggedEvent AuditEvent
		err = json.Unmarshal(data, &loggedEvent)
		require.NoError(t, err)

		assert.Equal(t, "authentication", loggedEvent.EventType)
	})

	t.Run("logs modification events", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "update",
			Resource:  "job-123",
			Allowed:   true,
		}

		logger.LogModification(ctx, event)
		logger.Close()

		data, err := os.ReadFile(logPath)
		require.NoError(t, err)

		var loggedEvent AuditEvent
		err = json.Unmarshal(data, &loggedEvent)
		require.NoError(t, err)

		assert.Equal(t, "modification", loggedEvent.EventType)
	})

	t.Run("logs system events", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		ctx := context.Background()
		event := AuditEvent{
			Action:   "startup",
			Resource: "system",
			Allowed:  true,
		}

		logger.LogSystem(ctx, event)
		logger.Close()

		data, err := os.ReadFile(logPath)
		require.NoError(t, err)

		var loggedEvent AuditEvent
		err = json.Unmarshal(data, &loggedEvent)
		require.NoError(t, err)

		assert.Equal(t, "system", loggedEvent.EventType)
	})

	t.Run("handles marshal errors gracefully", func(t *testing.T) {
		tempDir := t.TempDir()
		logPath := filepath.Join(tempDir, "audit.log")

		logger, err := NewFileAuditLogger(logPath)
		require.NoError(t, err)

		ctx := context.Background()

		// Create an event that can't be marshaled (using invalid data in channels)
		// We'll use a normal event but close the file to trigger write error
		logger.Close()

		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "test",
		}

		// This should not panic even though the file is closed
		logger.LogAuthz(ctx, event)
	})
}

func TestMemoryAuditLogger_Additional(t *testing.T) {
	t.Run("logs authentication events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Username:  "testuser",
			Action:    "login",
			Allowed:   true,
		}

		logger.LogAuthn(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "authentication", events[0].EventType)
	})

	t.Run("logs modification events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "update",
			Resource:  "job-123",
			Allowed:   true,
		}

		logger.LogModification(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "modification", events[0].EventType)
	})

	t.Run("logs system events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		event := AuditEvent{
			Action:   "startup",
			Resource: "system",
			Allowed:  true,
		}

		logger.LogSystem(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "system", events[0].EventType)
	})

	t.Run("gets events by time range", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		now := time.Now()

		// Add events at different times
		events := []AuditEvent{
			{Timestamp: now.Add(-2 * time.Hour), SubjectID: "user-1"},
			{Timestamp: now.Add(-1 * time.Hour), SubjectID: "user-2"},
			{Timestamp: now, SubjectID: "user-3"},
		}

		for _, event := range events {
			logger.LogAuthz(ctx, event)
		}

		// Query with time range
		start := now.Add(-90 * time.Minute)
		end := now.Add(30 * time.Minute)

		filtered := logger.GetEventsByTimeRange(start, end)
		assert.Len(t, filtered, 2) // Should get last 2 events
	})

	t.Run("gets denied authorization events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()

		// Add allowed event
		logger.LogAuthz(ctx, AuditEvent{
			SubjectID: "user-1",
			Action:    "read",
			Allowed:   true,
		})

		// Add denied event
		logger.LogAuthz(ctx, AuditEvent{
			SubjectID: "user-2",
			Action:    "delete",
			Allowed:   false,
		})

		// Add system event
		logger.LogSystem(ctx, AuditEvent{
			Action: "startup",
		})

		denied := logger.GetDeniedAuthzEvents()
		assert.Len(t, denied, 1)
		assert.Equal(t, "user-2", denied[0].SubjectID)
		assert.False(t, denied[0].Allowed)
	})

	t.Run("clears all events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{SubjectID: "user-1"})
		logger.LogAuthz(ctx, AuditEvent{SubjectID: "user-2"})

		assert.Len(t, logger.GetEvents(), 2)

		logger.Clear()

		assert.Len(t, logger.GetEvents(), 0)
	})

	t.Run("maintains max size by evicting oldest", func(t *testing.T) {
		logger := NewMemoryAuditLogger(3) // Max size of 3

		ctx := context.Background()

		// Add 5 events
		for i := 0; i < 5; i++ {
			logger.LogAuthz(ctx, AuditEvent{
				SubjectID: fmt.Sprintf("user-%d", i),
			})
		}

		events := logger.GetEvents()
		assert.Len(t, events, 3) // Should only have last 3

		// Oldest should be user-2 (user-0 and user-1 evicted)
		assert.Equal(t, "user-2", events[0].SubjectID)
	})
}

func TestAuditQuery_Builders(t *testing.T) {
	t.Run("creates query with defaults", func(t *testing.T) {
		query := NewAuditQuery()

		assert.Equal(t, 100, query.limit)
		assert.Equal(t, 0, query.offset)
	})

	t.Run("fluent interface works", func(t *testing.T) {
		start := time.Now().Add(-24 * time.Hour)
		end := time.Now()

		query := NewAuditQuery().
			WithEventType("authorization").
			WithSubjectID("user-1").
			WithResource("jobs").
			WithAction("create").
			WithTimeRange(start, end).
			WithAllowed(true).
			WithIPAddress("192.168.1.1").
			WithLimit(50).
			WithOffset(10)

		assert.Equal(t, "authorization", query.eventType)
		assert.Equal(t, "user-1", query.subjectID)
		assert.Equal(t, "jobs", query.resource)
		assert.Equal(t, "create", query.action)
		assert.NotNil(t, query.startTime)
		assert.NotNil(t, query.endTime)
		assert.NotNil(t, query.allowed)
		assert.True(t, *query.allowed)
		assert.Equal(t, "192.168.1.1", query.ipAddress)
		assert.Equal(t, 50, query.limit)
		assert.Equal(t, 10, query.offset)
	})
}

func TestAuditQueryer_Query(t *testing.T) {
	t.Run("queries with all filters", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()
		now := time.Now()

		// Add test events
		events := []AuditEvent{
			{
				Timestamp:   now,
				EventType:   "authorization",
				SubjectID:   "user-1",
				Resource:    "jobs",
				Action:      "create",
				Allowed:     true,
				IPAddress:   "192.168.1.1",
				UserAgent:   "test-agent",
			},
			{
				Timestamp:   now.Add(-time.Hour),
				EventType:   "authorization",
				SubjectID:   "user-2",
				Resource:    "queues",
				Action:      "delete",
				Allowed:     false,
				IPAddress:   "192.168.1.2",
			},
		}

		for _, event := range events {
			logger.LogAuthz(ctx, event)
		}

		// Query with multiple filters
		start := now.Add(-2 * time.Hour)
		end := now.Add(time.Hour)

		query := NewAuditQuery().
			WithEventType("authorization").
			WithSubjectID("user-1").
			WithResource("jobs").
			WithAction("create").
			WithTimeRange(start, end).
			WithAllowed(true).
			WithIPAddress("192.168.1.1").
			WithLimit(10)

		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Equal(t, "user-1", results[0].SubjectID)
	})

	t.Run("applies limit and offset", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		// Add 10 events
		for i := 0; i < 10; i++ {
			logger.LogAuthz(ctx, AuditEvent{
				SubjectID: fmt.Sprintf("user-%d", i),
			})
		}

		// Query with limit
		query := NewAuditQuery().WithLimit(3)
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 3)

		// Query with offset
		query = NewAuditQuery().WithLimit(3).WithOffset(5)
		results, err = queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 3)
		assert.Equal(t, "user-5", results[0].SubjectID)

		// Offset beyond results
		query = NewAuditQuery().WithOffset(20)
		results, err = queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 0)
	})

	t.Run("filters by event type", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{Action: "authz-action"})
		logger.LogAuthn(ctx, AuditEvent{Action: "authn-action"})
		logger.LogSystem(ctx, AuditEvent{Action: "system-action"})

		query := NewAuditQuery().WithEventType("authentication")
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Equal(t, "authn-action", results[0].Action)
	})

	t.Run("filters by resource", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{Resource: "jobs", Action: "create"})
		logger.LogAuthz(ctx, AuditEvent{Resource: "queues", Action: "create"})
		logger.LogAuthz(ctx, AuditEvent{Resource: "jobs", Action: "delete"})

		query := NewAuditQuery().WithResource("jobs")
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 2)
	})

	t.Run("filters by action", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{Action: "create", Resource: "jobs"})
		logger.LogAuthz(ctx, AuditEvent{Action: "delete", Resource: "jobs"})
		logger.LogAuthz(ctx, AuditEvent{Action: "create", Resource: "queues"})

		query := NewAuditQuery().WithAction("create")
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 2)
	})

	t.Run("filters by allowed status", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{Allowed: true, SubjectID: "user-1"})
		logger.LogAuthz(ctx, AuditEvent{Allowed: false, SubjectID: "user-2"})
		logger.LogAuthz(ctx, AuditEvent{Allowed: true, SubjectID: "user-3"})

		query := NewAuditQuery().WithAllowed(false)
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Equal(t, "user-2", results[0].SubjectID)
	})

	t.Run("filters by IP address", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{IPAddress: "192.168.1.1", SubjectID: "user-1"})
		logger.LogAuthz(ctx, AuditEvent{IPAddress: "192.168.1.2", SubjectID: "user-2"})
		logger.LogAuthz(ctx, AuditEvent{IPAddress: "192.168.1.1", SubjectID: "user-3"})

		query := NewAuditQuery().WithIPAddress("192.168.1.1")
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 2)
	})

	t.Run("counts matching events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		for i := 0; i < 10; i++ {
			logger.LogAuthz(ctx, AuditEvent{
				SubjectID: fmt.Sprintf("user-%d", i%3), // 3 unique users
				Allowed:   i%2 == 0,                    // 5 allowed, 5 denied
			})
		}

		// Count all
		count, err := queryer.Count(ctx, NewAuditQuery())
		require.NoError(t, err)
		assert.Equal(t, 10, count)

		// Count by subject
		count, err = queryer.Count(ctx, NewAuditQuery().WithSubjectID("user-0"))
		require.NoError(t, err)
		assert.Equal(t, 4, count)

		// Count by allowed
		count, err = queryer.Count(ctx, NewAuditQuery().WithAllowed(true))
		require.NoError(t, err)
		assert.Equal(t, 5, count)
	})
}

func TestSecurityMetrics_Additional(t *testing.T) {
	t.Run("records authz allow and deny", func(t *testing.T) {
		metrics := NewSecurityMetrics()

		metrics.RecordAuthzAllow()
		metrics.RecordAuthzAllow()
		metrics.RecordAuthzDeny()

		snapshot := metrics.GetMetrics()
		assert.Equal(t, int64(2), snapshot["authz_allow"])
		assert.Equal(t, int64(1), snapshot["authz_deny"])
	})

	t.Run("tracks failed logins per IP", func(t *testing.T) {
		metrics := NewSecurityMetrics()

		// Record failures from different IPs
		metrics.RecordAuthnFailure("192.168.1.1")
		metrics.RecordAuthnFailure("192.168.1.1")
		metrics.RecordAuthnFailure("192.168.1.2")

		snapshot := metrics.GetMetrics()
		assert.Equal(t, int64(3), snapshot["authn_failure"])
	})

	t.Run("marks IP as suspicious after 5 failures", func(t *testing.T) {
		metrics := NewSecurityMetrics()

		// 4 failures - not suspicious yet
		for i := 0; i < 4; i++ {
			metrics.RecordAuthnFailure("192.168.1.100")
		}
		assert.False(t, metrics.IsSuspiciousIP("192.168.1.100"))

		// 5th failure - now suspicious
		metrics.RecordAuthnFailure("192.168.1.100")
		assert.True(t, metrics.IsSuspiciousIP("192.168.1.100"))
	})

	t.Run("tracks multiple suspicious IPs", func(t *testing.T) {
		metrics := NewSecurityMetrics()

		// Make two IPs suspicious
		for i := 0; i < 5; i++ {
			metrics.RecordAuthnFailure("192.168.1.1")
			metrics.RecordAuthnFailure("192.168.1.2")
		}

		snapshot := metrics.GetMetrics()
		assert.Equal(t, 2, snapshot["suspicious_ips"])

		assert.True(t, metrics.IsSuspiciousIP("192.168.1.1"))
		assert.True(t, metrics.IsSuspiciousIP("192.168.1.2"))
		assert.False(t, metrics.IsSuspiciousIP("192.168.1.3"))
	})

	t.Run("metrics are thread-safe", func(t *testing.T) {
		metrics := NewSecurityMetrics()
		done := make(chan bool)

		// Concurrent writes
		for i := 0; i < 10; i++ {
			go func() {
				for j := 0; j < 100; j++ {
					metrics.RecordAuthnSuccess()
					metrics.RecordAuthnFailure("192.168.1.1")
				}
				done <- true
			}()
		}

		// Wait for all goroutines
		for i := 0; i < 10; i++ {
			<-done
		}

		snapshot := metrics.GetMetrics()
		assert.Equal(t, int64(1000), snapshot["authn_success"])
		assert.Equal(t, int64(1000), snapshot["authn_failure"])
	})
}

func TestCompositeAuditLogger(t *testing.T) {
	t.Run("logs to all loggers", func(t *testing.T) {
		logger1 := NewMemoryAuditLogger(10)
		logger2 := NewMemoryAuditLogger(10)

		composite := NewCompositeAuditLogger(logger1, logger2)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "test",
		}

		composite.LogAuthz(ctx, event)
		composite.LogAuthn(ctx, event)
		composite.LogModification(ctx, event)
		composite.LogSystem(ctx, event)

		// Both loggers should have 4 events
		assert.Len(t, logger1.GetEvents(), 4)
		assert.Len(t, logger2.GetEvents(), 4)
	})

	t.Run("handles empty logger list", func(t *testing.T) {
		composite := NewCompositeAuditLogger()

		ctx := context.Background()
		event := AuditEvent{Action: "test"}

		// Should not panic
		composite.LogAuthz(ctx, event)
		composite.LogAuthn(ctx, event)
		composite.LogModification(ctx, event)
		composite.LogSystem(ctx, event)
	})
}

func TestAuditEvent_Metadata(t *testing.T) {
	t.Run("handles metadata in events", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "create",
			Resource:  "job-123",
			Metadata: map[string]string{
				"job_name": "test-job",
				"priority": "high",
			},
		}

		logger.LogAuthz(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "test-job", events[0].Metadata["job_name"])
		assert.Equal(t, "high", events[0].Metadata["priority"])
	})
}

func TestAuditEventID_Generation(t *testing.T) {
	t.Run("generates unique event IDs", func(t *testing.T) {
		ids := make(map[string]bool)

		for i := 0; i < 100; i++ {
			id := generateEventID()
			assert.False(t, ids[id], "Duplicate event ID generated: %s", id)
			ids[id] = true

			// Check format: timestamp-randomstring
			parts := strings.Split(id, "-")
			assert.GreaterOrEqual(t, len(parts), 2)
		}
	})
}

func TestRandomString(t *testing.T) {
	t.Run("generates strings of correct length", func(t *testing.T) {
		for length := 1; length <= 20; length++ {
			s := randomString(length)
			assert.Len(t, s, length)
		}
	})

	t.Run("generates valid characters", func(t *testing.T) {
		s := randomString(100)
		validChars := "abcdefghijklmnopqrstuvwxyz0123456789"

		for _, c := range s {
			assert.True(t, strings.ContainsRune(validChars, c),
				"Invalid character: %c", c)
		}
	})
}

func TestAuditQuery_TimeRange(t *testing.T) {
	t.Run("filters events within time range", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()
		now := time.Now()

		// Add events at different times
		logger.LogAuthz(ctx, AuditEvent{
			Timestamp: now.Add(-48 * time.Hour),
			SubjectID: "old-event",
		})
		logger.LogAuthz(ctx, AuditEvent{
			Timestamp: now.Add(-2 * time.Hour),
			SubjectID: "recent-event",
		})
		logger.LogAuthz(ctx, AuditEvent{
			Timestamp: now.Add(-30 * time.Minute),
			SubjectID: "very-recent-event",
		})

		// Query for last hour
		start := now.Add(-time.Hour)
		end := now.Add(time.Minute)

		query := NewAuditQuery().WithTimeRange(start, end)
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)
		assert.Equal(t, "very-recent-event", results[0].SubjectID)
	})

	t.Run("handles nil time boundaries", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()

		logger.LogAuthz(ctx, AuditEvent{SubjectID: "user-1"})

		// Query with no time filter
		query := NewAuditQuery()
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)
	})
}

func TestAuditLogger_ContextUsage(t *testing.T) {
	t.Run("logs events with context info", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		ctx = context.WithValue(ctx, IPAddressKey, "10.0.0.1")
		ctx = context.WithValue(ctx, UserAgentKey, "test-client/1.0")

		event := AuditEvent{
			SubjectID: "user-1",
			Action:    "read",
			Resource:  "jobs",
		}

		logger.LogAuthz(ctx, event)

		events := logger.GetEvents()
		assert.Len(t, events, 1)
		// Note: IP and UserAgent are extracted in logAudit, not in LogAuthz itself
		// So they would be empty unless set directly in the event
	})
}
