package coreweave

import (
	"context"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestCoreWeaveProvider_Name(t *testing.T) {
	provider, err := NewProvider(context.Background(), "test-token", "default", "ORD1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Name() != "CoreWeave" {
		t.Errorf("Expected name 'CoreWeave', got '%s'", provider.Name())
	}
}

func TestCoreWeaveProvider_Type(t *testing.T) {
	provider, err := NewProvider(context.Background(), "test-token", "default", "ORD1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Type() != unified.ProviderTypeNeocloudOnDemand {
		t.Errorf("Expected type NeocloudOnDemand, got %v", provider.Type())
	}
}

func TestCoreWeaveProvider_GetPricing(t *testing.T) {
	provider, err := NewProvider(context.Background(), "test-token", "default", "ORD1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	tests := []struct {
		name        string
		gpuType     string
		gpuCount    int
		expectError bool
	}{
		{
			name:        "H100 8x",
			gpuType:     "H100",
			gpuCount:    8,
			expectError: false,
		},
		{
			name:        "A100 4x",
			gpuType:     "A100",
			gpuCount:    4,
			expectError: false,
		},
		{
			name:        "A40 1x",
			gpuType:     "A40",
			gpuCount:    1,
			expectError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &unified.PricingRequest{
				GPUType:       tt.gpuType,
				GPUCount:      tt.gpuCount,
				DurationHours: 24.0,
			}

			ctx := context.Background()
			resp, err := provider.GetPricing(ctx, req)

			if tt.expectError {
				if err == nil {
					t.Errorf("Expected error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			if resp.Provider != "CoreWeave" {
				t.Errorf("Expected provider 'CoreWeave', got '%s'", resp.Provider)
			}

			if resp.PricePerHour <= 0 {
				t.Errorf("Expected price > 0, got %f", resp.PricePerHour)
			}

			if resp.SpotPrice != 0 {
				t.Errorf("Expected spot price = 0 (no spot on CoreWeave), got %f", resp.SpotPrice)
			}
		})
	}
}

func TestCoreWeaveProvider_CheckAvailability(t *testing.T) {
	provider, err := NewProvider(context.Background(), "test-token", "default", "ORD1")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	req := &unified.AvailabilityRequest{
		GPUType:  "H100",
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

	if resp.Available && len(resp.AvailableRegions) == 0 {
		t.Errorf("Expected available regions when Available=true")
	}
}

func TestMapGPUType(t *testing.T) {
	provider, _ := NewProvider(context.Background(), "test-token", "default", "ORD1")

	tests := []struct {
		input    string
		expected string
	}{
		{"H100", "H100_NVLINK"},
		{"A100", "A100_NVLINK"},
		{"A40", "A40"},
		{"RTX_A6000", "RTX_A6000"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := provider.mapGPUType(tt.input)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}
