package rbac

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ============================================================================
// ROLE TESTS
// ============================================================================

func TestRole_Validate_Valid(t *testing.T) {
	role := &Role{
		Name:        "test-role",
		Description: "A test role",
		Permissions: []Permission{
			{
				ID:       "perm-1",
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead, ActionCreate},
				Scope:    ScopeNamespace,
			},
		},
	}

	err := role.Validate()
	assert.NoError(t, err)
}

func TestRole_Validate_EmptyName(t *testing.T) {
	role := &Role{
		Description: "A test role",
		Permissions: []Permission{
			{
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead},
			},
		},
	}

	err := role.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrInvalidRoleName, err)
}

func TestRole_Validate_NoPermissions(t *testing.T) {
	role := &Role{
		Name:        "test-role",
		Description: "A test role",
		Permissions: []Permission{},
	}

	err := role.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrRoleHasNoPermissions, err)
}

func TestRole_Validate_InvalidPermission(t *testing.T) {
	role := &Role{
		Name:        "test-role",
		Description: "A test role",
		Permissions: []Permission{
			{
				Actions: []Action{ActionRead},
				// Missing resource
			},
		},
	}

	err := role.Validate()
	assert.Error(t, err)

	permErr, ok := err.(*PermissionValidationError)
	require.True(t, ok, "error should be PermissionValidationError")
	assert.Equal(t, 0, permErr.PermissionIndex)
}

// ============================================================================
// PERMISSION TESTS
// ============================================================================

func TestPermission_Validate_Valid(t *testing.T) {
	perm := &Permission{
		ID:       "perm-1",
		Resource: ResourceJobs,
		Actions:  []Action{ActionRead, ActionCreate},
		Scope:    ScopeNamespace,
	}

	err := perm.Validate()
	assert.NoError(t, err)
}

func TestPermission_Validate_NoResource(t *testing.T) {
	perm := &Permission{
		Actions: []Action{ActionRead},
		Scope:   ScopeNamespace,
	}

	err := perm.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrInvalidResource, err)
}

func TestPermission_Validate_NoActions(t *testing.T) {
	perm := &Permission{
		Resource: ResourceJobs,
		Actions:  []Action{},
		Scope:    ScopeNamespace,
	}

	err := perm.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrPermissionHasNoActions, err)
}

func TestPermission_Validate_DefaultScope(t *testing.T) {
	perm := &Permission{
		Resource: ResourceJobs,
		Actions:  []Action{ActionRead},
		Scope:    "", // Empty scope
	}

	err := perm.Validate()
	assert.NoError(t, err)
	assert.Equal(t, ScopeOwn, perm.Scope, "empty scope should default to ScopeOwn")
}

// ============================================================================
// USER TESTS
// ============================================================================

func TestUser_Validate_Valid(t *testing.T) {
	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Email:    "test@example.com",
		Roles:    []string{RoleUser},
	}

	err := user.Validate()
	assert.NoError(t, err)
}

func TestUser_Validate_NoID(t *testing.T) {
	user := &User{
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	err := user.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrInvalidUserID, err)
}

func TestUser_Validate_NoUsername(t *testing.T) {
	user := &User{
		ID:    "user-123",
		Roles: []string{RoleUser},
	}

	err := user.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrInvalidUsername, err)
}

func TestUser_Validate_NoRoles(t *testing.T) {
	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Roles:    []string{},
	}

	err := user.Validate()
	assert.NoError(t, err, "users with no roles should be valid (can get roles via bindings)")
}

// ============================================================================
// ROLE BINDING TESTS
// ============================================================================

func TestRoleBinding_Validate_Valid(t *testing.T) {
	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-123",
		RoleName:  RoleOperator,
		CreatedAt: time.Now(),
	}

	err := binding.Validate()
	assert.NoError(t, err)
}

func TestRoleBinding_Validate_NoID(t *testing.T) {
	binding := &RoleBinding{
		UserID:   "user-123",
		RoleName: RoleOperator,
	}

	err := binding.Validate()
	assert.NoError(t, err, "bindings with no ID should be valid (ID will be auto-generated)")
}

func TestRoleBinding_Validate_NoSubject(t *testing.T) {
	binding := &RoleBinding{
		ID:       "binding-1",
		RoleName: RoleOperator,
	}

	err := binding.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrBindingHasNoSubject, err)
}

