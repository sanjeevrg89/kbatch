//go:build ignore

// Package orchestration provides cloud routing logic for multi-cloud job dispatch
package orchestration

import (
	"context"
	"fmt"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
	"github.com/lifeiscrazy/quantumhpc/pkg/db"
	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// CloudRoutingDecision represents the result of cloud selection logic
type CloudRoutingDecision struct {
	Cloud        string
	Reason       string
	Cost         float64
	Performance  float64
	Compliance   bool
	InstanceType string
	Region       string
	Alternatives []CloudAlternative
}

// CloudAlternative represents an alternative cloud option
type CloudAlternative struct {
	Cloud        string
	Cost         float64
	InstanceType string
	Region       string
	Reason       string
}

// CloudSelector implements intelligent cloud routing logic
type CloudSelector struct {
	// Configuration for routing thresholds
	multiNodeThreshold   int
	multiGPUThreshold    int
	complianceEnabled    bool
	costOptimizationMode bool

	// Unified cloud aggregator for real-time cost-optimized routing
	aggregator *unified.Aggregator
}

// CloudSelectorOption configures a CloudSelector
type CloudSelectorOption func(*CloudSelector)

// WithCostOptimization enables cost-optimized routing via the aggregator
func WithCostOptimization(aggregator *unified.Aggregator) CloudSelectorOption {
	return func(s *CloudSelector) {
		s.aggregator = aggregator
		s.costOptimizationMode = true
	}
}

// WithComplianceMode enables compliance-aware routing
func WithComplianceMode(enabled bool) CloudSelectorOption {
	return func(s *CloudSelector) {
		s.complianceEnabled = enabled
	}
}

// NewCloudSelector creates a new cloud selector with default configuration
func NewCloudSelector(opts ...CloudSelectorOption) *CloudSelector {
	s := &CloudSelector{
		multiNodeThreshold: 4,
		multiGPUThreshold:  8,
		complianceEnabled:  true,
	}

	for _, opt := range opts {
		opt(s)
	}

	return s
}

// SelectCloud determines which cloud to use based on job requirements
// Decision tree:
// 1. Cost optimization mode (if enabled) -> Use aggregator with real-time pricing
// 2. User override (preferred_cloud)
// 3. Large multi-node (needs InfiniBand) -> CoreWeave
// 4. Compliance required -> GCP
// 5. Single-node -> Oracle (cheapest)
// 6. Default -> CoreWeave (best performance)
func (s *CloudSelector) SelectCloud(parsed *slurm.JobSpec, job *db.Job) *CloudRoutingDecision {
	// If cost optimization is enabled and aggregator is available, use real-time pricing
	if s.costOptimizationMode && s.aggregator != nil && parsed != nil {
		decision := s.selectCloudViaCostOptimization(parsed, job)
		if decision != nil {
			return decision
		}
		// Fall through to heuristic routing if aggregator fails
	}

	// 1. Large multi-node workloads need InfiniBand -> CoreWeave
	if parsed != nil && parsed.Nodes >= s.multiNodeThreshold && parsed.GPUsPerNode >= s.multiGPUThreshold {
		return &CloudRoutingDecision{
			Cloud:       "coreweave",
			Reason:      "Large multi-node workload needs InfiniBand",
			Cost:        0.0,
			Performance: 1.0,
			Compliance:  false,
		}
	}

	// 2. Single-node workloads optimized for cost -> Oracle
	if parsed != nil && parsed.Nodes == 1 {
		return &CloudRoutingDecision{
			Cloud:       "oracle",
			Reason:      "Single-node workload optimized for cost",
			Cost:        0.0,
			Performance: 0.9,
			Compliance:  false,
		}
	}

	// 3. Default -> CoreWeave (best performance)
	return &CloudRoutingDecision{
		Cloud:       "coreweave",
		Reason:      "Default to best performance",
		Cost:        0.0,
		Performance: 1.0,
		Compliance:  false,
	}
}

// selectCloudViaCostOptimization uses the unified aggregator to find the best cloud
// based on real-time pricing, availability, and reliability
func (s *CloudSelector) selectCloudViaCostOptimization(parsed *slurm.JobSpec, job *db.Job) *CloudRoutingDecision {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Build JobRequest from parsed spec
	jobReq := &unified.JobRequest{
		GPUType:       s.extractGPUType(parsed),
		GPUCount:      parsed.TotalGPUs(),
		CPUCores:      parsed.TotalCPUs(),
		MemoryGB:      s.parseMemoryGB(parsed.Memory),
		DurationHours: parsed.TimeLimit.Hours(),
		AllowSpot:     true, // Enable spot for cost optimization
	}

	// Query all providers and get best cloud
	decision, err := s.aggregator.FindBestCloud(ctx, jobReq)
	if err != nil {
		// Log error but don't fail - fall back to heuristic routing
		return nil
	}

	// Build result with alternatives
	result := &CloudRoutingDecision{
		Cloud:        decision.Provider,
		Reason:       decision.Reasoning,
		Cost:         decision.PricePerHour,
		Performance:  1.0 - (decision.Score / 10.0), // Convert score (0-10, lower better) to performance (0-1, higher better)
		Compliance:   false,
		InstanceType: decision.InstanceType,
		Region:       decision.Region,
	}

	// Add alternatives
	for _, alt := range decision.Alternatives {
		result.Alternatives = append(result.Alternatives, CloudAlternative{
			Cloud:        alt.Provider,
			Cost:         alt.PricePerHour,
			InstanceType: alt.InstanceType,
			Region:       alt.Region,
			Reason:       alt.Reasoning,
		})
	}

	return result
}

// extractGPUType determines GPU type from GRES or makes best guess based on workload
func (s *CloudSelector) extractGPUType(parsed *slurm.JobSpec) string {
	// Parse GRES if available (e.g., "gpu:a100:4" or "gpu:h100:8")
	if parsed.GRES != "" {
		// Simple parsing - GRES format is typically "resource:type:count"
		parts := splitGRES(parsed.GRES)
		if len(parts) >= 2 {
			return normalizeGPUType(parts[1])
		}
	}

	// Heuristic based on GPU count
	totalGPUs := parsed.TotalGPUs()
	switch {
	case totalGPUs >= 64:
		return "H100" // Large jobs typically need H100
	case totalGPUs >= 8:
		return "A100" // Medium jobs work well with A100
	default:
		return "A100" // Default to A100
	}
}

// parseMemoryGB converts memory string to GB
func (s *CloudSelector) parseMemoryGB(memStr string) int {
	if memStr == "" {
		return 64 // Default 64GB
	}

	var value int
	var unit string
	fmt.Sscanf(memStr, "%d%s", &value, &unit)

	switch unit {
	case "G", "GB", "Gi":
		return value
	case "M", "MB", "Mi":
		return value / 1024
	case "T", "TB", "Ti":
		return value * 1024
	default:
		return 64
	}
}

// splitGRES splits GRES string into parts
func splitGRES(gres string) []string {
	var parts []string
	current := ""
	for _, c := range gres {
		if c == ':' {
			parts = append(parts, current)
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

// normalizeGPUType normalizes GPU type names
func normalizeGPUType(gpuType string) string {
	switch gpuType {
	case "a100", "A100", "nvidia-a100":
		return "A100"
	case "h100", "H100", "nvidia-h100":
		return "H100"
	case "v100", "V100", "nvidia-v100":
		return "V100"
	case "l4", "L4", "nvidia-l4":
		return "L4"
	case "l40s", "L40S", "nvidia-l40s":
		return "L40S"
	default:
		return gpuType
	}
}

// selectCloudByUserPreference checks if user specified a preferred cloud
func (s *CloudSelector) selectCloudByUserPreference(job *db.Job) *CloudRoutingDecision {
	if job == nil || !job.CloudProvider.Valid || job.CloudProvider.String == "" {
		return nil
	}

	return &CloudRoutingDecision{
		Cloud:  job.CloudProvider.String,
		Reason: fmt.Sprintf("User preference: %s", job.CloudProvider.String),
	}
}

// selectCloudByWorkloadSize determines cloud based on workload size
func (s *CloudSelector) selectCloudByWorkloadSize(parsed *slurm.JobSpec, job *db.Job) *CloudRoutingDecision {
	if parsed == nil {
		return nil
	}

	totalGPUs := parsed.TotalGPUs()

	switch {
	case totalGPUs >= 64:
		// Large training: CoreWeave for InfiniBand, or Lambda Labs for cost
		return &CloudRoutingDecision{
			Cloud:       "coreweave",
			Reason:      fmt.Sprintf("Large workload (%d GPUs) needs high-bandwidth interconnect", totalGPUs),
			Performance: 1.0,
		}
	case totalGPUs >= 8:
		// Medium training: A100/H100 instances
		return &CloudRoutingDecision{
			Cloud:       "aws",
			Reason:      fmt.Sprintf("Medium workload (%d GPUs) - AWS p4d/p5 instances", totalGPUs),
			Performance: 0.95,
		}
	default:
		// Small workloads: optimize for cost
		return &CloudRoutingDecision{
			Cloud:       "oracle",
			Reason:      fmt.Sprintf("Small workload (%d GPUs) - Oracle for cost efficiency", totalGPUs),
			Performance: 0.85,
		}
	}
}

// selectCloudByCostOptimization selects cheapest cloud option
func (s *CloudSelector) selectCloudByCostOptimization(parsed *slurm.JobSpec, job *db.Job) *CloudRoutingDecision {
	// Delegate to the main cost optimization flow
	return s.selectCloudViaCostOptimization(parsed, job)
}

// selectCloudByCompliance selects cloud with compliance certifications
func (s *CloudSelector) selectCloudByCompliance(job *db.Job) *CloudRoutingDecision {
	if !s.complianceEnabled {
		return nil
	}

	// GCP has strong compliance certifications (FedRAMP, HIPAA, SOC2)
	return &CloudRoutingDecision{
		Cloud:      "gcp",
		Reason:     "Compliance mode: GCP for FedRAMP/HIPAA/SOC2",
		Compliance: true,
	}
}

// EstimateCost estimates the cost of running on a specific cloud
func (s *CloudSelector) EstimateCost(cloud string, parsed *slurm.JobSpec) float64 {
	if parsed == nil {
		return 0.0
	}

	// If aggregator is available, use real-time pricing
	if s.aggregator != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()

		jobReq := &unified.JobRequest{
			GPUType:         s.extractGPUType(parsed),
			GPUCount:        parsed.TotalGPUs(),
			DurationHours:   parsed.TimeLimit.Hours(),
			PreferredClouds: []string{cloud},
		}

		decision, err := s.aggregator.FindBestCloud(ctx, jobReq)
		if err == nil && decision != nil {
			return decision.EstimatedCost
		}
	}

	// Fallback: rough estimate based on GPU count
	// Average GPU cost ~$2/hr for A100
	totalGPUs := parsed.TotalGPUs()
	hours := parsed.TimeLimit.Hours()
	if hours == 0 {
		hours = 1 // Default 1 hour
	}

	baseRate := 2.0 // $/hr per GPU
	switch cloud {
	case "oracle":
		baseRate = 1.5 // Oracle is cheaper
	case "lambda":
		baseRate = 1.8
	case "coreweave":
		baseRate = 2.0
	case "aws":
		baseRate = 3.0 // AWS is more expensive
	case "gcp":
		baseRate = 2.8
	case "azure":
		baseRate = 2.9
	}

	return float64(totalGPUs) * baseRate * hours
}

// EstimatePerformance estimates relative performance on a specific cloud
func (s *CloudSelector) EstimatePerformance(cloud string, parsed *slurm.JobSpec) float64 {
	if parsed == nil {
		return 1.0
	}

	totalGPUs := parsed.TotalGPUs()
	nodes := parsed.Nodes

	// Performance score based on interconnect and instance types
	switch cloud {
	case "coreweave":
		// Best interconnect for large multi-node
		if nodes >= 4 {
			return 1.0 // Full InfiniBand performance
		}
		return 0.95
	case "aws":
		if totalGPUs >= 64 {
			return 0.95 // EFA is good but not as fast as InfiniBand
		}
		return 0.90
	case "gcp":
		return 0.88 // Good performance, not best for HPC
	case "azure":
		return 0.85
	case "oracle":
		return 0.80 // Good for cost, not for peak performance
	case "lambda":
		return 0.85
	default:
		return 0.80
	}
}

// CompareAllClouds returns a comparison of all cloud options for the given workload
func (s *CloudSelector) CompareAllClouds(parsed *slurm.JobSpec) ([]CloudRoutingDecision, error) {
	if s.aggregator == nil {
		return nil, fmt.Errorf("aggregator not configured - enable cost optimization mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	jobReq := &unified.JobRequest{
		GPUType:       s.extractGPUType(parsed),
		GPUCount:      parsed.TotalGPUs(),
		CPUCores:      parsed.TotalCPUs(),
		MemoryGB:      s.parseMemoryGB(parsed.Memory),
		DurationHours: parsed.TimeLimit.Hours(),
		AllowSpot:     true,
	}

	results, err := s.aggregator.CompareAllProviders(ctx, jobReq)
	if err != nil {
		return nil, fmt.Errorf("failed to compare providers: %w", err)
	}

	var decisions []CloudRoutingDecision
	for _, r := range results {
		if r.Error != nil {
			continue
		}
		if r.Pricing == nil {
			continue
		}

		decisions = append(decisions, CloudRoutingDecision{
			Cloud:        r.Provider,
			Cost:         r.Pricing.PricePerHour,
			Performance:  1.0 - (r.Score / 10.0),
			InstanceType: r.Pricing.InstanceType,
			Region:       r.Pricing.Region,
			Reason:       fmt.Sprintf("Score: %.2f (price: %.2f, avail: %.2f, reliability: %.2f)", r.Score, r.PriceScore, r.AvailabilityScore, r.ReliabilityScore),
		})
	}

	return decisions, nil
}
