package audit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
)

// Middleware provides HTTP middleware for audit logging
type Middleware struct {
	logger      Logger
	zapLogger   *zap.Logger
	excludePaths []string
	excludeMethods []string
}

// NewMiddleware creates a new audit middleware
func NewMiddleware(logger Logger, zapLogger *zap.Logger) *Middleware {
	return &Middleware{
		logger:    logger,
		zapLogger: zapLogger,
		excludePaths: []string{
			"/health",
			"/ready",
			"/metrics",
			"/favicon.ico",
		},
		excludeMethods: []string{
			http.MethodGet,
			http.MethodHead,
			http.MethodOptions,
		},
	}
}

// WithExcludePaths sets paths to exclude from logging
func (m *Middleware) WithExcludePaths(paths []string) *Middleware {
	m.excludePaths = paths
	return m
}

// WithExcludeMethods sets methods to exclude from logging
func (m *Middleware) WithExcludeMethods(methods []string) *Middleware {
	m.excludeMethods = methods
	return m
}

// Handler returns the HTTP middleware handler
func (m *Middleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startTime := time.Now()

		// Extract and set request ID BEFORE exclusion check
		// This ensures X-Request-ID is always set for tracing
		requestID := r.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// Add request ID to context
		ctx := context.WithValue(r.Context(), "request_id", requestID)
		r = r.WithContext(ctx)

		// Add request ID to response headers (always, even for excluded requests)
		w.Header().Set("X-Request-ID", requestID)

		// Check if path should be excluded from logging
		if m.shouldExclude(r) {
			next.ServeHTTP(w, r)
			return
		}

		// Create response writer wrapper for audit logging
		wrapped := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		// Read request body
		var bodyBytes []byte
		if r.Body != nil && r.Body != http.NoBody {
			bodyBytes, _ = io.ReadAll(r.Body)
			r.Body.Close()
			r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		}

		// Extract user info from context
		userID, username := m.extractUserInfo(r)

		// Process request
		next.ServeHTTP(wrapped, r)

		// Calculate duration
		duration := time.Since(startTime)

		// Create audit event
		event := &AuditEvent{
			ID:          uuid.New().String(),
			Timestamp:   time.Now().UTC(),
			EventType:   APICall,
			Severity:    m.getSeverity(wrapped.statusCode),
			Result:      m.getResult(wrapped.statusCode),
			UserID:      userID,
			Username:    username,
			IPAddress:   m.getClientIP(r),
			UserAgent:   r.UserAgent(),
			RequestID:   requestID,
			Message:     fmt.Sprintf("%s %s", r.Method, r.URL.Path),
			Metadata: map[string]string{
				"method":           r.Method,
				"path":             r.URL.Path,
				"query":            r.URL.RawQuery,
				"status_code":      string(rune(wrapped.statusCode)),
				"response_size":    string(rune(wrapped.size)),
				"referer":          r.Referer(),
				"protocol":         r.Proto,
			},
			Duration:    duration,
			Action:      r.Method,
			ResourceID:  r.URL.Path,
			ResourceType: "api_endpoint",
		}

		// Add request body if present and not too large
		if len(bodyBytes) > 0 && len(bodyBytes) < 10240 {
			// Try to parse as JSON, otherwise store as string
			var jsonBody map[string]interface{}
			if err := json.Unmarshal(bodyBytes, &jsonBody); err == nil {
				event.Details = jsonBody
			} else {
				event.Details = map[string]interface{}{
					"body": string(bodyBytes),
				}
			}
		}

		// Log async to avoid blocking response
		go func() {
			if err := m.logger.LogEvent(context.Background(), event); err != nil {
				m.zapLogger.Error("Failed to log audit event",
					zap.Error(err),
					zap.String("request_id", requestID))
			}
		}()
	})
}

// shouldExclude checks if a request should be excluded from logging
func (m *Middleware) shouldExclude(r *http.Request) bool {
	// Check path exclusions
	for _, path := range m.excludePaths {
		if strings.HasPrefix(r.URL.Path, path) {
			return true
		}
	}

	// Check method exclusions
	for _, method := range m.excludeMethods {
		if r.Method == method {
			return true
		}
	}

	return false
}

