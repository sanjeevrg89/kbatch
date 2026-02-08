// Package security provides authentication and authorization for QuantumHPC
package security

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrUnauthorized       = errors.New("unauthorized")
	ErrInvalidToken       = errors.New("invalid token")
	ErrExpiredToken       = errors.New("token expired")
	ErrInsufficientPerms  = errors.New("insufficient permissions")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// Subject represents a user or service account
type Subject struct {
	ID           string            `json:"id"`
	Username     string            `json:"username"`
	Email        string            `json:"email,omitempty"`
	Groups       []string          `json:"groups"`
	Roles        []string          `json:"roles"`
	Attributes   map[string]string `json:"attributes"`
	Authenticated bool             `json:"authenticated"`
}

// AuthzPermission represents a specific permission for authorization checks
type AuthzPermission struct {
	Resource string   `json:"resource"` // e.g., "jobs", "jobs:1234", "cluster"
	Action   string   `json:"action"`   // e.g., "create", "read", "update", "delete", "submit"
	Scope    []string `json:"scope"`    // e.g., ["namespace:default"], [] for all
}

// AuthzRole represents a collection of permissions for authorization
type AuthzRole struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Permissions []AuthzPermission `json:"permissions"`
}

// AuthzResult represents the result of an authorization check
type AuthzResult struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason,omitempty"`
}

// Authorizer performs authorization checks
type Authorizer interface {
	// Authorize checks if a subject has permission to perform an action
	Authorize(ctx context.Context, subject *Subject, perm AuthzPermission) AuthzResult

	// AddRole adds a role to the authorizer
	AddRole(role AuthzRole) error

	// RemoveRole removes a role
	RemoveRole(name string) error

	// GetRole retrieves a role
	GetRole(name string) (*AuthzRole, error)

	// AssignRole assigns a role to a subject
	AssignRole(subjectID, roleName string) error

	// RevokeRole revokes a role from a subject
	RevokeRole(subjectID, roleName string) error
}

// RBACAuthorizer implements role-based access control
type RBACAuthorizer struct {
	mu           sync.RWMutex
	roles        map[string]*AuthzRole
	subjectRoles map[string]map[string]bool // subjectID -> roleName -> assigned
	auditLogger  AuditLogger
}

// NewRBACAuthorizer creates a new RBAC authorizer
func NewRBACAuthorizer(auditLogger AuditLogger) *RBACAuthorizer {
	return &RBACAuthorizer{
		roles:        make(map[string]*AuthzRole),
		subjectRoles: make(map[string]map[string]bool),
		auditLogger:  auditLogger,
	}
}

// Authorize checks if a subject has permission to perform an action
func (a *RBACAuthorizer) Authorize(ctx context.Context, subject *Subject, perm AuthzPermission) AuthzResult {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// Admin bypasses all checks
	if a.hasAdminRole(subject) {
		a.logAudit(ctx, subject, perm, true, "admin role")
		return AuthzResult{Allowed: true}
	}

	// Check all subject's roles
	roleNames := a.getSubjectRoles(subject)
	for _, roleName := range roleNames {
		role := a.roles[roleName]
		if role == nil {
			continue
		}

		// Check if role has the required permission
		for _, rolePerm := range role.Permissions {
			if a.permissionMatches(rolePerm, perm) {
				a.logAudit(ctx, subject, perm, true, fmt.Sprintf("role %s", roleName))
				return AuthzResult{Allowed: true}
			}
		}
	}

	a.logAudit(ctx, subject, perm, false, "no matching permission")
	return AuthzResult{
		Allowed: false,
		Reason:  "insufficient permissions",
	}
}

// permissionMatches checks if a granted permission matches the requested permission
func (a *RBACAuthorizer) permissionMatches(granted, requested AuthzPermission) bool {
	// Check action match (wildcard "*")
	if granted.Action != "*" && granted.Action != requested.Action {
		return false
	}

	// Check resource match (wildcard "*")
	grantedResource := granted.Resource
	requestedResource := requested.Resource

	// Exact match
	if grantedResource == "*" || grantedResource == requestedResource {
		return true
	}

	// Prefix match (e.g., "jobs" matches "jobs:1234")
	if strings.HasPrefix(grantedResource, requestedResource) {
		remaining := strings.TrimPrefix(requestedResource, grantedResource)
		if remaining == "" || strings.HasPrefix(remaining, ":") {
			return true
		}
	}

	return false
}

// hasAdminRole checks if subject has admin role
func (a *RBACAuthorizer) hasAdminRole(subject *Subject) bool {
	for _, role := range subject.Roles {
		if role == "admin" {
			return true
		}
	}

	roleNames := a.getSubjectRoles(subject)
	for _, roleName := range roleNames {
		if roleName == "admin" {
			return true
		}
	}

	return false
}

