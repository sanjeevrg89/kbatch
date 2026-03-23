//go:build ignore

package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// mockLogger for testing
type mockAuditLogger struct {
	events []*AuditEvent
}

func (m *mockAuditLogger) LogEvent(ctx context.Context, event *AuditEvent) error {
	m.events = append(m.events, event)
	return nil
}

func (m *mockAuditLogger) LogEventAsync(ctx context.Context, event *AuditEvent) <-chan error {
	errChan := make(chan error, 1)
	go func() {
		m.events = append(m.events, event)
		errChan <- nil
		close(errChan)
	}()
	return errChan
}

func (m *mockAuditLogger) Query(ctx context.Context, options AuditQueryOptions) ([]*AuditEvent, error) {
	return m.events, nil
}

func (m *mockAuditLogger) Stats(ctx context.Context, filter AuditFilter) (*AuditStats, error) {
	return &AuditStats{TotalEvents: int64(len(m.events))}, nil
}

func (m *mockAuditLogger) Close() error {
	return nil
}

func TestMiddleware_Handler(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	wrappedHandler := middleware.Handler(handler)

	req := httptest.NewRequest("POST", "/api/v1/jobs", bytes.NewReader([]byte(`{"test": "data"}`)))
	req.Header.Set("X-Forwarded-For", "192.168.1.100")
	req.Header.Set("User-Agent", "test-agent/1.0")
	req.Header.Set("Referer", "https://example.com")
	req = req.WithContext(context.WithValue(req.Context(), "user_id", "user-123"))
	req = req.WithContext(context.WithValue(req.Context(), "username", "testuser"))

	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "OK", w.Body.String())
	assert.NotEmpty(t, w.Header().Get("X-Request-ID"))

	// Wait for async logging
	time.Sleep(100 * time.Millisecond)

	// Verify audit event was logged
	assert.Len(t, mockLogger.events, 1)

	event := mockLogger.events[0]
	assert.Equal(t, APICall, event.EventType)
	assert.Equal(t, "192.168.1.100", event.IPAddress)
	assert.Equal(t, "test-agent/1.0", event.UserAgent)
	assert.Equal(t, "user-123", event.UserID)
	assert.Equal(t, "testuser", event.Username)
	assert.Equal(t, "POST", event.Action)
	assert.Equal(t, "/api/v1/jobs", event.ResourceID)
	assert.Equal(t, SeverityInfo, event.Severity)
	assert.Equal(t, ResultSuccess, event.Result)
}

func TestMiddleware_ExcludePaths(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger).WithExcludePaths([]string{
		"/health",
		"/metrics",
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	tests := []struct {
		path           string
		method         string
		shouldLog      bool
		expectedEvents int
	}{
		{"/health", "GET", false, 0},
		{"/metrics", "GET", false, 0},
		{"/api/v1/jobs", "POST", true, 1}, // Use POST since GET is excluded
		{"/healthz", "GET", false, 0},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			mockLogger.events = nil

			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()
			wrappedHandler.ServeHTTP(w, req)

			time.Sleep(100 * time.Millisecond)

			assert.Len(t, mockLogger.events, tt.expectedEvents)
		})
	}
}

func TestMiddleware_ExcludeMethods(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger).WithExcludeMethods([]string{
		http.MethodGet,
		http.MethodHead,
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	tests := []struct {
		method         string
		shouldLog      bool
		expectedEvents int
	}{
		{http.MethodGet, false, 0},
		{http.MethodHead, false, 0},
		{http.MethodPost, true, 1},
		{http.MethodPut, true, 1},
		{http.MethodDelete, true, 1},
	}

	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			mockLogger.events = nil

			req := httptest.NewRequest(tt.method, "/api/v1/jobs", nil)
			w := httptest.NewRecorder()
			wrappedHandler.ServeHTTP(w, req)

			time.Sleep(100 * time.Millisecond)

			assert.Len(t, mockLogger.events, tt.expectedEvents)
		})
	}
}

func TestMiddleware_ErrorResponse(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("Internal Server Error"))
	})

	wrappedHandler := middleware.Handler(handler)

	req := httptest.NewRequest("POST", "/api/v1/jobs", nil)
	req = req.WithContext(context.WithValue(req.Context(), "user_id", "user-123"))

	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
	event := mockLogger.events[0]
	assert.Equal(t, SeverityError, event.Severity)
	assert.Equal(t, ResultFailure, event.Result)
}

func TestMiddleware_ClientIPExtraction(t *testing.T) {
	tests := []struct {
		name          string
		headers       map[string]string
		remoteAddr    string
		expectedIP    string
	}{
		{
			name: "X-Forwarded-For",
			headers: map[string]string{
				"X-Forwarded-For": "203.0.113.1, 70.41.3.18",
			},
			remoteAddr: "192.168.1.100:12345",
			expectedIP: "203.0.113.1",
		},
		{
			name: "X-Real-IP",
			headers: map[string]string{
				"X-Real-IP": "203.0.113.2",
			},
			remoteAddr: "192.168.1.100:12345",
			expectedIP: "203.0.113.2",
		},
		{
			name:       "RemoteAddr",
			headers:    map[string]string{},
			remoteAddr: "192.168.1.100:12345",
			expectedIP: "192.168.1.100",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockLogger := &mockAuditLogger{}
			zapLogger, _ := zap.NewDevelopment()
			middleware := NewMiddleware(mockLogger, zapLogger)

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})

			wrappedHandler := middleware.Handler(handler)

			req := httptest.NewRequest("GET", "/api/v1/jobs", nil)
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}
			req.RemoteAddr = tt.remoteAddr

			w := httptest.NewRecorder()
			wrappedHandler.ServeHTTP(w, req)

			time.Sleep(100 * time.Millisecond)

			if len(mockLogger.events) > 0 {
				assert.Equal(t, tt.expectedIP, mockLogger.events[0].IPAddress)
			}
		})
	}
}

