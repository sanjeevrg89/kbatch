// Package cost provides cost estimation and savings calculation.
// Delivers real cost comparisons across cloud providers with actionable savings recommendations.
package cost

import (
	"context"
	"fmt"
	"math"
	"time"
)

// SavingsCalculator calculates potential cost savings
type SavingsCalculator struct {
	// Pricing data (can be updated from real pricing APIs)
	onDemandPricing map[string]map[string]float64 // provider -> instance -> hourly cost
	spotPricing     map[string]map[string]float64 // provider -> instance -> hourly cost
	reservedPricing map[string]map[string]float64 // provider -> instance -> hourly cost (1yr)
}

// NewSavingsCalculator creates a new savings calculator
func NewSavingsCalculator() *SavingsCalculator {
	sc := &SavingsCalculator{
		onDemandPricing: make(map[string]map[string]float64),
		spotPricing:     make(map[string]map[string]float64),
		reservedPricing: make(map[string]map[string]float64),
	}

	// Initialize with real-world pricing (as of early 2024)
	sc.initializePricing()

	return sc
}

// initializePricing sets up pricing data
func (sc *SavingsCalculator) initializePricing() {
	// AWS GPU Pricing (us-east-1)
	sc.onDemandPricing["aws"] = map[string]float64{
		"p4d.24xlarge":   32.77,  // 8x A100 40GB
		"p4de.24xlarge":  40.97,  // 8x A100 80GB
		"p5.48xlarge":    98.32,  // 8x H100
		"g5.xlarge":      1.006,  // 1x A10G
		"g5.2xlarge":     1.212,  // 1x A10G
		"g5.4xlarge":     1.624,  // 1x A10G
		"g5.8xlarge":     2.448,  // 1x A10G
		"g5.12xlarge":    5.672,  // 4x A10G
		"g5.48xlarge":    16.288, // 8x A10G
		"g6.xlarge":      0.8048, // 1x L4
		"g6.2xlarge":     0.978,  // 1x L4
		"g6.4xlarge":     1.3232, // 1x L4
		"g6.8xlarge":     2.0136, // 1x L4
		"g6.12xlarge":    4.6016, // 4x L4
	}

	sc.spotPricing["aws"] = map[string]float64{
		"p4d.24xlarge":  9.83,   // ~70% discount
		"p4de.24xlarge": 12.29,  // ~70% discount
		"p5.48xlarge":   29.50,  // ~70% discount
		"g5.xlarge":     0.30,   // ~70% discount
		"g5.2xlarge":    0.36,   // ~70% discount
		"g5.4xlarge":    0.49,   // ~70% discount
		"g5.8xlarge":    0.73,   // ~70% discount
		"g5.12xlarge":   1.70,   // ~70% discount
		"g5.48xlarge":   4.89,   // ~70% discount
		"g6.xlarge":     0.24,   // ~70% discount
		"g6.2xlarge":    0.29,   // ~70% discount
		"g6.4xlarge":    0.40,   // ~70% discount
		"g6.8xlarge":    0.60,   // ~70% discount
		"g6.12xlarge":   1.38,   // ~70% discount
	}

	// GCP GPU Pricing (us-central1)
	sc.onDemandPricing["gcp"] = map[string]float64{
		"a2-highgpu-1g":  3.67,   // 1x A100 40GB
		"a2-highgpu-2g":  7.35,   // 2x A100 40GB
		"a2-highgpu-4g":  14.69,  // 4x A100 40GB
		"a2-highgpu-8g":  29.39,  // 8x A100 40GB
		"a2-megagpu-16g": 55.74,  // 16x A100 40GB
		"a3-highgpu-8g":  101.22, // 8x H100
		"g2-standard-4":  0.84,   // 1x L4
		"g2-standard-8":  1.13,   // 1x L4
		"g2-standard-12": 1.41,   // 1x L4
		"g2-standard-16": 1.69,   // 1x L4
		"g2-standard-24": 2.54,   // 2x L4
		"g2-standard-48": 5.09,   // 4x L4
	}

	sc.spotPricing["gcp"] = map[string]float64{
		"a2-highgpu-1g":  1.10,  // ~70% discount
		"a2-highgpu-2g":  2.21,  // ~70% discount
		"a2-highgpu-4g":  4.41,  // ~70% discount
		"a2-highgpu-8g":  8.82,  // ~70% discount
		"a2-megagpu-16g": 16.72, // ~70% discount
		"a3-highgpu-8g":  30.37, // ~70% discount
		"g2-standard-4":  0.25,  // ~70% discount
		"g2-standard-8":  0.34,  // ~70% discount
		"g2-standard-12": 0.42,  // ~70% discount
		"g2-standard-16": 0.51,  // ~70% discount
		"g2-standard-24": 0.76,  // ~70% discount
		"g2-standard-48": 1.53,  // ~70% discount
	}

	// Azure GPU Pricing (eastus)
	sc.onDemandPricing["azure"] = map[string]float64{
		"Standard_NC24ads_A100_v4": 3.67,   // 1x A100 80GB
		"Standard_NC48ads_A100_v4": 7.35,   // 2x A100 80GB
		"Standard_NC96ads_A100_v4": 14.69,  // 4x A100 80GB
		"Standard_ND96asr_v4":      27.20,  // 8x A100 40GB
		"Standard_ND96amsr_A100_v4": 32.77, // 8x A100 80GB
		"Standard_NV36ads_A10_v5":  2.07,   // 1x A10
		"Standard_NV72ads_A10_v5":  4.14,   // 2x A10
	}

	sc.spotPricing["azure"] = map[string]float64{
		"Standard_NC24ads_A100_v4": 1.10,  // ~70% discount
		"Standard_NC48ads_A100_v4": 2.21,  // ~70% discount
		"Standard_NC96ads_A100_v4": 4.41,  // ~70% discount
		"Standard_ND96asr_v4":      8.16,  // ~70% discount
		"Standard_ND96amsr_A100_v4": 9.83, // ~70% discount
		"Standard_NV36ads_A10_v5":  0.62,  // ~70% discount
		"Standard_NV72ads_A10_v5":  1.24,  // ~70% discount
	}

	// CoreWeave GPU Pricing
	sc.onDemandPricing["coreweave"] = map[string]float64{
		"A100_40GB":  2.21, // Per GPU
		"A100_80GB":  2.79, // Per GPU
		"H100_80GB":  4.25, // Per GPU
		"A40":        1.28, // Per GPU
		"RTX_A6000":  1.28, // Per GPU
		"RTX_A5000":  0.77, // Per GPU
		"RTX_A4000":  0.61, // Per GPU
	}

	sc.spotPricing["coreweave"] = map[string]float64{
		"A100_40GB":  1.55, // ~30% discount (CoreWeave already cheap)
		"A100_80GB":  1.95, // ~30% discount
		"H100_80GB":  2.98, // ~30% discount
		"A40":        0.90, // ~30% discount
		"RTX_A6000":  0.90, // ~30% discount
		"RTX_A5000":  0.54, // ~30% discount
		"RTX_A4000":  0.43, // ~30% discount
	}

	// Lambda Labs GPU Pricing
	sc.onDemandPricing["lambda"] = map[string]float64{
		"gpu_1x_a100":      1.29, // 1x A100 40GB
		"gpu_1x_a100_sxm4": 1.29, // 1x A100 SXM4
		"gpu_8x_a100":      10.32, // 8x A100 40GB
		"gpu_1x_h100":      1.99, // 1x H100
		"gpu_8x_h100":      15.92, // 8x H100
	}

	// Lambda doesn't have spot, use same pricing
	sc.spotPricing["lambda"] = sc.onDemandPricing["lambda"]
}

