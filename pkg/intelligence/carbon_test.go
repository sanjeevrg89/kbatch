package intelligence

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

// TestLowCarbonRegionSelection verifies that the lowest-carbon region is
// recommended when multiple regions are available.
func TestLowCarbonRegionSelection(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		TimeLimit:   4 * time.Hour,
		GRES:        "gpu:a100:4",
	}
	decision := RecommendCarbonAware(spec, slurm.WorkloadTypePyTorch)

	// swedencentral (20 gCO2/kWh) or europe-north1 (30 gCO2/kWh) should be
	// recommended depending on GPU availability. For A100, both GCP and Azure
	// are available so swedencentral (20) wins.
	if decision.RecommendedRegion != "swedencentral" {
		t.Errorf("expected swedencentral, got %s", decision.RecommendedRegion)
	}
	if decision.CurrentIntensity != 20 {
		t.Errorf("expected intensity 20, got %.1f", decision.CurrentIntensity)
	}
}

// TestHighCarbonWarning verifies that a large job triggers carbon budget
// warnings including water usage.
func TestHighCarbonWarning(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		TimeLimit:   24 * time.Hour,
		GRES:        "gpu:h100:8",
	}
	decision := RecommendCarbonAware(spec, slurm.WorkloadTypePyTorch)

	// 32 GPUs * 24h = 768 GPU-hours > 100, should warn about water.
	foundWater := false
	for _, rec := range decision.Recommendations {
		if strings.Contains(rec, "water usage") {
			foundWater = true
			break
		}
	}
	if !foundWater {
		t.Error("expected water usage warning for large job")
	}
}

// TestTemporalShiftingRecommendation verifies that jobs with walltime > 8h
// receive a temporal shifting recommendation.
func TestTemporalShiftingRecommendation(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 2,
		CPUsPerTask: 4,
		TimeLimit:   12 * time.Hour,
		GRES:        "gpu:a100:2",
	}
	decision := RecommendCarbonAware(spec, slurm.WorkloadTypePyTorch)

	if decision.RecommendedTime != "delay_4h" {
		t.Errorf("expected delay_4h for 12h job, got %s", decision.RecommendedTime)
	}

	foundDelay := false
	for _, rec := range decision.Recommendations {
		if strings.Contains(rec, "Delay by 4h") {
			foundDelay = true
			break
		}
	}
	if !foundDelay {
		t.Error("expected temporal shifting recommendation")
	}
}

// TestPowerEstimationByGPUType verifies that different GPU types produce
// different power estimates.
func TestPowerEstimationByGPUType(t *testing.T) {
	tests := []struct {
		gpuType       string
		expectedPower float64
	}{
		{"v100", 300},
		{"a100", 400},
		{"a100_80gb", 400}, // prefix match
		{"h100", 700},
		{"b200", 1000},
		{"unknown_gpu", defaultGPUPower},
	}

	for _, tt := range tests {
		power := lookupGPUPower(tt.gpuType)
		if power != tt.expectedPower {
			t.Errorf("GPU %s: expected %.0fW, got %.0fW", tt.gpuType, tt.expectedPower, power)
		}
	}
}

// TestEmissionsCalculation verifies the emissions formula:
// emissions (kg CO2) = energy_kWh * intensity / 1000.
func TestEmissionsCalculation(t *testing.T) {
	// 1 kWh in a region with 400 gCO2/kWh = 0.4 kg CO2.
	emissions := EmissionsForRegion(1.0, "us-central")
	if emissions != 0.4 {
		t.Errorf("expected 0.4 kg CO2, got %.3f", emissions)
	}

	// 10 kWh in swedencentral (20 gCO2/kWh) = 0.2 kg CO2.
	emissions = EmissionsForRegion(10.0, "swedencentral")
	if emissions != 0.2 {
		t.Errorf("expected 0.2 kg CO2, got %.3f", emissions)
	}
}

// TestRenewablePercentageRecommendation verifies that regions with > 80%
// renewable energy include a renewable energy note.
func TestRenewablePercentageRecommendation(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		CPUsPerTask: 4,
		TimeLimit:   2 * time.Hour,
		GRES:        "gpu:a100:1",
	}
	decision := RecommendCarbonAware(spec, slurm.WorkloadTypePyTorch)

	// Best region should have high renewable %. Check for the note.
	foundRenewable := false
	for _, rec := range decision.Recommendations {
		if strings.Contains(rec, "renewable energy") {
			foundRenewable = true
			break
		}
	}
	if !foundRenewable {
		t.Error("expected renewable energy recommendation for high-renewable region")
	}
}

// TestWaterUsageEstimate verifies the water usage calculation.
func TestWaterUsageEstimate(t *testing.T) {
	// 8 GPUs * 10 hours * 0.5L = 40L
	water := WaterUsageEstimate(8, 10)
	if water != 40.0 {
		t.Errorf("expected 40.0L, got %.1fL", water)
	}

	// 1 GPU * 1 hour * 0.5L = 0.5L
	water = WaterUsageEstimate(1, 1)
	if water != 0.5 {
		t.Errorf("expected 0.5L, got %.1fL", water)
	}
}

// TestNoGPUWorkload verifies that a CPU-only job still gets a valid decision.
func TestNoGPUWorkload(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       2,
		CPUsPerTask: 32,
		TimeLimit:   6 * time.Hour,
	}
	decision := RecommendCarbonAware(spec, slurm.WorkloadTypeGenericBatch)

	if decision.RecommendedRegion == "" {
		t.Error("expected a recommended region even for CPU-only workload")
	}
	if decision.EstimatedEmissions <= 0 {
		t.Error("expected positive emissions for CPU-only workload")
	}
	// Should recommend "now" since walltime <= 8h.
	if decision.RecommendedTime != "now" {
		t.Errorf("expected 'now' for 6h job, got %s", decision.RecommendedTime)
	}
	// All regions should be available (no GPU filter).
	if len(decision.Alternatives) != len(regionCarbonDB) {
		t.Errorf("expected %d alternatives for CPU-only job, got %d",
			len(regionCarbonDB), len(decision.Alternatives))
	}
}