// extractUserInfo extracts user information from the request context
func (m *Middleware) extractUserInfo(r *http.Request) (userID, username string) {
	// Try to get from context (set by auth middleware)
	if ctxUserID := r.Context().Value("user_id"); ctxUserID != nil {
		if uid, ok := ctxUserID.(string); ok {
			userID = uid
		}
	}
	if ctxUsername := r.Context().Value("username"); ctxUsername != nil {
		if uname, ok := ctxUsername.(string); ok {
			username = uname
		}
	}

	// Try to get from JWT token
	if userID == "" {
		if authHeader := r.Header.Get("Authorization"); authHeader != "" {
			if strings.HasPrefix(authHeader, "Bearer ") {
				// Token parsing would be done by auth middleware
				// This is a placeholder for JWT extraction
				token := strings.TrimPrefix(authHeader, "Bearer ")
				if claims, err := m.parseJWTClaims(token); err == nil {
					userID = claims["sub"].(string)
					if usernameClaim, ok := claims["username"].(string); ok {
						username = usernameClaim
					} else if nameClaim, ok := claims["name"].(string); ok {
						username = nameClaim
					}
				}
			}
		}
	}

	return userID, username
}

// parseJWTClaims parses JWT token claims (placeholder implementation)
func (m *Middleware) parseJWTClaims(token string) (map[string]interface{}, error) {
	// This is a placeholder - in production, use a proper JWT library
	// like github.com/golang-jwt/jwt
	return map[string]interface{}{
		"sub":      "user-123",
		"username": "testuser",
	}, nil
}

// getClientIP extracts the client IP address from the request
func (m *Middleware) getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if ips := strings.Split(xff, ","); len(ips) > 0 {
			if ip := strings.TrimSpace(ips[0]); ip != "" {
				return ip
			}
		}
	}

	// Check X-Real-IP header
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}

	// Fall back to RemoteAddr
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// getSeverity determines the severity based on status code
func (m *Middleware) getSeverity(statusCode int) EventSeverity {
	switch {
	case statusCode >= 500:
		return SeverityError
	case statusCode >= 400:
		return SeverityWarning
	case statusCode >= 200 && statusCode < 300:
		return SeverityInfo
	default:
		return SeverityInfo
	}
}

// getResult determines the result based on status code
func (m *Middleware) getResult(statusCode int) EventResult {
	switch {
	case statusCode >= 200 && statusCode < 300:
		return ResultSuccess
	case statusCode >= 400 && statusCode < 500:
		return ResultFailure
	case statusCode >= 500:
		return ResultFailure
	default:
		return ResultPending
	}
}

// responseWriter wraps http.ResponseWriter to capture status code and size
type responseWriter struct {
	http.ResponseWriter
	statusCode int
	size       int
}

// WriteHeader captures the status code
func (rw *responseWriter) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}

// Write captures the response size
func (rw *responseWriter) Write(b []byte) (int, error) {
	size, err := rw.ResponseWriter.Write(b)
	rw.size += size
	return size, err
}

// Hijack implements http.Hijacker for websocket support
func (rw *responseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := rw.ResponseWriter.(http.Hijacker); ok {
		return hj.Hijack()
	}
	return nil, nil, fmt.Errorf("ResponseWriter does not implement http.Hijacker")
}

// Push implements http.Pusher for HTTP/2 support
func (rw *responseWriter) Push(target string, opts *http.PushOptions) error {
	if pusher, ok := rw.ResponseWriter.(http.Pusher); ok {
		return pusher.Push(target, opts)
	}
	return fmt.Errorf("ResponseWriter does not implement http.Pusher")
}

// ReadFrom implements io.ReaderFrom for optimizations
func (rw *responseWriter) ReadFrom(src io.Reader) (int64, error) {
	if rf, ok := rw.ResponseWriter.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(src)
		rw.size += int(n)
		return n, err
	}
	return io.Copy(rw.ResponseWriter, src)
}

