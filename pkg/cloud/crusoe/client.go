package crusoe

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

const (
	CrusoeAPIBase = "https://api.crusoecloud.com/v1"
)

// Provider implements unified.CloudProvider for Crusoe Cloud
// Crusoe focuses on sustainable energy datacenters with competitive GPU pricing
type Provider struct {
	apiKey     string
	projectID  string
	httpClient *http.Client
}

// Crusoe Cloud GPU configurations and pricing
var crusoeGPUConfigs = map[string]gpuConfig{
	"a40.1x": {
		gpuType:      "A40",
		gpuCount:     1,
		gpuMemoryGB:  48,
		cpuCores:     12,
		memoryGB:     120,
		diskGB:       512,
		pricePerHour: 1.37,
	},
	"a40.2x": {
		gpuType:      "A40",
		gpuCount:     2,
		gpuMemoryGB:  48,
		cpuCores:     24,
		memoryGB:     240,
		diskGB:       1024,
		pricePerHour: 2.74,
	},
	"a40.4x": {
		gpuType:      "A40",
		gpuCount:     4,
		gpuMemoryGB:  48,
		cpuCores:     48,
		memoryGB:     480,
		diskGB:       2048,
		pricePerHour: 5.48,
	},
	"a100.1x": {
		gpuType:      "A100",
		gpuCount:     1,
		gpuMemoryGB:  80,
		cpuCores:     16,
		memoryGB:     240,
		diskGB:       1024,
		pricePerHour: 2.89,
	},
	"a100.2x": {
		gpuType:      "A100",
		gpuCount:     2,
		gpuMemoryGB:  80,
		cpuCores:     32,
		memoryGB:     480,
		diskGB:       2048,
		pricePerHour: 5.78,
	},
	"a100.4x": {
		gpuType:      "A100",
		gpuCount:     4,
		gpuMemoryGB:  80,
		cpuCores:     64,
		memoryGB:     960,
		diskGB:       4096,
		pricePerHour: 11.56,
	},
	"a100.8x": {
		gpuType:      "A100",
		gpuCount:     8,
		gpuMemoryGB:  80,
		cpuCores:     128,
		memoryGB:     1920,
		diskGB:       8192,
		pricePerHour: 23.12,
	},
	"h100.1x": {
		gpuType:      "H100",
		gpuCount:     1,
		gpuMemoryGB:  80,
		cpuCores:     20,
		memoryGB:     320,
		diskGB:       2048,
		pricePerHour: 3.20,
	},
	"h100.2x": {
		gpuType:      "H100",
		gpuCount:     2,
		gpuMemoryGB:  80,
		cpuCores:     40,
		memoryGB:     640,
		diskGB:       4096,
		pricePerHour: 6.40,
	},
	"h100.4x": {
		gpuType:      "H100",
		gpuCount:     4,
		gpuMemoryGB:  80,
		cpuCores:     80,
		memoryGB:     1280,
		diskGB:       8192,
		pricePerHour: 12.80,
	},
	"h100.8x": {
		gpuType:      "H100",
		gpuCount:     8,
		gpuMemoryGB:  80,
		cpuCores:     160,
		memoryGB:     2560,
		diskGB:       16384,
		pricePerHour: 25.60,
	},
}

type gpuConfig struct {
	gpuType      string
	gpuCount     int
	gpuMemoryGB  int
	cpuCores     int
	memoryGB     int
	diskGB       int
	pricePerHour float64
}

// NewProvider creates a new Crusoe Cloud provider
func NewProvider(apiKey, projectID string) (*Provider, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("Crusoe API key required")
	}

	return &Provider{
		apiKey:    apiKey,
		projectID: projectID,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}, nil
}

// Name returns the provider name
func (p *Provider) Name() string {
	return "Crusoe Cloud"
}

// Type returns the provider type
func (p *Provider) Type() unified.ProviderType {
	return unified.ProviderTypeNeocloudOnDemand
}

// GetPricing queries Crusoe Cloud pricing
func (p *Provider) GetPricing(ctx context.Context, req *unified.PricingRequest) (*unified.PricingResponse, error) {
	startTime := time.Now()

	// Find best matching configuration
	configName := p.findBestConfig(req)
	if configName == "" {
		return nil, fmt.Errorf("no Crusoe configuration found for %dx %s GPUs", req.GPUCount, req.GPUType)
	}

	config := crusoeGPUConfigs[configName]
	estimatedCost := config.pricePerHour * req.DurationHours

	// Check availability via API
	available := p.checkConfigAvailability(ctx, configName)

	return &unified.PricingResponse{
		Provider:         p.Name(),
		Region:           "us-east", // Crusoe has sustainable energy datacenters
		InstanceType:     configName,
		PricePerHour:     config.pricePerHour,
		SpotPrice:        0, // Crusoe doesn't offer spot pricing
		InterruptionRate: 0, // On-demand, no interruptions
		EstimatedCost:    estimatedCost,
		Latency:          time.Since(startTime),
		Available:        available,
	}, nil
}

