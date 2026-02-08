// Package security provides additional tests for authorization functionality
package security

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRBACAuthorizer_RemoveRole(t *testing.T) {
	t.Run("removes existing role", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		// Add a role
		role := AuthzRole{
			Name:        "test-role",
			Description: "A test role",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
			},
		}

		err := authorizer.AddRole(role)
		require.NoError(t, err)

		// Verify it exists
		_, err = authorizer.GetRole("test-role")
		assert.NoError(t, err)

		// Remove it
		err = authorizer.RemoveRole("test-role")
		assert.NoError(t, err)

		// Verify it's gone
		_, err = authorizer.GetRole("test-role")
		assert.Error(t, err)
	})

	t.Run("removing non-existent role is no-op", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		// Remove a role that doesn't exist
		err := authorizer.RemoveRole("nonexistent-role")
		assert.NoError(t, err) // Should not error
	})
}

func TestRBACAuthorizer_GetRole(t *testing.T) {
	t.Run("returns error for non-existent role", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		_, err := authorizer.GetRole("nonexistent")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("returns role with all fields", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		role := AuthzRole{
			Name:        "test-role",
			Description: "Test description",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "create", Scope: []string{"namespace:default"}},
			},
		}

		err := authorizer.AddRole(role)
		require.NoError(t, err)

		retrieved, err := authorizer.GetRole("test-role")
		require.NoError(t, err)

		assert.Equal(t, "test-role", retrieved.Name)
		assert.Equal(t, "Test description", retrieved.Description)
		assert.Len(t, retrieved.Permissions, 1)
		assert.Equal(t, "jobs", retrieved.Permissions[0].Resource)
	})
}

func TestRBACAuthorizer_PermissionMatching(t *testing.T) {
	t.Run("exact resource match", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "test-role",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{ID: "test", Roles: []string{"test-role"}}

		// Exact match
		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "read",
		})
		assert.True(t, result.Allowed)
	})

	t.Run("prefix resource match", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "test-role",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "*"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{ID: "test", Roles: []string{"test-role"}}

		// Prefix match with colon
		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs:1234",
			Action:   "read",
		})
		assert.True(t, result.Allowed)
	})

	t.Run("no resource match", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "test-role",
			Permissions: []AuthzPermission{
				{Resource: "queues", Action: "read"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{ID: "test", Roles: []string{"test-role"}}

		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "read",
		})
		assert.False(t, result.Allowed)
	})

	t.Run("action mismatch", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "test-role",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{ID: "test", Roles: []string{"test-role"}}

		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "delete",
		})
		assert.False(t, result.Allowed)
	})
}

func TestJWTAuth_RefreshToken(t *testing.T) {
	t.Run("refreshes valid token", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		subject := &Subject{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		// Generate original token
		originalToken, err := jwtAuth.GenerateToken(subject)
		require.NoError(t, err)

		// Refresh token
		refreshedToken, err := jwtAuth.RefreshToken(originalToken)
		require.NoError(t, err)

		assert.NotEmpty(t, refreshedToken)
		assert.NotEqual(t, originalToken, refreshedToken)

		// Validate refreshed token
		claims, err := jwtAuth.ValidateToken(refreshedToken)
		require.NoError(t, err)
		assert.Equal(t, "user-1", claims.SubjectID)
	})

	t.Run("fails to refresh invalid token", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		_, err := jwtAuth.RefreshToken("invalid-token")
		assert.Error(t, err)
	})

	t.Run("refreshed token has extended expiry", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		subject := &Subject{ID: "user-1", Username: "testuser"}

		originalToken, err := jwtAuth.GenerateToken(subject)
		require.NoError(t, err)

		// Get original expiry
		originalClaims, err := jwtAuth.ValidateToken(originalToken)
		require.NoError(t, err)

		// Wait a tiny bit to ensure time difference
		time.Sleep(10 * time.Millisecond)

		// Refresh token
		refreshedToken, err := jwtAuth.RefreshToken(originalToken)
		require.NoError(t, err)

		// Get refreshed expiry
		refreshedClaims, err := jwtAuth.ValidateToken(refreshedToken)
		require.NoError(t, err)

		// Refreshed token should expire later (24 hours vs 1 hour)
		assert.True(t, refreshedClaims.ExpiresAt.Time.After(originalClaims.ExpiresAt.Time))
	})
}

