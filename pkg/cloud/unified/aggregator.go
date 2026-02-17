package unified

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

// Aggregator manages multiple cloud providers and routes jobs to the best one
type Aggregator struct {
	providers      []CloudProvider
	providerHealth map[string]*ProviderHealth
	healthMux      sync.RWMutex

	// Circuit breaker settings
	failureThreshold   int           // Failures before opening circuit
	circuitOpenTime    time.Duration // How long to keep circuit open

	// Cache settings
	pricingCache       *cache
	availabilityCache  *cache
}

// cache is a simple time-based cache
type cache struct {
	data      map[string]*cacheEntry
	ttl       time.Duration
	mu        sync.RWMutex
}

type cacheEntry struct {
	value     interface{}
	expiresAt time.Time
}

// NewAggregator creates a new cloud aggregator
func NewAggregator(providers []CloudProvider) *Aggregator {
	agg := &Aggregator{
		providers:        providers,
		providerHealth:   make(map[string]*ProviderHealth),
		failureThreshold: 3,
		circuitOpenTime:  60 * time.Second,
		pricingCache: &cache{
			data: make(map[string]*cacheEntry),
			ttl:  60 * time.Second,
		},
		availabilityCache: &cache{
			data: make(map[string]*cacheEntry),
			ttl:  30 * time.Second,
		},
	}

	// Initialize health tracking
	for _, p := range providers {
		agg.providerHealth[p.Name()] = &ProviderHealth{
			Provider:    p.Name(),
			Healthy:     true,
			LastSuccess: time.Now(),
		}
	}

	return agg
}

// FindBestCloud queries all providers and returns the optimal routing decision
func (a *Aggregator) FindBestCloud(ctx context.Context, req *JobRequest) (*RoutingDecision, error) {
	startTime := time.Now()

	// Set overall timeout of 500ms for all queries
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	// Convert JobRequest to PricingRequest
	pricingReq := &PricingRequest{
		GPUType:       req.GPUType,
		GPUCount:      req.GPUCount,
		CPUCores:      req.CPUCores,
		MemoryGB:      req.MemoryGB,
		DurationHours: req.DurationHours,
		Regions:       req.PreferredRegions,
		SpotOnly:      req.AllowSpot,
	}

	// Query all providers in parallel
	type result struct {
		provider CloudProvider
		pricing  *PricingResponse
		err      error
	}

	resultChan := make(chan result, len(a.providers))
	var wg sync.WaitGroup

	for _, provider := range a.providers {
		// Skip providers with open circuit breaker
		if !a.isProviderHealthy(provider.Name()) {
			continue
		}

		wg.Add(1)
		go func(p CloudProvider) {
			defer wg.Done()

			queryStart := time.Now()
			pricing, err := p.GetPricing(ctx, pricingReq)
			queryLatency := time.Since(queryStart)

			if err != nil {
				a.recordFailure(p.Name())
				resultChan <- result{provider: p, err: err}
				return
			}

			a.recordSuccess(p.Name(), queryLatency)
			pricing.Latency = queryLatency
			resultChan <- result{provider: p, pricing: pricing, err: nil}
		}(provider)
	}

	// Wait for all queries to complete
	go func() {
		wg.Wait()
		close(resultChan)
	}()

	// Collect results
	var results []result
	for r := range resultChan {
		if r.err == nil && r.pricing != nil {
			results = append(results, r)
		}
	}

	if len(results) == 0 {
		return nil, fmt.Errorf("no cloud providers available")
	}

	// Score each option
	type scoredOption struct {
		result
		score            float64
		priceScore       float64
		availabilityScore float64
		reliabilityScore  float64
		speedScore        float64
		reasoning         string
	}

	var options []scoredOption
	for _, r := range results {
		scores := a.calculateScores(r.pricing, req)
		totalScore := scores["total"]

		options = append(options, scoredOption{
			result:            r,
			score:             totalScore,
			priceScore:        scores["price"],
			availabilityScore: scores["availability"],
			reliabilityScore:  scores["reliability"],
			speedScore:        scores["speed"],
			reasoning:         a.explainScore(r.pricing, scores),
		})
	}

	// Sort by score (lower is better)
	sort.Slice(options, func(i, j int) bool {
		return options[i].score < options[j].score
	})

	// Build decision
	best := options[0]
	decision := &RoutingDecision{
		Provider:         best.provider.Name(),
		ProviderType:     best.provider.Type(),
		Region:           best.pricing.Region,
		InstanceType:     best.pricing.InstanceType,
		PricePerHour:     best.pricing.PricePerHour,
		EstimatedCost:    best.pricing.EstimatedCost,
		SpotInstance:     best.pricing.SpotPrice > 0,
		InterruptionRate: best.pricing.InterruptionRate,
		Score:            best.score,
		PriceScore:       best.priceScore,
		AvailabilityScore: best.availabilityScore,
		ReliabilityScore:  best.reliabilityScore,
		SpeedScore:        best.speedScore,
		Reasoning:        best.reasoning,
		DecisionTime:     time.Since(startTime),
		ProvidersQueried: len(results),
	}

	// Add alternatives (top 3 other options)
	for i := 1; i < len(options) && i < 4; i++ {
		alt := options[i]
		decision.Alternatives = append(decision.Alternatives, Alternative{
			Provider:     alt.provider.Name(),
			Region:       alt.pricing.Region,
			InstanceType: alt.pricing.InstanceType,
			PricePerHour: alt.pricing.PricePerHour,
			Score:        alt.score,
			Reasoning:    alt.reasoning,
		})
	}

	return decision, nil
}

