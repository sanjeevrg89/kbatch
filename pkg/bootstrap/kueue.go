package bootstrap

import (
	"context"
	"fmt"

	"github.com/lifeiscrazy/quantumhpc/pkg/k8s"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
)

// KueueBootstrap handles automatic Kueue configuration
type KueueBootstrap struct {
	client    *k8s.Client
	namespace string
}

// NewKueueBootstrap creates a new Kueue bootstrap instance
func NewKueueBootstrap(client *k8s.Client, namespace string) *KueueBootstrap {
	return &KueueBootstrap{
		client:    client,
		namespace: namespace,
	}
}

// Bootstrap initializes Kueue with default configuration
// Creates: ResourceFlavors, ClusterQueue, LocalQueues
func (kb *KueueBootstrap) Bootstrap(ctx context.Context) error {
	// 1. Create ResourceFlavors (instance types)
	if err := kb.createResourceFlavors(ctx); err != nil {
		return fmt.Errorf("failed to create resource flavors: %w", err)
	}

	// 2. Create ClusterQueue (global resource pool)
	if err := kb.createClusterQueue(ctx); err != nil {
		return fmt.Errorf("failed to create cluster queue: %w", err)
	}

	// 3. Create LocalQueues (user-facing queues)
	if err := kb.createLocalQueues(ctx); err != nil {
		return fmt.Errorf("failed to create local queues: %w", err)
	}

	return nil
}

// createResourceFlavors creates ResourceFlavors for different instance types
func (kb *KueueBootstrap) createResourceFlavors(ctx context.Context) error {
	flavors := []struct {
		name         string
		nodeSelector map[string]string
		tolerations  []corev1.Toleration
	}{
		{
			name: "cpu-general",
			nodeSelector: map[string]string{
				"node.kubernetes.io/instance-type": "m5.2xlarge",
			},
		},
		{
			name: "gpu-a100",
			nodeSelector: map[string]string{
				"node.kubernetes.io/instance-type": "p4d.24xlarge",
				"nvidia.com/gpu.product":            "NVIDIA-A100-SXM4-40GB",
			},
			tolerations: []corev1.Toleration{
				{
					Key:      "nvidia.com/gpu",
					Operator: corev1.TolerationOpExists,
					Effect:   corev1.TaintEffectNoSchedule,
				},
			},
		},
		{
			name: "gpu-h100",
			nodeSelector: map[string]string{
				"node.kubernetes.io/instance-type": "p5.48xlarge",
				"nvidia.com/gpu.product":            "NVIDIA-H100-80GB-HBM3",
			},
			tolerations: []corev1.Toleration{
				{
					Key:      "nvidia.com/gpu",
					Operator: corev1.TolerationOpExists,
					Effect:   corev1.TaintEffectNoSchedule,
				},
			},
		},
	}

	for _, flavor := range flavors {
		rf := &kueuev1beta1.ResourceFlavor{
			ObjectMeta: metav1.ObjectMeta{
				Name: flavor.name,
				Labels: map[string]string{
					"quantum.io/managed": "true",
				},
			},
			Spec: kueuev1beta1.ResourceFlavorSpec{
				NodeLabels: flavor.nodeSelector,
			},
		}

		if len(flavor.tolerations) > 0 {
			rf.Spec.Tolerations = flavor.tolerations
		}

		// Try to create, ignore if already exists
		if err := kb.client.CreateResourceFlavor(ctx, rf); err != nil {
			// Ignore AlreadyExists errors
			if !isAlreadyExistsError(err) {
				return fmt.Errorf("failed to create resource flavor %s: %w", flavor.name, err)
			}
		}
	}

	return nil
}

