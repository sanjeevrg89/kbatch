package rbac

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// ============================================================================
// AUTHORIZER TESTS
// ============================================================================

func TestNewAuthorizer(t *testing.T) {
	config := DefaultAuthorizerConfig()
	auth := NewAuthorizer(config)

	assert.NotNil(t, auth)
	assert.NotNil(t, auth.cache)
	assert.NotNil(t, auth.auditLogger)
}

func TestAuthorizer_CheckPermission_Admin(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "admin-1",
		Username: "admin",
		Roles:    []string{RoleAdmin},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionCreate,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	result := auth.CheckPermission(ctx, req)

	assert.True(t, result, "admin should have all permissions")
}

func TestAuthorizer_CheckPermission_User_OwnResource(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionSubmitJob,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		OwnerID:    "user-1", // Same as user ID
	}

	result := auth.CheckPermission(ctx, req)

	assert.True(t, result, "user should be able to submit own job")
}

func TestAuthorizer_CheckPermission_User_NotOwnResource(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionCancelJob,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		OwnerID:    "user-2", // Different user
	}

	result := auth.CheckPermission(ctx, req)

	assert.False(t, result, "user should not be able to cancel another user's job")
}

func TestAuthorizer_CheckPermission_Viewer(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "viewer-1",
		Username: "viewer",
		Roles:    []string{RoleViewer},
	}

	// Viewer should be able to read
	req := &AuthorizationRequest{
		User:     user,
		Action:   ActionRead,
		Resource: ResourceJobs,
	}

	result := auth.CheckPermission(ctx, req)
	assert.True(t, result, "viewer should be able to read")

	// Viewer should not be able to create
	req.Action = ActionCreate
	result = auth.CheckPermission(ctx, req)
	assert.False(t, result, "viewer should not be able to create")
}

func TestAuthorizer_CheckPermission_DisabledUser(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleAdmin},
		Disabled: true,
	}

	req := &AuthorizationRequest{
		User:     user,
		Action:   ActionCreate,
		Resource: ResourceJobs,
	}

	result := auth.CheckPermission(ctx, req)

	assert.False(t, result, "disabled user should not have any permissions")
}

func TestAuthorizer_Authorize_DetailedResult(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionSubmitJob,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
		OwnerID:    "user-1",
	}

	result := auth.Authorize(ctx, req)

	assert.True(t, result.IsAllowed())
	assert.False(t, result.Denied)
	assert.NotEmpty(t, result.Reason)
	assert.NotEmpty(t, result.GrantedBy)
	assert.Equal(t, RoleUser, result.GrantedBy)
}

func TestAuthorizer_HasRole(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser, RoleViewer},
	}

	assert.True(t, auth.HasRole(user, RoleUser))
	assert.True(t, auth.HasRole(user, RoleViewer))
	assert.False(t, auth.HasRole(user, RoleAdmin))
}

func TestAuthorizer_GetUserRoles(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser, RoleViewer},
	}

	roles := auth.GetUserRoles(user)

	assert.Contains(t, roles, RoleUser)
	assert.Contains(t, roles, RoleViewer)
}

func TestAuthorizer_AddRole(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	newRole := &Role{
		Name:        "custom-role",
		Description: "A custom role",
		Permissions: []Permission{
			{
				ID:       "perm-1",
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead},
				Scope:    ScopeNamespace,
			},
		},
	}

	err := auth.AddRole(newRole)
	assert.NoError(t, err)

	role, err := auth.GetRole("custom-role")
	assert.NoError(t, err)
	assert.Equal(t, "custom-role", role.Name)
}

func TestAuthorizer_AddRole_Invalid(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	// Invalid: no name
	role := &Role{
		Description: "Invalid role",
	}

	err := auth.AddRole(role)
	assert.Error(t, err)
}

func TestAuthorizer_RemoveRole(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	// Can't remove predefined roles
	err := auth.RemoveRole(RoleAdmin)
	assert.Error(t, err)

	// Add and remove custom role
	newRole := &Role{
		Name:        "custom-role",
		Description: "A custom role",
		Permissions: []Permission{
			{
				ID:       "perm-1",
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead},
				Scope:    ScopeNamespace,
			},
		},
	}

	auth.AddRole(newRole)
	err = auth.RemoveRole("custom-role")
	assert.NoError(t, err)

	_, err = auth.GetRole("custom-role")
	assert.Error(t, err)
}

