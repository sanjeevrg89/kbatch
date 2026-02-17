package lambda

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

func TestUnifiedProvider_Name(t *testing.T) {
	provider := NewUnifiedProvider("test-api-key")
	assert.Equal(t, "Lambda Labs", provider.Name())
}

func TestUnifiedProvider_Type(t *testing.T) {
	provider := NewUnifiedProvider("test-api-key")
	assert.Equal(t, unified.ProviderTypeNeocloudOnDemand, provider.Type())
}

func TestUnifiedProvider_GetPricing(t *testing.T) {
	tests := []struct {
		name        string
		request     *unified.PricingRequest
		wantPrice   float64
		wantError   bool
		checkFields func(*testing.T, *unified.PricingResponse)
	}{
		{
			name: "H100 single GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "H100",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantPrice: 2.49,
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "Lambda Labs", resp.Provider)
				assert.Equal(t, 2.49, resp.EstimatedCost)
				assert.Equal(t, 0.0, resp.SpotPrice) // No spot pricing
				assert.Equal(t, 0.0, resp.InterruptionRate)
			},
		},
		{
			name: "H100 8x GPU pricing",
			request: &unified.PricingRequest{
				GPUType:       "H100",
				GPUCount:      8,
				DurationHours: 2.0,
			},
			wantPrice: 19.92, // 2.49 * 8
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, 39.84, resp.EstimatedCost) // 19.92 * 2
				assert.Contains(t, resp.InstanceType, "8x")
			},
		},
		{
			name: "A100 pricing",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      4,
				DurationHours: 1.0,
			},
			wantPrice: 5.16, // 1.29 * 4
			wantError: false,
		},
		{
			name: "A10 pricing",
			request: &unified.PricingRequest{
				GPUType:       "A10",
				GPUCount:      1,
				DurationHours: 10.0,
			},
			wantPrice: 0.60,
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, 6.00, resp.EstimatedCost)
			},
		},
		{
			name: "RTX6000 pricing",
			request: &unified.PricingRequest{
				GPUType:       "RTX6000",
				GPUCount:      2,
				DurationHours: 1.0,
			},
			wantPrice: 1.00, // 0.50 * 2
			wantError: false,
		},
		{
			name: "RTX A6000 pricing (alternate name)",
			request: &unified.PricingRequest{
				GPUType:       "RTX A6000",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantPrice: 0.50,
			wantError: false,
		},
		{
			name: "unsupported GPU type",
			request: &unified.PricingRequest{
				GPUType:       "UNSUPPORTED",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantError: true,
		},
		{
			name: "case insensitive GPU type",
			request: &unified.PricingRequest{
				GPUType:       "h100",
				GPUCount:      1,
				DurationHours: 1.0,
			},
			wantPrice: 2.49,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := NewUnifiedProvider("test-api-key")

			ctx := context.Background()
			resp, err := provider.GetPricing(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				assert.Nil(t, resp)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tt.wantPrice, resp.PricePerHour)

			if tt.checkFields != nil {
				tt.checkFields(t, resp)
			}
		})
	}
}

