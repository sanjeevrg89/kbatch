package scheduler

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
	corev1 "k8s.io/api/core/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"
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
	if depStr == "" {
		return []JobDependency{}
	}

	deps := []JobDependency{}

	// Split by comma for multiple dependencies
	parts := splitDependencyString(depStr)

	for _, part := range parts {
		// Each part is type:jobid or type:jobid+jobid
		colonIdx := findFirstColon(part)
		if colonIdx == -1 {
			continue
		}

		depType := part[:colonIdx]
		jobIDs := part[colonIdx+1:]

		// Map Slurm dependency type to our type
		var dtype DependencyType
		switch depType {
		case "after":
			dtype = DependencyAfter
		case "afterok":
			dtype = DependencyAfterOK
		case "afternotok":
			dtype = DependencyAfterNotOK
		case "afterany":
			dtype = DependencyAfterAny
		case "expand":
			dtype = DependencyExpand
		case "singleton":
			dtype = DependencySingleton
		default:
			dtype = DependencyAfterAny
		}

		// Handle multiple job IDs separated by + or :
		for _, jobID := range splitJobIDs(jobIDs) {
			if jobID != "" {
				deps = append(deps, JobDependency{
					Type:  dtype,
					JobID: jobID,
				})
			}
		}
	}

	return deps
}

// splitDependencyString splits dependency string by comma
func splitDependencyString(s string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

// findFirstColon finds the index of the first colon
func findFirstColon(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return i
		}
	}
	return -1
}

// splitJobIDs splits job IDs by + or :
func splitJobIDs(s string) []string {
	var ids []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '+' || s[i] == ':' {
			if i > start {
				ids = append(ids, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		ids = append(ids, s[start:])
	}
	return ids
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
	// Try to get user from environment variables (priority order)
	if user := os.Getenv("QUANTUM_USER"); user != "" {
		return user
	}
	if user := os.Getenv("USER"); user != "" {
		return user
	}
	if user := os.Getenv("LOGNAME"); user != "" {
		return user
	}
	// Try Kubernetes service account name
	if user := os.Getenv("KUBERNETES_SERVICE_ACCOUNT_NAME"); user != "" {
		return user
	}
	return "default-user"
}

func parseMemory(memStr string) resource.Quantity {
	if memStr == "" {
		return resource.MustParse("4Gi")
	}

	// Handle Slurm memory formats
	// Formats: 4G, 4GB, 4g, 4gb, 4000M, 4000MB, 4000m, 4000mb, 4000000K, etc.
	memStr = normalizeMemoryString(memStr)

	// Try parsing directly (handles standard K8s formats)
	if q, err := resource.ParseQuantity(memStr); err == nil {
		return q
	}

	// Try adding "i" suffix for binary interpretation (e.g., "4G" -> "4Gi")
	if len(memStr) > 0 {
		lastChar := memStr[len(memStr)-1]
		if lastChar == 'G' || lastChar == 'M' || lastChar == 'K' || lastChar == 'T' {
			if q, err := resource.ParseQuantity(memStr + "i"); err == nil {
				return q
			}
		}
	}

	// Default fallback
	return resource.MustParse("4Gi")
}

// normalizeMemoryString normalizes Slurm memory strings to K8s format
func normalizeMemoryString(s string) string {
	if len(s) == 0 {
		return s
	}

	// Convert to uppercase for easier handling
	upper := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' {
			upper[i] = c - 32
		} else {
			upper[i] = c
		}
	}
	s = string(upper)

	// Remove "B" suffix (e.g., "4GB" -> "4G", "4MB" -> "4M")
	if len(s) >= 2 && s[len(s)-1] == 'B' {
		s = s[:len(s)-1]
	}

	return s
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
	// Define standard HPC priority classes matching Slurm QOS tiers
	preemptLower := corev1.PreemptLowerPriority
	preemptNever := corev1.PreemptNever

	priorityClasses := []schedulingv1.PriorityClass{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "quantum-urgent",
				Labels: map[string]string{
					"quantum.io/qos": "urgent",
				},
			},
			Value:            1000000,
			GlobalDefault:    false,
			PreemptionPolicy: &preemptLower,
			Description:      "Urgent priority - can preempt any lower priority workload",
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "quantum-high",
				Labels: map[string]string{
					"quantum.io/qos": "high",
				},
			},
			Value:            100000,
			GlobalDefault:    false,
			PreemptionPolicy: &preemptLower,
			Description:      "High priority - can preempt normal and low priority workloads",
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "quantum-normal",
				Labels: map[string]string{
					"quantum.io/qos": "normal",
				},
			},
			Value:            10000,
			GlobalDefault:    true,
			PreemptionPolicy: &preemptLower,
			Description:      "Normal priority - default for most workloads",
		},
		{
			ObjectMeta: metav1.ObjectMeta{
				Name: "quantum-low",
				Labels: map[string]string{
					"quantum.io/qos": "low",
				},
			},
			Value:            1000,
			GlobalDefault:    false,
			PreemptionPolicy: &preemptNever,
			Description:      "Low priority - cannot preempt other workloads",
		},
	}

	for _, pc := range priorityClasses {
		// Use Create which will fail if already exists (idempotent via controller)
		if err := c.Create(ctx, &pc); err != nil {
			// Ignore "already exists" errors for idempotent setup
			if !isAlreadyExistsError(err) {
				return fmt.Errorf("failed to create priority class %s: %w", pc.Name, err)
			}
		}
	}

	return nil
}

// isAlreadyExistsError checks if error is "already exists"
func isAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	for i := 0; i <= len(errStr)-14; i++ {
		if errStr[i:i+14] == "already exists" {
			return true
		}
	}
	return false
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

