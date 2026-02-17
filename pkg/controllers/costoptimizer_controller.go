package controllers

import (
	"context"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// CostOptimizer represents the CostOptimizer CRD
type CostOptimizer struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   CostOptimizerSpec   `json:"spec,omitempty"`
	Status CostOptimizerStatus `json:"status,omitempty"`
}

// CostOptimizerSpec defines the desired state of CostOptimizer
type CostOptimizerSpec struct {
	JobID                  string   `json:"jobID"`
	Enabled                bool     `json:"enabled"`
	Strategy               string   `json:"strategy"`
	MaxMigrations          int      `json:"maxMigrations"`
	CheckpointInterval     string   `json:"checkpointInterval"`
	SpotBiddingPercentage  int      `json:"spotBiddingPercentage"`
	CostThreshold          float64  `json:"costThreshold"`
	CloudPreference        []string `json:"cloudPreference"`
	NotifyOnMigration      bool     `json:"notifyOnMigration"`
}

// CostOptimizerStatus defines the observed state of CostOptimizer
type CostOptimizerStatus struct {
	Phase                   string             `json:"phase,omitempty"`
	CurrentCloud            string             `json:"currentCloud,omitempty"`
	CurrentInstanceType     string             `json:"currentInstanceType,omitempty"`
	CurrentCostPerHour      float64            `json:"currentCostPerHour,omitempty"`
	TotalSavings            float64            `json:"totalSavings,omitempty"`
	MigrationCount          int                `json:"migrationCount"`
	LastCheckpointTime      metav1.Time        `json:"lastCheckpointTime,omitempty"`
	LastMigrationTime       metav1.Time        `json:"lastMigrationTime,omitempty"`
	SpotInterruptionWarning bool               `json:"spotInterruptionWarning"`
	Message                 string             `json:"message,omitempty"`
	MigrationHistory        []MigrationRecord  `json:"migrationHistory,omitempty"`
}

// MigrationRecord represents a single migration event
type MigrationRecord struct {
	Timestamp        metav1.Time `json:"timestamp"`
	FromCloud        string      `json:"fromCloud"`
	ToCloud          string      `json:"toCloud"`
	FromInstanceType string      `json:"fromInstanceType"`
	ToInstanceType   string      `json:"toInstanceType"`
	FromCost         float64     `json:"fromCost"`
	ToCost           float64     `json:"toCost"`
	Savings          float64     `json:"savings"`
	Reason           string      `json:"reason"`
}

// CostOptimizerList contains a list of CostOptimizer
type CostOptimizerList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []CostOptimizer `json:"items"`
}

// DeepCopyObject implements runtime.Object
func (c *CostOptimizer) DeepCopyObject() runtime.Object {
	if c == nil {
		return nil
	}
	out := new(CostOptimizer)
	*out = *c
	return out
}

// DeepCopyObject implements runtime.Object for list
func (c *CostOptimizerList) DeepCopyObject() runtime.Object {
	if c == nil {
		return nil
	}
	out := new(CostOptimizerList)
	*out = *c
	return out
}

// CostOptimizerReconciler reconciles CostOptimizer objects
type CostOptimizerReconciler struct {
	client.Client
	Scheme        *runtime.Scheme
	CloudPricing  CloudPricingService
	Checkpointer  CheckpointService
}


// +kubebuilder:rbac:groups=quantum.io,resources=costoptimizers,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=quantum.io,resources=costoptimizers/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=quantum.io,resources=costoptimizers/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch

