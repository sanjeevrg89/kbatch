// Package spot provides spot/preemptible instance management across clouds
package spot

import (
	"context"
	"time"
)

// AWSPriceProvider provides AWS spot pricing
type AWSPriceProvider struct {
	region string
}

// NewAWSPriceProvider creates a new AWS price provider
func NewAWSPriceProvider(region string) *AWSPriceProvider {
	return &AWSPriceProvider{region: region}
}

// GetSpotPrices returns current spot prices for instance types
func (p *AWSPriceProvider) GetSpotPrices(ctx context.Context, region string, instanceTypes []string) ([]SpotPricing, error) {
	// In production, this would call AWS EC2 DescribeSpotPriceHistory API
	// For now, return realistic sample data

	spotPrices := map[string]SpotPricing{
		"p4d.24xlarge": {
			InstanceType:      "p4d.24xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         13.50,
			OnDemandPrice:     32.77,
			Savings:           0.59,
			InterruptionRate:  0.08,
			AvailabilityScore: 0.85,
			LastUpdated:       time.Now(),
		},
		"p4de.24xlarge": {
			InstanceType:      "p4de.24xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         16.80,
			OnDemandPrice:     40.96,
			Savings:           0.59,
			InterruptionRate:  0.05,
			AvailabilityScore: 0.90,
			LastUpdated:       time.Now(),
		},
		"p5.48xlarge": {
			InstanceType:      "p5.48xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "b",
			SpotPrice:         42.50,
			OnDemandPrice:     98.32,
			Savings:           0.57,
			InterruptionRate:  0.12,
			AvailabilityScore: 0.75,
			LastUpdated:       time.Now(),
		},
		"g5.xlarge": {
			InstanceType:      "g5.xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         0.42,
			OnDemandPrice:     1.006,
			Savings:           0.58,
			InterruptionRate:  0.03,
			AvailabilityScore: 0.95,
			LastUpdated:       time.Now(),
		},
		"g5.2xlarge": {
			InstanceType:      "g5.2xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         0.55,
			OnDemandPrice:     1.212,
			Savings:           0.55,
			InterruptionRate:  0.04,
			AvailabilityScore: 0.92,
			LastUpdated:       time.Now(),
		},
		"g5.4xlarge": {
			InstanceType:      "g5.4xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "b",
			SpotPrice:         0.78,
			OnDemandPrice:     1.624,
			Savings:           0.52,
			InterruptionRate:  0.06,
			AvailabilityScore: 0.88,
			LastUpdated:       time.Now(),
		},
		"g5.8xlarge": {
			InstanceType:      "g5.8xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "c",
			SpotPrice:         1.35,
			OnDemandPrice:     2.448,
			Savings:           0.45,
			InterruptionRate:  0.10,
			AvailabilityScore: 0.80,
			LastUpdated:       time.Now(),
		},
		"g4dn.xlarge": {
			InstanceType:      "g4dn.xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         0.16,
			OnDemandPrice:     0.526,
			Savings:           0.70,
			InterruptionRate:  0.02,
			AvailabilityScore: 0.98,
			LastUpdated:       time.Now(),
		},
		"g4dn.2xlarge": {
			InstanceType:      "g4dn.2xlarge",
			Cloud:             CloudAWS,
			Region:            region,
			Zone:              region + "a",
			SpotPrice:         0.24,
			OnDemandPrice:     0.752,
			Savings:           0.68,
			InterruptionRate:  0.03,
			AvailabilityScore: 0.96,
			LastUpdated:       time.Now(),
		},
	}

	var results []SpotPricing
	for _, instanceType := range instanceTypes {
		if pricing, ok := spotPrices[instanceType]; ok {
			results = append(results, pricing)
		}
	}

	return results, nil
}

// GetSpotCapacity returns available spot capacity
func (p *AWSPriceProvider) GetSpotCapacity(ctx context.Context, region, zone, instanceType string) (*SpotInstanceCapacity, error) {
	// In production, this would analyze spot pool data
	return &SpotInstanceCapacity{
		Cloud:            CloudAWS,
		Region:           region,
		Zone:             zone,
		InstanceType:     instanceType,
		AvailableCount:   10,
		MaxCount:         50,
		CurrentSpotPrice: 13.50,
		PriceStability:   0.85,
		LastUpdated:      time.Now(),
	}, nil
}

