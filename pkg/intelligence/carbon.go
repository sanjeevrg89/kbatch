package intelligence

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
)

// CarbonAwareDecision contains the carbon-optimized scheduling recommendation.
type CarbonAwareDecision struct {
	CurrentIntensity   float64 // gCO2/kWh at recommended location
	EstimatedEmissions float64 // total kg CO2 for the job
	RecommendedRegion  string  // lowest-carbon region
	RecommendedTime    string  // "now", "delay_2h", "delay_4h", etc.
	Alternatives       []CarbonAlternative
	Recommendations    []string
	CarbonSavings      float64 // % savings vs worst option
}

// CarbonAlternative represents a single region option with its emissions data.
type CarbonAlternative struct {
	Region    string
	Intensity float64 // gCO2/kWh
	Emissions float64 // kg CO2
	Provider  string
}

// RegionCarbonData holds carbon intensity data for a cloud region.
type RegionCarbonData struct {
	Region    string
	Provider  string
	Intensity float64 // gCO2/kWh (average)
	Renewable float64 // % renewable energy
}

// gpuPowerWatts maps normalized GPU type to TDP in watts.
var gpuPowerWatts = map[string]float64{
	"t4":   70,
	"l4":   72,
	"a10g": 150,
	"v100": 300,
	"l40s": 350,
	"a100": 400,
	"h100": 700,
	"h200": 700,
	"b200": 1000,
}

// providerPUE maps cloud providers to typical datacenter Power Usage Effectiveness (PUE).
var providerPUE = map[string]float64{
	"GCP":       1.10,
	"AWS":       1.15,
	"Azure":     1.18,
	"CoreWeave": 1.20,
	"Lambda":    1.25,
}

const defaultPUE = 1.18

// defaultGPUPower is used when the GPU type is unknown.
const defaultGPUPower = 400.0

// cpuOverheadWatts is the estimated power per CPU core.
const cpuOverheadWatts = 10.0

// waterUsagePerGPUHour is estimated water consumption in litres per GPU-hour.
const waterUsagePerGPUHour = 0.5

// offPeakCarbonReduction is the approximate % reduction in carbon intensity
// during off-peak hours (nights).
const offPeakCarbonReduction = 0.15

// kgCO2PerKmDriving is the average CO2 emitted per km of car travel.
const kgCO2PerKmDriving = 0.21

// regionCarbonDB is the built-in carbon intensity database (2026 averages).
var regionCarbonDB = []RegionCarbonData{
	{Region: "us-west-2", Provider: "AWS", Intensity: 85, Renewable: 90},
	{Region: "us-east-1", Provider: "AWS", Intensity: 350, Renewable: 45},
	{Region: "europe-west1", Provider: "GCP", Intensity: 120, Renewable: 75},
	{Region: "europe-north1", Provider: "GCP", Intensity: 30, Renewable: 95},
	{Region: "northeurope", Provider: "Azure", Intensity: 280, Renewable: 55},
	{Region: "swedencentral", Provider: "Azure", Intensity: 20, Renewable: 98},
	{Region: "us-east", Provider: "CoreWeave", Intensity: 300, Renewable: 40},
	{Region: "us-central", Provider: "Lambda", Intensity: 400, Renewable: 35},
	{Region: "ap-northeast-1", Provider: "AWS", Intensity: 450, Renewable: 25},
}

// gpuAvailability maps normalized GPU type to the set of providers that offer it.
// This is derived from the pricing table in cost_estimator.go.
var gpuAvailability = map[string]map[string]bool{
	"v100": {"AWS": true, "GCP": true, "Azure": true, "Lambda": true},
	"a100": {"AWS": true, "GCP": true, "Azure": true, "CoreWeave": true, "Lambda": true},
	"h100": {"AWS": true, "GCP": true, "Azure": true, "CoreWeave": true, "Lambda": true},
	"h200": {"AWS": true, "GCP": true, "Azure": true, "CoreWeave": true, "Lambda": true},
	"b200": {"AWS": true, "GCP": true, "Azure": true, "CoreWeave": true, "Lambda": true},
	"l40s": {"AWS": true, "GCP": true, "Azure": true, "CoreWeave": true},
	"t4":   {"AWS": true, "GCP": true, "Azure": true},
	"l4":   {"AWS": true, "GCP": true, "Azure": true},
	"a10g": {"AWS": true, "Azure": true, "CoreWeave": true},
}

