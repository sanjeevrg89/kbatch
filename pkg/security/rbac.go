// Package security implements world-class security features
// RBAC (Role-Based Access Control) with fine-grained permissions
package security

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// RBAC CORE TYPES
// ============================================================================

// Role represents a named set of permissions
type Role struct {
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Permissions []Permission `json:"permissions"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// Permission represents a specific action on a resource
type Permission struct {
	Resource string   `json:"resource"` // e.g., "jobs", "clusters", "users"
	Actions  []Action `json:"actions"`  // e.g., ["create", "read", "delete"]
	Scope    Scope    `json:"scope"`    // e.g., "own", "namespace", "all"
}

// Action represents an operation
type Action string

const (
	ActionCreate  Action = "create"
	ActionRead    Action = "read"
	ActionUpdate  Action = "update"
	ActionDelete  Action = "delete"
	ActionExecute Action = "execute"
	ActionAdmin   Action = "admin"
	ActionAll     Action = "*"
)

// Scope defines the scope of a permission
type Scope string

const (
	ScopeOwn       Scope = "own"       // Only own resources
	ScopeNamespace Scope = "namespace" // Resources in same namespace
	ScopeCluster   Scope = "cluster"   // Resources in same cluster
	ScopeAll       Scope = "all"       // All resources (admin)
)

// Resource types
const (
	ResourceJobs      = "jobs"
	ResourceClusters  = "clusters"
	ResourceUsers     = "users"
	ResourceQuotas    = "quotas"
	ResourcePolicies  = "policies"
	ResourceAuditLogs = "audit_logs"
	ResourceSecrets   = "secrets"
	ResourceMetrics   = "metrics"
	ResourceAll       = "*"
)

// User represents a user with roles
type User struct {
	ID          string            `json:"id"`
	Username    string            `json:"username"`
	Email       string            `json:"email"`
	Roles       []string          `json:"roles"`
	Namespace   string            `json:"namespace"`
	ClusterID   string            `json:"cluster_id,omitempty"`
	Attributes  map[string]string `json:"attributes,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	LastLoginAt time.Time         `json:"last_login_at,omitempty"`
	Disabled    bool              `json:"disabled"`
}