// CheckAvailability checks if Crusoe has capacity
func (p *Provider) CheckAvailability(ctx context.Context, req *unified.AvailabilityRequest) (*unified.AvailabilityResponse, error) {
	// In production, would call Crusoe API: GET /v1/vm-types
	url := fmt.Sprintf("%s/vm-types", CrusoeAPIBase)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", p.apiKey))
	httpReq.Header.Set("Content-Type", "application/json")

	// For now, return mock availability
	// In production: resp, err := p.httpClient.Do(httpReq)

	gpuUpper := strings.ToUpper(req.GPUType)

	// Check if we support this GPU type
	hasCapacity := false
	for _, config := range crusoeGPUConfigs {
		if strings.ToUpper(config.gpuType) == gpuUpper && config.gpuCount >= req.GPUCount {
			hasCapacity = true
			break
		}
	}

	if !hasCapacity {
		return &unified.AvailabilityResponse{
			Available:     false,
			EstimatedWait: 24 * time.Hour,
			Message:       fmt.Sprintf("GPU type %s not available on Crusoe Cloud", req.GPUType),
		}, nil
	}

	// Crusoe focuses on sustainable energy, may have limited capacity
	return &unified.AvailabilityResponse{
		Available:        true,
		EstimatedWait:    0,
		AvailableRegions: []string{"us-east", "us-west"},
		Message:          fmt.Sprintf("Crusoe Cloud %s GPUs available", req.GPUType),
	}, nil
}

// LaunchInstance launches a Crusoe Cloud VM instance
func (p *Provider) LaunchInstance(ctx context.Context, req *unified.LaunchRequest) (*unified.Instance, error) {
	// In production, would call Crusoe API: POST /v1/vms
	//
	// Request body:
	// {
	//   "project_id": "...",
	//   "name": "...",
	//   "type": "a100.1x",
	//   "location": "us-east",
	//   "ssh_key": "...",
	//   "startup_script": "...",
	//   "network": {...}
	// }

	configName := req.InstanceType
	if configName == "" {
		configName = p.findBestConfig(&unified.PricingRequest{
			GPUType:  req.GPUType,
			GPUCount: req.GPUCount,
		})
	}

	if configName == "" {
		return nil, fmt.Errorf("no suitable Crusoe configuration found")
	}

	config, ok := crusoeGPUConfigs[configName]
	if !ok {
		return nil, fmt.Errorf("unknown configuration: %s", configName)
	}

	// Create request body
	requestBody := map[string]interface{}{
		"project_id": p.projectID,
		"name":       fmt.Sprintf("gpu-vm-%s", generateMockID()),
		"type":       configName,
		"location":   "us-east",
	}

	if req.SSHKeyName != "" {
		requestBody["ssh_key_ids"] = []string{req.SSHKeyName}
	}

	bodyJSON, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := fmt.Sprintf("%s/vms", CrusoeAPIBase)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(bodyJSON))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", p.apiKey))
	httpReq.Header.Set("Content-Type", "application/json")

	// For now, return mock instance without actual API call
	// In production: resp, err := p.httpClient.Do(httpReq)

	instanceID := fmt.Sprintf("vm-%s", generateMockID())

	return &unified.Instance{
		InstanceID:   instanceID,
		Provider:     p.Name(),
		Region:       "us-east",
		InstanceType: configName,
		GPUType:      req.GPUType,
		GPUCount:     req.GPUCount,
		PublicIP:     "203.0.113.xxx", // Mock IP
		PrivateIP:    "10.0.0.xxx",    // Mock IP
		State:        "provisioning",
		LaunchedAt:   time.Now(),
		SpotInstance: false,
		PricePerHour: config.pricePerHour,
		Tags:         req.Tags,
	}, nil
}

// GetInstanceStatus returns the status of an instance
func (p *Provider) GetInstanceStatus(ctx context.Context, instanceID string) (*unified.InstanceStatus, error) {
	// In production, would call: GET /v1/vms/{vm_id}
	url := fmt.Sprintf("%s/vms/%s", CrusoeAPIBase, instanceID)

	httpReq, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", p.apiKey))

	// For now, return mock status
	// In production: resp, err := p.httpClient.Do(httpReq)

	return &unified.InstanceStatus{
		InstanceID:  instanceID,
		State:       "running",
		RunningTime: 45 * time.Minute,
		CostSoFar:   2.16, // Example: 45 minutes of A100 at $2.89/hr
		Message:     "VM running on Crusoe Cloud",
	}, nil
}

