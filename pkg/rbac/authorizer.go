package rbac

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"regexp"
)

// ============================================================================
// AUTHORIZER
// ============================================================================

// Authorizer is the main authorization engine that checks permissions
type Authorizer struct {
	mu            sync.RWMutex
	roles         map[string]*Role
	roleBindings  map[string][]*RoleBinding // userID -> bindings
	groupBindings map[string][]*RoleBinding // group -> bindings
	policyEngine  PolicyEngine
	cache         *PermissionCache
	auditLogger   AuditLogger
	logger        *logrus.Logger
}

// AuthorizerConfig represents the configuration for the authorizer
type AuthorizerConfig struct {
	CacheEnabled         bool
	CacheTTL             time.Duration
	CacheCleanupInterval time.Duration
	AuditEnabled         bool
	DefaultDeny          bool
	LogLevel             logrus.Level
}

// DefaultAuthorizerConfig returns the default authorizer configuration
func DefaultAuthorizerConfig() *AuthorizerConfig {
	return &AuthorizerConfig{
		CacheEnabled:         true,
		CacheTTL:             5 * time.Minute,
		CacheCleanupInterval: 10 * time.Minute,
		AuditEnabled:         true,
		DefaultDeny:          true,
		LogLevel:             logrus.InfoLevel,
	}
}

// NewAuthorizer creates a new authorizer
func NewAuthorizer(config *AuthorizerConfig) *Authorizer {
	if config == nil {
		config = DefaultAuthorizerConfig()
	}

	logger := logrus.New()
	logger.SetLevel(config.LogLevel)

	auth := &Authorizer{
		roles:         make(map[string]*Role),
		roleBindings:  make(map[string][]*RoleBinding),
		groupBindings: make(map[string][]*RoleBinding),
		logger:        logger,
	}

	if config.CacheEnabled {
		auth.cache = NewPermissionCache(config.CacheTTL, config.CacheCleanupInterval)
	}

	if config.AuditEnabled {
		auth.auditLogger = NewDefaultAuditLogger()
	}

	// Load default roles
	for _, role := range GetDefaultRoles() {
		r := role
		auth.roles[role.Name] = &r
	}

	return auth
}

// SetPolicyEngine sets the policy engine
func (a *Authorizer) SetPolicyEngine(engine PolicyEngine) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.policyEngine = engine
}

// SetAuditLogger sets the audit logger
func (a *Authorizer) SetAuditLogger(logger AuditLogger) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.auditLogger = logger
}

// ============================================================================
// AUTHORIZATION
// ============================================================================

// CheckPermission checks if a user has permission to perform an action
func (a *Authorizer) CheckPermission(ctx context.Context, req *AuthorizationRequest) bool {
	result := a.Authorize(ctx, req)
	return result.IsAllowed()
}

// Authorize performs a full authorization check with detailed result
func (a *Authorizer) Authorize(ctx context.Context, req *AuthorizationRequest) *AuthorizationResult {
	startTime := time.Now()
	result := &AuthorizationResult{
		EvaluatedAt: startTime,
		Warnings:    make([]string, 0),
	}

	// Validate request
	if err := a.validateRequest(req); err != nil {
		result.Denied = true
		result.Reason = fmt.Sprintf("invalid request: %v", err)
		result.DeniedBy = "validation"
		a.logAudit(ctx, req, result)
		return result
	}

	// Check cache first
	if a.cache != nil {
		if cached := a.cache.Get(req); cached != nil {
			cached.CacheHit = true
			a.logAudit(ctx, req, cached)
			return cached
		}
	}

	// Evaluate policies if policy engine is set
	if a.policyEngine != nil {
		policyResult, err := a.policyEngine.Evaluate(ctx, req)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("policy evaluation error: %v", err))
		} else if policyResult != nil {
			// Policy engine made a decision
			if policyResult.Denied {
				// Explicit deny from policy
				result.Allowed = false
				result.Denied = true
				result.Reason = policyResult.Reason
				result.DeniedBy = policyResult.DeniedBy
				a.cacheResult(req, result)
				a.logAudit(ctx, req, result)
				return result
			} else if policyResult.Allowed {
				// Explicit allow from policy
				result.Allowed = true
				result.Denied = false
				result.Reason = policyResult.Reason
				result.GrantedBy = policyResult.GrantedBy
				result.Policies = policyResult.Policies
				a.cacheResult(req, result)
				a.logAudit(ctx, req, result)
				return result
			}
		}
	}

	// Fall back to RBAC evaluation
	a.evaluateRBAC(ctx, req, result)

	// Cache the result
	a.cacheResult(req, result)

	// Log audit
	a.logAudit(ctx, req, result)

	duration := time.Since(startTime)
	if duration > 100*time.Millisecond {
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("authorization check took %v", duration))
	}

	return result
}