// createClusterQueue creates the main ClusterQueue
func (kb *KueueBootstrap) createClusterQueue(ctx context.Context) error {
	cq := &kueuev1beta1.ClusterQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name: "quantum-cluster-queue",
			Labels: map[string]string{
				"quantum.io/managed": "true",
			},
		},
		Spec: kueuev1beta1.ClusterQueueSpec{
			// Namespaces that can use this ClusterQueue
			NamespaceSelector: &metav1.LabelSelector{},

			// Resource groups (CPU, GPU)
			ResourceGroups: []kueuev1beta1.ResourceGroup{
				{
					CoveredResources: []corev1.ResourceName{
						corev1.ResourceCPU,
						corev1.ResourceMemory,
					},
					Flavors: []kueuev1beta1.FlavorQuotas{
						{
							Name: "cpu-general",
							Resources: []kueuev1beta1.ResourceQuota{
								{
									Name:           corev1.ResourceCPU,
									NominalQuota:   resource.MustParse("1000"),
									BorrowingLimit: ptrResourceQuantity(resource.MustParse("500")),
								},
								{
									Name:           corev1.ResourceMemory,
									NominalQuota:   resource.MustParse("4000Gi"),
									BorrowingLimit: ptrResourceQuantity(resource.MustParse("2000Gi")),
								},
							},
						},
					},
				},
				{
					CoveredResources: []corev1.ResourceName{
						"nvidia.com/gpu",
						corev1.ResourceCPU,
						corev1.ResourceMemory,
					},
					Flavors: []kueuev1beta1.FlavorQuotas{
						{
							Name: "gpu-a100",
							Resources: []kueuev1beta1.ResourceQuota{
								{
									Name:           "nvidia.com/gpu",
									NominalQuota:   resource.MustParse("64"), // 8 nodes × 8 GPUs
									BorrowingLimit: ptrResourceQuantity(resource.MustParse("32")),
								},
								{
									Name:         corev1.ResourceCPU,
									NominalQuota: resource.MustParse("768"), // 8 nodes × 96 vCPUs
								},
								{
									Name:         corev1.ResourceMemory,
									NominalQuota: resource.MustParse("10Ti"), // 8 nodes × 1.2TB
								},
							},
						},
						{
							Name: "gpu-h100",
							Resources: []kueuev1beta1.ResourceQuota{
								{
									Name:           "nvidia.com/gpu",
									NominalQuota:   resource.MustParse("64"), // 8 nodes × 8 GPUs
									BorrowingLimit: ptrResourceQuantity(resource.MustParse("32")),
								},
								{
									Name:         corev1.ResourceCPU,
									NominalQuota: resource.MustParse("768"),
								},
								{
									Name:         corev1.ResourceMemory,
									NominalQuota: resource.MustParse("10Ti"),
								},
							},
						},
					},
				},
			},

			// Preemption settings
			Preemption: &kueuev1beta1.ClusterQueuePreemption{
				ReclaimWithinCohort: kueuev1beta1.PreemptionPolicyAny,
				WithinClusterQueue:  kueuev1beta1.PreemptionPolicyLowerPriority,
			},
		},
	}

	// Try to create, ignore if already exists
	if err := kb.client.CreateClusterQueue(ctx, cq); err != nil {
		if !isAlreadyExistsError(err) {
			return fmt.Errorf("failed to create cluster queue: %w", err)
		}
	}

	return nil
}

// createLocalQueues creates user-facing LocalQueues
func (kb *KueueBootstrap) createLocalQueues(ctx context.Context) error {
	queues := []struct {
		name     string
		priority int32
	}{
		{name: "default-queue", priority: 100},
		{name: "cpu-general", priority: 100},
		{name: "gpu-queue", priority: 500},
		{name: "high-priority", priority: 800},
		{name: "urgent", priority: 1000},
	}

	for _, q := range queues {
		lq := &kueuev1beta1.LocalQueue{
			ObjectMeta: metav1.ObjectMeta{
				Name:      q.name,
				Namespace: kb.namespace,
				Labels: map[string]string{
					"quantum.io/managed": "true",
				},
			},
			Spec: kueuev1beta1.LocalQueueSpec{
				ClusterQueue: "quantum-cluster-queue",
			},
		}

		// Try to create, ignore if already exists
		if err := kb.client.CreateLocalQueue(ctx, lq); err != nil {
			if !isAlreadyExistsError(err) {
				return fmt.Errorf("failed to create local queue %s: %w", q.name, err)
			}
		}
	}

	return nil
}

// isAlreadyExistsError checks if error is AlreadyExists
func isAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	// Simple string check - could use apierrors.IsAlreadyExists() for better accuracy
	return fmt.Sprintf("%v", err) != "" &&
		(fmt.Sprintf("%v", err) == "AlreadyExists" ||
		 fmt.Sprintf("%v", err) == "already exists")
}

// ptrResourceQuantity returns a pointer to resource.Quantity
func ptrResourceQuantity(q resource.Quantity) *resource.Quantity {
	return &q
}

// BootstrapIfNeeded checks if Kueue is configured and bootstraps if needed
func BootstrapIfNeeded(ctx context.Context, client *k8s.Client, namespace string) error {
	// Check if ClusterQueue exists
	_, err := client.GetClusterQueue(ctx, "quantum-cluster-queue")
	if err == nil {
		// Already configured
		return nil
	}

	// Need to bootstrap
	bootstrap := NewKueueBootstrap(client, namespace)
	if err := bootstrap.Bootstrap(ctx); err != nil {
		return fmt.Errorf("failed to bootstrap Kueue: %w", err)
	}

	return nil
}
