package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

// ============================================
// JWT Validation Tests
// ============================================

func TestValidateJWT_ValidToken(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:     "test-secret",
		JWTIssuer:     "quantumhpc",
		JWTAudience:   "api",
		JWTExpiration: 1 * time.Hour,
		RateLimit:     10,
		RateBurst:     20,
	}

	middleware := NewAuthMiddleware(config)

	// Generate a valid token
	token, err := middleware.GenerateJWT("user123", "testuser", "test@example.com", []string{"user"})
	require.NoError(t, err)

	// Validate it
	username, err := middleware.validateJWT(token)
	assert.NoError(t, err)
	assert.Equal(t, "testuser", username)
}

func TestValidateJWT_ExpiredToken(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:     "test-secret",
		JWTIssuer:     "quantumhpc",
		JWTAudience:   "api",
		JWTExpiration: -1 * time.Hour, // Already expired
		RateLimit:     10,
		RateBurst:     20,
	}

	middleware := NewAuthMiddleware(config)

	// Generate an expired token
	token, err := middleware.GenerateJWT("user123", "testuser", "test@example.com", []string{"user"})
	require.NoError(t, err)

	// Validation should fail
	_, err = middleware.validateJWT(token)
	assert.Error(t, err)
}

func TestValidateJWT_InvalidSignature(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:   "test-secret",
		JWTIssuer:   "quantumhpc",
		JWTAudience: "api",
		RateLimit:   10,
		RateBurst:   20,
	}

	middleware := NewAuthMiddleware(config)

	// Create a token with different secret
	claims := &JWTClaims{
		UserID:   "user123",
		Username: "testuser",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "quantumhpc",
			Audience:  jwt.ClaimStrings{"api"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte("wrong-secret"))
	require.NoError(t, err)

	// Validation should fail
	_, err = middleware.validateJWT(tokenString)
	assert.Error(t, err)
}

func TestValidateJWT_InvalidIssuer(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:   "test-secret",
		JWTIssuer:   "quantumhpc",
		JWTAudience: "api",
		RateLimit:   10,
		RateBurst:   20,
	}

	middleware := NewAuthMiddleware(config)

	// Create token with wrong issuer
	claims := &JWTClaims{
		UserID:   "user123",
		Username: "testuser",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "wrong-issuer",
			Audience:  jwt.ClaimStrings{"api"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte("test-secret"))
	require.NoError(t, err)

	// Validation should fail
	_, err = middleware.validateJWT(tokenString)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "issuer")
}

func TestValidateJWT_InvalidAudience(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:   "test-secret",
		JWTIssuer:   "quantumhpc",
		JWTAudience: "api",
		RateLimit:   10,
		RateBurst:   20,
	}

	middleware := NewAuthMiddleware(config)

	// Create token with wrong audience
	claims := &JWTClaims{
		UserID:   "user123",
		Username: "testuser",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "quantumhpc",
			Audience:  jwt.ClaimStrings{"wrong-audience"},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(1 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte("test-secret"))
	require.NoError(t, err)

	// Validation should fail
	_, err = middleware.validateJWT(tokenString)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "audience")
}

// ============================================
// API Key Validation Tests
// ============================================

func TestValidateAPIKey_ValidKey(t *testing.T) {
	config := &AuthConfig{
		APIKeys: map[string]string{
			"test-key-123": "testuser",
		},
		RateLimit: 10,
		RateBurst: 20,
	}

	middleware := NewAuthMiddleware(config)

	username, err := middleware.validateAPIKey("test-key-123")
	assert.NoError(t, err)
	assert.Equal(t, "testuser", username)
}

func TestValidateAPIKey_InvalidKey(t *testing.T) {
	config := &AuthConfig{
		APIKeys: map[string]string{
			"test-key-123": "testuser",
		},
		RateLimit: 10,
		RateBurst: 20,
	}

	middleware := NewAuthMiddleware(config)

	_, err := middleware.validateAPIKey("invalid-key")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")
}

// ============================================
// Rate Limiting Tests
// ============================================

func TestRateLimit_UnderLimit(t *testing.T) {
	config := &AuthConfig{
		RateLimit: rate.Limit(10), // 10 req/s
		RateBurst: 20,
	}

	middleware := NewAuthMiddleware(config)

	// First 20 requests should pass (burst)
	for i := 0; i < 20; i++ {
		allowed := middleware.checkRateLimit("testuser")
		assert.True(t, allowed, "Request %d should be allowed", i)
	}
}

func TestRateLimit_OverLimit(t *testing.T) {
	config := &AuthConfig{
		RateLimit: rate.Limit(1), // 1 req/s
		RateBurst: 2,              // Allow 2 burst
	}

	middleware := NewAuthMiddleware(config)

	// First 2 requests should pass
	assert.True(t, middleware.checkRateLimit("testuser"))
	assert.True(t, middleware.checkRateLimit("testuser"))

	// Third request should be rate limited
	assert.False(t, middleware.checkRateLimit("testuser"))
}

func TestRateLimit_PerUser(t *testing.T) {
	config := &AuthConfig{
		RateLimit: rate.Limit(1),
		RateBurst: 1,
	}

	middleware := NewAuthMiddleware(config)

	// User1 uses their quota
	assert.True(t, middleware.checkRateLimit("user1"))
	assert.False(t, middleware.checkRateLimit("user1"))

	// User2 should still have quota
	assert.True(t, middleware.checkRateLimit("user2"))
	assert.False(t, middleware.checkRateLimit("user2"))
}

// ============================================
// Authentication Middleware Tests
// ============================================