// validateRequest validates the authorization request
func (a *Authorizer) validateRequest(req *AuthorizationRequest) error {
	if req == nil {
		return fmt.Errorf("nil request")
	}
	if req.User == nil {
		return fmt.Errorf("no user in request")
	}
	if req.User.Disabled {
		return fmt.Errorf("user %s is disabled", req.User.Username)
	}
	if req.Action == "" {
		return fmt.Errorf("no action specified")
	}
	if req.Resource == "" {
		return fmt.Errorf("no resource specified")
	}
	return nil
}

// evaluateRBAC evaluates RBAC permissions
func (a *Authorizer) evaluateRBAC(ctx context.Context, req *AuthorizationRequest, result *AuthorizationResult) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	user := req.User

	// Admin role always has access
	for _, role := range user.Roles {
		if role == RoleAdmin {
			result.Allowed = true
			result.Reason = "user has admin role"
			result.GrantedBy = role
			result.MatchingPerms = a.getAdminPermissions()
			return
		}
	}

	// Get all applicable roles (user roles + group roles)
	applicableRoles := a.getApplicableRoles(user)

	// Check each role
	for _, roleName := range applicableRoles {
		role, ok := a.roles[roleName]
		if !ok {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("role %s not found in system", roleName))
			continue
		}

		// Check each permission in the role
		for _, perm := range role.Permissions {
			if a.permissionMatches(perm, req) {
				result.Allowed = true
				result.Reason = fmt.Sprintf("granted by role %s", roleName)
				result.GrantedBy = roleName
				result.MatchingPerms = append(result.MatchingPerms, perm)
				result.Policies = append(result.Policies, roleName)
				return
			}
		}
	}

	// No matching permission found
	result.Allowed = false
	result.Reason = fmt.Sprintf("no role grants %s access to %s", req.Action, req.Resource)
}

// getApplicableRoles returns all roles applicable to a user (direct + group)
func (a *Authorizer) getApplicableRoles(user *User) []string {
	roles := make(map[string]bool)

	// Add direct user roles
	for _, role := range user.Roles {
		roles[role] = true
	}

	// Add roles from user bindings
	if bindings, ok := a.roleBindings[user.ID]; ok {
		for _, binding := range bindings {
			if a.isBindingActive(binding) {
				roles[binding.RoleName] = true
			}
		}
	}

	// Add roles from group bindings
	for _, group := range user.Groups {
		if bindings, ok := a.groupBindings[group]; ok {
			for _, binding := range bindings {
				if a.isBindingActive(binding) {
					roles[binding.RoleName] = true
				}
			}
		}
	}

	// Convert map to slice
	result := make([]string, 0, len(roles))
	for role := range roles {
		result = append(result, role)
	}

	return result
}

// isBindingActive checks if a role binding is currently active
func (a *Authorizer) isBindingActive(binding *RoleBinding) bool {
	// Check expiration
	if binding.ExpiresAt != nil && time.Now().After(*binding.ExpiresAt) {
		return false
	}

	// Check time range
	if binding.Conditions.TimeRange != nil {
		now := time.Now()
		if now.Before(binding.Conditions.TimeRange.Start) || now.After(binding.Conditions.TimeRange.End) {
			return false
		}
	}

	return true
}

