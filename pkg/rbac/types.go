// Package rbac provides a comprehensive Role-Based Access Control system for QuantumHPC
// with fine-grained permissions, caching for performance, and audit logging.
package rbac

import (
	"context"
	"errors"
	"time"
)

// ============================================================================
// CORE TYPES
// ============================================================================

// Role represents a named set of permissions
type Role struct {
	Name        string       `json:"name" db:"name"`
	Description string       `json:"description" db:"description"`
	Permissions []Permission `json:"permissions" db:"permissions"`
	CreatedAt   time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at" db:"updated_at"`
	Metadata    Metadata     `json:"metadata,omitempty" db:"metadata"`
}

// Metadata contains additional role metadata
type Metadata map[string]interface{}

// Permission represents a specific action on a resource with constraints
type Permission struct {
	ID          string            `json:"id" db:"id"`
	Resource    Resource          `json:"resource" db:"resource"`
	Actions     []Action          `json:"actions" db:"actions"`
	Scope       Scope             `json:"scope" db:"scope"`
	Constraints []Constraint      `json:"constraints,omitempty" db:"constraints"`
	Conditions  map[string]string `json:"conditions,omitempty" db:"conditions"`
}

// Action represents an operation that can be performed
type Action string

const (
	// Core actions
	ActionCreate  Action = "create"
	ActionRead    Action = "read"
	ActionUpdate  Action = "update"
	ActionDelete  Action = "delete"
	ActionList    Action = "list"
	ActionExecute Action = "execute"

	// QuantumHPC specific actions
	ActionSubmitJob    Action = "submit_job"
	ActionCancelJob    Action = "cancel_job"
	ActionViewLogs     Action = "view_logs"
	ActionManageQueue  Action = "manage_queue"
	ActionManageCluster Action = "manage_cluster"
	ActionManageUsers  Action = "manage_users"
	ActionManageRoles  Action = "manage_roles"
	ActionViewMetrics  Action = "view_metrics"
	ActionViewAudit    Action = "view_audit"
	ActionManageQuota  Action = "manage_quota"
	ActionApprove      Action = "approve"

	// Special actions
	ActionAdmin Action = "admin"
	ActionAll   Action = "*"
)

// Resource represents a resource type in the system
type Resource string

const (
	ResourceJobs        Resource = "jobs"
	ResourceClusters    Resource = "clusters"
	ResourceQueues      Resource = "queues"
	ResourceNodes       Resource = "nodes"
	ResourcePods        Resource = "pods"
	ResourceUsers       Resource = "users"
	ResourceRoles       Resource = "roles"
	ResourcePolicies    Resource = "policies"
	ResourceQuotas      Resource = "quotas"
	ResourceAuditLogs   Resource = "audit_logs"
	ResourceSecrets     Resource = "secrets"
	ResourceMetrics     Resource = "metrics"
	ResourceConfigMaps  Resource = "configmaps"
	ResourceNamespaces  Resource = "namespaces"
	ResourceWorkflows   Resource = "workflows"
	ResourceAll         Resource = "*"
)

// Scope defines the scope of a permission
type Scope string

const (
	ScopeOwn       Scope = "own"       // Only user's own resources
	ScopeTeam      Scope = "team"      // Resources in user's team
	ScopeNamespace Scope = "namespace" // Resources in same namespace
	ScopeCluster   Scope = "cluster"   // Resources in same cluster
	ScopeAll       Scope = "all"       // All resources across all clusters
)

// Constraint represents additional constraints on a permission
type Constraint struct {
	Type  ConstraintType `json:"type" db:"type"`
	Key   string         `json:"key" db:"key"`
	Value string         `json:"value" db:"value"`
	Op    ConstraintOp   `json:"op" db:"op"`
}

// ConstraintType defines the type of constraint
type ConstraintType string

const (
	ConstraintTypeLabel      ConstraintType = "label"
	ConstraintTypeAnnotation ConstraintType = "annotation"
	ConstraintTypeAttribute  ConstraintType = "attribute"
	ConstraintTypeTime       ConstraintType = "time"
)

// ConstraintOp defines the operation for constraint evaluation
type ConstraintOp string

const (
	ConstraintOpEquals        ConstraintOp = "="
	ConstraintOpNotEquals     ConstraintOp = "!="
	ConstraintOpContains      ConstraintOp = "contains"
	ConstraintOpNotContains   ConstraintOp = "not_contains"
	ConstraintOpLessThan      ConstraintOp = "<"
	ConstraintOpLessEqual     ConstraintOp = "<="
	ConstraintOpGreaterThan   ConstraintOp = ">"
	ConstraintOpGreaterEqual  ConstraintOp = ">="
	ConstraintOpMatches       ConstraintOp = "matches"
	ConstraintOpNotMatches    ConstraintOp = "not_matches"
)

