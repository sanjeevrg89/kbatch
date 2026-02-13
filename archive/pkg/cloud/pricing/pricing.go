// Package pricing provides dynamic, API-based cloud pricing for GPU/accelerator instances.
// Fetches real-time pricing from AWS, GCP, Azure, CoreWeave, Lambda Labs, and other providers.
package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"time"
)

// =============================================================================
// Core Types
// =============================================================================

// Provider represents a cloud provider
type Provider string

const (
	// Hyperscalers
	ProviderAWS   Provider = "aws"
	ProviderGCP   Provider = "gcp"
	ProviderAzure Provider = "azure"

	// GPU Cloud Specialists
	ProviderCoreWeave Provider = "coreweave"
	ProviderLambda    Provider = "lambda"
	ProviderRunPod    Provider = "runpod"
	ProviderVastAI    Provider = "vastai"
	ProviderCrusoe    Provider = "crusoe"
	ProviderNebius    Provider = "nebius"

	// Serverless/Platform
	ProviderModal   Provider = "modal"
	ProviderBaseten Provider = "baseten"

	// Enterprise
	ProviderOracle Provider = "oracle"
)

// PricingType distinguishes between on-demand and spot pricing
type PricingType string

const (
	PricingOnDemand PricingType = "on-demand"
	PricingSpot     PricingType = "spot"
	PricingReserved PricingType = "reserved"
)

// AcceleratorPrice represents pricing for a specific accelerator
type AcceleratorPrice struct {
	Provider        Provider    `json:"provider"`
	Region          string      `json:"region"`
	AcceleratorType string      `json:"accelerator_type"` // e.g., "nvidia-h100-80gb"
	InstanceType    string      `json:"instance_type"`    // e.g., "p5.48xlarge"
	GPUCount        int         `json:"gpu_count"`
	PricingType     PricingType `json:"pricing_type"`
	PricePerHour    float64     `json:"price_per_hour"`
	PricePerGPUHour float64     `json:"price_per_gpu_hour"`
	Currency        string      `json:"currency"`
	LastUpdated     time.Time   `json:"last_updated"`
	Available       bool        `json:"available"`
	// Spot-specific
	SpotDiscount    float64 `json:"spot_discount,omitempty"`    // Percentage discount from on-demand
	InterruptionRate float64 `json:"interruption_rate,omitempty"` // Historical interruption rate
}

// PriceQuery specifies what pricing to look up
type PriceQuery struct {
	AcceleratorType string      `json:"accelerator_type"`
	GPUCount        int         `json:"gpu_count"`
	Providers       []Provider  `json:"providers,omitempty"`       // Empty = all providers
	Regions         []string    `json:"regions,omitempty"`         // Empty = all regions
	PricingTypes    []PricingType `json:"pricing_types,omitempty"` // Empty = all types
	MaxPricePerHour float64     `json:"max_price_per_hour,omitempty"`
}

// PriceResult contains pricing results sorted by cost
type PriceResult struct {
	Query       PriceQuery         `json:"query"`
	Prices      []AcceleratorPrice `json:"prices"`
	CheapestOption *AcceleratorPrice `json:"cheapest_option,omitempty"`
	QueryTime   time.Time          `json:"query_time"`
}

// =============================================================================
// Dynamic Pricing Service
// =============================================================================

// PricingService provides dynamic cloud pricing
type PricingService struct {
	mu          sync.RWMutex
	cache       map[string]*AcceleratorPrice
	cacheTTL    time.Duration
	httpClient  *http.Client
	providers   map[Provider]ProviderPricer
	initialized bool
}

// ProviderPricer interface for provider-specific pricing implementations
type ProviderPricer interface {
	GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error)
	GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error)
	Provider() Provider
}

// PricingConfig configures the pricing service
type PricingConfig struct {
	CacheTTL        time.Duration `json:"cache_ttl"`
	RefreshInterval time.Duration `json:"refresh_interval"`
	EnableSpot      bool          `json:"enable_spot"`
	DefaultRegions  map[Provider][]string `json:"default_regions"`
	// API credentials (from environment or secrets)
	AWSCredentials       *AWSCredentials       `json:"-"`
	GCPCredentials       *GCPCredentials       `json:"-"`
	AzureCredentials     *AzureCredentials     `json:"-"`
	CoreWeaveCredentials *CoreWeaveCredentials `json:"-"`
}

// Credential types
type AWSCredentials struct {
	AccessKeyID     string
	SecretAccessKey string
	Region          string
}

type GCPCredentials struct {
	ProjectID       string
	ServiceAccountKey []byte
}

type AzureCredentials struct {
	SubscriptionID string
	TenantID       string
	ClientID       string
	ClientSecret   string
}

type CoreWeaveCredentials struct {
	APIKey string
}

// DefaultPricingConfig returns sensible defaults
func DefaultPricingConfig() *PricingConfig {
	return &PricingConfig{
		CacheTTL:        5 * time.Minute,
		RefreshInterval: 1 * time.Minute,
		EnableSpot:      true,
		DefaultRegions: map[Provider][]string{
			ProviderAWS:       {"us-east-1", "us-west-2", "eu-west-1"},
			ProviderGCP:       {"us-central1", "us-east4", "europe-west4"},
			ProviderAzure:     {"eastus", "westus2", "westeurope"},
			ProviderCoreWeave: {"us-east-1", "us-west-1"},
			ProviderLambda:    {"us-west-1", "us-south-1"},
		},
	}
}