// calculateScores computes weighted scores for each component
func (a *Aggregator) calculateScores(pricing *PricingResponse, req *JobRequest) map[string]float64 {
	scores := make(map[string]float64)

	// Price score (0-10 scale, normalized by $10/hour baseline)
	priceScore := (pricing.PricePerHour / 10.0) * 10.0
	if priceScore > 10 {
		priceScore = 10
	}
	scores["price"] = priceScore

	// Availability score (immediate = 0, 4+ hours wait = 10)
	availScore := 0.0
	if !pricing.Available {
		// Assume 2 hour wait if not available
		availScore = (2.0 / 4.0) * 10.0
	}
	scores["availability"] = availScore

	// Reliability score (interruption rate 0-1 mapped to 0-10)
	reliabilityScore := pricing.InterruptionRate * 10.0
	scores["reliability"] = reliabilityScore

	// Speed score (latency < 100ms = 0, > 500ms = 10)
	speedScore := (float64(pricing.Latency.Milliseconds()) / 500.0) * 10.0
	if speedScore > 10 {
		speedScore = 10
	}
	scores["speed"] = speedScore

	// Weighted total
	// Price: 50%, Availability: 25%, Reliability: 15%, Speed: 10%
	totalScore := (priceScore * 0.50) +
		(availScore * 0.25) +
		(reliabilityScore * 0.15) +
		(speedScore * 0.10)

	scores["total"] = totalScore

	return scores
}

// explainScore generates human-readable reasoning for a routing decision
func (a *Aggregator) explainScore(pricing *PricingResponse, scores map[string]float64) string {
	explanation := fmt.Sprintf("%s in %s: $%.2f/hr",
		pricing.Provider, pricing.Region, pricing.PricePerHour)

	// Add key factors
	factors := []string{}

	if scores["price"] < 3 {
		factors = append(factors, "excellent price")
	} else if scores["price"] > 7 {
		factors = append(factors, "premium pricing")
	}

	if pricing.Available {
		factors = append(factors, "immediate availability")
	} else {
		factors = append(factors, "limited availability")
	}

	if pricing.InterruptionRate < 0.05 {
		factors = append(factors, "very reliable")
	} else if pricing.InterruptionRate > 0.20 {
		factors = append(factors, "higher interruption risk")
	}

	if len(factors) > 0 {
		explanation += " (" + factors[0]
		for i := 1; i < len(factors); i++ {
			explanation += ", " + factors[i]
		}
		explanation += ")"
	}

	return explanation
}

// isProviderHealthy checks if a provider's circuit breaker is closed
func (a *Aggregator) isProviderHealthy(providerName string) bool {
	a.healthMux.RLock()
	defer a.healthMux.RUnlock()

	health, exists := a.providerHealth[providerName]
	if !exists {
		return true
	}

	// If circuit is open, check if enough time has passed
	if health.CircuitOpen {
		if time.Since(health.LastFailure) > a.circuitOpenTime {
			// Try half-open state
			return true
		}
		return false
	}

	return health.Healthy
}