func TestUnifiedProvider_CheckAvailability(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.AvailabilityRequest
		mockResponse string
		statusCode   int
		wantAvail    bool
		wantRegions  int
	}{
		{
			name: "H100 available in multiple regions",
			request: &unified.AvailabilityRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			mockResponse: `{
				"data": {
					"gpu_8x_h100_pcie": {
						"instance_type": {
							"name": "gpu_8x_h100_pcie",
							"description": "8x H100 PCIe"
						},
						"regions_with_capacity_available": [
							{"name": "us-west-1", "description": "US West 1"},
							{"name": "us-east-1", "description": "US East 1"}
						]
					}
				}
			}`,
			statusCode:  http.StatusOK,
			wantAvail:   true,
			wantRegions: 2,
		},
		{
			name: "no capacity available",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: `{
				"data": {
					"gpu_8x_a100": {
						"instance_type": {
							"name": "gpu_8x_a100",
							"description": "8x A100"
						},
						"regions_with_capacity_available": []
					}
				}
			}`,
			statusCode:  http.StatusOK,
			wantAvail:   false,
			wantRegions: 0,
		},
		{
			name: "API error - unauthorized",
			request: &unified.AvailabilityRequest{
				GPUType:  "H100",
				GPUCount: 1,
			},
			statusCode: http.StatusUnauthorized,
			wantAvail:  false,
		},
		{
			name: "GPU type not found",
			request: &unified.AvailabilityRequest{
				GPUType:  "UNSUPPORTED",
				GPUCount: 1,
			},
			mockResponse: `{"data": {}}`,
			statusCode:   http.StatusOK,
			wantAvail:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Verify auth header
				assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))

				w.WriteHeader(tt.statusCode)
				if tt.mockResponse != "" {
					w.Write([]byte(tt.mockResponse))
				}
			}))
			defer server.Close()

			// Use mock server URL
			provider := NewUnifiedProviderWithOptions("test-api-key", server.URL, nil)

			ctx := context.Background()
			resp, err := provider.CheckAvailability(ctx, tt.request)

			if tt.statusCode != http.StatusOK && tt.mockResponse == "" {
				// For non-OK status with no response, we expect either error or unavailable
				if err == nil {
					require.NotNil(t, resp)
					assert.False(t, resp.Available)
				}
				return
			}

			require.NoError(t, err)
			require.NotNil(t, resp)
			assert.Equal(t, tt.wantAvail, resp.Available)

			if tt.wantAvail {
				assert.Equal(t, tt.wantRegions, len(resp.AvailableRegions))
				assert.Zero(t, resp.EstimatedWait)
			} else if !tt.wantAvail && resp.EstimatedWait > 0 {
				assert.Greater(t, resp.EstimatedWait, time.Duration(0))
			}
		})
	}
}

func TestUnifiedProvider_LaunchInstance(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.LaunchRequest
		mockResponse string
		statusCode   int
		wantError    bool
		checkResult  func(*testing.T, *unified.Instance)
	}{
		{
			name: "successful launch",
			request: &unified.LaunchRequest{
				GPUType:    "H100",
				GPUCount:   8,
				Region:     "us-west-1",
				SSHKeyName: "my-key",
			},
			mockResponse: `{
				"data": {
					"instance_ids": ["instance-12345"]
				}
			}`,
			statusCode: http.StatusOK,
			wantError:  false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.Equal(t, "instance-12345", inst.InstanceID)
				assert.Equal(t, "Lambda Labs", inst.Provider)
				assert.Equal(t, "us-west-1", inst.Region)
				assert.Equal(t, "H100", inst.GPUType)
				assert.Equal(t, 8, inst.GPUCount)
				assert.False(t, inst.SpotInstance)
				assert.Equal(t, "pending", inst.State)
			},
		},
		{
			name: "A100 single GPU",
			request: &unified.LaunchRequest{
				GPUType:    "A100",
				GPUCount:   1,
				Region:     "us-east-1",
				SSHKeyName: "test-key",
			},
			mockResponse: `{
				"data": {
					"instance_ids": ["instance-67890"]
				}
			}`,
			statusCode: http.StatusCreated,
			wantError:  false,
		},
		{
			name: "no instance ID returned",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: `{
				"data": {
					"instance_ids": []
				}
			}`,
			statusCode: http.StatusOK,
			wantError:  true,
		},
		{
			name: "API error - capacity exceeded",
			request: &unified.LaunchRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			statusCode: http.StatusServiceUnavailable,
			wantError:  true,
		},
		{
			name: "unsupported GPU configuration",
			request: &unified.LaunchRequest{
				GPUType:  "UNSUPPORTED",
				GPUCount: 1,
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create mock server
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				// Verify request body
				var body map[string]interface{}
				json.NewDecoder(r.Body).Decode(&body)

				w.WriteHeader(tt.statusCode)
				if tt.mockResponse != "" {
					w.Write([]byte(tt.mockResponse))
				}
			}))
			defer server.Close()

			// Use mock server URL
			provider := NewUnifiedProviderWithOptions("test-api-key", server.URL, nil)

			ctx := context.Background()
			inst, err := provider.LaunchInstance(ctx, tt.request)

			if tt.wantError {
				assert.Error(t, err)
				assert.Nil(t, inst)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, inst)

			if tt.checkResult != nil {
				tt.checkResult(t, inst)
			}
		})
	}
}