func TestRoleBinding_Validate_NoRole(t *testing.T) {
	binding := &RoleBinding{
		ID:     "binding-1",
		UserID: "user-123",
	}

	err := binding.Validate()
	assert.Error(t, err)
	assert.Equal(t, ErrBindingHasNoRole, err)
}

func TestRoleBinding_Validate_GroupBinding(t *testing.T) {
	binding := &RoleBinding{
		ID:       "binding-1",
		Group:    "team-a",
		RoleName: RoleOperator,
	}

	err := binding.Validate()
	assert.NoError(t, err)
}

// ============================================================================
// DEFAULT ROLES TESTS
// ============================================================================

func TestGetDefaultRoles(t *testing.T) {
	roles := GetDefaultRoles()

	assert.Greater(t, len(roles), 0, "should have default roles")

	roleNames := make(map[string]bool)
	for _, role := range roles {
		roleNames[role.Name] = true

		// Validate each role
		err := role.Validate()
		assert.NoError(t, err, "default role %s should be valid", role.Name)
	}

	// Check expected roles exist
	assert.True(t, roleNames[RoleAdmin], "should have admin role")
	assert.True(t, roleNames[RoleOperator], "should have operator role")
	assert.True(t, roleNames[RoleUser], "should have user role")
	assert.True(t, roleNames[RoleViewer], "should have viewer role")
	assert.True(t, roleNames[RoleDeveloper], "should have developer role")
}

func TestDefaultRoles_AdminPermissions(t *testing.T) {
	roles := GetDefaultRoles()

	var adminRole *Role
	for _, r := range roles {
		if r.Name == RoleAdmin {
			adminRole = &r
			break
		}
	}

	require.NotNil(t, adminRole, "admin role should exist")

	assert.Len(t, adminRole.Permissions, 1, "admin should have one permission")
	assert.Equal(t, ResourceAll, adminRole.Permissions[0].Resource)
	assert.Contains(t, adminRole.Permissions[0].Actions, ActionAll)
	assert.Equal(t, ScopeAll, adminRole.Permissions[0].Scope)
}

func TestDefaultRoles_UserPermissions(t *testing.T) {
	roles := GetDefaultRoles()

	var userRole *Role
	for _, r := range roles {
		if r.Name == RoleUser {
			userRole = &r
			break
		}
	}

	require.NotNil(t, userRole, "user role should exist")

	// User should have job permissions
	hasJobPerm := false
	for _, perm := range userRole.Permissions {
		if perm.Resource == ResourceJobs {
			hasJobPerm = true
			assert.Contains(t, perm.Actions, ActionSubmitJob)
			assert.Equal(t, ScopeOwn, perm.Scope)
		}
	}

	assert.True(t, hasJobPerm, "user should have job permissions")
}

// ============================================================================
// AUTHORIZATION RESULT TESTS
// ============================================================================

func TestAuthorizationResult_IsAllowed(t *testing.T) {
	tests := []struct {
		name     string
		allowed  bool
		denied   bool
		expected bool
	}{
		{
			name:     "allowed and not denied",
			allowed:  true,
			denied:   false,
			expected: true,
		},
		{
			name:     "denied",
			allowed:  false,
			denied:   true,
			expected: false,
		},
		{
			name:     "not allowed and not denied",
			allowed:  false,
			denied:   false,
			expected: false,
		},
		{
			name:     "both allowed and denied (deny wins)",
			allowed:  true,
			denied:   true,
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := &AuthorizationResult{
				Allowed: tt.allowed,
				Denied:  tt.denied,
			}

			assert.Equal(t, tt.expected, result.IsAllowed())
		})
	}
}

// ============================================================================
// USER SUBJECT TESTS
// ============================================================================

func TestUserSubject(t *testing.T) {
	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Email:    "test@example.com",
		Roles:    []string{RoleUser, RoleViewer},
		Groups:   []string{"team-a", "team-b"},
		Attributes: map[string]string{
			"department": "engineering",
			"location":   "US",
		},
	}

	subject := NewUserSubject(user)

	assert.Equal(t, "user-123", subject.ID())
	assert.Equal(t, SubjectTypeUser, subject.Type())
	assert.Contains(t, subject.Roles(), RoleUser)
	assert.Contains(t, subject.Roles(), RoleViewer)
	assert.Contains(t, subject.Groups(), "team-a")
	assert.Equal(t, "engineering", subject.Attributes()["department"])
	assert.Equal(t, user, subject.User())
}

