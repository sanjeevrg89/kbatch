package rbac

import (
	"context"
	"encoding/json"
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

// ============================================================================
// ROLE OPERATIONS (PostgreSQL)
// ============================================================================

func (s *PostgreSQLStore) GetRole(ctx context.Context, name string) (*Role, error) {
	if name == "" {
		return nil, fmt.Errorf("empty role name")
	}

	row := s.db.QueryRowContext(ctx,
		`SELECT name, description, permissions, created_at, updated_at, metadata
		 FROM rbac_roles WHERE name = $1`, name)

	role := &Role{}
	var permJSON, metaJSON []byte
	if err := row.Scan(&role.Name, &role.Description, &permJSON, &role.CreatedAt, &role.UpdatedAt, &metaJSON); err != nil {
		return nil, fmt.Errorf("role not found: %s: %w", name, err)
	}

	if len(permJSON) > 0 {
		if err := json.Unmarshal(permJSON, &role.Permissions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal permissions for role %s: %w", name, err)
		}
	}
	if len(metaJSON) > 0 {
		if err := json.Unmarshal(metaJSON, &role.Metadata); err != nil {
			return nil, fmt.Errorf("failed to unmarshal metadata for role %s: %w", name, err)
		}
	}

	return role, nil
}

func (s *PostgreSQLStore) ListRoles(ctx context.Context) ([]*Role, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT name, description, permissions, created_at, updated_at, metadata
		 FROM rbac_roles ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("failed to list roles: %w", err)
	}
	defer rows.Close()

	var roles []*Role
	for rows.Next() {
		role := &Role{}
		var permJSON, metaJSON []byte
		if err := rows.Scan(&role.Name, &role.Description, &permJSON, &role.CreatedAt, &role.UpdatedAt, &metaJSON); err != nil {
			return nil, fmt.Errorf("failed to scan role row: %w", err)
		}
		if len(permJSON) > 0 {
			if err := json.Unmarshal(permJSON, &role.Permissions); err != nil {
				return nil, fmt.Errorf("failed to unmarshal permissions: %w", err)
			}
		}
		if len(metaJSON) > 0 {
			if err := json.Unmarshal(metaJSON, &role.Metadata); err != nil {
				return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
			}
		}
		roles = append(roles, role)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating role rows: %w", err)
	}

	return roles, nil
}

func (s *PostgreSQLStore) CreateRole(ctx context.Context, role *Role) error {
	if role == nil {
		return fmt.Errorf("nil role")
	}
	if err := role.Validate(); err != nil {
		return fmt.Errorf("invalid role: %w", err)
	}

	now := time.Now()
	role.CreatedAt = now
	role.UpdatedAt = now

	permJSON, err := json.Marshal(role.Permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal permissions: %w", err)
	}
	metaJSON, err := json.Marshal(role.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO rbac_roles (name, description, permissions, created_at, updated_at, metadata)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		role.Name, role.Description, permJSON, role.CreatedAt, role.UpdatedAt, metaJSON)
	if err != nil {
		return fmt.Errorf("failed to create role %s: %w", role.Name, err)
	}

	return nil
}

