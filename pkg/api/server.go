package api

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"golang.org/x/time/rate"
)

// ============================================
// Server Configuration
// ============================================

// ServerConfig represents the HTTP server configuration
type ServerConfig struct {
	// Server settings
	Host           string
	Port           int
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	IdleTimeout    time.Duration
	MaxHeaderBytes int

	// TLS settings
	EnableTLS  bool
	CertFile   string
	KeyFile    string

	// Middleware settings
	EnableCORS    bool
	CORSConfig    *CORSConfig
	EnableMetrics bool
	EnableLogging bool

	// Authentication
	AuthConfig *AuthConfig

	// Rate limiting (global)
	GlobalRateLimit rate.Limit
	GlobalBurst     int

	// Timeouts
	ShutdownTimeout time.Duration
}

// DefaultServerConfig returns default server configuration
func DefaultServerConfig() *ServerConfig {
	return &ServerConfig{
		Host:            "0.0.0.0",
		Port:            8080,
		ReadTimeout:     30 * time.Second,
		WriteTimeout:    30 * time.Second,
		IdleTimeout:     120 * time.Second,
		MaxHeaderBytes:  1 << 20, // 1 MB
		EnableTLS:       false,
		EnableCORS:      true,
		CORSConfig:      DefaultCORSConfig(),
		EnableMetrics:   true,
		EnableLogging:   true,
		GlobalRateLimit: 1000, // 1000 req/s globally
		GlobalBurst:     2000,
		ShutdownTimeout: 30 * time.Second,
	}
}

// ============================================
// HTTP Server
// ============================================

// Server represents the HTTP server
type Server struct {
	config     *ServerConfig
	httpServer *http.Server
	handler    *APIHandler
	auth       *AuthMiddleware
	logger     *slog.Logger
	limiter    *rate.Limiter
}

// NewServer creates a new HTTP server
func NewServer(config *ServerConfig, handler *APIHandler) *Server {
	if config == nil {
		config = DefaultServerConfig()
	}

	// Create logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	// Create rate limiter
	limiter := rate.NewLimiter(config.GlobalRateLimit, config.GlobalBurst)

	// Create auth middleware
	var auth *AuthMiddleware
	if config.AuthConfig != nil {
		auth = NewAuthMiddleware(config.AuthConfig)
	}

	return &Server{
		config:  config,
		handler: handler,
		auth:    auth,
		logger:  logger,
		limiter: limiter,
	}
}

// Start starts the HTTP server
func (s *Server) Start() error {
	// Build middleware chain and routes
	mux := s.buildRoutes()

	// Create HTTP server
	addr := fmt.Sprintf("%s:%d", s.config.Host, s.config.Port)
	s.httpServer = &http.Server{
		Addr:           addr,
		Handler:        mux,
		ReadTimeout:    s.config.ReadTimeout,
		WriteTimeout:   s.config.WriteTimeout,
		IdleTimeout:    s.config.IdleTimeout,
		MaxHeaderBytes: s.config.MaxHeaderBytes,
	}

	// Start server
	s.logger.Info("Starting API server", "addr", addr, "tls", s.config.EnableTLS)

	var err error
	if s.config.EnableTLS {
		err = s.httpServer.ListenAndServeTLS(s.config.CertFile, s.config.KeyFile)
	} else {
		err = s.httpServer.ListenAndServe()
	}

	if err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("server error: %w", err)
	}

	return nil
}

// Shutdown gracefully shuts down the server
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down API server")
	return s.httpServer.Shutdown(ctx)
}

// StartWithGracefulShutdown starts the server and handles graceful shutdown
func (s *Server) StartWithGracefulShutdown() error {
	// Start server in goroutine
	errChan := make(chan error, 1)
	go func() {
		errChan <- s.Start()
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errChan:
		return err
	case sig := <-sigChan:
		s.logger.Info("Received signal", "signal", sig)

		// Create shutdown context
		ctx, cancel := context.WithTimeout(context.Background(), s.config.ShutdownTimeout)
		defer cancel()

		// Shutdown server
		return s.Shutdown(ctx)
	}
}