// User represents a user in the system
type User struct {
	ID           string            `json:"id" db:"id"`
	Username     string            `json:"username" db:"username"`
	Email        string            `json:"email" db:"email"`
	FullName     string            `json:"full_name" db:"full_name"`
	Roles        []string          `json:"roles" db:"roles"`
	Groups       []string          `json:"groups" db:"groups"`
	Namespace    string            `json:"namespace" db:"namespace"`
	ClusterID    string            `json:"cluster_id,omitempty" db:"cluster_id"`
	Team         string            `json:"team,omitempty" db:"team"`
	Attributes   map[string]string `json:"attributes,omitempty" db:"attributes"`
	CreatedAt    time.Time         `json:"created_at" db:"created_at"`
	LastLoginAt  time.Time         `json:"last_login_at,omitempty" db:"last_login_at"`
	Disabled     bool              `json:"disabled" db:"disabled"`
	DisabledBy   string            `json:"disabled_by,omitempty" db:"disabled_by"`
	DisabledAt   *time.Time        `json:"disabled_at,omitempty" db:"disabled_at"`
	Metadata     Metadata          `json:"metadata,omitempty" db:"metadata"`
}

// RoleBinding binds a user or group to a role
type RoleBinding struct {
	ID          string    `json:"id" db:"id"`
	UserID      string    `json:"user_id,omitempty" db:"user_id"`
	Group       string    `json:"group,omitempty" db:"group"`
	RoleName    string    `json:"role_name" db:"role_name"`
	Namespace   string    `json:"namespace,omitempty" db:"namespace"`
	ClusterID   string    `json:"cluster_id,omitempty" db:"cluster_id"`
	Team        string    `json:"team,omitempty" db:"team"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	CreatedBy   string    `json:"created_by" db:"created_by"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	Conditions  Conditions `json:"conditions,omitempty" db:"conditions"`
}

// Conditions represents time-based or conditional bindings
type Conditions struct {
	TimeRange *TimeRange `json:"time_range,omitempty" db:"time_range"`
	IPAddress []string   `json:"ip_address,omitempty" db:"ip_address"`
	RequireMFA bool      `json:"require_mfa,omitempty" db:"require_mfa"`
}

// TimeRange defines a time range for temporary access
type TimeRange struct {
	Start time.Time `json:"start" db:"start"`
	End   time.Time `json:"end" db:"end"`
}

// ============================================================================
// PREDEFINED ROLES
// ============================================================================

// Default roles for QuantumHPC
const (
	RoleAdmin     = "admin"
	RoleOperator  = "operator"
	RoleUser      = "user"
	RoleViewer    = "viewer"
	RoleDeveloper = "developer"
)

