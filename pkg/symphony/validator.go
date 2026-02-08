package symphony

import (
	"fmt"
	"strings"
)

// Validator validates Symphony to Kubernetes migration readiness.
type Validator struct {
	// strictMode enables strict validation
	strictMode bool
	// k8sVersion is the target Kubernetes version
	k8sVersion string
	// allowedResources is a list of allowed custom resource types
	allowedResources map[string]bool
}

// NewValidator creates a new Symphony migration validator.
func NewValidator(opts ...ValidatorOption) *Validator {
	v := &Validator{
		strictMode:       true,
		k8sVersion:       "1.28.0",
		allowedResources: map[string]bool{"gpu": true, "fpga": true, "tpu": true},
	}
	for _, opt := range opts {
		opt(v)
	}
	return v
}

// ValidatorOption configures the validator.
type ValidatorOption func(*Validator)

// WithValidatorStrictMode enables strict validation.
func WithValidatorStrictMode(strict bool) ValidatorOption {
	return func(v *Validator) {
		v.strictMode = strict
	}
}

// WithK8sVersion sets the target Kubernetes version.
func WithK8sVersion(version string) ValidatorOption {
	return func(v *Validator) {
		v.k8sVersion = version
	}
}

// ValidateApplication validates a Symphony application for migration.
func (v *Validator) ValidateApplication(app *SymphonyApplication) *ValidationReport {
	report := &ValidationReport{
		Valid:                     true,
		Warnings:                  []ValidationIssue{},
		Errors:                    []ValidationIssue{},
		Recommendations:           []string{},
		CompatibilityScore:        100,
	}

	// Validate application name
	if err := v.validateAppName(app, report); err != nil {
		report.Valid = false
	}

	// Validate consumer
	if err := v.validateConsumer(app, report); err != nil {
		report.Valid = false
	}

	// Validate services
	for _, svc := range app.Services {
		if err := v.validateService(app, &svc, report); err != nil {
			report.Valid = false
		}
	}

	// Validate resource allocation
	if err := v.validateResourceAllocation(app, report); err != nil {
		report.Valid = false
	}

	// Validate scheduling policy
	if err := v.validateScheduling(app, report); err != nil {
		report.Valid = false
	}

	// Validate SSM configuration
	if err := v.validateSSM(app, report); err != nil {
		report.Valid = false
	}

	// Validate SIM configuration
	if err := v.validateSIM(app, report); err != nil {
		report.Valid = false
	}

	// Validate HA configuration
	if err := v.validateHA(app, report); err != nil {
		report.Valid = false
	}

	// Calculate compatibility score
	v.calculateScore(report)

	return report
}

// validateAppName validates the application name.
func (v *Validator) validateAppName(app *SymphonyApplication, report *ValidationReport) error {
	if app.Name == "" {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "Application",
			Type:      "error",
			Message:   "Application name is required",
			Suggestion: "Add a name attribute to the application profile",
		})
		return fmt.Errorf("application name is required")
	}

	// Check if name is Kubernetes-compatible
	k8sName := toK8sName(app.Name)
	if k8sName != strings.ToLower(app.Name) {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Application",
			Type:      "warning",
			Message:   "Application name will be converted to lowercase for Kubernetes",
			Suggestion: fmt.Sprintf("Use lowercase name: %s", k8sName),
		})
	}

	return nil
}

// validateConsumer validates the consumer configuration.
func (v *Validator) validateConsumer(app *SymphonyApplication, report *ValidationReport) error {
	if app.Consumer == "" {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "Consumer",
			Type:      "error",
			Message:   "Consumer name is required",
			Suggestion: "Specify a consumer name for resource allocation",
		})
		return fmt.Errorf("consumer name is required")
	}

	return nil
}

// validateService validates a service definition.
func (v *Validator) validateService(app *SymphonyApplication, svc *Service, report *ValidationReport) error {
	if svc.Name == "" {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service in %s", app.Name),
			Type:      "error",
			Message:   "Service name is required",
			Suggestion: "Add a name attribute to the service",
		})
		return fmt.Errorf("service name is required")
	}

	if svc.Executable == "" {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   "Service executable is required",
			Suggestion: "Specify the executable path for the service",
		})
		return fmt.Errorf("service executable is required")
	}

	// Validate instance configuration
	if svc.Instances.MinInstances < 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   "MinInstances cannot be negative",
			Suggestion: "Set MinInstances to 0 or greater",
		})
	}

	if svc.Instances.MaxInstances < svc.Instances.MinInstances {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   "MaxInstances less than MinInstances",
			Suggestion: fmt.Sprintf("Set MaxInstances >= MinInstances (%d)", svc.Instances.MinInstances),
		})
	}

	// Validate resources
	if err := v.validateServiceResources(svc, report); err != nil {
		return err
	}

	// Validate custom resources
	for _, cr := range svc.Resources.CustomResources {
		if err := v.validateCustomResource(svc, &cr, report); err != nil {
			return err
		}
	}

	return nil
}