// getSubjectRoles gets all roles assigned to a subject
func (a *RBACAuthorizer) getSubjectRoles(subject *Subject) []string {
	// Get roles from subject object
	roles := make([]string, 0, len(subject.Roles))
	roles = append(roles, subject.Roles...)

	// Get assigned roles
	if assigned, ok := a.subjectRoles[subject.ID]; ok {
		for roleName := range assigned {
			roles = append(roles, roleName)
		}
	}

	return roles
}

// logAudit logs an authorization decision
func (a *RBACAuthorizer) logAudit(ctx context.Context, subject *Subject, perm AuthzPermission, allowed bool, reason string) {
	if a.auditLogger == nil {
		return
	}

	event := AuditEvent{
		Timestamp:   time.Now(),
		SubjectID:   subject.ID,
		Username:    subject.Username,
		Action:      perm.Action,
		Resource:    perm.Resource,
		Allowed:     allowed,
		Reason:      reason,
		IPAddress:   GetIPAddress(ctx),
		UserAgent:   GetUserAgent(ctx),
	}

	a.auditLogger.LogAuthz(ctx, event)
}

// AddRole adds a role to the authorizer
func (a *RBACAuthorizer) AddRole(role AuthzRole) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.roles[role.Name] = &role
	return nil
}

// RemoveRole removes a role
func (a *RBACAuthorizer) RemoveRole(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.roles, name)
	return nil
}

// GetRole retrieves a role
func (a *RBACAuthorizer) GetRole(name string) (*AuthzRole, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	role := a.roles[name]
	if role == nil {
		return nil, fmt.Errorf("role not found: %s", name)
	}
	return role, nil
}

// AssignRole assigns a role to a subject
func (a *RBACAuthorizer) AssignRole(subjectID, roleName string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.subjectRoles[subjectID] == nil {
		a.subjectRoles[subjectID] = make(map[string]bool)
	}
	a.subjectRoles[subjectID][roleName] = true
	return nil
}

// RevokeRole revokes a role from a subject
func (a *RBACAuthorizer) RevokeRole(subjectID, roleName string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if roles, ok := a.subjectRoles[subjectID]; ok {
		delete(roles, roleName)
	}
	return nil
}

// InitializeDefaultRoles initializes default RBAC roles
func (a *RBACAuthorizer) InitializeDefaultRoles() error {
	defaultRoles := []AuthzRole{
		{
			Name:        "admin",
			Description: "Full administrative access",
			Permissions: []AuthzPermission{
				{Resource: "*", Action: "*"},
			},
		},
		{
			Name:        "user",
			Description: "Standard user permissions",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "create"},
				{Resource: "jobs", Action: "read"},
				{Resource: "jobs", Action: "list"},
				{Resource: "jobs:self", Action: "update"},
				{Resource: "jobs:self", Action: "delete"},
				{Resource: "queues", Action: "read"},
				{Resource: "clusters", Action: "read"},
			},
		},
		{
			Name:        "viewer",
			Description: "Read-only access",
			Permissions: []AuthzPermission{
				{Resource: "jobs", Action: "read"},
				{Resource: "jobs", Action: "list"},
				{Resource: "queues", Action: "read"},
				{Resource: "clusters", Action: "read"},
				{Resource: "nodes", Action: "read"},
			},
		},
		{
			Name:        "operator",
			Description: "Operations team permissions",
			Permissions: []AuthzPermission{
				{Resource: "*", Action: "read"},
				{Resource: "jobs", Action: "delete"},
				{Resource: "jobs", Action: "cancel"},
				{Resource: "queues", Action: "update"},
				{Resource: "nodes", Action: "update"},
				{Resource: "clusters", Action: "update"},
			},
		},
	}

	for _, role := range defaultRoles {
		if err := a.AddRole(role); err != nil {
			return err
		}
	}

	return nil
}

// JWTAuth provides JWT-based authentication
type JWTAuth struct {
	secretKey     []byte
	issuer        string
	tokenExpiry   time.Duration
	refreshExpiry time.Duration
}