func TestAuthorizer_AddRoleBinding(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  RoleOperator,
		Namespace: "default",
		CreatedAt: time.Now(),
		CreatedBy: "admin",
	}

	err := auth.AddRoleBinding(binding)
	assert.NoError(t, err)

	bindings := auth.GetRoleBindings("user-1", "")
	assert.Len(t, bindings, 1)
	assert.Equal(t, RoleOperator, bindings[0].RoleName)
}

func TestAuthorizer_AddRoleBinding_InvalidRole(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  "non-existent-role",
		CreatedAt: time.Now(),
	}

	err := auth.AddRoleBinding(binding)
	assert.Error(t, err)
}

func TestAuthorizer_RemoveRoleBinding(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  RoleOperator,
		CreatedAt: time.Now(),
	}

	auth.AddRoleBinding(binding)
	err := auth.RemoveRoleBinding("binding-1")
	assert.NoError(t, err)

	bindings := auth.GetRoleBindings("user-1", "")
	assert.Len(t, bindings, 0)
}

func TestAuthorizer_InvalidateCache(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	// First call - cache miss
	result1 := auth.Authorize(ctx, req)
	assert.False(t, result1.CacheHit)

	// Second call - cache hit
	result2 := auth.Authorize(ctx, req)
	assert.True(t, result2.CacheHit)

	// Invalidate cache
	auth.InvalidateCache()

	// Third call - cache miss again
	result3 := auth.Authorize(ctx, req)
	assert.False(t, result3.CacheHit)
}

func TestAuthorizer_InvalidateUserCache(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user1 := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	user2 := &User{
		ID:       "user-2",
		Username: "user2",
		Roles:    []string{RoleUser},
	}

	req1 := &AuthorizationRequest{
		User:       user1,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	req2 := &AuthorizationRequest{
		User:       user2,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-2",
	}

	// Cache both users
	auth.Authorize(ctx, req1)
	auth.Authorize(ctx, req2)

	// Invalidate user1 cache
	auth.InvalidateUserCache("user-1")

	// user1 should have cache miss
	result1 := auth.Authorize(ctx, req1)
	assert.False(t, result1.CacheHit)

	// user2 should still have cache hit
	result2 := auth.Authorize(ctx, req2)
	assert.True(t, result2.CacheHit)
}

func TestAuthorizer_GetCacheStats(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	ctx := context.Background()

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{RoleUser},
	}

	req := &AuthorizationRequest{
		User:       user,
		Action:     ActionRead,
		Resource:   ResourceJobs,
		ResourceID: "job-1",
	}

	stats1 := auth.GetCacheStats()
	assert.Equal(t, int64(0), stats1.Hits)
	assert.Equal(t, int64(0), stats1.Misses)

	// Make some calls
	auth.Authorize(ctx, req)
	auth.Authorize(ctx, req)
	auth.Authorize(ctx, req)

	stats2 := auth.GetCacheStats()
	assert.Equal(t, int64(2), stats2.Hits)
	assert.Equal(t, int64(1), stats2.Misses)
	assert.Greater(t, stats2.HitRate, 0.0)
}

