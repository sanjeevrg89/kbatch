package rbac

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/sirupsen/logrus"
)

// ============================================================================
// AUTHENTICATION MIDDLEWARE
// ============================================================================

// AuthMiddleware extracts and validates authentication credentials
type AuthMiddleware struct {
	authorizer     *Authorizer
	jwtSecret      []byte
	jwtIssuer      string
	jwtAudience    string
	apiKeyValidator APIKeyValidator
	logger         *logrus.Logger
}

// APIKeyValidator validates API keys
type APIKeyValidator interface {
	ValidateAPIKey(ctx context.Context, key string) (*User, error)
}

// JWTClaims represents JWT token claims
type JWTClaims struct {
	UserID   string   `json:"user_id"`
	Username string   `json:"username"`
	Email    string   `json:"email,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	jwt.RegisteredClaims
}

// AuthMiddlewareConfig represents the configuration for auth middleware
type AuthMiddlewareConfig struct {
	JWTSecret          string
	JWTIssuer          string
	JWTAudience        string
	APIKeyValidator    APIKeyValidator
	EnableJWT          bool
	EnableAPIKey       bool
	EnableAnonymous    bool
	DefaultAnonymousRole string
	TokenHeader        string
	TokenCookie        string
}

// DefaultAuthMiddlewareConfig returns the default configuration
func DefaultAuthMiddlewareConfig() *AuthMiddlewareConfig {
	return &AuthMiddlewareConfig{
		EnableJWT:          true,
		EnableAPIKey:       true,
		EnableAnonymous:    false,
		DefaultAnonymousRole: "",
		TokenHeader:        "Authorization",
		TokenCookie:        "token",
	}
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware(authorizer *Authorizer, config *AuthMiddlewareConfig) *AuthMiddleware {
	if config == nil {
		config = DefaultAuthMiddlewareConfig()
	}

	return &AuthMiddleware{
		authorizer:     authorizer,
		jwtSecret:      []byte(config.JWTSecret),
		jwtIssuer:      config.JWTIssuer,
		jwtAudience:    config.JWTAudience,
		apiKeyValidator: config.APIKeyValidator,
		logger:         logrus.New(),
	}
}

// Authenticate creates an HTTP middleware that authenticates requests
func (am *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		var user *User
		var err error

		// Try JWT authentication
		if am.jwtSecret != nil {
			user, err = am.authenticateJWT(ctx, r)
			if err == nil && user != nil {
				am.setContextUser(ctx, user, r)
				next.ServeHTTP(w, r)
				return
			}
		}

		// Try API key authentication
		if am.apiKeyValidator != nil {
			user, err = am.authenticateAPIKey(ctx, r)
			if err == nil && user != nil {
				am.setContextUser(ctx, user, r)
				next.ServeHTTP(w, r)
				return
			}
		}

		// Return unauthorized if no authentication succeeded
		am.respondUnauthorized(w, r, "invalid or missing authentication credentials")
	})
}

// authenticateJWT authenticates using JWT token
func (am *AuthMiddleware) authenticateJWT(ctx context.Context, r *http.Request) (*User, error) {
	token, err := am.extractToken(r)
	if err != nil {
		return nil, err
	}

	parsedToken, err := jwt.ParseWithClaims(token, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return am.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := parsedToken.Claims.(*JWTClaims)
	if !ok || !parsedToken.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	// Validate issuer and audience
	if am.jwtIssuer != "" && claims.Issuer != am.jwtIssuer {
		return nil, fmt.Errorf("invalid token issuer")
	}
	if am.jwtAudience != "" {
		validAudience := false
		for _, aud := range claims.Audience {
			if aud == am.jwtAudience {
				validAudience = true
				break
			}
		}
		if !validAudience {
			return nil, fmt.Errorf("invalid token audience")
		}
	}

	// Create user from claims
	user := &User{
		ID:       claims.UserID,
		Username: claims.Username,
		Roles:    claims.Roles,
		Groups:   claims.Groups,
	}

	if claims.Email != "" {
		user.Email = claims.Email
	}

	return user, nil
}

// authenticateAPIKey authenticates using API key
func (am *AuthMiddleware) authenticateAPIKey(ctx context.Context, r *http.Request) (*User, error) {
	apiKey := am.extractAPIKey(r)
	if apiKey == "" {
		return nil, fmt.Errorf("no API key provided")
	}

	return am.apiKeyValidator.ValidateAPIKey(ctx, apiKey)
}

// extractToken extracts the JWT token from the request
func (am *AuthMiddleware) extractToken(r *http.Request) (string, error) {
	// Try Authorization header first
	authHeader := r.Header.Get("Authorization")
	if authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
			return parts[1], nil
		}
	}

	// Try cookie
	if cookie, err := r.Cookie("token"); err == nil {
		return cookie.Value, nil
	}

	// Try query parameter (not recommended but sometimes needed)
	if token := r.URL.Query().Get("token"); token != "" {
		return token, nil
	}

	return "", fmt.Errorf("no token found")
}

// extractAPIKey extracts the API key from the request
func (am *AuthMiddleware) extractAPIKey(r *http.Request) string {
	// Try X-API-Key header
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		return apiKey
	}

	// Try Authorization header
	if authHeader := r.Header.Get("Authorization"); authHeader != "" {
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.ToLower(parts[0]) == "apikey" {
			return parts[1]
		}
	}

	return ""
}

// setContextUser sets the user in the request context and adds request metadata
func (am *AuthMiddleware) setContextUser(ctx context.Context, user *User, r *http.Request) {
	ctx = ContextWithUserID(ctx, user.ID)
	ctx = ContextWithIPAddress(ctx, am.getClientIP(r))
	ctx = ContextWithUserAgent(ctx, r.Header.Get("User-Agent"))
	ctx = ContextWithRequestID(ctx, am.getRequestID(r))
	*r = *r.WithContext(ctx)
}

// getClientIP extracts the client IP address
func (am *AuthMiddleware) getClientIP(r *http.Request) string {
	// Try X-Forwarded-For header
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		// Take the first IP
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return xff
	}

	// Try X-Real-IP header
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

// getRequestID extracts or generates a request ID
func (am *AuthMiddleware) getRequestID(r *http.Request) string {
	// Try X-Request-ID header
	if reqID := r.Header.Get("X-Request-ID"); reqID != "" {
		return reqID
	}

	// Generate a new request ID
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// respondUnauthorized sends an unauthorized response
func (am *AuthMiddleware) respondUnauthorized(w http.ResponseWriter, r *http.Request, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", `Bearer realm="quantumhpc"`)
	w.WriteHeader(http.StatusUnauthorized)

	response := map[string]interface{}{
		"error":     "unauthorized",
		"message":   message,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"path":      r.URL.Path,
	}

	json.NewEncoder(w).Encode(response)
}

// ============================================================================
// AUTHORIZATION MIDDLEWARE
// ============================================================================

// RequirePermission creates an authorization middleware that requires a specific permission
func RequirePermission(authorizer *Authorizer, resource Resource, action Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			// Get user from context
			userID := GetUserIDFromContext(ctx)
			if userID == "" {
				respondForbidden(w, r, "no user in context")
				return
			}

			// Get user details (in a real implementation, you'd load from database)
			// For now, create a minimal user
			user := &User{
				ID: userID,
			}

			// Extract request metadata
			resourceID := extractResourceID(r)
			namespace := extractNamespace(r)
			clusterID := extractClusterID(r)

			// Create authorization request
			authReq := &AuthorizationRequest{
				User:       user,
				Action:     action,
				Resource:   resource,
				ResourceID: resourceID,
				Namespace:  namespace,
				ClusterID:  clusterID,
				Labels:     extractLabels(r),
				Context:    ctx,
			}

			// Check authorization
			result := authorizer.Authorize(ctx, authReq)
			if !result.IsAllowed() {
				respondForbidden(w, r, result.Reason)
				return
			}

			// Authorized, proceed to next handler
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRole creates a middleware that requires a specific role
func RequireRole(authorizer *Authorizer, roleName string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			userID := GetUserIDFromContext(ctx)
			if userID == "" {
				respondForbidden(w, r, "no user in context")
				return
			}

			// Load user and check role
			// In a real implementation, you'd load from database
			user := &User{
				ID:     userID,
				Roles:  []string{}, // Would be loaded from DB
			}

			if !authorizer.HasRole(user, roleName) {
				respondForbidden(w, r, fmt.Sprintf("requires role: %s", roleName))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireAdmin creates a middleware that requires admin role
func RequireAdmin(authorizer *Authorizer) func(http.Handler) http.Handler {
	return RequireRole(authorizer, RoleAdmin)
}

// Extractor functions for request metadata
type Extractor func(r *http.Request) string

// extractResourceID extracts the resource ID from the request
func extractResourceID(r *http.Request) string {
	// Try URL parameter
	if id := r.URL.Query().Get("id"); id != "" {
		return id
	}

	// Try path parameter (e.g., /jobs/{id})
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 1 {
		return parts[len(parts)-1]
	}

	return ""
}

// extractNamespace extracts the namespace from the request
func extractNamespace(r *http.Request) string {
	if ns := r.URL.Query().Get("namespace"); ns != "" {
		return ns
	}
	if ns := r.Header.Get("X-Namespace"); ns != "" {
		return ns
	}
	return "default"
}

// extractClusterID extracts the cluster ID from the request
func extractClusterID(r *http.Request) string {
	if cluster := r.URL.Query().Get("cluster"); cluster != "" {
		return cluster
	}
	if cluster := r.Header.Get("X-Cluster-ID"); cluster != "" {
		return cluster
	}
	return ""
}

// extractLabels extracts labels from the request
func extractLabels(r *http.Request) map[string]string {
	labels := make(map[string]string)

	// Try query parameters
	for key, values := range r.URL.Query() {
		if strings.HasPrefix(key, "label.") {
			labelKey := strings.TrimPrefix(key, "label.")
			if len(values) > 0 {
				labels[labelKey] = values[0]
			}
		}
	}

	// Try header
	if headerLabels := r.Header.Get("X-Resource-Labels"); headerLabels != "" {
		// Parse JSON labels from header
		var parsedLabels map[string]string
		if err := json.Unmarshal([]byte(headerLabels), &parsedLabels); err == nil {
			for k, v := range parsedLabels {
				labels[k] = v
			}
		}
	}

	return labels
}

// respondForbidden sends a forbidden response
func respondForbidden(w http.ResponseWriter, r *http.Request, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)

	response := map[string]interface{}{
		"error":     "forbidden",
		"message":   reason,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"path":      r.URL.Path,
	}

	json.NewEncoder(w).Encode(response)
}

// ============================================================================
// AUDIT MIDDLEWARE
// ============================================================================

// AuditMiddleware logs all requests to the audit log
type AuditMiddleware struct {
	authorizer   *Authorizer
	logger       *logrus.Logger
	logRequestBody bool
	logResponseBody bool
}

// AuditMiddlewareConfig represents the configuration for audit middleware
type AuditMiddlewareConfig struct {
	LogRequestBody  bool
	LogResponseBody bool
	SensitivePaths  []string
	SkipPaths       []string
}

// DefaultAuditMiddlewareConfig returns the default configuration
func DefaultAuditMiddlewareConfig() *AuditMiddlewareConfig {
	return &AuditMiddlewareConfig{
		LogRequestBody:  false,
		LogResponseBody: false,
		SensitivePaths: []string{
			"/login",
			"/register",
			"/api-keys",
		},
		SkipPaths: []string{
			"/health",
			"/metrics",
			"/ready",
		},
	}
}

// NewAuditMiddleware creates a new audit middleware
func NewAuditMiddleware(authorizer *Authorizer, config *AuditMiddlewareConfig) *AuditMiddleware {
	if config == nil {
		config = DefaultAuditMiddlewareConfig()
	}

	return &AuditMiddleware{
		authorizer:     authorizer,
		logger:         logrus.New(),
		logRequestBody: config.LogRequestBody,
		logResponseBody: config.LogResponseBody,
	}
}

// Handler creates an HTTP middleware that logs all requests
func (am *AuditMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ctx := r.Context()

		// Create response writer wrapper to capture status code
		wrapped := &responseWriter{ResponseWriter: w, status: http.StatusOK}

		// Call next handler
		next.ServeHTTP(wrapped, r)

		// Log after request completes
		duration := time.Since(start)

		fields := logrus.Fields{
			"method":     r.Method,
			"path":       r.URL.Path,
			"status":     wrapped.status,
			"duration":   duration.String(),
			"ip":         getClientIP(r),
			"user_agent": r.UserAgent(),
			"request_id": getRequestID(ctx),
		}

		if userID := GetUserIDFromContext(ctx); userID != "" {
			fields["user_id"] = userID
		}

		am.logger.WithFields(fields).Info("request completed")
	})
}

// getClientIP is a helper to get client IP
func getClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if idx := strings.Index(xff, ","); idx != -1 {
			return strings.TrimSpace(xff[:idx])
		}
		return xff
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	return ip
}

// responseWriter wraps http.ResponseWriter to capture status code
type responseWriter struct {
	http.ResponseWriter
	status int
}

func (w *responseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// ============================================================================
// CONTEXT MIDDLEWARE
// ============================================================================

// ContextMiddleware adds common context values to the request
type ContextMiddleware struct {
	logger *logrus.Logger
}

// NewContextMiddleware creates a new context middleware
func NewContextMiddleware() *ContextMiddleware {
	return &ContextMiddleware{
		logger: logrus.New(),
	}
}

// Handler creates an HTTP middleware that adds context
func (cm *ContextMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// Add request ID if not present
		requestID := getRequestID(ctx)
		if requestID == "" {
			requestID = cm.generateRequestID()
			ctx = ContextWithRequestID(ctx, requestID)
		}

		// Add request ID to response header
		w.Header().Set("X-Request-ID", requestID)

		// Add IP address if not present
		ip := getIPAddress(ctx)
		if ip == "" {
			ip = cm.getClientIP(r)
			ctx = ContextWithIPAddress(ctx, ip)
		}

		// Add user agent if not present
		ua := getUserAgent(ctx)
		if ua == "" {
			ua = r.UserAgent()
			ctx = ContextWithUserAgent(ctx, ua)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// generateRequestID generates a unique request ID
func (cm *ContextMiddleware) generateRequestID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), time.Now().Unix())
}

// getClientIP extracts the client IP address
func (cm *ContextMiddleware) getClientIP(r *http.Request) string {
	return getClientIP(r)
}

// ============================================================================
// HELPER FUNCTIONS
// ============================================================================

// Chain chains multiple middleware together
func Chain(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(handler http.Handler) http.Handler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			handler = middlewares[i](handler)
		}
		return handler
	}
}

// CombineAuthz combines multiple authorization middlewares
// The request is allowed if any of the middlewares allows it
func CombineAuthz(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Try each middleware
			for _, mw := range middlewares {
				// Create a response writer to capture the response
				recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}

				// Call the middleware
				mw(http.HandlerFunc(func(w2 http.ResponseWriter, r2 *http.Request) {
					// If we get here, the middleware allowed the request
					next.ServeHTTP(w, r)
				})).ServeHTTP(recorder, r)

				// If status is not forbidden, the request was allowed
				if recorder.status != http.StatusForbidden {
					return
				}
			}

			// All middlewares denied the request
			respondForbidden(w, r, "all authorization checks failed")
		})
	}
}

// responseRecorder captures the response status
type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(status int) {
	r.status = status
}