// JWTClaims represents JWT claims
type JWTClaims struct {
	SubjectID   string   `json:"sub"`
	Username    string   `json:"username"`
	Email       string   `json:"email,omitempty"`
	Groups      []string `json:"groups,omitempty"`
	Roles       []string `json:"roles,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
	jwt.RegisteredClaims
}

// NewJWTAuth creates a new JWT authenticator
func NewJWTAuth(secret string, issuer string) *JWTAuth {
	return &JWTAuth{
		secretKey:     []byte(secret),
		issuer:        issuer,
		tokenExpiry:   1 * time.Hour,
		refreshExpiry: 24 * time.Hour,
	}
}

// GenerateToken generates a JWT token for a subject
func (j *JWTAuth) GenerateToken(subject *Subject) (string, error) {
	now := time.Now()

	claims := JWTClaims{
		SubjectID:   subject.ID,
		Username:    subject.Username,
		Email:       subject.Email,
		Groups:      subject.Groups,
		Roles:       subject.Roles,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    j.issuer,
			Subject:   subject.ID,
			ExpiresAt: jwt.NewNumericDate(now.Add(j.tokenExpiry)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(j.secretKey)
}

// ValidateToken validates a JWT token and returns the claims
func (j *JWTAuth) ValidateToken(tokenString string) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return j.secretKey, nil
	})

	if err != nil {
		return nil, ErrInvalidToken
	}

	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}

	return nil, ErrInvalidToken
}

// RefreshToken generates a new token from a refresh token
func (j *JWTAuth) RefreshToken(tokenString string) (string, error) {
	claims, err := j.ValidateToken(tokenString)
	if err != nil {
		return "", err
	}

	// Create new token with extended expiry
	now := time.Now()
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(j.refreshExpiry))
	claims.IssuedAt = jwt.NewNumericDate(now)

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(j.secretKey)
}

// ExtractSubject extracts a subject from JWT claims
func (j *JWTAuth) ExtractSubject(claims *JWTClaims) *Subject {
	return &Subject{
		ID:           claims.SubjectID,
		Username:     claims.Username,
		Email:        claims.Email,
		Groups:       claims.Groups,
		Roles:        claims.Roles,
		Authenticated: true,
	}
}

// APIKeyAuth provides API key-based authentication
type APIKeyAuth struct {
	keys      map[string]*Subject
	keysMu    sync.RWMutex
	keyPrefix string
}

// NewAPIKeyAuth creates a new API key authenticator
func NewAPIKeyAuth() *APIKeyAuth {
	return &APIKeyAuth{
		keys:      make(map[string]*Subject),
		keyPrefix: "qhk_",
	}
}

// GenerateKey generates a cryptographically secure API key for a subject
func (a *APIKeyAuth) GenerateKey(subject *Subject) (string, error) {
	a.keysMu.Lock()
	defer a.keysMu.Unlock()

	// Generate cryptographically secure random key using crypto/rand
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return "", fmt.Errorf("failed to generate random key: %w", err)
	}

	// Hash the key for secure storage
	keyHash := sha256.Sum256(keyBytes)
	key := a.keyPrefix + hex.EncodeToString(keyHash[:])[:16]

	// Store mapping
	a.keys[key] = subject
	return key, nil
}

// ValidateKey validates an API key and returns the subject
func (a *APIKeyAuth) ValidateKey(key string) (*Subject, error) {
	a.keysMu.RLock()
	defer a.keysMu.RUnlock()

	subject, ok := a.keys[key]
	if !ok {
		return nil, ErrInvalidToken
	}
	return subject, nil
}

// RevokeKey revokes an API key
func (a *APIKeyAuth) RevokeKey(key string) error {
	a.keysMu.Lock()
	defer a.keysMu.Unlock()

	delete(a.keys, key)
	return nil
}

// Context keys for storing security info in context
type contextKey string

const (
	SubjectKey  contextKey = "subject"
	IPAddressKey contextKey = "ip_address"
	UserAgentKey contextKey = "user_agent"
)

// GetIPAddress extracts IP address from context
func GetIPAddress(ctx context.Context) string {
	if ip, ok := ctx.Value(IPAddressKey).(string); ok {
		return ip
	}
	return ""
}

// GetUserAgent extracts user agent from context
func GetUserAgent(ctx context.Context) string {
	if ua, ok := ctx.Value(UserAgentKey).(string); ok {
		return ua
	}
	return ""
}

// SubjectFromContext extracts subject from context
func SubjectFromContext(ctx context.Context) (*Subject, bool) {
	subject, ok := ctx.Value(SubjectKey).(*Subject)
	return subject, ok
}

// NewContextWithSubject creates a new context with subject
func NewContextWithSubject(ctx context.Context, subject *Subject) context.Context {
	return context.WithValue(ctx, SubjectKey, subject)
}

// RequireAuth is middleware that requires authentication
func RequireAuth(next interface{}) interface{} {
	// This would be implemented as HTTP middleware
	// For now, it's a placeholder
	return nil
}

// RequirePermission is middleware that requires specific permission
func RequirePermission(resource, action string, authorizer Authorizer) interface{} {
	// This would be implemented as HTTP middleware
	// For now, it's a placeholder
	return nil
}
