package rbac

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// ============================================================================
// DEFAULT POLICY ENGINE
// ============================================================================

// DefaultPolicyEngine implements the PolicyEngine interface
type DefaultPolicyEngine struct {
	mu      sync.RWMutex
	policies map[string]Policy
	sorted   []Policy // Policies sorted by priority (descending)
}

// NewDefaultPolicyEngine creates a new default policy engine
func NewDefaultPolicyEngine() *DefaultPolicyEngine {
	engine := &DefaultPolicyEngine{
		policies: make(map[string]Policy),
		sorted:   make([]Policy, 0),
	}

	// Add default policies
	engine.AddDefaultPolicies()

	return engine
}

// AddPolicy adds a policy to the engine
func (e *DefaultPolicyEngine) AddPolicy(policy Policy) error {
	if !policy.Enabled() {
		return fmt.Errorf("policy is disabled: %s", policy.Name())
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	e.policies[policy.Name()] = policy
	e.resortPolicies()

	return nil
}

// RemovePolicy removes a policy from the engine
func (e *DefaultPolicyEngine) RemovePolicy(name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if _, exists := e.policies[name]; !exists {
		return fmt.Errorf("policy not found: %s", name)
	}

	delete(e.policies, name)
	e.resortPolicies()

	return nil
}

// Evaluate evaluates all policies and returns the final decision
func (e *DefaultPolicyEngine) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	result := &AuthorizationResult{
		Allowed:     false,
		Denied:      false,
		EvaluatedAt: time.Now(),
		Policies:    make([]string, 0),
		Warnings:    make([]string, 0),
	}

	// Evaluate policies in priority order (highest first)
	for _, policy := range e.sorted {
		if !policy.Enabled() {
			continue
		}

		policyResult, err := policy.Evaluate(ctx, req)
		if err != nil {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("policy %s evaluation error: %v", policy.Name(), err))
			continue
		}

		if policyResult == nil {
			continue
		}

		result.Policies = append(result.Policies, policy.Name())

		// Deny takes precedence
		if policyResult.Denied {
			result.Allowed = false
			result.Denied = true
			result.Reason = policyResult.Reason
			result.DeniedBy = policy.Name()
			return result, nil
		}

		// Remember allow, but continue checking for denies
		if policyResult.Allowed && !result.Denied {
			result.Allowed = true
			result.Reason = policyResult.Reason
			result.GrantedBy = policy.Name()
		}
	}

	return result, nil
}

// ListPolicies returns all policies
func (e *DefaultPolicyEngine) ListPolicies() []Policy {
	e.mu.RLock()
	defer e.mu.RUnlock()

	policies := make([]Policy, len(e.sorted))
	copy(policies, e.sorted)
	return policies
}

// resortPolicies re-sorts policies by priority
func (e *DefaultPolicyEngine) resortPolicies() {
	e.sorted = make([]Policy, 0, len(e.policies))
	for _, policy := range e.policies {
		e.sorted = append(e.sorted, policy)
	}

	// Sort by priority (descending) using simple bubble sort
	for i := 0; i < len(e.sorted); i++ {
		for j := i + 1; j < len(e.sorted); j++ {
			if e.sorted[i].Priority() < e.sorted[j].Priority() {
				e.sorted[i], e.sorted[j] = e.sorted[j], e.sorted[i]
			}
		}
	}
}

// AddDefaultPolicies adds the default policies
func (e *DefaultPolicyEngine) AddDefaultPolicies() {
	// Time-based access policy
	e.AddPolicy(&TimeBasedAccessPolicy{})

	// IP whitelist policy
	e.AddPolicy(&IPWhitelistPolicy{})

	// MFA requirement policy
	e.AddPolicy(&MFARequirementPolicy{})

	// Resource quota policy
	e.AddPolicy(&ResourceQuotaPolicy{})
}

// ============================================================================
// TIME-BASED ACCESS POLICY
// ============================================================================

// TimeBasedAccessPolicy restricts access based on time
type TimeBasedAccessPolicy struct {
	timeRanges map[string][]TimeRange // role -> time ranges
}

func (p *TimeBasedAccessPolicy) Name() string {
	return "time-based-access"
}

func (p *TimeBasedAccessPolicy) Priority() int {
	return 100
}

func (p *TimeBasedAccessPolicy) Enabled() bool {
	return len(p.timeRanges) > 0
}