func (s *PostgreSQLStore) UpdateRole(ctx context.Context, role *Role) error {
	if role == nil {
		return fmt.Errorf("nil role")
	}
	if err := role.Validate(); err != nil {
		return fmt.Errorf("invalid role: %w", err)
	}

	role.UpdatedAt = time.Now()

	permJSON, err := json.Marshal(role.Permissions)
	if err != nil {
		return fmt.Errorf("failed to marshal permissions: %w", err)
	}
	metaJSON, err := json.Marshal(role.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	result, err := s.db.ExecContext(ctx,
		`UPDATE rbac_roles SET description = $1, permissions = $2, updated_at = $3, metadata = $4
		 WHERE name = $5`,
		role.Description, permJSON, role.UpdatedAt, metaJSON, role.Name)
	if err != nil {
		return fmt.Errorf("failed to update role %s: %w", role.Name, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("role not found: %s", role.Name)
	}

	return nil
}

func (s *PostgreSQLStore) DeleteRole(ctx context.Context, name string) error {
	if name == "" {
		return fmt.Errorf("empty role name")
	}

	for _, r := range GetDefaultRoles() {
		if r.Name == name {
			return fmt.Errorf("cannot delete default role: %s", name)
		}
	}

	_, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_roles WHERE name = $1`, name)
	if err != nil {
		return fmt.Errorf("failed to delete role %s: %w", name, err)
	}

	return nil
}

// ============================================================================
// USER OPERATIONS (PostgreSQL)
// ============================================================================

func (s *PostgreSQLStore) GetUser(ctx context.Context, id string) (*User, error) {
	if id == "" {
		return nil, fmt.Errorf("empty user ID")
	}

	return s.scanUser(s.db.QueryRowContext(ctx,
		`SELECT id, username, email, full_name, roles, groups_, namespace, cluster_id,
		        team, attributes, created_at, last_login_at, disabled, disabled_by,
		        disabled_at, metadata
		 FROM rbac_users WHERE id = $1`, id))
}

func (s *PostgreSQLStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	if username == "" {
		return nil, fmt.Errorf("empty username")
	}

	return s.scanUser(s.db.QueryRowContext(ctx,
		`SELECT id, username, email, full_name, roles, groups_, namespace, cluster_id,
		        team, attributes, created_at, last_login_at, disabled, disabled_by,
		        disabled_at, metadata
		 FROM rbac_users WHERE username = $1`, username))
}

func (s *PostgreSQLStore) scanUser(row Row) (*User, error) {
	user := &User{}
	var rolesJSON, groupsJSON, attrsJSON, metaJSON []byte
	if err := row.Scan(
		&user.ID, &user.Username, &user.Email, &user.FullName,
		&rolesJSON, &groupsJSON, &user.Namespace, &user.ClusterID,
		&user.Team, &attrsJSON, &user.CreatedAt, &user.LastLoginAt,
		&user.Disabled, &user.DisabledBy, &user.DisabledAt, &metaJSON,
	); err != nil {
		return nil, fmt.Errorf("user not found: %w", err)
	}

	if len(rolesJSON) > 0 {
		if err := json.Unmarshal(rolesJSON, &user.Roles); err != nil {
			return nil, fmt.Errorf("failed to unmarshal roles: %w", err)
		}
	}
	if len(groupsJSON) > 0 {
		if err := json.Unmarshal(groupsJSON, &user.Groups); err != nil {
			return nil, fmt.Errorf("failed to unmarshal groups: %w", err)
		}
	}
	if len(attrsJSON) > 0 {
		if err := json.Unmarshal(attrsJSON, &user.Attributes); err != nil {
			return nil, fmt.Errorf("failed to unmarshal attributes: %w", err)
		}
	}
	if len(metaJSON) > 0 {
		if err := json.Unmarshal(metaJSON, &user.Metadata); err != nil {
			return nil, fmt.Errorf("failed to unmarshal metadata: %w", err)
		}
	}

	return user, nil
}

func (s *PostgreSQLStore) ListUsers(ctx context.Context) ([]*User, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, username, email, full_name, roles, groups_, namespace, cluster_id,
		        team, attributes, created_at, last_login_at, disabled, disabled_by,
		        disabled_at, metadata
		 FROM rbac_users ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	defer rows.Close()

	var users []*User
	for rows.Next() {
		user := &User{}
		var rolesJSON, groupsJSON, attrsJSON, metaJSON []byte
		if err := rows.Scan(
			&user.ID, &user.Username, &user.Email, &user.FullName,
			&rolesJSON, &groupsJSON, &user.Namespace, &user.ClusterID,
			&user.Team, &attrsJSON, &user.CreatedAt, &user.LastLoginAt,
			&user.Disabled, &user.DisabledBy, &user.DisabledAt, &metaJSON,
		); err != nil {
			return nil, fmt.Errorf("failed to scan user row: %w", err)
		}
		if len(rolesJSON) > 0 {
			json.Unmarshal(rolesJSON, &user.Roles)
		}
		if len(groupsJSON) > 0 {
			json.Unmarshal(groupsJSON, &user.Groups)
		}
		if len(attrsJSON) > 0 {
			json.Unmarshal(attrsJSON, &user.Attributes)
		}
		if len(metaJSON) > 0 {
			json.Unmarshal(metaJSON, &user.Metadata)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return users, nil
}

func (s *PostgreSQLStore) CreateUser(ctx context.Context, user *User) error {
	if user == nil {
		return fmt.Errorf("nil user")
	}
	if err := user.Validate(); err != nil {
		return fmt.Errorf("invalid user: %w", err)
	}

	user.CreatedAt = time.Now()

	rolesJSON, err := json.Marshal(user.Roles)
	if err != nil {
		return fmt.Errorf("failed to marshal roles: %w", err)
	}
	groupsJSON, err := json.Marshal(user.Groups)
	if err != nil {
		return fmt.Errorf("failed to marshal groups: %w", err)
	}
	attrsJSON, err := json.Marshal(user.Attributes)
	if err != nil {
		return fmt.Errorf("failed to marshal attributes: %w", err)
	}
	metaJSON, err := json.Marshal(user.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO rbac_users (id, username, email, full_name, roles, groups_, namespace,
		                         cluster_id, team, attributes, created_at, last_login_at,
		                         disabled, disabled_by, disabled_at, metadata)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		user.ID, user.Username, user.Email, user.FullName,
		rolesJSON, groupsJSON, user.Namespace, user.ClusterID,
		user.Team, attrsJSON, user.CreatedAt, user.LastLoginAt,
		user.Disabled, user.DisabledBy, user.DisabledAt, metaJSON)
	if err != nil {
		return fmt.Errorf("failed to create user %s: %w", user.ID, err)
	}

	return nil
}

func (s *PostgreSQLStore) UpdateUser(ctx context.Context, user *User) error {
	if user == nil {
		return fmt.Errorf("nil user")
	}
	if user.ID == "" {
		return fmt.Errorf("invalid user: missing ID")
	}

	rolesJSON, err := json.Marshal(user.Roles)
	if err != nil {
		return fmt.Errorf("failed to marshal roles: %w", err)
	}
	groupsJSON, err := json.Marshal(user.Groups)
	if err != nil {
		return fmt.Errorf("failed to marshal groups: %w", err)
	}
	attrsJSON, err := json.Marshal(user.Attributes)
	if err != nil {
		return fmt.Errorf("failed to marshal attributes: %w", err)
	}
	metaJSON, err := json.Marshal(user.Metadata)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	result, err := s.db.ExecContext(ctx,
		`UPDATE rbac_users SET username = $1, email = $2, full_name = $3, roles = $4,
		        groups_ = $5, namespace = $6, cluster_id = $7, team = $8, attributes = $9,
		        last_login_at = $10, disabled = $11, disabled_by = $12, disabled_at = $13,
		        metadata = $14
		 WHERE id = $15`,
		user.Username, user.Email, user.FullName, rolesJSON,
		groupsJSON, user.Namespace, user.ClusterID, user.Team, attrsJSON,
		user.LastLoginAt, user.Disabled, user.DisabledBy, user.DisabledAt,
		metaJSON, user.ID)
	if err != nil {
		return fmt.Errorf("failed to update user %s: %w", user.ID, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("user not found: %s", user.ID)
	}

	return nil
}

func (s *PostgreSQLStore) DeleteUser(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("empty user ID")
	}

	// Cascade: delete role bindings for the user first
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_role_bindings WHERE user_id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete role bindings for user %s: %w", id, err)
	}

	result, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_users WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete user %s: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("user not found: %s", id)
	}

	return nil
}

// ============================================================================
// ROLE BINDING OPERATIONS (PostgreSQL)
// ============================================================================

func (s *PostgreSQLStore) GetRoleBinding(ctx context.Context, id string) (*RoleBinding, error) {
	if id == "" {
		return nil, fmt.Errorf("empty binding ID")
	}

	row := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, group_name, role_name, namespace, cluster_id, team,
		        created_at, created_by, expires_at, conditions
		 FROM rbac_role_bindings WHERE id = $1`, id)

	return s.scanRoleBinding(row)
}

func (s *PostgreSQLStore) scanRoleBinding(row Row) (*RoleBinding, error) {
	binding := &RoleBinding{}
	var condJSON []byte
	if err := row.Scan(
		&binding.ID, &binding.UserID, &binding.Group, &binding.RoleName,
		&binding.Namespace, &binding.ClusterID, &binding.Team,
		&binding.CreatedAt, &binding.CreatedBy, &binding.ExpiresAt, &condJSON,
	); err != nil {
		return nil, fmt.Errorf("role binding not found: %w", err)
	}

	if len(condJSON) > 0 {
		if err := json.Unmarshal(condJSON, &binding.Conditions); err != nil {
			return nil, fmt.Errorf("failed to unmarshal conditions: %w", err)
		}
	}

	return binding, nil
}

func (s *PostgreSQLStore) ListRoleBindings(ctx context.Context, filter RoleBindingFilter) ([]*RoleBinding, error) {
	query := `SELECT id, user_id, group_name, role_name, namespace, cluster_id, team,
	                 created_at, created_by, expires_at, conditions
	          FROM rbac_role_bindings WHERE 1=1`
	args := make([]interface{}, 0)
	argIdx := 1

	if filter.UserID != "" {
		query += fmt.Sprintf(" AND user_id = $%d", argIdx)
		args = append(args, filter.UserID)
		argIdx++
	}
	if filter.Group != "" {
		query += fmt.Sprintf(" AND group_name = $%d", argIdx)
		args = append(args, filter.Group)
		argIdx++
	}
	if filter.RoleName != "" {
		query += fmt.Sprintf(" AND role_name = $%d", argIdx)
		args = append(args, filter.RoleName)
		argIdx++
	}
	if filter.Namespace != "" {
		query += fmt.Sprintf(" AND namespace = $%d", argIdx)
		args = append(args, filter.Namespace)
		argIdx++
	}
	if filter.ClusterID != "" {
		query += fmt.Sprintf(" AND cluster_id = $%d", argIdx)
		args = append(args, filter.ClusterID)
		argIdx++
	}
	if filter.Team != "" {
		query += fmt.Sprintf(" AND team = $%d", argIdx)
		args = append(args, filter.Team)
		argIdx++
	}
	if filter.Active != nil {
		if *filter.Active {
			query += " AND (expires_at IS NULL OR expires_at > NOW())"
		} else {
			query += " AND expires_at IS NOT NULL AND expires_at <= NOW()"
		}
	}

	query += " ORDER BY created_at DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list role bindings: %w", err)
	}
	defer rows.Close()

	var bindings []*RoleBinding
	for rows.Next() {
		binding := &RoleBinding{}
		var condJSON []byte
		if err := rows.Scan(
			&binding.ID, &binding.UserID, &binding.Group, &binding.RoleName,
			&binding.Namespace, &binding.ClusterID, &binding.Team,
			&binding.CreatedAt, &binding.CreatedBy, &binding.ExpiresAt, &condJSON,
		); err != nil {
			return nil, fmt.Errorf("failed to scan role binding row: %w", err)
		}
		if len(condJSON) > 0 {
			json.Unmarshal(condJSON, &binding.Conditions)
		}
		bindings = append(bindings, binding)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating role binding rows: %w", err)
	}

	return bindings, nil
}

