// Package admission provides Kubernetes admission webhooks for validating
// and mutating GPU workloads before they are scheduled.
package admission

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	admissionv1 "k8s.io/api/admission/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
)

var (
	runtimeScheme = runtime.NewScheme()
	codecs        = serializer.NewCodecFactory(runtimeScheme)
	deserializer  = codecs.UniversalDeserializer()
)

// WebhookServer handles admission webhook requests
type WebhookServer struct {
	// Configuration
	config *WebhookConfig

	// Validators
	validators []Validator

	// Mutators
	mutators []Mutator

	// Metrics
	metrics *WebhookMetrics

	// HTTP server
	server *http.Server

	mu sync.RWMutex
}

// WebhookConfig configures the admission webhook server
type WebhookConfig struct {
	// Server settings
	Port     int    `json:"port"`
	CertFile string `json:"certFile"`
	KeyFile  string `json:"keyFile"`

	// Validation settings
	EnableValidation bool `json:"enableValidation"`
	EnableMutation   bool `json:"enableMutation"`

	// Resource limits
	MaxGPUsPerWorkload  int `json:"maxGpusPerWorkload"`
	MaxNodesPerWorkload int `json:"maxNodesPerWorkload"`
	MaxMemoryPerPodGB   int `json:"maxMemoryPerPodGb"`

	// Tenant settings
	RequireTenantLabel    bool     `json:"requireTenantLabel"`
	AllowedTenants        []string `json:"allowedTenants"`
	EnforceTenantQuotas   bool     `json:"enforceTenantQuotas"`
	DefaultTenant         string   `json:"defaultTenant"`

	// Security settings
	RequireSecurityContext bool `json:"requireSecurityContext"`
	DisallowPrivileged     bool `json:"disallowPrivileged"`
	DisallowHostNetwork    bool `json:"disallowHostNetwork"`
	DisallowHostPID        bool `json:"disallowHostPid"`

	// GPU settings
	RequireGPULimits       bool     `json:"requireGpuLimits"`
	AllowedGPUTypes        []string `json:"allowedGpuTypes"`
	EnforceMIGProfiles     bool     `json:"enforceMigProfiles"`
	AllowedMIGProfiles     []string `json:"allowedMigProfiles"`

	// Scheduling settings
	RequireNodeSelector    bool              `json:"requireNodeSelector"`
	RequiredNodeSelectors  map[string]string `json:"requiredNodeSelectors"`
	EnforceTopologySpread  bool              `json:"enforceTopologySpread"`
	RequirePriorityClass   bool              `json:"requirePriorityClass"`
	AllowedPriorityClasses []string          `json:"allowedPriorityClasses"`
}

// DefaultWebhookConfig returns production-ready defaults
func DefaultWebhookConfig() *WebhookConfig {
	return &WebhookConfig{
		Port:                8443,
		EnableValidation:    true,
		EnableMutation:      true,
		MaxGPUsPerWorkload:  64,
		MaxNodesPerWorkload: 16,
		MaxMemoryPerPodGB:   2048,
		RequireTenantLabel:  true,
		EnforceTenantQuotas: true,
		DefaultTenant:       "default",
		RequireSecurityContext: true,
		DisallowPrivileged:     true,
		DisallowHostNetwork:    true,
		DisallowHostPID:        true,
		RequireGPULimits:       true,
		AllowedGPUTypes: []string{
			"nvidia.com/gpu",
			"nvidia.com/mig-1g.5gb",
			"nvidia.com/mig-2g.10gb",
			"nvidia.com/mig-3g.20gb",
			"nvidia.com/mig-4g.40gb",
			"nvidia.com/mig-7g.80gb",
			"amd.com/gpu",
			"intel.com/gpu",
		},
		EnforceMIGProfiles: false,
		AllowedMIGProfiles: []string{
			"1g.5gb", "2g.10gb", "3g.20gb", "4g.40gb", "7g.80gb",
		},
		RequireNodeSelector:    false,
		EnforceTopologySpread:  true,
		RequirePriorityClass:   true,
		AllowedPriorityClasses: []string{"low", "medium", "high", "critical"},
	}
}

