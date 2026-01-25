package scheduler

import (
	"context"
	"fmt"
	"time"

	"github.com/quantumhpc/quantum/pkg/slurm"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// KueueScheduler implements HPC scheduling using Kueue
// Users NEVER see Kueue - they only use Slurm commands
type KueueScheduler struct {
	client     client.Client
	kubeClient *kubernetes.Clientset
	namespace  string
}

// NewKueueScheduler creates a new Kueue-based scheduler
func NewKueueScheduler(c client.Client, kubeClient *kubernetes.Clientset, namespace string) *KueueScheduler {
	return &KueueScheduler{
		client:     c,
		kubeClient: kubeClient,
		namespace:  namespace,
	}
}

// SubmitJob submits a job with HPC scheduling semantics
func (k *KueueScheduler) SubmitJob(spec *slurm.JobSpec, policy *SchedulingPolicy) (*JobInfo, error) {
	// 1. Translate Slurm → Scheduling Policy (if not provided)
	if policy == nil {
		policy = k.translateSlurmToPolicy(spec)
	}

	// 2. Create Workload (Kueue's job abstraction)
	workload := k.createWorkload(spec, policy)

	// 3. Submit to Kueue
	ctx := context.Background()
	if err := k.client.Create(ctx, workload); err != nil {
		return nil, fmt.Errorf("failed to create workload: %w", err)
	}

	// 4. Return job info
	return k.workloadToJobInfo(workload), nil
}

// translateSlurmToPolicy extracts HPC scheduling semantics from Slurm directives
func (k *KueueScheduler) translateSlurmToPolicy(spec *slurm.JobSpec) *SchedulingPolicy {
	policy := &SchedulingPolicy{
		// Gang Scheduling: Always enabled for multi-node jobs
		GangScheduling: spec.Nodes > 1,
		MinAvailable:   spec.Nodes, // All nodes must be ready

		// Priority from partition + QOS
		Priority:     k.calculatePriority(spec.Partition, spec.QOS),
		PreemptionPolicy: k.getPreemptionPolicy(spec.QOS),
		AllowPreemption:  spec.QOS == "urgent" || spec.QOS == "high",
		CanBePreempted:   spec.QOS == "low" || spec.QOS == "normal",

		// Multi-tenancy
		Account:   spec.Account,
		Partition: spec.Partition,
		QOS:       k.normalizeQOS(spec.QOS),

		// Resource limits from Slurm
		TimeLimit: spec.TimeLimit,
		BeginTime: spec.BeginTime,

		// Retry policy
		MaxRetries:    3, // Default
		RestartPolicy: RestartOnFailure,

		// Backfill eligibility
		BackfillEligible: spec.TimeLimit < 4*time.Hour, // Short jobs can backfill

		// Exclusive nodes for large jobs
		ExclusiveNodes: spec.Exclusive || spec.Nodes > 8,
	}

	// Parse dependencies
	if spec.Dependency != "" {
		policy.DependsOn = k.parseDependencies(spec.Dependency)
	}

	return policy
}

// createWorkload creates a Kueue Workload from Slurm spec + policy
func (k *KueueScheduler) createWorkload(spec *slurm.JobSpec, policy *SchedulingPolicy) *kueuev1beta1.Workload {
	workload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      spec.Name,
			Namespace: k.namespace,
			Labels: map[string]string{
				"quantum.io/account":       policy.Account,
				"quantum.io/partition":     policy.Partition,
				"quantum.io/qos":           policy.QOS,
				"quantum.io/user":          getCurrentUser(),
				"quantum.io/workload-type": "hpc",
			},
			Annotations: map[string]string{
				"quantum.io/slurm-job-name": spec.JobName,
				"quantum.io/submit-time":    time.Now().Format(time.RFC3339),
				"quantum.io/time-limit":     policy.TimeLimit.String(),
			},
		},
		Spec: kueuev1beta1.WorkloadSpec{
			// Queue assignment (LocalQueue name)
			QueueName: kueuev1beta1.LocalQueueName(policy.Partition),

			// Priority (0-1000000000)
			Priority: &policy.Priority,

			// Pod sets (for gang scheduling)
			PodSets: k.createPodSets(spec, policy),
		},
	}

	// Add priority class for preemption
	if policy.AllowPreemption {
		workload.Spec.PriorityClassName = k.getPriorityClassName(policy.QOS)
	}

	return workload
}