func TestJWTAuth_ErrorCases(t *testing.T) {
	t.Run("rejects token with wrong signing method", func(t *testing.T) {
		// This test verifies that tokens signed with unexpected methods are rejected
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		// Create a malformed token (this is a simplified test)
		invalidToken := "eyJhbGciOiJub25lIiwidHlwIjoiSldUIn0.eyJzdWIiOiIxMjM0NTY3ODkwIn0.broken"

		_, err := jwtAuth.ValidateToken(invalidToken)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected signing method")
	})

	t.Run("rejects malformed token", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		_, err := jwtAuth.ValidateToken("not-a-jwt")
		assert.Error(t, err)
	})
}

func TestAPIKeyAuth_Additional(t *testing.T) {
	t.Run("generates unique keys for different subjects", func(t *testing.T) {
		apiKeyAuth := NewAPIKeyAuth()

		subject1 := &Subject{ID: "service-1", Username: "service-one"}
		subject2 := &Subject{ID: "service-2", Username: "service-two"}

		key1, err := apiKeyAuth.GenerateKey(subject1)
		require.NoError(t, err)

		key2, err := apiKeyAuth.GenerateKey(subject2)
		require.NoError(t, err)

		assert.NotEqual(t, key1, key2)
	})

	t.Run("validates correct key returns correct subject", func(t *testing.T) {
		apiKeyAuth := NewAPIKeyAuth()

		subject := &Subject{
			ID:           "service-1",
			Username:     "service-account",
			Email:        "service@example.com",
			Roles:        []string{"service"},
			Authenticated: false,
		}

		key, err := apiKeyAuth.GenerateKey(subject)
		require.NoError(t, err)

		validated, err := apiKeyAuth.ValidateKey(key)
		require.NoError(t, err)

		assert.Equal(t, "service-1", validated.ID)
		assert.Equal(t, "service-account", validated.Username)
		assert.Equal(t, "service@example.com", validated.Email)
		assert.Contains(t, validated.Roles, "service")
	})
}

func TestGetIPAddress(t *testing.T) {
	t.Run("extracts IP from context", func(t *testing.T) {
		ctx := context.Background()
		ctx = context.WithValue(ctx, IPAddressKey, "192.168.1.1")

		ip := GetIPAddress(ctx)
		assert.Equal(t, "192.168.1.1", ip)
	})

	t.Run("returns empty string when not in context", func(t *testing.T) {
		ctx := context.Background()

		ip := GetIPAddress(ctx)
		assert.Empty(t, ip)
	})

	t.Run("handles non-string value in context", func(t *testing.T) {
		ctx := context.Background()
		ctx = context.WithValue(ctx, IPAddressKey, 12345)

		ip := GetIPAddress(ctx)
		assert.Empty(t, ip) // Should return empty for non-string
	})
}

func TestGetUserAgent(t *testing.T) {
	t.Run("extracts user agent from context", func(t *testing.T) {
		ctx := context.Background()
		ctx = context.WithValue(ctx, UserAgentKey, "TestAgent/1.0")

		ua := GetUserAgent(ctx)
		assert.Equal(t, "TestAgent/1.0", ua)
	})

	t.Run("returns empty string when not in context", func(t *testing.T) {
		ctx := context.Background()

		ua := GetUserAgent(ctx)
		assert.Empty(t, ua)
	})

	t.Run("handles non-string value in context", func(t *testing.T) {
		ctx := context.Background()
		ctx = context.WithValue(ctx, UserAgentKey, 12345)

		ua := GetUserAgent(ctx)
		assert.Empty(t, ua)
	})
}