// Validator validates admission requests
type Validator interface {
	Name() string
	Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult
}

// Mutator mutates admission requests
type Mutator interface {
	Name() string
	Mutate(ctx context.Context, req *AdmissionRequest) *MutationResult
}

// AdmissionRequest wraps the K8s admission request with parsed objects
type AdmissionRequest struct {
	Raw       *admissionv1.AdmissionRequest
	Pod       *corev1.Pod
	Namespace string
	Name      string
	Operation admissionv1.Operation
	UserInfo  UserInfo
}

// UserInfo contains information about the requesting user
type UserInfo struct {
	Username string
	UID      string
	Groups   []string
	Tenant   string
}

// ValidationResult contains the result of validation
type ValidationResult struct {
	Allowed bool
	Reason  string
	Message string
	Errors  []ValidationError
}

// ValidationError represents a single validation error
type ValidationError struct {
	Field   string
	Message string
	Code    string
}

// MutationResult contains the result of mutation
type MutationResult struct {
	Mutated bool
	Patches []PatchOperation
	Message string
}

// PatchOperation represents a JSON patch operation
type PatchOperation struct {
	Op    string      `json:"op"`
	Path  string      `json:"path"`
	Value interface{} `json:"value,omitempty"`
}

// WebhookMetrics tracks webhook performance
type WebhookMetrics struct {
	RequestsTotal     int64
	RequestsAllowed   int64
	RequestsDenied    int64
	RequestsMutated   int64
	ValidationLatency []time.Duration
	MutationLatency   []time.Duration
	mu                sync.Mutex
}

// NewWebhookServer creates a new admission webhook server
func NewWebhookServer(config *WebhookConfig) *WebhookServer {
	if config == nil {
		config = DefaultWebhookConfig()
	}

	ws := &WebhookServer{
		config:     config,
		validators: make([]Validator, 0),
		mutators:   make([]Mutator, 0),
		metrics:    &WebhookMetrics{},
	}

	// Register default validators
	ws.RegisterValidator(&ResourceLimitValidator{config: config})
	ws.RegisterValidator(&SecurityContextValidator{config: config})
	ws.RegisterValidator(&TenantValidator{config: config})
	ws.RegisterValidator(&GPUValidator{config: config})
	ws.RegisterValidator(&SchedulingValidator{config: config})

	// Register default mutators
	ws.RegisterMutator(&DefaultsMutator{config: config})
	ws.RegisterMutator(&TenantMutator{config: config})
	ws.RegisterMutator(&TopologyMutator{config: config})

	return ws
}

// RegisterValidator adds a validator
func (ws *WebhookServer) RegisterValidator(v Validator) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	ws.validators = append(ws.validators, v)
}

// RegisterMutator adds a mutator
func (ws *WebhookServer) RegisterMutator(m Mutator) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	ws.mutators = append(ws.mutators, m)
}

// Start starts the webhook server
func (ws *WebhookServer) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/validate", ws.handleValidate)
	mux.HandleFunc("/mutate", ws.handleMutate)
	mux.HandleFunc("/health", ws.handleHealth)
	mux.HandleFunc("/metrics", ws.handleMetrics)

	ws.server = &http.Server{
		Addr:         fmt.Sprintf(":%d", ws.config.Port),
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if ws.config.CertFile != "" && ws.config.KeyFile != "" {
			errCh <- ws.server.ListenAndServeTLS(ws.config.CertFile, ws.config.KeyFile)
		} else {
			errCh <- ws.server.ListenAndServe()
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		return ws.server.Shutdown(context.Background())
	}
}

