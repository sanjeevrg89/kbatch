package lambda

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

const (
	LambdaAPIBase = "https://cloud.lambdalabs.com/api/v1"
)

// UnifiedProvider implements unified.CloudProvider for Lambda Labs
type UnifiedProvider struct {
	apiKey     string
	apiBase    string
	httpClient *http.Client
}

// NewUnifiedProvider creates a new Lambda Labs unified provider
func NewUnifiedProvider(apiKey string) *UnifiedProvider {
	return &UnifiedProvider{
		apiKey:  apiKey,
		apiBase: LambdaAPIBase,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// NewUnifiedProviderWithOptions creates a new provider with custom options (for testing)
func NewUnifiedProviderWithOptions(apiKey, apiBase string, httpClient *http.Client) *UnifiedProvider {
	if apiBase == "" {
		apiBase = LambdaAPIBase
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &UnifiedProvider{
		apiKey:     apiKey,
		apiBase:    apiBase,
		httpClient: httpClient,
	}
}

// Name returns the provider name
func (p *UnifiedProvider) Name() string {
	return "Lambda Labs"
}

// Type returns the provider type
func (p *UnifiedProvider) Type() unified.ProviderType {
	return unified.ProviderTypeNeocloudOnDemand
}

// GetPricing queries Lambda Labs pricing
func (p *UnifiedProvider) GetPricing(ctx context.Context, req *unified.PricingRequest) (*unified.PricingResponse, error) {
	startTime := time.Now()

	// Lambda Labs pricing (fixed, no spot pricing)
	pricing := map[string]float64{
		"H100":     2.49, // per GPU per hour
		"A100":     1.29,
		"A10":      0.60,
		"RTX6000":  0.50,
		"RTX A6000": 0.50,
	}

	gpuType := strings.ToUpper(req.GPUType)
	pricePerGPU, ok := pricing[gpuType]
	if !ok {
		// Try without exact match
		for k, v := range pricing {
			if strings.Contains(strings.ToUpper(k), gpuType) || strings.Contains(gpuType, strings.ToUpper(k)) {
				pricePerGPU = v
				ok = true
				break
			}
		}
	}

	if !ok {
		return nil, fmt.Errorf("GPU type %s not available on Lambda Labs", req.GPUType)
	}

	pricePerHour := pricePerGPU * float64(req.GPUCount)
	estimatedCost := pricePerHour * req.DurationHours

	// Check availability via API
	available, region := p.checkQuickAvailability(ctx, gpuType)

	return &unified.PricingResponse{
		Provider:         p.Name(),
		Region:           region,
		InstanceType:     fmt.Sprintf("%dx%s", req.GPUCount, gpuType),
		PricePerHour:     pricePerHour,
		SpotPrice:        0, // Lambda doesn't have spot pricing
		InterruptionRate: 0, // On-demand, no interruptions
		EstimatedCost:    estimatedCost,
		Latency:          time.Since(startTime),
		Available:        available,
	}, nil
}

// CheckAvailability checks if Lambda Labs has capacity
func (p *UnifiedProvider) CheckAvailability(ctx context.Context, req *unified.AvailabilityRequest) (*unified.AvailabilityResponse, error) {
	url := fmt.Sprintf("%s/instance-types", p.apiBase)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to check availability: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return &unified.AvailabilityResponse{
			Available: false,
			Message:   fmt.Sprintf("API returned status %d", resp.StatusCode),
		}, nil
	}

	var result struct {
		Data map[string]struct {
			InstanceType struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"instance_type"`
			RegionsWithCapacityAvailable []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"regions_with_capacity_available"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	gpuType := strings.ToUpper(req.GPUType)

	// Find matching GPU type
	for _, instance := range result.Data {
		desc := strings.ToUpper(instance.InstanceType.Description)
		name := strings.ToUpper(instance.InstanceType.Name)

		if strings.Contains(desc, gpuType) || strings.Contains(name, gpuType) {
			available := len(instance.RegionsWithCapacityAvailable) > 0
			var waitTime time.Duration
			var availableRegions []string

			if available {
				for _, region := range instance.RegionsWithCapacityAvailable {
					availableRegions = append(availableRegions, region.Name)
				}
			} else {
				waitTime = 2 * time.Hour
			}

			return &unified.AvailabilityResponse{
				Available:        available,
				EstimatedWait:    waitTime,
				AvailableRegions: availableRegions,
				Message:          fmt.Sprintf("Lambda Labs %s: %d regions available", gpuType, len(availableRegions)),
			}, nil
		}
	}

	return &unified.AvailabilityResponse{
		Available:     false,
		EstimatedWait: 4 * time.Hour,
		Message:       fmt.Sprintf("GPU type %s not found", req.GPUType),
	}, nil
}

// LaunchInstance launches a Lambda Labs instance
func (p *UnifiedProvider) LaunchInstance(ctx context.Context, req *unified.LaunchRequest) (*unified.Instance, error) {
	// Lambda Labs API endpoint: POST /instances
	url := fmt.Sprintf("%s/instance-operations/launch", p.apiBase)

	// Map GPU type to Lambda instance type
	instanceTypeName := p.mapGPUToInstanceType(req.GPUType, req.GPUCount)
	if instanceTypeName == "" {
		return nil, fmt.Errorf("no Lambda instance type for %s x%d", req.GPUType, req.GPUCount)
	}

	body := map[string]interface{}{
		"region_name":        req.Region,
		"instance_type_name": instanceTypeName,
		"ssh_key_names":      []string{req.SSHKeyName},
		"quantity":           1,
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyJSON)))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to launch instance: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("failed to launch instance: status %d", resp.StatusCode)
	}

	var result struct {
		Data struct {
			InstanceIDs []string `json:"instance_ids"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(result.Data.InstanceIDs) == 0 {
		return nil, fmt.Errorf("no instance ID returned")
	}

	instanceID := result.Data.InstanceIDs[0]

	return &unified.Instance{
		InstanceID:   instanceID,
		Provider:     p.Name(),
		Region:       req.Region,
		InstanceType: instanceTypeName,
		GPUType:      req.GPUType,
		GPUCount:     req.GPUCount,
		State:        "pending",
		LaunchedAt:   time.Now(),
		SpotInstance: false,
		Tags:         req.Tags,
	}, nil
}

// GetInstanceStatus returns the status of an instance
func (p *UnifiedProvider) GetInstanceStatus(ctx context.Context, instanceID string) (*unified.InstanceStatus, error) {
	url := fmt.Sprintf("%s/instances/%s", p.apiBase, instanceID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to get status: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to get status: status %d", resp.StatusCode)
	}

	var result struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &unified.InstanceStatus{
		InstanceID: instanceID,
		State:      result.Data.Status,
		Message:    fmt.Sprintf("Instance %s", result.Data.Status),
	}, nil
}

// TerminateInstance terminates an instance
func (p *UnifiedProvider) TerminateInstance(ctx context.Context, instanceID string) error {
	url := fmt.Sprintf("%s/instance-operations/terminate", p.apiBase)

	body := map[string]interface{}{
		"instance_ids": []string{instanceID},
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(bodyJSON)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return fmt.Errorf("failed to terminate instance: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to terminate instance: status %d", resp.StatusCode)
	}

	return nil
}

// DeployWorkload deploys a workload to the instance
func (p *UnifiedProvider) DeployWorkload(ctx context.Context, instance *unified.Instance, workload *unified.Workload) error {
	// Would SSH into instance and deploy container/workload
	return fmt.Errorf("workload deployment not yet implemented")
}

// MonitorInterruptions monitors for interruptions (Lambda Labs doesn't have spot instances)
func (p *UnifiedProvider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan unified.InterruptionEvent, error) {
	// Lambda Labs uses on-demand instances, no interruptions
	eventChan := make(chan unified.InterruptionEvent)
	close(eventChan)
	return eventChan, nil
}

// checkQuickAvailability does a quick availability check without full API call
func (p *UnifiedProvider) checkQuickAvailability(ctx context.Context, gpuType string) (bool, string) {
	// Simplified check - in production would call API
	// Lambda Labs typically has availability in us-west and us-east
	return true, "us-west-1"
}

// mapGPUToInstanceType maps GPU requirements to Lambda instance types
func (p *UnifiedProvider) mapGPUToInstanceType(gpuType string, gpuCount int) string {
	gpuUpper := strings.ToUpper(gpuType)

	// Lambda Labs instance type naming
	switch {
	case gpuUpper == "H100" && gpuCount == 8:
		return "gpu_8x_h100_pcie"
	case gpuUpper == "H100" && gpuCount == 1:
		return "gpu_1x_h100_pcie"

	case gpuUpper == "A100" && gpuCount == 8:
		return "gpu_8x_a100"
	case gpuUpper == "A100" && gpuCount == 1:
		return "gpu_1x_a100"

	case gpuUpper == "A10" && gpuCount == 1:
		return "gpu_1x_a10"

	case strings.Contains(gpuUpper, "RTX") || strings.Contains(gpuUpper, "6000"):
		return "gpu_1x_rtx6000"

	default:
		return ""
	}
}