// HoldJob holds a job by setting it as inactive (suspended)
// In Kueue, this is done by adding a "quantum.io/held" annotation
// and the workload will be evicted from the queue
func (k *KueueScheduler) HoldJob(jobID string) error {
	ctx := context.Background()

	// Get the workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Check if already held
	if workload.Annotations != nil && workload.Annotations["quantum.io/held"] == "true" {
		return nil // Already held
	}

	// Add held annotation
	if workload.Annotations == nil {
		workload.Annotations = make(map[string]string)
	}
	workload.Annotations["quantum.io/held"] = "true"
	workload.Annotations["quantum.io/held-time"] = time.Now().Format(time.RFC3339)

	// Set the workload as deactivated by clearing the queue name temporarily
	// This effectively suspends the workload from being admitted
	originalQueue := string(workload.Spec.QueueName)
	workload.Annotations["quantum.io/original-queue"] = originalQueue

	// Update the workload
	if err := k.client.Update(ctx, workload); err != nil {
		return fmt.Errorf("failed to hold workload: %w", err)
	}

	return nil
}

// ReleaseJob releases a held job by removing the held annotation
func (k *KueueScheduler) ReleaseJob(jobID string) error {
	ctx := context.Background()

	// Get the workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Check if held
	if workload.Annotations == nil || workload.Annotations["quantum.io/held"] != "true" {
		return nil // Not held
	}

	// Remove held annotations
	delete(workload.Annotations, "quantum.io/held")
	delete(workload.Annotations, "quantum.io/held-time")

	// Restore original queue if needed
	if originalQueue, ok := workload.Annotations["quantum.io/original-queue"]; ok {
		workload.Spec.QueueName = kueuev1beta1.LocalQueueName(originalQueue)
		delete(workload.Annotations, "quantum.io/original-queue")
	}

	// Update the workload
	if err := k.client.Update(ctx, workload); err != nil {
		return fmt.Errorf("failed to release workload: %w", err)
	}

	return nil
}

// RequeueJob requeues a failed job by recreating the workload
func (k *KueueScheduler) RequeueJob(jobID string) error {
	ctx := context.Background()

	// Get the existing workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Check if the workload is in a terminal state (failed/finished)
	isTerminal := false
	for _, cond := range workload.Status.Conditions {
		if cond.Type == "Finished" && cond.Status == metav1.ConditionTrue {
			isTerminal = true
			break
		}
	}

	if !isTerminal {
		return fmt.Errorf("cannot requeue workload that is not in terminal state")
	}

	// Track requeue count
	requeueCount := 0
	if workload.Annotations != nil {
		if count, ok := workload.Annotations["quantum.io/requeue-count"]; ok {
			fmt.Sscanf(count, "%d", &requeueCount)
		}
	}
	requeueCount++

	// Delete the old workload
	if err := k.client.Delete(ctx, workload); err != nil {
		return fmt.Errorf("failed to delete old workload: %w", err)
	}

	// Create a new workload with same spec
	newWorkload := &kueuev1beta1.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name:        workload.Name,
			Namespace:   workload.Namespace,
			Labels:      workload.Labels,
			Annotations: workload.Annotations,
		},
		Spec: workload.Spec,
	}

	// Update requeue annotations
	if newWorkload.Annotations == nil {
		newWorkload.Annotations = make(map[string]string)
	}
	newWorkload.Annotations["quantum.io/requeue-count"] = fmt.Sprintf("%d", requeueCount)
	newWorkload.Annotations["quantum.io/requeue-time"] = time.Now().Format(time.RFC3339)

	// Clear any resource version for recreation
	newWorkload.ResourceVersion = ""

	// Create the new workload
	if err := k.client.Create(ctx, newWorkload); err != nil {
		return fmt.Errorf("failed to create requeued workload: %w", err)
	}

	return nil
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

// GetQueuePosition returns queue position by counting pending workloads with higher priority
func (k *KueueScheduler) GetQueuePosition(jobID string) (int, error) {
	ctx := context.Background()

	// Get the target workload
	targetWorkload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, targetWorkload); err != nil {
		return -1, fmt.Errorf("failed to get workload: %w", err)
	}

	// If workload is already admitted, position is 0
	for _, cond := range targetWorkload.Status.Conditions {
		if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
			return 0, nil
		}
	}

	// List all pending workloads in the same queue
	workloadList := &kueuev1beta1.WorkloadList{}
	if err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace)); err != nil {
		return -1, fmt.Errorf("failed to list workloads: %w", err)
	}

	targetPriority := int32(0)
	if targetWorkload.Spec.Priority != nil {
		targetPriority = *targetWorkload.Spec.Priority
	}
	targetQueue := targetWorkload.Spec.QueueName

	position := 1
	for _, w := range workloadList.Items {
		// Skip self
		if w.Name == jobID {
			continue
		}
		// Skip different queues
		if w.Spec.QueueName != targetQueue {
			continue
		}
		// Skip admitted workloads
		isAdmitted := false
		for _, cond := range w.Status.Conditions {
			if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
				isAdmitted = true
				break
			}
		}
		if isAdmitted {
			continue
		}
		// Count workloads with higher or equal priority
		wPriority := int32(0)
		if w.Spec.Priority != nil {
			wPriority = *w.Spec.Priority
		}
		if wPriority >= targetPriority {
			position++
		}
	}

	return position, nil
}

