// Package validate provides 5-layer manifest validation before K8s submission.
// Inspired by production security gate patterns: structure, namespace, resource
// caps, security context, and image registry allow-listing.
package validate

import (
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime"
)

// ValidationConfig holds configurable validation parameters.
type ValidationConfig struct {
	// Resource caps
	MaxGPUsPerJob   int    `yaml:"max_gpus_per_job"`
	MaxMemoryPerJob string `yaml:"max_memory_per_job"` // e.g. "512Gi"
	MaxCPUsPerJob   int    `yaml:"max_cpus_per_job"`

	// Namespace allow-list (empty = allow all)
	AllowedNamespaces []string `yaml:"allowed_namespaces"`

	// Image registry allow-list (empty = allow all)
	AllowedRegistries []string `yaml:"allowed_registries"`

	// Security
	DenyPrivileged      bool `yaml:"deny_privileged"`
	RequireDropAllCaps  bool `yaml:"require_drop_all_caps"`
	DenyHostNetwork     bool `yaml:"deny_host_network"`
	DenyHostPID         bool `yaml:"deny_host_pid"`
}

// DefaultValidationConfig returns production-safe defaults.
func DefaultValidationConfig() *ValidationConfig {
	return &ValidationConfig{
		MaxGPUsPerJob:      128,
		MaxMemoryPerJob:    "1Ti",
		MaxCPUsPerJob:      1024,
		AllowedNamespaces:  nil, // allow all by default
		AllowedRegistries:  nil, // allow all by default
		DenyPrivileged:     true,
		RequireDropAllCaps: false,
		DenyHostNetwork:    true,
		DenyHostPID:        true,
	}
}

// ValidationResult holds all validation findings.
type ValidationResult struct {
	Errors   []string
	Warnings []string
}

// OK returns true if there are no errors.
func (r *ValidationResult) OK() bool {
	return len(r.Errors) == 0
}

// Error returns a combined error string or empty.
func (r *ValidationResult) Error() string {
	if r.OK() {
		return ""
	}
	return fmt.Sprintf("validation failed: %s", strings.Join(r.Errors, "; "))
}

func (r *ValidationResult) addError(format string, args ...interface{}) {
	r.Errors = append(r.Errors, fmt.Sprintf(format, args...))
}

func (r *ValidationResult) addWarning(format string, args ...interface{}) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// Validator validates generated K8s resources before submission.
type Validator struct {
	config *ValidationConfig
}

// NewValidator creates a new validator with the given config.
func NewValidator(config *ValidationConfig) *Validator {
	if config == nil {
		config = DefaultValidationConfig()
	}
	return &Validator{config: config}
}

// Validate runs all 5 validation layers on a runtime.Object.
func (v *Validator) Validate(obj runtime.Object) *ValidationResult {
	result := &ValidationResult{}

	if obj == nil {
		result.addError("resource is nil")
		return result
	}

	// Extract pod template(s) from the object
	templates := extractPodTemplates(obj)

	// Layer 1: Structure validation
	v.validateStructure(obj, result)

	// Layer 2: Namespace allow-list
	v.validateNamespace(obj, result)

	// Layer 3: Resource limits (caps)
	for _, tmpl := range templates {
		v.validateResourceLimits(tmpl, result)
	}

	// Layer 4: Security context
	for _, tmpl := range templates {
		v.validateSecurityContext(tmpl, result)
	}

	// Layer 5: Image registry allow-list
	for _, tmpl := range templates {
		v.validateImageRegistries(tmpl, result)
	}

	return result
}

// Layer 1: Structure validation — required fields present
func (v *Validator) validateStructure(obj runtime.Object, result *ValidationResult) {
	// Check that the object has a GVK set
	gvk := obj.GetObjectKind().GroupVersionKind()
	if gvk.Kind == "" {
		result.addError("resource has no Kind set")
	}
}

// Layer 2: Namespace allow-list
func (v *Validator) validateNamespace(obj runtime.Object, result *ValidationResult) {
	if len(v.config.AllowedNamespaces) == 0 {
		return // no restriction
	}

	ns := extractNamespace(obj)
	if ns == "" {
		return // will default to kubectl context namespace
	}

	for _, allowed := range v.config.AllowedNamespaces {
		if ns == allowed {
			return
		}
	}
	result.addError("namespace %q is not in allowed list %v", ns, v.config.AllowedNamespaces)
}