// RoleBinding binds a user to a role in a specific scope
type RoleBinding struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	RoleName  string    `json:"role_name"`
	Namespace string    `json:"namespace,omitempty"` // Empty = global
	ClusterID string    `json:"cluster_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	CreatedBy string    `json:"created_by"`
}

// ============================================================================
// PREDEFINED ROLES
// ============================================================================

var (
	// RoleAdmin has full access to everything
	RoleAdmin = Role{
		Name:        "admin",
		Description: "Full administrative access to all resources",
		Permissions: []Permission{
			{Resource: ResourceAll, Actions: []Action{ActionAll}, Scope: ScopeAll},
		},
	}

	// RoleOperator can manage clusters and jobs but not users
	RoleOperator = Role{
		Name:        "operator",
		Description: "Manage clusters and jobs across namespaces",
		Permissions: []Permission{
			{Resource: ResourceJobs, Actions: []Action{ActionCreate, ActionRead, ActionUpdate, ActionDelete}, Scope: ScopeAll},
			{Resource: ResourceClusters, Actions: []Action{ActionRead, ActionUpdate}, Scope: ScopeAll},
			{Resource: ResourceMetrics, Actions: []Action{ActionRead}, Scope: ScopeAll},
			{Resource: ResourceAuditLogs, Actions: []Action{ActionRead}, Scope: ScopeAll},
		},
	}

	// RoleDeveloper can manage their own jobs
	RoleDeveloper = Role{
		Name:        "developer",
		Description: "Submit and manage jobs in own namespace",
		Permissions: []Permission{
			{Resource: ResourceJobs, Actions: []Action{ActionCreate, ActionRead, ActionUpdate, ActionDelete}, Scope: ScopeNamespace},
			{Resource: ResourceClusters, Actions: []Action{ActionRead}, Scope: ScopeAll},
			{Resource: ResourceQuotas, Actions: []Action{ActionRead}, Scope: ScopeNamespace},
			{Resource: ResourceMetrics, Actions: []Action{ActionRead}, Scope: ScopeNamespace},
		},
	}

	// RoleViewer can only read
	RoleViewer = Role{
		Name:        "viewer",
		Description: "Read-only access to jobs and clusters",
		Permissions: []Permission{
			{Resource: ResourceJobs, Actions: []Action{ActionRead}, Scope: ScopeNamespace},
			{Resource: ResourceClusters, Actions: []Action{ActionRead}, Scope: ScopeAll},
			{Resource: ResourceMetrics, Actions: []Action{ActionRead}, Scope: ScopeNamespace},
		},
	}

	// RoleJobSubmitter can only submit jobs
	RoleJobSubmitter = Role{
		Name:        "job_submitter",
		Description: "Submit jobs only (for CI/CD pipelines)",
		Permissions: []Permission{
			{Resource: ResourceJobs, Actions: []Action{ActionCreate, ActionRead}, Scope: ScopeOwn},
			{Resource: ResourceClusters, Actions: []Action{ActionRead}, Scope: ScopeAll},
		},
	}

	// DefaultRoles is the list of predefined roles
	DefaultRoles = []Role{RoleAdmin, RoleOperator, RoleDeveloper, RoleViewer, RoleJobSubmitter}
)

// ============================================================================
// RBAC MANAGER
// ============================================================================

// RBACManager manages roles, users, and authorization
type RBACManager struct {
	mu           sync.RWMutex
	roles        map[string]*Role
	users        map[string]*User
	roleBindings map[string][]*RoleBinding // userID -> bindings
	store        RBACStore                 // Persistent storage
}

// RBACStore is the interface for persistent RBAC storage
type RBACStore interface {
	// Roles
	GetRole(name string) (*Role, error)
	ListRoles() ([]*Role, error)
	CreateRole(role *Role) error
	UpdateRole(role *Role) error
	DeleteRole(name string) error

	// Users
	GetUser(id string) (*User, error)
	GetUserByUsername(username string) (*User, error)
	ListUsers() ([]*User, error)
	CreateUser(user *User) error
	UpdateUser(user *User) error
	DeleteUser(id string) error

	// Role Bindings
	GetRoleBindings(userID string) ([]*RoleBinding, error)
	CreateRoleBinding(binding *RoleBinding) error
	DeleteRoleBinding(id string) error
}

// NewRBACManager creates a new RBAC manager
func NewRBACManager(store RBACStore) *RBACManager {
	m := &RBACManager{
		roles:        make(map[string]*Role),
		users:        make(map[string]*User),
		roleBindings: make(map[string][]*RoleBinding),
		store:        store,
	}

	// Load default roles
	for _, role := range DefaultRoles {
		r := role // Copy
		m.roles[role.Name] = &r
	}

	return m
}

// ============================================================================
// AUTHORIZATION
// ============================================================================

// AuthorizationRequest represents a request to check authorization
type AuthorizationRequest struct {
	User       *User
	Action     Action
	Resource   string
	ResourceID string // Specific resource ID (e.g., job ID)
	Namespace  string
	ClusterID  string
	OwnerID    string // Owner of the resource being accessed
}

// AuthorizationResult contains the result of an authorization check
type AuthorizationResult struct {
	Allowed bool
	Reason  string
	Role    string // Which role granted access (if allowed)
}

// Authorize checks if a user is authorized to perform an action
func (m *RBACManager) Authorize(ctx context.Context, req *AuthorizationRequest) *AuthorizationResult {
	if req.User == nil {
		return &AuthorizationResult{
			Allowed: false,
			Reason:  "no user provided",
		}
	}

	if req.User.Disabled {
		return &AuthorizationResult{
			Allowed: false,
			Reason:  "user is disabled",
		}
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	// Check each role the user has
	for _, roleName := range req.User.Roles {
		role, ok := m.roles[roleName]
		if !ok {
			continue
		}

		// Check if any permission in this role grants access
		for _, perm := range role.Permissions {
			if m.permissionMatches(perm, req) {
				return &AuthorizationResult{
					Allowed: true,
					Reason:  fmt.Sprintf("granted by role %s", roleName),
					Role:    roleName,
				}
			}
		}
	}

	return &AuthorizationResult{
		Allowed: false,
		Reason:  fmt.Sprintf("no role grants %s access to %s", req.Action, req.Resource),
	}
}

// permissionMatches checks if a permission matches the request
func (m *RBACManager) permissionMatches(perm Permission, req *AuthorizationRequest) bool {
	// Check resource
	if perm.Resource != ResourceAll && perm.Resource != req.Resource {
		return false
	}

	// Check action
	actionMatches := false
	for _, a := range perm.Actions {
		if a == ActionAll || a == req.Action {
			actionMatches = true
			break
		}
	}
	if !actionMatches {
		return false
	}

	// Check scope
	switch perm.Scope {
	case ScopeAll:
		return true
	case ScopeCluster:
		return req.ClusterID == "" || req.User.ClusterID == "" || req.User.ClusterID == req.ClusterID
	case ScopeNamespace:
		return req.Namespace == "" || req.User.Namespace == "" || req.User.Namespace == req.Namespace
	case ScopeOwn:
		return req.OwnerID == "" || req.OwnerID == req.User.ID
	default:
		return false
	}
}

// ============================================================================
// ROLE MANAGEMENT
// ============================================================================

// GetRole returns a role by name
func (m *RBACManager) GetRole(name string) (*Role, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	role, ok := m.roles[name]
	if !ok {
		return nil, fmt.Errorf("role not found: %s", name)
	}
	return role, nil
}

// CreateRole creates a new role
func (m *RBACManager) CreateRole(role *Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.roles[role.Name]; exists {
		return fmt.Errorf("role already exists: %s", role.Name)
	}

	role.CreatedAt = time.Now()
	role.UpdatedAt = time.Now()
	m.roles[role.Name] = role

	if m.store != nil {
		return m.store.CreateRole(role)
	}
	return nil
}

// UpdateRole updates an existing role
func (m *RBACManager) UpdateRole(role *Role) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.roles[role.Name]; !exists {
		return fmt.Errorf("role not found: %s", role.Name)
	}

	role.UpdatedAt = time.Now()
	m.roles[role.Name] = role

	if m.store != nil {
		return m.store.UpdateRole(role)
	}
	return nil
}

// DeleteRole deletes a role
func (m *RBACManager) DeleteRole(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Don't allow deleting predefined roles
	for _, r := range DefaultRoles {
		if r.Name == name {
			return fmt.Errorf("cannot delete predefined role: %s", name)
		}
	}

	delete(m.roles, name)

	if m.store != nil {
		return m.store.DeleteRole(name)
	}
	return nil
}

// ListRoles returns all roles
func (m *RBACManager) ListRoles() []*Role {
	m.mu.RLock()
	defer m.mu.RUnlock()

	roles := make([]*Role, 0, len(m.roles))
	for _, role := range m.roles {
		roles = append(roles, role)
	}
	return roles
}

// ============================================================================
// USER MANAGEMENT
// ============================================================================

// GetUser returns a user by ID
func (m *RBACManager) GetUser(id string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	user, ok := m.users[id]
	if !ok {
		if m.store != nil {
			return m.store.GetUser(id)
		}
		return nil, fmt.Errorf("user not found: %s", id)
	}
	return user, nil
}

// CreateUser creates a new user
func (m *RBACManager) CreateUser(user *User) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	user.CreatedAt = time.Now()
	m.users[user.ID] = user

	if m.store != nil {
		return m.store.CreateUser(user)
	}
	return nil
}

// AssignRole assigns a role to a user
func (m *RBACManager) AssignRole(userID, roleName, namespace, clusterID, assignedBy string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Verify role exists
	if _, ok := m.roles[roleName]; !ok {
		return fmt.Errorf("role not found: %s", roleName)
	}

	// Add to user's roles
	user, ok := m.users[userID]
	if !ok {
		return fmt.Errorf("user not found: %s", userID)
	}

	// Check if already has role
	for _, r := range user.Roles {
		if r == roleName {
			return nil // Already has role
		}
	}

	user.Roles = append(user.Roles, roleName)

	// Create role binding
	binding := &RoleBinding{
		ID:        fmt.Sprintf("%s-%s-%d", userID, roleName, time.Now().UnixNano()),
		UserID:    userID,
		RoleName:  roleName,
		Namespace: namespace,
		ClusterID: clusterID,
		CreatedAt: time.Now(),
		CreatedBy: assignedBy,
	}

	m.roleBindings[userID] = append(m.roleBindings[userID], binding)

	if m.store != nil {
		return m.store.CreateRoleBinding(binding)
	}
	return nil
}

// RevokeRole removes a role from a user
func (m *RBACManager) RevokeRole(userID, roleName string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	user, ok := m.users[userID]
	if !ok {
		return fmt.Errorf("user not found: %s", userID)
	}

	// Remove role from user
	newRoles := make([]string, 0, len(user.Roles))
	for _, r := range user.Roles {
		if r != roleName {
			newRoles = append(newRoles, r)
		}
	}
	user.Roles = newRoles

	// Remove role bindings
	newBindings := make([]*RoleBinding, 0)
	for _, b := range m.roleBindings[userID] {
		if b.RoleName != roleName {
			newBindings = append(newBindings, b)
		}
	}
	m.roleBindings[userID] = newBindings

	return nil
}

// ============================================================================
// CONTEXT HELPERS
// ============================================================================

type userContextKey struct{}

// ContextWithUser adds a user to the context
func ContextWithUser(ctx context.Context, user *User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// UserFromContext extracts the user from context
func UserFromContext(ctx context.Context) *User {
	if v := ctx.Value(userContextKey{}); v != nil {
		return v.(*User)
	}
	return nil
}

// ============================================================================
// MIDDLEWARE
// ============================================================================

// AuthorizationMiddleware creates an authorization check function
func (m *RBACManager) AuthorizationMiddleware(resource string, action Action) func(ctx context.Context, resourceID, namespace, ownerID string) error {
	return func(ctx context.Context, resourceID, namespace, ownerID string) error {
		user := UserFromContext(ctx)
		if user == nil {
			return fmt.Errorf("unauthorized: no user in context")
		}

		req := &AuthorizationRequest{
			User:       user,
			Action:     action,
			Resource:   resource,
			ResourceID: resourceID,
			Namespace:  namespace,
			OwnerID:    ownerID,
		}

		result := m.Authorize(ctx, req)
		if !result.Allowed {
			return fmt.Errorf("forbidden: %s", result.Reason)
		}

		return nil
	}
}

// ============================================================================
// POLICY ENFORCEMENT
// ============================================================================

// PolicyRule defines a policy rule
type PolicyRule struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Condition   PolicyCondition   `json:"condition"`
	Effect      PolicyEffect      `json:"effect"`
	Priority    int               `json:"priority"`
	Actions     []Action          `json:"actions"`
	Resources   []string          `json:"resources"`
	Attributes  map[string]string `json:"attributes,omitempty"`
}

// PolicyCondition defines when a policy applies
type PolicyCondition struct {
	Roles      []string          `json:"roles,omitempty"`
	Namespaces []string          `json:"namespaces,omitempty"`
	Clusters   []string          `json:"clusters,omitempty"`
	TimeRange  *TimeRange        `json:"time_range,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