func (s *PostgreSQLStore) CreateRoleBinding(ctx context.Context, binding *RoleBinding) error {
	if binding == nil {
		return fmt.Errorf("nil binding")
	}
	if err := binding.Validate(); err != nil {
		return fmt.Errorf("invalid binding: %w", err)
	}

	if binding.ID == "" {
		binding.ID = fmt.Sprintf("%s-%d", binding.RoleName, time.Now().UnixNano())
	}
	binding.CreatedAt = time.Now()

	condJSON, err := json.Marshal(binding.Conditions)
	if err != nil {
		return fmt.Errorf("failed to marshal conditions: %w", err)
	}

	_, err = s.db.ExecContext(ctx,
		`INSERT INTO rbac_role_bindings (id, user_id, group_name, role_name, namespace,
		                                 cluster_id, team, created_at, created_by,
		                                 expires_at, conditions)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		binding.ID, binding.UserID, binding.Group, binding.RoleName,
		binding.Namespace, binding.ClusterID, binding.Team,
		binding.CreatedAt, binding.CreatedBy, binding.ExpiresAt, condJSON)
	if err != nil {
		return fmt.Errorf("failed to create role binding %s: %w", binding.ID, err)
	}

	return nil
}

func (s *PostgreSQLStore) DeleteRoleBinding(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("empty binding ID")
	}

	result, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_role_bindings WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete role binding %s: %w", id, err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check rows affected: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("role binding not found: %s", id)
	}

	return nil
}

func (s *PostgreSQLStore) DeleteRoleBindingsByUser(ctx context.Context, userID string) error {
	if userID == "" {
		return fmt.Errorf("empty user ID")
	}

	_, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_role_bindings WHERE user_id = $1`, userID)
	if err != nil {
		return fmt.Errorf("failed to delete role bindings for user %s: %w", userID, err)
	}

	return nil
}

func (s *PostgreSQLStore) DeleteRoleBindingsByRole(ctx context.Context, roleName string) error {
	if roleName == "" {
		return fmt.Errorf("empty role name")
	}

	_, err := s.db.ExecContext(ctx,
		`DELETE FROM rbac_role_bindings WHERE role_name = $1`, roleName)
	if err != nil {
		return fmt.Errorf("failed to delete role bindings for role %s: %w", roleName, err)
	}

	return nil
}

func (s *PostgreSQLStore) CreateRoleBindings(ctx context.Context, bindings []*RoleBinding) error {
	if len(bindings) == 0 {
		return nil
	}

	for _, binding := range bindings {
		if err := s.CreateRoleBinding(ctx, binding); err != nil {
			return fmt.Errorf("failed to create role binding in batch: %w", err)
		}
	}

	return nil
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