// validateServiceResources validates service resource requirements.
func (v *Validator) validateServiceResources(svc *Service, report *ValidationReport) error {
	// Check memory limits
	if svc.Resources.MinMemory > svc.Resources.MaxMemory && svc.Resources.MaxMemory > 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   "MinMemory exceeds MaxMemory",
			Suggestion: fmt.Sprintf("Set MaxMemory >= MinMemory (%d)", svc.Resources.MinMemory),
		})
	}

	// Check CPU limits
	if svc.Resources.MinCPU > svc.Resources.MaxCPU && svc.Resources.MaxCPU > 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   "MinCPU exceeds MaxCPU",
			Suggestion: fmt.Sprintf("Set MaxCPU >= MinCPU (%d)", svc.Resources.MinCPU),
		})
	}

	// Warn about missing resource limits
	if svc.Resources.MaxMemory == 0 {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "warning",
			Message:   "No maximum memory limit specified",
			Suggestion: "Set MaxMemory to prevent resource exhaustion",
		})
		report.CompatibilityScore -= 5
	}

	if svc.Resources.MaxCPU == 0 {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "warning",
			Message:   "No maximum CPU limit specified",
			Suggestion: "Set MaxCPU to prevent CPU exhaustion",
		})
		report.CompatibilityScore -= 5
	}

	return nil
}

// validateCustomResource validates custom resource requirements.
func (v *Validator) validateCustomResource(svc *Service, cr *CustomResource, report *ValidationReport) error {
	resourceType := strings.ToLower(cr.Type)

	if !v.allowedResources[resourceType] {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "warning",
			Message:   fmt.Sprintf("Custom resource type '%s' may not be available", cr.Type),
			Suggestion: "Ensure device plugins are installed for this resource type",
		})
		report.CompatibilityScore -= 10
	}

	if cr.Count <= 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: fmt.Sprintf("Service %s", svc.Name),
			Type:      "error",
			Message:   fmt.Sprintf("Custom resource count must be positive for %s", cr.Type),
			Suggestion: "Set a positive count for the custom resource",
		})
		return fmt.Errorf("invalid custom resource count")
	}

	return nil
}

// validateResourceAllocation validates application resource allocation.
func (v *Validator) validateResourceAllocation(app *SymphonyApplication, report *ValidationReport) error {
	if app.Resources.MaxSlots > 0 && app.Resources.MinSlots > app.Resources.MaxSlots {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "Resources",
			Type:      "error",
			Message:   "MinSlots exceeds MaxSlots",
			Suggestion: fmt.Sprintf("Set MaxSlots >= MinSlots (%d)", app.Resources.MinSlots),
		})
	}

	if app.Resources.MaxSlots > 1000 {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Resources",
			Type:      "warning",
			Message:   "Large MaxSlots value may impact scheduler performance",
			Suggestion: "Consider using resource quotas instead",
		})
	}

	return nil
}

// validateScheduling validates scheduling policy.
func (v *Validator) validateScheduling(app *SymphonyApplication, report *ValidationReport) error {
	validPolicies := map[string]bool{
		"fifo":    true,
		"fair":    true,
		"priority": true,
	}

	if app.Scheduling.Policy != "" && !validPolicies[app.Scheduling.Policy] {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Scheduling",
			Type:      "warning",
			Message:   fmt.Sprintf("Unknown scheduling policy: %s", app.Scheduling.Policy),
			Suggestion: "Use 'fifo', 'fair', or 'priority' scheduling policy",
		})
		report.CompatibilityScore -= 5
	}

	// Gang scheduling requires specific scheduler support
	if app.Scheduling.GangScheduling {
		report.Recommendations = append(report.Recommendations,
			"Gang scheduling enabled: Ensure Volcano, YuniKorn, or meta-scheduler is configured")
	}

	if app.Scheduling.Preemptive {
		report.Recommendations = append(report.Recommendations,
			"Preemptive scheduling enabled: Ensure cluster supports preemption")
	}

	return nil
}

// validateSSM validates Session Manager configuration.
func (v *Validator) validateSSM(app *SymphonyApplication, report *ValidationReport) error {
	if app.SSMConfig.MaxSessions < 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "SessionManager",
			Type:      "error",
			Message:   "MaxSessions cannot be negative",
			Suggestion: "Set MaxSessions to 0 or greater",
		})
	}

	if app.SSMConfig.TaskRetryCount < 0 {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "SessionManager",
			Type:      "error",
			Message:   "TaskRetryCount cannot be negative",
			Suggestion: "Set TaskRetryCount to 0 or greater",
		})
	}

	return nil
}