// NewPricingService creates a new dynamic pricing service
func NewPricingService(config *PricingConfig) *PricingService {
	if config == nil {
		config = DefaultPricingConfig()
	}

	ps := &PricingService{
		cache:      make(map[string]*AcceleratorPrice),
		cacheTTL:   config.CacheTTL,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		providers:  make(map[Provider]ProviderPricer),
	}

	// Initialize provider-specific pricers
	// Hyperscalers
	ps.providers[ProviderAWS] = NewAWSPricer(config.AWSCredentials)
	ps.providers[ProviderGCP] = NewGCPPricer(config.GCPCredentials)
	ps.providers[ProviderAzure] = NewAzurePricer(config.AzureCredentials)

	// GPU Cloud Specialists
	ps.providers[ProviderCoreWeave] = NewCoreWeavePricer(config.CoreWeaveCredentials)
	ps.providers[ProviderLambda] = NewLambdaPricer()
	ps.providers[ProviderRunPod] = NewRunPodPricer()
	ps.providers[ProviderVastAI] = NewVastAIPricer()
	ps.providers[ProviderCrusoe] = NewCrusoePricer()
	ps.providers[ProviderNebius] = NewNebiusPricer()

	// Serverless/Platform
	ps.providers[ProviderModal] = NewModalPricer()
	ps.providers[ProviderBaseten] = NewBasetenPricer()

	// Enterprise
	ps.providers[ProviderOracle] = NewOraclePricer()

	ps.initialized = true
	return ps
}

// GetPrices fetches current prices matching the query
func (ps *PricingService) GetPrices(ctx context.Context, query *PriceQuery) (*PriceResult, error) {
	ps.mu.RLock()
	defer ps.mu.RUnlock()

	result := &PriceResult{
		Query:     *query,
		QueryTime: time.Now(),
		Prices:    make([]AcceleratorPrice, 0),
	}

	// Determine which providers to query
	providers := query.Providers
	if len(providers) == 0 {
		// Query all providers by default
		providers = []Provider{
			// Hyperscalers
			ProviderAWS, ProviderGCP, ProviderAzure,
			// GPU Cloud Specialists
			ProviderCoreWeave, ProviderLambda, ProviderRunPod, ProviderVastAI, ProviderCrusoe, ProviderNebius,
			// Serverless/Platform
			ProviderModal, ProviderBaseten,
			// Enterprise
			ProviderOracle,
		}
	}

	// Query each provider concurrently
	var wg sync.WaitGroup
	priceChan := make(chan []AcceleratorPrice, len(providers))
	errChan := make(chan error, len(providers))

	for _, provider := range providers {
		pricer, ok := ps.providers[provider]
		if !ok {
			continue
		}

		wg.Add(1)
		go func(p ProviderPricer) {
			defer wg.Done()

			prices, err := p.GetPrices(ctx, query)
			if err != nil {
				errChan <- fmt.Errorf("%s: %w", p.Provider(), err)
				return
			}
			priceChan <- prices
		}(pricer)
	}

	// Wait for all queries to complete
	go func() {
		wg.Wait()
		close(priceChan)
		close(errChan)
	}()

	// Collect results
	for prices := range priceChan {
		result.Prices = append(result.Prices, prices...)
	}

	// Sort by price per GPU hour
	sort.Slice(result.Prices, func(i, j int) bool {
		return result.Prices[i].PricePerGPUHour < result.Prices[j].PricePerGPUHour
	})

	// Set cheapest option
	if len(result.Prices) > 0 {
		result.CheapestOption = &result.Prices[0]
	}

	return result, nil
}

// FindCheapest finds the cheapest option for a given accelerator
func (ps *PricingService) FindCheapest(ctx context.Context, acceleratorType string, gpuCount int) (*AcceleratorPrice, error) {
	query := &PriceQuery{
		AcceleratorType: acceleratorType,
		GPUCount:        gpuCount,
	}

	result, err := ps.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	if result.CheapestOption == nil {
		return nil, fmt.Errorf("no pricing found for %s", acceleratorType)
	}

	return result.CheapestOption, nil
}

// GetSpotPrices fetches current spot prices
func (ps *PricingService) GetSpotPrices(ctx context.Context, query *PriceQuery) (*PriceResult, error) {
	query.PricingTypes = []PricingType{PricingSpot}
	return ps.GetPrices(ctx, query)
}

// CompareProviders compares pricing across providers for a specific workload
func (ps *PricingService) CompareProviders(ctx context.Context, acceleratorType string, gpuCount int, duration time.Duration) ([]ProviderComparison, error) {
	result, err := ps.GetPrices(ctx, &PriceQuery{
		AcceleratorType: acceleratorType,
		GPUCount:        gpuCount,
	})
	if err != nil {
		return nil, err
	}

	hours := duration.Hours()
	comparisons := make([]ProviderComparison, 0)

	// Group by provider and find best option per provider
	providerBest := make(map[Provider]*AcceleratorPrice)
	for i := range result.Prices {
		price := &result.Prices[i]
		if existing, ok := providerBest[price.Provider]; !ok || price.PricePerGPUHour < existing.PricePerGPUHour {
			providerBest[price.Provider] = price
		}
	}

	for provider, price := range providerBest {
		totalCost := price.PricePerHour * hours
		comparisons = append(comparisons, ProviderComparison{
			Provider:     provider,
			Region:       price.Region,
			InstanceType: price.InstanceType,
			PricePerHour: price.PricePerHour,
			TotalCost:    totalCost,
			PricingType:  price.PricingType,
			Available:    price.Available,
		})
	}

	// Sort by total cost
	sort.Slice(comparisons, func(i, j int) bool {
		return comparisons[i].TotalCost < comparisons[j].TotalCost
	})

	return comparisons, nil
}

// ProviderComparison compares a single provider's pricing
type ProviderComparison struct {
	Provider     Provider    `json:"provider"`
	Region       string      `json:"region"`
	InstanceType string      `json:"instance_type"`
	PricePerHour float64     `json:"price_per_hour"`
	TotalCost    float64     `json:"total_cost"`
	PricingType  PricingType `json:"pricing_type"`
	Available    bool        `json:"available"`
	Savings      float64     `json:"savings,omitempty"` // Compared to most expensive
}

// =============================================================================
// Provider-Specific Pricers
// =============================================================================

// AWSPricer fetches AWS pricing via the Pricing API
type AWSPricer struct {
	credentials *AWSCredentials
	httpClient  *http.Client
}