// createPodSets creates PodSets for gang scheduling
func (k *KueueScheduler) createPodSets(spec *slurm.JobSpec, policy *SchedulingPolicy) []kueuev1beta1.PodSet {
	// Calculate total pods needed
	totalPods := spec.Nodes

	// For distributed training, we typically have 1 master + N workers
	// But for gang scheduling, we treat them as a single pod set
	podSet := kueuev1beta1.PodSet{
		Name:  "main",
		Count: int32(totalPods),
		Template: corev1.PodTemplateSpec{
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{
					{
						Name: "worker",
						Resources: corev1.ResourceRequirements{
							Requests: k.buildResourceRequests(spec),
							Limits:   k.buildResourceRequests(spec), // Same as requests
						},
					},
				},
				// Node selectors
				NodeSelector: k.buildNodeSelector(spec),
				// Tolerations for GPU nodes
				Tolerations: k.buildTolerations(),
				// Affinity for exclusive node access
				Affinity: k.buildAffinity(policy),
			},
		},
	}

	// Gang scheduling: Use minCount for partial admission
	// For all-or-nothing gang scheduling, minCount = count
	if policy.GangScheduling && policy.MinAvailable > 0 {
		minCount := int32(policy.MinAvailable)
		podSet.MinCount = &minCount
	}

	return []kueuev1beta1.PodSet{podSet}
}

// buildResourceRequests translates Slurm resources to Kubernetes
func (k *KueueScheduler) buildResourceRequests(spec *slurm.JobSpec) corev1.ResourceList {
	resources := corev1.ResourceList{
		corev1.ResourceCPU:    resource.MustParse(fmt.Sprintf("%d", spec.CPUsPerTask)),
		corev1.ResourceMemory: parseMemory(spec.Memory),
	}

	// Add GPUs
	if spec.GPUsPerNode > 0 {
		resources["nvidia.com/gpu"] = resource.MustParse(fmt.Sprintf("%d", spec.GPUsPerNode))
	}

	// Add EFA (if multi-node)
	if spec.Nodes > 1 {
		resources["vpc.amazonaws.com/efa"] = resource.MustParse("1")
	}

	return resources
}

// calculatePriority computes priority from partition + QOS
func (k *KueueScheduler) calculatePriority(partition, qos string) int32 {
	// Base priority from partition
	var basePriority int32 = 100
	switch partition {
	case "interactive":
		basePriority = 900
	case "gpu-queue":
		basePriority = 500
	case "cpu-general":
		basePriority = 100
	}

	// QOS multiplier
	qosBoost := int32(0)
	switch qos {
	case "urgent":
		qosBoost = 1000
	case "high":
		qosBoost = 300
	case "normal":
		qosBoost = 0
	case "low":
		qosBoost = -200
	}

	return basePriority + qosBoost
}

// getPreemptionPolicy determines if job can preempt others
func (k *KueueScheduler) getPreemptionPolicy(qos string) PreemptionPolicy {
	switch qos {
	case "urgent":
		return PreemptionAny
	case "high", "normal":
		return PreemptionLowerPriority
	default:
		return PreemptionNever
	}
}

// normalizeQOS normalizes QOS values
func (k *KueueScheduler) normalizeQOS(qos string) string {
	if qos == "" {
		return "normal"
	}
	return qos
}

// parseDependencies parses Slurm dependency strings
// Format: afterok:12345,afterany:67890
func (k *KueueScheduler) parseDependencies(depStr string) []JobDependency {
	// TODO: Full implementation
	// For now, return empty
	return []JobDependency{}
}