// permissionMatches checks if a permission matches the request
func (a *Authorizer) permissionMatches(perm Permission, req *AuthorizationRequest) bool {
	// Check resource
	if perm.Resource != ResourceAll && perm.Resource != req.Resource {
		return false
	}

	// Check action
	actionMatches := false
	for _, action := range perm.Actions {
		if action == ActionAll || action == req.Action {
			actionMatches = true
			break
		}
	}
	if !actionMatches {
		return false
	}

	// Check scope
	if !a.checkScope(perm.Scope, req) {
		return false
	}

	// Check constraints
	if !a.checkConstraints(perm.Constraints, req) {
		return false
	}

	// Check conditions
	if !a.checkConditions(perm.Conditions, req) {
		return false
	}

	return true
}

// checkScope checks if the scope matches
func (a *Authorizer) checkScope(scope Scope, req *AuthorizationRequest) bool {
	switch scope {
	case ScopeAll:
		return true
	case ScopeCluster:
		return req.ClusterID == "" ||
			   req.User.ClusterID == "" ||
			   req.User.ClusterID == req.ClusterID
	case ScopeNamespace:
		return req.Namespace == "" ||
			   req.User.Namespace == "" ||
			   req.User.Namespace == req.Namespace
	case ScopeTeam:
		return req.User.Team != "" && req.User.Team == req.User.Team
	case ScopeOwn:
		return req.OwnerID == "" || req.OwnerID == req.User.ID
	default:
		return false
	}
}

// checkConstraints checks if all constraints are satisfied
func (a *Authorizer) checkConstraints(constraints []Constraint, req *AuthorizationRequest) bool {
	if len(constraints) == 0 {
		return true
	}

	for _, constraint := range constraints {
		if !a.evaluateConstraint(constraint, req) {
			return false
		}
	}

	return true
}

// evaluateConstraint evaluates a single constraint
func (a *Authorizer) evaluateConstraint(constraint Constraint, req *AuthorizationRequest) bool {
	var value string

	switch constraint.Type {
	case ConstraintTypeLabel:
		if req.Labels == nil {
			return false
		}
		value = req.Labels[constraint.Key]
	case ConstraintTypeAnnotation:
		if req.Annotations == nil {
			return false
		}
		value = req.Annotations[constraint.Key]
	case ConstraintTypeAttribute:
		if req.Attributes == nil {
			return false
		}
		value = req.Attributes[constraint.Key]
	default:
		return true // Unknown constraint type, skip
	}

	return a.compareValues(value, constraint.Value, constraint.Op)
}

// checkConditions checks if all conditions are satisfied
func (a *Authorizer) checkConditions(conditions map[string]string, req *AuthorizationRequest) bool {
	if len(conditions) == 0 {
		return true
	}

	for key, expectedValue := range conditions {
		actualValue, ok := req.Attributes[key]
		if !ok || actualValue != expectedValue {
			return false
		}
	}

	return true
}

// compareValues compares two values based on the operation
func (a *Authorizer) compareValues(actual, expected string, op ConstraintOp) bool {
	switch op {
	case ConstraintOpEquals:
		return actual == expected
	case ConstraintOpNotEquals:
		return actual != expected
	case ConstraintOpContains:
		return strings.Contains(actual, expected)
	case ConstraintOpNotContains:
		return !strings.Contains(actual, expected)
	case ConstraintOpMatches:
		// Simple wildcard matching
		return a.wildcardMatch(actual, expected)
	case ConstraintOpNotMatches:
		return !a.wildcardMatch(actual, expected)
	default:
		return false
	}
}

// wildcardMatch performs simple wildcard matching
func (a *Authorizer) wildcardMatch(value, pattern string) bool {
	// Convert wildcard pattern to regex
	pattern = strings.ReplaceAll(pattern, ".", "\\.")
	pattern = strings.ReplaceAll(pattern, "*", ".*")
	pattern = "^" + pattern + "$"

	matched, _ := regexp.MatchString(pattern, value)
	return matched
}

// getAdminPermissions returns the admin permissions (for logging)
func (a *Authorizer) getAdminPermissions() []Permission {
	if role, ok := a.roles[RoleAdmin]; ok {
		return role.Permissions
	}
	return []Permission{}
}

// cacheResult caches the authorization result if caching is enabled
func (a *Authorizer) cacheResult(req *AuthorizationRequest, result *AuthorizationResult) {
	if a.cache != nil {
		a.cache.Set(req, result)
	}
}

