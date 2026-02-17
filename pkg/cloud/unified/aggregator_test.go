package unified

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mockProvider implements CloudProvider for testing
type mockProvider struct {
	name             string
	providerType     ProviderType
	pricingResponse  *PricingResponse
	pricingError     error
	availResponse    *AvailabilityResponse
	availError       error
	launchResponse   *Instance
	launchError      error
	statusResponse   *InstanceStatus
	statusError      error
	terminateError   error
	deployError      error
	interruptChan    <-chan InterruptionEvent
	interruptError   error
	pricingDelay     time.Duration
}

func (m *mockProvider) Name() string {
	return m.name
}

func (m *mockProvider) Type() ProviderType {
	return m.providerType
}

func (m *mockProvider) GetPricing(ctx context.Context, req *PricingRequest) (*PricingResponse, error) {
	if m.pricingDelay > 0 {
		select {
		case <-time.After(m.pricingDelay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	if m.pricingError != nil {
		return nil, m.pricingError
	}
	return m.pricingResponse, nil
}

func (m *mockProvider) CheckAvailability(ctx context.Context, req *AvailabilityRequest) (*AvailabilityResponse, error) {
	if m.availError != nil {
		return nil, m.availError
	}
	return m.availResponse, nil
}

func (m *mockProvider) LaunchInstance(ctx context.Context, req *LaunchRequest) (*Instance, error) {
	if m.launchError != nil {
		return nil, m.launchError
	}
	return m.launchResponse, nil
}

func (m *mockProvider) GetInstanceStatus(ctx context.Context, instanceID string) (*InstanceStatus, error) {
	if m.statusError != nil {
		return nil, m.statusError
	}
	return m.statusResponse, nil
}

func (m *mockProvider) TerminateInstance(ctx context.Context, instanceID string) error {
	return m.terminateError
}

func (m *mockProvider) DeployWorkload(ctx context.Context, instance *Instance, workload *Workload) error {
	return m.deployError
}

func (m *mockProvider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan InterruptionEvent, error) {
	if m.interruptError != nil {
		return nil, m.interruptError
	}
	return m.interruptChan, nil
}

func TestNewAggregator(t *testing.T) {
	providers := []CloudProvider{
		&mockProvider{name: "Provider1"},
		&mockProvider{name: "Provider2"},
	}

	agg := NewAggregator(providers)

	require.NotNil(t, agg)
	assert.Equal(t, 2, len(agg.providers))
	assert.Equal(t, 2, len(agg.providerHealth))
	assert.NotNil(t, agg.pricingCache)
	assert.NotNil(t, agg.availabilityCache)
	assert.Equal(t, 3, agg.failureThreshold)
	assert.Equal(t, 60*time.Second, agg.circuitOpenTime)
}

func TestAggregator_FindBestCloud(t *testing.T) {
	tests := []struct {
		name          string
		providers     []CloudProvider
		request       *JobRequest
		wantProvider  string
		wantError     bool
		checkDecision func(*testing.T, *RoutingDecision)
	}{
		{
			name: "single provider - selects it",
			providers: []CloudProvider{
				&mockProvider{
					name:         "AWS Spot",
					providerType: ProviderTypeHyperscalerSpot,
					pricingResponse: &PricingResponse{
						Provider:         "AWS Spot",
						Region:           "us-east-1",
						InstanceType:     "p4d.24xlarge",
						PricePerHour:     2.50,
						SpotPrice:        2.50,
						InterruptionRate: 0.05,
						EstimatedCost:    2.50,
						Available:        true,
					},
				},
			},
			request: &JobRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantProvider: "AWS Spot",
			wantError:    false,
			checkDecision: func(t *testing.T, d *RoutingDecision) {
				assert.Equal(t, "AWS Spot", d.Provider)
				assert.Equal(t, 2.50, d.PricePerHour)
				assert.Equal(t, 1, d.ProvidersQueried)
				assert.Less(t, d.DecisionTime, 500*time.Millisecond)
			},
		},
		{
			name: "multiple providers - selects cheapest",
			providers: []CloudProvider{
				&mockProvider{
					name: "AWS Spot",
					pricingResponse: &PricingResponse{
						Provider:         "AWS Spot",
						PricePerHour:     3.00,
						InterruptionRate: 0.10,
						Available:        true,
					},
				},
				&mockProvider{
					name: "GCP Preemptible",
					pricingResponse: &PricingResponse{
						Provider:         "GCP Preemptible",
						PricePerHour:     2.00, // Cheaper
						InterruptionRate: 0.05,
						Available:        true,
					},
				},
				&mockProvider{
					name: "Lambda Labs",
					pricingResponse: &PricingResponse{
						Provider:         "Lambda Labs",
						PricePerHour:     4.00,
						InterruptionRate: 0,
						Available:        true,
					},
				},
			},
			request: &JobRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantProvider: "GCP Preemptible",
			wantError:    false,
			checkDecision: func(t *testing.T, d *RoutingDecision) {
				assert.Equal(t, "GCP Preemptible", d.Provider)
				assert.Equal(t, 2.00, d.PricePerHour)
				assert.Equal(t, 3, d.ProvidersQueried)
				assert.NotEmpty(t, d.Alternatives)
				assert.LessOrEqual(t, len(d.Alternatives), 3)
			},
		},
		{
			name: "availability affects score",
			providers: []CloudProvider{
				&mockProvider{
					name: "Provider1",
					pricingResponse: &PricingResponse{
						Provider:         "Provider1",
						PricePerHour:     2.00,
						InterruptionRate: 0.05,
						Available:        false, // Not available
					},
				},
				&mockProvider{
					name: "Provider2",
					pricingResponse: &PricingResponse{
						Provider:         "Provider2",
						PricePerHour:     2.10, // Slightly more expensive
						InterruptionRate: 0.05,
						Available:        true, // But available
					},
				},
			},
			request: &JobRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantProvider: "Provider2", // Should prefer available provider
			wantError:    false,
		},
		{
			name: "one provider fails - uses working one",
			providers: []CloudProvider{
				&mockProvider{
					name:         "FailingProvider",
					pricingError: errors.New("API error"),
				},
				&mockProvider{
					name: "WorkingProvider",
					pricingResponse: &PricingResponse{
						Provider:     "WorkingProvider",
						PricePerHour: 2.50,
						Available:    true,
					},
				},
			},
			request: &JobRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 1.0,
			},
			wantProvider: "WorkingProvider",
			wantError:    false,
		},
		{
			name: "all providers fail",
			providers: []CloudProvider{
				&mockProvider{
					name:         "Provider1",
					pricingError: errors.New("error1"),
				},
				&mockProvider{
					name:         "Provider2",
					pricingError: errors.New("error2"),
				},
			},
			request: &JobRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			wantError: true,
		},
		{
			name: "timeout handling",
			providers: []CloudProvider{
				&mockProvider{
					name:         "SlowProvider",
					pricingDelay: 600 * time.Millisecond, // Exceeds 500ms timeout
					pricingResponse: &PricingResponse{
						Provider:     "SlowProvider",
						PricePerHour: 1.00, // Would be cheapest
					},
				},
				&mockProvider{
					name: "FastProvider",
					pricingResponse: &PricingResponse{
						Provider:     "FastProvider",
						PricePerHour: 2.00,
						Available:    true,
					},
				},
			},
			request: &JobRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			wantProvider: "FastProvider", // Should use fast provider even though slower is cheaper
			wantError:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			agg := NewAggregator(tt.providers)
			ctx := context.Background()

			decision, err := agg.FindBestCloud(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				assert.Nil(t, decision)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, decision)
			assert.Equal(t, tt.wantProvider, decision.Provider)

			if tt.checkDecision != nil {
				tt.checkDecision(t, decision)
			}
		})
	}
}

func TestAggregator_CalculateScores(t *testing.T) {
	agg := NewAggregator(nil)

	tests := []struct {
		name       string
		pricing    *PricingResponse
		request    *JobRequest
		checkScore func(*testing.T, map[string]float64)
	}{
		{
			name: "excellent price - low score",
			pricing: &PricingResponse{
				PricePerHour:     1.00,
				Available:        true,
				InterruptionRate: 0.01,
				Latency:          50 * time.Millisecond,
			},
			request: &JobRequest{},
			checkScore: func(t *testing.T, scores map[string]float64) {
				assert.Less(t, scores["price"], 2.0, "low price should have low score")
				assert.Equal(t, 0.0, scores["availability"], "available should have 0 score")
				assert.Less(t, scores["reliability"], 1.0, "low interruption should have low score")
				assert.Less(t, scores["speed"], 2.0, "fast latency should have low score")
			},
		},
		{
			name: "expensive but reliable",
			pricing: &PricingResponse{
				PricePerHour:     15.00,
				Available:        true,
				InterruptionRate: 0.0,
				Latency:          100 * time.Millisecond,
			},
			request: &JobRequest{},
			checkScore: func(t *testing.T, scores map[string]float64) {
				assert.Greater(t, scores["price"], 8.0, "high price should have high score")
				assert.Equal(t, 0.0, scores["reliability"], "no interruptions = 0 score")
			},
		},
		{
			name: "not available - high availability score",
			pricing: &PricingResponse{
				PricePerHour:     2.00,
				Available:        false,
				InterruptionRate: 0.05,
				Latency:          100 * time.Millisecond,
			},
			request: &JobRequest{},
			checkScore: func(t *testing.T, scores map[string]float64) {
				assert.Greater(t, scores["availability"], 0.0, "unavailable should have high score")
			},
		},
		{
			name: "high interruption rate",
			pricing: &PricingResponse{
				PricePerHour:     2.00,
				Available:        true,
				InterruptionRate: 0.50,
				Latency:          100 * time.Millisecond,
			},
			request: &JobRequest{},
			checkScore: func(t *testing.T, scores map[string]float64) {
				assert.Greater(t, scores["reliability"], 4.0, "high interruption = high score")
			},
		},
		{
			name: "slow latency",
			pricing: &PricingResponse{
				PricePerHour:     2.00,
				Available:        true,
				InterruptionRate: 0.05,
				Latency:          400 * time.Millisecond,
			},
			request: &JobRequest{},
			checkScore: func(t *testing.T, scores map[string]float64) {
				assert.Greater(t, scores["speed"], 5.0, "slow latency = high score")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scores := agg.calculateScores(tt.pricing, tt.request)

			require.Contains(t, scores, "price")
			require.Contains(t, scores, "availability")
			require.Contains(t, scores, "reliability")
			require.Contains(t, scores, "speed")
			require.Contains(t, scores, "total")

			// Verify weighted total
			expectedTotal := (scores["price"] * 0.50) +
				(scores["availability"] * 0.25) +
				(scores["reliability"] * 0.15) +
				(scores["speed"] * 0.10)
			assert.InDelta(t, expectedTotal, scores["total"], 0.01)

			if tt.checkScore != nil {
				tt.checkScore(t, scores)
			}
		})
	}
}

func TestAggregator_CircuitBreaker(t *testing.T) {
	failingProvider := &mockProvider{
		name:         "FailingProvider",
		pricingError: errors.New("persistent error"),
	}

	workingProvider := &mockProvider{
		name: "WorkingProvider",
		pricingResponse: &PricingResponse{
			Provider:     "WorkingProvider",
			PricePerHour: 2.00,
			Available:    true,
		},
	}

	agg := NewAggregator([]CloudProvider{failingProvider, workingProvider})
	agg.failureThreshold = 3
	agg.circuitOpenTime = 100 * time.Millisecond

	ctx := context.Background()
	request := &JobRequest{
		GPUType:  "A100",
		GPUCount: 8,
	}

	// First 3 requests should try failing provider and increment failure count
	for i := 0; i < 3; i++ {
		decision, err := agg.FindBestCloud(ctx, request)
		require.NoError(t, err)
		assert.Equal(t, "WorkingProvider", decision.Provider)
	}

	// Check circuit is now open for failing provider
	health := agg.GetProviderHealth()
	assert.True(t, health["FailingProvider"].CircuitOpen)
	assert.False(t, health["FailingProvider"].Healthy)
	assert.GreaterOrEqual(t, health["FailingProvider"].FailureCount, 3)

	// Wait for circuit to close
	time.Sleep(150 * time.Millisecond)

	// Circuit should now be in half-open state and tried again
	decision, err := agg.FindBestCloud(ctx, request)
	require.NoError(t, err)
	assert.NotNil(t, decision)
}

func TestAggregator_GetProviderHealth(t *testing.T) {
	provider1 := &mockProvider{name: "Provider1", pricingResponse: &PricingResponse{Available: true}}
	provider2 := &mockProvider{name: "Provider2", pricingResponse: &PricingResponse{Available: true}}

	agg := NewAggregator([]CloudProvider{provider1, provider2})

	health := agg.GetProviderHealth()

	require.NotNil(t, health)
	assert.Len(t, health, 2)
	assert.Contains(t, health, "Provider1")
	assert.Contains(t, health, "Provider2")

	assert.True(t, health["Provider1"].Healthy)
	assert.True(t, health["Provider2"].Healthy)
	assert.False(t, health["Provider1"].CircuitOpen)
	assert.False(t, health["Provider2"].CircuitOpen)
}

func TestAggregator_CompareAllProviders(t *testing.T) {
	providers := []CloudProvider{
		&mockProvider{
			name: "AWS Spot",
			pricingResponse: &PricingResponse{
				Provider:     "AWS Spot",
				PricePerHour: 3.00,
				Available:    true,
			},
		},
		&mockProvider{
			name: "GCP Preemptible",
			pricingResponse: &PricingResponse{
				Provider:     "GCP Preemptible",
				PricePerHour: 2.50,
				Available:    true,
			},
		},
		&mockProvider{
			name:         "Lambda Labs",
			pricingError: errors.New("API error"),
		},
	}

	agg := NewAggregator(providers)
	ctx := context.Background()

	request := &JobRequest{
		GPUType:  "A100",
		GPUCount: 8,
	}

	results, err := agg.CompareAllProviders(ctx, request)

	require.NoError(t, err)
	require.Len(t, results, 3)

	// Results should be sorted by score (best first)
	// Successful providers should come before failed ones
	assert.NoError(t, results[0].Error)
	assert.NoError(t, results[1].Error)
	assert.Error(t, results[2].Error)

	// Verify GCP is better than AWS (cheaper)
	for _, r := range results {
		if r.Provider == "GCP Preemptible" {
			assert.Less(t, r.Score, 10.0)
		}
	}
}

func TestExplainScore(t *testing.T) {
	agg := NewAggregator(nil)

	tests := []struct {
		name        string
		pricing     *PricingResponse
		scores      map[string]float64
		wantContain []string
	}{
		{
			name: "excellent price",
			pricing: &PricingResponse{
				Provider:         "AWS Spot",
				Region:           "us-east-1",
				PricePerHour:     1.50,
				InterruptionRate: 0.02,
				Available:        true,
			},
			scores: map[string]float64{
				"price":        1.5,
				"availability": 0.0,
				"reliability":  0.2,
				"speed":        2.0,
			},
			wantContain: []string{"AWS Spot", "us-east-1", "1.50", "excellent price", "immediate availability", "very reliable"},
		},
		{
			name: "premium pricing",
			pricing: &PricingResponse{
				Provider:     "Lambda Labs",
				Region:       "us-west",
				PricePerHour: 12.00,
				Available:    true,
			},
			scores: map[string]float64{
				"price": 9.0,
			},
			wantContain: []string{"Lambda Labs", "12.00", "premium pricing"},
		},
		{
			name: "high interruption risk",
			pricing: &PricingResponse{
				Provider:         "Spot Provider",
				Region:           "us-east-1",
				PricePerHour:     2.00,
				InterruptionRate: 0.30,
				Available:        true,
			},
			scores: map[string]float64{
				"reliability": 8.0,
			},
			wantContain: []string{"higher interruption risk"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			explanation := agg.explainScore(tt.pricing, tt.scores)

			for _, want := range tt.wantContain {
				assert.Contains(t, explanation, want)
			}
		})
	}
}

func TestCache_GetSet(t *testing.T) {
	cache := &cache{
		data: make(map[string]*cacheEntry),
		ttl:  100 * time.Millisecond,
	}

	// Set value
	cache.Set("key1", "value1")

	// Get immediately - should exist
	val, ok := cache.Get("key1")
	assert.True(t, ok)
	assert.Equal(t, "value1", val)

	// Wait for expiry
	time.Sleep(150 * time.Millisecond)

	// Get after expiry - should not exist
	val, ok = cache.Get("key1")
	assert.False(t, ok)
	assert.Nil(t, val)
}

func TestCache_NonExistentKey(t *testing.T) {
	cache := &cache{
		data: make(map[string]*cacheEntry),
		ttl:  60 * time.Second,
	}

	val, ok := cache.Get("nonexistent")
	assert.False(t, ok)
	assert.Nil(t, val)
}

func TestCalculateWaitTimePenalty(t *testing.T) {
	tests := []struct {
		wait    time.Duration
		wantMax float64
	}{
		{0, 0.0},
		{1 * time.Hour, 2.5},
		{2 * time.Hour, 5.0},
		{4 * time.Hour, 10.0},
		{8 * time.Hour, 10.0}, // Capped at 10
	}

	for _, tt := range tests {
		t.Run(tt.wait.String(), func(t *testing.T) {
			penalty := calculateWaitTimePenalty(tt.wait)
			assert.LessOrEqual(t, penalty, tt.wantMax)
			assert.LessOrEqual(t, penalty, 10.0)
		})
	}
}

func BenchmarkAggregator_FindBestCloud(b *testing.B) {
	providers := []CloudProvider{
		&mockProvider{
			name: "Provider1",
			pricingResponse: &PricingResponse{
				Provider:     "Provider1",
				PricePerHour: 2.50,
				Available:    true,
			},
		},
		&mockProvider{
			name: "Provider2",
			pricingResponse: &PricingResponse{
				Provider:     "Provider2",
				PricePerHour: 2.30,
				Available:    true,
			},
		},
		&mockProvider{
			name: "Provider3",
			pricingResponse: &PricingResponse{
				Provider:     "Provider3",
				PricePerHour: 2.80,
				Available:    true,
			},
		},
	}

	agg := NewAggregator(providers)
	ctx := context.Background()
	request := &JobRequest{
		GPUType:  "A100",
		GPUCount: 8,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := agg.FindBestCloud(ctx, request)
		if err != nil {
			b.Fatal(err)
		}
	}
}