// getAdmissionChecks returns admission checks based on policy
func (k *KueueScheduler) getAdmissionChecks(policy *SchedulingPolicy) []string {
	checks := []string{}

	// Gang scheduling check
	if policy.GangScheduling {
		checks = append(checks, "gang-scheduling")
	}

	// Resource quota check
	if policy.ResourceQuota != nil {
		checks = append(checks, "resource-quota")
	}

	// Dependency check
	if len(policy.DependsOn) > 0 {
		checks = append(checks, "job-dependency")
	}

	return checks
}

// getPriorityClassName maps QOS to Kubernetes PriorityClass
func (k *KueueScheduler) getPriorityClassName(qos string) string {
	switch qos {
	case "urgent":
		return "quantum-urgent"
	case "high":
		return "quantum-high"
	case "normal":
		return "quantum-normal"
	case "low":
		return "quantum-low"
	default:
		return "quantum-normal"
	}
}

// buildNodeSelector creates node selector for instance type
func (k *KueueScheduler) buildNodeSelector(spec *slurm.JobSpec) map[string]string {
	selector := make(map[string]string)

	// GPU type
	if spec.GPUsPerNode > 0 {
		selector["quantum.io/gpu-type"] = "a100" // Default
	}

	// Instance type based on GPU count
	if spec.GPUsPerNode == 8 {
		selector["node.kubernetes.io/instance-type"] = "p4d.24xlarge"
	}

	// Constraints
	if spec.Constraint != "" {
		selector["quantum.io/constraint"] = spec.Constraint
	}

	return selector
}

// buildTolerations creates tolerations for GPU nodes
func (k *KueueScheduler) buildTolerations() []corev1.Toleration {
	return []corev1.Toleration{
		{
			Key:      "nvidia.com/gpu",
			Operator: corev1.TolerationOpExists,
			Effect:   corev1.TaintEffectNoSchedule,
		},
	}
}

// buildAffinity creates pod affinity rules
func (k *KueueScheduler) buildAffinity(policy *SchedulingPolicy) *corev1.Affinity {
	if !policy.ExclusiveNodes {
		return nil
	}

	// Request exclusive node access
	return &corev1.Affinity{
		PodAntiAffinity: &corev1.PodAntiAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{
				{
					LabelSelector: &metav1.LabelSelector{
						MatchExpressions: []metav1.LabelSelectorRequirement{
							{
								Key:      "quantum.io/workload-type",
								Operator: metav1.LabelSelectorOpExists,
							},
						},
					},
					TopologyKey: "kubernetes.io/hostname",
				},
			},
		},
	}
}

// workloadToJobInfo converts Kueue Workload to JobInfo
func (k *KueueScheduler) workloadToJobInfo(w *kueuev1beta1.Workload) *JobInfo {
	info := &JobInfo{
		JobID:     w.Name,
		JobName:   w.Annotations["quantum.io/slurm-job-name"],
		Account:   w.Labels["quantum.io/account"],
		Partition: w.Labels["quantum.io/partition"],
		QOS:       w.Labels["quantum.io/qos"],
		User:      w.Labels["quantum.io/user"],
		State:     k.workloadStateToJobState(w.Status.Conditions),
		Priority:  *w.Spec.Priority,
	}

	// Parse submit time
	if submitTime, err := time.Parse(time.RFC3339, w.Annotations["quantum.io/submit-time"]); err == nil {
		info.SubmitTime = submitTime
	}

	// Parse time limit
	if timeLimit, err := time.ParseDuration(w.Annotations["quantum.io/time-limit"]); err == nil {
		info.TimeLimit = timeLimit
	}

	return info
}

// workloadStateToJobState converts Kueue state to Slurm state
func (k *KueueScheduler) workloadStateToJobState(conditions []metav1.Condition) JobState {
	for _, cond := range conditions {
		switch cond.Type {
		case "Admitted":
			if cond.Status == metav1.ConditionTrue {
				return JobStateRunning
			}
		case "Finished":
			if cond.Status == metav1.ConditionTrue {
				if cond.Reason == "Success" {
					return JobStateCompleted
				}
				return JobStateFailed
			}
		}
	}
	return JobStatePending
}