// GetDefaultRoles returns the default system roles
func GetDefaultRoles() []Role {
	now := time.Now()
	return []Role{
		{
			Name:        RoleAdmin,
			Description: "Full administrative access to all resources and operations",
			Permissions: []Permission{
				{
					ID:       "perm-admin-all",
					Resource: ResourceAll,
					Actions:  []Action{ActionAll},
					Scope:    ScopeAll,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			Name:        RoleOperator,
			Description: "Manage clusters, queues, and jobs across all namespaces",
			Permissions: []Permission{
				{
					ID:       "perm-operator-jobs",
					Resource: ResourceJobs,
					Actions:  []Action{ActionSubmitJob, ActionCancelJob, ActionViewLogs, ActionRead, ActionList},
					Scope:    ScopeAll,
				},
				{
					ID:       "perm-operator-queues",
					Resource: ResourceQueues,
					Actions:  []Action{ActionManageQueue, ActionRead, ActionUpdate, ActionList},
					Scope:    ScopeAll,
				},
				{
					ID:       "perm-operator-clusters",
					Resource: ResourceClusters,
					Actions:  []Action{ActionManageCluster, ActionRead, ActionUpdate, ActionList},
					Scope:    ScopeCluster,
				},
				{
					ID:       "perm-operator-nodes",
					Resource: ResourceNodes,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeCluster,
				},
				{
					ID:       "perm-operator-metrics",
					Resource: ResourceMetrics,
					Actions:  []Action{ActionViewMetrics, ActionRead, ActionList},
					Scope:    ScopeCluster,
				},
				{
					ID:       "perm-operator-audit",
					Resource: ResourceAuditLogs,
					Actions:  []Action{ActionViewAudit, ActionRead, ActionList},
					Scope:    ScopeAll,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			Name:        RoleUser,
			Description: "Submit and manage own jobs, view cluster status",
			Permissions: []Permission{
				{
					ID:       "perm-user-jobs",
					Resource: ResourceJobs,
					Actions:  []Action{ActionSubmitJob, ActionCancelJob, ActionViewLogs, ActionRead, ActionList},
					Scope:    ScopeOwn,
				},
				{
					ID:       "perm-user-clusters",
					Resource: ResourceClusters,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeAll,
				},
				{
					ID:       "perm-user-queues",
					Resource: ResourceQueues,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-user-metrics",
					Resource: ResourceMetrics,
					Actions:  []Action{ActionViewMetrics, ActionRead},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-user-quotas",
					Resource: ResourceQuotas,
					Actions:  []Action{ActionRead},
					Scope:    ScopeNamespace,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			Name:        RoleDeveloper,
			Description: "Enhanced user role with workflow and debugging capabilities",
			Permissions: []Permission{
				{
					ID:       "perm-developer-jobs",
					Resource: ResourceJobs,
					Actions:  []Action{ActionSubmitJob, ActionCancelJob, ActionViewLogs, ActionRead, ActionUpdate, ActionList},
					Scope:    ScopeOwn,
				},
				{
					ID:       "perm-developer-workflows",
					Resource: ResourceWorkflows,
					Actions:  []Action{ActionCreate, ActionRead, ActionUpdate, ActionDelete, ActionList},
					Scope:    ScopeOwn,
				},
				{
					ID:       "perm-developer-pods",
					Resource: ResourcePods,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-developer-clusters",
					Resource: ResourceClusters,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeAll,
				},
				{
					ID:       "perm-developer-queues",
					Resource: ResourceQueues,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-developer-metrics",
					Resource: ResourceMetrics,
					Actions:  []Action{ActionViewMetrics, ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-developer-configmaps",
					Resource: ResourceConfigMaps,
					Actions:  []Action{ActionCreate, ActionRead, ActionUpdate, ActionDelete, ActionList},
					Scope:    ScopeNamespace,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			Name:        RoleViewer,
			Description: "Read-only access to view jobs and cluster status",
			Permissions: []Permission{
				{
					ID:       "perm-viewer-jobs",
					Resource: ResourceJobs,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-viewer-clusters",
					Resource: ResourceClusters,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeAll,
				},
				{
					ID:       "perm-viewer-queues",
					Resource: ResourceQueues,
					Actions:  []Action{ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
				{
					ID:       "perm-viewer-metrics",
					Resource: ResourceMetrics,
					Actions:  []Action{ActionViewMetrics, ActionRead, ActionList},
					Scope:    ScopeNamespace,
				},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
}

// ============================================================================
// AUTHORIZATION REQUESTS AND RESPONSES
// ============================================================================

// AuthorizationRequest represents a request to check authorization
type AuthorizationRequest struct {
	User         *User
	Action       Action
	Resource     Resource
	ResourceID   string            // Specific resource ID (e.g., job ID)
	ResourceName string            // Resource name for label matching
	Namespace    string
	ClusterID    string
	OwnerID      string            // Owner of the resource being accessed
	Labels       map[string]string // Resource labels for constraint evaluation
	Annotations  map[string]string // Resource annotations for constraint evaluation
	Attributes   map[string]string // Additional request attributes
	Context      context.Context
}

// AuthorizationResult contains the result of an authorization check
type AuthorizationResult struct {
	Allowed       bool
	Denied        bool
	Reason        string
	GrantedBy     string     // Which role/policy granted access (if allowed)
	DeniedBy      string     // Which policy denied access (if denied)
	CacheHit      bool       // Whether the result came from cache
	EvaluatedAt   time.Time  // When the authorization was evaluated
	Policies      []string   // Policies that were evaluated
	MatchingPerms []Permission // Permissions that matched
	Warnings      []string   // Any warnings during evaluation
}

// IsAllowed returns true if the request is allowed
func (r *AuthorizationResult) IsAllowed() bool {
	return r.Allowed && !r.Denied
}

// ============================================================================
// POLICY INTERFACE
// ============================================================================

// Policy defines the interface for authorization policies
type Policy interface {
	// Name returns the policy name
	Name() string

	// Evaluate evaluates the policy against the request
	Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error)

	// Priority returns the policy priority (higher = evaluated first)
	Priority() int

	// Enabled returns whether the policy is enabled
	Enabled() bool
}

// PolicyEngine manages and evaluates multiple policies
type PolicyEngine interface {
	// AddPolicy adds a policy to the engine
	AddPolicy(policy Policy) error

	// RemovePolicy removes a policy from the engine
	RemovePolicy(name string) error

	// Evaluate evaluates all policies and returns the final decision
	Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error)

	// ListPolicies returns all policies
	ListPolicies() []Policy
}

// ============================================================================
// HELPER TYPES
// ============================================================================

// Subject represents who is performing an action
type Subject interface {
	ID() string
	Type() SubjectType
	Roles() []string
	Groups() []string
	Attributes() map[string]string
}

// SubjectType represents the type of subject
type SubjectType string

const (
	SubjectTypeUser  SubjectType = "user"
	SubjectTypeGroup SubjectType = "group"
	SubjectTypeServiceAccount SubjectType = "serviceaccount"
)

// UserSubject implements Subject for a User
type UserSubject struct {
	user *User
}

func NewUserSubject(user *User) *UserSubject {
	return &UserSubject{user: user}
}

func (s *UserSubject) ID() string            { return s.user.ID }
func (s *UserSubject) Type() SubjectType     { return SubjectTypeUser }
func (s *UserSubject) Roles() []string       { return s.user.Roles }
func (s *UserSubject) Groups() []string      { return s.user.Groups }
func (s *UserSubject) Attributes() map[string]string {
	if s.user.Attributes == nil {
		return make(map[string]string)
	}
	return s.user.Attributes
}

func (s *UserSubject) User() *User {
	return s.user
}

// ============================================================================
// VALIDATION
// ============================================================================

// Validate checks if a role is valid
func (r *Role) Validate() error {
	if r.Name == "" {
		return ErrInvalidRoleName
	}
	if len(r.Permissions) == 0 {
		return ErrRoleHasNoPermissions
	}
	for i, perm := range r.Permissions {
		if err := perm.Validate(); err != nil {
			return &PermissionValidationError{
				PermissionIndex: i,
				Err:             err,
			}
		}
	}
	return nil
}

// Validate checks if a permission is valid
func (p *Permission) Validate() error {
	if p.Resource == "" {
		return ErrInvalidResource
	}
	if len(p.Actions) == 0 {
		return ErrPermissionHasNoActions
	}
	if p.Scope == "" {
		p.Scope = ScopeOwn // Default to own scope
	}
	return nil
}

// Validate checks if a user is valid
func (u *User) Validate() error {
	if u.ID == "" {
		return ErrInvalidUserID
	}
	if u.Username == "" {
		return ErrInvalidUsername
	}
	// Users can have no roles initially - they can get roles via bindings
	return nil
}

// Validate checks if a role binding is valid
func (b *RoleBinding) Validate() error {
	// ID can be empty - it will be auto-generated by the store
	if b.UserID == "" && b.Group == "" {
		return ErrBindingHasNoSubject
	}
	if b.RoleName == "" {
		return ErrBindingHasNoRole
	}
	return nil
}

// ============================================================================
// ERRORS
// ============================================================================

var (
	ErrRoleNotFound          = errors.New("role not found")
	ErrUserNotFound          = errors.New("user not found")
	ErrPermissionDenied      = errors.New("permission denied")
	ErrInvalidRoleName       = errors.New("invalid role name")
	ErrInvalidResource       = errors.New("invalid resource")
	ErrInvalidAction         = errors.New("invalid action")
	ErrInvalidUserID         = errors.New("invalid user ID")
	ErrInvalidUsername       = errors.New("invalid username")
	ErrInvalidBindingID      = errors.New("invalid binding ID")
	ErrRoleHasNoPermissions  = errors.New("role has no permissions")
	ErrPermissionHasNoActions = errors.New("permission has no actions")
	ErrUserHasNoRoles        = errors.New("user has no roles")
	ErrBindingHasNoSubject   = errors.New("binding has no subject")
	ErrBindingHasNoRole      = errors.New("binding has no role")
	ErrPolicyNotFound        = errors.New("policy not found")
)

// PermissionValidationError represents a validation error for a specific permission
type PermissionValidationError struct {
	PermissionIndex int
	Err             error
}

func (e *PermissionValidationError) Error() string {
	return e.Err.Error()
}

func (e *PermissionValidationError) Unwrap() error {
	return e.Err
}