// logAudit logs the authorization decision to the audit log
func (a *Authorizer) logAudit(ctx context.Context, req *AuthorizationRequest, result *AuthorizationResult) {
	if a.auditLogger == nil {
		return
	}

	event := &AuditEvent{
		Timestamp:   time.Now(),
		UserID:      req.User.ID,
		Username:    req.User.Username,
		Action:      req.Action,
		Resource:    req.Resource,
		ResourceID:  req.ResourceID,
		Namespace:   req.Namespace,
		ClusterID:   req.ClusterID,
		Allowed:     result.Allowed,
		Denied:      result.Denied,
		Reason:      result.Reason,
		GrantedBy:   result.GrantedBy,
		DeniedBy:    result.DeniedBy,
		CacheHit:    result.CacheHit,
		RequestID:   getRequestID(ctx),
		IPAddress:   getIPAddress(ctx),
		UserAgent:   getUserAgent(ctx),
	}

	if err := a.auditLogger.Log(event); err != nil {
		a.logger.WithError(err).Error("failed to log audit event")
	}
}

// ============================================================================
// HELPER METHODS
// ============================================================================

// HasRole checks if a user has a specific role
func (a *Authorizer) HasRole(user *User, roleName string) bool {
	if user == nil {
		return false
	}

	for _, role := range user.Roles {
		if role == roleName {
			return true
		}
	}

	// Check role bindings
	a.mu.RLock()
	defer a.mu.RUnlock()

	if bindings, ok := a.roleBindings[user.ID]; ok {
		for _, binding := range bindings {
			if binding.RoleName == roleName && a.isBindingActive(binding) {
				return true
			}
		}
	}

	return false
}

// GetUserRoles returns all roles for a user (direct + group + bindings)
func (a *Authorizer) GetUserRoles(user *User) []string {
	if user == nil {
		return nil
	}

	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.getApplicableRoles(user)
}

// GetRole returns a role by name
func (a *Authorizer) GetRole(name string) (*Role, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	role, ok := a.roles[name]
	if !ok {
		return nil, fmt.Errorf("role not found: %s", name)
	}

	// Return a copy to prevent external modifications
	roleCopy := *role
	return &roleCopy, nil
}

// ListRoles returns all roles
func (a *Authorizer) ListRoles() []*Role {
	a.mu.RLock()
	defer a.mu.RUnlock()

	roles := make([]*Role, 0, len(a.roles))
	for _, role := range a.roles {
		roleCopy := *role
		roles = append(roles, &roleCopy)
	}

	return roles
}

// ============================================================================
// ROLE MANAGEMENT
// ============================================================================

