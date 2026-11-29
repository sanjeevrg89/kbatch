package intelligence

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

// CostEstimate contains cost estimates across cloud providers for an HPC job.
type CostEstimate struct {
	Providers        []ProviderEstimate
	CheapestProvider string
	CheapestHourly   float64
	CheapestTotal    float64
	Recommendations  []string
}

// ProviderEstimate holds the cost breakdown for a single cloud provider.
type ProviderEstimate struct {
	Provider     string
	InstanceType string
	HourlyCost   float64 // $/hr for the full job (all GPUs, all nodes)
	TotalCost    float64 // HourlyCost * walltime hours
	SpotCost     float64 // Spot/preemptible price (0 if unavailable)
	SpotSavings  float64 // Percentage savings with spot
	GPUType      string
	GPUCount     int
	Region       string
}

// spotDiscount is the multiplier applied to on-demand prices to estimate spot
// pricing (~65% discount).
const spotDiscount = 0.35

// gpuPricing maps (normalized GPU name, provider) to on-demand hourly price per
// GPU. A zero value means the provider does not offer that GPU.
var gpuPricing = map[string]map[string]float64{
	"a100": {
		"AWS":       3.06,
		"GCP":       2.95,
		"Azure":     3.40,
		"CoreWeave": 2.06,
		"Lambda":    1.10,
	},
	"a100_80gb": {
		"AWS":       4.10,
		"GCP":       3.92,
		"Azure":     4.50,
		"CoreWeave": 2.21,
		"Lambda":    1.29,
	},
	"h100": {
		"AWS":       4.76,
		"GCP":       4.54,
		"Azure":     5.10,
		"CoreWeave": 2.49,
		"Lambda":    2.49,
	},
	"h200": {
		"AWS":       6.30,
		"GCP":       6.10,
		"Azure":     6.50,
		"CoreWeave": 3.49,
		"Lambda":    3.29,
	},
	"b200": {
		"AWS":       9.50,
		"GCP":       9.20,
		"Azure":     9.80,
		"CoreWeave": 5.50,
		"Lambda":    4.99,
	},
	"l40s": {
		"AWS":       1.65,
		"GCP":       1.55,
		"Azure":     1.75,
		"CoreWeave": 1.14,
	},
	"v100": {
		"AWS":    1.46,
		"GCP":    1.40,
		"Azure":  1.55,
		"Lambda": 0.50,
	},
	"t4": {
		"AWS":   0.53,
		"GCP":   0.35,
		"Azure": 0.45,
	},
	"l4": {
		"AWS":   0.81,
		"GCP":   0.70,
		"Azure": 0.90,
	},
	"a10g": {
		"AWS":       1.01,
		"Azure":     1.10,
		"CoreWeave": 0.75,
	},
}

// instanceTypes maps (normalized GPU name, provider) to the typical instance
// type used for that GPU.
var instanceTypes = map[string]map[string]string{
	"a100": {
		"AWS":       "p4d.24xlarge",
		"GCP":       "a2-highgpu-8g",
		"Azure":     "Standard_NC96ads_A100_v4",
		"CoreWeave": "A100_NVLINK_80GB",
		"Lambda":    "gpu_8x_a100",
	},
	"a100_80gb": {
		"AWS":       "p4de.24xlarge",
		"GCP":       "a2-ultragpu-8g",
		"Azure":     "Standard_NC96ads_A100_v4",
		"CoreWeave": "A100_NVLINK_80GB",
		"Lambda":    "gpu_8x_a100_80gb",
	},
	"h100": {
		"AWS":       "p5.48xlarge",
		"GCP":       "a3-highgpu-8g",
		"Azure":     "Standard_ND96isr_H100_v5",
		"CoreWeave": "H100_NVLINK_80GB",
		"Lambda":    "gpu_8x_h100_sxm5",
	},
	"h200": {
		"AWS":       "p5e.48xlarge",
		"GCP":       "a3-ultragpu-8g",
		"Azure":     "Standard_ND96isr_H200_v5",
		"CoreWeave": "H200_SXM_141GB",
		"Lambda":    "gpu_8x_h200_sxm5",
	},
	"b200": {
		"AWS":       "p6-b200.48xlarge",
		"GCP":       "a4-highgpu-8g",
		"Azure":     "Standard_ND128isr_B200_v6",
		"CoreWeave": "B200_SXM_192GB",
		"Lambda":    "gpu_8x_b200_sxm6",
	},
	"l40s": {
		"AWS":       "g6e.xlarge",
		"GCP":       "g2-standard-12",
		"Azure":     "Standard_NV36ads_L40s_v5",
		"CoreWeave": "L40S_48GB",
	},
	"v100": {
		"AWS":    "p3.2xlarge",
		"GCP":    "n1-standard-8-v100",
		"Azure":  "Standard_NC6s_v3",
		"Lambda": "gpu_1x_v100",
	},
	"t4": {
		"AWS":   "g4dn.xlarge",
		"GCP":   "n1-standard-4-t4",
		"Azure": "Standard_NC4as_T4_v3",
	},
	"l4": {
		"AWS":   "g6.xlarge",
		"GCP":   "g2-standard-4",
		"Azure": "Standard_NV36ads_L40s_v5",
	},
	"a10g": {
		"AWS":       "g5.xlarge",
		"Azure":     "Standard_NV36ads_A10_v5",
		"CoreWeave": "A10_24GB",
	},
}