func TestSubjectFromContext(t *testing.T) {
	t.Run("returns subject and true when present", func(t *testing.T) {
		ctx := context.Background()
		subject := &Subject{
			ID:   "user-1",
			Username: "testuser",
		}

		ctx = NewContextWithSubject(ctx, subject)

		retrieved, ok := SubjectFromContext(ctx)
		assert.True(t, ok)
		assert.Equal(t, "user-1", retrieved.ID)
	})

	t.Run("returns nil and false when not present", func(t *testing.T) {
		ctx := context.Background()

		retrieved, ok := SubjectFromContext(ctx)
		assert.False(t, ok)
		assert.Nil(t, retrieved)
	})

	t.Run("handles wrong type in context", func(t *testing.T) {
		ctx := context.Background()
		ctx = context.WithValue(ctx, SubjectKey, "not-a-subject")

		retrieved, ok := SubjectFromContext(ctx)
		assert.False(t, ok) // Type assertion fails
		assert.Nil(t, retrieved)
	})
}

func TestNewContextWithSubject(t *testing.T) {
	t.Run("creates new context with subject", func(t *testing.T) {
		ctx := context.Background()
		subject := &Subject{ID: "user-1"}

		newCtx := NewContextWithSubject(ctx, subject)

		// Original context should be unchanged
		_, ok := SubjectFromContext(ctx)
		assert.False(t, ok)

		// New context should have subject
		retrieved, ok := SubjectFromContext(newCtx)
		assert.True(t, ok)
		assert.Equal(t, "user-1", retrieved.ID)
	})

	t.Run("overwrites existing subject", func(t *testing.T) {
		ctx := context.Background()
		subject1 := &Subject{ID: "user-1"}

		ctx = NewContextWithSubject(ctx, subject1)

		subject2 := &Subject{ID: "user-2"}
		ctx = NewContextWithSubject(ctx, subject2)

		retrieved, _ := SubjectFromContext(ctx)
		assert.Equal(t, "user-2", retrieved.ID)
	})
}

func TestAuthorizeContextExtraction(t *testing.T) {
	t.Run("authorizer uses IP and user agent from context", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.InitializeDefaultRoles()
		require.NoError(t, err)

		subject := &Subject{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		perm := AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		}

		// Create context with IP and user agent
		ctx := context.Background()
		ctx = context.WithValue(ctx, IPAddressKey, "10.0.0.1")
		ctx = context.WithValue(ctx, UserAgentKey, "TestClient/1.0")

		// Authorize
		result := authorizer.Authorize(ctx, subject, perm)
		assert.True(t, result.Allowed)

		// Check audit log contains IP and user agent
		events := auditLogger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "10.0.0.1", events[0].IPAddress)
		assert.Equal(t, "TestClient/1.0", events[0].UserAgent)
	})
}

func TestJWTAuth_TokenExpiry(t *testing.T) {
	t.Run("rejects expired token", func(t *testing.T) {
		// Create a JWT auth with very short expiry
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		// Manually create an expired token
		now := time.Now()
		claims := JWTClaims{
			SubjectID: "user-1",
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)), // Expired
				IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
				NotBefore: jwt.NewNumericDate(now.Add(-2 * time.Hour)),
			},
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenString, err := token.SignedString([]byte("test-secret"))
		require.NoError(t, err)

		_, err = jwtAuth.ValidateToken(tokenString)
		assert.Error(t, err)
	})

	t.Run("rejects not-yet-valid token", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		// Create a token that's not yet valid
		now := time.Now()
		claims := JWTClaims{
			SubjectID: "user-1",
			RegisteredClaims: jwt.RegisteredClaims{
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
				IssuedAt:  jwt.NewNumericDate(now.Add(30 * time.Minute)),
				NotBefore: jwt.NewNumericDate(now.Add(30 * time.Minute)), // Not valid for 30 minutes
			},
		}

		token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		tokenString, err := token.SignedString([]byte("test-secret"))
		require.NoError(t, err)

		_, err = jwtAuth.ValidateToken(tokenString)
		assert.Error(t, err)
	})
}

