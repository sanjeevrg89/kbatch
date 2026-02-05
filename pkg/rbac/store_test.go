package rbac

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// ============================================================================
// MEMORY STORE TESTS
// ============================================================================

func TestNewMemoryStore(t *testing.T) {
	store := NewMemoryStore()

	assert.NotNil(t, store)
	assert.NotNil(t, store.roles)
	assert.NotNil(t, store.users)
	assert.NotNil(t, store.usersByName)
	assert.NotNil(t, store.roleBindings)

	// Should have default roles
	roles, err := store.ListRoles(context.Background())
	assert.NoError(t, err)
	assert.Greater(t, len(roles), 0)
}

func TestMemoryStore_Role_CRUD(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create
	role := &Role{
		Name:        "test-role",
		Description: "A test role",
		Permissions: []Permission{
			{
				ID:       "perm-1",
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead},
				Scope:    ScopeNamespace,
			},
		},
	}

	err := store.CreateRole(ctx, role)
	assert.NoError(t, err)

	// Read
	retrieved, err := store.GetRole(ctx, "test-role")
	assert.NoError(t, err)
	assert.Equal(t, "test-role", retrieved.Name)
	assert.Equal(t, "A test role", retrieved.Description)

	// Update
	retrieved.Description = "Updated description"
	err = store.UpdateRole(ctx, retrieved)
	assert.NoError(t, err)

	updated, err := store.GetRole(ctx, "test-role")
	assert.NoError(t, err)
	assert.Equal(t, "Updated description", updated.Description)

	// Delete
	err = store.DeleteRole(ctx, "test-role")
	assert.NoError(t, err)

	_, err = store.GetRole(ctx, "test-role")
	assert.Error(t, err)
}

func TestMemoryStore_Role_Duplicate(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	role := &Role{
		Name:        "test-role",
		Description: "Test",
		Permissions: []Permission{
			{
				Resource: ResourceJobs,
				Actions:  []Action{ActionRead},
			},
		},
	}

	err := store.CreateRole(ctx, role)
	assert.NoError(t, err)

	// Try to create again
	err = store.CreateRole(ctx, role)
	assert.Error(t, err)
}

func TestMemoryStore_Role_DeleteDefault(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Try to delete a default role
	err := store.DeleteRole(ctx, RoleAdmin)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot delete default role")
}

func TestMemoryStore_User_CRUD(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create
	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Email:    "test@example.com",
		Roles:    []string{RoleUser},
	}

	err := store.CreateUser(ctx, user)
	assert.NoError(t, err)

	// Read by ID
	retrieved, err := store.GetUser(ctx, "user-123")
	assert.NoError(t, err)
	assert.Equal(t, "user-123", retrieved.ID)
	assert.Equal(t, "testuser", retrieved.Username)

	// Read by username
	retrieved, err = store.GetUserByUsername(ctx, "testuser")
	assert.NoError(t, err)
	assert.Equal(t, "user-123", retrieved.ID)

	// List
	users, err := store.ListUsers(ctx)
	assert.NoError(t, err)
	assert.GreaterOrEqual(t, len(users), 1)

	// Update
	retrieved.Email = "updated@example.com"
	err = store.UpdateUser(ctx, retrieved)
	assert.NoError(t, err)

	updated, err := store.GetUser(ctx, "user-123")
	assert.NoError(t, err)
	assert.Equal(t, "updated@example.com", updated.Email)

	// Delete
	err = store.DeleteUser(ctx, "user-123")
	assert.NoError(t, err)

	_, err = store.GetUser(ctx, "user-123")
	assert.Error(t, err)
}