// TerminateInstance terminates an instance
func (p *Provider) TerminateInstance(ctx context.Context, instanceID string) error {
	// In production, would call: DELETE /v1/vms/{vm_id}
	url := fmt.Sprintf("%s/vms/%s", CrusoeAPIBase, instanceID)

	httpReq, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	httpReq.Header.Set("Authorization", fmt.Sprintf("Bearer %s", p.apiKey))

	// For now, return success without actual API call
	// In production:
	// resp, err := p.httpClient.Do(httpReq)
	// if err != nil {
	//     return fmt.Errorf("failed to terminate instance: %w", err)
	// }
	// defer resp.Body.Close()
	//
	// if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
	//     return fmt.Errorf("failed to terminate: status %d", resp.StatusCode)
	// }

	return nil
}

// DeployWorkload deploys a workload to the instance
func (p *Provider) DeployWorkload(ctx context.Context, instance *unified.Instance, workload *unified.Workload) error {
	// Would SSH into instance and deploy container/workload
	// Crusoe VMs run standard Linux, can use Docker/Singularity

	// In production:
	// 1. SSH to instance.PublicIP
	// 2. Pull container image
	// 3. Run docker/singularity with GPU support
	// 4. Set up environment variables and mounts

	return fmt.Errorf("workload deployment not yet implemented - would use SSH + Docker")
}

// MonitorInterruptions monitors for interruptions (Crusoe doesn't preempt)
func (p *Provider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan unified.InterruptionEvent, error) {
	// Crusoe Cloud uses on-demand instances, no spot pricing or preemption
	eventChan := make(chan unified.InterruptionEvent)
	close(eventChan)
	return eventChan, nil
}

// findBestConfig finds the best matching Crusoe configuration
func (p *Provider) findBestConfig(req *unified.PricingRequest) string {
	gpuUpper := strings.ToUpper(req.GPUType)

	var bestConfig string
	var bestScore int

	for configName, config := range crusoeGPUConfigs {
		// Check GPU type match
		if strings.ToUpper(config.gpuType) != gpuUpper {
			continue
		}

		// Check GPU count
		if config.gpuCount < req.GPUCount {
			continue
		}

		// Check CPU and memory if specified
		if req.CPUCores > 0 && config.cpuCores < req.CPUCores {
			continue
		}
		if req.MemoryGB > 0 && config.memoryGB < req.MemoryGB {
			continue
		}

		// Score this configuration (prefer exact match)
		score := 0
		if config.gpuCount == req.GPUCount {
			score += 10
		} else {
			// Penalize over-provisioning
			score += 5
		}

		if score > bestScore {
			bestScore = score
			bestConfig = configName
		}
	}

	return bestConfig
}

// checkConfigAvailability checks if a configuration is available
func (p *Provider) checkConfigAvailability(ctx context.Context, configName string) bool {
	// In production, would query Crusoe API for real-time availability
	// For now, simulate good availability with occasional constraints

	// H100 instances may have limited availability
	if strings.HasPrefix(configName, "h100") {
		return time.Now().Unix()%3 != 0 // ~67% availability
	}

	// A100 and A40 generally available
	return true
}

// doAPIRequest performs an API request to Crusoe Cloud
func (p *Provider) doAPIRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	url := fmt.Sprintf("%s%s", CrusoeAPIBase, path)

	var bodyReader io.Reader
	if body != nil {
		bodyJSON, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(bodyJSON)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", p.apiKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// generateMockID generates a mock instance ID
func generateMockID() string {
	return fmt.Sprintf("%x", time.Now().UnixNano()%100000000)
}

// Implementation notes:
//
// Crusoe Cloud Overview:
// - Focuses on sustainable energy (stranded energy sources)
// - Competitive GPU pricing, especially for A100/H100
// - REST API similar to other cloud providers
// - Standard Linux VMs with Docker/GPU support
//
// API Authentication:
// - Bearer token in Authorization header
// - Project ID required for resource creation
//
// Key API Endpoints:
// - GET  /v1/vm-types       - List available VM types
// - POST /v1/vms            - Create VM instance
// - GET  /v1/vms/{vm_id}    - Get VM status
// - DELETE /v1/vms/{vm_id}  - Terminate VM
// - GET  /v1/projects       - List projects
//
// VM Configuration:
// {
//   "project_id": "proj-xxx",
//   "name": "my-gpu-vm",
//   "type": "a100.1x",
//   "location": "us-east",
//   "ssh_key_ids": ["key-xxx"],
//   "startup_script": "#!/bin/bash\n...",
//   "network": {
//     "public_ipv4": true
//   },
//   "disks": [{
//     "attachment_type": "data",
//     "size": "1000GB"
//   }]
// }
//
// Pricing Model:
// - On-demand only (no spot instances)
// - Per-second billing
// - Lower prices due to sustainable energy focus
// - Competitive especially for long-running workloads
//
// Limitations:
// - Fewer regions than major hyperscalers
// - No spot/preemptible instances
// - Limited VM types compared to AWS/GCP/Azure
