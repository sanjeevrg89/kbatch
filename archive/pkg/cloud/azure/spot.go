//go:build ignore

package azure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/compute/armcompute/v6"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// VMClientAPI defines the interface for Azure VM operations used by SpotProvider.
// This allows for easy mocking in tests.
type VMClientAPI interface {
	BeginCreateOrUpdate(ctx context.Context, resourceGroupName string, vmName string, parameters armcompute.VirtualMachine, options *armcompute.VirtualMachinesClientBeginCreateOrUpdateOptions) (*runtime.Poller[armcompute.VirtualMachinesClientCreateOrUpdateResponse], error)
	BeginDelete(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientBeginDeleteOptions) (*runtime.Poller[armcompute.VirtualMachinesClientDeleteResponse], error)
	Get(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientGetOptions) (armcompute.VirtualMachinesClientGetResponse, error)
	InstanceView(ctx context.Context, resourceGroupName string, vmName string, options *armcompute.VirtualMachinesClientInstanceViewOptions) (armcompute.VirtualMachinesClientInstanceViewResponse, error)
}

// SpotProvider implements unified.CloudProvider for Azure Spot VMs
type SpotProvider struct {
	vmClient       VMClientAPI
	subscriptionID string
	resourceGroup  string
	location       string
}

// NewSpotProvider creates a new Azure Spot provider with full SDK integration
func NewSpotProvider(ctx context.Context, subscriptionID, resourceGroup, location string) (*SpotProvider, error) {
	if location == "" {
		location = "eastus"
	}

	if subscriptionID == "" {
		return nil, fmt.Errorf("Azure subscription ID is required")
	}

	if resourceGroup == "" {
		return nil, fmt.Errorf("Azure resource group is required")
	}

	// Create credential
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create Azure credential: %w", err)
	}

	// Create virtual machines client
	vmClient, err := armcompute.NewVirtualMachinesClient(subscriptionID, cred, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create Azure VM client: %w", err)
	}

	return &SpotProvider{
		vmClient:       vmClient,
		subscriptionID: subscriptionID,
		resourceGroup:  resourceGroup,
		location:       location,
	}, nil
}

// NewSpotProviderWithClient creates a new Azure Spot provider with a custom VMClientAPI.
// This is useful for testing with mocks.
func NewSpotProviderWithClient(vmClient VMClientAPI, subscriptionID, resourceGroup, location string) (*SpotProvider, error) {
	if location == "" {
		location = "eastus"
	}

	if subscriptionID == "" {
		return nil, fmt.Errorf("Azure subscription ID is required")
	}

	if resourceGroup == "" {
		return nil, fmt.Errorf("Azure resource group is required")
	}

	return &SpotProvider{
		vmClient:       vmClient,
		subscriptionID: subscriptionID,
		resourceGroup:  resourceGroup,
		location:       location,
	}, nil
}

// Name returns the provider name
func (p *SpotProvider) Name() string {
	return "Azure Spot"
}

// Type returns the provider type
func (p *SpotProvider) Type() unified.ProviderType {
	return unified.ProviderTypeHyperscalerSpot
}