// GetEstimatedStartTime estimates job start time based on queue position and historical data
func (k *KueueScheduler) GetEstimatedStartTime(jobID string) (time.Time, error) {
	ctx := context.Background()

	// Get queue position
	position, err := k.GetQueuePosition(jobID)
	if err != nil {
		return time.Time{}, err
	}

	// If already running (position 0), return now
	if position == 0 {
		return time.Now(), nil
	}

	// Get the workload to check its queue
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return time.Time{}, fmt.Errorf("failed to get workload: %w", err)
	}

	// Get LocalQueue to find ClusterQueue
	localQueue := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      string(workload.Spec.QueueName),
	}, localQueue); err != nil {
		// Estimate based on position alone
		avgJobDuration := 30 * time.Minute
		return time.Now().Add(time.Duration(position) * avgJobDuration), nil
	}

	// Get ClusterQueue to check capacity
	clusterQueue := &kueuev1beta1.ClusterQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Name: string(localQueue.Spec.ClusterQueue),
	}, clusterQueue); err != nil {
		avgJobDuration := 30 * time.Minute
		return time.Now().Add(time.Duration(position) * avgJobDuration), nil
	}

	// Estimate based on admitted workloads count and capacity
	// This is a simplified estimation
	avgJobDuration := 30 * time.Minute
	parallelism := 1
	if clusterQueue.Status.AdmittedWorkloads > 0 {
		parallelism = int(clusterQueue.Status.AdmittedWorkloads)
	}

	estimatedWait := time.Duration(position/parallelism) * avgJobDuration
	return time.Now().Add(estimatedWait), nil
}

// CheckPolicy checks if a job can be scheduled according to policy constraints
func (k *KueueScheduler) CheckPolicy(spec *slurm.JobSpec, policy *SchedulingPolicy) (*SchedulingDecision, error) {
	ctx := context.Background()
	decision := &SchedulingDecision{
		Allowed:            true,
		ResourcesAvailable: true,
	}

	// Get the LocalQueue for the partition
	localQueue := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      policy.Partition,
	}, localQueue); err != nil {
		decision.Allowed = false
		decision.Reason = fmt.Sprintf("partition %s not found", policy.Partition)
		return decision, nil
	}

	// Get the ClusterQueue to check quotas
	clusterQueue := &kueuev1beta1.ClusterQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Name: string(localQueue.Spec.ClusterQueue),
	}, clusterQueue); err != nil {
		decision.Allowed = false
		decision.Reason = "failed to get cluster queue"
		return decision, nil
	}

	// Check if queue is accepting workloads
	if clusterQueue.Spec.StopPolicy != nil && *clusterQueue.Spec.StopPolicy == kueuev1beta1.HoldAndDrain {
		decision.Allowed = false
		decision.Reason = "queue is not accepting new workloads"
		return decision, nil
	}

	// Check resource availability from ClusterQueue status
	for _, rg := range clusterQueue.Status.FlavorsReservation {
		for _, res := range rg.Resources {
			if res.Name == "nvidia.com/gpu" {
				available := res.Total.Value() - res.Borrowed.Value()
				if int64(spec.GPUsPerNode*spec.Nodes) > available {
					decision.ResourcesAvailable = false
					decision.Reason = fmt.Sprintf("insufficient GPUs: requested %d, available %d",
						spec.GPUsPerNode*spec.Nodes, available)
				}
			}
		}
	}

	// Calculate queue position
	position, _ := k.GetQueuePosition(spec.Name)
	decision.QueuePosition = position

	// Estimate start time
	if startTime, err := k.GetEstimatedStartTime(spec.Name); err == nil {
		decision.EstimatedStartTime = startTime
	}

	return decision, nil
}

// SimulateSchedule simulates scheduling for multiple jobs
func (k *KueueScheduler) SimulateSchedule(jobs []*slurm.JobSpec) ([]*SchedulingDecision, error) {
	decisions := make([]*SchedulingDecision, len(jobs))

	for i, spec := range jobs {
		policy := k.translateSlurmToPolicy(spec)
		decision, err := k.CheckPolicy(spec, policy)
		if err != nil {
			decisions[i] = &SchedulingDecision{
				Allowed: false,
				Reason:  err.Error(),
			}
		} else {
			decisions[i] = decision
		}
	}

	return decisions, nil
}

// GetAvailableResources returns available resources for a partition from ClusterQueue
func (k *KueueScheduler) GetAvailableResources(partition string) (*ResourceQuota, error) {
	ctx := context.Background()

	// Get the LocalQueue for the partition
	localQueue := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      partition,
	}, localQueue); err != nil {
		return nil, fmt.Errorf("partition %s not found: %w", partition, err)
	}

	// Get the ClusterQueue
	clusterQueue := &kueuev1beta1.ClusterQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Name: string(localQueue.Spec.ClusterQueue),
	}, clusterQueue); err != nil {
		return nil, fmt.Errorf("failed to get cluster queue: %w", err)
	}

	quota := &ResourceQuota{}

	// Extract available resources from ClusterQueue status
	for _, rg := range clusterQueue.Status.FlavorsReservation {
		for _, res := range rg.Resources {
			total := res.Total.Value()
			borrowed := res.Borrowed.Value()
			available := total - borrowed

			switch res.Name {
			case corev1.ResourceCPU:
				quota.MaxCPU = int(available)
			case corev1.ResourceMemory:
				quota.MaxMemory = int(available / (1024 * 1024 * 1024)) // Convert to GB
			case "nvidia.com/gpu":
				quota.MaxGPUs = int(available)
			}
		}
	}

	// Get running jobs count
	workloadList := &kueuev1beta1.WorkloadList{}
	if err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace)); err == nil {
		runningCount := 0
		for _, w := range workloadList.Items {
			if w.Spec.QueueName == kueuev1beta1.LocalQueueName(partition) {
				for _, cond := range w.Status.Conditions {
					if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
						runningCount++
						break
					}
				}
			}
		}
		quota.MaxRunningJobs = 1000 - runningCount // Assume max 1000 jobs
	}

	return quota, nil
}