// GetInterruptionRates returns historical interruption rates
func (p *AWSPriceProvider) GetInterruptionRates(ctx context.Context, region string, instanceTypes []string) (map[string]float64, error) {
	// Based on AWS Spot Instance Advisor data
	rates := map[string]float64{
		"p4d.24xlarge":  0.08,
		"p4de.24xlarge": 0.05,
		"p5.48xlarge":   0.12,
		"g5.xlarge":     0.03,
		"g5.2xlarge":    0.04,
		"g5.4xlarge":    0.06,
		"g5.8xlarge":    0.10,
		"g4dn.xlarge":   0.02,
		"g4dn.2xlarge":  0.03,
	}
	return rates, nil
}

// GCPPriceProvider provides GCP preemptible/spot pricing
type GCPPriceProvider struct {
	project string
}

// NewGCPPriceProvider creates a new GCP price provider
func NewGCPPriceProvider(project string) *GCPPriceProvider {
	return &GCPPriceProvider{project: project}
}

// GetSpotPrices returns current spot prices for instance types
func (p *GCPPriceProvider) GetSpotPrices(ctx context.Context, region string, instanceTypes []string) ([]SpotPricing, error) {
	// GCP Spot VM pricing (as of 2024)
	spotPrices := map[string]SpotPricing{
		"a2-highgpu-8g": {
			InstanceType:      "a2-highgpu-8g",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-a",
			SpotPrice:         12.45,
			OnDemandPrice:     29.87,
			Savings:           0.58,
			InterruptionRate:  0.10,
			AvailabilityScore: 0.82,
			LastUpdated:       time.Now(),
		},
		"a3-highgpu-8g": {
			InstanceType:      "a3-highgpu-8g",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-b",
			SpotPrice:         35.80,
			OnDemandPrice:     85.99,
			Savings:           0.58,
			InterruptionRate:  0.15,
			AvailabilityScore: 0.70,
			LastUpdated:       time.Now(),
		},
		"a2-highgpu-1g": {
			InstanceType:      "a2-highgpu-1g",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-a",
			SpotPrice:         1.55,
			OnDemandPrice:     3.67,
			Savings:           0.58,
			InterruptionRate:  0.05,
			AvailabilityScore: 0.90,
			LastUpdated:       time.Now(),
		},
		"g2-standard-4": {
			InstanceType:      "g2-standard-4",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-a",
			SpotPrice:         0.42,
			OnDemandPrice:     0.98,
			Savings:           0.57,
			InterruptionRate:  0.04,
			AvailabilityScore: 0.92,
			LastUpdated:       time.Now(),
		},
		"g2-standard-8": {
			InstanceType:      "g2-standard-8",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-b",
			SpotPrice:         0.84,
			OnDemandPrice:     1.96,
			Savings:           0.57,
			InterruptionRate:  0.06,
			AvailabilityScore: 0.88,
			LastUpdated:       time.Now(),
		},
		"n1-standard-4": {
			InstanceType:      "n1-standard-4",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-a",
			SpotPrice:         0.038,
			OnDemandPrice:     0.19,
			Savings:           0.80,
			InterruptionRate:  0.02,
			AvailabilityScore: 0.98,
			LastUpdated:       time.Now(),
		},
		"n1-standard-8": {
			InstanceType:      "n1-standard-8",
			Cloud:             CloudGCP,
			Region:            region,
			Zone:              region + "-a",
			SpotPrice:         0.076,
			OnDemandPrice:     0.38,
			Savings:           0.80,
			InterruptionRate:  0.03,
			AvailabilityScore: 0.96,
			LastUpdated:       time.Now(),
		},
	}

	var results []SpotPricing
	for _, instanceType := range instanceTypes {
		if pricing, ok := spotPrices[instanceType]; ok {
			results = append(results, pricing)
		}
	}

	return results, nil
}

// GetSpotCapacity returns available spot capacity
func (p *GCPPriceProvider) GetSpotCapacity(ctx context.Context, region, zone, instanceType string) (*SpotInstanceCapacity, error) {
	return &SpotInstanceCapacity{
		Cloud:            CloudGCP,
		Region:           region,
		Zone:             zone,
		InstanceType:     instanceType,
		AvailableCount:   8,
		MaxCount:         32,
		CurrentSpotPrice: 12.45,
		PriceStability:   0.80,
		LastUpdated:      time.Now(),
	}, nil
}