// handleValidate handles validation webhook requests
func (ws *WebhookServer) handleValidate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ws.metrics.mu.Lock()
	ws.metrics.RequestsTotal++
	ws.metrics.mu.Unlock()

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.writeError(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	// Decode admission review
	admissionReview := &admissionv1.AdmissionReview{}
	if _, _, err := deserializer.Decode(body, nil, admissionReview); err != nil {
		ws.writeError(w, "failed to decode admission review", http.StatusBadRequest)
		return
	}

	// Parse admission request
	admissionReq, err := ws.parseAdmissionRequest(admissionReview.Request)
	if err != nil {
		ws.writeError(w, fmt.Sprintf("failed to parse request: %v", err), http.StatusBadRequest)
		return
	}

	// Run validators
	ctx := r.Context()
	var allErrors []ValidationError
	allowed := true

	ws.mu.RLock()
	validators := ws.validators
	ws.mu.RUnlock()

	for _, validator := range validators {
		result := validator.Validate(ctx, admissionReq)
		if !result.Allowed {
			allowed = false
			allErrors = append(allErrors, result.Errors...)
		}
	}

	// Build response
	response := &admissionv1.AdmissionResponse{
		UID:     admissionReview.Request.UID,
		Allowed: allowed,
	}

	if !allowed {
		response.Result = &metav1.Status{
			Code:    http.StatusForbidden,
			Message: ws.formatErrors(allErrors),
		}
		ws.metrics.mu.Lock()
		ws.metrics.RequestsDenied++
		ws.metrics.mu.Unlock()
	} else {
		ws.metrics.mu.Lock()
		ws.metrics.RequestsAllowed++
		ws.metrics.mu.Unlock()
	}

	ws.metrics.mu.Lock()
	ws.metrics.ValidationLatency = append(ws.metrics.ValidationLatency, time.Since(start))
	ws.metrics.mu.Unlock()

	ws.writeResponse(w, string(admissionReview.Request.UID), response)
}

