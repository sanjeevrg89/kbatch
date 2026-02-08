// Package security provides performance benchmarks for security operations
package security

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// BenchmarkRBAC_Authorize benchmarks authorization performance
func BenchmarkRBAC_Authorize(b *testing.B) {
	auditLogger := NewMemoryAuditLogger(10000)
	authorizer := NewRBACAuthorizer(auditLogger)
	require.NoError(b, authorizer.InitializeDefaultRoles())

	ctx := context.Background()
	subject := &Subject{
		ID:           "user-1",
		Username:     "testuser",
		Roles:        []string{"user"},
		Authenticated: true,
	}

	perm := AuthzPermission{
		Resource: "jobs",
		Action:   "create",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		authorizer.Authorize(ctx, subject, perm)
	}
}

// BenchmarkRBAC_Authorize_Admin benchmarks admin authorization (fast path)
func BenchmarkRBAC_Authorize_Admin(b *testing.B) {
	auditLogger := NewMemoryAuditLogger(10000)
	authorizer := NewRBACAuthorizer(auditLogger)
	require.NoError(b, authorizer.InitializeDefaultRoles())

	ctx := context.Background()
	subject := &Subject{
		ID:           "admin-1",
		Username:     "admin",
		Roles:        []string{"admin"},
		Authenticated: true,
	}

	perm := AuthzPermission{
		Resource: "any-resource",
		Action:   "any-action",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		authorizer.Authorize(ctx, subject, perm)
	}
}

// BenchmarkRBAC_AssignRole benchmarks role assignment performance
func BenchmarkRBAC_AssignRole(b *testing.B) {
	authorizer := NewRBACAuthorizer(nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		authorizer.AssignRole("user-1", "user")
	}
}

// BenchmarkJWT_GenerateToken benchmarks JWT token generation
func BenchmarkJWT_GenerateToken(b *testing.B) {
	jwtAuth := NewJWTAuth("test-secret-key-for-benchmarking", "quantumhpc")

	subject := &Subject{
		ID:           "user-1",
		Username:     "testuser",
		Email:        "test@example.com",
		Roles:        []string{"user"},
		Authenticated: true,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = jwtAuth.GenerateToken(subject)
	}
}

// BenchmarkJWT_ValidateToken benchmarks JWT token validation
func BenchmarkJWT_ValidateToken(b *testing.B) {
	jwtAuth := NewJWTAuth("test-secret-key-for-benchmarking", "quantumhpc")

	subject := &Subject{
		ID:           "user-1",
		Username:     "testuser",
		Roles:        []string{"user"},
	}

	token, err := jwtAuth.GenerateToken(subject)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = jwtAuth.ValidateToken(token)
	}
}

// BenchmarkAPIKey_Generate benchmarks API key generation performance
func BenchmarkAPIKey_Generate(b *testing.B) {
	apiKeyAuth := NewAPIKeyAuth()

	subject := &Subject{
		ID:           "service-1",
		Username:     "service-account",
		Authenticated: false,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = apiKeyAuth.GenerateKey(subject)
	}
}

// BenchmarkAPIKey_Validate benchmarks API key validation performance
func BenchmarkAPIKey_Validate(b *testing.B) {
	apiKeyAuth := NewAPIKeyAuth()

	subject := &Subject{
		ID:           "service-1",
		Username:     "service-account",
		Authenticated: false,
	}

	// Pre-generate a key
	key, err := apiKeyAuth.GenerateKey(subject)
	if err != nil {
		b.Fatal(err)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = apiKeyAuth.ValidateKey(key)
	}
}

// BenchmarkMemoryAuditLogger_LogAuthz benchmarks audit logging performance
func BenchmarkMemoryAuditLogger_LogAuthz(b *testing.B) {
	logger := NewMemoryAuditLogger(10000)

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

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		logger.LogAuthz(ctx, event)
	}
}

// BenchmarkMemoryAuditLogger_GetEvents benchmarks event retrieval performance
func BenchmarkMemoryAuditLogger_GetEvents(b *testing.B) {
	logger := NewMemoryAuditLogger(10000)

	ctx := context.Background()
	// Pre-populate with events
	for i := 0; i < 1000; i++ {
		event := AuditEvent{
			Timestamp:   time.Now(),
			SubjectID:   "user-1",
			Username:    "testuser",
			Action:      "create",
			Resource:    "jobs",
			Allowed:     true,
			EventType:   "authorization",
		}
		logger.LogAuthz(ctx, event)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = logger.GetEvents()
	}
}

// BenchmarkConcurrent_Authorization benchmarks concurrent authorization checks
func BenchmarkConcurrent_Authorization(b *testing.B) {
	auditLogger := NewMemoryAuditLogger(10000)
	authorizer := NewRBACAuthorizer(auditLogger)
	require.NoError(b, authorizer.InitializeDefaultRoles())

	ctx := context.Background()

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			i++
			subject := &Subject{
				ID:           "user-1",
				Username:     "testuser",
				Roles:        []string{"user"},
				Authenticated: true,
			}

			perm := AuthzPermission{
				Resource: "jobs",
				Action:   "create",
			}

			authorizer.Authorize(ctx, subject, perm)
		}
	})
}
