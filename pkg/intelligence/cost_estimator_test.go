package intelligence

import (
	"math"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestEstimateCost_8xA100_24h(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 8,
		GRES:        "gpu:a100:8",
		TimeLimit:   24 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)

	if len(est.Providers) == 0 {
		t.Fatal("expected provider estimates, got none")
	}

	// Verify all 5 providers have entries for A100.
	if len(est.Providers) != 5 {
		t.Errorf("expected 5 providers for A100, got %d", len(est.Providers))
	}

	// Check cheapest is Lambda or CoreWeave (Lambda at $1.10/GPU).
	// Lambda: 1.10 * 8 = 8.80/hr, 8.80 * 24 = 211.20 total.
	if est.CheapestProvider != "Lambda" {
		t.Errorf("expected cheapest provider Lambda, got %s", est.CheapestProvider)
	}
	expectedHourly := 1.10 * 8
	if math.Abs(est.CheapestHourly-expectedHourly) > 0.01 {
		t.Errorf("expected cheapest hourly $%.2f, got $%.2f", expectedHourly, est.CheapestHourly)
	}
	expectedTotal := expectedHourly * 24
	if math.Abs(est.CheapestTotal-expectedTotal) > 0.01 {
		t.Errorf("expected cheapest total $%.2f, got $%.2f", expectedTotal, est.CheapestTotal)
	}

	// Verify Azure is the most expensive.
	most := est.Providers[len(est.Providers)-1]
	if most.Provider != "Azure" {
		t.Errorf("expected most expensive provider Azure, got %s", most.Provider)
	}
	azureExpected := 3.40 * 8 * 24
	if math.Abs(most.TotalCost-azureExpected) > 0.01 {
		t.Errorf("expected Azure total $%.2f, got $%.2f", azureExpected, most.TotalCost)
	}

	// Verify AWS pricing.
	var awsEst *ProviderEstimate
	for i := range est.Providers {
		if est.Providers[i].Provider == "AWS" {
			awsEst = &est.Providers[i]
			break
		}
	}
	if awsEst == nil {
		t.Fatal("AWS estimate not found")
	}
	awsExpectedHourly := 3.06 * 8
	if math.Abs(awsEst.HourlyCost-awsExpectedHourly) > 0.01 {
		t.Errorf("expected AWS hourly $%.2f, got $%.2f", awsExpectedHourly, awsEst.HourlyCost)
	}
	if awsEst.InstanceType != "p4d.24xlarge" {
		t.Errorf("expected AWS instance p4d.24xlarge, got %s", awsEst.InstanceType)
	}

	// Recommendations should include spot suggestion (24h > 4h, PyTorch is checkpointable).
	assertRecommendationContains(t, est.Recommendations, "spot instances for ~65% savings")
	// Should include provider comparison.
	assertRecommendationContains(t, est.Recommendations, "Save $")
}

func TestEstimateCost_1xT4_1h(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		GRES:        "gpu:t4:1",
		TimeLimit:   1 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypeGenericBatch)

	if len(est.Providers) != 3 {
		t.Errorf("expected 3 providers for T4 (AWS, GCP, Azure), got %d", len(est.Providers))
	}

	// GCP is cheapest for T4 at $0.35/hr.
	if est.CheapestProvider != "GCP" {
		t.Errorf("expected cheapest provider GCP, got %s", est.CheapestProvider)
	}
	if math.Abs(est.CheapestHourly-0.35) > 0.01 {
		t.Errorf("expected cheapest hourly $0.35, got $%.2f", est.CheapestHourly)
	}
	if math.Abs(est.CheapestTotal-0.35) > 0.01 {
		t.Errorf("expected cheapest total $0.35, got $%.2f", est.CheapestTotal)
	}
}

func TestEstimateCost_32xH100_72h(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       4,
		GPUsPerNode: 8,
		GRES:        "gpu:h100:8",
		TimeLimit:   72 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)

	if len(est.Providers) != 5 {
		t.Errorf("expected 5 providers for H100, got %d", len(est.Providers))
	}

	// Total GPUs = 32
	for _, p := range est.Providers {
		if p.GPUCount != 32 {
			t.Errorf("provider %s: expected 32 GPUs, got %d", p.Provider, p.GPUCount)
		}
	}

	// CoreWeave/Lambda cheapest: 2.49 * 32 * 72 = 5,736.96
	// (CoreWeave and Lambda both at 2.49 for H100; sort is stable so first in
	// allProviders order wins — CoreWeave comes first.)
	cheapestExpected := roundTo(2.49*32*72, 2)
	if math.Abs(est.CheapestTotal-cheapestExpected) > 0.01 {
		t.Errorf("expected cheapest total $%.2f, got $%.2f", cheapestExpected, est.CheapestTotal)
	}

	// Azure most expensive: 5.10 * 32 * 72 = 11,750.40
	most := est.Providers[len(est.Providers)-1]
	azureExpected := roundTo(5.10*32*72, 2)
	if math.Abs(most.TotalCost-azureExpected) > 0.01 {
		t.Errorf("expected Azure total $%.2f, got $%.2f", azureExpected, most.TotalCost)
	}

	// Spot savings should be significant.
	var awsEst *ProviderEstimate
	for i := range est.Providers {
		if est.Providers[i].Provider == "AWS" {
			awsEst = &est.Providers[i]
			break
		}
	}
	if awsEst == nil {
		t.Fatal("AWS estimate not found")
	}
	if awsEst.SpotCost <= 0 {
		t.Error("expected non-zero spot cost for AWS")
	}
	awsSpotTotal := awsEst.SpotCost * 72
	awsSavings := awsEst.TotalCost - awsSpotTotal
	if awsSavings < 5000 {
		t.Errorf("expected significant spot savings (>$5000), got $%.2f", awsSavings)
	}

	// Recommendations should include spot for long checkpointable job.
	assertRecommendationContains(t, est.Recommendations, "spot instances for ~65% savings")
}