// Reconcile handles CostOptimizer reconciliation
func (r *CostOptimizerReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch the CostOptimizer instance
	costOpt := &CostOptimizer{}
	if err := r.Get(ctx, req.NamespacedName, costOpt); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	logger.Info("Reconciling CostOptimizer", "jobID", costOpt.Spec.JobID, "phase", costOpt.Status.Phase)

	// Check if cost optimization is enabled
	if !costOpt.Spec.Enabled {
		logger.Info("Cost optimization disabled", "jobID", costOpt.Spec.JobID)
		return ctrl.Result{RequeueAfter: 60 * time.Second}, nil
	}

	// Initialize status if empty
	if costOpt.Status.Phase == "" {
		costOpt.Status.Phase = "Initializing"
		costOpt.Status.Message = "Starting cost optimization"
		if err := r.Status().Update(ctx, costOpt); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Find target pod
	pod, err := r.findTargetPod(ctx, costOpt)
	if err != nil {
		logger.Error(err, "Failed to find target pod")
		costOpt.Status.Phase = "Failed"
		costOpt.Status.Message = fmt.Sprintf("Failed to find target pod: %v", err)
		r.Status().Update(ctx, costOpt)
		return ctrl.Result{RequeueAfter: 30 * time.Second}, err
	}

	// Update current instance info
	if err := r.updateCurrentInstanceInfo(ctx, costOpt, pod); err != nil {
		logger.Error(err, "Failed to update instance info")
	}

	// Check for spot interruption warning
	if r.isSpotInterruptionWarning(ctx, pod) {
		logger.Info("Spot interruption warning detected", "pod", pod.Name)
		costOpt.Status.SpotInterruptionWarning = true
		costOpt.Status.Message = "Spot interruption warning received, checkpointing..."
		r.Status().Update(ctx, costOpt)

		// Perform emergency checkpoint
		if err := r.performCheckpoint(ctx, costOpt, pod); err != nil {
			logger.Error(err, "Failed to checkpoint before spot interruption")
		}

		// Trigger immediate migration
		if err := r.migrateJob(ctx, costOpt, pod, "spot_interruption"); err != nil {
			logger.Error(err, "Failed to migrate job")
			costOpt.Status.Phase = "Failed"
			costOpt.Status.Message = fmt.Sprintf("Migration failed: %v", err)
			r.Status().Update(ctx, costOpt)
			return ctrl.Result{RequeueAfter: 30 * time.Second}, err
		}

		return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
	}

	// Check if periodic checkpoint is needed
	checkpointInterval, _ := time.ParseDuration(costOpt.Spec.CheckpointInterval)
	if checkpointInterval > 0 {
		timeSinceLastCheckpoint := time.Since(costOpt.Status.LastCheckpointTime.Time)
		if timeSinceLastCheckpoint >= checkpointInterval {
			logger.Info("Performing periodic checkpoint")
			if err := r.performCheckpoint(ctx, costOpt, pod); err != nil {
				logger.Error(err, "Failed to perform periodic checkpoint")
			} else {
				costOpt.Status.LastCheckpointTime = metav1.Now()
				r.Status().Update(ctx, costOpt)
			}
		}
	}

	// Evaluate cost optimization opportunities
	if costOpt.Status.MigrationCount < costOpt.Spec.MaxMigrations {
		if shouldMigrate, reason := r.shouldMigrateJob(ctx, costOpt, pod); shouldMigrate {
			logger.Info("Cost optimization opportunity found", "reason", reason)

			// Checkpoint before migration
			if err := r.performCheckpoint(ctx, costOpt, pod); err != nil {
				logger.Error(err, "Failed to checkpoint before migration")
			}

			// Perform migration
			if err := r.migrateJob(ctx, costOpt, pod, reason); err != nil {
				logger.Error(err, "Failed to migrate job")
			}

			return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
		}
	}

	// Update status to monitoring
	costOpt.Status.Phase = "Monitoring"
	costOpt.Status.Message = fmt.Sprintf("Monitoring for cost optimization (savings: $%.2f)", costOpt.Status.TotalSavings)
	if err := r.Status().Update(ctx, costOpt); err != nil {
		return ctrl.Result{}, err
	}

	// Requeue after 60 seconds for periodic checks
	return ctrl.Result{RequeueAfter: 60 * time.Second}, nil
}

// findTargetPod finds the pod associated with the job
func (r *CostOptimizerReconciler) findTargetPod(ctx context.Context, costOpt *CostOptimizer) (*corev1.Pod, error) {
	podList := &corev1.PodList{}
	listOpts := []client.ListOption{
		client.InNamespace(costOpt.Namespace),
		client.MatchingLabels{
			"quantum.io/job-id": costOpt.Spec.JobID,
		},
	}

	if err := r.List(ctx, podList, listOpts...); err != nil {
		return nil, err
	}

	if len(podList.Items) == 0 {
		return nil, fmt.Errorf("no pods found for job %s", costOpt.Spec.JobID)
	}

	// Return first running pod
	for _, pod := range podList.Items {
		if pod.Status.Phase == corev1.PodRunning {
			return &pod, nil
		}
	}

	// If no running pods, return first pod
	return &podList.Items[0], nil
}

// updateCurrentInstanceInfo updates the current instance and cost information
func (r *CostOptimizerReconciler) updateCurrentInstanceInfo(ctx context.Context, costOpt *CostOptimizer, pod *corev1.Pod) error {
	// Get instance type from node
	node := &corev1.Node{}
	if err := r.Get(ctx, types.NamespacedName{Name: pod.Spec.NodeName}, node); err != nil {
		return err
	}

	instanceType := node.Labels["node.kubernetes.io/instance-type"]
	cloud := r.detectCloud(node)

	// Get current cost from pricing service
	currentCost := r.CloudPricing.GetCost(cloud, instanceType)

	costOpt.Status.CurrentCloud = cloud
	costOpt.Status.CurrentInstanceType = instanceType
	costOpt.Status.CurrentCostPerHour = currentCost

	return nil
}

// detectCloud detects which cloud the node is on
func (r *CostOptimizerReconciler) detectCloud(node *corev1.Node) string {
	// Check node labels for cloud provider
	if provider, ok := node.Labels["cloud.google.com/gke-nodepool"]; ok && provider != "" {
		return "gcp"
	}
	if provider, ok := node.Labels["eks.amazonaws.com/nodegroup"]; ok && provider != "" {
		return "aws"
	}
	if provider, ok := node.Labels["kubernetes.azure.com/cluster"]; ok && provider != "" {
		return "azure"
	}

	// Fallback: check provider ID
	if node.Spec.ProviderID != "" {
		if len(node.Spec.ProviderID) > 0 {
			if node.Spec.ProviderID[0:3] == "aws" {
				return "aws"
			}
			if node.Spec.ProviderID[0:3] == "gce" {
				return "gcp"
			}
			if node.Spec.ProviderID[0:5] == "azure" {
				return "azure"
			}
		}
	}

	return "unknown"
}

// isSpotInterruptionWarning checks if spot interruption warning is present
func (r *CostOptimizerReconciler) isSpotInterruptionWarning(ctx context.Context, pod *corev1.Pod) bool {
	// Check AWS spot interruption (metadata endpoint check would be done via sidecar)
	if warning, ok := pod.Annotations["quantum.io/spot-interruption-warning"]; ok && warning == "true" {
		return true
	}

	// Check GCP preemption notice
	if warning, ok := pod.Annotations["quantum.io/preemption-notice"]; ok && warning == "true" {
		return true
	}

	return false
}

// shouldMigrateJob evaluates whether the job should be migrated for cost savings
func (r *CostOptimizerReconciler) shouldMigrateJob(ctx context.Context, costOpt *CostOptimizer, pod *corev1.Pod) (bool, string) {
	currentCost := costOpt.Status.CurrentCostPerHour
	currentCloud := costOpt.Status.CurrentCloud

	// Evaluate alternative clouds
	for _, cloud := range costOpt.Spec.CloudPreference {
		if cloud == currentCloud {
			continue
		}

		// Get equivalent instance cost on alternative cloud
		alternativeCost, alternativeInstance := r.CloudPricing.GetBestMatch(
			cloud,
			costOpt.Status.CurrentInstanceType,
			costOpt.Spec.SpotBiddingPercentage,
		)

		// Calculate potential savings
		potentialSavings := ((currentCost - alternativeCost) / currentCost) * 100

		if potentialSavings >= costOpt.Spec.CostThreshold {
			reason := fmt.Sprintf("Migrating to %s (%s) for %.1f%% cost savings ($%.2f/hr -> $%.2f/hr)",
				cloud, alternativeInstance, potentialSavings, currentCost, alternativeCost)
			return true, reason
		}
	}

	// Check if current instance can be switched to spot
	if costOpt.Spec.Strategy == "spot_with_fallback" || costOpt.Spec.Strategy == "aggressive" {
		spotCost := currentCost * float64(costOpt.Spec.SpotBiddingPercentage) / 100.0
		potentialSavings := ((currentCost - spotCost) / currentCost) * 100

		if potentialSavings >= costOpt.Spec.CostThreshold {
			reason := fmt.Sprintf("Switching to spot instance for %.1f%% cost savings ($%.2f/hr -> $%.2f/hr)",
				potentialSavings, currentCost, spotCost)
			return true, reason
		}
	}

	return false, ""
}

// performCheckpoint creates a checkpoint of the job state
func (r *CostOptimizerReconciler) performCheckpoint(ctx context.Context, costOpt *CostOptimizer, pod *corev1.Pod) error {
	logger := log.FromContext(ctx)

	costOpt.Status.Phase = "Checkpointing"
	costOpt.Status.Message = "Creating checkpoint..."
	r.Status().Update(ctx, costOpt)

	logger.Info("Creating checkpoint", "job", costOpt.Spec.JobID, "pod", pod.Name)

	// Call checkpoint service (would trigger checkpoint in the pod)
	checkpointPath, err := r.Checkpointer.CreateCheckpoint(ctx, pod)
	if err != nil {
		return fmt.Errorf("failed to create checkpoint: %w", err)
	}

	logger.Info("Checkpoint created successfully", "path", checkpointPath)

	costOpt.Status.LastCheckpointTime = metav1.Now()
	costOpt.Status.Message = fmt.Sprintf("Checkpoint created: %s", checkpointPath)

	return nil
}

// migrateJob migrates the job to a different cloud or instance type
func (r *CostOptimizerReconciler) migrateJob(ctx context.Context, costOpt *CostOptimizer, pod *corev1.Pod, reason string) error {
	logger := log.FromContext(ctx)

	costOpt.Status.Phase = "Migrating"
	costOpt.Status.Message = fmt.Sprintf("Migrating job: %s", reason)
	r.Status().Update(ctx, costOpt)

	logger.Info("Starting job migration", "job", costOpt.Spec.JobID, "reason", reason)

	// Find best target cloud and instance
	targetCloud, targetInstance, targetCost := r.findBestTarget(ctx, costOpt)

	// Record migration
	migration := MigrationRecord{
		Timestamp:        metav1.Now(),
		FromCloud:        costOpt.Status.CurrentCloud,
		ToCloud:          targetCloud,
		FromInstanceType: costOpt.Status.CurrentInstanceType,
		ToInstanceType:   targetInstance,
		FromCost:         costOpt.Status.CurrentCostPerHour,
		ToCost:           targetCost,
		Savings:          costOpt.Status.CurrentCostPerHour - targetCost,
		Reason:           reason,
	}

	// Update Workload to target new cloud
	// This would update the MultiKueue routing to send job to new cloud
	if err := r.updateWorkloadRouting(ctx, costOpt, targetCloud); err != nil {
		return fmt.Errorf("failed to update workload routing: %w", err)
	}

	// Delete current pod (job will be rescheduled on target cloud)
	if err := r.Delete(ctx, pod); err != nil {
		return fmt.Errorf("failed to delete pod: %w", err)
	}

	// Update status
	costOpt.Status.CurrentCloud = targetCloud
	costOpt.Status.CurrentInstanceType = targetInstance
	costOpt.Status.CurrentCostPerHour = targetCost
	costOpt.Status.MigrationCount++
	costOpt.Status.TotalSavings += migration.Savings
	costOpt.Status.LastMigrationTime = metav1.Now()
	costOpt.Status.SpotInterruptionWarning = false
	costOpt.Status.MigrationHistory = append(costOpt.Status.MigrationHistory, migration)
	costOpt.Status.Message = fmt.Sprintf("Migrated to %s (%s), saving $%.2f/hr", targetCloud, targetInstance, migration.Savings)

	logger.Info("Migration completed successfully",
		"fromCloud", migration.FromCloud,
		"toCloud", migration.ToCloud,
		"savings", migration.Savings)

	// Notify if enabled
	if costOpt.Spec.NotifyOnMigration {
		r.sendMigrationNotification(ctx, costOpt, migration)
	}

	return nil
}

// findBestTarget finds the best target cloud and instance for migration
func (r *CostOptimizerReconciler) findBestTarget(ctx context.Context, costOpt *CostOptimizer) (string, string, float64) {
	bestCloud := ""
	bestInstance := ""
	bestCost := 9999.0

	for _, cloud := range costOpt.Spec.CloudPreference {
		cost, instance := r.CloudPricing.GetBestMatch(
			cloud,
			costOpt.Status.CurrentInstanceType,
			costOpt.Spec.SpotBiddingPercentage,
		)

		if cost < bestCost {
			bestCost = cost
			bestInstance = instance
			bestCloud = cloud
		}
	}

	return bestCloud, bestInstance, bestCost
}

// updateWorkloadRouting updates the Kueue Workload to route to target cloud
func (r *CostOptimizerReconciler) updateWorkloadRouting(ctx context.Context, costOpt *CostOptimizer, targetCloud string) error {
	// This would fetch the Workload CRD and update its annotations
	// to force MultiKueue to route to the target cloud
	// Implementation depends on MultiKueue setup

	// Placeholder implementation
	return nil
}

// sendMigrationNotification sends a notification about the migration
func (r *CostOptimizerReconciler) sendMigrationNotification(ctx context.Context, costOpt *CostOptimizer, migration MigrationRecord) {
	// Send notification via Slack, email, etc.
	// Placeholder implementation
}

// SetupWithManager sets up the controller with the Manager
func (r *CostOptimizerReconciler) SetupWithManager(mgr ctrl.Manager) error {
	// Initialize services if not set
	if r.CloudPricing == nil {
		r.CloudPricing = NewCloudPricingService()
	}
	if r.Checkpointer == nil {
		r.Checkpointer = NewCheckpointService()
	}

	return ctrl.NewControllerManagedBy(mgr).
		For(&CostOptimizer{}).
		Complete(r)
}

// ===================================================================
// Supporting Services
// ===================================================================

// CloudPricingService provides cloud pricing information
type CloudPricingService interface {
	GetCost(cloud, instanceType string) float64
	GetBestMatch(cloud, currentInstance string, spotPercentage int) (float64, string)
}

// CheckpointService handles job checkpointing
type CheckpointService interface {
	CreateCheckpoint(ctx context.Context, pod *corev1.Pod) (string, error)
	RestoreCheckpoint(ctx context.Context, pod *corev1.Pod, checkpointPath string) error
}

// cloudPricingService implements CloudPricingService
type cloudPricingService struct {
	// Would load pricing data from AWS/GCP/Azure APIs
	priceCache map[string]float64
}

func NewCloudPricingService() CloudPricingService {
	return &cloudPricingService{
		priceCache: make(map[string]float64),
	}
}

func (s *cloudPricingService) GetCost(cloud, instanceType string) float64 {
	// Placeholder: would query actual cloud pricing APIs
	key := fmt.Sprintf("%s:%s", cloud, instanceType)
	if cost, ok := s.priceCache[key]; ok {
		return cost
	}

	// Default pricing (placeholder)
	return 10.0
}

func (s *cloudPricingService) GetBestMatch(cloud, currentInstance string, spotPercentage int) (float64, string) {
	// Placeholder: would find equivalent instance on target cloud
	cost := s.GetCost(cloud, currentInstance)
	spotCost := cost * float64(spotPercentage) / 100.0
	return spotCost, currentInstance
}

// checkpointService implements CheckpointService
type checkpointService struct{}

func NewCheckpointService() CheckpointService {
	return &checkpointService{}
}

func (s *checkpointService) CreateCheckpoint(ctx context.Context, pod *corev1.Pod) (string, error) {
	// Placeholder: would trigger checkpoint via kubectl exec
	// For PyTorch: save model state_dict
	// For TensorFlow: save checkpoint
	// For Ray: use Ray checkpointing API
	checkpointPath := fmt.Sprintf("quantum://checkpoints/%s/%s", pod.Namespace, pod.Name)
	return checkpointPath, nil
}

func (s *checkpointService) RestoreCheckpoint(ctx context.Context, pod *corev1.Pod, checkpointPath string) error {
	// Placeholder: would restore checkpoint on new pod
	return nil
}