// ============================================================================
// CONSTRAINT TESTS
// ============================================================================

func TestConstraintTypes(t *testing.T) {
	assert.Equal(t, ConstraintType("label"), ConstraintTypeLabel)
	assert.Equal(t, ConstraintType("annotation"), ConstraintTypeAnnotation)
	assert.Equal(t, ConstraintType("attribute"), ConstraintTypeAttribute)
	assert.Equal(t, ConstraintType("time"), ConstraintTypeTime)
}

func TestConstraintOperations(t *testing.T) {
	assert.Equal(t, ConstraintOp("="), ConstraintOpEquals)
	assert.Equal(t, ConstraintOp("!="), ConstraintOpNotEquals)
	assert.Equal(t, ConstraintOp("contains"), ConstraintOpContains)
	assert.Equal(t, ConstraintOp("<"), ConstraintOpLessThan)
	assert.Equal(t, ConstraintOp(">"), ConstraintOpGreaterThan)
}

// ============================================================================
// SCOPE TESTS
// ============================================================================

func TestScopes(t *testing.T) {
	assert.Equal(t, Scope("own"), ScopeOwn)
	assert.Equal(t, Scope("team"), ScopeTeam)
	assert.Equal(t, Scope("namespace"), ScopeNamespace)
	assert.Equal(t, Scope("cluster"), ScopeCluster)
	assert.Equal(t, Scope("all"), ScopeAll)
}

// ============================================================================
// ACTION TESTS
// ============================================================================

func TestActions(t *testing.T) {
	// Core actions
	assert.Equal(t, Action("create"), ActionCreate)
	assert.Equal(t, Action("read"), ActionRead)
	assert.Equal(t, Action("update"), ActionUpdate)
	assert.Equal(t, Action("delete"), ActionDelete)
	assert.Equal(t, Action("list"), ActionList)
	assert.Equal(t, Action("execute"), ActionExecute)

	// QuantumHPC specific actions
	assert.Equal(t, Action("submit_job"), ActionSubmitJob)
	assert.Equal(t, Action("cancel_job"), ActionCancelJob)
	assert.Equal(t, Action("view_logs"), ActionViewLogs)
	assert.Equal(t, Action("manage_queue"), ActionManageQueue)
	assert.Equal(t, Action("manage_cluster"), ActionManageCluster)
	assert.Equal(t, Action("manage_users"), ActionManageUsers)
	assert.Equal(t, Action("view_metrics"), ActionViewMetrics)

	// Special actions
	assert.Equal(t, Action("admin"), ActionAdmin)
	assert.Equal(t, Action("*"), ActionAll)
}

// ============================================================================
// RESOURCE TESTS
// ============================================================================

func TestResources(t *testing.T) {
	assert.Equal(t, Resource("jobs"), ResourceJobs)
	assert.Equal(t, Resource("clusters"), ResourceClusters)
	assert.Equal(t, Resource("queues"), ResourceQueues)
	assert.Equal(t, Resource("nodes"), ResourceNodes)
	assert.Equal(t, Resource("users"), ResourceUsers)
	assert.Equal(t, Resource("roles"), ResourceRoles)
	assert.Equal(t, Resource("policies"), ResourcePolicies)
	assert.Equal(t, Resource("quotas"), ResourceQuotas)
	assert.Equal(t, Resource("audit_logs"), ResourceAuditLogs)
	assert.Equal(t, Resource("secrets"), ResourceSecrets)
	assert.Equal(t, Resource("metrics"), ResourceMetrics)
	assert.Equal(t, Resource("*"), ResourceAll)
}

// ============================================================================
// TIME RANGE TESTS
// ============================================================================

func TestTimeRange(t *testing.T) {
	start := time.Now()
	end := start.Add(2 * time.Hour)

	tr := &TimeRange{
		Start: start,
		End:   end,
	}

	assert.Equal(t, start, tr.Start)
	assert.Equal(t, end, tr.End)
}

// ============================================================================
// METADATA TESTS
// ============================================================================

func TestMetadata(t *testing.T) {
	metadata := make(Metadata)
	metadata["key1"] = "value1"
	metadata["key2"] = 123
	metadata["key3"] = map[string]string{"nested": "value"}

	assert.Equal(t, "value1", metadata["key1"])
	assert.Equal(t, 123, metadata["key2"])
	assert.NotNil(t, metadata["key3"])
}