// recordSuccess updates health metrics after a successful API call
func (a *Aggregator) recordSuccess(providerName string, latency time.Duration) {
	a.healthMux.Lock()
	defer a.healthMux.Unlock()

	health := a.providerHealth[providerName]
	health.LastSuccess = time.Now()
	health.FailureCount = 0
	health.Healthy = true
	health.CircuitOpen = false

	// Update average response time (exponential moving average)
	alpha := 0.3
	if health.AvgResponseTime == 0 {
		health.AvgResponseTime = latency
	} else {
		health.AvgResponseTime = time.Duration(
			(1-alpha)*float64(health.AvgResponseTime) + alpha*float64(latency),
		)
	}
}

// recordFailure updates health metrics after a failed API call
func (a *Aggregator) recordFailure(providerName string) {
	a.healthMux.Lock()
	defer a.healthMux.Unlock()

	health := a.providerHealth[providerName]
	health.LastFailure = time.Now()
	health.FailureCount++

	// Open circuit breaker after threshold failures
	if health.FailureCount >= a.failureThreshold {
		health.CircuitOpen = true
		health.Healthy = false
	}
}

// GetProviderHealth returns the current health status of all providers
func (a *Aggregator) GetProviderHealth() map[string]*ProviderHealth {
	a.healthMux.RLock()
	defer a.healthMux.RUnlock()

	// Return a copy
	healthCopy := make(map[string]*ProviderHealth)
	for k, v := range a.providerHealth {
		copy := *v
		healthCopy[k] = &copy
	}

	return healthCopy
}

// CompareAllProviders queries all providers and returns detailed comparison
func (a *Aggregator) CompareAllProviders(ctx context.Context, req *JobRequest) ([]ScoredResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	pricingReq := &PricingRequest{
		GPUType:       req.GPUType,
		GPUCount:      req.GPUCount,
		CPUCores:      req.CPUCores,
		MemoryGB:      req.MemoryGB,
		DurationHours: req.DurationHours,
		Regions:       req.PreferredRegions,
		SpotOnly:      req.AllowSpot,
	}

	type result struct {
		providerName string
		pricing      *PricingResponse
		err          error
	}

	resultChan := make(chan result, len(a.providers))
	var wg sync.WaitGroup

	for _, provider := range a.providers {
		wg.Add(1)
		go func(p CloudProvider) {
			defer wg.Done()

			pricing, err := p.GetPricing(ctx, pricingReq)
			resultChan <- result{
				providerName: p.Name(),
				pricing:      pricing,
				err:          err,
			}
		}(provider)
	}

	go func() {
		wg.Wait()
		close(resultChan)
	}()

	var results []ScoredResult
	for r := range resultChan {
		sr := ScoredResult{
			Provider: r.providerName,
			Error:    r.err,
		}

		if r.err == nil && r.pricing != nil {
			sr.Pricing = r.pricing
			scores := a.calculateScores(r.pricing, req)
			sr.Score = scores["total"]
			sr.PriceScore = scores["price"]
			sr.AvailabilityScore = scores["availability"]
			sr.ReliabilityScore = scores["reliability"]
			sr.SpeedScore = scores["speed"]
		}

		results = append(results, sr)
	}

	// Sort by score
	sort.Slice(results, func(i, j int) bool {
		if results[i].Error != nil {
			return false
		}
		if results[j].Error != nil {
			return true
		}
		return results[i].Score < results[j].Score
	})

	return results, nil
}

// ScoredResult represents a cloud provider option with scores
type ScoredResult struct {
	Provider          string
	Pricing           *PricingResponse
	Score             float64
	PriceScore        float64
	AvailabilityScore float64
	ReliabilityScore  float64
	SpeedScore        float64
	Error             error
}

// Cache helper methods
func (c *cache) Get(key string) (interface{}, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	entry, exists := c.data[key]
	if !exists {
		return nil, false
	}

	if time.Now().After(entry.expiresAt) {
		return nil, false
	}

	return entry.value, true
}

func (c *cache) Set(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[key] = &cacheEntry{
		value:     value,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// calculateWaitTimePenalty converts wait time to a score component
func calculateWaitTimePenalty(wait time.Duration) float64 {
	// 0 wait = 0 penalty
	// 4 hours wait = 10 penalty
	hours := wait.Hours()
	penalty := (hours / 4.0) * 10.0
	return math.Min(penalty, 10.0)
}