// handleMutate handles mutation webhook requests
func (ws *WebhookServer) handleMutate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ws.metrics.mu.Lock()
	ws.metrics.RequestsTotal++
	ws.metrics.mu.Unlock()

	// Read request body
	body, err := io.ReadAll(r.Body)
	if err != nil {
		ws.writeError(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	// Decode admission review
	admissionReview := &admissionv1.AdmissionReview{}
	if _, _, err := deserializer.Decode(body, nil, admissionReview); err != nil {
		ws.writeError(w, "failed to decode admission review", http.StatusBadRequest)
		return
	}

	// Parse admission request
	admissionReq, err := ws.parseAdmissionRequest(admissionReview.Request)
	if err != nil {
		ws.writeError(w, fmt.Sprintf("failed to parse request: %v", err), http.StatusBadRequest)
		return
	}

	// Run mutators
	ctx := r.Context()
	var allPatches []PatchOperation

	ws.mu.RLock()
	mutators := ws.mutators
	ws.mu.RUnlock()

	for _, mutator := range mutators {
		result := mutator.Mutate(ctx, admissionReq)
		if result.Mutated {
			allPatches = append(allPatches, result.Patches...)
		}
	}

	// Build response
	response := &admissionv1.AdmissionResponse{
		UID:     admissionReview.Request.UID,
		Allowed: true,
	}

	if len(allPatches) > 0 {
		patchBytes, err := json.Marshal(allPatches)
		if err != nil {
			ws.writeError(w, "failed to marshal patches", http.StatusInternalServerError)
			return
		}
		patchType := admissionv1.PatchTypeJSONPatch
		response.Patch = patchBytes
		response.PatchType = &patchType

		ws.metrics.mu.Lock()
		ws.metrics.RequestsMutated++
		ws.metrics.mu.Unlock()
	}

	ws.metrics.mu.Lock()
	ws.metrics.MutationLatency = append(ws.metrics.MutationLatency, time.Since(start))
	ws.metrics.mu.Unlock()

	ws.writeResponse(w, string(admissionReview.Request.UID), response)
}

// handleHealth handles health check requests
func (ws *WebhookServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

// handleMetrics handles metrics requests
func (ws *WebhookServer) handleMetrics(w http.ResponseWriter, r *http.Request) {
	ws.metrics.mu.Lock()
	defer ws.metrics.mu.Unlock()

	metrics := map[string]interface{}{
		"requests_total":   ws.metrics.RequestsTotal,
		"requests_allowed": ws.metrics.RequestsAllowed,
		"requests_denied":  ws.metrics.RequestsDenied,
		"requests_mutated": ws.metrics.RequestsMutated,
	}

	// Calculate average latencies
	if len(ws.metrics.ValidationLatency) > 0 {
		var total time.Duration
		for _, l := range ws.metrics.ValidationLatency {
			total += l
		}
		metrics["validation_latency_avg_ms"] = total.Milliseconds() / int64(len(ws.metrics.ValidationLatency))
	}

	if len(ws.metrics.MutationLatency) > 0 {
		var total time.Duration
		for _, l := range ws.metrics.MutationLatency {
			total += l
		}
		metrics["mutation_latency_avg_ms"] = total.Milliseconds() / int64(len(ws.metrics.MutationLatency))
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metrics)
}

// parseAdmissionRequest parses the admission request
func (ws *WebhookServer) parseAdmissionRequest(req *admissionv1.AdmissionRequest) (*AdmissionRequest, error) {
	admissionReq := &AdmissionRequest{
		Raw:       req,
		Namespace: req.Namespace,
		Name:      req.Name,
		Operation: req.Operation,
		UserInfo: UserInfo{
			Username: req.UserInfo.Username,
			UID:      req.UserInfo.UID,
			Groups:   req.UserInfo.Groups,
		},
	}

	// Parse Pod if this is a Pod request
	if req.Kind.Kind == "Pod" {
		pod := &corev1.Pod{}
		if err := json.Unmarshal(req.Object.Raw, pod); err != nil {
			return nil, fmt.Errorf("failed to unmarshal pod: %w", err)
		}
		admissionReq.Pod = pod

		// Extract tenant from labels
		if pod.Labels != nil {
			admissionReq.UserInfo.Tenant = pod.Labels["quantum.io/tenant"]
		}
	}

	return admissionReq, nil
}

// writeResponse writes the admission response
func (ws *WebhookServer) writeResponse(w http.ResponseWriter, uid string, response *admissionv1.AdmissionResponse) {
	review := &admissionv1.AdmissionReview{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "admission.k8s.io/v1",
			Kind:       "AdmissionReview",
		},
		Response: response,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(review)
}

// writeError writes an error response
func (ws *WebhookServer) writeError(w http.ResponseWriter, message string, code int) {
	http.Error(w, message, code)
}

// formatErrors formats validation errors into a message
func (ws *WebhookServer) formatErrors(errors []ValidationError) string {
	var messages []string
	for _, e := range errors {
		messages = append(messages, fmt.Sprintf("[%s] %s: %s", e.Code, e.Field, e.Message))
	}
	return strings.Join(messages, "; ")
}

// =============================================================================
// VALIDATORS
// =============================================================================

// ResourceLimitValidator validates resource limits
type ResourceLimitValidator struct {
	config *WebhookConfig
}

func (v *ResourceLimitValidator) Name() string { return "ResourceLimitValidator" }

func (v *ResourceLimitValidator) Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult {
	result := &ValidationResult{Allowed: true}

	if req.Pod == nil {
		return result
	}

	totalGPUs := 0
	totalMemoryGB := int64(0)

	for _, container := range req.Pod.Spec.Containers {
		// Check GPU limits
		for resourceName, quantity := range container.Resources.Limits {
			if isGPUResource(string(resourceName)) {
				totalGPUs += int(quantity.Value())
			}
			if resourceName == corev1.ResourceMemory {
				totalMemoryGB += quantity.Value() / (1024 * 1024 * 1024)
			}
		}
	}

	// Validate GPU limits
	if totalGPUs > v.config.MaxGPUsPerWorkload {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.containers[*].resources.limits",
			Message: fmt.Sprintf("total GPUs (%d) exceeds maximum allowed (%d)", totalGPUs, v.config.MaxGPUsPerWorkload),
			Code:    "GPU_LIMIT_EXCEEDED",
		})
	}

	// Validate memory limits
	if int(totalMemoryGB) > v.config.MaxMemoryPerPodGB {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.containers[*].resources.limits.memory",
			Message: fmt.Sprintf("total memory (%dGB) exceeds maximum allowed (%dGB)", totalMemoryGB, v.config.MaxMemoryPerPodGB),
			Code:    "MEMORY_LIMIT_EXCEEDED",
		})
	}

	// Require GPU limits if configured
	if v.config.RequireGPULimits && totalGPUs == 0 {
		// Check if any container requests GPUs without limits
		for i, container := range req.Pod.Spec.Containers {
			for resourceName := range container.Resources.Requests {
				if isGPUResource(string(resourceName)) {
					if _, hasLimit := container.Resources.Limits[resourceName]; !hasLimit {
						result.Allowed = false
						result.Errors = append(result.Errors, ValidationError{
							Field:   fmt.Sprintf("spec.containers[%d].resources.limits", i),
							Message: "GPU limits must be specified when requesting GPUs",
							Code:    "GPU_LIMIT_REQUIRED",
						})
					}
				}
			}
		}
	}

	return result
}

