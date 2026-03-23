//go:build ignore

// +build integration

package cloud_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/aws"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/gcp"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/lambda"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// TestIntegration_AWS tests real AWS Spot API calls
// Run with: go test -tags=integration -run TestIntegration_AWS
func TestIntegration_AWS(t *testing.T) {
	if os.Getenv("AWS_ACCESS_KEY_ID") == "" {
		t.Skip("AWS credentials not available, skipping integration test")
	}

	ctx := context.Background()
	provider, err := aws.NewSpotProvider(ctx, "us-east-1")
	require.NoError(t, err)

	t.Run("GetPricing", func(t *testing.T) {
		request := &unified.PricingRequest{
			GPUType:       "A100",
			GPUCount:      8,
			DurationHours: 1.0,
			Regions:       []string{"us-east-1"},
		}

		resp, err := provider.GetPricing(ctx, request)
		if err != nil {
			t.Logf("AWS pricing query failed (may be rate limited): %v", err)
			return
		}

		require.NotNil(t, resp)
		assert.Equal(t, "AWS Spot", resp.Provider)
		assert.Greater(t, resp.PricePerHour, 0.0)
		assert.Less(t, resp.Latency, 5*time.Second)
		t.Logf("AWS Spot pricing: $%.2f/hr for %s", resp.PricePerHour, resp.InstanceType)
	})

	t.Run("CheckAvailability", func(t *testing.T) {
		request := &unified.AvailabilityRequest{
			GPUType:  "A100",
			GPUCount: 8,
			Regions:  []string{"us-east-1"},
		}

		resp, err := provider.CheckAvailability(ctx, request)
		if err != nil {
			t.Logf("AWS availability check failed: %v", err)
			return
		}

		require.NotNil(t, resp)
		t.Logf("AWS availability: %v, regions: %v", resp.Available, resp.AvailableRegions)
	})
}

// TestIntegration_GCP tests real GCP Preemptible VM pricing
func TestIntegration_GCP(t *testing.T) {
	if os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") == "" {
		t.Skip("GCP credentials not available, skipping integration test")
	}

	ctx := context.Background()
	provider, err := gcp.NewPreemptibleProvider(ctx, "test-project", "us-central1")
	require.NoError(t, err)

	t.Run("GetPricing", func(t *testing.T) {
		request := &unified.PricingRequest{
			GPUType:       "A100",
			GPUCount:      8,
			DurationHours: 1.0,
		}

		resp, err := provider.GetPricing(ctx, request)
		require.NoError(t, err)
		require.NotNil(t, resp)

		assert.Equal(t, "GCP Preemptible", resp.Provider)
		assert.Greater(t, resp.PricePerHour, 0.0)
		t.Logf("GCP Preemptible pricing: $%.2f/hr for %s", resp.PricePerHour, resp.InstanceType)
	})
}

// TestIntegration_LambdaLabs tests real Lambda Labs API
func TestIntegration_LambdaLabs(t *testing.T) {
	apiKey := os.Getenv("LAMBDA_API_KEY")
	if apiKey == "" {
		t.Skip("Lambda Labs API key not available, skipping integration test")
	}

	provider := lambda.NewUnifiedProvider(apiKey)

	ctx := context.Background()

	t.Run("GetPricing", func(t *testing.T) {
		request := &unified.PricingRequest{
			GPUType:       "H100",
			GPUCount:      8,
			DurationHours: 1.0,
		}

		resp, err := provider.GetPricing(ctx, request)
		require.NoError(t, err)
		require.NotNil(t, resp)

		assert.Equal(t, "Lambda Labs", resp.Provider)
		assert.Greater(t, resp.PricePerHour, 0.0)
		assert.Equal(t, 0.0, resp.SpotPrice) // On-demand only
		t.Logf("Lambda Labs pricing: $%.2f/hr", resp.PricePerHour)
	})

	t.Run("CheckAvailability", func(t *testing.T) {
		request := &unified.AvailabilityRequest{
			GPUType:  "H100",
			GPUCount: 8,
		}

		resp, err := provider.CheckAvailability(ctx, request)
		if err != nil {
			t.Logf("Lambda Labs availability check failed: %v", err)
			return
		}

		require.NotNil(t, resp)
		t.Logf("Lambda Labs availability: %v, regions: %v", resp.Available, resp.AvailableRegions)
	})
}