func TestRBACAuthorizer_MultipleRoles(t *testing.T) {
	t.Run("authorizes with any matching role", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "role1",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
			},
		})
		require.NoError(t, err)

		err = authorizer.AddRole(AuthzRole{
			Name: "role2",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "create"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{
			ID:    "user-1",
			Roles: []string{"role1", "role2"},
		}

		// Should be able to read via role1
		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "read",
		})
		assert.True(t, result.Allowed)

		// Should be able to create via role2
		result = authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		})
		assert.True(t, result.Allowed)
	})

	t.Run("denies when no role grants permission", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.AddRole(AuthzRole{
			Name: "role1",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
			},
		})
		require.NoError(t, err)

		subject := &Subject{
			ID:    "user-1",
			Roles: []string{"role1"},
		}

		result := authorizer.Authorize(context.Background(), subject, AuthzPermission{
			Resource: "jobs",
			Action:   "delete",
		})
		assert.False(t, result.Allowed)
		assert.Contains(t, result.Reason, "insufficient permissions")
	})
}

func TestSubject(t *testing.T) {
	t.Run("creates valid subject", func(t *testing.T) {
		subject := &Subject{
			ID:            "user-1",
			Username:      "testuser",
			Email:         "test@example.com",
			Groups:        []string{"team-a", "team-b"},
			Roles:         []string{"user", "viewer"},
			Attributes:    map[string]string{"department": "engineering"},
			Authenticated: true,
		}

		assert.Equal(t, "user-1", subject.ID)
		assert.Equal(t, "testuser", subject.Username)
		assert.Len(t, subject.Groups, 2)
		assert.Len(t, subject.Roles, 2)
		assert.True(t, subject.Authenticated)
	})
}

func TestAuthzPermission(t *testing.T) {
	t.Run("creates permission with scope", func(t *testing.T) {
		perm := AuthzPermission{
			Resource: "jobs",
			Action:   "create",
			Scope:    []string{"namespace:default", "namespace:production"},
		}

		assert.Equal(t, "jobs", perm.Resource)
		assert.Equal(t, "create", perm.Action)
		assert.Len(t, perm.Scope, 2)
	})
}

func TestAuthorizationResult(t *testing.T) {
	t.Run("creates allowed result", func(t *testing.T) {
		result := AuthzResult{
			Allowed: true,
			Reason:  "granted by role user",
		}

		assert.True(t, result.Allowed)
		assert.Equal(t, "granted by role user", result.Reason)
	})

	t.Run("creates denied result", func(t *testing.T) {
		result := AuthzResult{
			Allowed: false,
			Reason:  "insufficient permissions",
		}

		assert.False(t, result.Allowed)
		assert.Equal(t, "insufficient permissions", result.Reason)
	})
}