func (p *TimeBasedAccessPolicy) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	if !p.Enabled() {
		return nil, nil
	}

	now := time.Now()

	// Check if any of the user's roles have time restrictions
	for _, role := range req.User.Roles {
		ranges, exists := p.timeRanges[role]
		if !exists {
			continue
		}

		// Check if current time is within any allowed range
		allowed := false
		for _, tr := range ranges {
			if now.After(tr.Start) && now.Before(tr.End) {
				allowed = true
				break
			}
		}

		if !allowed {
			return &AuthorizationResult{
				Allowed: false,
				Denied:  true,
				Reason:  fmt.Sprintf("time-based access denied for role %s", role),
			}, nil
		}
	}

	return nil, nil // No time restriction applies
}

// AddTimeRange adds a time range for a role
func (p *TimeBasedAccessPolicy) AddTimeRange(role string, start, end time.Time) {
	if p.timeRanges == nil {
		p.timeRanges = make(map[string][]TimeRange)
	}
	p.timeRanges[role] = append(p.timeRanges[role], TimeRange{Start: start, End: end})
}

// ============================================================================
// IP WHITELIST POLICY
// ============================================================================

// IPWhitelistPolicy restricts access based on IP address
type IPWhitelistPolicy struct {
	whitelist map[string][]string // role -> IP ranges
	blacklist map[string][]string // role -> IP ranges (blacklist overrides whitelist)
}

func (p *IPWhitelistPolicy) Name() string {
	return "ip-whitelist"
}

func (p *IPWhitelistPolicy) Priority() int {
	return 90
}

func (p *IPWhitelistPolicy) Enabled() bool {
	return len(p.whitelist) > 0 || len(p.blacklist) > 0
}

func (p *IPWhitelistPolicy) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	if !p.Enabled() {
		return nil, nil
	}

	clientIP := getIPAddress(ctx)
	if clientIP == "" {
		return &AuthorizationResult{
			Allowed: false,
			Denied:  true,
			Reason:  "cannot determine client IP address",
		}, nil
	}

	// Check blacklist first (deny takes precedence)
	for _, role := range req.User.Roles {
		if ranges, exists := p.blacklist[role]; exists {
			for _, ipRange := range ranges {
				if p.ipInRange(clientIP, ipRange) {
					return &AuthorizationResult{
						Allowed: false,
						Denied:  true,
						Reason:  fmt.Sprintf("IP %s is blacklisted for role %s", clientIP, role),
					}, nil
				}
			}
		}
	}

	// Check whitelist
	for _, role := range req.User.Roles {
		if ranges, exists := p.whitelist[role]; exists {
			allowed := false
			for _, ipRange := range ranges {
				if p.ipInRange(clientIP, ipRange) {
					allowed = true
					break
				}
			}

			if !allowed {
				return &AuthorizationResult{
					Allowed: false,
					Denied:  true,
					Reason:  fmt.Sprintf("IP %s is not whitelisted for role %s", clientIP, role),
				}, nil
			}
		}
	}

	return nil, nil
}

// ipInRange checks if an IP is in a range (simple implementation)
func (p *IPWhitelistPolicy) ipInRange(ip, rangeStr string) bool {
	// Simple string matching for now
	// In production, you'd use proper IP range matching
	return ip == rangeStr || len(ip) > len(rangeStr) && ip[:len(rangeStr)] == rangeStr
}

// AddWhitelist adds an IP whitelist entry for a role
func (p *IPWhitelistPolicy) AddWhitelist(role string, ipRanges ...string) {
	if p.whitelist == nil {
		p.whitelist = make(map[string][]string)
	}
	p.whitelist[role] = append(p.whitelist[role], ipRanges...)
}

// AddBlacklist adds an IP blacklist entry for a role
func (p *IPWhitelistPolicy) AddBlacklist(role string, ipRanges ...string) {
	if p.blacklist == nil {
		p.blacklist = make(map[string][]string)
	}
	p.blacklist[role] = append(p.blacklist[role], ipRanges...)
}

// ============================================================================
// MFA REQUIREMENT POLICY
// ============================================================================

// MFARequirementPolicy requires MFA for sensitive operations
type MFARequirementPolicy struct {
	requireMFAFor map[string][]Action // resource -> actions that require MFA
}

func (p *MFARequirementPolicy) Name() string {
	return "mfa-requirement"
}

func (p *MFARequirementPolicy) Priority() int {
	return 80
}