// WorkloadSpec describes a workload for cost estimation
type WorkloadSpec struct {
	GPUType       string        `json:"gpu_type"`       // A100, H100, L4, etc.
	GPUCount      int           `json:"gpu_count"`
	DurationHours float64       `json:"duration_hours"`
	Interruptible bool          `json:"interruptible"`  // Can use spot instances
	Provider      string        `json:"provider"`       // aws, gcp, azure, coreweave, lambda
	Region        string        `json:"region"`
}

// CostEstimate represents a cost estimate
type CostEstimate struct {
	Provider        string  `json:"provider"`
	InstanceType    string  `json:"instance_type"`
	OnDemandCost    float64 `json:"on_demand_cost"`
	SpotCost        float64 `json:"spot_cost"`
	ReservedCost    float64 `json:"reserved_cost,omitempty"`
	RecommendedCost float64 `json:"recommended_cost"`
	SavingsPercent  float64 `json:"savings_percent"`
	SavingsAmount   float64 `json:"savings_amount"`
	Recommendation  string  `json:"recommendation"`
}

// SavingsReport provides a comprehensive savings analysis
type SavingsReport struct {
	Workload           WorkloadSpec     `json:"workload"`
	Estimates          []CostEstimate   `json:"estimates"`
	BestOption         *CostEstimate    `json:"best_option"`
	TotalPotentialSavings float64       `json:"total_potential_savings"`
	SavingsBreakdown   SavingsBreakdown `json:"savings_breakdown"`
	Recommendations    []string         `json:"recommendations"`
	GeneratedAt        time.Time        `json:"generated_at"`
}