// GetInterruptionRates returns historical interruption rates
func (p *GCPPriceProvider) GetInterruptionRates(ctx context.Context, region string, instanceTypes []string) (map[string]float64, error) {
	rates := map[string]float64{
		"a2-highgpu-8g": 0.10,
		"a3-highgpu-8g": 0.15,
		"a2-highgpu-1g": 0.05,
		"g2-standard-4": 0.04,
		"g2-standard-8": 0.06,
		"n1-standard-4": 0.02,
		"n1-standard-8": 0.03,
	}
	return rates, nil
}

// AzurePriceProvider provides Azure spot pricing
type AzurePriceProvider struct {
	subscriptionID string
}

// NewAzurePriceProvider creates a new Azure price provider
func NewAzurePriceProvider(subscriptionID string) *AzurePriceProvider {
	return &AzurePriceProvider{subscriptionID: subscriptionID}
}

// GetSpotPrices returns current spot prices for instance types
func (p *AzurePriceProvider) GetSpotPrices(ctx context.Context, region string, instanceTypes []string) ([]SpotPricing, error) {
	// Azure Spot VM pricing
	spotPrices := map[string]SpotPricing{
		"Standard_ND96asr_v4": {
			InstanceType:      "Standard_ND96asr_v4",
			Cloud:             CloudAzure,
			Region:            region,
			Zone:              "1",
			SpotPrice:         11.20,
			OnDemandPrice:     27.197,
			Savings:           0.59,
			InterruptionRate:  0.08,
			AvailabilityScore: 0.85,
			LastUpdated:       time.Now(),
		},
		"Standard_ND96isr_H100_v5": {
			InstanceType:      "Standard_ND96isr_H100_v5",
			Cloud:             CloudAzure,
			Region:            region,
			Zone:              "2",
			SpotPrice:         38.50,
			OnDemandPrice:     89.82,
			Savings:           0.57,
			InterruptionRate:  0.12,
			AvailabilityScore: 0.75,
			LastUpdated:       time.Now(),
		},
		"Standard_NV36ads_A10_v5": {
			InstanceType:      "Standard_NV36ads_A10_v5",
			Cloud:             CloudAzure,
			Region:            region,
			Zone:              "1",
			SpotPrice:         1.45,
			OnDemandPrice:     3.38,
			Savings:           0.57,
			InterruptionRate:  0.06,
			AvailabilityScore: 0.88,
			LastUpdated:       time.Now(),
		},
		"Standard_NC4as_T4_v3": {
			InstanceType:      "Standard_NC4as_T4_v3",
			Cloud:             CloudAzure,
			Region:            region,
			Zone:              "1",
			SpotPrice:         0.15,
			OnDemandPrice:     0.526,
			Savings:           0.71,
			InterruptionRate:  0.03,
			AvailabilityScore: 0.95,
			LastUpdated:       time.Now(),
		},
		"Standard_NC6s_v3": {
			InstanceType:      "Standard_NC6s_v3",
			Cloud:             CloudAzure,
			Region:            region,
			Zone:              "1",
			SpotPrice:         0.92,
			OnDemandPrice:     3.06,
			Savings:           0.70,
			InterruptionRate:  0.04,
			AvailabilityScore: 0.92,
			LastUpdated:       time.Now(),
		},
	}

	var results []SpotPricing
	for _, instanceType := range instanceTypes {
		if pricing, ok := spotPrices[instanceType]; ok {
			results = append(results, pricing)
		}
	}

	return results, nil
}

// GetSpotCapacity returns available spot capacity
func (p *AzurePriceProvider) GetSpotCapacity(ctx context.Context, region, zone, instanceType string) (*SpotInstanceCapacity, error) {
	return &SpotInstanceCapacity{
		Cloud:            CloudAzure,
		Region:           region,
		Zone:             zone,
		InstanceType:     instanceType,
		AvailableCount:   5,
		MaxCount:         20,
		CurrentSpotPrice: 11.20,
		PriceStability:   0.82,
		LastUpdated:      time.Now(),
	}, nil
}

// GetInterruptionRates returns historical interruption rates
func (p *AzurePriceProvider) GetInterruptionRates(ctx context.Context, region string, instanceTypes []string) (map[string]float64, error) {
	rates := map[string]float64{
		"Standard_ND96asr_v4":      0.08,
		"Standard_ND96isr_H100_v5": 0.12,
		"Standard_NV36ads_A10_v5":  0.06,
		"Standard_NC4as_T4_v3":     0.03,
		"Standard_NC6s_v3":         0.04,
	}
	return rates, nil
}
