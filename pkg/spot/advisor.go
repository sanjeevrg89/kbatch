// Package spot provides spot/preemptible instance management across clouds
package spot

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Advisor provides spot instance recommendations and monitors prices
type Advisor struct {
	providers    map[CloudProvider]PriceProvider
	priceCache   map[string]*SpotPricing
	capacityCache map[string]*SpotInstanceCapacity
	policy       *SpotPolicy
	mu           sync.RWMutex
	updateInterval time.Duration
}

// PriceProvider interface for cloud-specific spot price fetching
type PriceProvider interface {
	GetSpotPrices(ctx context.Context, region string, instanceTypes []string) ([]SpotPricing, error)
	GetSpotCapacity(ctx context.Context, region, zone, instanceType string) (*SpotInstanceCapacity, error)
	GetInterruptionRates(ctx context.Context, region string, instanceTypes []string) (map[string]float64, error)
}

// NewAdvisor creates a new spot advisor
func NewAdvisor(policy *SpotPolicy) *Advisor {
	return &Advisor{
		providers:      make(map[CloudProvider]PriceProvider),
		priceCache:     make(map[string]*SpotPricing),
		capacityCache:  make(map[string]*SpotInstanceCapacity),
		policy:         policy,
		updateInterval: 5 * time.Minute,
	}
}

// RegisterProvider registers a cloud price provider
func (a *Advisor) RegisterProvider(cloud CloudProvider, provider PriceProvider) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.providers[cloud] = provider
}

// GetRecommendations returns spot instance recommendations for a request
func (a *Advisor) GetRecommendations(ctx context.Context, req *SpotRequest) ([]SpotRecommendation, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var recommendations []SpotRecommendation

	// Determine which clouds to check
	clouds := req.PreferredClouds
	if len(clouds) == 0 {
		clouds = []CloudProvider{CloudAWS, CloudGCP, CloudAzure}
	}

	// Get instance types that match requirements
	instanceTypes := a.getMatchingInstanceTypes(req)

	for _, cloud := range clouds {
		provider, ok := a.providers[cloud]
		if !ok {
			continue
		}

		regions := req.PreferredRegions
		if len(regions) == 0 {
			regions = a.getDefaultRegions(cloud)
		}

		for _, region := range regions {
			// Get spot prices
			prices, err := provider.GetSpotPrices(ctx, region, instanceTypes)
			if err != nil {
				continue // Skip regions with errors
			}

			// Get interruption rates
			interruptionRates, _ := provider.GetInterruptionRates(ctx, region, instanceTypes)

			for _, pricing := range prices {
				// Check if meets policy requirements
				if !a.meetsPolicy(pricing) {
					continue
				}

				// Check max price constraint
				if req.MaxSpotPrice > 0 && pricing.SpotPrice > req.MaxSpotPrice {
					continue
				}

				// Calculate recommendation score
				rec := a.buildRecommendation(pricing, interruptionRates)
				recommendations = append(recommendations, rec)
			}
		}
	}

	// Sort by score (highest first)
	sort.Slice(recommendations, func(i, j int) bool {
		return recommendations[i].Score > recommendations[j].Score
	})

	// Return top recommendations
	if len(recommendations) > 10 {
		recommendations = recommendations[:10]
	}

	return recommendations, nil
}

// getMatchingInstanceTypes returns instance types that match the request
func (a *Advisor) getMatchingInstanceTypes(req *SpotRequest) []string {
	// GPU instance type mapping
	gpuInstanceTypes := map[string][]string{
		"A100": {
			"p4d.24xlarge",     // AWS
			"p4de.24xlarge",    // AWS
			"a2-highgpu-8g",    // GCP
			"Standard_ND96asr_v4", // Azure
		},
		"H100": {
			"p5.48xlarge",      // AWS
			"a3-highgpu-8g",    // GCP
			"Standard_ND96isr_H100_v5", // Azure
		},
		"A10G": {
			"g5.xlarge", "g5.2xlarge", "g5.4xlarge", "g5.8xlarge", "g5.12xlarge", // AWS
			"a2-highgpu-1g",    // GCP
			"Standard_NV36ads_A10_v5", // Azure
		},
		"L4": {
			"g6.xlarge", "g6.2xlarge", "g6.4xlarge", // AWS
			"g2-standard-4", "g2-standard-8",        // GCP
		},
		"T4": {
			"g4dn.xlarge", "g4dn.2xlarge", "g4dn.4xlarge", "g4dn.8xlarge", // AWS
			"n1-standard-4",   // GCP (with T4)
			"Standard_NC4as_T4_v3", // Azure
		},
		"V100": {
			"p3.2xlarge", "p3.8xlarge", "p3.16xlarge", // AWS
			"n1-standard-8",   // GCP (with V100)
			"Standard_NC6s_v3", // Azure
		},
	}

	if types, ok := gpuInstanceTypes[req.GPUType]; ok {
		return types
	}

	// Return all GPU instance types if no specific type requested
	var allTypes []string
	for _, types := range gpuInstanceTypes {
		allTypes = append(allTypes, types...)
	}
	return allTypes
}

// getDefaultRegions returns default regions for a cloud
func (a *Advisor) getDefaultRegions(cloud CloudProvider) []string {
	switch cloud {
	case CloudAWS:
		return []string{"us-east-1", "us-west-2", "us-east-2", "eu-west-1"}
	case CloudGCP:
		return []string{"us-central1", "us-west1", "us-east1", "europe-west1"}
	case CloudAzure:
		return []string{"eastus", "westus2", "northeurope", "westeurope"}
	default:
		return nil
	}
}