// RecommendCarbonAware analyzes a job specification and returns a scheduling
// recommendation optimised for minimal carbon emissions.
func RecommendCarbonAware(spec *slurm.JobSpec, workloadType slurm.WorkloadType) *CarbonAwareDecision {
	gpuType, gpuCount := parseGRES(spec)
	nodes := spec.Nodes
	if nodes < 1 {
		nodes = 1
	}
	totalGPUs := gpuCount * nodes

	hours := walltimeHours(spec.TimeLimit)
	if hours <= 0 {
		hours = 1
	}

	// Estimate total power consumption.
	gpuPower := lookupGPUPower(gpuType)
	totalPowerW := float64(totalGPUs)*gpuPower + float64(spec.TotalCPUs())*cpuOverheadWatts
	energyKWh := totalPowerW * hours / 1000.0

	// Compute emissions for every region; filter by GPU availability.
	var alternatives []CarbonAlternative
	for _, rd := range regionCarbonDB {
		if totalGPUs > 0 && gpuType != "" {
			if avail, known := gpuAvailability[gpuType]; known {
				if !avail[rd.Provider] {
					continue
				}
			}
		}
		pue := providerPUE[rd.Provider]
		if pue == 0 {
			pue = defaultPUE
		}
		emissionsKg := energyKWh * pue * rd.Intensity / 1000.0
		alternatives = append(alternatives, CarbonAlternative{
			Region:    rd.Region,
			Intensity: rd.Intensity,
			Emissions: roundTo(emissionsKg, 3),
			Provider:  rd.Provider,
		})
	}

	// Sort by emissions ascending.
	sort.Slice(alternatives, func(i, j int) bool {
		return alternatives[i].Emissions < alternatives[j].Emissions
	})

	if len(alternatives) == 0 {
		return &CarbonAwareDecision{
			RecommendedTime: "now",
			Recommendations: []string{"No suitable regions found for the requested GPU type"},
		}
	}

	best := alternatives[0]
	worst := alternatives[len(alternatives)-1]

	// Carbon savings percentage vs worst option.
	var savingsPercent float64
	if worst.Emissions > 0 {
		savingsPercent = roundTo((1.0-best.Emissions/worst.Emissions)*100, 1)
	}

	// Temporal shifting recommendation.
	recommendedTime := "now"
	if hours > 8 {
		recommendedTime = "delay_4h"
	}

	decision := &CarbonAwareDecision{
		CurrentIntensity:   best.Intensity,
		EstimatedEmissions: best.Emissions,
		RecommendedRegion:  best.Region,
		RecommendedTime:    recommendedTime,
		Alternatives:       alternatives,
		CarbonSavings:      savingsPercent,
	}

	decision.Recommendations = buildCarbonRecommendations(
		best, worst, energyKWh, totalGPUs, hours, recommendedTime,
	)

	return decision
}

// lookupGPUPower returns the TDP in watts for the given normalized GPU name.
func lookupGPUPower(gpuType string) float64 {
	normalised := strings.ToLower(strings.TrimSpace(gpuType))
	// Handle variants like "a100_80gb".
	for key, watts := range gpuPowerWatts {
		if strings.HasPrefix(normalised, key) {
			return watts
		}
	}
	if normalised == "" {
		return defaultGPUPower
	}
	return defaultGPUPower
}

// regionRenewable returns the renewable percentage for a region, or 0.
func regionRenewable(region string) float64 {
	for _, rd := range regionCarbonDB {
		if rd.Region == region {
			return rd.Renewable
		}
	}
	return 0
}

// buildCarbonRecommendations generates human-readable carbon-aware suggestions.
func buildCarbonRecommendations(
	best, worst CarbonAlternative,
	energyKWh float64,
	totalGPUs int,
	hours float64,
	recommendedTime string,
) []string {
	var recs []string

	// Region comparison.
	if best.Region != worst.Region && worst.Emissions > best.Emissions {
		savingsKg := roundTo(worst.Emissions-best.Emissions, 2)
		recs = append(recs, fmt.Sprintf(
			"Run in %s to save %.2fkg CO2 vs %s",
			best.Region, savingsKg, worst.Region,
		))
	}

	// Driving equivalence.
	drivingKm := roundTo(best.Emissions/kgCO2PerKmDriving, 1)
	recs = append(recs, fmt.Sprintf(
		"This job will consume approximately %.3fkg CO2 — equivalent to %.1fkm of driving",
		best.Emissions, drivingKm,
	))

	// Renewable energy note.
	renewable := regionRenewable(best.Region)
	if renewable >= 80 {
		recs = append(recs, fmt.Sprintf(
			"Selected region uses %.0f%% renewable energy",
			renewable,
		))
	}

	// Temporal shifting note.
	if recommendedTime != "now" {
		recs = append(recs, fmt.Sprintf(
			"Delay by 4h to reduce carbon intensity by ~%.0f%%",
			offPeakCarbonReduction*100,
		))
	}

	// Large job carbon budget warning.
	gpuHours := float64(totalGPUs) * hours
	if gpuHours > 100 {
		waterLitres := roundTo(gpuHours*waterUsagePerGPUHour, 1)
		recs = append(recs, fmt.Sprintf(
			"Large job (%.0f GPU-hours): estimated water usage %.1fL",
			gpuHours, waterLitres,
		))
	}

	return recs
}

// EstimateJobPowerKWh computes the estimated energy consumption for a job.
// Exported for testing convenience.
func EstimateJobPowerKWh(gpuType string, totalGPUs, totalCPUs int, hours float64) float64 {
	gpuPower := lookupGPUPower(gpuType)
	totalPowerW := float64(totalGPUs)*gpuPower + float64(totalCPUs)*cpuOverheadWatts
	return totalPowerW * hours / 1000.0
}

// EmissionsForRegion computes kg CO2 for a given energy consumption and region.
func EmissionsForRegion(energyKWh float64, region string) float64 {
	for _, rd := range regionCarbonDB {
		if rd.Region == region {
			return roundTo(energyKWh*rd.Intensity/1000.0, 3)
		}
	}
	return 0
}

// WaterUsageEstimate returns estimated water usage in litres for a job.
func WaterUsageEstimate(totalGPUs int, hours float64) float64 {
	return roundTo(float64(totalGPUs)*hours*waterUsagePerGPUHour, 1)
}

// roundTo is already defined in cost_estimator.go within this package.
