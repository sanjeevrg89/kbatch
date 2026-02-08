package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

// Test DefaultServerConfig
func TestDefaultServerConfig(t *testing.T) {
	config := DefaultServerConfig()

	assert.Equal(t, "0.0.0.0", config.Host)
	assert.Equal(t, 8080, config.Port)
	assert.Equal(t, 30*time.Second, config.ReadTimeout)
	assert.Equal(t, 30*time.Second, config.WriteTimeout)
	assert.Equal(t, 120*time.Second, config.IdleTimeout)
	assert.Equal(t, 1<<20, config.MaxHeaderBytes)
	assert.False(t, config.EnableTLS)
	assert.True(t, config.EnableCORS)
	assert.True(t, config.EnableMetrics)
	assert.True(t, config.EnableLogging)
	assert.Equal(t, rate.Limit(1000), config.GlobalRateLimit)
	assert.Equal(t, 2000, config.GlobalBurst)
	assert.Equal(t, 30*time.Second, config.ShutdownTimeout)
}

// Test NewServer
func TestNewServer(t *testing.T) {
	t.Run("with config", func(t *testing.T) {
		config := &ServerConfig{
			Host:    "localhost",
			Port:    9000,
			AuthConfig: &AuthConfig{
				EnableJWT: true,
			},
		}
		handler := &APIHandler{}

		server := NewServer(config, handler)

		assert.NotNil(t, server)
		assert.Equal(t, config, server.config)
		assert.Equal(t, handler, server.handler)
		assert.NotNil(t, server.auth)
		assert.NotNil(t, server.logger)
		assert.NotNil(t, server.limiter)
	})

	t.Run("with nil config", func(t *testing.T) {
		handler := &APIHandler{}
		server := NewServer(nil, handler)

		assert.NotNil(t, server)
		assert.NotNil(t, server.config)
		assert.Equal(t, DefaultServerConfig().Port, server.config.Port)
	})

	t.Run("without auth", func(t *testing.T) {
		config := &ServerConfig{}
		handler := &APIHandler{}

		server := NewServer(config, handler)

		assert.Nil(t, server.auth)
	})
}

// Test StartWithGracefulShutdown
func TestStartWithGracefulShutdown(t *testing.T) {
	t.Run("server starts and shuts down on signal", func(t *testing.T) {
		config := &ServerConfig{
			Host:            "127.0.0.1",
			Port:            0, // Use random available port
			ShutdownTimeout: 5 * time.Second,
		}
		handler := &APIHandler{}
		server := NewServer(config, handler)

		// Start server in goroutine
		errChan := make(chan error, 1)
		go func() {
			err := server.StartWithGracefulShutdown()
			if err != nil && err != http.ErrServerClosed {
				errChan <- err
			}
		}()

		// Give server time to start
		time.Sleep(100 * time.Millisecond)

		// Send interrupt signal
		go func() {
			time.Sleep(50 * time.Millisecond)
			err := syscall.Kill(os.Getpid(), syscall.SIGTERM)
			require.NoError(t, err)
		}()

		// Wait for shutdown or timeout
		select {
		case err := <-errChan:
			require.NoError(t, err)
		case <-time.After(2 * time.Second):
			t.Fatal("Server did not shut down in time")
		}
	})

	t.Run("shutdown timeout", func(t *testing.T) {
		config := &ServerConfig{
			Host:            "127.0.0.1",
			Port:            0,
			ShutdownTimeout: 100 * time.Millisecond,
		}
		handler := &APIHandler{}
		server := NewServer(config, handler)

		// Start server
		go func() {
			_ = server.Start()
		}()

		time.Sleep(100 * time.Millisecond)

		// Create context with very short timeout
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		// Shutdown should timeout but not panic
		err := server.Shutdown(ctx)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "context deadline exceeded")
	})
}

// Test routeJobs
func TestRouteJobs(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	t.Run("GET request routes to ListJobs", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs", nil)

		server.routeJobs(w, r)

		// Should return 503 since tracker is not configured
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("POST request routes to SubmitJob", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs", nil)

		server.routeJobs(w, r)

		// Should return 503 since k8sClient is not configured
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("unsupported method returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/v1/jobs", nil)

		server.routeJobs(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)

		var resp ErrorResponse
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.Equal(t, "Method Not Allowed", resp.Title)
	})
}

