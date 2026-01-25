package orchestration

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestMapKubernetesStatus tests Kubernetes status mapping logic
func TestMapKubernetesStatus(t *testing.T) {
	// Create a minimal controller just to test the mapping method
	controller := &StatusSyncController{}

	tests := []struct {
		name       string
		k8sStatus  string
		wantStatus string
	}{
		{"Pending maps to queued", "Pending", "queued"},
		{"Running maps to running", "Running", "running"},
		{"Completed maps to completed", "Completed", "completed"},
		{"Succeeded maps to completed", "Succeeded", "completed"},
		{"Failed maps to failed", "Failed", "failed"},
		{"Unknown maps to running", "Unknown", "running"},
		{"Other status maps to running", "SomeOtherStatus", "running"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := controller.mapKubernetesStatus(tt.k8sStatus)
			assert.Equal(t, tt.wantStatus, got)
		})
	}
}

// TestStatusTransitions tests expected status transitions
func TestStatusTransitions(t *testing.T) {
	controller := &StatusSyncController{}

	// Test expected transitions
	transitions := map[string]string{
		"Pending":   "queued",   // Job waiting to be scheduled
		"Running":   "running",  // Job is executing
		"Succeeded": "completed", // Job finished successfully
		"Completed": "completed", // Job finished successfully (alternate status)
		"Failed":    "failed",    // Job failed
		"Unknown":   "running",   // Unknown status -> keep as running
	}

	for k8sStatus, expectedDBStatus := range transitions {
		t.Run("Transition "+k8sStatus+" to "+expectedDBStatus, func(t *testing.T) {
			got := controller.mapKubernetesStatus(k8sStatus)
			assert.Equal(t, expectedDBStatus, got,
				"Expected %s to map to %s, but got %s", k8sStatus, expectedDBStatus, got)
		})
	}
}

// TestStatusMappingIdempotent tests that mapping is idempotent
func TestStatusMappingIdempotent(t *testing.T) {
	controller := &StatusSyncController{}

	testCases := []string{"Pending", "Running", "Succeeded", "Failed", "Unknown"}

	for _, status := range testCases {
		first := controller.mapKubernetesStatus(status)
		second := controller.mapKubernetesStatus(status)

		assert.Equal(t, first, second,
			"Multiple calls to mapKubernetesStatus should return the same result")
	}
}