// SecurityContextValidator validates security context
type SecurityContextValidator struct {
	config *WebhookConfig
}

func (v *SecurityContextValidator) Name() string { return "SecurityContextValidator" }

func (v *SecurityContextValidator) Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult {
	result := &ValidationResult{Allowed: true}

	if req.Pod == nil {
		return result
	}

	// Check pod security context
	if v.config.RequireSecurityContext {
		if req.Pod.Spec.SecurityContext == nil {
			result.Allowed = false
			result.Errors = append(result.Errors, ValidationError{
				Field:   "spec.securityContext",
				Message: "pod security context is required",
				Code:    "SECURITY_CONTEXT_REQUIRED",
			})
		}
	}

	// Check for privileged containers
	if v.config.DisallowPrivileged {
		for i, container := range req.Pod.Spec.Containers {
			if container.SecurityContext != nil && container.SecurityContext.Privileged != nil && *container.SecurityContext.Privileged {
				result.Allowed = false
				result.Errors = append(result.Errors, ValidationError{
					Field:   fmt.Sprintf("spec.containers[%d].securityContext.privileged", i),
					Message: "privileged containers are not allowed",
					Code:    "PRIVILEGED_NOT_ALLOWED",
				})
			}
		}
	}

	// Check for host network
	if v.config.DisallowHostNetwork && req.Pod.Spec.HostNetwork {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.hostNetwork",
			Message: "host network is not allowed",
			Code:    "HOST_NETWORK_NOT_ALLOWED",
		})
	}

	// Check for host PID
	if v.config.DisallowHostPID && req.Pod.Spec.HostPID {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.hostPID",
			Message: "host PID is not allowed",
			Code:    "HOST_PID_NOT_ALLOWED",
		})
	}

	return result
}

// TenantValidator validates tenant labels and quotas
type TenantValidator struct {
	config *WebhookConfig
}

func (v *TenantValidator) Name() string { return "TenantValidator" }

func (v *TenantValidator) Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult {
	result := &ValidationResult{Allowed: true}

	if req.Pod == nil {
		return result
	}

	// Check for tenant label
	tenant := ""
	if req.Pod.Labels != nil {
		tenant = req.Pod.Labels["quantum.io/tenant"]
	}

	if v.config.RequireTenantLabel && tenant == "" {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "metadata.labels[quantum.io/tenant]",
			Message: "tenant label is required",
			Code:    "TENANT_LABEL_REQUIRED",
		})
		return result
	}

	// Validate tenant is allowed
	if len(v.config.AllowedTenants) > 0 && tenant != "" {
		allowed := false
		for _, t := range v.config.AllowedTenants {
			if t == tenant {
				allowed = true
				break
			}
		}
		if !allowed {
			result.Allowed = false
			result.Errors = append(result.Errors, ValidationError{
				Field:   "metadata.labels[quantum.io/tenant]",
				Message: fmt.Sprintf("tenant '%s' is not in the allowed list", tenant),
				Code:    "TENANT_NOT_ALLOWED",
			})
		}
	}

	return result
}

// GPUValidator validates GPU-specific settings
type GPUValidator struct {
	config *WebhookConfig
}

func (v *GPUValidator) Name() string { return "GPUValidator" }