// TimeRange defines a time range for policy
type TimeRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// PolicyEffect is the effect of a policy
type PolicyEffect string

const (
	PolicyEffectAllow PolicyEffect = "allow"
	PolicyEffectDeny  PolicyEffect = "deny"
)

// PolicyEvaluator evaluates policies
type PolicyEvaluator struct {
	rules []*PolicyRule
	mu    sync.RWMutex
}

// NewPolicyEvaluator creates a new policy evaluator
func NewPolicyEvaluator() *PolicyEvaluator {
	return &PolicyEvaluator{
		rules: make([]*PolicyRule, 0),
	}
}

// AddRule adds a policy rule
func (e *PolicyEvaluator) AddRule(rule *PolicyRule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules = append(e.rules, rule)
}

// Evaluate evaluates policies for a request
func (e *PolicyEvaluator) Evaluate(ctx context.Context, req *AuthorizationRequest) *AuthorizationResult {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Sort rules by priority (higher priority first)
	// In a real implementation, pre-sort on add

	for _, rule := range e.rules {
		if e.ruleMatches(rule, req) {
			if rule.Effect == PolicyEffectDeny {
				return &AuthorizationResult{
					Allowed: false,
					Reason:  fmt.Sprintf("denied by policy: %s", rule.Name),
				}
			}
			// Continue checking for deny rules
		}
	}

	// Default: defer to RBAC
	return nil
}

