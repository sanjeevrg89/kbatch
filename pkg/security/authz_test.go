// Package security provides tests for authorization
package security

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRBACAuthorizer(t *testing.T) {
	auditLogger := NewMemoryAuditLogger(1000)
	authorizer := NewRBACAuthorizer(auditLogger)

	err := authorizer.InitializeDefaultRoles()
	require.NoError(t, err)

	t.Run("admin role has full access", func(t *testing.T) {
		ctx := context.Background()
		admin := &Subject{
			ID:           "admin-1",
			Username:     "admin",
			Roles:        []string{"admin"},
			Authenticated: true,
		}

		perm := AuthzPermission{
			Resource: "any-resource",
			Action:   "any-action",
		}

		result := authorizer.Authorize(ctx, admin, perm)
		assert.True(t, result.Allowed)
	})

	t.Run("user role can create jobs", func(t *testing.T) {
		ctx := context.Background()
		user := &Subject{
			ID:           "user-1",
			Username:     "testuser",
			Roles:        []string{"user"},
			Authenticated: true,
		}

		perm := AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		}

		result := authorizer.Authorize(ctx, user, perm)
		assert.True(t, result.Allowed)
	})

	t.Run("user role cannot delete arbitrary jobs", func(t *testing.T) {
		ctx := context.Background()
		user := &Subject{
			ID:           "user-1",
			Username:     "testuser",
			Roles:        []string{"user"},
			Authenticated: true,
		}

		perm := AuthzPermission{
			Resource: "jobs:12345",
			Action:   "delete",
		}

		result := authorizer.Authorize(ctx, user, perm)
		assert.False(t, result.Allowed)
	})

	t.Run("viewer can only read", func(t *testing.T) {
		ctx := context.Background()
		viewer := &Subject{
			ID:           "viewer-1",
			Username:     "viewer",
			Roles:        []string{"viewer"},
			Authenticated: true,
		}

		readPerm := AuthzPermission{
			Resource: "jobs",
			Action:   "read",
		}

		createPerm := AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		}

		readResult := authorizer.Authorize(ctx, viewer, readPerm)
		assert.True(t, readResult.Allowed)

		createResult := authorizer.Authorize(ctx, viewer, createPerm)
		assert.False(t, createResult.Allowed)
	})

	t.Run("unauthenticated subject denied", func(t *testing.T) {
		ctx := context.Background()
		unauth := &Subject{
			ID:           "anon-1",
			Username:     "anonymous",
			Authenticated: false,
		}

		perm := AuthzPermission{
			Resource: "jobs",
			Action:   "read",
		}

		result := authorizer.Authorize(ctx, unauth, perm)
		assert.False(t, result.Allowed)
	})

	t.Run("assign and revoke roles", func(t *testing.T) {
		ctx := context.Background()
		user := &Subject{
			ID:           "user-2",
			Username:     "promoteuser",
			Roles:        []string{"viewer"},
			Authenticated: true,
		}

		// Initially can only read
		createPerm := AuthzPermission{
			Resource: "jobs",
			Action:   "create",
		}

		result := authorizer.Authorize(ctx, user, createPerm)
		assert.False(t, result.Allowed)

		// Assign user role
		err := authorizer.AssignRole(user.ID, "user")
		require.NoError(t, err)

		// Now can create
		result = authorizer.Authorize(ctx, user, createPerm)
		assert.True(t, result.Allowed)

		// Revoke user role
		err = authorizer.RevokeRole(user.ID, "user")
		require.NoError(t, err)

		// Back to read-only
		result = authorizer.Authorize(ctx, user, createPerm)
		assert.False(t, result.Allowed)
	})
}

func TestJWTAuth(t *testing.T) {
	jwtAuth := NewJWTAuth("test-secret-key", "quantumhpc")

	t.Run("generate and validate token", func(t *testing.T) {
		subject := &Subject{
			ID:           "user-1",
			Username:     "testuser",
			Email:        "test@example.com",
			Roles:        []string{"user"},
			Authenticated: false, // Will be set by ExtractSubject
		}

		token, err := jwtAuth.GenerateToken(subject)
		require.NoError(t, err)
		assert.NotEmpty(t, token)

		// Validate token
		claims, err := jwtAuth.ValidateToken(token)
		require.NoError(t, err)
		assert.Equal(t, "user-1", claims.SubjectID)
		assert.Equal(t, "testuser", claims.Username)
	})

	t.Run("invalid token rejected", func(t *testing.T) {
		_, err := jwtAuth.ValidateToken("invalid-token")
		assert.Error(t, err)
	})

	t.Run("extract subject from claims", func(t *testing.T) {
		subject := &Subject{
			ID:       "user-1",
			Username: "testuser",
			Groups:   []string{"team-a"},
		}

		token, err := jwtAuth.GenerateToken(subject)
		require.NoError(t, err)

		claims, err := jwtAuth.ValidateToken(token)
		require.NoError(t, err)

		extracted := jwtAuth.ExtractSubject(claims)
		assert.Equal(t, "user-1", extracted.ID)
		assert.Equal(t, "testuser", extracted.Username)
		assert.True(t, extracted.Authenticated)
	})
}

