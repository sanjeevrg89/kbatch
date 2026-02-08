package crusoe

import (
	"context"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestCrusoeProvider_Name(t *testing.T) {
	provider, err := NewProvider("test-api-key", "test-project")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Name() != "Crusoe Cloud" {
		t.Errorf("Expected name 'Crusoe Cloud', got '%s'", provider.Name())
	}
}

func TestCrusoeProvider_Type(t *testing.T) {
	provider, err := NewProvider("test-api-key", "test-project")
	if err != nil {
		t.Fatalf("Failed to create provider: %v", err)
	}

	if provider.Type() != unified.ProviderTypeNeocloudOnDemand {
		t.Errorf("Expected type NeocloudOnDemand, got %v", provider.Type())
	}
}

func TestCrusoeProvider_GetPricing(t *testing.T) {
	provider, err := NewProvider("test-api-key", "test-project")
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

			if resp.Provider != "Crusoe Cloud" {
				t.Errorf("Expected provider 'Crusoe Cloud', got '%s'", resp.Provider)
			}

			if resp.PricePerHour <= 0 {
				t.Errorf("Expected price > 0, got %f", resp.PricePerHour)
			}

			if resp.SpotPrice != 0 {
				t.Errorf("Expected spot price = 0 (no spot on Crusoe), got %f", resp.SpotPrice)
			}

			if resp.InterruptionRate != 0 {
				t.Errorf("Expected interruption rate = 0, got %f", resp.InterruptionRate)
			}
		})
	}
}

func TestCrusoeProvider_CheckAvailability(t *testing.T) {
	provider, err := NewProvider("test-api-key", "test-project")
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

func TestFindBestConfig(t *testing.T) {
	provider, _ := NewProvider("test-api-key", "test-project")

	tests := []struct {
		name           string
		gpuType        string
		gpuCount       int
		expectedConfig string
	}{
		{
			name:           "H100 8x",
			gpuType:        "H100",
			gpuCount:       8,
			expectedConfig: "h100.8x",
		},
		{
			name:           "A100 4x",
			gpuType:        "A100",
			gpuCount:       4,
			expectedConfig: "a100.4x",
		},
		{
			name:           "A40 1x",
			gpuType:        "A40",
			gpuCount:       1,
			expectedConfig: "a40.1x",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &unified.PricingRequest{
				GPUType:  tt.gpuType,
				GPUCount: tt.gpuCount,
			}

			config := provider.findBestConfig(req)
			if config != tt.expectedConfig {
				t.Errorf("Expected config '%s', got '%s'", tt.expectedConfig, config)
			}
		})
	}
}

func TestCrusoeProvider_RequiresAPIKey(t *testing.T) {
	_, err := NewProvider("", "test-project")
	if err == nil {
		t.Errorf("Expected error when API key is empty, got nil")
	}
}
