package meta

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"
)

// SchedulerSelector selects the best scheduler for a workload.
type SchedulerSelector struct {
	// policy is the selection policy
	policy SelectionPolicy
	// roundRobinIndex for round-robin selection
	roundRobinIndex int
	// lastSelection timestamp per scheduler
	lastSelection map[SchedulerName]time.Time
}

// NewSchedulerSelector creates a new scheduler selector.
func NewSchedulerSelector(policy SelectionPolicy) *SchedulerSelector {
	return &SchedulerSelector{
		policy:        policy,
		roundRobinIndex: 0,
		lastSelection: make(map[SchedulerName]time.Time),
	}
}

// Select selects the best scheduler for a workload.
func (s *SchedulerSelector) Select(
	ctx context.Context,
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) (*SchedulerSelectionResult, error) {
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no schedulers available")
	}

	switch s.policy.Mode {
	case SelectionModeScore:
		return s.selectByScore(ctx, workload, candidates, instances)
	case SelectionModePriority:
		return s.selectByPriority(ctx, workload, candidates, instances)
	case SelectionModeRoundRobin:
		return s.selectByRoundRobin(ctx, workload, candidates, instances)
	case SelectionModeLeastLoaded:
		return s.selectByLeastLoaded(ctx, workload, candidates, instances)
	default:
		return s.selectByScore(ctx, workload, candidates, instances)
	}
}

// selectByScore selects scheduler based on composite score.
func (s *SchedulerSelector) selectByScore(
	ctx context.Context,
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) (*SchedulerSelectionResult, error) {
	scores := make([]SchedulerScore, 0, len(candidates))
	var totalScore float64

	for _, name := range candidates {
		instance := instances[name]
		if instance == nil {
			continue
		}

		score := s.calculateScore(workload, instance)
		scores = append(scores, score)
		totalScore += score.Score
	}

	// Sort by score descending
	sort.Slice(scores, func(i, j int) bool {
		return scores[i].Score > scores[j].Score
	})

	if len(scores) == 0 {
		return nil, fmt.Errorf("no eligible schedulers")
	}

	selected := scores[0]
	result := &SchedulerSelectionResult{
		Selected:    selected.Name,
		Score:       selected.Score,
		Reason:      s.formatReason(selected),
		Alternatives: scores[1:],
	}

	// Add warnings if score is low
	if selected.Score < s.policy.Thresholds.MinHealthScore {
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("Selected scheduler has low score: %.1f", selected.Score))
	}

	return result, nil
}

// calculateScore calculates a composite score for a scheduler.
func (s *SchedulerSelector) calculateScore(
	workload *Workload,
	instance *schedulerInstance,
) SchedulerScore {
	var score float64
	var reasons []string

	// 1. Workload type compatibility (highest weight)
	typeScore := s.calculateTypeCompatibility(workload, instance)
	score += typeScore * (s.policy.Weights.WorkloadTypeMatch / 100.0)
	if typeScore > 0 {
		reasons = append(reasons, fmt.Sprintf("Type compatibility: %.0f%%", typeScore))
	}

	// 2. Resource availability
	resourceScore := s.calculateResourceAvailability(workload, instance)
	score += resourceScore * (s.policy.Weights.ResourceAvailability / 100.0)
	reasons = append(reasons, fmt.Sprintf("Resource availability: %.0f%%", resourceScore))

	// 3. Scheduler health
	healthScore := s.calculateSchedulerHealth(instance)
	score += healthScore * (s.policy.Weights.SchedulerHealth / 100.0)
	if healthScore < 100 {
		reasons = append(reasons, fmt.Sprintf("Health: %.0f%%", healthScore))
	}

	// 4. User preference (if specified)
	preferenceScore := s.calculateUserPreference(workload, instance)
	score += preferenceScore * (s.policy.Weights.UserPreference / 100.0)
	if preferenceScore > 0 {
		reasons = append(reasons, "User preferred")
	}

	// Normalize score to 0-100
	score = math.Max(0, math.Min(100, score))

	return SchedulerScore{
		Name:    instance.config.Name,
		Score:   score,
		Reasons: reasons,
	}
}