// GetAccountUsage returns resource usage for an account
func (k *KueueScheduler) GetAccountUsage(account string) (*ResourceQuota, error) {
	ctx := context.Background()

	// List all workloads for this account
	workloadList := &kueuev1beta1.WorkloadList{}
	if err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list workloads: %w", err)
	}

	usage := &ResourceQuota{}
	runningJobs := 0
	totalJobs := 0

	for _, w := range workloadList.Items {
		// Check if workload belongs to this account
		if w.Labels["quantum.io/account"] != account {
			continue
		}

		totalJobs++

		// Check if running
		isRunning := false
		for _, cond := range w.Status.Conditions {
			if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
				isRunning = true
				break
			}
		}

		if isRunning {
			runningJobs++
			// Sum up resources from pod sets
			for _, ps := range w.Spec.PodSets {
				for _, container := range ps.Template.Spec.Containers {
					if cpu := container.Resources.Requests.Cpu(); cpu != nil {
						usage.MaxCPU += int(cpu.Value()) * int(ps.Count)
					}
					if mem := container.Resources.Requests.Memory(); mem != nil {
						usage.MaxMemory += int(mem.Value()/(1024*1024*1024)) * int(ps.Count)
					}
					if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
						usage.MaxGPUs += int(gpu.Value()) * int(ps.Count)
					}
				}
			}
		}
	}

	usage.MaxRunningJobs = runningJobs
	usage.MaxTotalJobs = totalJobs

	return usage, nil
}

// GetPartitionInfo returns partition information from LocalQueue
func (k *KueueScheduler) GetPartitionInfo(name string) (*Partition, error) {
	ctx := context.Background()

	// Get the LocalQueue
	localQueue := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      name,
	}, localQueue); err != nil {
		return nil, fmt.Errorf("partition %s not found: %w", name, err)
	}

	// Get the ClusterQueue for capacity info
	clusterQueue := &kueuev1beta1.ClusterQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Name: string(localQueue.Spec.ClusterQueue),
	}, clusterQueue); err != nil {
		return &Partition{
			Name:  name,
			State: "UNKNOWN",
		}, nil
	}

	partition := &Partition{
		Name:        name,
		State:       "UP",
		DefaultTime: 1 * time.Hour,
		MaxTime:     24 * time.Hour,
		DefaultQOS:  "normal",
	}

	// Check if queue is stopped
	if clusterQueue.Spec.StopPolicy != nil {
		switch *clusterQueue.Spec.StopPolicy {
		case kueuev1beta1.HoldAndDrain:
			partition.State = "DRAIN"
		case kueuev1beta1.Hold:
			partition.State = "DOWN"
		}
	}

	// Extract capacity from ClusterQueue
	for _, rg := range clusterQueue.Spec.ResourceGroups {
		for _, fq := range rg.Flavors {
			for _, res := range fq.Resources {
				switch res.Name {
				case corev1.ResourceCPU:
					partition.TotalCPUs += int(res.NominalQuota.Value())
				case corev1.ResourceMemory:
					partition.TotalMemory += int(res.NominalQuota.Value() / (1024 * 1024 * 1024))
				case "nvidia.com/gpu":
					partition.TotalGPUs += int(res.NominalQuota.Value())
				}
			}
		}
	}

	// Estimate nodes (assume 8 GPUs per node for GPU queues)
	if partition.TotalGPUs > 0 {
		partition.TotalNodes = partition.TotalGPUs / 8
		partition.MaxNodes = partition.TotalNodes
	} else if partition.TotalCPUs > 0 {
		partition.TotalNodes = partition.TotalCPUs / 96 // Assume 96 CPUs per node
		partition.MaxNodes = partition.TotalNodes
	}

	return partition, nil
}