func TestExtractSubject(t *testing.T) {
	t.Run("extracts subject from JWT claims", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		originalSubject := &Subject{
			ID:       "user-1",
			Username: "testuser",
			Email:    "test@example.com",
			Groups:   []string{"team-a"},
			Roles:    []string{"user"},
		}

		token, err := jwtAuth.GenerateToken(originalSubject)
		require.NoError(t, err)

		claims, err := jwtAuth.ValidateToken(token)
		require.NoError(t, err)

		extracted := jwtAuth.ExtractSubject(claims)
		assert.Equal(t, originalSubject.ID, extracted.ID)
		assert.Equal(t, originalSubject.Username, extracted.Username)
		assert.Equal(t, originalSubject.Email, extracted.Email)
		assert.Equal(t, originalSubject.Groups, extracted.Groups)
		assert.Equal(t, originalSubject.Roles, extracted.Roles)
		assert.True(t, extracted.Authenticated)
	})

	t.Run("handles claims with optional fields", func(t *testing.T) {
		jwtAuth := NewJWTAuth("test-secret", "quantumhpc")

		subject := &Subject{
			ID:       "user-1",
			Username: "minimal",
			// No email, groups, or roles
		}

		token, err := jwtAuth.GenerateToken(subject)
		require.NoError(t, err)

		claims, err := jwtAuth.ValidateToken(token)
		require.NoError(t, err)

		extracted := jwtAuth.ExtractSubject(claims)
		assert.Equal(t, "user-1", extracted.ID)
		assert.Equal(t, "minimal", extracted.Username)
		assert.Empty(t, extracted.Email)
		assert.Empty(t, extracted.Groups)
		assert.Empty(t, extracted.Roles)
	})
}

func TestAuditIntegration(t *testing.T) {
	t.Run("authorizer logs all decisions", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.InitializeDefaultRoles()
		require.NoError(t, err)

		ctx := context.Background()

		// Authorized request
		admin := &Subject{ID: "admin-1", Username: "admin", Roles: []string{"admin"}}
		result := authorizer.Authorize(ctx, admin, AuthzPermission{Resource: "anything", Action: "delete"})
		assert.True(t, result.Allowed)

		// Unauthorized request
		viewer := &Subject{ID: "viewer-1", Username: "viewer", Roles: []string{"viewer"}}
		result = authorizer.Authorize(ctx, viewer, AuthzPermission{Resource: "jobs", Action: "create"})
		assert.False(t, result.Allowed)

		// Check audit log
		events := auditLogger.GetEvents()
		assert.Len(t, events, 2)

		// First event should be allowed
		assert.True(t, events[0].Allowed)
		assert.Equal(t, "admin-1", events[0].SubjectID)

		// Second event should be denied
		assert.False(t, events[1].Allowed)
		assert.Equal(t, "viewer-1", events[1].SubjectID)
	})
}

func TestErrorVariables(t *testing.T) {
	t.Run("error variables are defined", func(t *testing.T) {
		// Verify all error variables are defined
		assert.Equal(t, "unauthorized", ErrUnauthorized.Error())
		assert.Equal(t, "invalid token", ErrInvalidToken.Error())
		assert.Equal(t, "token expired", ErrExpiredToken.Error())
		assert.Equal(t, "insufficient permissions", ErrInsufficientPerms.Error())
		assert.Equal(t, "invalid credentials", ErrInvalidCredentials.Error())
	})
}

func TestRequestContextIntegration(t *testing.T) {
	t.Run("integrates with HTTP request context", func(t *testing.T) {
		auditLogger := NewMemoryAuditLogger(100)
		authorizer := NewRBACAuthorizer(auditLogger)

		err := authorizer.InitializeDefaultRoles()
		require.NoError(t, err)

		subject := &Subject{ID: "user-1", Username: "testuser", Roles: []string{"user"}}

		// Create a mock HTTP request
		req := httptest.NewRequest("GET", "/api/jobs", nil)
		req.Header.Set("X-Real-IP", "192.168.1.100")
		req.Header.Set("User-Agent", "TestClient/1.0")

		// Extract info from request and add to context
		// In real implementation, this would be done by middleware
		ctx := req.Context()
		ctx = context.WithValue(ctx, IPAddressKey, req.Header.Get("X-Real-IP"))
		ctx = context.WithValue(ctx, UserAgentKey, req.Header.Get("User-Agent"))
		ctx = NewContextWithSubject(ctx, subject)

		// Authorize
		result := authorizer.Authorize(ctx, subject, AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		})
		assert.True(t, result.Allowed)

		// Verify audit captured request info
		events := auditLogger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "192.168.1.100", events[0].IPAddress)
		assert.Equal(t, "TestClient/1.0", events[0].UserAgent)
	})
}