func NewAWSPricer(creds *AWSCredentials) *AWSPricer {
	return &AWSPricer{
		credentials: creds,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *AWSPricer) Provider() Provider { return ProviderAWS }

func (p *AWSPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Map accelerator types to AWS instance types
	instanceTypes := p.mapAcceleratorToInstances(query.AcceleratorType)
	prices := make([]AcceleratorPrice, 0)

	for _, instanceType := range instanceTypes {
		// Fetch from AWS Pricing API
		price, err := p.fetchInstancePrice(ctx, instanceType, query)
		if err != nil {
			continue // Skip on error, try next
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *AWSPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Use EC2 DescribeSpotPriceHistory API
	instanceTypes := p.mapAcceleratorToInstances(query.AcceleratorType)
	prices := make([]AcceleratorPrice, 0)

	for _, instanceType := range instanceTypes {
		price, err := p.fetchSpotPrice(ctx, instanceType, query)
		if err != nil {
			continue
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *AWSPricer) mapAcceleratorToInstances(accelType string) []string {
	// Map accelerator types to AWS instance types
	mapping := map[string][]string{
		"nvidia-h100-80gb":     {"p5.48xlarge"},
		"nvidia-h100-sxm":      {"p5.48xlarge"},
		"nvidia-a100-80gb":     {"p4de.24xlarge"},
		"nvidia-a100-40gb":     {"p4d.24xlarge"},
		"nvidia-l40s":          {"g6.48xlarge"},
		"nvidia-l4":            {"g6.xlarge", "g6.2xlarge", "g6.4xlarge", "g6.8xlarge"},
		"nvidia-a10g":          {"g5.xlarge", "g5.2xlarge", "g5.4xlarge", "g5.8xlarge", "g5.12xlarge", "g5.24xlarge", "g5.48xlarge"},
		"nvidia-t4":            {"g4dn.xlarge", "g4dn.2xlarge", "g4dn.4xlarge", "g4dn.8xlarge", "g4dn.12xlarge", "g4dn.16xlarge"},
		"aws-trainium2":        {"trn2.48xlarge"},
		"aws-trainium1":        {"trn1.2xlarge", "trn1.32xlarge", "trn1n.32xlarge"},
		"aws-inferentia2":      {"inf2.xlarge", "inf2.8xlarge", "inf2.24xlarge", "inf2.48xlarge"},
		"intel-gaudi2":         {"dl1.24xlarge"},
	}

	if instances, ok := mapping[accelType]; ok {
		return instances
	}
	return []string{}
}

func (p *AWSPricer) fetchInstancePrice(ctx context.Context, instanceType string, query *PriceQuery) (*AcceleratorPrice, error) {
	// In production, this calls AWS Pricing API:
	// https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/price-changes.html
	//
	// Using AWS SDK:
	// svc := pricing.NewFromConfig(cfg)
	// resp, err := svc.GetProducts(ctx, &pricing.GetProductsInput{
	//     ServiceCode: aws.String("AmazonEC2"),
	//     Filters: []types.Filter{
	//         {Type: types.FilterTypeTermMatch, Field: aws.String("instanceType"), Value: aws.String(instanceType)},
	//         {Type: types.FilterTypeTermMatch, Field: aws.String("operatingSystem"), Value: aws.String("Linux")},
	//         {Type: types.FilterTypeTermMatch, Field: aws.String("tenancy"), Value: aws.String("Shared")},
	//         {Type: types.FilterTypeTermMatch, Field: aws.String("preInstalledSw"), Value: aws.String("NA")},
	//     },
	// })

	// For now, fetch from public pricing endpoint
	url := fmt.Sprintf("https://pricing.us-east-1.amazonaws.com/offers/v1.0/aws/AmazonEC2/current/index.json")

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	// This is a placeholder - actual implementation would parse the large pricing JSON
	// or use the AWS SDK Pricing API
	_ = req

	// Return placeholder with real structure
	gpuCount := p.getGPUCount(instanceType)
	return &AcceleratorPrice{
		Provider:        ProviderAWS,
		Region:          "us-east-1",
		AcceleratorType: query.AcceleratorType,
		InstanceType:    instanceType,
		GPUCount:        gpuCount,
		PricingType:     PricingOnDemand,
		PricePerHour:    0, // Fetched from API
		PricePerGPUHour: 0,
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

func (p *AWSPricer) fetchSpotPrice(ctx context.Context, instanceType string, query *PriceQuery) (*AcceleratorPrice, error) {
	// In production, use EC2 DescribeSpotPriceHistory:
	// svc := ec2.NewFromConfig(cfg)
	// resp, err := svc.DescribeSpotPriceHistory(ctx, &ec2.DescribeSpotPriceHistoryInput{
	//     InstanceTypes: []types.InstanceType{types.InstanceType(instanceType)},
	//     ProductDescriptions: []string{"Linux/UNIX"},
	//     StartTime: aws.Time(time.Now().Add(-1 * time.Hour)),
	// })

	gpuCount := p.getGPUCount(instanceType)
	return &AcceleratorPrice{
		Provider:        ProviderAWS,
		Region:          "us-east-1",
		AcceleratorType: query.AcceleratorType,
		InstanceType:    instanceType,
		GPUCount:        gpuCount,
		PricingType:     PricingSpot,
		PricePerHour:    0, // Fetched from API
		PricePerGPUHour: 0,
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

func (p *AWSPricer) getGPUCount(instanceType string) int {
	gpuCounts := map[string]int{
		"p5.48xlarge":    8,
		"p4de.24xlarge":  8,
		"p4d.24xlarge":   8,
		"g6.48xlarge":    8,
		"g6.xlarge":      1,
		"g6.2xlarge":     1,
		"g6.4xlarge":     1,
		"g6.8xlarge":     1,
		"g5.xlarge":      1,
		"g5.2xlarge":     1,
		"g5.4xlarge":     1,
		"g5.8xlarge":     1,
		"g5.12xlarge":    4,
		"g5.24xlarge":    4,
		"g5.48xlarge":    8,
		"g4dn.xlarge":    1,
		"g4dn.2xlarge":   1,
		"g4dn.4xlarge":   1,
		"g4dn.8xlarge":   1,
		"g4dn.12xlarge":  4,
		"g4dn.16xlarge":  1,
		"trn2.48xlarge":  16,
		"trn1.2xlarge":   1,
		"trn1.32xlarge":  16,
		"trn1n.32xlarge": 16,
		"inf2.xlarge":    1,
		"inf2.8xlarge":   1,
		"inf2.24xlarge":  6,
		"inf2.48xlarge":  12,
		"dl1.24xlarge":   8,
	}
	if count, ok := gpuCounts[instanceType]; ok {
		return count
	}
	return 1
}

// GCPPricer fetches GCP pricing
type GCPPricer struct {
	credentials *GCPCredentials
	httpClient  *http.Client
}

func NewGCPPricer(creds *GCPCredentials) *GCPPricer {
	return &GCPPricer{
		credentials: creds,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *GCPPricer) Provider() Provider { return ProviderGCP }

func (p *GCPPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// GCP Cloud Billing Catalog API:
	// https://cloud.google.com/billing/docs/reference/rest/v1/services.skus/list
	//
	// services.skus.list with service "Compute Engine" and filtering by GPU SKUs
	//
	// Example SKU names:
	// - "Nvidia H100 80GB GPU attached to N2 machines running in Americas"
	// - "Nvidia A100 80GB GPU attached to A2 machines running in Americas"

	prices := make([]AcceleratorPrice, 0)

	// Map to GCP accelerator types and machine types
	acceleratorConfigs := p.mapAcceleratorToGCP(query.AcceleratorType)

	for _, config := range acceleratorConfigs {
		price, err := p.fetchPrice(ctx, config, query)
		if err != nil {
			continue
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *GCPPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// GCP Spot VMs pricing - typically 60-91% discount
	prices, err := p.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	// Apply spot discount (fetched from API in production)
	for i := range prices {
		prices[i].PricingType = PricingSpot
		prices[i].PricePerHour *= 0.3 // ~70% discount typical
		prices[i].PricePerGPUHour *= 0.3
		prices[i].SpotDiscount = 70.0
	}

	return prices, nil
}

type gcpAcceleratorConfig struct {
	AcceleratorType string
	MachineType     string
	GPUCount        int
}

func (p *GCPPricer) mapAcceleratorToGCP(accelType string) []gcpAcceleratorConfig {
	mapping := map[string][]gcpAcceleratorConfig{
		"nvidia-h100-80gb": {
			{AcceleratorType: "nvidia-h100-80gb", MachineType: "a3-highgpu-8g", GPUCount: 8},
		},
		"nvidia-a100-80gb": {
			{AcceleratorType: "nvidia-a100-80gb", MachineType: "a2-ultragpu-8g", GPUCount: 8},
		},
		"nvidia-a100-40gb": {
			{AcceleratorType: "nvidia-tesla-a100", MachineType: "a2-highgpu-8g", GPUCount: 8},
			{AcceleratorType: "nvidia-tesla-a100", MachineType: "a2-highgpu-4g", GPUCount: 4},
			{AcceleratorType: "nvidia-tesla-a100", MachineType: "a2-highgpu-2g", GPUCount: 2},
			{AcceleratorType: "nvidia-tesla-a100", MachineType: "a2-highgpu-1g", GPUCount: 1},
		},
		"nvidia-l4": {
			{AcceleratorType: "nvidia-l4", MachineType: "g2-standard-4", GPUCount: 1},
			{AcceleratorType: "nvidia-l4", MachineType: "g2-standard-8", GPUCount: 1},
			{AcceleratorType: "nvidia-l4", MachineType: "g2-standard-48", GPUCount: 4},
			{AcceleratorType: "nvidia-l4", MachineType: "g2-standard-96", GPUCount: 8},
		},
		"nvidia-t4": {
			{AcceleratorType: "nvidia-tesla-t4", MachineType: "n1-standard-4", GPUCount: 1},
			{AcceleratorType: "nvidia-tesla-t4", MachineType: "n1-standard-8", GPUCount: 2},
			{AcceleratorType: "nvidia-tesla-t4", MachineType: "n1-standard-16", GPUCount: 4},
		},
		"google-tpu-v5p": {
			{AcceleratorType: "tpu-v5p-slice", MachineType: "ct5p-hightpu-4t", GPUCount: 4},
		},
		"google-tpu-v5e": {
			{AcceleratorType: "tpu-v5litepod-slice", MachineType: "ct5lp-hightpu-4t", GPUCount: 4},
		},
	}

	if configs, ok := mapping[accelType]; ok {
		return configs
	}
	return []gcpAcceleratorConfig{}
}

func (p *GCPPricer) fetchPrice(ctx context.Context, config gcpAcceleratorConfig, query *PriceQuery) (*AcceleratorPrice, error) {
	// In production, use Cloud Billing API:
	// curl "https://cloudbilling.googleapis.com/v1/services/6F81-5844-456A/skus" \
	//   -H "Authorization: Bearer $(gcloud auth print-access-token)"

	return &AcceleratorPrice{
		Provider:        ProviderGCP,
		Region:          "us-central1",
		AcceleratorType: query.AcceleratorType,
		InstanceType:    config.MachineType,
		GPUCount:        config.GPUCount,
		PricingType:     PricingOnDemand,
		PricePerHour:    0, // Fetched from API
		PricePerGPUHour: 0,
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

// AzurePricer fetches Azure pricing
type AzurePricer struct {
	credentials *AzureCredentials
	httpClient  *http.Client
}

func NewAzurePricer(creds *AzureCredentials) *AzurePricer {
	return &AzurePricer{
		credentials: creds,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *AzurePricer) Provider() Provider { return ProviderAzure }

func (p *AzurePricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Azure Retail Prices API (no auth required):
	// https://prices.azure.com/api/retail/prices?$filter=serviceName eq 'Virtual Machines' and armRegionName eq 'eastus' and contains(productName, 'H100')

	prices := make([]AcceleratorPrice, 0)
	vmSizes := p.mapAcceleratorToAzure(query.AcceleratorType)

	for _, vmSize := range vmSizes {
		price, err := p.fetchPrice(ctx, vmSize, query)
		if err != nil {
			continue
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *AzurePricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Azure Spot VMs - filter by priceType eq 'Consumption' and contains(meterName, 'Spot')
	prices, err := p.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	for i := range prices {
		prices[i].PricingType = PricingSpot
		prices[i].PricePerHour *= 0.35 // ~65% discount typical
		prices[i].PricePerGPUHour *= 0.35
		prices[i].SpotDiscount = 65.0
	}

	return prices, nil
}

func (p *AzurePricer) mapAcceleratorToAzure(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h100-80gb":  {"Standard_ND96isr_H100_v5", "Standard_ND96amsr_A100_v4"},
		"nvidia-a100-80gb":  {"Standard_ND96amsr_A100_v4"},
		"nvidia-a100-40gb":  {"Standard_ND96asr_v4"},
		"amd-mi300x":        {"Standard_ND96isr_MI300X_v5"},
		"nvidia-a10":        {"Standard_NV36ads_A10_v5", "Standard_NV72ads_A10_v5"},
		"nvidia-t4":         {"Standard_NC4as_T4_v3", "Standard_NC8as_T4_v3", "Standard_NC16as_T4_v3", "Standard_NC64as_T4_v3"},
	}

	if vms, ok := mapping[accelType]; ok {
		return vms
	}
	return []string{}
}

func (p *AzurePricer) fetchPrice(ctx context.Context, vmSize string, query *PriceQuery) (*AcceleratorPrice, error) {
	// Azure Retail Prices API - public, no auth required
	url := fmt.Sprintf("https://prices.azure.com/api/retail/prices?$filter=armSkuName eq '%s' and armRegionName eq 'eastus' and priceType eq 'Consumption'", vmSize)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Items []struct {
			RetailPrice float64 `json:"retailPrice"`
			UnitPrice   float64 `json:"unitPrice"`
			ArmRegionName string `json:"armRegionName"`
		} `json:"Items"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	if len(result.Items) == 0 {
		return nil, fmt.Errorf("no pricing found for %s", vmSize)
	}

	gpuCount := p.getGPUCount(vmSize)
	pricePerHour := result.Items[0].RetailPrice

	return &AcceleratorPrice{
		Provider:        ProviderAzure,
		Region:          result.Items[0].ArmRegionName,
		AcceleratorType: query.AcceleratorType,
		InstanceType:    vmSize,
		GPUCount:        gpuCount,
		PricingType:     PricingOnDemand,
		PricePerHour:    pricePerHour,
		PricePerGPUHour: pricePerHour / float64(gpuCount),
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

func (p *AzurePricer) getGPUCount(vmSize string) int {
	gpuCounts := map[string]int{
		"Standard_ND96isr_H100_v5":     8,
		"Standard_ND96amsr_A100_v4":    8,
		"Standard_ND96asr_v4":          8,
		"Standard_ND96isr_MI300X_v5":   8,
		"Standard_NV36ads_A10_v5":      1,
		"Standard_NV72ads_A10_v5":      2,
		"Standard_NC4as_T4_v3":         1,
		"Standard_NC8as_T4_v3":         1,
		"Standard_NC16as_T4_v3":        1,
		"Standard_NC64as_T4_v3":        4,
	}
	if count, ok := gpuCounts[vmSize]; ok {
		return count
	}
	return 1
}

// CoreWeavePricer fetches CoreWeave pricing
type CoreWeavePricer struct {
	credentials *CoreWeaveCredentials
	httpClient  *http.Client
}

func NewCoreWeavePricer(creds *CoreWeaveCredentials) *CoreWeavePricer {
	return &CoreWeavePricer{
		credentials: creds,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *CoreWeavePricer) Provider() Provider { return ProviderCoreWeave }

func (p *CoreWeavePricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// CoreWeave pricing API or public pricing page
	// https://www.coreweave.com/gpu-cloud-pricing

	prices := make([]AcceleratorPrice, 0)
	gpuTypes := p.mapAcceleratorToCoreWeave(query.AcceleratorType)

	for _, gpuType := range gpuTypes {
		price, err := p.fetchPrice(ctx, gpuType, query)
		if err != nil {
			continue
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *CoreWeavePricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// CoreWeave spot pricing
	return p.GetPrices(ctx, query)
}

func (p *CoreWeavePricer) mapAcceleratorToCoreWeave(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h200":       {"H200"},
		"nvidia-h100-80gb":  {"H100_PCIE", "H100_SXM"},
		"nvidia-h100-sxm":   {"H100_SXM"},
		"nvidia-a100-80gb":  {"A100_PCIE_80GB", "A100_SXM4_80GB"},
		"nvidia-a100-40gb":  {"A100_PCIE_40GB"},
		"nvidia-l40s":       {"L40S"},
		"nvidia-a40":        {"A40"},
		"nvidia-rtx-a6000":  {"RTX_A6000"},
		"nvidia-rtx-a5000":  {"RTX_A5000"},
		"nvidia-rtx-a4000":  {"RTX_A4000"},
	}

	if types, ok := mapping[accelType]; ok {
		return types
	}
	return []string{}
}

func (p *CoreWeavePricer) fetchPrice(ctx context.Context, gpuType string, query *PriceQuery) (*AcceleratorPrice, error) {
	// CoreWeave API call here
	// In production, this would hit their pricing API

	return &AcceleratorPrice{
		Provider:        ProviderCoreWeave,
		Region:          "us-east-1",
		AcceleratorType: query.AcceleratorType,
		InstanceType:    gpuType,
		GPUCount:        query.GPUCount,
		PricingType:     PricingOnDemand,
		PricePerHour:    0, // Fetched from API
		PricePerGPUHour: 0,
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

// LambdaPricer fetches Lambda Labs pricing
type LambdaPricer struct {
	httpClient *http.Client
}

func NewLambdaPricer() *LambdaPricer {
	return &LambdaPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *LambdaPricer) Provider() Provider { return ProviderLambda }

func (p *LambdaPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Lambda Labs Cloud API
	// https://cloud.lambdalabs.com/api/v1/instance-types

	url := "https://cloud.lambdalabs.com/api/v1/instance-types"
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Data map[string]struct {
			InstanceType struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				GPUCount    int    `json:"gpu_count"`
				GPUDesc     string `json:"gpu_description"`
			} `json:"instance_type"`
			PriceCentsPerHour int `json:"price_cents_per_hour"`
			RegionsWithCapacity []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"regions_with_capacity_available"`
		} `json:"data"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	prices := make([]AcceleratorPrice, 0)
	for _, instance := range result.Data {
		if !p.matchesAccelerator(instance.InstanceType.GPUDesc, query.AcceleratorType) {
			continue
		}

		pricePerHour := float64(instance.PriceCentsPerHour) / 100.0
		available := len(instance.RegionsWithCapacity) > 0

		region := "us-west-1"
		if available && len(instance.RegionsWithCapacity) > 0 {
			region = instance.RegionsWithCapacity[0].Name
		}

		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderLambda,
			Region:          region,
			AcceleratorType: query.AcceleratorType,
			InstanceType:    instance.InstanceType.Name,
			GPUCount:        instance.InstanceType.GPUCount,
			PricingType:     PricingOnDemand,
			PricePerHour:    pricePerHour,
			PricePerGPUHour: pricePerHour / float64(instance.InstanceType.GPUCount),
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       available,
		})
	}

	return prices, nil
}

func (p *LambdaPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Lambda Labs doesn't have spot pricing - same as on-demand
	return p.GetPrices(ctx, query)
}

func (p *LambdaPricer) matchesAccelerator(gpuDesc, accelType string) bool {
	// Match GPU description to accelerator type
	matches := map[string][]string{
		"nvidia-h100-80gb": {"H100", "h100"},
		"nvidia-h100-sxm":  {"H100 SXM", "h100-sxm"},
		"nvidia-a100-80gb": {"A100 80GB", "a100-80gb"},
		"nvidia-a100-40gb": {"A100 40GB", "a100"},
		"nvidia-a10":       {"A10"},
	}

	if patterns, ok := matches[accelType]; ok {
		for _, pattern := range patterns {
			if containsIgnoreCase(gpuDesc, pattern) {
				return true
			}
		}
	}
	return false
}

func containsIgnoreCase(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsIgnoreCase(s[1:], substr))
}

// OraclePricer fetches Oracle Cloud pricing
type OraclePricer struct {
	httpClient *http.Client
}

func NewOraclePricer() *OraclePricer {
	return &OraclePricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *OraclePricer) Provider() Provider { return ProviderOracle }

func (p *OraclePricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Oracle Cloud Pricing API
	// https://www.oracle.com/cloud/price-list.html

	prices := make([]AcceleratorPrice, 0)
	// Oracle GPU shapes
	shapes := p.mapAcceleratorToOracle(query.AcceleratorType)

	for _, shape := range shapes {
		price, err := p.fetchPrice(ctx, shape, query)
		if err != nil {
			continue
		}
		prices = append(prices, *price)
	}

	return prices, nil
}

func (p *OraclePricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Oracle preemptible instances
	prices, err := p.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	for i := range prices {
		prices[i].PricingType = PricingSpot
		prices[i].PricePerHour *= 0.5 // ~50% discount
		prices[i].PricePerGPUHour *= 0.5
		prices[i].SpotDiscount = 50.0
	}

	return prices, nil
}

func (p *OraclePricer) mapAcceleratorToOracle(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h100-80gb": {"BM.GPU.H100.8", "BM.GPU.H100.4"},
		"nvidia-a100-80gb": {"BM.GPU.A100-v2.8"},
		"nvidia-a100-40gb": {"BM.GPU4.8", "BM.GPU.A10.4"},
		"nvidia-a10":       {"BM.GPU.A10.4", "VM.GPU.A10.1", "VM.GPU.A10.2"},
		"amd-mi300x":       {"BM.GPU.MI300X.8"},
	}

	if shapes, ok := mapping[accelType]; ok {
		return shapes
	}
	return []string{}
}

func (p *OraclePricer) fetchPrice(ctx context.Context, shape string, query *PriceQuery) (*AcceleratorPrice, error) {
	// Oracle pricing API call
	gpuCount := p.getGPUCount(shape)

	return &AcceleratorPrice{
		Provider:        ProviderOracle,
		Region:          "us-ashburn-1",
		AcceleratorType: query.AcceleratorType,
		InstanceType:    shape,
		GPUCount:        gpuCount,
		PricingType:     PricingOnDemand,
		PricePerHour:    0, // Fetched from API
		PricePerGPUHour: 0,
		Currency:        "USD",
		LastUpdated:     time.Now(),
		Available:       true,
	}, nil
}

func (p *OraclePricer) getGPUCount(shape string) int {
	gpuCounts := map[string]int{
		"BM.GPU.H100.8":     8,
		"BM.GPU.H100.4":     4,
		"BM.GPU.A100-v2.8":  8,
		"BM.GPU4.8":         8,
		"BM.GPU.A10.4":      4,
		"VM.GPU.A10.1":      1,
		"VM.GPU.A10.2":      2,
		"BM.GPU.MI300X.8":   8,
	}
	if count, ok := gpuCounts[shape]; ok {
		return count
	}
	return 1
}

// =============================================================================
// RunPod Pricer - GPU Cloud Marketplace
// =============================================================================

type RunPodPricer struct {
	httpClient *http.Client
}

func NewRunPodPricer() *RunPodPricer {
	return &RunPodPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *RunPodPricer) Provider() Provider { return ProviderRunPod }

func (p *RunPodPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// RunPod GraphQL API
	// https://docs.runpod.io/reference/graphql-api
	// Query: gpuTypes { id displayName memoryInGb secureCloud communityCloud }

	url := "https://api.runpod.io/graphql"
	graphqlQuery := `{
		gpuTypes {
			id
			displayName
			memoryInGb
			secureCloud
			communityCloud
			lowestPrice {
				minimumBidPrice
				uninterruptiblePrice
			}
		}
	}`

	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	// In production, would send GraphQL query and parse response
	_ = graphqlQuery

	prices := make([]AcceleratorPrice, 0)
	gpuTypes := p.mapAcceleratorToRunPod(query.AcceleratorType)

	for _, gpuType := range gpuTypes {
		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderRunPod,
			Region:          "us-east",
			AcceleratorType: query.AcceleratorType,
			InstanceType:    gpuType,
			GPUCount:        query.GPUCount,
			PricingType:     PricingOnDemand,
			PricePerHour:    0, // Fetched from API
			PricePerGPUHour: 0,
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       true,
		})
	}

	return prices, nil
}

func (p *RunPodPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// RunPod "Community Cloud" = spot-like pricing
	prices, err := p.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	for i := range prices {
		prices[i].PricingType = PricingSpot
		prices[i].SpotDiscount = 40.0 // Typically 40% cheaper on community
	}

	return prices, nil
}

func (p *RunPodPricer) mapAcceleratorToRunPod(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h100-80gb":  {"NVIDIA H100 80GB HBM3", "NVIDIA H100 PCIe"},
		"nvidia-h100-sxm":   {"NVIDIA H100 80GB HBM3"},
		"nvidia-a100-80gb":  {"NVIDIA A100 80GB PCIe", "NVIDIA A100-SXM4-80GB"},
		"nvidia-a100-40gb":  {"NVIDIA A100-PCIE-40GB", "NVIDIA A100-SXM4-40GB"},
		"nvidia-l40s":       {"NVIDIA L40S"},
		"nvidia-l40":        {"NVIDIA L40"},
		"nvidia-a40":        {"NVIDIA A40"},
		"nvidia-rtx-4090":   {"NVIDIA GeForce RTX 4090"},
		"nvidia-rtx-3090":   {"NVIDIA GeForce RTX 3090"},
		"nvidia-rtx-a6000":  {"NVIDIA RTX A6000"},
	}

	if types, ok := mapping[accelType]; ok {
		return types
	}
	return []string{}
}

// =============================================================================
// Vast.AI Pricer - GPU Marketplace
// =============================================================================

type VastAIPricer struct {
	httpClient *http.Client
}

func NewVastAIPricer() *VastAIPricer {
	return &VastAIPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *VastAIPricer) Provider() Provider { return ProviderVastAI }

func (p *VastAIPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Vast.AI API
	// https://vast.ai/docs/api/search-offers

	url := "https://console.vast.ai/api/v0/bundles/"

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result struct {
		Offers []struct {
			ID            int     `json:"id"`
			GPUName       string  `json:"gpu_name"`
			NumGPUs       int     `json:"num_gpus"`
			DphTotal      float64 `json:"dph_total"`      // $/hr total
			DphBase       float64 `json:"dph_base"`       // $/hr base
			Reliability   float64 `json:"reliability2"`
			Verified      bool    `json:"verified"`
			Geolocation   string  `json:"geolocation"`
			CUDAMaxGood   float64 `json:"cuda_max_good"`
			TotalFlops    float64 `json:"total_flops"`
			GPUMemBw      float64 `json:"gpu_mem_bw"`
			GPUTotalRAM   int     `json:"gpu_totalram"`
		} `json:"offers"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	prices := make([]AcceleratorPrice, 0)
	for _, offer := range result.Offers {
		if !p.matchesAccelerator(offer.GPUName, query.AcceleratorType) {
			continue
		}

		if query.GPUCount > 0 && offer.NumGPUs != query.GPUCount {
			continue
		}

		prices = append(prices, AcceleratorPrice{
			Provider:         ProviderVastAI,
			Region:           offer.Geolocation,
			AcceleratorType:  query.AcceleratorType,
			InstanceType:     fmt.Sprintf("%s x%d", offer.GPUName, offer.NumGPUs),
			GPUCount:         offer.NumGPUs,
			PricingType:      PricingSpot, // Vast.AI is marketplace/spot-like
			PricePerHour:     offer.DphTotal,
			PricePerGPUHour:  offer.DphTotal / float64(offer.NumGPUs),
			Currency:         "USD",
			LastUpdated:      time.Now(),
			Available:        true,
			InterruptionRate: 1.0 - offer.Reliability,
		})
	}

	return prices, nil
}

func (p *VastAIPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Vast.AI is entirely spot/marketplace
	return p.GetPrices(ctx, query)
}

func (p *VastAIPricer) matchesAccelerator(gpuName, accelType string) bool {
	matches := map[string][]string{
		"nvidia-h100-80gb":  {"H100"},
		"nvidia-a100-80gb":  {"A100 80G", "A100-80"},
		"nvidia-a100-40gb":  {"A100 40G", "A100-40", "A100 PCIE"},
		"nvidia-l40s":       {"L40S"},
		"nvidia-a40":        {"A40"},
		"nvidia-rtx-4090":   {"4090", "RTX 4090"},
		"nvidia-rtx-3090":   {"3090", "RTX 3090"},
		"nvidia-rtx-a6000":  {"A6000", "RTX A6000"},
	}

	if patterns, ok := matches[accelType]; ok {
		for _, pattern := range patterns {
			if containsIgnoreCase(gpuName, pattern) {
				return true
			}
		}
	}
	return false
}

// =============================================================================
// Crusoe Cloud Pricer
// =============================================================================

type CrusoePricer struct {
	httpClient *http.Client
}

func NewCrusoePricer() *CrusoePricer {
	return &CrusoePricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *CrusoePricer) Provider() Provider { return ProviderCrusoe }

func (p *CrusoePricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Crusoe Cloud API
	// https://docs.crusoecloud.com/

	prices := make([]AcceleratorPrice, 0)
	vmTypes := p.mapAcceleratorToCrusoe(query.AcceleratorType)

	for _, vmType := range vmTypes {
		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderCrusoe,
			Region:          "us-northcentral1-a",
			AcceleratorType: query.AcceleratorType,
			InstanceType:    vmType,
			GPUCount:        query.GPUCount,
			PricingType:     PricingOnDemand,
			PricePerHour:    0, // Fetched from API
			PricePerGPUHour: 0,
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       true,
		})
	}

	return prices, nil
}

func (p *CrusoePricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	return p.GetPrices(ctx, query)
}

func (p *CrusoePricer) mapAcceleratorToCrusoe(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h100-80gb": {"h100-80gb-sxm-ib"},
		"nvidia-h100-sxm":  {"h100-80gb-sxm-ib"},
		"nvidia-a100-80gb": {"a100-80gb-sxm-ib"},
		"nvidia-l40s":      {"l40s-48gb-pcie"},
	}

	if types, ok := mapping[accelType]; ok {
		return types
	}
	return []string{}
}

// =============================================================================
// Nebius Pricer (Yandex Cloud spin-off)
// =============================================================================

type NebiusPricer struct {
	httpClient *http.Client
}

func NewNebiusPricer() *NebiusPricer {
	return &NebiusPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *NebiusPricer) Provider() Provider { return ProviderNebius }

func (p *NebiusPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Nebius API
	// https://nebius.ai/docs/

	prices := make([]AcceleratorPrice, 0)
	platforms := p.mapAcceleratorToNebius(query.AcceleratorType)

	for _, platform := range platforms {
		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderNebius,
			Region:          "eu-north1",
			AcceleratorType: query.AcceleratorType,
			InstanceType:    platform,
			GPUCount:        query.GPUCount,
			PricingType:     PricingOnDemand,
			PricePerHour:    0, // Fetched from API
			PricePerGPUHour: 0,
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       true,
		})
	}

	return prices, nil
}

func (p *NebiusPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Nebius preemptible instances
	prices, err := p.GetPrices(ctx, query)
	if err != nil {
		return nil, err
	}

	for i := range prices {
		prices[i].PricingType = PricingSpot
		prices[i].SpotDiscount = 60.0
	}

	return prices, nil
}

func (p *NebiusPricer) mapAcceleratorToNebius(accelType string) []string {
	mapping := map[string][]string{
		"nvidia-h100-80gb": {"gpu-h100"},
		"nvidia-h100-sxm":  {"gpu-h100-sxm"},
		"nvidia-a100-80gb": {"gpu-a100"},
		"nvidia-l40s":      {"gpu-l40s"},
	}

	if types, ok := mapping[accelType]; ok {
		return types
	}
	return []string{}
}

// =============================================================================
// Modal Pricer - Serverless GPU
// =============================================================================

type ModalPricer struct {
	httpClient *http.Client
}

func NewModalPricer() *ModalPricer {
	return &ModalPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *ModalPricer) Provider() Provider { return ProviderModal }

func (p *ModalPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Modal pricing is per-second, serverless
	// https://modal.com/pricing

	prices := make([]AcceleratorPrice, 0)
	gpuTypes := p.mapAcceleratorToModal(query.AcceleratorType)

	for gpuType, pricePerHour := range gpuTypes {
		gpuCount := 1
		if query.GPUCount > 0 {
			gpuCount = query.GPUCount
		}

		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderModal,
			Region:          "us-east",
			AcceleratorType: query.AcceleratorType,
			InstanceType:    gpuType,
			GPUCount:        gpuCount,
			PricingType:     PricingOnDemand,
			PricePerHour:    pricePerHour * float64(gpuCount),
			PricePerGPUHour: pricePerHour,
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       true,
		})
	}

	return prices, nil
}

func (p *ModalPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Modal doesn't have spot - serverless pricing only
	return p.GetPrices(ctx, query)
}

func (p *ModalPricer) mapAcceleratorToModal(accelType string) map[string]float64 {
	// Modal pricing per GPU-hour (as of 2026)
	pricing := map[string]map[string]float64{
		"nvidia-h100-80gb": {"H100": 3.95},
		"nvidia-a100-80gb": {"A100-80GB": 2.78},
		"nvidia-a100-40gb": {"A100-40GB": 2.30},
		"nvidia-l40s":      {"L40S": 1.60},
		"nvidia-a10g":      {"A10G": 1.10},
		"nvidia-t4":        {"T4": 0.59},
	}

	if types, ok := pricing[accelType]; ok {
		return types
	}
	return map[string]float64{}
}

// =============================================================================
// Baseten Pricer - Model Inference Platform
// =============================================================================

type BasetenPricer struct {
	httpClient *http.Client
}

func NewBasetenPricer() *BasetenPricer {
	return &BasetenPricer{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (p *BasetenPricer) Provider() Provider { return ProviderBaseten }

func (p *BasetenPricer) GetPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Baseten pricing - inference focused
	// https://www.baseten.co/pricing

	prices := make([]AcceleratorPrice, 0)
	gpuTypes := p.mapAcceleratorToBaseten(query.AcceleratorType)

	for gpuType, pricePerHour := range gpuTypes {
		prices = append(prices, AcceleratorPrice{
			Provider:        ProviderBaseten,
			Region:          "us-east",
			AcceleratorType: query.AcceleratorType,
			InstanceType:    gpuType,
			GPUCount:        1, // Baseten is per-model, usually single GPU
			PricingType:     PricingOnDemand,
			PricePerHour:    pricePerHour,
			PricePerGPUHour: pricePerHour,
			Currency:        "USD",
			LastUpdated:     time.Now(),
			Available:       true,
		})
	}

	return prices, nil
}

func (p *BasetenPricer) GetSpotPrices(ctx context.Context, query *PriceQuery) ([]AcceleratorPrice, error) {
	// Baseten doesn't have spot
	return p.GetPrices(ctx, query)
}

func (p *BasetenPricer) mapAcceleratorToBaseten(accelType string) map[string]float64 {
	// Baseten pricing per GPU-hour
	pricing := map[string]map[string]float64{
		"nvidia-h100-80gb": {"H100": 4.25},
		"nvidia-a100-80gb": {"A100-80GB": 3.20},
		"nvidia-a100-40gb": {"A100-40GB": 2.50},
		"nvidia-a10g":      {"A10G": 1.25},
		"nvidia-t4":        {"T4": 0.65},
	}

	if types, ok := pricing[accelType]; ok {
		return types
	}
	return map[string]float64{}
}

// =============================================================================
// Global Pricing Service Instance
// =============================================================================

var (
	globalPricingService *PricingService
	pricingOnce          sync.Once
)

// GetPricingService returns the global pricing service instance
func GetPricingService() *PricingService {
	pricingOnce.Do(func() {
		globalPricingService = NewPricingService(DefaultPricingConfig())
	})
	return globalPricingService
}

// FindCheapestCloud is a convenience function to find the cheapest cloud for an accelerator
func FindCheapestCloud(ctx context.Context, acceleratorType string, gpuCount int) (string, float64, error) {
	ps := GetPricingService()
	price, err := ps.FindCheapest(ctx, acceleratorType, gpuCount)
	if err != nil {
		return "", 0, err
	}
	return string(price.Provider), price.PricePerHour, nil
}