func TestAuthMiddleware_NoAuthRequired(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: false,
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestAuthMiddleware_MissingAuth(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: true,
		RateLimit:   10,
		RateBurst:   20,
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestAuthMiddleware_BearerToken(t *testing.T) {
	config := &AuthConfig{
		RequireAuth:   true,
		JWTSecret:     "test-secret",
		JWTIssuer:     "quantumhpc",
		JWTAudience:   "api",
		JWTExpiration: 1 * time.Hour,
		RateLimit:     10,
		RateBurst:     20,
	}

	middleware := NewAuthMiddleware(config)

	// Generate valid token
	token, err := middleware.GenerateJWT("user123", "testuser", "test@example.com", []string{"user"})
	require.NoError(t, err)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := GetUserFromContext(r.Context())
		assert.Equal(t, "testuser", user)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestAuthMiddleware_APIKey(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: true,
		APIKeys: map[string]string{
			"test-key": "testuser",
		},
		RateLimit: 10,
		RateBurst: 20,
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, _ := GetUserFromContext(r.Context())
		assert.Equal(t, "testuser", user)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "APIKey test-key")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
}

func TestAuthMiddleware_InvalidAuthType(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: true,
		RateLimit:   10,
		RateBurst:   20,
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Basic dGVzdDp0ZXN0")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}

func TestAuthMiddleware_RateLimitExceeded(t *testing.T) {
	config := &AuthConfig{
		RequireAuth: true,
		APIKeys: map[string]string{
			"test-key": "testuser",
		},
		RateLimit: rate.Limit(1),
		RateBurst: 1,
	}

	middleware := NewAuthMiddleware(config)

	handler := middleware.Authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// First request should succeed
	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("Authorization", "APIKey test-key")
	rr1 := httptest.NewRecorder()
	handler.ServeHTTP(rr1, req1)
	assert.Equal(t, http.StatusOK, rr1.Code)

	// Second request should be rate limited
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.Header.Set("Authorization", "APIKey test-key")
	rr2 := httptest.NewRecorder()
	handler.ServeHTTP(rr2, req2)
	assert.Equal(t, http.StatusTooManyRequests, rr2.Code)
}

// ============================================
// API Key Manager Tests
// ============================================

func TestAPIKeyManager_AddAndValidate(t *testing.T) {
	manager := NewAPIKeyManager()

	manager.AddKey("key-123", "alice")
	manager.AddKey("key-456", "bob")

	username, ok := manager.ValidateKey("key-123")
	assert.True(t, ok)
	assert.Equal(t, "alice", username)

	username, ok = manager.ValidateKey("key-456")
	assert.True(t, ok)
	assert.Equal(t, "bob", username)

	_, ok = manager.ValidateKey("invalid")
	assert.False(t, ok)
}

func TestAPIKeyManager_RemoveKey(t *testing.T) {
	manager := NewAPIKeyManager()

	manager.AddKey("key-123", "alice")
	_, ok := manager.ValidateKey("key-123")
	assert.True(t, ok)

	manager.RemoveKey("key-123")
	_, ok = manager.ValidateKey("key-123")
	assert.False(t, ok)
}

// ============================================
// CORS Middleware Tests
// ============================================

func TestCORSMiddleware_AllowedOrigin(t *testing.T) {
	config := &CORSConfig{
		AllowOrigins: []string{"https://example.com"},
		AllowMethods: []string{"GET", "POST"},
		AllowHeaders: []string{"Content-Type"},
	}

	handler := CORSMiddleware(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://example.com")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "https://example.com", rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSMiddleware_Wildcard(t *testing.T) {
	config := &CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST"},
	}

	handler := CORSMiddleware(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "https://anywhere.com")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "*", rr.Header().Get("Access-Control-Allow-Origin"))
}

func TestCORSMiddleware_PreflightRequest(t *testing.T) {
	config := &CORSConfig{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "DELETE"},
		AllowHeaders: []string{"Content-Type", "Authorization"},
		MaxAge:       3600,
	}

	handler := CORSMiddleware(config)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodOptions, "/test", nil)
	req.Header.Set("Origin", "https://example.com")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusNoContent, rr.Code)
	assert.Contains(t, rr.Header().Get("Access-Control-Allow-Methods"), "POST")
	assert.Contains(t, rr.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	assert.Equal(t, "3600", rr.Header().Get("Access-Control-Max-Age"))
}

// ============================================
// Helper Function Tests
// ============================================

func TestSecureCompare(t *testing.T) {
	tests := []struct {
		a        string
		b        string
		expected bool
	}{
		{"password", "password", true},
		{"password", "Password", false},
		{"password", "different", false},
		{"", "", true},
	}

	for _, tt := range tests {
		result := SecureCompare(tt.a, tt.b)
		assert.Equal(t, tt.expected, result)
	}
}

func TestGetUserFromContext(t *testing.T) {
	// Test with user in context
	ctx := context.WithValue(context.Background(), "user", "testuser")
	user, ok := GetUserFromContext(ctx)
	assert.True(t, ok)
	assert.Equal(t, "testuser", user)

	// Test without user in context
	user, ok = GetUserFromContext(context.Background())
	assert.False(t, ok)
	assert.Empty(t, user)
}

func TestGenerateJWT(t *testing.T) {
	config := &AuthConfig{
		JWTSecret:     "test-secret",
		JWTIssuer:     "quantumhpc",
		JWTAudience:   "api",
		JWTExpiration: 1 * time.Hour,
	}

	middleware := NewAuthMiddleware(config)

	token, err := middleware.GenerateJWT(
		"user123",
		"testuser",
		"test@example.com",
		[]string{"user", "admin"},
	)

	require.NoError(t, err)
	assert.NotEmpty(t, token)

	// Validate the generated token
	username, err := middleware.validateJWT(token)
	assert.NoError(t, err)
	assert.Equal(t, "testuser", username)
}
