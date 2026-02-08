// Package security provides tests for RBAC functionality
package security

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockRBACStore is a mock implementation of RBACStore for testing
type mockRBACStore struct {
	roles        map[string]*Role
	users        map[string]*User
	roleBindings map[string][]*RoleBinding
	shouldFail   bool
}

func newMockRBACStore() *mockRBACStore {
	return &mockRBACStore{
		roles:        make(map[string]*Role),
		users:        make(map[string]*User),
		roleBindings: make(map[string][]*RoleBinding),
	}
}

func (m *mockRBACStore) GetRole(name string) (*Role, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	return m.roles[name], nil
}

func (m *mockRBACStore) ListRoles() ([]*Role, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	roles := make([]*Role, 0, len(m.roles))
	for _, role := range m.roles {
		roles = append(roles, role)
	}
	return roles, nil
}

func (m *mockRBACStore) CreateRole(role *Role) error {
	if m.shouldFail {
		return &mockError{}
	}
	m.roles[role.Name] = role
	return nil
}

func (m *mockRBACStore) UpdateRole(role *Role) error {
	if m.shouldFail {
		return &mockError{}
	}
	if _, exists := m.roles[role.Name]; !exists {
		return &mockError{}
	}
	m.roles[role.Name] = role
	return nil
}

func (m *mockRBACStore) DeleteRole(name string) error {
	if m.shouldFail {
		return &mockError{}
	}
	delete(m.roles, name)
	return nil
}

func (m *mockRBACStore) GetUser(id string) (*User, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	return m.users[id], nil
}

func (m *mockRBACStore) GetUserByUsername(username string) (*User, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	for _, user := range m.users {
		if user.Username == username {
			return user, nil
		}
	}
	return nil, &mockError{}
}

func (m *mockRBACStore) ListUsers() ([]*User, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	users := make([]*User, 0, len(m.users))
	for _, user := range m.users {
		users = append(users, user)
	}
	return users, nil
}

func (m *mockRBACStore) CreateUser(user *User) error {
	if m.shouldFail {
		return &mockError{}
	}
	m.users[user.ID] = user
	return nil
}

func (m *mockRBACStore) UpdateUser(user *User) error {
	if m.shouldFail {
		return &mockError{}
	}
	if _, exists := m.users[user.ID]; !exists {
		return &mockError{}
	}
	m.users[user.ID] = user
	return nil
}

func (m *mockRBACStore) DeleteUser(id string) error {
	if m.shouldFail {
		return &mockError{}
	}
	delete(m.users, id)
	return nil
}

func (m *mockRBACStore) GetRoleBindings(userID string) ([]*RoleBinding, error) {
	if m.shouldFail {
		return nil, &mockError{}
	}
	return m.roleBindings[userID], nil
}

func (m *mockRBACStore) CreateRoleBinding(binding *RoleBinding) error {
	if m.shouldFail {
		return &mockError{}
	}
	m.roleBindings[binding.UserID] = append(m.roleBindings[binding.UserID], binding)
	return nil
}

func (m *mockRBACStore) DeleteRoleBinding(id string) error {
	if m.shouldFail {
		return &mockError{}
	}
	for userID, bindings := range m.roleBindings {
		newBindings := make([]*RoleBinding, 0)
		for _, b := range bindings {
			if b.ID != id {
				newBindings = append(newBindings, b)
			}
		}
		m.roleBindings[userID] = newBindings
	}
	return nil
}

type mockError struct{}

func (m *mockError) Error() string {
	return "mock error"
}

func TestNewRBACManager(t *testing.T) {
	t.Run("creates manager with default roles", func(t *testing.T) {
		store := newMockRBACStore()
		manager := NewRBACManager(store)

		assert.NotNil(t, manager)

		// Verify default roles exist
		roles := manager.ListRoles()
		assert.Len(t, roles, 5) // admin, operator, developer, viewer, job_submitter
	})

	t.Run("creates manager with nil store", func(t *testing.T) {
		manager := NewRBACManager(nil)
		assert.NotNil(t, manager)

		// Should still have default roles
		roles := manager.ListRoles()
		assert.Len(t, roles, 5)
	})
}