// calculateTypeCompatibility checks if scheduler supports the workload type.
func (s *SchedulerSelector) calculateTypeCompatibility(
	workload *Workload,
	instance *schedulerInstance,
) float64 {
	for _, supportedType := range instance.config.SupportedWorkloadTypes {
		if supportedType == workload.Type {
			return 100.0
		}
	}
	return 0.0
}

// calculateResourceAvailability calculates resource availability score.
func (s *SchedulerSelector) calculateResourceAvailability(
	workload *Workload,
	instance *schedulerInstance,
) float64 {
	resources := instance.config.Resources

	// Calculate required resources
	var requiredCPU, requiredMemory, requiredGPU int64
	for _, task := range workload.Tasks {
		// Parse CPU request (e.g., "4", "500m")
		requiredCPU += parseCPU(task.CPU)
		requiredMemory += parseMemory(task.Memory)
		requiredGPU += int64(task.GPU)
	}

	// Check if resources are available
	if requiredCPU > 0 && requiredCPU > resources.AvailableCPU {
		return 0.0
	}

	if requiredMemory > 0 && requiredMemory > resources.AvailableMemory {
		return 0.0
	}

	if requiredGPU > 0 && requiredGPU > resources.AvailableGPU {
		return 0.0
	}

	// Calculate utilization score (lower utilization = higher score)
	totalCPU := resources.TotalCPU - resources.ReservedCPU
	availableRatio := float64(resources.AvailableCPU) / float64(totalCPU)
	return availableRatio * 100.0
}

// calculateSchedulerHealth calculates scheduler health score.
func (s *SchedulerSelector) calculateSchedulerHealth(instance *schedulerInstance) float64 {
	if !instance.status.Healthy {
		return 0.0
	}

	// Reduce score based on consecutive failures
	failurePenalty := float64(instance.consecutiveFailures) * 10.0
	score := 100.0 - failurePenalty

	return math.Max(0, score)
}

// calculateUserPreference checks if user prefers this scheduler.
func (s *SchedulerSelector) calculateUserPreference(
	workload *Workload,
	instance *schedulerInstance,
) float64 {
	if workload.SchedulingPolicy.Scheduler == instance.config.Name {
		return 100.0
	}
	return 0.0
}

// selectByPriority selects scheduler based on workload priority and scheduler priority range.
func (s *SchedulerSelector) selectByPriority(
	ctx context.Context,
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) (*SchedulerSelectionResult, error) {
	var selected SchedulerName
	var highestPriority int32 = -1

	for _, name := range candidates {
		instance := instances[name]
		if instance == nil {
			continue
		}

		// Check if workload priority is within scheduler's acceptable range
		config := instance.config
		if workload.Priority >= config.MinPriority && workload.Priority <= config.MaxPriority {
			if config.Weight > highestPriority {
				highestPriority = config.Weight
				selected = name
			}
		}
	}

	if selected == "" {
		// Fallback to default scheduler
		for _, name := range candidates {
			if instances[name] != nil {
				selected = name
				break
			}
		}
	}

	return &SchedulerSelectionResult{
		Selected: selected,
		Score:    float64(highestPriority),
		Reason:   "Priority-based selection",
	}, nil
}

// selectByRoundRobin selects scheduler using round-robin.
func (s *SchedulerSelector) selectByRoundRobin(
	ctx context.Context,
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) (*SchedulerSelectionResult, error) {
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no schedulers available")
	}

	// Get next index
	idx := s.roundRobinIndex % len(candidates)
	s.roundRobinIndex++

	selected := candidates[idx]

	return &SchedulerSelectionResult{
		Selected: selected,
		Score:    50.0,
		Reason:   "Round-robin selection",
	}, nil
}