// Layer 3: Resource limits — reject jobs exceeding configurable caps
func (v *Validator) validateResourceLimits(tmpl *corev1.PodTemplateSpec, result *ValidationResult) {
	if tmpl == nil {
		return
	}

	var totalGPUs int64
	var totalCPUs int64
	var totalMemory resource.Quantity

	for _, c := range tmpl.Spec.Containers {
		if c.Resources.Limits != nil {
			if gpu, ok := c.Resources.Limits["nvidia.com/gpu"]; ok {
				totalGPUs += gpu.Value()
			}
			if cpu, ok := c.Resources.Limits[corev1.ResourceCPU]; ok {
				totalCPUs += cpu.Value()
			}
			if mem, ok := c.Resources.Limits[corev1.ResourceMemory]; ok {
				totalMemory.Add(mem)
			}
		}
	}

	if v.config.MaxGPUsPerJob > 0 && totalGPUs > int64(v.config.MaxGPUsPerJob) {
		result.addError("job requests %d GPUs, exceeds max %d", totalGPUs, v.config.MaxGPUsPerJob)
	}

	if v.config.MaxCPUsPerJob > 0 && totalCPUs > int64(v.config.MaxCPUsPerJob) {
		result.addError("job requests %d CPUs, exceeds max %d", totalCPUs, v.config.MaxCPUsPerJob)
	}

	if v.config.MaxMemoryPerJob != "" {
		maxMem := resource.MustParse(v.config.MaxMemoryPerJob)
		if totalMemory.Cmp(maxMem) > 0 {
			result.addError("job requests %s memory, exceeds max %s", totalMemory.String(), v.config.MaxMemoryPerJob)
		}
	}
}

// Layer 4: Security context — no privileged, drop caps
func (v *Validator) validateSecurityContext(tmpl *corev1.PodTemplateSpec, result *ValidationResult) {
	if tmpl == nil {
		return
	}

	// Pod-level checks
	if tmpl.Spec.SecurityContext != nil {
		// (no pod-level privileged field, but check host namespaces)
	}

	if v.config.DenyHostNetwork && tmpl.Spec.HostNetwork {
		result.addError("hostNetwork is not allowed")
	}
	if v.config.DenyHostPID && tmpl.Spec.HostPID {
		result.addError("hostPID is not allowed")
	}

	// Container-level checks
	for _, c := range tmpl.Spec.Containers {
		if c.SecurityContext == nil {
			continue
		}

		if v.config.DenyPrivileged && c.SecurityContext.Privileged != nil && *c.SecurityContext.Privileged {
			result.addError("container %q runs as privileged, which is not allowed", c.Name)
		}

		if v.config.RequireDropAllCaps {
			if c.SecurityContext.Capabilities == nil || !containsCapability(c.SecurityContext.Capabilities.Drop, "ALL") {
				result.addWarning("container %q does not drop ALL capabilities", c.Name)
			}
		}
	}
}

// Layer 5: Image registry allow-list
func (v *Validator) validateImageRegistries(tmpl *corev1.PodTemplateSpec, result *ValidationResult) {
	if tmpl == nil || len(v.config.AllowedRegistries) == 0 {
		return
	}

	for _, c := range tmpl.Spec.Containers {
		if !isAllowedImage(c.Image, v.config.AllowedRegistries) {
			result.addWarning("container %q uses image %q from untrusted registry (allowed: %v)",
				c.Name, c.Image, v.config.AllowedRegistries)
		}
	}
}

// =============================================================================
// HELPERS
// =============================================================================

func containsCapability(caps []corev1.Capability, target string) bool {
	for _, c := range caps {
		if string(c) == target {
			return true
		}
	}
	return false
}

func isAllowedImage(image string, allowed []string) bool {
	for _, registry := range allowed {
		if strings.HasPrefix(image, registry+"/") || strings.HasPrefix(image, registry) {
			return true
		}
	}
	// Docker Hub images may not have a registry prefix
	if !strings.Contains(image, "/") || !strings.Contains(strings.Split(image, "/")[0], ".") {
		for _, registry := range allowed {
			if registry == "docker.io" {
				return true
			}
		}
	}
	return false
}

// extractNamespace returns the namespace from a runtime.Object if available.
func extractNamespace(obj runtime.Object) string {
	switch o := obj.(type) {
	case *batchv1.Job:
		return o.Namespace
	case *appsv1.Deployment:
		return o.Namespace
	default:
		// Use ObjectMeta accessor for CRDs
		type namespaceable interface {
			GetNamespace() string
		}
		if ns, ok := obj.(namespaceable); ok {
			return ns.GetNamespace()
		}
		return ""
	}
}

// extractPodTemplates extracts PodTemplateSpecs from known K8s resource types.
func extractPodTemplates(obj runtime.Object) []*corev1.PodTemplateSpec {
	var templates []*corev1.PodTemplateSpec

	switch o := obj.(type) {
	case *batchv1.Job:
		templates = append(templates, &o.Spec.Template)
	case *appsv1.Deployment:
		templates = append(templates, &o.Spec.Template)
	}

	// For CRDs (PyTorchJob, RayJob, etc.), we'd need type assertions
	// or unstructured traversal. This covers the core K8s types;
	// CRD-specific extraction is added as needed.

	return templates
}
