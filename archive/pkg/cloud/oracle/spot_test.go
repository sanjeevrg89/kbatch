//go:build ignore

package oracle

import (
	"context"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestOracleSpotProvider_Name(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Name() != "Oracle Cloud" {
		t.Errorf("Expected name 'Oracle Cloud', got '%s'", provider.Name())
	}
}

func TestOracleSpotProvider_Type(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Type() != unified.ProviderTypeHyperscalerSpot {
		t.Errorf("Expected type HyperscalerSpot, got %v", provider.Type())
	}
}

func TestOracleSpotProvider_GetPricing(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	req := &unified.PricingRequest{
		GPUType:       "A100",
		GPUCount:      8,
		DurationHours: 12.0,
		SpotOnly:      true,
	}

	ctx := context.Background()
	resp, err := provider.GetPricing(ctx, req)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if resp.Provider != "Oracle Cloud" {
		t.Errorf("Expected provider 'Oracle Cloud', got '%s'", resp.Provider)
	}

	if resp.SpotPrice == 0 {
		t.Errorf("Expected spot price > 0, got 0")
	}
}

func TestOracleSpotProvider_CheckAvailability(t *testing.T) {
	provider, err := NewSpotProvider(context.Background(), "test-compartment", "us-ashburn-1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	req := &unified.AvailabilityRequest{
		GPUType:  "A100",
		GPUCount: 8,
	}

	ctx := context.Background()
	resp, err := provider.CheckAvailability(ctx, req)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if resp.Message == "" {
		t.Errorf("Expected non-empty message")
	}
}