func TestRBACManager_Authorize(t *testing.T) {
	t.Run("denies when user is nil", func(t *testing.T) {
		manager := NewRBACManager(nil)

		req := &AuthorizationRequest{
			User:     nil,
			Action:   ActionRead,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
		assert.Equal(t, "no user provided", result.Reason)
	})

	t.Run("denies when user is disabled", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"admin"},
			Disabled: true,
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionRead,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
		assert.Equal(t, "user is disabled", result.Reason)
	})

	t.Run("allows admin full access", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "admin-1",
			Username: "admin",
			Roles:    []string{"admin"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)
		assert.Equal(t, "admin", result.Role)
	})

	t.Run("allows user with specific permission", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionCreate,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)
	})

	t.Run("denies without permission", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "viewer-1",
			Username: "viewer",
			Roles:    []string{"viewer"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionCreate,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
		assert.Contains(t, result.Reason, "no role grants")
	})

	t.Run("respects scope restrictions", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:        "user-1",
			Username:  "testuser",
			Namespace: "team-a",
			Roles:     []string{"developer"},
		}

		// Same namespace - should allow
		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionRead,
			Resource:   ResourceJobs,
			Namespace:  "team-a",
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)

		// Different namespace - should deny
		req.Namespace = "team-b"
		result = manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
	})

	t.Run("respects own scope", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"job_submitter"},
		}

		// Own resource - should allow
		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionRead,
			Resource:   ResourceJobs,
			OwnerID:    "user-1",
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)

		// Different owner - should deny
		req.OwnerID = "user-2"
		result = manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
	})

	t.Run("handles unknown role gracefully", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"nonexistent_role"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionRead,
			Resource: ResourceJobs,
		}

		result := manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
	})
}

func TestRBACManager_RoleManagement(t *testing.T) {
	t.Run("gets existing role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		role, err := manager.GetRole("admin")
		require.NoError(t, err)
		assert.Equal(t, "admin", role.Name)
	})

	t.Run("returns error for non-existent role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		_, err := manager.GetRole("nonexistent")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("creates new role", func(t *testing.T) {
		store := newMockRBACStore()
		manager := NewRBACManager(store)

		newRole := &Role{
			Name:        "custom_role",
			Description: "A custom role",
			Permissions: []Permission{
				{
					Resource: ResourceJobs,
					Actions:  []Action{ActionRead},
					Scope:    ScopeAll,
				},
			},
		}

		err := manager.CreateRole(newRole)
		require.NoError(t, err)

		// Retrieve role
		retrieved, err := manager.GetRole("custom_role")
		require.NoError(t, err)
		assert.Equal(t, "custom_role", retrieved.Name)
		assert.NotZero(t, retrieved.CreatedAt)
	})

	t.Run("prevents duplicate role names", func(t *testing.T) {
		manager := NewRBACManager(nil)

		newRole := &Role{
			Name: "admin", // Already exists
		}

		err := manager.CreateRole(newRole)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")
	})

	t.Run("updates existing role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		// Create a new role
		newRole := &Role{
			Name: "updatable_role",
			Permissions: []Permission{
				{
					Resource: ResourceJobs,
					Actions:  []Action{ActionRead},
					Scope:    ScopeOwn,
				},
			},
		}

		err := manager.CreateRole(newRole)
		require.NoError(t, err)

		// Update the role
		updatedRole := &Role{
			Name: "updatable_role",
			Permissions: []Permission{
				{
					Resource: ResourceJobs,
					Actions:  []Action{ActionRead, ActionCreate},
					Scope:    ScopeAll,
				},
			},
		}

		err = manager.UpdateRole(updatedRole)
		require.NoError(t, err)

		// Verify update
		retrieved, err := manager.GetRole("updatable_role")
		require.NoError(t, err)
		assert.Len(t, retrieved.Permissions[0].Actions, 2)
	})

	t.Run("fails to update non-existent role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		role := &Role{
			Name: "nonexistent",
		}

		err := manager.UpdateRole(role)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("deletes custom role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		// Create a custom role
		newRole := &Role{
			Name: "deletable_role",
		}

		err := manager.CreateRole(newRole)
		require.NoError(t, err)

		// Delete it
		err = manager.DeleteRole("deletable_role")
		require.NoError(t, err)

		// Verify it's gone
		_, err = manager.GetRole("deletable_role")
		assert.Error(t, err)
	})

	t.Run("prevents deleting predefined roles", func(t *testing.T) {
		manager := NewRBACManager(nil)

		for _, role := range DefaultRoles {
			err := manager.DeleteRole(role.Name)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "cannot delete predefined role")
		}
	})

	t.Run("lists all roles", func(t *testing.T) {
		manager := NewRBACManager(nil)

		roles := manager.ListRoles()
		assert.Len(t, roles, 5) // Default roles

		// Add a custom role
		newRole := &Role{Name: "test_role"}
		manager.CreateRole(newRole)

		roles = manager.ListRoles()
		assert.Len(t, roles, 6)
	})
}