// SavingsBreakdown shows where savings come from
type SavingsBreakdown struct {
	SpotSavings          float64 `json:"spot_savings"`
	ProviderArbitrage    float64 `json:"provider_arbitrage"`
	RightSizing          float64 `json:"right_sizing"`
	SchedulingOptimization float64 `json:"scheduling_optimization"`
}

// EstimateCost estimates cost for a workload
func (sc *SavingsCalculator) EstimateCost(ctx context.Context, spec *WorkloadSpec) (*SavingsReport, error) {
	report := &SavingsReport{
		Workload:    *spec,
		Estimates:   make([]CostEstimate, 0),
		GeneratedAt: time.Now(),
	}

	// Get estimates from all providers
	providers := []string{"aws", "gcp", "azure", "coreweave", "lambda"}
	if spec.Provider != "" {
		providers = []string{spec.Provider}
	}

	for _, provider := range providers {
		estimate := sc.estimateForProvider(spec, provider)
		if estimate != nil {
			report.Estimates = append(report.Estimates, *estimate)
		}
	}

	// Find best option
	if len(report.Estimates) > 0 {
		best := &report.Estimates[0]
		for i := range report.Estimates {
			if report.Estimates[i].RecommendedCost < best.RecommendedCost {
				best = &report.Estimates[i]
			}
		}
		report.BestOption = best

		// Calculate total potential savings vs worst case (on-demand at most expensive provider)
		worstCost := 0.0
		for _, est := range report.Estimates {
			if est.OnDemandCost > worstCost {
				worstCost = est.OnDemandCost
			}
		}
		report.TotalPotentialSavings = worstCost - best.RecommendedCost

		// Generate breakdown
		report.SavingsBreakdown = sc.calculateSavingsBreakdown(spec, report.Estimates)
	}

	// Generate recommendations
	report.Recommendations = sc.generateRecommendations(spec, report)

	return report, nil
}

// estimateForProvider estimates cost for a specific provider
func (sc *SavingsCalculator) estimateForProvider(spec *WorkloadSpec, provider string) *CostEstimate {
	instanceType := sc.mapGPUToInstance(spec.GPUType, spec.GPUCount, provider)
	if instanceType == "" {
		return nil
	}

	onDemandPricing, ok := sc.onDemandPricing[provider]
	if !ok {
		return nil
	}

	hourlyOnDemand, ok := onDemandPricing[instanceType]
	if !ok {
		return nil
	}

	hourlySpot := hourlyOnDemand * 0.3 // Default 70% discount
	if spotPricing, ok := sc.spotPricing[provider]; ok {
		if price, ok := spotPricing[instanceType]; ok {
			hourlySpot = price
		}
	}

	onDemandCost := hourlyOnDemand * spec.DurationHours
	spotCost := hourlySpot * spec.DurationHours

	recommendedCost := onDemandCost
	recommendation := "On-demand (guaranteed availability)"
	if spec.Interruptible {
		recommendedCost = spotCost
		recommendation = "Spot instances (with checkpointing)"
	}

	savings := onDemandCost - recommendedCost
	savingsPercent := 0.0
	if onDemandCost > 0 {
		savingsPercent = (savings / onDemandCost) * 100
	}

	return &CostEstimate{
		Provider:        provider,
		InstanceType:    instanceType,
		OnDemandCost:    math.Round(onDemandCost*100) / 100,
		SpotCost:        math.Round(spotCost*100) / 100,
		RecommendedCost: math.Round(recommendedCost*100) / 100,
		SavingsPercent:  math.Round(savingsPercent*10) / 10,
		SavingsAmount:   math.Round(savings*100) / 100,
		Recommendation:  recommendation,
	}
}