// Helper functions

func getCurrentUser() string {
	// TODO: Get from context or token
	return "default-user"
}

func parseMemory(memStr string) resource.Quantity {
	if memStr == "" {
		return resource.MustParse("4Gi")
	}
	// TODO: Full parsing
	return resource.MustParse(memStr)
}

// AutoConfigureKueue creates Kueue resources from Slurm-like configuration
func AutoConfigureKueue(ctx context.Context, c client.Client) error {
	// 1. Create ResourceFlavors (instance types)
	if err := createResourceFlavors(ctx, c); err != nil {
		return err
	}

	// 2. Create ClusterQueue (global resource pool)
	if err := createClusterQueue(ctx, c); err != nil {
		return err
	}

	// 3. Create LocalQueues (partitions)
	if err := createLocalQueues(ctx, c); err != nil {
		return err
	}

	// 4. Create PriorityClasses (QOS)
	if err := createPriorityClasses(ctx, c); err != nil {
		return err
	}

	return nil
}

func createResourceFlavors(ctx context.Context, c client.Client) error {
	flavors := []kueuev1beta1.ResourceFlavor{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "cpu-general"},
			Spec: kueuev1beta1.ResourceFlavorSpec{
				NodeLabels: map[string]string{
					"quantum.io/node-type": "cpu",
				},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "gpu-a100"},
			Spec: kueuev1beta1.ResourceFlavorSpec{
				NodeLabels: map[string]string{
					"quantum.io/node-type": "gpu",
					"quantum.io/gpu-type":  "a100",
				},
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "gpu-h100"},
			Spec: kueuev1beta1.ResourceFlavorSpec{
				NodeLabels: map[string]string{
					"quantum.io/node-type": "gpu",
					"quantum.io/gpu-type":  "h100",
				},
			},
		},
	}

	for _, flavor := range flavors {
		if err := c.Create(ctx, &flavor); err != nil {
			return fmt.Errorf("failed to create flavor %s: %w", flavor.Name, err)
		}
	}

	return nil
}

func createClusterQueue(ctx context.Context, c client.Client) error {
	cq := &kueuev1beta1.ClusterQueue{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-queue"},
		Spec: kueuev1beta1.ClusterQueueSpec{
			NamespaceSelector: &metav1.LabelSelector{}, // All namespaces
			Preemption: &kueuev1beta1.ClusterQueuePreemption{
				ReclaimWithinCohort: kueuev1beta1.PreemptionPolicyAny,
				WithinClusterQueue:  kueuev1beta1.PreemptionPolicyLowerPriority,
			},
			ResourceGroups: []kueuev1beta1.ResourceGroup{
				{
					CoveredResources: []corev1.ResourceName{
						corev1.ResourceCPU,
						corev1.ResourceMemory,
						"nvidia.com/gpu",
					},
					Flavors: []kueuev1beta1.FlavorQuotas{
						{
							Name: "cpu-general",
							Resources: []kueuev1beta1.ResourceQuota{
								{Name: corev1.ResourceCPU, NominalQuota: resource.MustParse("1000")},
								{Name: corev1.ResourceMemory, NominalQuota: resource.MustParse("4000Gi")},
							},
						},
						{
							Name: "gpu-a100",
							Resources: []kueuev1beta1.ResourceQuota{
								{Name: corev1.ResourceCPU, NominalQuota: resource.MustParse("2000")},
								{Name: corev1.ResourceMemory, NominalQuota: resource.MustParse("8000Gi")},
								{Name: "nvidia.com/gpu", NominalQuota: resource.MustParse("160")}, // 20 nodes × 8 GPUs
							},
						},
						{
							Name: "gpu-h100",
							Resources: []kueuev1beta1.ResourceQuota{
								{Name: corev1.ResourceCPU, NominalQuota: resource.MustParse("2000")},
								{Name: corev1.ResourceMemory, NominalQuota: resource.MustParse("8000Gi")},
								{Name: "nvidia.com/gpu", NominalQuota: resource.MustParse("160")},
							},
						},
					},
				},
			},
		},
	}

	return c.Create(ctx, cq)
}