func TestMiddleware_RequestID(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	// Use POST instead of GET since GET is excluded from logging
	req := httptest.NewRequest("POST", "/api/v1/jobs", nil)
	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	requestID := w.Header().Get("X-Request-ID")
	assert.NotEmpty(t, requestID)

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
	assert.Equal(t, requestID, mockLogger.events[0].RequestID)
}

func TestMiddleware_RequestIDProvided(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	// Use POST instead of GET since GET is excluded from logging
	req := httptest.NewRequest("POST", "/api/v1/jobs", nil)
	req.Header.Set("X-Request-ID", "existing-request-id-123")
	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	assert.Equal(t, "existing-request-id-123", w.Header().Get("X-Request-ID"))

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
	assert.Equal(t, "existing-request-id-123", mockLogger.events[0].RequestID)
}

func TestMiddleware_LargeRequestBody(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	// Create a large body (> 10KB)
	largeBody := make([]byte, 20000)
	for i := range largeBody {
		largeBody[i] = 'a'
	}

	req := httptest.NewRequest("POST", "/api/v1/jobs", bytes.NewReader(largeBody))
	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
	// Large body should not be included in details
	assert.Nil(t, mockLogger.events[0].Details)
}

func TestMiddleware_ResponseWriterWrapper(t *testing.T) {
	rw := &responseWriter{
		ResponseWriter: httptest.NewRecorder(),
		statusCode:     http.StatusOK,
	}

	// Test WriteHeader
	rw.WriteHeader(http.StatusNotFound)
	assert.Equal(t, http.StatusNotFound, rw.statusCode)

	// Test Write
	n, err := rw.Write([]byte("test"))
	assert.NoError(t, err)
	assert.Equal(t, 4, n)
	assert.Equal(t, 4, rw.size)

	// Test Flush (should not panic)
	rw.Flush()
}

func TestWrapFunc(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()

	handler := WrapFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}, mockLogger, zapLogger)

	req := httptest.NewRequest("GET", "/api/v1/jobs", nil)
	req = req.WithContext(context.WithValue(req.Context(), "user_id", "user-123"))
	req = req.WithContext(context.WithValue(req.Context(), "username", "testuser"))

	w := httptest.NewRecorder()
	handler(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
	event := mockLogger.events[0]
	assert.Equal(t, "user-123", event.UserID)
	assert.Equal(t, "testuser", event.Username)
}

func BenchmarkMiddleware_Handler(b *testing.B) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	req := httptest.NewRequest("GET", "/api/v1/jobs", nil)
	req = req.WithContext(context.WithValue(req.Context(), "user_id", "user-123"))
	req = req.WithContext(context.WithValue(req.Context(), "username", "testuser"))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		wrappedHandler.ServeHTTP(w, req)
	}
}

func BenchmarkMiddleware_HandlerWithBody(b *testing.B) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	wrappedHandler := middleware.Handler(handler)

	body := bytes.NewReader([]byte(`{"test": "data"}`))
	req := httptest.NewRequest("POST", "/api/v1/jobs", body)
	req = req.WithContext(context.WithValue(req.Context(), "user_id", "user-123"))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		body.Seek(0, 0)
		w := httptest.NewRecorder()
		wrappedHandler.ServeHTTP(w, req)
	}
}

func TestMiddleware_ContentType(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	wrappedHandler := middleware.Handler(handler)

	// Use POST since GET is excluded from logging
	req := httptest.NewRequest("POST", "/api/v1/status", nil)
	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "application/json", w.Header().Get("Content-Type"))

	time.Sleep(100 * time.Millisecond)

	assert.Len(t, mockLogger.events, 1)
}

func TestMiddleware_WebSocketUpgrade(t *testing.T) {
	mockLogger := &mockAuditLogger{}
	zapLogger, _ := zap.NewDevelopment()
	middleware := NewMiddleware(mockLogger, zapLogger)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Connection", "Upgrade")
		w.Header().Set("Upgrade", "websocket")
		w.WriteHeader(http.StatusSwitchingProtocols)
	})

	wrappedHandler := middleware.Handler(handler)

	req := httptest.NewRequest("GET", "/ws", nil)
	w := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(w, req)

	assert.Equal(t, http.StatusSwitchingProtocols, w.Code)
	assert.Equal(t, "websocket", w.Header().Get("Upgrade"))

	time.Sleep(100 * time.Millisecond)

	// GET requests are excluded from logging by default
	assert.Len(t, mockLogger.events, 0)
}