func (e *PolicyEvaluator) ruleMatches(rule *PolicyRule, req *AuthorizationRequest) bool {
	// Check action
	actionMatch := false
	for _, a := range rule.Actions {
		if a == ActionAll || a == req.Action {
			actionMatch = true
			break
		}
	}
	if !actionMatch {
		return false
	}

	// Check resource
	resourceMatch := false
	for _, r := range rule.Resources {
		if r == ResourceAll || r == req.Resource {
			resourceMatch = true
			break
		}
	}
	if !resourceMatch {
		return false
	}

	// Check conditions
	if len(rule.Condition.Roles) > 0 {
		roleMatch := false
		for _, role := range rule.Condition.Roles {
			for _, userRole := range req.User.Roles {
				if role == userRole {
					roleMatch = true
					break
				}
			}
		}
		if !roleMatch {
			return false
		}
	}

	if len(rule.Condition.Namespaces) > 0 {
		nsMatch := false
		for _, ns := range rule.Condition.Namespaces {
			if ns == req.Namespace || strings.HasPrefix(req.Namespace, ns+"/") {
				nsMatch = true
				break
			}
		}
		if !nsMatch {
			return false
		}
	}

	// Check time range
	if rule.Condition.TimeRange != nil {
		now := time.Now()
		if now.Before(rule.Condition.TimeRange.Start) || now.After(rule.Condition.TimeRange.End) {
			return false
		}
	}

	return true
}