func createLocalQueues(ctx context.Context, c client.Client) error {
	queues := []kueuev1beta1.LocalQueue{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "cpu-general",
				Namespace: "default",
			},
			Spec: kueuev1beta1.LocalQueueSpec{
				ClusterQueue: "cluster-queue",
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "gpu-queue",
				Namespace: "default",
			},
			Spec: kueuev1beta1.LocalQueueSpec{
				ClusterQueue: "cluster-queue",
			},
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "interactive",
				Namespace: "default",
			},
			Spec: kueuev1beta1.LocalQueueSpec{
				ClusterQueue: "cluster-queue",
			},
		},
	}

	for _, queue := range queues {
		if err := c.Create(ctx, &queue); err != nil {
			return fmt.Errorf("failed to create queue %s: %w", queue.Name, err)
		}
	}

	return nil
}

func createPriorityClasses(ctx context.Context, c client.Client) error {
	// Priority classes for preemption
	// These are created at cluster setup time
	// TODO: Create via kubectl or Terraform
	return nil
}

// CancelJob cancels a running or pending job
func (k *KueueScheduler) CancelJob(jobID string) error {
	ctx := context.Background()
	return k.client.Delete(ctx, &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:      jobID,
			Namespace: k.namespace,
		},
	})
}

// HoldJob holds a job (not yet implemented)
func (k *KueueScheduler) HoldJob(jobID string) error {
	return fmt.Errorf("hold job not implemented")
}

// ReleaseJob releases a held job (not yet implemented)
func (k *KueueScheduler) ReleaseJob(jobID string) error {
	return fmt.Errorf("release job not implemented")
}

// RequeueJob requeues a failed job (not yet implemented)
func (k *KueueScheduler) RequeueJob(jobID string) error {
	return fmt.Errorf("requeue job not implemented")
}

// GetJob retrieves job information
func (k *KueueScheduler) GetJob(jobID string) (*JobInfo, error) {
	ctx := context.Background()
	workload := &kueuev1beta1.Workload{}
	err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload)
	if err != nil {
		return nil, fmt.Errorf("failed to get workload: %w", err)
	}
	return k.workloadToJobInfo(workload), nil
}

// ListJobs lists jobs matching filters
func (k *KueueScheduler) ListJobs(filters JobFilters) ([]*JobInfo, error) {
	ctx := context.Background()
	workloadList := &kueuev1beta1.WorkloadList{}
	err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace))
	if err != nil {
		return nil, fmt.Errorf("failed to list workloads: %w", err)
	}
	
	var jobs []*JobInfo
	for _, w := range workloadList.Items {
		jobInfo := k.workloadToJobInfo(&w)
		// Apply filters
		if filters.User != "" && jobInfo.User != filters.User {
			continue
		}
		if filters.Account != "" && jobInfo.Account != filters.Account {
			continue
		}
		if filters.Partition != "" && jobInfo.Partition != filters.Partition {
			continue
		}
		jobs = append(jobs, jobInfo)
	}
	return jobs, nil
}

// GetQueuePosition returns queue position (stub)
func (k *KueueScheduler) GetQueuePosition(jobID string) (int, error) {
	return 0, nil
}

// GetEstimatedStartTime estimates job start time (stub)
func (k *KueueScheduler) GetEstimatedStartTime(jobID string) (time.Time, error) {
	return time.Now(), nil
}

// CheckPolicy checks scheduling policy (stub)
func (k *KueueScheduler) CheckPolicy(spec *slurm.JobSpec, policy *SchedulingPolicy) (*SchedulingDecision, error) {
	return &SchedulingDecision{
		Allowed:            true,
		ResourcesAvailable: true,
	}, nil
}

// SimulateSchedule simulates scheduling (stub)
func (k *KueueScheduler) SimulateSchedule(jobs []*slurm.JobSpec) ([]*SchedulingDecision, error) {
	return []*SchedulingDecision{}, nil
}