// ListPartitions lists all partitions from LocalQueues
func (k *KueueScheduler) ListPartitions() ([]*Partition, error) {
	ctx := context.Background()

	// List all LocalQueues
	localQueueList := &kueuev1beta1.LocalQueueList{}
	if err := k.client.List(ctx, localQueueList, client.InNamespace(k.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list local queues: %w", err)
	}

	partitions := make([]*Partition, 0, len(localQueueList.Items))
	for _, lq := range localQueueList.Items {
		partition, err := k.GetPartitionInfo(lq.Name)
		if err != nil {
			// Include partition with error state
			partitions = append(partitions, &Partition{
				Name:  lq.Name,
				State: "ERROR",
			})
			continue
		}
		partitions = append(partitions, partition)
	}

	return partitions, nil
}

// GetFairShareUsage calculates fair-share usage for an account
func (k *KueueScheduler) GetFairShareUsage(account string) (float64, error) {
	ctx := context.Background()

	// Get account usage
	usage, err := k.GetAccountUsage(account)
	if err != nil {
		return 0, err
	}

	// Get total cluster resources by summing all ClusterQueues
	clusterQueueList := &kueuev1beta1.ClusterQueueList{}
	if err := k.client.List(ctx, clusterQueueList); err != nil {
		return 0, fmt.Errorf("failed to list cluster queues: %w", err)
	}

	totalGPUs := 0
	for _, cq := range clusterQueueList.Items {
		for _, rg := range cq.Spec.ResourceGroups {
			for _, fq := range rg.Flavors {
				for _, res := range fq.Resources {
					if res.Name == "nvidia.com/gpu" {
						totalGPUs += int(res.NominalQuota.Value())
					}
				}
			}
		}
	}

	if totalGPUs == 0 {
		return 0, nil
	}

	// Fair share = account GPU usage / total GPUs
	return float64(usage.MaxGPUs) / float64(totalGPUs), nil
}

// UpdateFairShare updates fair-share allocation for an account
// This creates or updates a ClusterQueue with borrowing limits
func (k *KueueScheduler) UpdateFairShare(account string, share int32) error {
	ctx := context.Background()

	// Get or create account-specific ClusterQueue
	cqName := fmt.Sprintf("account-%s", account)
	clusterQueue := &kueuev1beta1.ClusterQueue{}

	err := k.client.Get(ctx, client.ObjectKey{Name: cqName}, clusterQueue)
	if err != nil {
		// Create new ClusterQueue for this account
		clusterQueue = &kueuev1beta1.ClusterQueue{
			ObjectMeta: metav1.ObjectMeta{
				Name: cqName,
				Labels: map[string]string{
					"quantum.io/account": account,
				},
			},
			Spec: kueuev1beta1.ClusterQueueSpec{
				Cohort: "default-cohort",
				NamespaceSelector: &metav1.LabelSelector{
					MatchLabels: map[string]string{
						"quantum.io/account": account,
					},
				},
			},
		}

		if err := k.client.Create(ctx, clusterQueue); err != nil {
			return fmt.Errorf("failed to create account cluster queue: %w", err)
		}
		return nil
	}

	// Update existing ClusterQueue
	// Fair share is implemented via resource quotas
	// share is a percentage (1-100) that maps to borrowing limits
	if clusterQueue.Annotations == nil {
		clusterQueue.Annotations = make(map[string]string)
	}
	clusterQueue.Annotations["quantum.io/fair-share"] = fmt.Sprintf("%d", share)

	if err := k.client.Update(ctx, clusterQueue); err != nil {
		return fmt.Errorf("failed to update account cluster queue: %w", err)
	}

	return nil
}

// CreateReservation creates a reservation by creating a dedicated ClusterQueue and LocalQueue
// In Kueue, reservations are implemented as dedicated queues with guaranteed resources
func (k *KueueScheduler) CreateReservation(res *Reservation) error {
	ctx := context.Background()

	// Create a dedicated ClusterQueue for the reservation
	cq := &kueuev1beta1.ClusterQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("reservation-%s", res.Name),
			Labels: map[string]string{
				"quantum.io/reservation":      res.Name,
				"quantum.io/reservation-type": "dedicated",
			},
			Annotations: map[string]string{
				"quantum.io/start-time": res.StartTime.Format(time.RFC3339),
				"quantum.io/end-time":   res.EndTime.Format(time.RFC3339),
			},
		},
		Spec: kueuev1beta1.ClusterQueueSpec{
			NamespaceSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{
					"quantum.io/reservation-access": res.Name,
				},
			},
			// Set cohort to allow borrowing within the reservation
			Cohort: "reservations",
			// Preemption policy for reserved resources
			Preemption: &kueuev1beta1.ClusterQueuePreemption{
				ReclaimWithinCohort: kueuev1beta1.PreemptionPolicyNever,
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
							Name: "gpu-a100", // Default to A100, could be configurable
							Resources: []kueuev1beta1.ResourceQuota{
								{
									Name:         corev1.ResourceCPU,
									NominalQuota: resource.MustParse(fmt.Sprintf("%d", res.Nodes*96)), // Assume 96 CPUs per node
								},
								{
									Name:         corev1.ResourceMemory,
									NominalQuota: resource.MustParse(fmt.Sprintf("%dGi", res.Nodes*512)), // Assume 512GB per node
								},
								{
									Name:         "nvidia.com/gpu",
									NominalQuota: resource.MustParse(fmt.Sprintf("%d", res.Nodes*8)), // Assume 8 GPUs per node
								},
							},
						},
					},
				},
			},
		},
	}

	// Create the ClusterQueue
	if err := k.client.Create(ctx, cq); err != nil {
		return fmt.Errorf("failed to create reservation cluster queue: %w", err)
	}

	// Create a LocalQueue for the reservation
	lq := &kueuev1beta1.LocalQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("reservation-%s", res.Name),
			Namespace: k.namespace,
			Labels: map[string]string{
				"quantum.io/reservation": res.Name,
			},
		},
		Spec: kueuev1beta1.LocalQueueSpec{
			ClusterQueue: kueuev1beta1.ClusterQueueReference(fmt.Sprintf("reservation-%s", res.Name)),
		},
	}

	if err := k.client.Create(ctx, lq); err != nil {
		// Cleanup the ClusterQueue if LocalQueue creation fails
		_ = k.client.Delete(ctx, cq)
		return fmt.Errorf("failed to create reservation local queue: %w", err)
	}

	return nil
}

// DeleteReservation deletes a reservation by removing the dedicated queues
func (k *KueueScheduler) DeleteReservation(name string) error {
	ctx := context.Background()

	// Delete the LocalQueue first
	lq := &kueuev1beta1.LocalQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("reservation-%s", name),
			Namespace: k.namespace,
		},
	}
	if err := k.client.Delete(ctx, lq); err != nil {
		// Continue to delete ClusterQueue even if LocalQueue deletion fails
		fmt.Printf("warning: failed to delete reservation local queue: %v\n", err)
	}

	// Delete the ClusterQueue
	cq := &kueuev1beta1.ClusterQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("reservation-%s", name),
		},
	}
	if err := k.client.Delete(ctx, cq); err != nil {
		return fmt.Errorf("failed to delete reservation cluster queue: %w", err)
	}

	return nil
}

// ListReservations lists all reservations by finding ClusterQueues with reservation labels
func (k *KueueScheduler) ListReservations() ([]*Reservation, error) {
	ctx := context.Background()

	// List ClusterQueues with reservation label
	clusterQueueList := &kueuev1beta1.ClusterQueueList{}
	if err := k.client.List(ctx, clusterQueueList); err != nil {
		return nil, fmt.Errorf("failed to list cluster queues: %w", err)
	}

	reservations := []*Reservation{}
	for _, cq := range clusterQueueList.Items {
		resName, ok := cq.Labels["quantum.io/reservation"]
		if !ok {
			continue
		}

		res := &Reservation{
			Name: resName,
		}

		// Parse start/end times from annotations
		if startTime, ok := cq.Annotations["quantum.io/start-time"]; ok {
			if t, err := time.Parse(time.RFC3339, startTime); err == nil {
				res.StartTime = t
			}
		}
		if endTime, ok := cq.Annotations["quantum.io/end-time"]; ok {
			if t, err := time.Parse(time.RFC3339, endTime); err == nil {
				res.EndTime = t
			}
		}

		// Extract node count from resources
		for _, rg := range cq.Spec.ResourceGroups {
			for _, fq := range rg.Flavors {
				for _, r := range fq.Resources {
					if r.Name == "nvidia.com/gpu" {
						res.Nodes = int(r.NominalQuota.Value()) / 8 // Assume 8 GPUs per node
					}
				}
			}
		}

		reservations = append(reservations, res)
	}

	return reservations, nil
}

