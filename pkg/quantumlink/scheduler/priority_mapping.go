// Package scheduler provides priority mapping between K8s and Slurm
package scheduler

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	"k8s.io/client-go/kubernetes"
)

// MapK8sPriorityToSlurm maps Kubernetes priority class values to Slurm priorities
// K8s: -2,147,483,648 to +2,147,483,647 (int32)
// Slurm: 0 to 1,000,000 (uint32)
func MapK8sPriorityToSlurm(k8sPriority int32) int32 {
	const (
		// Slurm priority range
		SlurmMaxPriority = 1000000
		SlurmMinPriority = 0

		// K8s priority ranges
		K8sMaxSystemPriority = 2000000000  // System critical
		K8sMinSystemPriority = 1000000000  // System reservations
	)

	// Map based on K8s priority ranges
	switch {
	case k8sPriority >= K8sMaxSystemPriority:
		// System critical - map to maximum Slurm priority
		return SlurmMaxPriority

	case k8sPriority >= K8sMinSystemPriority:
		// System reserved - map to high priority
		return SlurmMaxPriority * 90 / 100

	case k8sPriority >= 1000000:
		// Very high priority - map to high Slurm priority
		return SlurmMaxPriority * 80 / 100

	case k8sPriority >= 100000:
		// High priority - map to upper-mid range
		return SlurmMaxPriority * 60 / 100

	case k8sPriority >= 10000:
		// Medium-high priority - map to mid range
		return SlurmMaxPriority * 40 / 100

	case k8sPriority >= 1000:
		// Medium priority - map to lower-mid range
		return SlurmMaxPriority * 20 / 100

	case k8sPriority > 0:
		// Low priority - map to low range
		return SlurmMaxPriority * 10 / 100

	default:
		// Zero or negative priority - map to minimum
		return SlurmMinPriority
	}
}

// MapSlurmPriorityToK8s maps Slurm priority to Kubernetes priority class
func MapSlurmPriorityToK8s(slurmPriority uint32) int32 {
	const (
		SlurmMaxPriority = 1000000
	)

	percentage := float64(slurmPriority) / float64(SlurmMaxPriority)

	switch {
	case percentage >= 0.9:
		return 2000000000 // System critical
	case percentage >= 0.7:
		return 1000000000 // System reserved
	case percentage >= 0.5:
		return 1000000    // Very high
	case percentage >= 0.3:
		return 100000     // High
	case percentage >= 0.1:
		return 10000      // Medium
	default:
		return 1000       // Low
	}
}

// GetPriorityClassName returns the priority class name for a given Slurm priority
func GetPriorityClassName(slurmPriority uint32) string {
	priority := MapSlurmPriorityToK8s(slurmPriority)

	switch {
	case priority >= 2000000000:
		return "system-critical"
	case priority >= 1000000000:
		return "system-reserved"
	case priority >= 1000000:
		return "very-high"
	case priority >= 100000:
		return "high"
	case priority >= 10000:
		return "medium"
	case priority >= 1000:
		return "low"
	default:
		return "default"
	}
}

// EnsurePriorityClass ensures a priority class exists in K8s
func EnsurePriorityClass(ctx context.Context, client kubernetes.Interface, name string, priority int32) error {
	priorityClass := &schedulingv1.PriorityClass{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
		},
		Value:         priority,
		GlobalDefault: priority == 0, // Only 0 is default
		Description:   fmt.Sprintf("Managed by QuantumLink - Slurm priority equivalent"),
	}

	_, err := client.SchedulingV1().PriorityClasses().Create(ctx, priorityClass, metav1.CreateOptions{})
	if err != nil {
		if errors.IsAlreadyExists(err) {
			return nil // Already exists, that's fine
		}
		return fmt.Errorf("failed to create priority class %s: %w", name, err)
	}

	return nil
}