func (p *MFARequirementPolicy) Enabled() bool {
	return len(p.requireMFAFor) > 0
}

func (p *MFARequirementPolicy) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	if !p.Enabled() {
		return nil, nil
	}

	// Check if this action requires MFA
	actions, exists := p.requireMFAFor[string(req.Resource)]
	if !exists {
		return nil, nil
	}

	requiresMFA := false
	for _, action := range actions {
		if action == req.Action || action == ActionAll {
			requiresMFA = true
			break
		}
	}

	if !requiresMFA {
		return nil, nil
	}

	// Check if MFA was verified (stored in context attributes)
	mfaVerified := false
	if req.Attributes != nil {
		if mv, ok := req.Attributes["mfa_verified"]; ok {
			mfaVerified = mv == "true"
		}
	}

	if !mfaVerified {
		return &AuthorizationResult{
			Allowed: false,
			Denied:  true,
			Reason:  fmt.Sprintf("MFA required for %s on %s", req.Action, req.Resource),
		}, nil
	}

	return nil, nil
}

// AddMFARequirement adds an MFA requirement for an action on a resource
func (p *MFARequirementPolicy) AddMFARequirement(resource string, actions ...Action) {
	if p.requireMFAFor == nil {
		p.requireMFAFor = make(map[string][]Action)
	}
	p.requireMFAFor[resource] = append(p.requireMFAFor[resource], actions...)
}

// ============================================================================
// RESOURCE QUOTA POLICY
// ============================================================================

// ResourceQuotaPolicy enforces resource quotas
type ResourceQuotaPolicy struct {
	quotas map[string]*ResourceQuota // resource -> quota
}

// ResourceQuota defines a quota for a resource
type ResourceQuota struct {
	Resource  Resource
	Namespace string
	MaxCount  int
	Current   int
	Users     map[string]int // user -> current count
}

func (p *ResourceQuotaPolicy) Name() string {
	return "resource-quota"
}

func (p *ResourceQuotaPolicy) Priority() int {
	return 70
}

func (p *ResourceQuotaPolicy) Enabled() bool {
	return len(p.quotas) > 0
}

func (p *ResourceQuotaPolicy) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	if !p.Enabled() {
		return nil, nil
	}

	// Only check create actions
	if req.Action != ActionCreate {
		return nil, nil
	}

	// Find quota for this resource
	quotaKey := fmt.Sprintf("%s:%s", req.Resource, req.Namespace)
	quota, exists := p.quotas[quotaKey]
	if !exists {
		return nil, nil
	}

	// Check global quota
	if quota.Current >= quota.MaxCount {
		return &AuthorizationResult{
			Allowed: false,
			Denied:  true,
			Reason:  fmt.Sprintf("resource quota exceeded for %s in namespace %s", req.Resource, req.Namespace),
		}, nil
	}

	// Check per-user quota
	userQuota := quota.Users[req.User.ID]
	// Assuming a default of 10 resources per user if not specified
	maxUserQuota := 10
	if userQuota >= maxUserQuota {
		return &AuthorizationResult{
			Allowed: false,
			Denied:  true,
			Reason:  fmt.Sprintf("user quota exceeded for %s in namespace %s", req.Resource, req.Namespace),
		}, nil
	}

	return nil, nil
}

// SetQuota sets a quota for a resource
func (p *ResourceQuotaPolicy) SetQuota(resource Resource, namespace string, maxCount int) {
	if p.quotas == nil {
		p.quotas = make(map[string]*ResourceQuota)
	}
	key := fmt.Sprintf("%s:%s", resource, namespace)
	p.quotas[key] = &ResourceQuota{
		Resource:  resource,
		Namespace: namespace,
		MaxCount:  maxCount,
		Users:     make(map[string]int),
	}
}

// Increment increments the current count for a user
func (p *ResourceQuotaPolicy) Increment(resource Resource, namespace, userID string) error {
	key := fmt.Sprintf("%s:%s", resource, namespace)
	quota, exists := p.quotas[key]
	if !exists {
		return fmt.Errorf("quota not found")
	}

	quota.Current++
	quota.Users[userID]++
	return nil
}

// Decrement decrements the current count for a user
func (p *ResourceQuotaPolicy) Decrement(resource Resource, namespace, userID string) error {
	key := fmt.Sprintf("%s:%s", resource, namespace)
	quota, exists := p.quotas[key]
	if !exists {
		return fmt.Errorf("quota not found")
	}

	if quota.Current > 0 {
		quota.Current--
	}
	if quota.Users[userID] > 0 {
		quota.Users[userID]--
	}
	return nil
}