func TestEstimateCost_NoGPU(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 0,
		GRES:        "",
		TimeLimit:   2 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypeGenericBatch)

	if len(est.Providers) != 0 {
		t.Errorf("expected 0 providers for no-GPU job, got %d", len(est.Providers))
	}
	if est.CheapestProvider != "" {
		t.Errorf("expected empty cheapest provider, got %s", est.CheapestProvider)
	}
}

func TestEstimateCost_UnknownGPU(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 2,
		GRES:        "gpu:mi300x:2",
		TimeLimit:   8 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)

	// Should still return estimates with default pricing.
	if len(est.Providers) == 0 {
		t.Fatal("expected provider estimates with default pricing for unknown GPU")
	}
	if len(est.Providers) != 5 {
		t.Errorf("expected 5 providers with default pricing, got %d", len(est.Providers))
	}

	// All providers should use the default price.
	expectedHourly := defaultPricePerGPU * 2
	for _, p := range est.Providers {
		if math.Abs(p.HourlyCost-expectedHourly) > 0.01 {
			t.Errorf("provider %s: expected hourly $%.2f (default), got $%.2f",
				p.Provider, expectedHourly, p.HourlyCost)
		}
	}
}

func TestEstimateCost_SpotSavingsCalculation(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		GRES:        "gpu:a100:4",
		TimeLimit:   10 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)

	for _, p := range est.Providers {
		if providerSupportsSpot[p.Provider] {
			// Spot savings should be ~65%.
			if math.Abs(p.SpotSavings-65.0) > 0.1 {
				t.Errorf("provider %s: expected ~65%% spot savings, got %.1f%%",
					p.Provider, p.SpotSavings)
			}

			// Spot cost should be ~35% of on-demand hourly.
			expectedSpot := roundTo(p.HourlyCost*spotDiscount, 2)
			if math.Abs(p.SpotCost-expectedSpot) > 0.01 {
				t.Errorf("provider %s: expected spot cost $%.2f, got $%.2f",
					p.Provider, expectedSpot, p.SpotCost)
			}
		} else {
			// Non-spot providers should have zero spot fields.
			if p.SpotCost != 0 {
				t.Errorf("provider %s: expected zero spot cost, got $%.2f",
					p.Provider, p.SpotCost)
			}
			if p.SpotSavings != 0 {
				t.Errorf("provider %s: expected zero spot savings, got %.1f%%",
					p.Provider, p.SpotSavings)
			}
		}
	}
}

func TestEstimateCost_LongJobSpotRecommendation(t *testing.T) {
	// Long checkpointable job should get spot recommendation.
	spec := &slurm.JobSpec{
		Nodes:       2,
		GPUsPerNode: 8,
		GRES:        "gpu:h100:8",
		TimeLimit:   48 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)
	assertRecommendationContains(t, est.Recommendations, "spot instances for ~65% savings")

	// Short job should NOT get spot recommendation.
	specShort := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		GRES:        "gpu:a100:1",
		TimeLimit:   1 * time.Hour,
	}
	estShort := EstimateCost(specShort, slurm.WorkloadTypePyTorch)
	assertRecommendationAbsent(t, estShort.Recommendations, "spot instances for ~65% savings")
}

func TestEstimateCost_SmallTrainingLambdaRecommendation(t *testing.T) {
	// < 4 GPUs training workload should recommend Lambda.
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 2,
		GRES:        "gpu:a100:2",
		TimeLimit:   6 * time.Hour,
	}

	est := EstimateCost(spec, slurm.WorkloadTypePyTorch)
	assertRecommendationContains(t, est.Recommendations, "Lambda Labs")
}

func TestParseGRES(t *testing.T) {
	tests := []struct {
		name      string
		gres      string
		gpuPerN   int
		wantType  string
		wantCount int
	}{
		{"full format", "gpu:a100:4", 0, "a100", 4},
		{"count only", "gpu:2", 0, "", 2},
		{"model only", "gpu:h100", 0, "h100", 1},
		{"empty gres with GPUsPerNode", "", 8, "", 8},
		{"empty gres no gpus", "", 0, "", 0},
		{"uppercase", "GPU:H100:8", 0, "h100", 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &slurm.JobSpec{
				GRES:        tt.gres,
				GPUsPerNode: tt.gpuPerN,
			}
			gpuType, count := parseGRES(spec)
			if gpuType != tt.wantType {
				t.Errorf("parseGRES type: got %q, want %q", gpuType, tt.wantType)
			}
			if count != tt.wantCount {
				t.Errorf("parseGRES count: got %d, want %d", count, tt.wantCount)
			}
		})
	}
}

func TestWalltimeHours(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want float64
	}{
		{24 * time.Hour, 24.0},
		{90 * time.Minute, 1.5},
		{0, 0},
	}
	for _, tt := range tests {
		got := walltimeHours(tt.d)
		if math.Abs(got-tt.want) > 0.001 {
			t.Errorf("walltimeHours(%v) = %f, want %f", tt.d, got, tt.want)
		}
	}
}

// --- helpers ---

func assertRecommendationContains(t *testing.T, recs []string, substr string) {
	t.Helper()
	for _, r := range recs {
		if contains(r, substr) {
			return
		}
	}
	t.Errorf("expected recommendation containing %q, got %v", substr, recs)
}

func assertRecommendationAbsent(t *testing.T, recs []string, substr string) {
	t.Helper()
	for _, r := range recs {
		if contains(r, substr) {
			t.Errorf("expected no recommendation containing %q, but found %q", substr, r)
			return
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