// GetPricing queries Azure Spot VM pricing
func (p *SpotProvider) GetPricing(ctx context.Context, req *unified.PricingRequest) (*unified.PricingResponse, error) {
	startTime := time.Now()

	vmSizes := mapGPUToVMSizes(req.GPUType, req.GPUCount)
	if len(vmSizes) == 0 {
		return nil, fmt.Errorf("no Azure VM sizes found for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	vmSize := vmSizes[0]
	onDemandPrice := getOnDemandPrice(vmSize, req.GPUType, req.GPUCount)
	spotPrice := onDemandPrice * 0.30 // ~70% discount

	return &unified.PricingResponse{
		Provider:         p.Name(),
		Region:           p.location,
		InstanceType:     vmSize,
		PricePerHour:     spotPrice,
		SpotPrice:        spotPrice,
		InterruptionRate: 0.08, // Azure Spot VMs have ~8% interruption rate
		EstimatedCost:    spotPrice * req.DurationHours,
		Latency:          time.Since(startTime),
		Available:        true,
	}, nil
}

// CheckAvailability checks if spot capacity is available
func (p *SpotProvider) CheckAvailability(ctx context.Context, req *unified.AvailabilityRequest) (*unified.AvailabilityResponse, error) {
	vmSizes := mapGPUToVMSizes(req.GPUType, req.GPUCount)
	if len(vmSizes) == 0 {
		return &unified.AvailabilityResponse{
			Available: false,
			Message:   fmt.Sprintf("No Azure VM sizes for %s x%d", req.GPUType, req.GPUCount),
		}, nil
	}

	// In production, would query Azure Resource SKUs API to check availability
	// For now, assume available in primary regions
	availableRegions := []string{"eastus", "westus2", "westeurope", "northeurope"}

	return &unified.AvailabilityResponse{
		Available:        true,
		EstimatedWait:    0,
		AvailableRegions: availableRegions,
		Message:          fmt.Sprintf("Available in %d regions", len(availableRegions)),
	}, nil
}

// LaunchInstance launches an Azure Spot VM
func (p *SpotProvider) LaunchInstance(ctx context.Context, req *unified.LaunchRequest) (*unified.Instance, error) {
	vmSizes := mapGPUToVMSizes(req.GPUType, req.GPUCount)
	if len(vmSizes) == 0 {
		return nil, fmt.Errorf("no VM sizes for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	vmSize := vmSizes[0]
	if req.InstanceType != "" {
		vmSize = req.InstanceType
	}

	location := req.Region
	if location == "" {
		location = p.location
	}

	// Generate VM name
	vmName := fmt.Sprintf("quantum-spot-%d", time.Now().Unix())

	// Build VM configuration
	vmParameters := armcompute.VirtualMachine{
		Location: to.Ptr(location),
		Properties: &armcompute.VirtualMachineProperties{
			HardwareProfile: &armcompute.HardwareProfile{
				VMSize: to.Ptr(armcompute.VirtualMachineSizeTypes(vmSize)),
			},
			StorageProfile: &armcompute.StorageProfile{
				ImageReference: &armcompute.ImageReference{
					Publisher: to.Ptr("microsoft-dsvm"),
					Offer:     to.Ptr("ubuntu-hpc"),
					SKU:       to.Ptr("2204"),
					Version:   to.Ptr("latest"),
				},
				OSDisk: &armcompute.OSDisk{
					Name:         to.Ptr(fmt.Sprintf("%s-osdisk", vmName)),
					CreateOption: to.Ptr(armcompute.DiskCreateOptionTypesFromImage),
					DiskSizeGB:   to.Ptr(int32(req.DiskSizeGB)),
					ManagedDisk: &armcompute.ManagedDiskParameters{
						StorageAccountType: to.Ptr(armcompute.StorageAccountTypesPremiumLRS),
					},
				},
			},
			OSProfile: &armcompute.OSProfile{
				ComputerName:  to.Ptr(vmName),
				AdminUsername: to.Ptr("azureuser"),
				LinuxConfiguration: &armcompute.LinuxConfiguration{
					DisablePasswordAuthentication: to.Ptr(true),
				},
			},
			NetworkProfile: &armcompute.NetworkProfile{
				NetworkInterfaces: []*armcompute.NetworkInterfaceReference{
					{
						ID: to.Ptr(fmt.Sprintf("/subscriptions/%s/resourceGroups/%s/providers/Microsoft.Network/networkInterfaces/%s-nic",
							p.subscriptionID, p.resourceGroup, vmName)),
						Properties: &armcompute.NetworkInterfaceReferenceProperties{
							Primary: to.Ptr(true),
						},
					},
				},
			},
			// Configure as Spot VM
			Priority:       to.Ptr(armcompute.VirtualMachinePriorityTypesSpot),
			EvictionPolicy: to.Ptr(armcompute.VirtualMachineEvictionPolicyTypesDeallocate),
			BillingProfile: &armcompute.BillingProfile{
				MaxPrice: to.Ptr(float64(-1)), // -1 = pay up to on-demand price
			},
		},
	}

	// Override max price if specified
	if req.MaxPrice > 0 {
		vmParameters.Properties.BillingProfile.MaxPrice = to.Ptr(req.MaxPrice)
	}

	// Add SSH key if provided
	if req.SSHKeyName != "" {
		vmParameters.Properties.OSProfile.LinuxConfiguration.SSH = &armcompute.SSHConfiguration{
			PublicKeys: []*armcompute.SSHPublicKey{
				{
					Path:    to.Ptr(fmt.Sprintf("/home/azureuser/.ssh/authorized_keys")),
					KeyData: to.Ptr(req.SSHKeyName),
				},
			},
		}
	}

	// Add tags
	if req.Tags != nil {
		tags := make(map[string]*string)
		for k, v := range req.Tags {
			tags[k] = to.Ptr(v)
		}
		vmParameters.Tags = tags
	}

	// Note: In production, would need to create NIC and public IP first
	// For this implementation, assuming infrastructure exists

	// Launch the VM
	poller, err := p.vmClient.BeginCreateOrUpdate(ctx, p.resourceGroup, vmName, vmParameters, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to launch spot VM: %w", err)
	}

	// Wait for completion (with timeout)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()

	resp, err := poller.PollUntilDone(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("VM launch operation failed: %w", err)
	}

	vm := resp.VirtualMachine

	// Get instance view for more details
	instanceViewResp, err := p.vmClient.InstanceView(ctx, p.resourceGroup, vmName, nil)
	var state string
	if err != nil {
		// Continue without instance view
		state = "pending"
	} else if instanceViewResp.Statuses != nil && len(instanceViewResp.Statuses) > 0 {
		state = parseVMState(instanceViewResp.Statuses)
	} else {
		state = "pending"
	}

	// Extract IP addresses (simplified - would need to query NIC)
	var publicIP, privateIP string
	// In production, would query network interface for IPs

	return &unified.Instance{
		InstanceID:   *vm.ID,
		Provider:     p.Name(),
		Region:       location,
		InstanceType: vmSize,
		GPUType:      req.GPUType,
		GPUCount:     req.GPUCount,
		PublicIP:     publicIP,
		PrivateIP:    privateIP,
		State:        state,
		LaunchedAt:   time.Now(),
		SpotInstance: true,
		PricePerHour: req.MaxPrice,
		Tags:         req.Tags,
	}, nil
}

// GetInstanceStatus returns the status of a spot VM
func (p *SpotProvider) GetInstanceStatus(ctx context.Context, instanceID string) (*unified.InstanceStatus, error) {
	// Instance ID format: "/subscriptions/{sub}/resourceGroups/{rg}/providers/Microsoft.Compute/virtualMachines/{name}"
	// Extract VM name from resource ID
	vmName := extractVMNameFromResourceID(instanceID)
	if vmName == "" {
		vmName = instanceID // Assume it's just the name
	}

	// Get VM instance view
	instanceView, err := p.vmClient.InstanceView(ctx, p.resourceGroup, vmName, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance status: %w", err)
	}

	// Get VM details for creation time
	_, err = p.vmClient.Get(ctx, p.resourceGroup, vmName, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM details: %w", err)
	}

	// Calculate running time
	var runningTime time.Duration
	// Azure doesn't directly expose creation time in the VM object
	// Would need to query activity logs or use resource tags

	// Parse state from instance view
	state := "unknown"
	if instanceView.Statuses != nil && len(instanceView.Statuses) > 0 {
		state = parseVMState(instanceView.Statuses)
	}

	// Check for eviction notice
	var interruptionAt *time.Time
	if instanceView.Statuses != nil && len(instanceView.Statuses) > 0 {
		for _, status := range instanceView.Statuses {
			if status.Code != nil && strings.Contains(*status.Code, "Eviction") {
				// VM is being evicted
				evictTime := time.Now().Add(30 * time.Second) // Azure gives ~30 seconds
				interruptionAt = &evictTime
				break
			}
		}
	}

	return &unified.InstanceStatus{
		InstanceID:     instanceID,
		State:          state,
		RunningTime:    runningTime,
		InterruptionAt: interruptionAt,
		Message:        fmt.Sprintf("VM %s", state),
	}, nil
}

// TerminateInstance terminates a spot VM
func (p *SpotProvider) TerminateInstance(ctx context.Context, instanceID string) error {
	vmName := extractVMNameFromResourceID(instanceID)
	if vmName == "" {
		vmName = instanceID
	}

	poller, err := p.vmClient.BeginDelete(ctx, p.resourceGroup, vmName, nil)
	if err != nil {
		return fmt.Errorf("failed to terminate VM: %w", err)
	}

	// Wait for deletion to complete
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	_, err = poller.PollUntilDone(ctx, nil)
	if err != nil {
		return fmt.Errorf("VM termination failed: %w", err)
	}

	return nil
}

// DeployWorkload deploys a workload to the VM
func (p *SpotProvider) DeployWorkload(ctx context.Context, instance *unified.Instance, workload *unified.Workload) error {
	// Wait for VM to be running
	maxWait := 5 * time.Minute
	startTime := time.Now()

	for {
		if time.Since(startTime) > maxWait {
			return fmt.Errorf("timeout waiting for VM to be running")
		}

		status, err := p.GetInstanceStatus(ctx, instance.InstanceID)
		if err != nil {
			return fmt.Errorf("failed to check VM status: %w", err)
		}

		if status.State == "running" {
			break
		}

		time.Sleep(5 * time.Second)
	}

	// In production, this would:
	// 1. Use Azure VM Extensions to install Docker/container runtime
	// 2. SSH into VM (az vm run-command invoke)
	// 3. Pull container image: docker pull workload.Image
	// 4. Start container with GPU mapping: docker run --gpus all ...
	// 5. Set up Azure Monitor for logging and metrics

	// For now, return a placeholder
	return fmt.Errorf("workload deployment via SSH/VM Extensions not fully implemented - would deploy: %s", workload.Image)
}

// MonitorInterruptions monitors for spot VM evictions
func (p *SpotProvider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan unified.InterruptionEvent, error) {
	eventChan := make(chan unified.InterruptionEvent, 1)

	go func() {
		defer close(eventChan)

		// Azure provides eviction notice via Scheduled Events API
		// Endpoint: http://169.254.169.254/metadata/scheduledevents?api-version=2020-07-01
		// This should be called from within the VM instance

		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Check for eviction events
				// This is a placeholder - in production, an agent on the VM would poll this
				if evicting := p.checkEvictionNotice(ctx, instanceID); evicting {
					eventChan <- unified.InterruptionEvent{
						InstanceID:        instanceID,
						InterruptionAt:    time.Now().Add(30 * time.Second), // Azure gives ~30 seconds
						WarningTime:       30 * time.Second,
						Reason:            "Eviction notice received from Azure",
						RecommendedAction: "Checkpoint workload and migrate to new VM",
					}
					return
				}
			}
		}
	}()

	return eventChan, nil
}

// checkEvictionNotice checks if an eviction notice has been issued
func (p *SpotProvider) checkEvictionNotice(ctx context.Context, instanceID string) bool {
	// For external monitoring, check VM instance view for eviction status
	status, err := p.GetInstanceStatus(ctx, instanceID)
	if err != nil {
		return false
	}

	return status.InterruptionAt != nil
}

// parseVMState parses Azure VM status codes into unified state
func parseVMState(statuses []*armcompute.InstanceViewStatus) string {
	for _, status := range statuses {
		if status.Code == nil {
			continue
		}

		code := *status.Code
		switch {
		case strings.Contains(code, "PowerState/running"):
			return "running"
		case strings.Contains(code, "PowerState/starting"):
			return "pending"
		case strings.Contains(code, "PowerState/stopping"),
			strings.Contains(code, "PowerState/stopped"):
			return "stopping"
		case strings.Contains(code, "PowerState/deallocating"),
			strings.Contains(code, "PowerState/deallocated"):
			return "terminated"
		}
	}

	return "unknown"
}

// extractVMNameFromResourceID extracts the VM name from an Azure resource ID
func extractVMNameFromResourceID(resourceID string) string {
	parts := strings.Split(resourceID, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}

// mapGPUToVMSizes maps GPU type and count to Azure VM sizes
func mapGPUToVMSizes(gpuType string, gpuCount int) []string {
	gpuUpper := strings.ToUpper(gpuType)

	switch {
	case gpuUpper == "H100" && gpuCount == 8:
		return []string{"Standard_ND96isr_H100_v5"}
	case gpuUpper == "H100" && gpuCount == 4:
		return []string{"Standard_ND48isr_H100_v5"}
	case gpuUpper == "H100" && gpuCount == 1:
		return []string{"Standard_ND6isr_H100_v5"}

	case gpuUpper == "A100" && gpuCount == 8:
		return []string{"Standard_ND96asr_v4"}
	case gpuUpper == "A100" && gpuCount == 4:
		return []string{"Standard_NC96ads_A100_v4"}
	case gpuUpper == "A100" && gpuCount == 2:
		return []string{"Standard_NC48ads_A100_v4"}
	case gpuUpper == "A100" && gpuCount == 1:
		return []string{"Standard_NC24ads_A100_v4"}

	case gpuUpper == "A10" && gpuCount == 2:
		return []string{"Standard_NV36ads_A10_v5"}
	case gpuUpper == "A10" && gpuCount == 1:
		return []string{"Standard_NV18ads_A10_v5"}

	case gpuUpper == "T4" && gpuCount == 4:
		return []string{"Standard_NC64as_T4_v3"}
	case gpuUpper == "T4" && gpuCount == 1:
		return []string{"Standard_NC4as_T4_v3"}

	case gpuUpper == "V100" && gpuCount == 4:
		return []string{"Standard_NC24rs_v3"}
	case gpuUpper == "V100" && gpuCount == 2:
		return []string{"Standard_NC12s_v3"}
	case gpuUpper == "V100" && gpuCount == 1:
		return []string{"Standard_NC6s_v3"}

	default:
		return nil
	}
}

// getOnDemandPrice returns on-demand price for a VM size
func getOnDemandPrice(vmSize, gpuType string, gpuCount int) float64 {
	prices := map[string]float64{
		// H100 instances
		"Standard_ND96isr_H100_v5": 36.00,
		"Standard_ND48isr_H100_v5": 18.00,
		"Standard_ND6isr_H100_v5":  4.50,

		// A100 instances
		"Standard_ND96asr_v4":       27.20,
		"Standard_NC96ads_A100_v4":  14.69,
		"Standard_NC48ads_A100_v4":  7.35,
		"Standard_NC24ads_A100_v4":  3.67,

		// A10 instances
		"Standard_NV36ads_A10_v5": 2.90,
		"Standard_NV18ads_A10_v5": 1.45,

		// T4 instances
		"Standard_NC64as_T4_v3": 3.06,
		"Standard_NC4as_T4_v3":  0.526,

		// V100 instances
		"Standard_NC24rs_v3": 9.00,
		"Standard_NC12s_v3":  4.50,
		"Standard_NC6s_v3":   2.25,
	}

	if price, ok := prices[vmSize]; ok {
		return price
	}
	return 5.0 // Default fallback
}

// ScheduledEvent represents an Azure Scheduled Event
type ScheduledEvent struct {
	EventID      string   `json:"EventId"`
	EventType    string   `json:"EventType"` // "Preempt", "Reboot", "Redeploy", etc.
	ResourceType string   `json:"ResourceType"`
	Resources    []string `json:"Resources"`
	EventStatus  string   `json:"EventStatus"`
	NotBefore    string   `json:"NotBefore"` // RFC3339 timestamp
}

// ScheduledEventsResponse represents the response from Azure Scheduled Events API
type ScheduledEventsResponse struct {
	DocumentIncarnation int              `json:"DocumentIncarnation"`
	Events              []ScheduledEvent `json:"Events"`
}

// CheckEvictionFromMetadata checks eviction status from within an Azure VM
// This function should be called from within the VM instance
func CheckEvictionFromMetadata() (bool, *time.Time, error) {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	req, err := http.NewRequest("GET", "http://169.254.169.254/metadata/scheduledevents?api-version=2020-07-01", nil)
	if err != nil {
		return false, nil, err
	}

	req.Header.Set("Metadata", "true")

	resp, err := client.Do(req)
	if err != nil {
		return false, nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, nil, err
	}

	var scheduledEvents ScheduledEventsResponse
	if err := json.Unmarshal(body, &scheduledEvents); err != nil {
		return false, nil, err
	}

	// Check for Preempt events
	for _, event := range scheduledEvents.Events {
		if event.EventType == "Preempt" {
			notBefore, err := time.Parse(time.RFC3339, event.NotBefore)
			if err != nil {
				notBefore = time.Now().Add(30 * time.Second) // Default 30s
			}
			return true, &notBefore, nil
		}
	}

	return false, nil, nil
}

// AcknowledgeScheduledEvent acknowledges a scheduled event to Azure
// This tells Azure that the application has received the notice
func AcknowledgeScheduledEvent(eventID string) error {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	payload := map[string]interface{}{
		"StartRequests": []map[string]string{
			{
				"EventId": eventID,
			},
		},
	}

	jsonPayload, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequest("POST", "http://169.254.169.254/metadata/scheduledevents?api-version=2020-07-01", strings.NewReader(string(jsonPayload)))
	if err != nil {
		return err
	}

	req.Header.Set("Metadata", "true")
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to acknowledge event: status %d", resp.StatusCode)
	}

	return nil
}