func TestMemoryStore_User_DuplicateID(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	err := store.CreateUser(ctx, user)
	assert.NoError(t, err)

	// Try to create with same ID
	user2 := &User{
		ID:       "user-123",
		Username: "testuser2",
		Roles:    []string{RoleUser},
	}

	err = store.CreateUser(ctx, user2)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestMemoryStore_User_DuplicateUsername(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	user := &User{
		ID:       "user-123",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	err := store.CreateUser(ctx, user)
	assert.NoError(t, err)

	// Try to create with same username
	user2 := &User{
		ID:       "user-456",
		Username: "testuser",
		Roles:    []string{RoleUser},
	}

	err = store.CreateUser(ctx, user2)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "username already exists")
}

func TestMemoryStore_RoleBinding_CRUD(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create
	binding := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  RoleOperator,
		Namespace: "default",
		CreatedAt: time.Now(),
	}

	err := store.CreateRoleBinding(ctx, binding)
	assert.NoError(t, err)

	// Read
	retrieved, err := store.GetRoleBinding(ctx, "binding-1")
	assert.NoError(t, err)
	assert.Equal(t, "binding-1", retrieved.ID)
	assert.Equal(t, "user-1", retrieved.UserID)
	assert.Equal(t, RoleOperator, retrieved.RoleName)

	// List by user
	bindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 1)
	assert.Equal(t, "binding-1", bindings[0].ID)

	// Delete
	err = store.DeleteRoleBinding(ctx, "binding-1")
	assert.NoError(t, err)

	_, err = store.GetRoleBinding(ctx, "binding-1")
	assert.Error(t, err)
}

func TestMemoryStore_RoleBinding_GroupBinding(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	binding := &RoleBinding{
		ID:       "binding-1",
		Group:    "team-a",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	err := store.CreateRoleBinding(ctx, binding)
	assert.NoError(t, err)

	// List by group
	bindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		Group: "team-a",
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 1)
	assert.Equal(t, "team-a", bindings[0].Group)
}

func TestMemoryStore_RoleBinding_AutoID(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	binding := &RoleBinding{
		// No ID provided
		UserID:    "user-1",
		RoleName:  RoleUser,
		Namespace: "default",
		CreatedAt: time.Now(),
	}

	err := store.CreateRoleBinding(ctx, binding)
	assert.NoError(t, err)
	assert.NotEmpty(t, binding.ID, "ID should be auto-generated")
}

func TestMemoryStore_RoleBinding_Filter(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create multiple bindings
	bindings := []*RoleBinding{
		{
			ID:        "binding-1",
			UserID:    "user-1",
			RoleName:  RoleUser,
			Namespace: "default",
			CreatedAt: time.Now(),
		},
		{
			ID:        "binding-2",
			UserID:    "user-1",
			RoleName:  RoleOperator,
			Namespace: "default",
			CreatedAt: time.Now(),
		},
		{
			ID:        "binding-3",
			UserID:    "user-2",
			RoleName:  RoleUser,
			Namespace: "production",
			CreatedAt: time.Now(),
		},
	}

	for _, b := range bindings {
		err := store.CreateRoleBinding(ctx, b)
		assert.NoError(t, err)
	}

	// Filter by user
	results, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
	})
	assert.NoError(t, err)
	assert.Len(t, results, 2)

	// Filter by role
	results, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		RoleName: RoleUser,
	})
	assert.NoError(t, err)
	assert.Len(t, results, 2)

	// Filter by namespace
	results, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		Namespace: "default",
	})
	assert.NoError(t, err)
	assert.Len(t, results, 2)

	// Combined filter
	results, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID:    "user-1",
		Namespace: "default",
	})
	assert.NoError(t, err)
	assert.Len(t, results, 2)
}

func TestMemoryStore_RoleBinding_Expiration(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Expired binding
	past := time.Now().Add(-1 * time.Hour)
	binding1 := &RoleBinding{
		ID:        "binding-1",
		UserID:    "user-1",
		RoleName:  RoleUser,
		ExpiresAt: &past,
		CreatedAt: time.Now(),
	}

	// Active binding
	binding2 := &RoleBinding{
		ID:        "binding-2",
		UserID:    "user-1",
		RoleName:  RoleUser,
		CreatedAt: time.Now(),
	}

	store.CreateRoleBinding(ctx, binding1)
	store.CreateRoleBinding(ctx, binding2)

	// Filter for active bindings only
	active := true
	results, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
		Active: &active,
	})
	assert.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "binding-2", results[0].ID)

	// Filter for inactive bindings only
	inactive := false
	results, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
		Active: &inactive,
	})
	assert.NoError(t, err)
	assert.Len(t, results, 1)
	assert.Equal(t, "binding-1", results[0].ID)
}

