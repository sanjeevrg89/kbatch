package api

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/time/rate"
)

// ============================================
// Authentication Middleware
// ============================================

// AuthConfig represents authentication configuration
type AuthConfig struct {
	// JWT configuration
	JWTSecret     string
	JWTIssuer     string
	JWTAudience   string
	JWTExpiration time.Duration

	// API key configuration
	APIKeys       map[string]string // key -> username
	RequireAuth   bool

	// Rate limiting
	RateLimit     rate.Limit // requests per second per user
	RateBurst     int        // burst size
}

// JWTClaims represents JWT token claims
type JWTClaims struct {
	UserID   string   `json:"user_id"`
	Username string   `json:"username"`
	Email    string   `json:"email,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	jwt.RegisteredClaims
}

// AuthMiddleware handles authentication
type AuthMiddleware struct {
	config      *AuthConfig
	rateLimiters sync.Map // username -> *rate.Limiter
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware(config *AuthConfig) *AuthMiddleware {
	return &AuthMiddleware{
		config: config,
	}
}

// Authenticate is the main authentication middleware
func (am *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip authentication if not required (for development)
		if !am.config.RequireAuth {
			ctx := context.WithValue(r.Context(), "user", "anonymous")
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}

		// Extract token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/unauthorized",
				Title:  "Unauthorized",
				Status: http.StatusUnauthorized,
				Detail: "Missing Authorization header",
			})
			return
		}

		// Support both "Bearer <token>" and "APIKey <key>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/unauthorized",
				Title:  "Unauthorized",
				Status: http.StatusUnauthorized,
				Detail: "Invalid Authorization header format",
			})
			return
		}

		authType := parts[0]
		authValue := parts[1]

		var username string
		var err error

		switch authType {
		case "Bearer":
			username, err = am.validateJWT(authValue)
		case "APIKey":
			username, err = am.validateAPIKey(authValue)
		default:
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/unauthorized",
				Title:  "Unauthorized",
				Status: http.StatusUnauthorized,
				Detail: fmt.Sprintf("Unsupported authentication type: %s", authType),
			})
			return
		}

		if err != nil {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/unauthorized",
				Title:  "Unauthorized",
				Status: http.StatusUnauthorized,
				Detail: err.Error(),
			})
			return
		}

		// Rate limiting
		if !am.checkRateLimit(username) {
			respondError(w, ErrorResponse{
				Type:   "https://quantumhpc.io/errors/rate-limit-exceeded",
				Title:  "Too Many Requests",
				Status: http.StatusTooManyRequests,
				Detail: "Rate limit exceeded. Please try again later.",
			})
			return
		}

		// Add user to context
		ctx := context.WithValue(r.Context(), "user", username)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// validateJWT validates a JWT token and returns the username
func (am *AuthMiddleware) validateJWT(tokenString string) (string, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(am.config.JWTSecret), nil
	})

	if err != nil {
		return "", fmt.Errorf("invalid token: %w", err)
	}

	claims, ok := token.Claims.(*JWTClaims)
	if !ok || !token.Valid {
		return "", fmt.Errorf("invalid token claims")
	}

	// Validate issuer and audience
	if am.config.JWTIssuer != "" && claims.Issuer != am.config.JWTIssuer {
		return "", fmt.Errorf("invalid token issuer")
	}
	if am.config.JWTAudience != "" && !contains(claims.Audience, am.config.JWTAudience) {
		return "", fmt.Errorf("invalid token audience")
	}

	return claims.Username, nil
}

// validateAPIKey validates an API key and returns the username
func (am *AuthMiddleware) validateAPIKey(key string) (string, error) {
	username, ok := am.config.APIKeys[key]
	if !ok {
		return "", fmt.Errorf("invalid API key")
	}
	return username, nil
}

// checkRateLimit checks if the user has exceeded the rate limit
func (am *AuthMiddleware) checkRateLimit(username string) bool {
	// Get or create rate limiter for this user
	limiterInterface, _ := am.rateLimiters.LoadOrStore(username, rate.NewLimiter(am.config.RateLimit, am.config.RateBurst))
	limiter := limiterInterface.(*rate.Limiter)
	return limiter.Allow()
}

// GenerateJWT generates a JWT token for a user
func (am *AuthMiddleware) GenerateJWT(userID, username, email string, roles []string) (string, error) {
	now := time.Now()
	claims := &JWTClaims{
		UserID:   userID,
		Username: username,
		Email:    email,
		Roles:    roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    am.config.JWTIssuer,
			Audience:  jwt.ClaimStrings{am.config.JWTAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(am.config.JWTExpiration)),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(am.config.JWTSecret))
}

// ============================================
// API Key Management
// ============================================

// APIKeyManager manages API keys
type APIKeyManager struct {
	mu      sync.RWMutex
	keys    map[string]string // key -> username
}

// NewAPIKeyManager creates a new API key manager
func NewAPIKeyManager() *APIKeyManager {
	return &APIKeyManager{
		keys: make(map[string]string),
	}
}

// AddKey adds an API key for a user
func (akm *APIKeyManager) AddKey(key, username string) {
	akm.mu.Lock()
	defer akm.mu.Unlock()
	akm.keys[key] = username
}

// RemoveKey removes an API key
func (akm *APIKeyManager) RemoveKey(key string) {
	akm.mu.Lock()
	defer akm.mu.Unlock()
	delete(akm.keys, key)
}

// ValidateKey validates an API key and returns the username
func (akm *APIKeyManager) ValidateKey(key string) (string, bool) {
	akm.mu.RLock()
	defer akm.mu.RUnlock()
	username, ok := akm.keys[key]
	return username, ok
}

// ============================================
// CORS Middleware
// ============================================

// CORSConfig represents CORS configuration
type CORSConfig struct {
	AllowOrigins     []string
	AllowMethods     []string
	AllowHeaders     []string
	ExposeHeaders    []string
	AllowCredentials bool
	MaxAge           int
}

// DefaultCORSConfig returns default CORS configuration
func DefaultCORSConfig() *CORSConfig {
	return &CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"},
		ExposeHeaders: []string{"X-Request-ID"},
		AllowCredentials: false,
		MaxAge: 3600,
	}
}

// CORSMiddleware handles CORS
func CORSMiddleware(config *CORSConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			// Check if origin is allowed
			hasWildcard := len(config.AllowOrigins) == 1 && config.AllowOrigins[0] == "*"
			if hasWildcard {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if origin != "" && isOriginAllowed(origin, config.AllowOrigins) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			if config.AllowCredentials {
				w.Header().Set("Access-Control-Allow-Credentials", "true")
			}

			// Handle preflight requests
			if r.Method == "OPTIONS" {
				w.Header().Set("Access-Control-Allow-Methods", strings.Join(config.AllowMethods, ", "))
				w.Header().Set("Access-Control-Allow-Headers", strings.Join(config.AllowHeaders, ", "))
				if config.MaxAge > 0 {
					w.Header().Set("Access-Control-Max-Age", fmt.Sprintf("%d", config.MaxAge))
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			// Set expose headers
			if len(config.ExposeHeaders) > 0 {
				w.Header().Set("Access-Control-Expose-Headers", strings.Join(config.ExposeHeaders, ", "))
			}

			next.ServeHTTP(w, r)
		})
	}
}

// ============================================
// Helper Functions
// ============================================

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

func isOriginAllowed(origin string, allowedOrigins []string) bool {
	for _, allowed := range allowedOrigins {
		if allowed == "*" || allowed == origin {
			return true
		}
	}
	return false
}

// SecureCompare performs a constant-time comparison of two strings
func SecureCompare(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// GetUserFromContext extracts the username from request context
func GetUserFromContext(ctx context.Context) (string, bool) {
	user, ok := ctx.Value("user").(string)
	return user, ok
}