func TestUnifiedProvider_GetInstanceStatus(t *testing.T) {
	tests := []struct {
		name         string
		instanceID   string
		mockResponse string
		statusCode   int
		wantState    string
		wantError    bool
	}{
		{
			name:       "running instance",
			instanceID: "instance-12345",
			mockResponse: `{
				"data": {
					"status": "running"
				}
			}`,
			statusCode: http.StatusOK,
			wantState:  "running",
			wantError:  false,
		},
		{
			name:       "pending instance",
			instanceID: "instance-67890",
			mockResponse: `{
				"data": {
					"status": "booting"
				}
			}`,
			statusCode: http.StatusOK,
			wantState:  "booting",
			wantError:  false,
		},
		{
			name:       "terminated instance",
			instanceID: "instance-old",
			mockResponse: `{
				"data": {
					"status": "terminated"
				}
			}`,
			statusCode: http.StatusOK,
			wantState:  "terminated",
			wantError:  false,
		},
		{
			name:       "API error - not found",
			instanceID: "instance-notfound",
			statusCode: http.StatusNotFound,
			wantError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
				w.WriteHeader(tt.statusCode)
				if tt.mockResponse != "" {
					w.Write([]byte(tt.mockResponse))
				}
			}))
			defer server.Close()

			// Use mock server URL
			provider := NewUnifiedProviderWithOptions("test-api-key", server.URL, nil)

			ctx := context.Background()
			status, err := provider.GetInstanceStatus(ctx, tt.instanceID)

			if tt.wantError {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, status)
			assert.Equal(t, tt.wantState, status.State)
			assert.Equal(t, tt.instanceID, status.InstanceID)
		})
	}
}

func TestUnifiedProvider_TerminateInstance(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		statusCode int
		wantError  bool
	}{
		{
			name:       "successful termination",
			instanceID: "instance-12345",
			statusCode: http.StatusOK,
			wantError:  false,
		},
		{
			name:       "API error - not found",
			instanceID: "instance-notfound",
			statusCode: http.StatusNotFound,
			wantError:  true,
		},
		{
			name:       "API error - forbidden",
			instanceID: "instance-forbidden",
			statusCode: http.StatusForbidden,
			wantError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
				assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

				// Verify request body contains instance ID
				var body map[string]interface{}
				json.NewDecoder(r.Body).Decode(&body)
				instanceIDs, ok := body["instance_ids"].([]interface{})
				assert.True(t, ok)
				assert.Len(t, instanceIDs, 1)

				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			// Use mock server URL
			provider := NewUnifiedProviderWithOptions("test-api-key", server.URL, nil)

			ctx := context.Background()
			err := provider.TerminateInstance(ctx, tt.instanceID)

			if tt.wantError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestUnifiedProvider_MapGPUToInstanceType(t *testing.T) {
	provider := NewUnifiedProvider("test-api-key")

	tests := []struct {
		gpuType      string
		gpuCount     int
		wantInstance string
	}{
		{"H100", 8, "gpu_8x_h100_pcie"},
		{"H100", 1, "gpu_1x_h100_pcie"},
		{"A100", 8, "gpu_8x_a100"},
		{"A100", 1, "gpu_1x_a100"},
		{"A10", 1, "gpu_1x_a10"},
		{"RTX6000", 1, "gpu_1x_rtx6000"},
		{"RTX A6000", 1, "gpu_1x_rtx6000"},
		{"UNSUPPORTED", 1, ""},
	}

	for _, tt := range tests {
		t.Run(tt.gpuType, func(t *testing.T) {
			result := provider.mapGPUToInstanceType(tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantInstance, result)
		})
	}
}

func TestUnifiedProvider_MonitorInterruptions(t *testing.T) {
	provider := NewUnifiedProvider("test-api-key")

	ctx := context.Background()
	eventChan, err := provider.MonitorInterruptions(ctx, "instance-12345")

	require.NoError(t, err)
	require.NotNil(t, eventChan)

	// Channel should be closed immediately (no interruptions for on-demand)
	_, ok := <-eventChan
	assert.False(t, ok, "channel should be closed for on-demand instances")
}

func TestUnifiedProvider_DeployWorkload(t *testing.T) {
	provider := NewUnifiedProvider("test-api-key")

	instance := &unified.Instance{
		InstanceID: "instance-12345",
		Provider:   "Lambda Labs",
	}

	workload := &unified.Workload{
		Name:  "test-workload",
		Image: "pytorch:latest",
	}

	ctx := context.Background()
	err := provider.DeployWorkload(ctx, instance, workload)

	// Currently not implemented
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "not yet implemented")
}