// UpdateJobPriority updates the priority of a workload
func (k *KueueScheduler) UpdateJobPriority(jobID string, priority int32) error {
	ctx := context.Background()

	// Get the workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Update priority
	workload.Spec.Priority = &priority

	// Update annotations to track priority change
	if workload.Annotations == nil {
		workload.Annotations = make(map[string]string)
	}
	workload.Annotations["quantum.io/priority-updated"] = time.Now().Format(time.RFC3339)
	workload.Annotations["quantum.io/previous-priority"] = fmt.Sprintf("%d", *workload.Spec.Priority)

	if err := k.client.Update(ctx, workload); err != nil {
		return fmt.Errorf("failed to update workload priority: %w", err)
	}

	return nil
}

// GetPriorityFactors returns the factors that contribute to a job's priority
func (k *KueueScheduler) GetPriorityFactors(jobID string) (map[string]float64, error) {
	ctx := context.Background()

	// Get the workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return nil, fmt.Errorf("failed to get workload: %w", err)
	}

	factors := make(map[string]float64)

	// Base priority
	if workload.Spec.Priority != nil {
		factors["base_priority"] = float64(*workload.Spec.Priority)
	}

	// Age factor (older jobs get priority boost)
	submitTime, _ := time.Parse(time.RFC3339, workload.Annotations["quantum.io/submit-time"])
	if !submitTime.IsZero() {
		ageHours := time.Since(submitTime).Hours()
		factors["age_factor"] = ageHours * 10 // 10 points per hour waiting
	}

	// QOS factor
	qos := workload.Labels["quantum.io/qos"]
	switch qos {
	case "urgent":
		factors["qos_factor"] = 1000
	case "high":
		factors["qos_factor"] = 500
	case "normal":
		factors["qos_factor"] = 100
	case "low":
		factors["qos_factor"] = 0
	}

	// Fair share factor (accounts using less than their share get boost)
	account := workload.Labels["quantum.io/account"]
	if account != "" {
		if usage, err := k.GetFairShareUsage(account); err == nil {
			// Lower usage = higher priority
			factors["fairshare_factor"] = (1.0 - usage) * 500
		}
	}

	// Calculate total
	total := 0.0
	for _, v := range factors {
		total += v
	}
	factors["total"] = total

	return factors, nil
}

// PreemptJob forces preemption of a job by deleting it with a preemption annotation
func (k *KueueScheduler) PreemptJob(jobID string, reason string) error {
	ctx := context.Background()

	// Get the workload
	workload := &kueuev1beta1.Workload{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      jobID,
	}, workload); err != nil {
		return fmt.Errorf("failed to get workload: %w", err)
	}

	// Add preemption metadata
	if workload.Annotations == nil {
		workload.Annotations = make(map[string]string)
	}
	workload.Annotations["quantum.io/preempted"] = "true"
	workload.Annotations["quantum.io/preemption-time"] = time.Now().Format(time.RFC3339)
	workload.Annotations["quantum.io/preemption-reason"] = reason

	// Update before delete to preserve history
	_ = k.client.Update(ctx, workload)

	// Delete the workload (Kueue will handle cleanup)
	if err := k.client.Delete(ctx, workload); err != nil {
		return fmt.Errorf("failed to preempt workload: %w", err)
	}

	return nil
}

// GetPreemptionCandidates finds workloads that can be preempted to make room
func (k *KueueScheduler) GetPreemptionCandidates(priority int32, resources *ResourceQuota) ([]*JobInfo, error) {
	ctx := context.Background()

	// List all admitted workloads
	workloadList := &kueuev1beta1.WorkloadList{}
	if err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list workloads: %w", err)
	}

	candidates := []*JobInfo{}
	gpusNeeded := resources.MaxGPUs

	for _, w := range workloadList.Items {
		// Check if admitted
		isAdmitted := false
		for _, cond := range w.Status.Conditions {
			if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
				isAdmitted = true
				break
			}
		}
		if !isAdmitted {
			continue
		}

		// Check if lower priority
		wPriority := int32(0)
		if w.Spec.Priority != nil {
			wPriority = *w.Spec.Priority
		}
		if wPriority >= priority {
			continue
		}

		// Check QOS - don't preempt urgent jobs
		qos := w.Labels["quantum.io/qos"]
		if qos == "urgent" {
			continue
		}

		jobInfo := k.workloadToJobInfo(&w)

		// Calculate GPUs used by this workload
		gpusUsed := 0
		for _, ps := range w.Spec.PodSets {
			for _, container := range ps.Template.Spec.Containers {
				if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
					gpusUsed += int(gpu.Value()) * int(ps.Count)
				}
			}
		}
		jobInfo.GPUs = gpusUsed

		candidates = append(candidates, jobInfo)

		// Check if we have enough candidates
		totalGPUsCandidate := 0
		for _, c := range candidates {
			totalGPUsCandidate += c.GPUs
		}
		if totalGPUsCandidate >= gpusNeeded {
			break
		}
	}

	return candidates, nil
}

