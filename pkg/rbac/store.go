package rbac

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ============================================================================
// STORAGE INTERFACE
// ============================================================================

// Store defines the interface for RBAC data persistence
type Store interface {
	// Role operations
	GetRole(ctx context.Context, name string) (*Role, error)
	ListRoles(ctx context.Context) ([]*Role, error)
	CreateRole(ctx context.Context, role *Role) error
	UpdateRole(ctx context.Context, role *Role) error
	DeleteRole(ctx context.Context, name string) error

	// User operations
	GetUser(ctx context.Context, id string) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	ListUsers(ctx context.Context) ([]*User, error)
	CreateUser(ctx context.Context, user *User) error
	UpdateUser(ctx context.Context, user *User) error
	DeleteUser(ctx context.Context, id string) error

	// RoleBinding operations
	GetRoleBinding(ctx context.Context, id string) (*RoleBinding, error)
	ListRoleBindings(ctx context.Context, filter RoleBindingFilter) ([]*RoleBinding, error)
	CreateRoleBinding(ctx context.Context, binding *RoleBinding) error
	DeleteRoleBinding(ctx context.Context, id string) error
	DeleteRoleBindingsByUser(ctx context.Context, userID string) error
	DeleteRoleBindingsByRole(ctx context.Context, roleName string) error

	// Bulk operations
	CreateRoleBindings(ctx context.Context, bindings []*RoleBinding) error

	// Close closes the store connection
	Close() error
}

// RoleBindingFilter represents a filter for listing role bindings
type RoleBindingFilter struct {
	UserID    string
	Group     string
	RoleName  string
	Namespace string
	ClusterID string
	Team      string
	Active    *bool // If set, only return active/inactive bindings
}

// ============================================================================
// IN-MEMORY STORE
// ============================================================================

// MemoryStore provides an in-memory implementation of the Store interface
type MemoryStore struct {
	roles        map[string]*Role
	users        map[string]*User           // id -> user
	usersByName  map[string]*User           // username -> user
	roleBindings map[string]*RoleBinding    // id -> binding
	userBindings map[string][]*RoleBinding  // userID -> bindings
	groupBindings map[string][]*RoleBinding // group -> bindings
	mu           RWMutex
}

// NewMemoryStore creates a new in-memory store
func NewMemoryStore() *MemoryStore {
	store := &MemoryStore{
		roles:         make(map[string]*Role),
		users:         make(map[string]*User),
		usersByName:   make(map[string]*User),
		roleBindings:  make(map[string]*RoleBinding),
		userBindings:  make(map[string][]*RoleBinding),
		groupBindings: make(map[string][]*RoleBinding),
		mu:            &stdRWMutex{},
	}

	// Initialize with default roles
	for _, role := range GetDefaultRoles() {
		roleCopy := role
		store.roles[role.Name] = &roleCopy
	}

	return store
}

// ============================================================================
// ROLE OPERATIONS
// ============================================================================

func (s *MemoryStore) GetRole(ctx context.Context, name string) (*Role, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	role, exists := s.roles[name]
	if !exists {
		return nil, fmt.Errorf("role not found: %s", name)
	}

	// Return a copy
	roleCopy := *role
	return &roleCopy, nil
}

func (s *MemoryStore) ListRoles(ctx context.Context) ([]*Role, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	roles := make([]*Role, 0, len(s.roles))
	for _, role := range s.roles {
		roleCopy := *role
		roles = append(roles, &roleCopy)
	}

	return roles, nil
}

