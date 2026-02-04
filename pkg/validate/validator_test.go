package validate

import (
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func boolPtr(b bool) *bool { return &b }

func makeJob(name, namespace, image string, gpus int64, mem string) *batchv1.Job {
	containers := []corev1.Container{
		{
			Name:  "main",
			Image: image,
			Resources: corev1.ResourceRequirements{
				Limits: corev1.ResourceList{},
			},
		},
	}
	if gpus > 0 {
		containers[0].Resources.Limits["nvidia.com/gpu"] = *resource.NewQuantity(gpus, resource.DecimalSI)
	}
	if mem != "" {
		containers[0].Resources.Limits[corev1.ResourceMemory] = resource.MustParse(mem)
	}
	return &batchv1.Job{
		TypeMeta: metav1.TypeMeta{Kind: "Job", APIVersion: "batch/v1"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: batchv1.JobSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: containers,
				},
			},
		},
	}
}

// =============================================================================
// BASIC VALIDATION
// =============================================================================

func TestValidate_NilObject(t *testing.T) {
	v := NewValidator(nil)
	r := v.Validate(nil)
	if r.OK() {
		t.Error("Expected error for nil object")
	}
}

func TestValidate_ValidJob(t *testing.T) {
	v := NewValidator(DefaultValidationConfig())
	job := makeJob("test-job", "default", "pytorch/pytorch:latest", 4, "64Gi")
	r := v.Validate(job)
	if !r.OK() {
		t.Errorf("Valid job should pass: %s", r.Error())
	}
}

// =============================================================================
// LAYER 2: NAMESPACE ALLOW-LIST
// =============================================================================

func TestValidate_NamespaceAllowed(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedNamespaces = []string{"default", "ml-team"}
	v := NewValidator(cfg)

	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	r := v.Validate(job)
	if !r.OK() {
		t.Errorf("default namespace should be allowed: %s", r.Error())
	}
}

func TestValidate_NamespaceDenied(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedNamespaces = []string{"default", "ml-team"}
	v := NewValidator(cfg)

	job := makeJob("test", "kube-system", "ubuntu:latest", 0, "")
	r := v.Validate(job)
	if r.OK() {
		t.Error("kube-system namespace should be denied")
	}
}

func TestValidate_NamespaceNoRestriction(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedNamespaces = nil // no restriction
	v := NewValidator(cfg)

	job := makeJob("test", "any-namespace", "ubuntu:latest", 0, "")
	r := v.Validate(job)
	if !r.OK() {
		t.Errorf("No namespace restriction should allow anything: %s", r.Error())
	}
}

// =============================================================================
// LAYER 3: RESOURCE LIMITS
// =============================================================================

func TestValidate_GPUWithinCap(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.MaxGPUsPerJob = 64
	v := NewValidator(cfg)

	job := makeJob("test", "default", "pytorch:latest", 32, "")
	r := v.Validate(job)
	if !r.OK() {
		t.Errorf("32 GPUs should be within 64 cap: %s", r.Error())
	}
}

func TestValidate_GPUExceedsCap(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.MaxGPUsPerJob = 64
	v := NewValidator(cfg)

	job := makeJob("test", "default", "pytorch:latest", 128, "")
	r := v.Validate(job)
	if r.OK() {
		t.Error("128 GPUs should exceed 64 cap")
	}
}

func TestValidate_MemoryExceedsCap(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.MaxMemoryPerJob = "256Gi"
	v := NewValidator(cfg)

	job := makeJob("test", "default", "pytorch:latest", 0, "512Gi")
	r := v.Validate(job)
	if r.OK() {
		t.Error("512Gi memory should exceed 256Gi cap")
	}
}

// =============================================================================
// LAYER 4: SECURITY CONTEXT
// =============================================================================

func TestValidate_PrivilegedDenied(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.DenyPrivileged = true
	v := NewValidator(cfg)

	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	job.Spec.Template.Spec.Containers[0].SecurityContext = &corev1.SecurityContext{
		Privileged: boolPtr(true),
	}
	r := v.Validate(job)
	if r.OK() {
		t.Error("Privileged container should be denied")
	}
}

func TestValidate_PrivilegedAllowed(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.DenyPrivileged = false
	v := NewValidator(cfg)

	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	job.Spec.Template.Spec.Containers[0].SecurityContext = &corev1.SecurityContext{
		Privileged: boolPtr(true),
	}
	r := v.Validate(job)
	if !r.OK() {
		t.Errorf("Privileged should be allowed when DenyPrivileged=false: %s", r.Error())
	}
}

func TestValidate_HostNetworkDenied(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.DenyHostNetwork = true
	v := NewValidator(cfg)

	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	job.Spec.Template.Spec.HostNetwork = true
	r := v.Validate(job)
	if r.OK() {
		t.Error("HostNetwork should be denied")
	}
}

func TestValidate_HostPIDDenied(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.DenyHostPID = true
	v := NewValidator(cfg)

	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	job.Spec.Template.Spec.HostPID = true
	r := v.Validate(job)
	if r.OK() {
		t.Error("HostPID should be denied")
	}
}