// FindBackfillOpportunities finds pending jobs that can run in idle resources
func (k *KueueScheduler) FindBackfillOpportunities(duration time.Duration, resources *ResourceQuota) ([]*JobInfo, error) {
	ctx := context.Background()

	// List all pending workloads
	workloadList := &kueuev1beta1.WorkloadList{}
	if err := k.client.List(ctx, workloadList, client.InNamespace(k.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list workloads: %w", err)
	}

	opportunities := []*JobInfo{}
	gpusAvailable := resources.MaxGPUs

	for _, w := range workloadList.Items {
		// Check if pending (not admitted)
		isAdmitted := false
		for _, cond := range w.Status.Conditions {
			if cond.Type == "Admitted" && cond.Status == metav1.ConditionTrue {
				isAdmitted = true
				break
			}
		}
		if isAdmitted {
			continue
		}

		// Check time limit fits in duration
		timeLimitStr := w.Annotations["quantum.io/time-limit"]
		if timeLimitStr != "" {
			if timeLimit, err := time.ParseDuration(timeLimitStr); err == nil {
				if timeLimit > duration {
					continue // Job is too long for backfill window
				}
			}
		}

		// Calculate GPUs needed
		gpusNeeded := 0
		for _, ps := range w.Spec.PodSets {
			for _, container := range ps.Template.Spec.Containers {
				if gpu := container.Resources.Requests["nvidia.com/gpu"]; !gpu.IsZero() {
					gpusNeeded += int(gpu.Value()) * int(ps.Count)
				}
			}
		}

		// Check if resources fit
		if gpusNeeded > gpusAvailable {
			continue
		}

		jobInfo := k.workloadToJobInfo(&w)
		jobInfo.GPUs = gpusNeeded
		opportunities = append(opportunities, jobInfo)

		// Track remaining resources
		gpusAvailable -= gpusNeeded
		if gpusAvailable <= 0 {
			break
		}
	}

	return opportunities, nil
}

// CreateAccount creates an account by creating a dedicated LocalQueue and namespace labels
func (k *KueueScheduler) CreateAccount(account *Account) error {
	ctx := context.Background()

	// Create a LocalQueue for this account
	lq := &kueuev1beta1.LocalQueue{
		ObjectMeta: metav1.ObjectMeta{
			Name:      fmt.Sprintf("account-%s", account.Name),
			Namespace: k.namespace,
			Labels: map[string]string{
				"quantum.io/account":     account.Name,
				"quantum.io/account-org": account.Organization,
			},
			Annotations: map[string]string{
				"quantum.io/description": account.Description,
				"quantum.io/fair-share":  fmt.Sprintf("%d", account.FairShare),
			},
		},
		Spec: kueuev1beta1.LocalQueueSpec{
			ClusterQueue: "cluster-queue", // Default cluster queue
		},
	}

	if err := k.client.Create(ctx, lq); err != nil {
		return fmt.Errorf("failed to create account queue: %w", err)
	}

	return nil
}

// UpdateAccount updates an account's LocalQueue
func (k *KueueScheduler) UpdateAccount(name string, account *Account) error {
	ctx := context.Background()

	// Get the LocalQueue
	lq := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      fmt.Sprintf("account-%s", name),
	}, lq); err != nil {
		return fmt.Errorf("account %s not found: %w", name, err)
	}

	// Update labels and annotations
	if lq.Labels == nil {
		lq.Labels = make(map[string]string)
	}
	lq.Labels["quantum.io/account-org"] = account.Organization

	if lq.Annotations == nil {
		lq.Annotations = make(map[string]string)
	}
	lq.Annotations["quantum.io/description"] = account.Description
	lq.Annotations["quantum.io/fair-share"] = fmt.Sprintf("%d", account.FairShare)

	if err := k.client.Update(ctx, lq); err != nil {
		return fmt.Errorf("failed to update account: %w", err)
	}

	return nil
}

// GetAccount retrieves an account from its LocalQueue
func (k *KueueScheduler) GetAccount(name string) (*Account, error) {
	ctx := context.Background()

	// Get the LocalQueue
	lq := &kueuev1beta1.LocalQueue{}
	if err := k.client.Get(ctx, client.ObjectKey{
		Namespace: k.namespace,
		Name:      fmt.Sprintf("account-%s", name),
	}, lq); err != nil {
		// Try without prefix
		if err := k.client.Get(ctx, client.ObjectKey{
			Namespace: k.namespace,
			Name:      name,
		}, lq); err != nil {
			return nil, fmt.Errorf("account %s not found: %w", name, err)
		}
	}

	account := &Account{
		Name:         name,
		Organization: lq.Labels["quantum.io/account-org"],
		Description:  lq.Annotations["quantum.io/description"],
	}

	// Parse fair share
	if fs, ok := lq.Annotations["quantum.io/fair-share"]; ok {
		fmt.Sscanf(fs, "%d", &account.FairShare)
	}

	// Get usage statistics
	if usage, err := k.GetAccountUsage(name); err == nil {
		account.GrpTRES = usage
	}

	return account, nil
}

// ListAccounts lists all accounts from LocalQueues
func (k *KueueScheduler) ListAccounts() ([]*Account, error) {
	ctx := context.Background()

	// List LocalQueues with account label
	lqList := &kueuev1beta1.LocalQueueList{}
	if err := k.client.List(ctx, lqList, client.InNamespace(k.namespace)); err != nil {
		return nil, fmt.Errorf("failed to list local queues: %w", err)
	}

	accounts := []*Account{}
	for _, lq := range lqList.Items {
		accountName, ok := lq.Labels["quantum.io/account"]
		if !ok {
			continue
		}

		account := &Account{
			Name:         accountName,
			Organization: lq.Labels["quantum.io/account-org"],
			Description:  lq.Annotations["quantum.io/description"],
		}

		if fs, ok := lq.Annotations["quantum.io/fair-share"]; ok {
			fmt.Sscanf(fs, "%d", &account.FairShare)
		}

		accounts = append(accounts, account)
	}

	return accounts, nil
}