func TestAPIKeyAuth(t *testing.T) {
	apiKeyAuth := NewAPIKeyAuth()

	t.Run("generate and validate key", func(t *testing.T) {
		subject := &Subject{
			ID:           "service-1",
			Username:     "service-account",
			Authenticated: false,
		}

		key, err := apiKeyAuth.GenerateKey(subject)
		require.NoError(t, err)
		assert.NotEmpty(t, key)
		assert.True(t, strings.HasPrefix(key, "qhk_"))

		// Validate key
		validated, err := apiKeyAuth.ValidateKey(key)
		require.NoError(t, err)
		assert.Equal(t, "service-1", validated.ID)
	})

	t.Run("invalid key rejected", func(t *testing.T) {
		_, err := apiKeyAuth.ValidateKey("invalid-key")
		assert.Error(t, err)
	})

	t.Run("revoke key", func(t *testing.T) {
		subject := &Subject{
			ID:       "service-2",
			Username: "temporary-service",
		}

		key, err := apiKeyAuth.GenerateKey(subject)
		require.NoError(t, err)

		// Validate works
		_, err = apiKeyAuth.ValidateKey(key)
		assert.NoError(t, err)

		// Revoke
		err = apiKeyAuth.RevokeKey(key)
		assert.NoError(t, err)

		// No longer valid
		_, err = apiKeyAuth.ValidateKey(key)
		assert.Error(t, err)
	})
}

func TestAuditLogger(t *testing.T) {
	t.Run("memory audit logger", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)

		ctx := context.Background()
		event := AuditEvent{
			Timestamp:   time.Now(),
			SubjectID:   "user-1",
			Username:    "testuser",
			Action:      "create",
			Resource:    "jobs",
			Allowed:     true,
			IPAddress:   "192.168.1.1",
		}

		// Log authorization event
		logger.LogAuthz(ctx, event)

		// Retrieve events
		events := logger.GetEvents()
		assert.Len(t, events, 1)
		assert.Equal(t, "authorization", events[0].EventType)
		assert.Equal(t, "user-1", events[0].SubjectID)

		// Get by type
		authzEvents := logger.GetEventsByType("authorization")
		assert.Len(t, authzEvents, 1)

		// Get by subject
		subjectEvents := logger.GetEventsBySubject("user-1")
		assert.Len(t, subjectEvents, 1)
	})

	t.Run("security metrics", func(t *testing.T) {
		metrics := NewSecurityMetrics()

		// Record successful authentication
		metrics.RecordAuthnSuccess()
		metrics.RecordAuthnSuccess()

		// Record failed authentication
		metrics.RecordAuthnFailure("192.168.1.100")
		metrics.RecordAuthnFailure("192.168.1.100")
		metrics.RecordAuthnFailure("192.168.1.100")
		metrics.RecordAuthnFailure("192.168.1.100")
		metrics.RecordAuthnFailure("192.168.1.100")

		// Check metrics
		snapshot := metrics.GetMetrics()
		assert.Equal(t, int64(2), snapshot["authn_success"])
		assert.Equal(t, int64(5), snapshot["authn_failure"])
		assert.Equal(t, 1, snapshot["suspicious_ips"])

		// Check suspicious IP
		assert.True(t, metrics.IsSuspiciousIP("192.168.1.100"))
		assert.False(t, metrics.IsSuspiciousIP("192.168.1.1"))
	})

	t.Run("audit query", func(t *testing.T) {
		logger := NewMemoryAuditLogger(100)
		queryer := NewMemoryAuditQueryer(logger)

		ctx := context.Background()
		now := time.Now()

		// Add some events
		events := []AuditEvent{
			{
				Timestamp: now,
				SubjectID: "user-1",
				Action:    "create",
				Resource:  "jobs",
				Allowed:   true,
			},
			{
				Timestamp: now,
				SubjectID: "user-2",
				Action:    "delete",
				Resource:  "jobs",
				Allowed:   false,
			},
			{
				Timestamp: now,
				SubjectID: "user-1",
				Action:    "read",
				Resource:  "jobs",
				Allowed:   true,
			},
		}

		for _, event := range events {
			event.EventType = "authorization"
			logger.LogAuthz(ctx, event)
		}

		// Query by subject
		query := NewAuditQuery().WithSubjectID("user-1")
		results, err := queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 2)

		// Query denied events
		query = NewAuditQuery().WithAllowed(false)
		results, err = queryer.Query(ctx, query)
		require.NoError(t, err)
		assert.Len(t, results, 1)

		// Count
		count, err := queryer.Count(ctx, NewAuditQuery())
		require.NoError(t, err)
		assert.Equal(t, 3, count)
	})
}