func (v *GPUValidator) Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult {
	result := &ValidationResult{Allowed: true}

	if req.Pod == nil {
		return result
	}

	for i, container := range req.Pod.Spec.Containers {
		for resourceName := range container.Resources.Limits {
			if isGPUResource(string(resourceName)) {
				// Check if GPU type is allowed
				allowed := false
				for _, allowedType := range v.config.AllowedGPUTypes {
					if string(resourceName) == allowedType {
						allowed = true
						break
					}
				}
				if !allowed && len(v.config.AllowedGPUTypes) > 0 {
					result.Allowed = false
					result.Errors = append(result.Errors, ValidationError{
						Field:   fmt.Sprintf("spec.containers[%d].resources.limits[%s]", i, resourceName),
						Message: fmt.Sprintf("GPU type '%s' is not allowed", resourceName),
						Code:    "GPU_TYPE_NOT_ALLOWED",
					})
				}

				// Check MIG profile if enforced
				if v.config.EnforceMIGProfiles && strings.Contains(string(resourceName), "mig-") {
					migProfile := extractMIGProfile(string(resourceName))
					migAllowed := false
					for _, allowedProfile := range v.config.AllowedMIGProfiles {
						if migProfile == allowedProfile {
							migAllowed = true
							break
						}
					}
					if !migAllowed {
						result.Allowed = false
						result.Errors = append(result.Errors, ValidationError{
							Field:   fmt.Sprintf("spec.containers[%d].resources.limits[%s]", i, resourceName),
							Message: fmt.Sprintf("MIG profile '%s' is not allowed", migProfile),
							Code:    "MIG_PROFILE_NOT_ALLOWED",
						})
					}
				}
			}
		}
	}

	return result
}

// SchedulingValidator validates scheduling settings
type SchedulingValidator struct {
	config *WebhookConfig
}

func (v *SchedulingValidator) Name() string { return "SchedulingValidator" }

func (v *SchedulingValidator) Validate(ctx context.Context, req *AdmissionRequest) *ValidationResult {
	result := &ValidationResult{Allowed: true}

	if req.Pod == nil {
		return result
	}

	// Check for required node selector
	if v.config.RequireNodeSelector && len(req.Pod.Spec.NodeSelector) == 0 {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.nodeSelector",
			Message: "node selector is required",
			Code:    "NODE_SELECTOR_REQUIRED",
		})
	}

	// Check for required node selector values
	for key, requiredValue := range v.config.RequiredNodeSelectors {
		if actualValue, ok := req.Pod.Spec.NodeSelector[key]; !ok || actualValue != requiredValue {
			result.Allowed = false
			result.Errors = append(result.Errors, ValidationError{
				Field:   fmt.Sprintf("spec.nodeSelector[%s]", key),
				Message: fmt.Sprintf("node selector '%s' must be '%s'", key, requiredValue),
				Code:    "NODE_SELECTOR_INVALID",
			})
		}
	}

	// Check for priority class
	if v.config.RequirePriorityClass && req.Pod.Spec.PriorityClassName == "" {
		result.Allowed = false
		result.Errors = append(result.Errors, ValidationError{
			Field:   "spec.priorityClassName",
			Message: "priority class is required",
			Code:    "PRIORITY_CLASS_REQUIRED",
		})
	}

	// Validate priority class is allowed
	if req.Pod.Spec.PriorityClassName != "" && len(v.config.AllowedPriorityClasses) > 0 {
		allowed := false
		for _, pc := range v.config.AllowedPriorityClasses {
			if pc == req.Pod.Spec.PriorityClassName {
				allowed = true
				break
			}
		}
		if !allowed {
			result.Allowed = false
			result.Errors = append(result.Errors, ValidationError{
				Field:   "spec.priorityClassName",
				Message: fmt.Sprintf("priority class '%s' is not allowed", req.Pod.Spec.PriorityClassName),
				Code:    "PRIORITY_CLASS_NOT_ALLOWED",
			})
		}
	}

	return result
}

// =============================================================================
// MUTATORS
// =============================================================================

// DefaultsMutator adds default values
type DefaultsMutator struct {
	config *WebhookConfig
}

func (m *DefaultsMutator) Name() string { return "DefaultsMutator" }