// Test routeJobByID
func TestRouteJobByID(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	t.Run("GET request with valid job ID", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123", nil)

		server.routeJobByID(w, r)

		// Should return 503 since tracker is not configured
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("DELETE request with valid job ID", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodDelete, "/v1/jobs/job-123", nil)

		server.routeJobByID(w, r)

		// Should return 503 since tracker is not configured
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("GET /logs endpoint", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123/logs", nil)

		server.routeJobByID(w, r)

		// Should return 503 since tracker is not configured
		assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	})

	t.Run("empty job ID returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp ErrorResponse
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.Contains(t, resp.Detail, "Job ID is required")
	})

	t.Run("unsupported method returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs/job-123", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})

	t.Run("invalid endpoint returns 404", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs/job-123/invalid", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("unsupported method for logs returns 405", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs/job-123/logs", nil)

		server.routeJobByID(w, r)

		assert.Equal(t, http.StatusMethodNotAllowed, w.Code)
	})
}

// Test loggingMiddleware
func TestLoggingMiddleware(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, server)

	middleware := server.loggingMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}))

	t.Run("logs successful request", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "OK", w.Body.String())
	})

	t.Run("logs failed request", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/error", nil)

		errorHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("Error"))
		})

		middleware := server.loggingMiddleware(errorHandler)
		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

// Test metricsMiddleware
func TestMetricsMiddleware(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	middleware := server.metricsMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("records metrics for successful request", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/v1/jobs", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("records metrics for failed request", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/v1/jobs", nil)

		errorHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		})

		middleware := server.metricsMiddleware(errorHandler)
		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

// Test normalizePath
func TestNormalizePath(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "jobs endpoint",
			path:     "/v1/jobs",
			expected: "/v1/jobs",
		},
		{
			name:     "job by ID",
			path:     "/v1/jobs/abc123",
			expected: "/v1/jobs/{id}",
		},
		{
			name:     "job logs",
			path:     "/v1/jobs/abc123/logs",
			expected: "/v1/jobs/{id}/logs",
		},
		{
			name:     "job with action",
			path:     "/v1/jobs/abc123/cancel",
			expected: "/v1/jobs/{id}/{action}",
		},
		{
			name:     "health endpoint",
			path:     "/health",
			expected: "/health",
		},
		{
			name:     "v1 health endpoint",
			path:     "/v1/health",
			expected: "/v1/health",
		},
		{
			name:     "metrics endpoint",
			path:     "/metrics",
			expected: "/metrics",
		},
		{
			name:     "pricing endpoint",
			path:     "/v1/clouds/pricing",
			expected: "/v1/clouds/pricing",
		},
		{
			name:     "unknown v1 path",
			path:     "/v1/unknown/path",
			expected: "/v1/{unknown}",
		},
		{
			name:     "unknown non-v1 path",
			path:     "/unknown/path",
			expected: "/{unknown}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizePath(tt.path)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// Test recoveryMiddleware
func TestRecoveryMiddleware(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	t.Run("recovers from panic", func(t *testing.T) {
		panicHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			panic("test panic")
		})

		middleware := server.recoveryMiddleware(panicHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusInternalServerError, w.Code)

		var resp ErrorResponse
		err := json.NewDecoder(w.Body).Decode(&resp)
		require.NoError(t, err)
		assert.Equal(t, "Internal Server Error", resp.Title)
	})

	t.Run("passes through normal requests", func(t *testing.T) {
		normalHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("OK"))
		})

		middleware := server.recoveryMiddleware(normalHandler)

		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "OK", w.Body.String())
	})
}