// =============================================================================
// LAYER 5: IMAGE REGISTRY ALLOW-LIST
// =============================================================================

func TestValidate_ImageAllowedRegistry(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedRegistries = []string{"docker.io", "nvcr.io", "ghcr.io"}
	v := NewValidator(cfg)

	job := makeJob("test", "default", "nvcr.io/nvidia/pytorch:latest", 0, "")
	r := v.Validate(job)
	// Allowed registry should not produce warnings
	if len(r.Warnings) > 0 {
		t.Errorf("Expected no warnings for allowed registry: %v", r.Warnings)
	}
}

func TestValidate_ImageUntrustedRegistry(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedRegistries = []string{"docker.io", "nvcr.io"}
	v := NewValidator(cfg)

	job := makeJob("test", "default", "evil-registry.com/backdoor:latest", 0, "")
	r := v.Validate(job)
	if len(r.Warnings) == 0 {
		t.Error("Expected warning for untrusted registry")
	}
}

func TestValidate_DockerHubShortImage(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedRegistries = []string{"docker.io"}
	v := NewValidator(cfg)

	// Docker Hub images like "ubuntu:latest" have no registry prefix
	job := makeJob("test", "default", "ubuntu:latest", 0, "")
	r := v.Validate(job)
	if len(r.Warnings) > 0 {
		t.Errorf("Docker Hub short image should be allowed: %v", r.Warnings)
	}
}

func TestValidate_NoRegistryRestriction(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.AllowedRegistries = nil
	v := NewValidator(cfg)

	job := makeJob("test", "default", "anything.anywhere.com/image:latest", 0, "")
	r := v.Validate(job)
	if len(r.Warnings) > 0 {
		t.Errorf("No registry restriction should produce no warnings: %v", r.Warnings)
	}
}

// =============================================================================
// DEPLOYMENT TYPE (not just Job)
// =============================================================================

func TestValidate_Deployment(t *testing.T) {
	cfg := DefaultValidationConfig()
	cfg.DenyPrivileged = true
	v := NewValidator(cfg)

	deploy := &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{Kind: "Deployment", APIVersion: "apps/v1"},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-deploy",
			Namespace: "default",
		},
		Spec: appsv1.DeploymentSpec{
			Template: corev1.PodTemplateSpec{
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{Name: "main", Image: "ubuntu:latest"},
					},
				},
			},
		},
	}

	r := v.Validate(deploy)
	if !r.OK() {
		t.Errorf("Valid deployment should pass: %s", r.Error())
	}
}

// =============================================================================
// VALIDATION RESULT
// =============================================================================

func TestValidationResult_OK(t *testing.T) {
	r := &ValidationResult{}
	if !r.OK() {
		t.Error("Empty result should be OK")
	}
	if r.Error() != "" {
		t.Error("Empty result should have empty Error()")
	}
}

func TestValidationResult_WithErrors(t *testing.T) {
	r := &ValidationResult{}
	r.addError("error1")
	r.addError("error2")
	if r.OK() {
		t.Error("Result with errors should not be OK")
	}
	if r.Error() == "" {
		t.Error("Error() should be non-empty")
	}
}

func TestDefaultValidationConfig(t *testing.T) {
	cfg := DefaultValidationConfig()
	if cfg.MaxGPUsPerJob != 128 {
		t.Errorf("Expected default MaxGPUsPerJob=128, got %d", cfg.MaxGPUsPerJob)
	}
	if !cfg.DenyPrivileged {
		t.Error("Expected default DenyPrivileged=true")
	}
	if !cfg.DenyHostNetwork {
		t.Error("Expected default DenyHostNetwork=true")
	}
}

// =============================================================================
// HELPER FUNCTIONS
// =============================================================================

func TestIsAllowedImage(t *testing.T) {
	allowed := []string{"docker.io", "nvcr.io", "ghcr.io"}

	tests := []struct {
		image string
		want  bool
	}{
		{"nvcr.io/nvidia/pytorch:latest", true},
		{"ghcr.io/google/jax:latest", true},
		{"docker.io/library/ubuntu:latest", true},
		{"ubuntu:latest", true},          // Docker Hub short form
		{"pytorch/pytorch:2.0", true},    // Docker Hub with org
		{"evil.com/malware:latest", false},
		{"quay.io/something:latest", false},
	}

	for _, tt := range tests {
		t.Run(tt.image, func(t *testing.T) {
			got := isAllowedImage(tt.image, allowed)
			if got != tt.want {
				t.Errorf("isAllowedImage(%q) = %v, want %v", tt.image, got, tt.want)
			}
		})
	}
}

func TestContainsCapability(t *testing.T) {
	caps := []corev1.Capability{"ALL", "NET_RAW"}
	if !containsCapability(caps, "ALL") {
		t.Error("Should find ALL capability")
	}
	if containsCapability(caps, "SYS_ADMIN") {
		t.Error("Should not find SYS_ADMIN")
	}
	if containsCapability(nil, "ALL") {
		t.Error("Nil slice should not contain anything")
	}
}