func (s *MemoryStore) CreateRole(ctx context.Context, role *Role) error {
	if role == nil {
		return fmt.Errorf("nil role")
	}

	if err := role.Validate(); err != nil {
		return fmt.Errorf("invalid role: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.roles[role.Name]; exists {
		return fmt.Errorf("role already exists: %s", role.Name)
	}

	role.CreatedAt = time.Now()
	role.UpdatedAt = time.Now()

	roleCopy := *role
	s.roles[role.Name] = &roleCopy

	return nil
}

func (s *MemoryStore) UpdateRole(ctx context.Context, role *Role) error {
	if role == nil {
		return fmt.Errorf("nil role")
	}

	if err := role.Validate(); err != nil {
		return fmt.Errorf("invalid role: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.roles[role.Name]; !exists {
		return fmt.Errorf("role not found: %s", role.Name)
	}

	role.UpdatedAt = time.Now()

	roleCopy := *role
	s.roles[role.Name] = &roleCopy

	return nil
}

func (s *MemoryStore) DeleteRole(ctx context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Don't allow deleting default roles
	for _, r := range GetDefaultRoles() {
		if r.Name == name {
			return fmt.Errorf("cannot delete default role: %s", name)
		}
	}

	delete(s.roles, name)

	return nil
}

// ============================================================================
// USER OPERATIONS
// ============================================================================

func (s *MemoryStore) GetUser(ctx context.Context, id string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.users[id]
	if !exists {
		return nil, fmt.Errorf("user not found: %s", id)
	}

	// Return a copy
	userCopy := *user
	return &userCopy, nil
}

func (s *MemoryStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	user, exists := s.usersByName[username]
	if !exists {
		return nil, fmt.Errorf("user not found: %s", username)
	}

	// Return a copy
	userCopy := *user
	return &userCopy, nil
}

func (s *MemoryStore) ListUsers(ctx context.Context) ([]*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	users := make([]*User, 0, len(s.users))
	for _, user := range s.users {
		userCopy := *user
		users = append(users, &userCopy)
	}

	return users, nil
}

func (s *MemoryStore) CreateUser(ctx context.Context, user *User) error {
	if user == nil {
		return fmt.Errorf("nil user")
	}

	if err := user.Validate(); err != nil {
		return fmt.Errorf("invalid user: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[user.ID]; exists {
		return fmt.Errorf("user already exists: %s", user.ID)
	}

	if _, exists := s.usersByName[user.Username]; exists {
		return fmt.Errorf("username already exists: %s", user.Username)
	}

	user.CreatedAt = time.Now()

	userCopy := *user
	s.users[user.ID] = &userCopy
	s.usersByName[user.Username] = &userCopy

	return nil
}

func (s *MemoryStore) UpdateUser(ctx context.Context, user *User) error {
	if user == nil {
		return fmt.Errorf("nil user")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, exists := s.users[user.ID]
	if !exists {
		return fmt.Errorf("user not found: %s", user.ID)
	}

	// If username is changing, update the index
	if existing.Username != user.Username {
		if _, nameExists := s.usersByName[user.Username]; nameExists {
			return fmt.Errorf("username already exists: %s", user.Username)
		}
		delete(s.usersByName, existing.Username)
	}

	userCopy := *user
	s.users[user.ID] = &userCopy
	s.usersByName[user.Username] = &userCopy

	return nil
}

func (s *MemoryStore) DeleteUser(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	user, exists := s.users[id]
	if !exists {
		return fmt.Errorf("user not found: %s", id)
	}

	// Delete user
	delete(s.users, id)
	delete(s.usersByName, user.Username)

	// Delete associated role bindings (cascade delete)
	if bindings, exists := s.userBindings[id]; exists {
		for _, binding := range bindings {
			delete(s.roleBindings, binding.ID)
		}
	}
	delete(s.userBindings, id)

	return nil
}

// ============================================================================
// ROLE BINDING OPERATIONS
// ============================================================================

func (s *MemoryStore) GetRoleBinding(ctx context.Context, id string) (*RoleBinding, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	binding, exists := s.roleBindings[id]
	if !exists {
		return nil, fmt.Errorf("role binding not found: %s", id)
	}

	// Return a copy
	bindingCopy := *binding
	return &bindingCopy, nil
}

func (s *MemoryStore) ListRoleBindings(ctx context.Context, filter RoleBindingFilter) ([]*RoleBinding, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	bindings := make([]*RoleBinding, 0)

	// If filtering by user
	if filter.UserID != "" {
		if userBindings, exists := s.userBindings[filter.UserID]; exists {
			for _, binding := range userBindings {
				if s.matchesFilter(binding, filter) {
					bindingCopy := *binding
					bindings = append(bindings, &bindingCopy)
				}
			}
		}
		return bindings, nil
	}

	// If filtering by group
	if filter.Group != "" {
		if groupBindings, exists := s.groupBindings[filter.Group]; exists {
			for _, binding := range groupBindings {
				if s.matchesFilter(binding, filter) {
					bindingCopy := *binding
					bindings = append(bindings, &bindingCopy)
				}
			}
		}
		return bindings, nil
	}

	// No filter, return all bindings
	for _, binding := range s.roleBindings {
		if s.matchesFilter(binding, filter) {
			bindingCopy := *binding
			bindings = append(bindings, &bindingCopy)
		}
	}

	return bindings, nil
}

func (s *MemoryStore) CreateRoleBinding(ctx context.Context, binding *RoleBinding) error {
	if binding == nil {
		return fmt.Errorf("nil binding")
	}

	if err := binding.Validate(); err != nil {
		return fmt.Errorf("invalid binding: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if binding.ID == "" {
		binding.ID = fmt.Sprintf("%s-%d", binding.RoleName, time.Now().UnixNano())
	}

	if _, exists := s.roleBindings[binding.ID]; exists {
		return fmt.Errorf("role binding already exists: %s", binding.ID)
	}

	binding.CreatedAt = time.Now()

	bindingCopy := *binding
	s.roleBindings[binding.ID] = &bindingCopy

	if binding.UserID != "" {
		s.userBindings[binding.UserID] = append(s.userBindings[binding.UserID], &bindingCopy)
	}

	if binding.Group != "" {
		s.groupBindings[binding.Group] = append(s.groupBindings[binding.Group], &bindingCopy)
	}

	return nil
}

func (s *MemoryStore) DeleteRoleBinding(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	binding, exists := s.roleBindings[id]
	if !exists {
		return fmt.Errorf("role binding not found: %s", id)
	}

	// Remove from user bindings
	if binding.UserID != "" {
		if bindings, exists := s.userBindings[binding.UserID]; exists {
			newBindings := make([]*RoleBinding, 0, len(bindings))
			for _, b := range bindings {
				if b.ID != id {
					newBindings = append(newBindings, b)
				}
			}
			s.userBindings[binding.UserID] = newBindings
		}
	}

	// Remove from group bindings
	if binding.Group != "" {
		if bindings, exists := s.groupBindings[binding.Group]; exists {
			newBindings := make([]*RoleBinding, 0, len(bindings))
			for _, b := range bindings {
				if b.ID != id {
					newBindings = append(newBindings, b)
				}
			}
			s.groupBindings[binding.Group] = newBindings
		}
	}

	delete(s.roleBindings, id)

	return nil
}

func (s *MemoryStore) DeleteRoleBindingsByUser(ctx context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	bindings, exists := s.userBindings[userID]
	if !exists {
		return nil
	}

	for _, binding := range bindings {
		delete(s.roleBindings, binding.ID)
	}

	delete(s.userBindings, userID)

	return nil
}

func (s *MemoryStore) DeleteRoleBindingsByRole(ctx context.Context, roleName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Collect binding IDs to delete
	toDelete := make([]string, 0)
	for id, binding := range s.roleBindings {
		if binding.RoleName == roleName {
			toDelete = append(toDelete, id)
		}
	}

	// Delete bindings
	for _, id := range toDelete {
		binding := s.roleBindings[id]

		// Remove from user bindings
		if binding.UserID != "" {
			if bindings, exists := s.userBindings[binding.UserID]; exists {
				newBindings := make([]*RoleBinding, 0, len(bindings))
				for _, b := range bindings {
					if b.ID != id {
						newBindings = append(newBindings, b)
					}
				}
				s.userBindings[binding.UserID] = newBindings
			}
		}

		// Remove from group bindings
		if binding.Group != "" {
			if bindings, exists := s.groupBindings[binding.Group]; exists {
				newBindings := make([]*RoleBinding, 0, len(bindings))
				for _, b := range bindings {
					if b.ID != id {
						newBindings = append(newBindings, b)
					}
				}
				s.groupBindings[binding.Group] = newBindings
			}
		}

		delete(s.roleBindings, id)
	}

	return nil
}

func (s *MemoryStore) CreateRoleBindings(ctx context.Context, bindings []*RoleBinding) error {
	for _, binding := range bindings {
		if err := s.CreateRoleBinding(ctx, binding); err != nil {
			return err
		}
	}
	return nil
}

func (s *MemoryStore) Close() error {
	// Nothing to close for in-memory store
	return nil
}

// matchesFilter checks if a binding matches the filter
func (s *MemoryStore) matchesFilter(binding *RoleBinding, filter RoleBindingFilter) bool {
	if filter.UserID != "" && binding.UserID != filter.UserID {
		return false
	}
	if filter.Group != "" && binding.Group != filter.Group {
		return false
	}
	if filter.RoleName != "" && binding.RoleName != filter.RoleName {
		return false
	}
	if filter.Namespace != "" && binding.Namespace != filter.Namespace {
		return false
	}
	if filter.ClusterID != "" && binding.ClusterID != filter.ClusterID {
		return false
	}
	if filter.Team != "" && binding.Team != filter.Team {
		return false
	}

	// Check if binding is active
	if filter.Active != nil {
		now := time.Now()
		isActive := true

		if binding.ExpiresAt != nil && now.After(*binding.ExpiresAt) {
			isActive = false
		}

		if binding.Conditions.TimeRange != nil {
			if now.Before(binding.Conditions.TimeRange.Start) || now.After(binding.Conditions.TimeRange.End) {
				isActive = false
			}
		}

		if isActive != *filter.Active {
			return false
		}
	}

	return true
}

// ============================================================================
// DATABASE STORE (POSTGRESQL)
// ============================================================================

// PostgreSQLStore implements Store using PostgreSQL
type PostgreSQLStore struct {
	db     Database
	logger Logger
}

// Database defines the database interface
type Database interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (Result, error)
	QueryContext(ctx context.Context, query string, args ...interface{}) (Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...interface{}) Row
	Close() error
}

// Result represents the result of a database query
type Result interface {
	RowsAffected() (int64, error)
}

// Rows represents database rows
type Rows interface {
	Close() error
	Err() error
	Next() bool
	Scan(dest ...interface{}) error
	Columns() ([]string, error)
}

// Row represents a single database row
type Row interface {
	Scan(dest ...interface{}) error
}

// Logger defines the logging interface
type Logger interface {
	Info(args ...interface{})
	Error(args ...interface{})
	Debug(args ...interface{})
	Warn(args ...interface{})
}

// NewPostgreSQLStore creates a new PostgreSQL-backed store
func NewPostgreSQLStore(db Database, logger Logger) *PostgreSQLStore {
	return &PostgreSQLStore{
		db:     db,
		logger: logger,
	}
}

// Placeholder implementations - in production, you'd implement the full SQL queries

func (s *PostgreSQLStore) GetRole(ctx context.Context, name string) (*Role, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) ListRoles(ctx context.Context) ([]*Role, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) CreateRole(ctx context.Context, role *Role) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) UpdateRole(ctx context.Context, role *Role) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) DeleteRole(ctx context.Context, name string) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) GetUser(ctx context.Context, id string) (*User, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) ListUsers(ctx context.Context) ([]*User, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) CreateUser(ctx context.Context, user *User) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) UpdateUser(ctx context.Context, user *User) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) DeleteUser(ctx context.Context, id string) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) GetRoleBinding(ctx context.Context, id string) (*RoleBinding, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) ListRoleBindings(ctx context.Context, filter RoleBindingFilter) ([]*RoleBinding, error) {
	// TODO: Implement SQL query
	return nil, fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) CreateRoleBinding(ctx context.Context, binding *RoleBinding) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) DeleteRoleBinding(ctx context.Context, id string) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) DeleteRoleBindingsByUser(ctx context.Context, userID string) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) DeleteRoleBindingsByRole(ctx context.Context, roleName string) error {
	// TODO: Implement SQL query
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) CreateRoleBindings(ctx context.Context, bindings []*RoleBinding) error {
	// TODO: Implement batch insert
	return fmt.Errorf("not implemented")
}

func (s *PostgreSQLStore) Close() error {
	return s.db.Close()
}

// ============================================================================
// RWMutex - simple read-write mutex
// ============================================================================

// RWMutex provides a simple read-write mutex interface
type RWMutex interface {
	RLock()
	RUnlock()
	Lock()
	Unlock()
}

// stdRWMutex wraps sync.RWMutex to implement the RWMutex interface
type stdRWMutex struct {
	mu sync.RWMutex
}

func (m *stdRWMutex) RLock()   { m.mu.RLock() }
func (m *stdRWMutex) RUnlock() { m.mu.RUnlock() }
func (m *stdRWMutex) Lock()    { m.mu.Lock() }
func (m *stdRWMutex) Unlock()  { m.mu.Unlock() }