// defaultPricePerGPU is a fallback price when the GPU type is not in our
// pricing table.
const defaultPricePerGPU = 2.50

// allProviders is the canonical order of providers we evaluate.
var allProviders = []string{"AWS", "GCP", "Azure", "CoreWeave", "Lambda"}

// providerRegions maps each provider to a default region used in estimates.
var providerRegions = map[string]string{
	"AWS":       "us-east-1",
	"GCP":       "us-central1",
	"Azure":     "eastus",
	"CoreWeave": "LGA1",
	"Lambda":    "us-tx-3",
}

// providerSupportsSpot indicates whether a provider offers spot/preemptible
// instances.
var providerSupportsSpot = map[string]bool{
	"AWS":       true,
	"GCP":       true,
	"Azure":     true,
	"CoreWeave": false,
	"Lambda":    false,
}

// EstimateCost analyzes a parsed Slurm job specification and returns cost
// estimates across cloud providers including spot pricing and recommendations.
func EstimateCost(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *CostEstimate {
	gpuType, gpuCount := parseGRES(spec)
	nodes := spec.Nodes
	if nodes < 1 {
		nodes = 1
	}
	totalGPUs := gpuCount * nodes

	// No GPUs means no meaningful cost estimate.
	if totalGPUs == 0 {
		return &CostEstimate{}
	}

	hours := walltimeHours(spec.TimeLimit)
	if hours <= 0 {
		hours = 1 // default to 1 hour if unspecified
	}

	pricing, ok := gpuPricing[gpuType]
	if !ok {
		// Unknown GPU: fall back to default pricing for all providers.
		pricing = make(map[string]float64)
		for _, p := range allProviders {
			pricing[p] = defaultPricePerGPU
		}
	}

	instances := instanceTypes[gpuType] // may be nil for unknown GPUs

	var estimates []ProviderEstimate

	for _, provider := range allProviders {
		pricePerGPU, available := pricing[provider]
		if !available || pricePerGPU == 0 {
			continue
		}

		hourly := pricePerGPU * float64(totalGPUs)
		total := hourly * hours

		var spotCost, spotSavings float64
		if providerSupportsSpot[provider] {
			spotCost = roundTo(hourly*spotDiscount, 2)
			spotSavings = (1 - spotDiscount) * 100
		}

		instanceType := ""
		if instances != nil {
			instanceType = instances[provider]
		}
		if instanceType == "" {
			instanceType = fmt.Sprintf("%s-gpu-%s", strings.ToLower(provider), gpuType)
		}

		estimates = append(estimates, ProviderEstimate{
			Provider:     provider,
			InstanceType: instanceType,
			HourlyCost:   roundTo(hourly, 2),
			TotalCost:    roundTo(total, 2),
			SpotCost:     spotCost,
			SpotSavings:  roundTo(spotSavings, 1),
			GPUType:      gpuType,
			GPUCount:     totalGPUs,
			Region:       providerRegions[provider],
		})
	}

	// Sort by total cost ascending.
	sort.Slice(estimates, func(i, j int) bool {
		return estimates[i].TotalCost < estimates[j].TotalCost
	})

	result := &CostEstimate{
		Providers: estimates,
	}

	if len(estimates) > 0 {
		result.CheapestProvider = estimates[0].Provider
		result.CheapestHourly = estimates[0].HourlyCost
		result.CheapestTotal = estimates[0].TotalCost
	}

	result.Recommendations = buildCostRecommendations(estimates, hours, totalGPUs, gpuType, workloadType)

	return result
}

// parseGRES extracts the normalized GPU type and per-node count from the GRES
// string. Formats: "gpu:a100:2", "gpu:2", "gpu:h100_80gb:4".
func parseGRES(spec *slurm.JobSpec) (gpuType string, count int) {
	gres := strings.ToLower(strings.TrimSpace(spec.GRES))
	if gres == "" {
		// Fall back to GPUsPerNode if GRES is empty.
		if spec.GPUsPerNode > 0 {
			return "", spec.GPUsPerNode
		}
		return "", 0
	}

	parts := strings.Split(gres, ":")
	switch len(parts) {
	case 3:
		// "gpu:model:count"
		gpuType = parts[1]
		fmt.Sscanf(parts[2], "%d", &count)
	case 2:
		// "gpu:count" — try to parse as number; if not, treat as "gpu:model"
		n := 0
		if _, err := fmt.Sscanf(parts[1], "%d", &n); err == nil && n > 0 {
			count = n
		} else {
			gpuType = parts[1]
			count = 1
		}
	}

	if count <= 0 {
		count = spec.GPUsPerNode
	}

	return gpuType, count
}

// walltimeHours converts a time.Duration to hours as a float64.
func walltimeHours(d time.Duration) float64 {
	return d.Hours()
}

// buildCostRecommendations generates actionable cost-saving suggestions.
func buildCostRecommendations(
	estimates []ProviderEstimate,
	hours float64,
	totalGPUs int,
	gpuType string,
	workloadType slurm.WorkloadType,
) []string {
	var recs []string

	if len(estimates) == 0 {
		return recs
	}

	cheapest := estimates[0]
	mostExpensive := estimates[len(estimates)-1]

	// Spot recommendation for long-running, checkpointable jobs.
	if hours > 4 && isCheckpointable(workloadType) {
		recs = append(recs, "Use spot instances for ~65% savings")
	}

	// Provider comparison recommendation.
	if len(estimates) > 1 && mostExpensive.TotalCost > cheapest.TotalCost {
		savings := roundTo(mostExpensive.TotalCost-cheapest.TotalCost, 2)
		recs = append(recs, fmt.Sprintf(
			"Save $%.2f by using %s instead of %s",
			savings, cheapest.Provider, mostExpensive.Provider,
		))
	}

	// Lambda Labs recommendation for small training workloads.
	if totalGPUs < 4 && isTrainingWorkload(workloadType) {
		lambdaPrice, hasLambda := gpuPricing[gpuType]["Lambda"]
		if hasLambda {
			recs = append(recs, fmt.Sprintf(
				"Consider spot instances on Lambda Labs ($%.2f/GPU/hr)",
				lambdaPrice,
			))
		}
	}

	return recs
}

// isCheckpointable returns true for workload types that typically support
// checkpointing and can be safely resumed after preemption.
func isCheckpointable(wt slurm.WorkloadType) bool {
	switch wt {
	case slurm.WorkloadTypePyTorch,
		slurm.WorkloadTypeTensorFlow,
		slurm.WorkloadTypeJAX,
		slurm.WorkloadTypeXGBoost,
		slurm.WorkloadTypePaddlePaddle,
		slurm.WorkloadTypeRayTrain:
		return true
	}
	return false
}

// isTrainingWorkload returns true for ML training workload types.
func isTrainingWorkload(wt slurm.WorkloadType) bool {
	switch wt {
	case slurm.WorkloadTypePyTorch,
		slurm.WorkloadTypeTensorFlow,
		slurm.WorkloadTypeJAX,
		slurm.WorkloadTypeXGBoost,
		slurm.WorkloadTypePaddlePaddle,
		slurm.WorkloadTypeRayTrain:
		return true
	}
	return false
}

// roundTo rounds a float64 to the specified number of decimal places.
func roundTo(val float64, places int) float64 {
	pow := math.Pow(10, float64(places))
	return math.Round(val*pow) / pow
}