func TestRBACManager_UserManagement(t *testing.T) {
	t.Run("gets existing user", func(t *testing.T) {
		store := newMockRBACStore()
		manager := NewRBACManager(store)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		retrieved, err := manager.GetUser("user-1")
		require.NoError(t, err)
		assert.Equal(t, "testuser", retrieved.Username)
	})

	t.Run("returns error for non-existent user", func(t *testing.T) {
		manager := NewRBACManager(nil)

		_, err := manager.GetUser("nonexistent")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("creates new user", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "newuser",
			Email:    "newuser@example.com",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		retrieved, err := manager.GetUser("user-1")
		require.NoError(t, err)
		assert.Equal(t, "newuser", retrieved.Username)
		assert.NotZero(t, retrieved.CreatedAt)
	})
}

func TestRBACManager_RoleAssignment(t *testing.T) {
	t.Run("assigns role to user", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		err = manager.AssignRole("user-1", "viewer", "", "", "admin")
		require.NoError(t, err)

		// Verify user has role
		retrieved, err := manager.GetUser("user-1")
		require.NoError(t, err)
		assert.Contains(t, retrieved.Roles, "viewer")
	})

	t.Run("prevents duplicate role assignment", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		err = manager.AssignRole("user-1", "viewer", "", "", "admin")
		require.NoError(t, err)

		// Assign again - should be no-op
		err = manager.AssignRole("user-1", "viewer", "", "", "admin")
		require.NoError(t, err)

		retrieved, err := manager.GetUser("user-1")
		require.NoError(t, err)
		assert.Len(t, retrieved.Roles, 1)
	})

	t.Run("fails to assign non-existent role", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		err = manager.AssignRole("user-1", "nonexistent_role", "", "", "admin")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "role not found")
	})

	t.Run("fails to assign role to non-existent user", func(t *testing.T) {
		manager := NewRBACManager(nil)

		err := manager.AssignRole("nonexistent_user", "viewer", "", "", "admin")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "user not found")
	})

	t.Run("revokes role from user", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"viewer", "user"},
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		err = manager.AssignRole("user-1", "viewer", "", "", "admin")
		require.NoError(t, err)

		// Revoke one role
		err = manager.RevokeRole("user-1", "viewer")
		require.NoError(t, err)

		retrieved, err := manager.GetUser("user-1")
		require.NoError(t, err)
		assert.NotContains(t, retrieved.Roles, "viewer")
		assert.Contains(t, retrieved.Roles, "user")
	})

	t.Run("revoking non-existent role is no-op", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		err := manager.CreateUser(user)
		require.NoError(t, err)

		err = manager.RevokeRole("user-1", "nonexistent_role")
		require.NoError(t, err)
	})
}

func TestRBACManager_AuthorizationMiddleware(t *testing.T) {
	t.Run("authorizes with valid permissions", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		ctx := ContextWithUser(context.Background(), user)

		middleware := manager.AuthorizationMiddleware(ResourceJobs, ActionCreate)

		err := middleware(ctx, "", "", "")
		assert.NoError(t, err)
	})

	t.Run("denies without user in context", func(t *testing.T) {
		manager := NewRBACManager(nil)

		middleware := manager.AuthorizationMiddleware(ResourceJobs, ActionCreate)

		err := middleware(context.Background(), "", "", "")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unauthorized")
	})

	t.Run("denies with insufficient permissions", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "viewer-1",
			Username: "viewer",
			Roles:    []string{"viewer"},
		}

		ctx := ContextWithUser(context.Background(), user)

		middleware := manager.AuthorizationMiddleware(ResourceJobs, ActionCreate)

		err := middleware(ctx, "", "", "")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "forbidden")
	})
}