// ============================================
// Routes
// ============================================

func (s *Server) buildRoutes() http.Handler {
	mux := http.NewServeMux()

	// Health check endpoints (no auth)
	mux.HandleFunc("/v1/health", s.handler.HealthCheck)
	mux.HandleFunc("/health", s.handler.HealthCheck)
	mux.HandleFunc("/healthz", s.handler.HealthCheck)
	mux.HandleFunc("/readyz", s.handler.ReadinessCheck)
	mux.HandleFunc("/livez", s.handler.LivenessCheck)

	// Metrics (no auth)
	if s.config.EnableMetrics {
		mux.Handle("/metrics", promhttp.Handler())
		mux.Handle("/v1/metrics", promhttp.Handler())
	}

	// API endpoints (with auth)
	apiMux := http.NewServeMux()

	// Job endpoints
	apiMux.HandleFunc("/v1/jobs", s.routeJobs)
	apiMux.HandleFunc("/v1/jobs/", s.routeJobByID)

	// Pricing endpoints
	apiMux.HandleFunc("/v1/clouds/pricing", s.handler.GetCloudPricing)

	// Apply middleware chain
	var handler http.Handler = apiMux

	// Authentication
	if s.auth != nil {
		handler = s.auth.Authenticate(handler)
	}

	// Rate limiting
	handler = s.rateLimitMiddleware(handler)

	// Logging
	if s.config.EnableLogging {
		handler = s.loggingMiddleware(handler)
	}

	// Metrics
	if s.config.EnableMetrics {
		handler = s.metricsMiddleware(handler)
	}

	// Recovery (panic handler)
	handler = s.recoveryMiddleware(handler)

	// CORS
	if s.config.EnableCORS {
		handler = CORSMiddleware(s.config.CORSConfig)(handler)
	}

	// Request ID
	handler = s.requestIDMiddleware(handler)

	// Mount authenticated API
	mux.Handle("/v1/", handler)

	return mux
}

// routeJobs routes /v1/jobs endpoint
func (s *Server) routeJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handler.ListJobs(w, r)
	case http.MethodPost:
		s.handler.SubmitJob(w, r)
	default:
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/method-not-allowed",
			Title:  "Method Not Allowed",
			Status: http.StatusMethodNotAllowed,
			Detail: fmt.Sprintf("Method %s not allowed", r.Method),
		})
	}
}

// routeJobByID routes /v1/jobs/{id} endpoints
func (s *Server) routeJobByID(w http.ResponseWriter, r *http.Request) {
	// Extract job ID from path
	path := strings.TrimPrefix(r.URL.Path, "/v1/jobs/")
	parts := strings.Split(path, "/")
	jobID := parts[0]

	if jobID == "" {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/invalid-request",
			Title:  "Invalid Request",
			Status: http.StatusBadRequest,
			Detail: "Job ID is required",
		})
		return
	}

	// Route based on path
	if len(parts) == 1 {
		// /v1/jobs/{id}
		switch r.Method {
		case http.MethodGet:
			s.handler.GetJob(w, r, jobID)
		case http.MethodDelete:
			s.handler.CancelJob(w, r, jobID)
		default:
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/method-not-allowed",
				Title:  "Method Not Allowed",
				Status: http.StatusMethodNotAllowed,
				Detail: fmt.Sprintf("Method %s not allowed", r.Method),
			})
		}
	} else if len(parts) == 2 && parts[1] == "logs" {
		// /v1/jobs/{id}/logs
		if r.Method == http.MethodGet {
			s.handler.GetJobLogs(w, r, jobID)
		} else {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/method-not-allowed",
				Title:  "Method Not Allowed",
				Status: http.StatusMethodNotAllowed,
				Detail: fmt.Sprintf("Method %s not allowed", r.Method),
			})
		}
	} else {
		respondError(w, ErrorResponse{
			Type:   "https://quantumhpc.io/errors/not-found",
			Title:  "Not Found",
			Status: http.StatusNotFound,
			Detail: "Endpoint not found",
		})
	}
}