func TestAuthorizer_CheckScope(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	user := &User{
		ID:        "user-1",
		Namespace: "ns1",
		ClusterID: "cluster1",
		Team:      "team1",
	}

	tests := []struct {
		name      string
		scope     Scope
		req       *AuthorizationRequest
		wantMatch bool
	}{
		{
			name:  "ScopeAll",
			scope: ScopeAll,
			req: &AuthorizationRequest{
				User: user,
			},
			wantMatch: true,
		},
		{
			name:  "ScopeOwn - matching",
			scope: ScopeOwn,
			req: &AuthorizationRequest{
				User:    user,
				OwnerID: "user-1",
			},
			wantMatch: true,
		},
		{
			name:  "ScopeOwn - not matching",
			scope: ScopeOwn,
			req: &AuthorizationRequest{
				User:    user,
				OwnerID: "user-2",
			},
			wantMatch: false,
		},
		{
			name:  "ScopeNamespace - matching",
			scope: ScopeNamespace,
			req: &AuthorizationRequest{
				User:      user,
				Namespace: "ns1",
			},
			wantMatch: true,
		},
		{
			name:  "ScopeCluster - matching",
			scope: ScopeCluster,
			req: &AuthorizationRequest{
				User:      user,
				ClusterID: "cluster1",
			},
			wantMatch: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := auth.checkScope(tt.scope, tt.req)
			assert.Equal(t, tt.wantMatch, result)
		})
	}
}

// ============================================================================
// ROLE BINDING EXPIRATION TESTS
// ============================================================================

func TestRoleBindingExpiration(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{},
	}

	// Create expired binding
	past := time.Now().Add(-1 * time.Hour)
	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  RoleOperator,
		ExpiresAt: &past,
		CreatedAt: time.Now(),
	}

	auth.AddRoleBinding(binding)

	// User should not have the role due to expiration
	hasRole := auth.HasRole(user, RoleOperator)
	assert.False(t, hasRole, "expired binding should not grant role")
}

func TestRoleBindingTimeRange(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())

	user := &User{
		ID:       "user-1",
		Username: "user1",
		Roles:    []string{},
	}

	// Create binding with future time range
	future := time.Now().Add(1 * time.Hour)
	binding := &RoleBinding{
		ID:       "binding-1",
		UserID:   "user-1",
		RoleName: RoleOperator,
		CreatedAt: time.Now(),
		Conditions: Conditions{
			TimeRange: &TimeRange{
				Start: future,
				End:   future.Add(2 * time.Hour),
			},
		},
	}

	auth.AddRoleBinding(binding)

	// User should not have the role yet
	hasRole := auth.HasRole(user, RoleOperator)
	assert.False(t, hasRole, "future time range binding should not grant role yet")
}

// ============================================================================
// POLICY ENGINE TESTS
// ============================================================================

func TestAuthorizer_WithPolicyEngine(t *testing.T) {
	auth := NewAuthorizer(DefaultAuthorizerConfig())
	engine := NewDefaultPolicyEngine()

	// Add a deny-all policy
	denyPolicy := &CustomPolicy{
		policyName: "deny-test",
		priority:   1000,
		enabled:    true,
		evaluator: func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
			return &AuthorizationResult{
				Allowed: false,
				Denied:  true,
				Reason:  "denied by policy",
			}, nil
		},
	}

	engine.AddPolicy(denyPolicy)
	auth.SetPolicyEngine(engine)

	ctx := context.Background()
	user := &User{
		ID:       "admin-1",
		Username: "admin",
		Roles:    []string{RoleAdmin},
	}

	req := &AuthorizationRequest{
		User:     user,
		Action:   ActionCreate,
		Resource: ResourceJobs,
	}

	result := auth.Authorize(ctx, req)

	// Policy should deny even though admin would normally allow
	assert.False(t, result.IsAllowed())
	assert.True(t, result.Denied)
	assert.Equal(t, "deny-test", result.DeniedBy)
}

// ============================================================================
// CONTEXT TESTS
// ============================================================================

func TestContextWithUserID(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithUserID(ctx, "user-123")

	userID := GetUserIDFromContext(ctx)
	assert.Equal(t, "user-123", userID)
}

func TestContextWithRequestID(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithRequestID(ctx, "req-456")

	requestID := getRequestID(ctx)
	assert.Equal(t, "req-456", requestID)
}

func TestContextWithIPAddress(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithIPAddress(ctx, "192.168.1.1")

	ip := getIPAddress(ctx)
	assert.Equal(t, "192.168.1.1", ip)
}

func TestContextWithUserAgent(t *testing.T) {
	ctx := context.Background()
	ctx = ContextWithUserAgent(ctx, "test-agent")

	ua := getUserAgent(ctx)
	assert.Equal(t, "test-agent", ua)
}