// meetsPolicy checks if pricing meets the spot policy
func (a *Advisor) meetsPolicy(pricing SpotPricing) bool {
	// Check savings threshold
	if pricing.Savings < a.policy.MinSavingsThreshold {
		return false
	}

	// Check interruption rate
	if pricing.InterruptionRate > a.policy.MaxInterruptionRate {
		return false
	}

	return true
}

// buildRecommendation builds a recommendation from pricing data
func (a *Advisor) buildRecommendation(pricing SpotPricing, interruptionRates map[string]float64) SpotRecommendation {
	// Get interruption rate
	interruptionRate := pricing.InterruptionRate
	if rate, ok := interruptionRates[pricing.InstanceType]; ok {
		interruptionRate = rate
	}

	// Calculate risk level
	var riskLevel RiskLevel
	var estimatedUptime time.Duration
	switch {
	case interruptionRate < 0.05:
		riskLevel = RiskLow
		estimatedUptime = 24 * time.Hour
	case interruptionRate < 0.15:
		riskLevel = RiskMedium
		estimatedUptime = 6 * time.Hour
	default:
		riskLevel = RiskHigh
		estimatedUptime = 2 * time.Hour
	}

	// Calculate score: balance savings vs. stability
	// Higher savings = higher score
	// Lower interruption = higher score
	savingsScore := pricing.Savings * 100         // 0-100
	stabilityScore := (1 - interruptionRate) * 50 // 0-50
	availabilityScore := pricing.AvailabilityScore * 30 // 0-30
	score := savingsScore + stabilityScore + availabilityScore

	// Build reason
	reason := fmt.Sprintf("%.0f%% savings, %s risk", pricing.Savings*100, riskLevel)

	return SpotRecommendation{
		InstanceType:    pricing.InstanceType,
		Cloud:           pricing.Cloud,
		Region:          pricing.Region,
		Zone:            pricing.Zone,
		SpotPrice:       pricing.SpotPrice,
		Savings:         pricing.Savings,
		Score:           score,
		RiskLevel:       riskLevel,
		EstimatedUptime: estimatedUptime,
		Reason:          reason,
	}
}

// ShouldUseSpot determines if spot instances should be used for a workload
func (a *Advisor) ShouldUseSpot(ctx context.Context, req *SpotRequest) (bool, string) {
	// Get recommendations
	recommendations, err := a.GetRecommendations(ctx, req)
	if err != nil {
		return false, fmt.Sprintf("failed to get recommendations: %v", err)
	}

	if len(recommendations) == 0 {
		return false, "no suitable spot instances available"
	}

	// Check if best recommendation meets criteria
	best := recommendations[0]

	// Long-running jobs might not be suitable for spot
	if req.Duration > 24*time.Hour && best.RiskLevel == RiskHigh {
		return false, "job duration too long for high-risk spot instances"
	}

	// Check if savings justify the risk
	if best.Savings < a.policy.MinSavingsThreshold {
		return false, fmt.Sprintf("savings %.0f%% below threshold %.0f%%",
			best.Savings*100, a.policy.MinSavingsThreshold*100)
	}

	return true, best.Reason
}

// GetBestOption returns the best spot option for a request
func (a *Advisor) GetBestOption(ctx context.Context, req *SpotRequest) (*SpotRecommendation, error) {
	recommendations, err := a.GetRecommendations(ctx, req)
	if err != nil {
		return nil, err
	}

	if len(recommendations) == 0 {
		return nil, fmt.Errorf("no suitable spot instances available")
	}

	return &recommendations[0], nil
}

// Start starts the background price update loop
func (a *Advisor) Start(ctx context.Context) {
	ticker := time.NewTicker(a.updateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.updatePriceCache(ctx)
		}
	}
}

// updatePriceCache updates the cached spot prices
func (a *Advisor) updatePriceCache(ctx context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Common GPU instance types to track
	instanceTypes := []string{
		"p4d.24xlarge", "p4de.24xlarge", "p5.48xlarge",
		"g5.xlarge", "g5.2xlarge", "g5.4xlarge", "g5.8xlarge",
		"g4dn.xlarge", "g4dn.2xlarge", "g4dn.4xlarge",
	}

	for cloud, provider := range a.providers {
		regions := a.getDefaultRegions(cloud)
		for _, region := range regions {
			prices, err := provider.GetSpotPrices(ctx, region, instanceTypes)
			if err != nil {
				continue
			}

			for _, p := range prices {
				key := fmt.Sprintf("%s/%s/%s", cloud, region, p.InstanceType)
				pricing := p // Copy to avoid loop variable issue
				a.priceCache[key] = &pricing
			}
		}
	}
}

// GetCachedPrice returns cached spot price for an instance type
func (a *Advisor) GetCachedPrice(cloud CloudProvider, region, instanceType string) (*SpotPricing, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	key := fmt.Sprintf("%s/%s/%s", cloud, region, instanceType)
	pricing, ok := a.priceCache[key]
	return pricing, ok
}

// EstimateSavings estimates spot savings for a request
func (a *Advisor) EstimateSavings(ctx context.Context, req *SpotRequest) (*SpotSavingsReport, error) {
	recommendations, err := a.GetRecommendations(ctx, req)
	if err != nil {
		return nil, err
	}

	if len(recommendations) == 0 {
		return nil, fmt.Errorf("no spot options available")
	}

	best := recommendations[0]
	hours := req.Duration.Hours()

	report := &SpotSavingsReport{
		Period:             req.Duration.String(),
		TotalSpotHours:     hours,
		TotalOnDemandHours: 0,
		SpotCost:           best.SpotPrice * hours,
		OnDemandEquivalent: best.SpotPrice / (1 - best.Savings) * hours,
		SavingsPercentage:  best.Savings,
	}
	report.TotalSavings = report.OnDemandEquivalent - report.SpotCost

	return report, nil
}