// ============================================
// Middleware
// ============================================

// loggingMiddleware logs HTTP requests
func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Wrap response writer to capture status code
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		// Process request
		next.ServeHTTP(wrapped, r)

		// Log request
		duration := time.Since(start)
		s.logger.Info("HTTP request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", wrapped.statusCode,
			"duration_ms", duration.Milliseconds(),
			"remote_addr", getClientIP(r),
			"user_agent", r.UserAgent(),
		)
	})
}

// metricsMiddleware records Prometheus metrics
func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		duration := time.Since(start).Seconds()

		// Normalize path to avoid cardinality explosion from dynamic segments
		normalizedPath := normalizePath(r.URL.Path)

		// Record metrics
		httpRequestsTotal.WithLabelValues(r.Method, normalizedPath, fmt.Sprintf("%d", wrapped.statusCode)).Inc()
		httpRequestDuration.WithLabelValues(r.Method, normalizedPath).Observe(duration)
	})
}

// normalizePath normalizes URL paths to templated routes to prevent cardinality explosion
// e.g., /v1/jobs/abc123 -> /v1/jobs/{id}
//       /v1/jobs/abc123/logs -> /v1/jobs/{id}/logs
func normalizePath(path string) string {
	// Handle known API routes with dynamic segments
	if strings.HasPrefix(path, "/v1/jobs/") {
		remainder := strings.TrimPrefix(path, "/v1/jobs/")
		if remainder == "" {
			return "/v1/jobs"
		}
		parts := strings.Split(remainder, "/")
		if len(parts) == 1 {
			return "/v1/jobs/{id}"
		}
		if len(parts) == 2 && parts[1] == "logs" {
			return "/v1/jobs/{id}/logs"
		}
		return "/v1/jobs/{id}/{action}"
	}

	// Handle metrics, health endpoints (no dynamic segments)
	knownPaths := []string{
		"/v1/health", "/health", "/healthz", "/readyz", "/livez",
		"/metrics", "/v1/metrics", "/v1/jobs", "/v1/clouds/pricing",
	}
	for _, known := range knownPaths {
		if path == known {
			return path
		}
	}

	// For unknown paths, return a generic template to avoid unbounded cardinality
	if strings.HasPrefix(path, "/v1/") {
		return "/v1/{unknown}"
	}
	return "/{unknown}"
}

// recoveryMiddleware recovers from panics
func (s *Server) recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				s.logger.Error("Panic recovered",
					"error", err,
					"method", r.Method,
					"path", r.URL.Path,
				)

				respondError(w, ErrorResponse{
					Type:   "https://quantumhpc.io/errors/internal-error",
					Title:  "Internal Server Error",
					Status: http.StatusInternalServerError,
					Detail: "An unexpected error occurred",
				})
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// rateLimitMiddleware applies global rate limiting
func (s *Server) rateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.limiter.Allow() {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/rate-limit-exceeded",
				Title:  "Too Many Requests",
				Status: http.StatusTooManyRequests,
				Detail: "Global rate limit exceeded. Please try again later.",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

// requestIDMiddleware adds a request ID to each request
func (s *Server) requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = generateRequestID()
		}

		w.Header().Set("X-Request-ID", requestID)
		ctx := context.WithValue(r.Context(), "request_id", requestID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ============================================
// Prometheus Metrics
// ============================================

var (
	httpRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "quantumhpc_api_http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "quantumhpc_api_http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)

	jobsSubmitted = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "quantumhpc_api_jobs_submitted_total",
			Help: "Total number of jobs submitted",
		},
	)

	jobsCancelled = promauto.NewCounter(
		prometheus.CounterOpts{
			Name: "quantumhpc_api_jobs_cancelled_total",
			Help: "Total number of jobs cancelled",
		},
	)
)

// ============================================
// Helper Types & Functions
// ============================================

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// getClientIP gets the real client IP address
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Fall back to remote address
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

// generateRequestID generates a unique request ID
func generateRequestID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), os.Getpid())
}