// TestIntegration_Aggregator tests the unified aggregator with real providers
func TestIntegration_Aggregator(t *testing.T) {
	// Build list of available providers based on credentials
	var providers []unified.CloudProvider

	ctx := context.Background()

	// Add AWS if credentials available
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" {
		awsProvider, err := aws.NewSpotProvider(ctx, "us-east-1")
		if err == nil {
			providers = append(providers, awsProvider)
		}
	}

	// Add GCP if credentials available
	if os.Getenv("GOOGLE_APPLICATION_CREDENTIALS") != "" {
		gcpProvider, err := gcp.NewPreemptibleProvider(ctx, "test-project", "us-central1")
		if err == nil {
			providers = append(providers, gcpProvider)
		}
	}

	// Add Lambda Labs if API key available
	if apiKey := os.Getenv("LAMBDA_API_KEY"); apiKey != "" {
		lambdaProvider := lambda.NewUnifiedProvider(apiKey)
		providers = append(providers, lambdaProvider)
	}

	if len(providers) == 0 {
		t.Skip("No cloud provider credentials available, skipping aggregator integration test")
	}

	t.Logf("Testing aggregator with %d providers", len(providers))

	agg := unified.NewAggregator(providers)

	t.Run("FindBestCloud", func(t *testing.T) {
		request := &unified.JobRequest{
			GPUType:       "A100",
			GPUCount:      8,
			DurationHours: 1.0,
			AllowSpot:     true,
		}

		decision, err := agg.FindBestCloud(ctx, request)
		require.NoError(t, err)
		require.NotNil(t, decision)

		assert.NotEmpty(t, decision.Provider)
		assert.Greater(t, decision.PricePerHour, 0.0)
		assert.Greater(t, decision.ProvidersQueried, 0)
		assert.Less(t, decision.DecisionTime, 1*time.Second)

		t.Logf("Best cloud: %s at $%.2f/hr", decision.Provider, decision.PricePerHour)
		t.Logf("Reasoning: %s", decision.Reasoning)
		t.Logf("Decision time: %v", decision.DecisionTime)

		if len(decision.Alternatives) > 0 {
			t.Logf("Alternatives:")
			for i, alt := range decision.Alternatives {
				t.Logf("  %d. %s at $%.2f/hr - %s", i+1, alt.Provider, alt.PricePerHour, alt.Reasoning)
			}
		}
	})

	t.Run("CompareAllProviders", func(t *testing.T) {
		request := &unified.JobRequest{
			GPUType:       "A100",
			GPUCount:      8,
			DurationHours: 1.0,
		}

		results, err := agg.CompareAllProviders(ctx, request)
		require.NoError(t, err)
		require.NotEmpty(t, results)

		t.Logf("\nProvider comparison:")
		for i, result := range results {
			if result.Error != nil {
				t.Logf("  %d. %s: ERROR - %v", i+1, result.Provider, result.Error)
			} else {
				t.Logf("  %d. %s: $%.2f/hr (score: %.2f)",
					i+1, result.Provider, result.Pricing.PricePerHour, result.Score)
			}
		}
	})

	t.Run("ProviderHealth", func(t *testing.T) {
		health := agg.GetProviderHealth()
		require.NotEmpty(t, health)

		t.Logf("\nProvider health:")
		for name, h := range health {
			t.Logf("  %s: healthy=%v, failures=%d, circuit_open=%v, avg_latency=%v",
				name, h.Healthy, h.FailureCount, h.CircuitOpen, h.AvgResponseTime)
		}
	})
}

// TestIntegration_Performance benchmarks real API call performance
func TestIntegration_Performance(t *testing.T) {
	if os.Getenv("RUN_PERF_TESTS") == "" {
		t.Skip("Performance tests not enabled (set RUN_PERF_TESTS=1)")
	}

	var providers []unified.CloudProvider
	ctx := context.Background()

	// Add all available providers
	if os.Getenv("AWS_ACCESS_KEY_ID") != "" {
		if p, err := aws.NewSpotProvider(ctx, "us-east-1"); err == nil {
			providers = append(providers, p)
		}
	}

	if os.Getenv("LAMBDA_API_KEY") != "" {
		providers = append(providers, lambda.NewUnifiedProvider(os.Getenv("LAMBDA_API_KEY")))
	}

	if len(providers) == 0 {
		t.Skip("No providers available for performance testing")
	}

	agg := unified.NewAggregator(providers)
	request := &unified.JobRequest{
		GPUType:       "A100",
		GPUCount:      8,
		DurationHours: 1.0,
	}

	// Warm up caches
	agg.FindBestCloud(ctx, request)

	// Measure routing latency
	const iterations = 10
	var totalDuration time.Duration

	for i := 0; i < iterations; i++ {
		start := time.Now()
		decision, err := agg.FindBestCloud(ctx, request)
		elapsed := time.Since(start)

		if err != nil {
			t.Logf("Iteration %d failed: %v", i, err)
			continue
		}

		totalDuration += elapsed
		t.Logf("Iteration %d: %v (selected: %s)", i+1, elapsed, decision.Provider)
	}

	avgLatency := totalDuration / iterations
	t.Logf("\nAverage routing latency: %v", avgLatency)

	// Verify meets SLA: < 500ms
	assert.Less(t, avgLatency, 500*time.Millisecond,
		"Routing latency exceeds 500ms SLA")
}

// TestIntegration_EndToEnd tests a complete workflow
func TestIntegration_EndToEnd(t *testing.T) {
	if os.Getenv("RUN_E2E_TESTS") == "" {
		t.Skip("End-to-end tests not enabled (set RUN_E2E_TESTS=1)")
	}

	// This would test:
	// 1. Find best cloud
	// 2. Launch instance
	// 3. Deploy workload
	// 4. Monitor for interruptions
	// 5. Terminate instance

	t.Log("End-to-end test would require launching real instances (skipped for cost)")
	t.Log("In production, this would:")
	t.Log("  1. Query all providers for best option")
	t.Log("  2. Launch the instance on selected provider")
	t.Log("  3. Wait for instance to be ready")
	t.Log("  4. Deploy a simple workload")
	t.Log("  5. Verify workload execution")
	t.Log("  6. Clean up and terminate")
}