// validateSIM validates Service Instance Manager configuration.
func (v *Validator) validateSIM(app *SymphonyApplication, report *ValidationReport) error {
	validRestartPolicies := map[string]bool{
		"":       true,
		"always": true,
		"never":  true,
		"on-failure": true,
	}

	if app.SIMConfig.RestartPolicy != "" && !validRestartPolicies[app.SIMConfig.RestartPolicy] {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "ServiceInstanceManager",
			Type:      "warning",
			Message:   fmt.Sprintf("Unknown restart policy: %s", app.SIMConfig.RestartPolicy),
			Suggestion: "Use 'always', 'never', or 'on-failure' restart policy",
		})
	}

	return nil
}

// validateHA validates high availability configuration.
func (v *Validator) validateHA(app *SymphonyApplication, report *ValidationReport) error {
	if !app.HighAvailability.Enabled {
		return nil
	}

	validFailoverModes := map[string]bool{
		"manual":   true,
		"automatic": true,
	}

	if app.HighAvailability.FailoverMode != "" && !validFailoverModes[app.HighAvailability.FailoverMode] {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "HighAvailability",
			Type:      "warning",
			Message:   fmt.Sprintf("Unknown failover mode: %s", app.HighAvailability.FailoverMode),
			Suggestion: "Use 'manual' or 'automatic' failover mode",
		})
	}

	if app.HighAvailability.Checkpointing {
		report.Recommendations = append(report.Recommendations,
			"Checkpointing enabled: Ensure persistent storage is configured")
	}

	return nil
}

// calculateScore calculates the compatibility score based on issues found.
func (v *Validator) calculateScore(report *ValidationReport) {
	// Start with 100 and deduct for each issue
	score := 100

	for range report.Errors {
		score -= 20
	}

	for _, warn := range report.Warnings {
		if warn.Type == "error" {
			score -= 15
		} else {
			score -= 5
		}
	}

	// Ensure score is between 0 and 100
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	report.CompatibilityScore = score

	// Set validity based on score and errors
	if len(report.Errors) > 0 {
		report.Valid = false
	} else if score < 50 && v.strictMode {
		report.Valid = false
	}
}

// ValidateCluster validates cluster-level migration readiness.
func (v *Validator) ValidateCluster(cluster *ClusterInfo) *ValidationReport {
	report := &ValidationReport{
		Valid:           true,
		Warnings:        []ValidationIssue{},
		Errors:          []ValidationIssue{},
		Recommendations: []string{},
		CompatibilityScore: 100,
	}

	// Check cluster name
	if cluster.Name == "" {
		report.Errors = append(report.Errors, ValidationIssue{
			Component: "Cluster",
			Type:      "error",
			Message:   "Cluster name is required",
			Suggestion: "Specify the cluster name",
		})
		report.Valid = false
	}

	// Check cluster connectivity
	if cluster.Host == "" {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Cluster",
			Type:      "warning",
			Message:   "Cluster host not specified",
			Suggestion: "Specify the management host for REST API access",
		})
		report.CompatibilityScore -= 10
	}

	// Check available resources
	if cluster.TotalSlots == 0 {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Cluster",
			Type:      "warning",
			Message:   "Total slots not detected",
			Suggestion: "Verify cluster configuration",
		})
	}

	if cluster.ConsumerCount == 0 {
		report.Recommendations = append(report.Recommendations,
			"No consumers defined: Create at least one consumer for resource allocation")
	}

	return report
}

// ValidateMigrationPlan validates a complete migration plan.
func (v *Validator) ValidateMigrationPlan(plan *MigrationPlan) *ValidationReport {
	report := &ValidationReport{
		Valid:           true,
		Warnings:        []ValidationIssue{},
		Errors:          []ValidationIssue{},
		Recommendations: []string{},
		CompatibilityScore: 100,
	}

	// Validate cluster
	clusterReport := v.ValidateCluster(&plan.Source)
	report.Errors = append(report.Errors, clusterReport.Errors...)
	report.Warnings = append(report.Warnings, clusterReport.Warnings...)
	report.Recommendations = append(report.Recommendations, clusterReport.Recommendations...)

	// Validate all applications
	for _, app := range plan.Applications {
		appReport := v.ValidateApplication(&app)
		report.Errors = append(report.Errors, appReport.Errors...)
		report.Warnings = append(report.Warnings, appReport.Warnings...)
		report.Recommendations = append(report.Recommendations, appReport.Recommendations...)
	}

	// Validate target cluster
	if plan.Target.Endpoint == "" {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Target",
			Type:      "warning",
			Message:   "Target endpoint not specified",
			Suggestion: "Specify the Kubernetes API endpoint",
		})
	}

	// Validate namespace
	if plan.Namespace == "" {
		report.Warnings = append(report.Warnings, ValidationIssue{
			Component: "Target",
			Type:      "warning",
			Message:   "Target namespace not specified",
			Suggestion: "Specify the target namespace for migrated applications",
		})
	}

	// Validate schedule
	if len(plan.Schedule.Phases) == 0 {
		report.Recommendations = append(report.Recommendations,
			"No migration phases defined: Consider phased migration for lower risk")
	}

	// Calculate final score
	v.calculateScore(report)

	return report
}