// mapGPUToInstance maps GPU type and count to instance type
func (sc *SavingsCalculator) mapGPUToInstance(gpuType string, gpuCount int, provider string) string {
	switch provider {
	case "aws":
		switch gpuType {
		case "A100":
			if gpuCount <= 8 {
				return "p4d.24xlarge"
			}
		case "H100":
			return "p5.48xlarge"
		case "A10G":
			switch {
			case gpuCount == 1:
				return "g5.xlarge"
			case gpuCount <= 4:
				return "g5.12xlarge"
			default:
				return "g5.48xlarge"
			}
		case "L4":
			switch {
			case gpuCount == 1:
				return "g6.xlarge"
			case gpuCount <= 4:
				return "g6.12xlarge"
			}
		}
	case "gcp":
		switch gpuType {
		case "A100":
			switch {
			case gpuCount == 1:
				return "a2-highgpu-1g"
			case gpuCount == 2:
				return "a2-highgpu-2g"
			case gpuCount <= 4:
				return "a2-highgpu-4g"
			case gpuCount <= 8:
				return "a2-highgpu-8g"
			default:
				return "a2-megagpu-16g"
			}
		case "H100":
			return "a3-highgpu-8g"
		case "L4":
			switch {
			case gpuCount == 1:
				return "g2-standard-4"
			case gpuCount == 2:
				return "g2-standard-24"
			default:
				return "g2-standard-48"
			}
		}
	case "azure":
		switch gpuType {
		case "A100":
			switch {
			case gpuCount == 1:
				return "Standard_NC24ads_A100_v4"
			case gpuCount == 2:
				return "Standard_NC48ads_A100_v4"
			case gpuCount <= 4:
				return "Standard_NC96ads_A100_v4"
			default:
				return "Standard_ND96amsr_A100_v4"
			}
		case "A10":
			if gpuCount <= 1 {
				return "Standard_NV36ads_A10_v5"
			}
			return "Standard_NV72ads_A10_v5"
		}
	case "coreweave":
		switch gpuType {
		case "A100":
			return "A100_80GB"
		case "H100":
			return "H100_80GB"
		case "A40":
			return "A40"
		case "A6000", "RTX_A6000":
			return "RTX_A6000"
		}
	case "lambda":
		switch gpuType {
		case "A100":
			if gpuCount <= 1 {
				return "gpu_1x_a100"
			}
			return "gpu_8x_a100"
		case "H100":
			if gpuCount <= 1 {
				return "gpu_1x_h100"
			}
			return "gpu_8x_h100"
		}
	}

	return ""
}

// calculateSavingsBreakdown calculates where savings come from
func (sc *SavingsCalculator) calculateSavingsBreakdown(spec *WorkloadSpec, estimates []CostEstimate) SavingsBreakdown {
	breakdown := SavingsBreakdown{}

	if len(estimates) == 0 {
		return breakdown
	}

	// Calculate spot savings
	if spec.Interruptible {
		for _, est := range estimates {
			spotSaving := est.OnDemandCost - est.SpotCost
			if spotSaving > breakdown.SpotSavings {
				breakdown.SpotSavings = spotSaving
			}
		}
	}

	// Calculate provider arbitrage (difference between most and least expensive)
	maxCost := 0.0
	minCost := math.MaxFloat64
	for _, est := range estimates {
		if est.RecommendedCost > maxCost {
			maxCost = est.RecommendedCost
		}
		if est.RecommendedCost < minCost {
			minCost = est.RecommendedCost
		}
	}
	breakdown.ProviderArbitrage = maxCost - minCost

	return breakdown
}