// Test rateLimitMiddleware
func TestRateLimitMiddleware(t *testing.T) {
	config := &ServerConfig{
		GlobalRateLimit: rate.Limit(1), // 1 request per second
		GlobalBurst:     1,
	}
	handler := &APIHandler{}
	server := NewServer(config, handler)

	middleware := server.rateLimitMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("allows requests under limit", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("blocks requests over limit", func(t *testing.T) {
		// First request should succeed
		w1 := httptest.NewRecorder()
		r1 := httptest.NewRequest(http.MethodGet, "/test", nil)
		middleware.ServeHTTP(w1, r1)
		assert.Equal(t, http.StatusOK, w1.Code)

		// Second immediate request should be rate limited
		w2 := httptest.NewRecorder()
		r2 := httptest.NewRequest(http.MethodGet, "/test", nil)
		middleware.ServeHTTP(w2, r2)
		assert.Equal(t, http.StatusTooManyRequests, w2.Code)

		var resp ErrorResponse
		err := json.NewDecoder(w2.Body).Decode(&resp)
		require.NoError(t, err)
		assert.Equal(t, "Too Many Requests", resp.Title)
	})
}

// Test requestIDMiddleware
func TestRequestIDMiddleware(t *testing.T) {
	config := DefaultServerConfig()
	handler := &APIHandler{}
	server := NewServer(config, handler)

	middleware := server.requestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("adds request ID header", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		requestID := w.Header().Get("X-Request-ID")
		assert.NotEmpty(t, requestID)
	})

	t.Run("uses existing request ID from header", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)
		existingID := "existing-request-id-123"
		r.Header.Set("X-Request-ID", existingID)

		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		requestID := w.Header().Get("X-Request-ID")
		assert.Equal(t, existingID, requestID)
	})

	t.Run("adds request ID to context", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/test", nil)

		var capturedRequestID string
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestID := r.Context().Value("request_id")
			if requestID != nil {
				capturedRequestID = requestID.(string)
			}
			w.WriteHeader(http.StatusOK)
		})

		middleware := server.requestIDMiddleware(handler)
		middleware.ServeHTTP(w, r)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NotEmpty(t, capturedRequestID)
	})
}

// Test getClientIP
func TestGetClientIP(t *testing.T) {
	tests := []struct {
		name           string
		xForwardedFor  string
		xRealIP        string
		remoteAddr     string
		expectedIP     string
	}{
		{
			name:       "X-Forwarded-For header",
			xForwardedFor: "192.168.1.1, 10.0.0.1",
			remoteAddr: "127.0.0.1:12345",
			expectedIP: "192.168.1.1",
		},
		{
			name:       "X-Real-IP header",
			xRealIP:    "192.168.1.2",
			remoteAddr: "127.0.0.1:12345",
			expectedIP: "192.168.1.2",
		},
		{
			name:       "Remote address",
			remoteAddr: "192.168.1.3:12345",
			expectedIP: "192.168.1.3",
		},
		{
			name:       "X-Forwarded-For takes precedence over X-Real-IP",
			xForwardedFor: "192.168.1.1",
			xRealIP:    "192.168.1.2",
			remoteAddr: "127.0.0.1:12345",
			expectedIP: "192.168.1.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/test", nil)
			if tt.xForwardedFor != "" {
				r.Header.Set("X-Forwarded-For", tt.xForwardedFor)
			}
			if tt.xRealIP != "" {
				r.Header.Set("X-Real-IP", tt.xRealIP)
			}
			r.RemoteAddr = tt.remoteAddr

			ip := getClientIP(r)
			assert.Equal(t, tt.expectedIP, ip)
		})
	}
}

// Test generateRequestID
func TestGenerateRequestID(t *testing.T) {
	ids := make(map[string]bool)

	// Generate multiple IDs and ensure they're unique
	for i := 0; i < 100; i++ {
		id := generateRequestID()
		assert.NotEmpty(t, id)

		// Check uniqueness
		if ids[id] {
			t.Errorf("Generated duplicate request ID: %s", id)
		}
		ids[id] = true
	}

	// Should have generated 100 unique IDs
	assert.Equal(t, 100, len(ids))
}

// Test responseWriter
func TestResponseWriter(t *testing.T) {
	t.Run("WriteHeader sets status code", func(t *testing.T) {
		underlying := httptest.NewRecorder()
		rw := &responseWriter{
			ResponseWriter: underlying,
			statusCode:     http.StatusOK,
		}

		rw.WriteHeader(http.StatusCreated)

		assert.Equal(t, http.StatusCreated, rw.statusCode)
		assert.Equal(t, http.StatusCreated, underlying.Code)
	})

	t.Run("default status code is 200", func(t *testing.T) {
		underlying := httptest.NewRecorder()
		rw := &responseWriter{
			ResponseWriter: underlying,
			statusCode:     http.StatusOK,
		}

		assert.Equal(t, http.StatusOK, rw.statusCode)
	})
}