// ============================================================================
// CUSTOM POLICY
// ============================================================================

// CustomPolicy allows users to define custom authorization logic
type CustomPolicy struct {
	policyName string
	priority   int
	enabled    bool
	evaluator  func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error)
}

func (p *CustomPolicy) Name() string {
	return p.policyName
}

func (p *CustomPolicy) Priority() int {
	return p.priority
}

func (p *CustomPolicy) Enabled() bool {
	return p.enabled
}

func (p *CustomPolicy) Evaluate(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
	if p.evaluator == nil {
		return nil, nil
	}
	return p.evaluator(ctx, req)
}

// SetEnabled enables or disables the policy
func (p *CustomPolicy) SetEnabled(enabled bool) {
	p.enabled = enabled
}

// NewCustomPolicy creates a new custom policy
func NewCustomPolicy(name string, priority int, evaluator func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error)) *CustomPolicy {
	return &CustomPolicy{
		policyName: name,
		priority:   priority,
		enabled:    true,
		evaluator:  evaluator,
	}
}

// ============================================================================
// POLICY BUILDER
// ============================================================================

// PolicyBuilder helps build complex policies
type PolicyBuilder struct {
	policy *CustomPolicy
}

// NewPolicyBuilder creates a new policy builder
func NewPolicyBuilder(name string, priority int) *PolicyBuilder {
	return &PolicyBuilder{
		policy: &CustomPolicy{
			policyName: name,
			priority:   priority,
			enabled:    true,
		},
	}
}

// WithEvaluator sets the evaluator function
func (b *PolicyBuilder) WithEvaluator(evaluator func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error)) *PolicyBuilder {
	b.policy.evaluator = evaluator
	return b
}

// WithEnabled sets whether the policy is enabled
func (b *PolicyBuilder) WithEnabled(enabled bool) *PolicyBuilder {
	b.policy.enabled = enabled
	return b
}

// Build builds the policy
func (b *PolicyBuilder) Build() Policy {
	return b.policy
}

// ============================================================================
// PRE-BUILT POLICIES
// ============================================================================

// AdminOnlyPolicy creates a policy that only allows admins
func AdminOnlyPolicy() Policy {
	return NewCustomPolicy("admin-only", 1000,
		func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
			for _, role := range req.User.Roles {
				if role == RoleAdmin {
					return &AuthorizationResult{
						Allowed: true,
						Reason:  "admin access granted",
					}, nil
				}
			}
			return &AuthorizationResult{
				Allowed: false,
				Denied:  true,
				Reason:  "admin access required",
			}, nil
		},
	)
}

// DenyAllPolicy creates a policy that denies everything
func DenyAllPolicy() Policy {
	return NewCustomPolicy("deny-all", 9999,
		func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
			return &AuthorizationResult{
				Allowed: false,
				Denied:  true,
				Reason:  "all access denied by policy",
			}, nil
		},
	)
}

// AllowAllPolicy creates a policy that allows everything
func AllowAllPolicy() Policy {
	return NewCustomPolicy("allow-all", 1,
		func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
			return &AuthorizationResult{
				Allowed: true,
				Reason:  "all access allowed by policy",
			}, nil
		},
	)
}

// BusinessHoursPolicy creates a policy that only allows access during business hours
func BusinessHoursPolicy(startHour, endHour int, timezone string) Policy {
	return NewCustomPolicy("business-hours", 100,
		func(ctx context.Context, req *AuthorizationRequest) (*AuthorizationResult, error) {
			loc, err := time.LoadLocation(timezone)
			if err != nil {
				return nil, err
			}

			now := time.Now().In(loc)
			hour := now.Hour()

			// Handle overnight ranges (e.g., 22:00 to 06:00)
			if startHour > endHour {
				if hour < startHour && hour >= endHour {
					return &AuthorizationResult{
						Allowed: false,
						Denied:  true,
						Reason:  "access denied outside business hours",
					}, nil
				}
			} else {
				if hour < startHour || hour >= endHour {
					return &AuthorizationResult{
						Allowed: false,
						Denied:  true,
						Reason:  "access denied outside business hours",
					}, nil
				}
			}

			return nil, nil
		},
	)
}