func TestMemoryStore_DeleteRoleBindingsByUser(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create bindings for user-1
	binding1 := &RoleBinding{
		ID:       "binding-1",
		UserID:   "user-1",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	binding2 := &RoleBinding{
		ID:       "binding-2",
		UserID:   "user-2",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	store.CreateRoleBinding(ctx, binding1)
	store.CreateRoleBinding(ctx, binding2)

	// Delete all bindings for user-1
	err := store.DeleteRoleBindingsByUser(ctx, "user-1")
	assert.NoError(t, err)

	// user-1 bindings should be gone
	bindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 0)

	// user-2 bindings should still exist
	bindings, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-2",
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 1)
}

func TestMemoryStore_DeleteRoleBindingsByRole(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create bindings with different roles
	binding1 := &RoleBinding{
		ID:       "binding-1",
		UserID:   "user-1",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	binding2 := &RoleBinding{
		ID:       "binding-2",
		UserID:   "user-2",
		RoleName: RoleOperator,
		CreatedAt: time.Now(),
	}

	binding3 := &RoleBinding{
		ID:       "binding-3",
		UserID:   "user-3",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	store.CreateRoleBinding(ctx, binding1)
	store.CreateRoleBinding(ctx, binding2)
	store.CreateRoleBinding(ctx, binding3)

	// Delete all bindings with RoleUser
	err := store.DeleteRoleBindingsByRole(ctx, RoleUser)
	assert.NoError(t, err)

	// RoleUser bindings should be gone
	bindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		RoleName: RoleUser,
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 0)

	// RoleOperator bindings should still exist
	bindings, err = store.ListRoleBindings(ctx, RoleBindingFilter{
		RoleName: RoleOperator,
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 1)
}

func TestMemoryStore_CreateRoleBindings_Batch(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	bindings := []*RoleBinding{
		{
			ID:       "binding-1",
			UserID:   "user-1",
			RoleName: RoleUser,
			CreatedAt: time.Now(),
		},
		{
			ID:       "binding-2",
			UserID:   "user-2",
			RoleName: RoleUser,
			CreatedAt: time.Now(),
		},
	}

	err := store.CreateRoleBindings(ctx, bindings)
	assert.NoError(t, err)

	// Verify both were created
	allBindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{})
	assert.NoError(t, err)
	assert.Len(t, allBindings, 2)
}

func TestMemoryStore_Close(t *testing.T) {
	store := NewMemoryStore()

	err := store.Close()
	assert.NoError(t, err)
}

func TestMemoryStore_DeleteUser_Cascades(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Create user
	user := &User{
		ID:       "user-1",
		Username: "testuser",
		Roles:    []string{},
	}

	err := store.CreateUser(ctx, user)
	assert.NoError(t, err)

	// Create role bindings for user
	binding := &RoleBinding{
		ID:       "binding-1",
		UserID:   "user-1",
		RoleName: RoleUser,
		CreatedAt: time.Now(),
	}

	err = store.CreateRoleBinding(ctx, binding)
	assert.NoError(t, err)

	// Delete user
	err = store.DeleteUser(ctx, "user-1")
	assert.NoError(t, err)

	// User should be gone
	_, err = store.GetUser(ctx, "user-1")
	assert.Error(t, err)

	// Role bindings should also be gone
	bindings, err := store.ListRoleBindings(ctx, RoleBindingFilter{
		UserID: "user-1",
	})
	assert.NoError(t, err)
	assert.Len(t, bindings, 0)
}

// ============================================================================
// VALIDATION TESTS
// ============================================================================

func TestMemoryStore_InvalidInput(t *testing.T) {
	store := NewMemoryStore()
	ctx := context.Background()

	// Nil role
	err := store.CreateRole(ctx, nil)
	assert.Error(t, err)

	// Nil user
	err = store.CreateUser(ctx, nil)
	assert.Error(t, err)

	// Nil binding
	err = store.CreateRoleBinding(ctx, nil)
	assert.Error(t, err)

	// Invalid role
	invalidRole := &Role{
		Name: "test",
		// No permissions
	}
	err = store.CreateRole(ctx, invalidRole)
	assert.Error(t, err)

	// Invalid user
	invalidUser := &User{
		ID: "test",
		// No roles
	}
	err = store.CreateUser(ctx, invalidUser)
	assert.Error(t, err)

	// Invalid binding
	invalidBinding := &RoleBinding{
		ID: "test",
		// No user or group
	}
	err = store.CreateRoleBinding(ctx, invalidBinding)
	assert.Error(t, err)
}