// Flush implements http.Flusher
func (rw *responseWriter) Flush() {
	if flusher, ok := rw.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// AuditMiddleware wraps the middleware for compatibility
type AuditMiddleware struct {
	middleware *Middleware
}

// NewAuditMiddleware creates a new audit middleware wrapper
func NewAuditMiddleware(logger Logger, zapLogger *zap.Logger) *AuditMiddleware {
	return &AuditMiddleware{
		middleware: NewMiddleware(logger, zapLogger),
	}
}

// Handler returns the HTTP handler
func (am *AuditMiddleware) Handler(next http.Handler) http.Handler {
	return am.middleware.Handler(next)
}

// ServeHTTP implements http.Handler interface
func (am *AuditMiddleware) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	am.middleware.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// This is a no-op handler, the actual handling is done by the wrapped handler
	})).ServeHTTP(w, r)
}

// HandlerFunc returns a handler function compatible with standard http handlers
func (am *AuditMiddleware) HandlerFunc(next http.HandlerFunc) http.Handler {
	return am.middleware.Handler(next)
}

// WithConfig returns a new middleware with custom configuration
func (am *AuditMiddleware) WithConfig(excludePaths, excludeMethods []string) *AuditMiddleware {
	am.middleware.WithExcludePaths(excludePaths)
	am.middleware.WithExcludeMethods(excludeMethods)
	return am
}

// AuditHandler is an HTTP handler that logs all requests
type AuditHandler struct {
	handler    http.Handler
	middleware *Middleware
}

// NewAuditHandler creates a new audit handler
func NewAuditHandler(handler http.Handler, logger Logger, zapLogger *zap.Logger) *AuditHandler {
	return &AuditHandler{
		handler:    handler,
		middleware: NewMiddleware(logger, zapLogger),
	}
}

// ServeHTTP implements http.Handler
func (ah *AuditHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ah.middleware.Handler(ah.handler).ServeHTTP(w, r)
}

// Wrap wraps an existing handler with audit logging
func Wrap(handler http.Handler, logger Logger, zapLogger *zap.Logger) http.Handler {
	return NewAuditHandler(handler, logger, zapLogger)
}

// WrapFunc wraps an existing handler function with audit logging
func WrapFunc(fn http.HandlerFunc, logger Logger, zapLogger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wrapped := &responseWriter{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		startTime := time.Now()

		// Call the original handler
		fn(wrapped, r)

		// Log the request
		duration := time.Since(startTime)
		userID, username := extractUserFromContext(r)

		event := &AuditEvent{
			ID:          uuid.New().String(),
			Timestamp:   time.Now().UTC(),
			EventType:   APICall,
			Severity:    getSeverityForStatus(wrapped.statusCode),
			Result:      getResultForStatus(wrapped.statusCode),
			UserID:      userID,
			Username:    username,
			IPAddress:   getClientIP(r),
			UserAgent:   r.UserAgent(),
			Message:     fmt.Sprintf("%s %s", r.Method, r.URL.Path),
			Metadata: map[string]string{
				"method":      r.Method,
				"path":        r.URL.Path,
				"status_code": string(rune(wrapped.statusCode)),
			},
			Duration:     duration,
			Action:       r.Method,
			ResourceType: "api_endpoint",
		}

		// Log async
		go func() {
			_ = logger.LogEvent(context.Background(), event)
		}()
	}
}

// Helper functions for WrapFunc
func extractUserFromContext(r *http.Request) (userID, username string) {
	if uid := r.Context().Value("user_id"); uid != nil {
		if s, ok := uid.(string); ok {
			userID = s
		}
	}
	if uname := r.Context().Value("username"); uname != nil {
		if s, ok := uname.(string); ok {
			username = s
		}
	}
	return
}

func getClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if ips := strings.Split(xff, ","); len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

func getSeverityForStatus(status int) EventSeverity {
	switch {
	case status >= 500:
		return SeverityError
	case status >= 400:
		return SeverityWarning
	default:
		return SeverityInfo
	}
}

func getResultForStatus(status int) EventResult {
	if status >= 200 && status < 300 {
		return ResultSuccess
	}
	return ResultFailure
}