// AddRole adds or updates a role
func (a *Authorizer) AddRole(role *Role) error {
	if err := role.Validate(); err != nil {
		return fmt.Errorf("invalid role: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	roleCopy := *role
	a.roles[role.Name] = &roleCopy

	a.logger.WithField("role", role.Name).Info("role added/updated")

	// Invalidate cache
	a.invalidateCache()

	return nil
}

// RemoveRole removes a role
func (a *Authorizer) RemoveRole(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Don't allow removing predefined roles
	for _, r := range GetDefaultRoles() {
		if r.Name == name {
			return fmt.Errorf("cannot remove predefined role: %s", name)
		}
	}

	delete(a.roles, name)

	a.logger.WithField("role", name).Info("role removed")

	// Invalidate cache
	a.invalidateCache()

	return nil
}

// ============================================================================
// ROLE BINDING MANAGEMENT
// ============================================================================

// AddRoleBinding adds a role binding
func (a *Authorizer) AddRoleBinding(binding *RoleBinding) error {
	if err := binding.Validate(); err != nil {
		return fmt.Errorf("invalid binding: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	// Verify role exists
	if _, ok := a.roles[binding.RoleName]; !ok {
		return fmt.Errorf("role not found: %s", binding.RoleName)
	}

	if binding.UserID != "" {
		a.roleBindings[binding.UserID] = append(a.roleBindings[binding.UserID], binding)
	}

	if binding.Group != "" {
		a.groupBindings[binding.Group] = append(a.groupBindings[binding.Group], binding)
	}

	a.logger.WithFields(logrus.Fields{
		"user":    binding.UserID,
		"group":   binding.Group,
		"role":    binding.RoleName,
		"created": binding.CreatedBy,
	}).Info("role binding added")

	// Invalidate cache
	a.invalidateCache()

	return nil
}

// RemoveRoleBinding removes a role binding
func (a *Authorizer) RemoveRoleBinding(id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Remove from user bindings
	for userID, bindings := range a.roleBindings {
		newBindings := make([]*RoleBinding, 0, len(bindings))
		for _, b := range bindings {
			if b.ID != id {
				newBindings = append(newBindings, b)
			}
		}
		a.roleBindings[userID] = newBindings
	}

	// Remove from group bindings
	for group, bindings := range a.groupBindings {
		newBindings := make([]*RoleBinding, 0, len(bindings))
		for _, b := range bindings {
			if b.ID != id {
				newBindings = append(newBindings, b)
			}
		}
		a.groupBindings[group] = newBindings
	}

	a.logger.WithField("binding", id).Info("role binding removed")

	// Invalidate cache
	a.invalidateCache()

	return nil
}

// GetRoleBindings returns all role bindings for a user or group
func (a *Authorizer) GetRoleBindings(userID, group string) []*RoleBinding {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var bindings []*RoleBinding

	if userID != "" {
		if userBindings, ok := a.roleBindings[userID]; ok {
			bindings = append(bindings, userBindings...)
		}
	}

	if group != "" {
		if groupBindings, ok := a.groupBindings[group]; ok {
			bindings = append(bindings, groupBindings...)
		}
	}

	return bindings
}

// ============================================================================
// CACHE INVALIDATION
// ============================================================================

// InvalidateCache invalidates the entire permission cache
func (a *Authorizer) InvalidateCache() {
	a.invalidateCache()
}

// invalidateCache invalidates the permission cache (internal)
func (a *Authorizer) invalidateCache() {
	if a.cache != nil {
		a.cache.Clear()
		a.logger.Debug("permission cache invalidated")
	}
}

// InvalidateUserCache invalidates cache entries for a specific user
func (a *Authorizer) InvalidateUserCache(userID string) {
	if a.cache != nil {
		a.cache.InvalidateUser(userID)
		a.logger.WithField("user", userID).Debug("user cache invalidated")
	}
}

// ============================================================================
// CACHE STATS
// ============================================================================

// GetCacheStats returns cache statistics
func (a *Authorizer) GetCacheStats() *CacheStats {
	if a.cache == nil {
		return nil
	}

	return a.cache.Stats()
}

// Close stops the cache and closes the audit logger
func (a *Authorizer) Close() error {
	if a.cache != nil {
		a.cache.Stop()
	}
	if a.auditLogger != nil {
		return a.auditLogger.Close()
	}
	return nil
}

// ============================================================================
// CONTEXT HELPERS
// ============================================================================

type contextKey struct{}

var (
	userIDKey    contextKey
	requestIDKey contextKey
	ipAddressKey contextKey
	userAgentKey contextKey
)

// ContextWithUserID adds a user ID to the context
func ContextWithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// GetUserIDFromContext extracts the user ID from context
func GetUserIDFromContext(ctx context.Context) string {
	if v := ctx.Value(userIDKey); v != nil {
		return v.(string)
	}
	return ""
}

// ContextWithRequestID adds a request ID to the context
func ContextWithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

// getRequestID extracts the request ID from context
func getRequestID(ctx context.Context) string {
	if v := ctx.Value(requestIDKey); v != nil {
		return v.(string)
	}
	return ""
}

// ContextWithIPAddress adds an IP address to the context
func ContextWithIPAddress(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ipAddressKey, ip)
}

// getIPAddress extracts the IP address from context
func getIPAddress(ctx context.Context) string {
	if v := ctx.Value(ipAddressKey); v != nil {
		return v.(string)
	}
	return ""
}

// ContextWithUserAgent adds a user agent to the context
func ContextWithUserAgent(ctx context.Context, userAgent string) context.Context {
	return context.WithValue(ctx, userAgentKey, userAgent)
}

// getUserAgent extracts the user agent from context
func getUserAgent(ctx context.Context) string {
	if v := ctx.Value(userAgentKey); v != nil {
		return v.(string)
	}
	return ""
}