func TestContextHelpers_RBAC(t *testing.T) {
	t.Run("context with user", func(t *testing.T) {
		user := &User{
			ID:       "user-1",
			Username: "testuser",
		}

		ctx := context.Background()
		ctx = ContextWithUser(ctx, user)

		retrieved := UserFromContext(ctx)
		assert.Same(t, user, retrieved)
	})

	t.Run("user from empty context", func(t *testing.T) {
		ctx := context.Background()

		retrieved := UserFromContext(ctx)
		assert.Nil(t, retrieved)
	})
}

func TestPolicyEvaluator(t *testing.T) {
	t.Run("creates new evaluator", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()
		assert.NotNil(t, evaluator)
		assert.Empty(t, evaluator.rules)
	})

	t.Run("adds policy rule", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "test-rule",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
		}

		evaluator.AddRule(rule)
		assert.Len(t, evaluator.rules, 1)
	})

	t.Run("evaluates deny policy", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "deny-delete",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				Roles: []string{"user"},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)
		assert.Contains(t, result.Reason, "deny-delete")
	})

	t.Run("returns nil when no policy matches", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "deny-delete",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionRead, // Different action
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.Nil(t, result) // No matching policy, defer to RBAC
	})

	t.Run("matches wildcard action", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "deny-all-jobs",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionAll},
			Resources: []string{ResourceJobs},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionCreate,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)
	})

	t.Run("matches wildcard resource", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "deny-all",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceAll},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)
	})

	t.Run("matches role condition", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "admin-only",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceUsers},
			Condition: PolicyCondition{
				Roles: []string{"viewer", "user"}, // Only applies to these roles
			},
		}

		evaluator.AddRule(rule)

		viewerUser := &User{
			ID:       "viewer-1",
			Username: "viewer",
			Roles:    []string{"viewer"},
		}

		adminUser := &User{
			ID:       "admin-1",
			Username: "admin",
			Roles:    []string{"admin"},
		}

		// Viewer should be denied by policy
		req := &AuthorizationRequest{
			User:     viewerUser,
			Action:   ActionDelete,
			Resource: ResourceUsers,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)

		// Admin should not match the policy
		req.User = adminUser
		result = evaluator.Evaluate(context.Background(), req)
		assert.Nil(t, result)
	})

	t.Run("matches namespace condition", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "production-restriction",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				Namespaces: []string{"production"},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		// Production namespace - should match
		req := &AuthorizationRequest{
			User:      user,
			Action:    ActionDelete,
			Resource:  ResourceJobs,
			Namespace: "production",
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)

		// Different namespace - should not match
		req.Namespace = "development"
		result = evaluator.Evaluate(context.Background(), req)
		assert.Nil(t, result)
	})

	t.Run("matches namespace prefix", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "team-prefix",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				Namespaces: []string{"team-a"},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		// Should match prefix
		req := &AuthorizationRequest{
			User:      user,
			Action:    ActionDelete,
			Resource:  ResourceJobs,
			Namespace: "team-a/sub",
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)
	})

	t.Run("matches time range", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		now := time.Now()
		rule := &PolicyRule{
			Name: "business-hours-only",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				TimeRange: &TimeRange{
					Start: now.Add(-time.Hour),
					End:   now.Add(time.Hour),
				},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.NotNil(t, result)
		assert.False(t, result.Allowed)
	})

	t.Run("does not match expired time range", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "expired-rule",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				TimeRange: &TimeRange{
					Start: time.Now().Add(-24 * time.Hour),
					End:   time.Now().Add(-time.Hour),
				},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.Nil(t, result) // No match, time range expired
	})

	t.Run("does not match future time range", func(t *testing.T) {
		evaluator := NewPolicyEvaluator()

		rule := &PolicyRule{
			Name: "future-rule",
			Effect: PolicyEffectDeny,
			Actions: []Action{ActionDelete},
			Resources: []string{ResourceJobs},
			Condition: PolicyCondition{
				TimeRange: &TimeRange{
					Start: time.Now().Add(time.Hour),
					End:   time.Now().Add(2 * time.Hour),
				},
			},
		}

		evaluator.AddRule(rule)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"user"},
		}

		req := &AuthorizationRequest{
			User:     user,
			Action:   ActionDelete,
			Resource: ResourceJobs,
		}

		result := evaluator.Evaluate(context.Background(), req)
		assert.Nil(t, result) // No match, time range not started
	})
}