func TestContextHelpers(t *testing.T) {
	t.Run("subject from context", func(t *testing.T) {
		ctx := context.Background()
		subject := &Subject{
			ID:   "user-1",
			Username: "testuser",
		}

		// Not in context initially
		_, found := SubjectFromContext(ctx)
		assert.False(t, found)

		// Add to context
		ctx = NewContextWithSubject(ctx, subject)

		// Retrieve from context
		retrieved, found := SubjectFromContext(ctx)
		assert.True(t, found)
		assert.Equal(t, "user-1", retrieved.ID)
	})
}

func TestAuthzPermissionMatching(t *testing.T) {
	auditLogger := NewMemoryAuditLogger(100)
	authorizer := NewRBACAuthorizer(auditLogger)

	// Add a role with wildcard permission
	err := authorizer.AddRole(AuthzRole{
		Name: "test-role",
		Permissions: []AuthzPermission{
			{Resource: "jobs", Action: "*"},
		},
	})
	require.NoError(t, err)

	t.Run("wildcard action matches all", func(t *testing.T) {
		perm := AuthzPermission{Resource: "jobs", Action: "create"}
		// Check internal permissionMatches function behavior
		// Since it's private, we test through Authorize
		subject := &Subject{ID: "test", Roles: []string{"test-role"}}

		result := authorizer.Authorize(context.Background(), subject, perm)
		assert.True(t, result.Allowed)
	})
}

func TestDefaultRoles(t *testing.T) {
	auditLogger := NewMemoryAuditLogger(100)
	authorizer := NewRBACAuthorizer(auditLogger)
	err := authorizer.InitializeDefaultRoles()
	require.NoError(t, err)

	t.Run("default roles exist", func(t *testing.T) {
		roles := []string{"admin", "user", "viewer", "operator"}

		for _, roleName := range roles {
			role, err := authorizer.GetRole(roleName)
			assert.NoError(t, err)
			assert.Equal(t, roleName, role.Name)
		}
	})

	t.Run("operator can cancel jobs", func(t *testing.T) {
		ctx := context.Background()
		operator := &Subject{
			ID:    "operator-1",
			Roles: []string{"operator"},
		}

		perm := AuthzPermission{
			Resource: "jobs",
			Action:   "cancel",
		}

		result := authorizer.Authorize(ctx, operator, perm)
		assert.True(t, result.Allowed)
	})
}

// TestAPIKeyCryptographicSecurity verifies that API keys are cryptographically secure
func TestAPIKeyCryptographicSecurity(t *testing.T) {
	t.Run("keys are cryptographically random", func(t *testing.T) {
		apiKeyAuth := NewAPIKeyAuth()
		subject := &Subject{
			ID:           "service-1",
			Username:     "service-account",
			Authenticated: false,
		}

		// Generate multiple keys and verify they're different
		keys := make([]string, 10)
		keySet := make(map[string]bool)

		for i := 0; i < 10; i++ {
			key, err := apiKeyAuth.GenerateKey(subject)
			require.NoError(t, err)
			assert.NotEmpty(t, key)
			assert.True(t, strings.HasPrefix(key, "qhk_"))

			// Keys should be unique (no collisions)
			assert.False(t, keySet[key], "Generated duplicate key at index %d: %s", i, key)
			keySet[key] = true
			keys[i] = key

			// Verify key format: prefix + 16 hex chars
			assert.Len(t, key, 4+16) // "qhk_" + 16 chars

			// Verify hex characters after prefix
			hexPart := key[4:]
			for _, c := range hexPart {
				assert.True(t, (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'),
					"Invalid hex character in key: %c", c)
			}
		}

		// All keys should be different
		assert.Len(t, keySet, 10, "All generated keys should be unique")
	})

	t.Run("keys are not predictable (not all zeros)", func(t *testing.T) {
		apiKeyAuth := NewAPIKeyAuth()
		subject := &Subject{
			ID:           "service-1",
			Username:     "service-account",
			Authenticated: false,
		}

		// Generate 100 keys and ensure they're not all the same
		firstKey, err := apiKeyAuth.GenerateKey(subject)
		require.NoError(t, err)

		allSame := true
		for i := 0; i < 100; i++ {
			key, err := apiKeyAuth.GenerateKey(subject)
			require.NoError(t, err)
			if key != firstKey {
				allSame = false
				break
			}
		}

		assert.False(t, allSame, "Generated 100 identical keys - RNG is broken")
	})

	t.Run("keys are not all zeros", func(t *testing.T) {
		apiKeyAuth := NewAPIKeyAuth()
		subject := &Subject{
			ID:           "service-1",
			Username:     "service-account",
			Authenticated: false,
		}

		// Generate a key and verify it's not all zeros
		key, err := apiKeyAuth.GenerateKey(subject)
		require.NoError(t, err)

		// Extract hex part
		hexPart := key[4:]

	// Should not be all zeros
	assert.NotEqual(t, "0000000000000000", hexPart, "Generated key is all zeros")

	// Should not be all same character (which would indicate weak randomness)
	allSame := true
	firstChar := rune(hexPart[0])
	for _, c := range hexPart[1:] {
		if rune(c) != firstChar {
			allSame = false
			break
		}
	}
	assert.False(t, allSame, "Generated key has all identical characters")
	})
}