// GetAvailableResources returns available resources (stub)
func (k *KueueScheduler) GetAvailableResources(partition string) (*ResourceQuota, error) {
	return &ResourceQuota{}, nil
}

// GetAccountUsage returns account usage (stub)
func (k *KueueScheduler) GetAccountUsage(account string) (*ResourceQuota, error) {
	return &ResourceQuota{}, nil
}

// GetPartitionInfo returns partition information (stub)
func (k *KueueScheduler) GetPartitionInfo(name string) (*Partition, error) {
	return &Partition{Name: name}, nil
}

// ListPartitions lists partitions (stub)
func (k *KueueScheduler) ListPartitions() ([]*Partition, error) {
	return DefaultPartitions(), nil
}

// GetFairShareUsage returns fair-share usage (stub)
func (k *KueueScheduler) GetFairShareUsage(account string) (float64, error) {
	return 0.5, nil
}

// UpdateFairShare updates fair-share (stub)
func (k *KueueScheduler) UpdateFairShare(account string, share int32) error {
	return nil
}

// CreateReservation creates a reservation (stub)
func (k *KueueScheduler) CreateReservation(res *Reservation) error {
	return fmt.Errorf("reservations not implemented")
}

// DeleteReservation deletes a reservation (stub)
func (k *KueueScheduler) DeleteReservation(name string) error {
	return fmt.Errorf("reservations not implemented")
}

// ListReservations lists reservations (stub)
func (k *KueueScheduler) ListReservations() ([]*Reservation, error) {
	return []*Reservation{}, nil
}

// UpdateJobPriority updates job priority (stub)
func (k *KueueScheduler) UpdateJobPriority(jobID string, priority int32) error {
	return nil
}

// GetPriorityFactors returns priority factors (stub)
func (k *KueueScheduler) GetPriorityFactors(jobID string) (map[string]float64, error) {
	return map[string]float64{}, nil
}

// PreemptJob preempts a job (stub)
func (k *KueueScheduler) PreemptJob(jobID string, reason string) error {
	return k.CancelJob(jobID)
}

// GetPreemptionCandidates returns preemption candidates (stub)
func (k *KueueScheduler) GetPreemptionCandidates(priority int32, resources *ResourceQuota) ([]*JobInfo, error) {
	return []*JobInfo{}, nil
}

// FindBackfillOpportunities finds backfill opportunities (stub)
func (k *KueueScheduler) FindBackfillOpportunities(duration time.Duration, resources *ResourceQuota) ([]*JobInfo, error) {
	return []*JobInfo{}, nil
}

// CreateAccount creates an account (stub)
func (k *KueueScheduler) CreateAccount(account *Account) error {
	return nil
}

// UpdateAccount updates an account (stub)
func (k *KueueScheduler) UpdateAccount(name string, account *Account) error {
	return nil
}

// GetAccount retrieves an account (stub)
func (k *KueueScheduler) GetAccount(name string) (*Account, error) {
	return &Account{Name: name}, nil
}

// ListAccounts lists accounts (stub)
func (k *KueueScheduler) ListAccounts() ([]*Account, error) {
	return []*Account{}, nil
}

// CreateQOS creates a QOS tier (stub)
func (k *KueueScheduler) CreateQOS(qos *QOSTier) error {
	return nil
}

// UpdateQOS updates a QOS tier (stub)
func (k *KueueScheduler) UpdateQOS(name string, qos *QOSTier) error {
	return nil
}

// GetQOS retrieves a QOS tier (stub)
func (k *KueueScheduler) GetQOS(name string) (*QOSTier, error) {
	for _, qos := range DefaultQOSTiers() {
		if qos.Name == name {
			return qos, nil
		}
	}
	return &QOSTier{Name: name}, nil
}

// ListQOS lists QOS tiers
func (k *KueueScheduler) ListQOS() ([]*QOSTier, error) {
	return DefaultQOSTiers(), nil
}