func TestDefaultRoles_RBAC(t *testing.T) {
	t.Run("admin role has all permissions", func(t *testing.T) {
		assert.Equal(t, "admin", RoleAdmin.Name)
		assert.Len(t, RoleAdmin.Permissions, 1)
		assert.Equal(t, ResourceAll, RoleAdmin.Permissions[0].Resource)
		assert.Equal(t, ScopeAll, RoleAdmin.Permissions[0].Scope)
	})

	t.Run("operator role has expected permissions", func(t *testing.T) {
		assert.Equal(t, "operator", RoleOperator.Name)
		assert.True(t, len(RoleOperator.Permissions) >= 3)

		// Should be able to manage jobs
		hasJobsPerm := false
		for _, perm := range RoleOperator.Permissions {
			if perm.Resource == ResourceJobs {
				hasJobsPerm = true
				assert.Contains(t, perm.Actions, ActionDelete)
			}
		}
		assert.True(t, hasJobsPerm)
	})

	t.Run("developer role has namespace-scoped permissions", func(t *testing.T) {
		assert.Equal(t, "developer", RoleDeveloper.Name)

		for _, perm := range RoleDeveloper.Permissions {
			if perm.Resource == ResourceJobs {
				assert.Equal(t, ScopeNamespace, perm.Scope)
			}
		}
	})

	t.Run("viewer role has read-only permissions", func(t *testing.T) {
		assert.Equal(t, "viewer", RoleViewer.Name)

		for _, perm := range RoleViewer.Permissions {
			for _, action := range perm.Actions {
				assert.Equal(t, ActionRead, action)
			}
		}
	})

	t.Run("job_submitter role has own-scoped permissions", func(t *testing.T) {
		assert.Equal(t, "job_submitter", RoleJobSubmitter.Name)

		for _, perm := range RoleJobSubmitter.Permissions {
			if perm.Resource == ResourceJobs {
				assert.Equal(t, ScopeOwn, perm.Scope)
			}
		}
	})
}

func TestRBACManager_ClusterScope(t *testing.T) {
	t.Run("cluster scope matches same cluster", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:        "user-1",
			Username:  "testuser",
			ClusterID: "cluster-1",
			Roles:     []string{"operator"},
		}

		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionRead,
			Resource:   ResourceClusters,
			ClusterID:  "cluster-1",
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)
	})

	t.Run("cluster scope denies different cluster", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:        "user-1",
			Username:  "testuser",
			ClusterID: "cluster-1",
			Roles:     []string{"operator"},
		}

		req := &AuthorizationRequest{
			User:       user,
			Action:     ActionUpdate,
			Resource:   ResourceClusters,
			ClusterID:  "cluster-2",
		}

		result := manager.Authorize(context.Background(), req)
		assert.False(t, result.Allowed)
	})

	t.Run("cluster scope allows when no cluster specified", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:        "user-1",
			Username:  "testuser",
			ClusterID: "cluster-1",
			Roles:     []string{"operator"},
		}

		req := &AuthorizationRequest{
			User:      user,
			Action:    ActionRead,
			Resource:  ResourceClusters,
			ClusterID: "", // No cluster specified
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed)
	})
}

func TestRBACManager_EmptyScenarios(t *testing.T) {
	t.Run("handles empty namespace in own scope", func(t *testing.T) {
		manager := NewRBACManager(nil)

		user := &User{
			ID:       "user-1",
			Username: "testuser",
			Roles:    []string{"job_submitter"},
		}

		req := &AuthorizationRequest{
			User:      user,
			Action:    ActionCreate,
			Resource:  ResourceJobs,
			OwnerID:   "", // No owner specified
		}

		result := manager.Authorize(context.Background(), req)
		assert.True(t, result.Allowed) // Own scope allows when no owner specified
	})
}