func (m *DefaultsMutator) Mutate(ctx context.Context, req *AdmissionRequest) *MutationResult {
	result := &MutationResult{}

	if req.Pod == nil {
		return result
	}

	// Add default labels if missing
	if req.Pod.Labels == nil {
		result.Mutated = true
		result.Patches = append(result.Patches, PatchOperation{
			Op:    "add",
			Path:  "/metadata/labels",
			Value: map[string]string{},
		})
	}

	// Add quantum.io/managed label
	if req.Pod.Labels == nil || req.Pod.Labels["quantum.io/managed"] == "" {
		result.Mutated = true
		result.Patches = append(result.Patches, PatchOperation{
			Op:    "add",
			Path:  "/metadata/labels/quantum.io~1managed",
			Value: "true",
		})
	}

	// Add default priority class
	if req.Pod.Spec.PriorityClassName == "" && m.config.RequirePriorityClass {
		result.Mutated = true
		result.Patches = append(result.Patches, PatchOperation{
			Op:    "add",
			Path:  "/spec/priorityClassName",
			Value: "medium",
		})
	}

	return result
}

// TenantMutator adds tenant labels
type TenantMutator struct {
	config *WebhookConfig
}

func (m *TenantMutator) Name() string { return "TenantMutator" }

func (m *TenantMutator) Mutate(ctx context.Context, req *AdmissionRequest) *MutationResult {
	result := &MutationResult{}

	if req.Pod == nil {
		return result
	}

	// Add default tenant if missing
	tenant := ""
	if req.Pod.Labels != nil {
		tenant = req.Pod.Labels["quantum.io/tenant"]
	}

	if tenant == "" && m.config.DefaultTenant != "" {
		// Ensure labels exist
		if req.Pod.Labels == nil {
			result.Mutated = true
			result.Patches = append(result.Patches, PatchOperation{
				Op:    "add",
				Path:  "/metadata/labels",
				Value: map[string]string{},
			})
		}

		result.Mutated = true
		result.Patches = append(result.Patches, PatchOperation{
			Op:    "add",
			Path:  "/metadata/labels/quantum.io~1tenant",
			Value: m.config.DefaultTenant,
		})
	}

	return result
}

// TopologyMutator adds topology spread constraints
type TopologyMutator struct {
	config *WebhookConfig
}

func (m *TopologyMutator) Name() string { return "TopologyMutator" }

func (m *TopologyMutator) Mutate(ctx context.Context, req *AdmissionRequest) *MutationResult {
	result := &MutationResult{}

	if req.Pod == nil || !m.config.EnforceTopologySpread {
		return result
	}

	// Check if pod requests GPUs
	hasGPUs := false
	for _, container := range req.Pod.Spec.Containers {
		for resourceName := range container.Resources.Limits {
			if isGPUResource(string(resourceName)) {
				hasGPUs = true
				break
			}
		}
	}

	// Add topology spread constraints for GPU workloads
	if hasGPUs && len(req.Pod.Spec.TopologySpreadConstraints) == 0 {
		result.Mutated = true
		result.Patches = append(result.Patches, PatchOperation{
			Op:   "add",
			Path: "/spec/topologySpreadConstraints",
			Value: []corev1.TopologySpreadConstraint{
				{
					MaxSkew:           1,
					TopologyKey:       "topology.kubernetes.io/zone",
					WhenUnsatisfiable: corev1.ScheduleAnyway,
					LabelSelector: &metav1.LabelSelector{
						MatchLabels: map[string]string{
							"quantum.io/managed": "true",
						},
					},
				},
			},
		})
	}

	return result
}

// =============================================================================
// HELPER FUNCTIONS
// =============================================================================

func isGPUResource(resourceName string) bool {
	gpuPrefixes := []string{
		"nvidia.com/gpu",
		"nvidia.com/mig-",
		"amd.com/gpu",
		"intel.com/gpu",
		"habana.ai/gaudi",
		"aws.amazon.com/neuron",
	}
	for _, prefix := range gpuPrefixes {
		if strings.HasPrefix(resourceName, prefix) {
			return true
		}
	}
	return false
}

func extractMIGProfile(resourceName string) string {
	// nvidia.com/mig-1g.5gb -> 1g.5gb
	parts := strings.Split(resourceName, "mig-")
	if len(parts) == 2 {
		return parts[1]
	}
	return ""
}

// parseQuantity parses a resource quantity
func parseQuantity(s string) resource.Quantity {
	q, _ := resource.ParseQuantity(s)
	return q
}