// generateRecommendations generates actionable recommendations
func (sc *SavingsCalculator) generateRecommendations(spec *WorkloadSpec, report *SavingsReport) []string {
	recommendations := make([]string, 0)

	// Spot instance recommendation
	if !spec.Interruptible {
		for _, est := range report.Estimates {
			if est.SpotCost < est.OnDemandCost*0.5 {
				recommendations = append(recommendations,
					fmt.Sprintf("Enable spot instances on %s to save %.0f%% ($%.2f)",
						est.Provider, est.SavingsPercent, est.OnDemandCost-est.SpotCost))
				break
			}
		}
	}

	// Provider recommendation
	if report.BestOption != nil && len(report.Estimates) > 1 {
		for _, est := range report.Estimates {
			if est.Provider != report.BestOption.Provider && est.RecommendedCost > report.BestOption.RecommendedCost*1.3 {
				savings := est.RecommendedCost - report.BestOption.RecommendedCost
				recommendations = append(recommendations,
					fmt.Sprintf("Switch from %s to %s to save $%.2f (%.0f%%)",
						est.Provider, report.BestOption.Provider, savings, (savings/est.RecommendedCost)*100))
			}
		}
	}

	// CoreWeave recommendation for ML workloads
	hasCoreWeave := false
	for _, est := range report.Estimates {
		if est.Provider == "coreweave" {
			hasCoreWeave = true
			break
		}
	}
	if !hasCoreWeave && (spec.GPUType == "A100" || spec.GPUType == "H100") {
		recommendations = append(recommendations,
			"Consider CoreWeave for A100/H100 workloads - typically 30-50% cheaper than hyperscalers")
	}

	// Lambda Labs recommendation for short workloads
	if spec.DurationHours < 24 && spec.GPUCount <= 8 {
		recommendations = append(recommendations,
			"Lambda Labs offers competitive pricing for short-duration training jobs")
	}

	// Checkpointing recommendation for long jobs
	if spec.DurationHours > 12 && spec.Interruptible {
		recommendations = append(recommendations,
			"Enable automatic checkpointing for long-running spot jobs to prevent data loss on preemption")
	}

	// GPU utilization recommendation
	if spec.GPUCount > 4 {
		recommendations = append(recommendations,
			"Monitor GPU utilization - jobs with <70% utilization may benefit from fewer GPUs with longer runtime")
	}

	return recommendations
}

// CompareProviders generates a comparison table for all providers
func (sc *SavingsCalculator) CompareProviders(ctx context.Context, gpuType string, hours float64) string {
	spec := &WorkloadSpec{
		GPUType:       gpuType,
		GPUCount:      8,
		DurationHours: hours,
		Interruptible: true,
	}

	report, _ := sc.EstimateCost(ctx, spec)

	result := fmt.Sprintf("Cost Comparison: 8x %s for %.0f hours\n", gpuType, hours)
	result += "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"
	result += fmt.Sprintf("%-12s %-20s %12s %12s\n", "Provider", "Instance", "On-Demand", "Spot")
	result += "───────────────────────────────────────────────\n"

	for _, est := range report.Estimates {
		result += fmt.Sprintf("%-12s %-20s $%10.2f $%10.2f\n",
			est.Provider, est.InstanceType, est.OnDemandCost, est.SpotCost)
	}

	result += "───────────────────────────────────────────────\n"
	if report.BestOption != nil {
		result += fmt.Sprintf("Best: %s (%s) at $%.2f\n",
			report.BestOption.Provider, report.BestOption.InstanceType, report.BestOption.RecommendedCost)
		result += fmt.Sprintf("Potential savings: $%.2f (%.0f%%)\n",
			report.TotalPotentialSavings, report.BestOption.SavingsPercent)
	}

	return result
}

// MonthlySavingsEstimate estimates monthly savings for a team
func (sc *SavingsCalculator) MonthlySavingsEstimate(ctx context.Context, workloads []*WorkloadSpec) *MonthlySavingsReport {
	report := &MonthlySavingsReport{
		Workloads:   workloads,
		GeneratedAt: time.Now(),
	}

	for _, workload := range workloads {
		estimate, _ := sc.EstimateCost(ctx, workload)
		if estimate != nil && estimate.BestOption != nil {
			report.TotalOnDemandCost += estimate.BestOption.OnDemandCost
			report.TotalOptimizedCost += estimate.BestOption.RecommendedCost
		}
	}

	report.TotalSavings = report.TotalOnDemandCost - report.TotalOptimizedCost
	if report.TotalOnDemandCost > 0 {
		report.SavingsPercent = (report.TotalSavings / report.TotalOnDemandCost) * 100
	}

	// Annualize
	report.AnnualSavings = report.TotalSavings * 12

	return report
}

// MonthlySavingsReport provides monthly savings analysis
type MonthlySavingsReport struct {
	Workloads          []*WorkloadSpec `json:"workloads"`
	TotalOnDemandCost  float64         `json:"total_on_demand_cost"`
	TotalOptimizedCost float64         `json:"total_optimized_cost"`
	TotalSavings       float64         `json:"total_savings"`
	SavingsPercent     float64         `json:"savings_percent"`
	AnnualSavings      float64         `json:"annual_savings"`
	GeneratedAt        time.Time       `json:"generated_at"`
}