// selectByLeastLoaded selects scheduler with lowest resource utilization.
func (s *SchedulerSelector) selectByLeastLoaded(
	ctx context.Context,
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) (*SchedulerSelectionResult, error) {
	var selected SchedulerName
	lowestUtilization := math.MaxFloat64

	for _, name := range candidates {
		instance := instances[name]
		if instance == nil || !instance.status.Healthy {
			continue
		}

		utilization := instance.status.ResourceUtilization.CPUUtilization
		if utilization < lowestUtilization {
			lowestUtilization = utilization
			selected = name
		}
	}

	if selected == "" {
		return nil, fmt.Errorf("no healthy schedulers available")
	}

	return &SchedulerSelectionResult{
		Selected: selected,
		Score:    100.0 - lowestUtilization,
		Reason:   fmt.Sprintf("Least loaded: %.1f%% CPU utilization", lowestUtilization),
	}, nil
}

// formatReason formats the selection reason.
func (s *SchedulerSelector) formatReason(score SchedulerScore) string {
	if len(score.Reasons) == 0 {
		return "Selected by score"
	}
	return fmt.Sprintf("Score: %.1f (%s)", score.Score, score.Reasons[0])
}

// parseCPU parses CPU string to millicores.
func parseCPU(cpu string) int64 {
	// TODO: Implement proper CPU parsing
	// Examples: "4" -> 4000, "500m" -> 500, "0.5" -> 500
	return 1000 // Default
}

// parseMemory parses memory string to bytes.
func parseMemory(memory string) int64 {
	// TODO: Implement proper memory parsing
	// Examples: "1Gi" -> 1073741824, "512Mi" -> 536870912
	return 1024 * 1024 * 1024 // Default 1Gi
}

// GetScoreFactors returns the scoring factors for a scheduler.
func (s *SchedulerSelector) GetScoreFactors(
	workload *Workload,
	instance *schedulerInstance,
) map[string]float64 {
	return map[string]float64{
		"type_compatibility":     s.calculateTypeCompatibility(workload, instance),
		"resource_availability":  s.calculateResourceAvailability(workload, instance),
		"scheduler_health":       s.calculateSchedulerHealth(instance),
		"user_preference":        s.calculateUserPreference(workload, instance),
	}
}

// ScoreMatrix returns a matrix of all scheduler scores for debugging.
func (s *SchedulerSelector) ScoreMatrix(
	workload *Workload,
	candidates []SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) map[string]map[string]float64 {
	matrix := make(map[string]map[string]float64)

	for _, name := range candidates {
		instance := instances[name]
		if instance == nil {
			continue
		}

		matrix[string(name)] = s.GetScoreFactors(workload, instance)
	}

	return matrix
}

// ValidateSelection validates if a scheduler selection is valid.
func (s *SchedulerSelector) ValidateSelection(
	workload *Workload,
	scheduler SchedulerName,
	instances map[SchedulerName]*schedulerInstance,
) error {
	instance, ok := instances[scheduler]
	if !ok {
		return fmt.Errorf("scheduler %s not found", scheduler)
	}

	// Check if scheduler is healthy
	if !instance.status.Healthy {
		return fmt.Errorf("scheduler %s is not healthy", scheduler)
	}

	// Check if workload type is supported
	typeSupported := false
	for _, supportedType := range instance.config.SupportedWorkloadTypes {
		if supportedType == workload.Type {
			typeSupported = true
			break
		}
	}

	if !typeSupported {
		return fmt.Errorf("workload type %s not supported by scheduler %s",
			workload.Type, scheduler)
	}

	// Check if priority is within acceptable range
	if workload.Priority < instance.config.MinPriority ||
		workload.Priority > instance.config.MaxPriority {
		return fmt.Errorf("workload priority %d not in acceptable range [%d, %d] for scheduler %s",
			workload.Priority, instance.config.MinPriority,
			instance.config.MaxPriority, scheduler)
	}

	return nil
}

// SetPolicy updates the selection policy.
func (s *SchedulerSelector) SetPolicy(policy SelectionPolicy) {
	s.policy = policy
}

// GetPolicy returns the current selection policy.
func (s *SchedulerSelector) GetPolicy() SelectionPolicy {
	return s.policy
}