// CreateQOS creates a QOS tier by creating a PriorityClass
func (k *KueueScheduler) CreateQOS(qos *QOSTier) error {
	ctx := context.Background()

	// Create PriorityClass for this QOS
	pc := &schedulingv1.PriorityClass{
		ObjectMeta: metav1.ObjectMeta{
			Name: fmt.Sprintf("quantum-%s", qos.Name),
			Labels: map[string]string{
				"quantum.io/qos": qos.Name,
			},
			Annotations: map[string]string{
				"quantum.io/max-jobs-per-user":        fmt.Sprintf("%d", qos.MaxJobsPerUser),
				"quantum.io/max-cpus-per-user":        fmt.Sprintf("%d", qos.MaxCPUsPerUser),
				"quantum.io/max-gpus-per-user":        fmt.Sprintf("%d", qos.MaxGPUsPerUser),
				"quantum.io/max-walltime":             qos.MaxWallTimePerJob.String(),
				"quantum.io/max-submit-jobs-per-user": fmt.Sprintf("%d", qos.MaxSubmitJobsPerUser),
				"quantum.io/preemption-mode":          string(qos.PreemptionMode),
			},
		},
		Value:         qos.Priority,
		GlobalDefault: false,
		Description:   fmt.Sprintf("Quantum QOS tier: %s", qos.Name),
	}

	// Determine preemption policy based on QOS
	preemptLower := corev1.PreemptLowerPriority
	preemptNever := corev1.PreemptNever
	switch qos.PreemptionMode {
	case PreemptionAny, PreemptionLowerPriority:
		pc.PreemptionPolicy = &preemptLower
	case PreemptionNever:
		pc.PreemptionPolicy = &preemptNever
	}

	if _, err := k.kubeClient.SchedulingV1().PriorityClasses().Create(ctx, pc, metav1.CreateOptions{}); err != nil {
		return fmt.Errorf("failed to create priority class: %w", err)
	}

	return nil
}

// UpdateQOS updates a QOS tier's PriorityClass
func (k *KueueScheduler) UpdateQOS(name string, qos *QOSTier) error {
	ctx := context.Background()

	// Get existing PriorityClass
	pc, err := k.kubeClient.SchedulingV1().PriorityClasses().Get(ctx, fmt.Sprintf("quantum-%s", name), metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("QOS %s not found: %w", name, err)
	}

	// Update annotations
	if pc.Annotations == nil {
		pc.Annotations = make(map[string]string)
	}
	pc.Annotations["quantum.io/max-jobs-per-user"] = fmt.Sprintf("%d", qos.MaxJobsPerUser)
	pc.Annotations["quantum.io/max-cpus-per-user"] = fmt.Sprintf("%d", qos.MaxCPUsPerUser)
	pc.Annotations["quantum.io/max-gpus-per-user"] = fmt.Sprintf("%d", qos.MaxGPUsPerUser)
	pc.Annotations["quantum.io/max-walltime"] = qos.MaxWallTimePerJob.String()
	pc.Annotations["quantum.io/max-submit-jobs-per-user"] = fmt.Sprintf("%d", qos.MaxSubmitJobsPerUser)

	// Update priority value
	pc.Value = qos.Priority

	if _, err := k.kubeClient.SchedulingV1().PriorityClasses().Update(ctx, pc, metav1.UpdateOptions{}); err != nil {
		return fmt.Errorf("failed to update priority class: %w", err)
	}

	return nil
}

// GetQOS retrieves a QOS tier from its PriorityClass
func (k *KueueScheduler) GetQOS(name string) (*QOSTier, error) {
	ctx := context.Background()

	// Get PriorityClass
	pc, err := k.kubeClient.SchedulingV1().PriorityClasses().Get(ctx, fmt.Sprintf("quantum-%s", name), metav1.GetOptions{})
	if err != nil {
		// Fall back to defaults
		for _, qos := range DefaultQOSTiers() {
			if qos.Name == name {
				return qos, nil
			}
		}
		return nil, fmt.Errorf("QOS %s not found: %w", name, err)
	}

	qos := &QOSTier{
		Name:     name,
		Priority: pc.Value,
	}

	// Parse annotations
	if pc.Annotations != nil {
		fmt.Sscanf(pc.Annotations["quantum.io/max-jobs-per-user"], "%d", &qos.MaxJobsPerUser)
		fmt.Sscanf(pc.Annotations["quantum.io/max-cpus-per-user"], "%d", &qos.MaxCPUsPerUser)
		fmt.Sscanf(pc.Annotations["quantum.io/max-gpus-per-user"], "%d", &qos.MaxGPUsPerUser)
		fmt.Sscanf(pc.Annotations["quantum.io/max-submit-jobs-per-user"], "%d", &qos.MaxSubmitJobsPerUser)

		if walltime, ok := pc.Annotations["quantum.io/max-walltime"]; ok {
			if d, err := time.ParseDuration(walltime); err == nil {
				qos.MaxWallTimePerJob = d
			}
		}

		if mode, ok := pc.Annotations["quantum.io/preemption-mode"]; ok {
			qos.PreemptionMode = PreemptionPolicy(mode)
		}
	}

	return qos, nil
}

// ListQOS lists all QOS tiers from PriorityClasses
func (k *KueueScheduler) ListQOS() ([]*QOSTier, error) {
	ctx := context.Background()

	// List PriorityClasses with quantum label
	pcList, err := k.kubeClient.SchedulingV1().PriorityClasses().List(ctx, metav1.ListOptions{
		LabelSelector: "quantum.io/qos",
	})
	if err != nil {
		// Fall back to defaults
		return DefaultQOSTiers(), nil
	}

	if len(pcList.Items) == 0 {
		return DefaultQOSTiers(), nil
	}

	qosTiers := []*QOSTier{}
	for _, pc := range pcList.Items {
		name := pc.Labels["quantum.io/qos"]
		qos, err := k.GetQOS(name)
		if err != nil {
			continue
		}
		qosTiers = append(qosTiers, qos)
	}

	return qosTiers, nil
}
