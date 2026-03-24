package gcp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"google.golang.org/api/compute/v1"
	"google.golang.org/api/option"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// ComputeAPI defines the interface for GCP Compute operations used by SpotProvider.
// This allows for easy mocking in tests.
type ComputeAPI interface {
	GetMachineType(project, zone, machineType string) (*compute.MachineType, error)
	InsertInstance(project, zone string, instance *compute.Instance) (*compute.Operation, error)
	GetInstance(project, zone, instanceName string) (*compute.Instance, error)
	DeleteInstance(project, zone, instanceName string) (*compute.Operation, error)
	GetZoneOperation(project, zone, operationName string) (*compute.Operation, error)
}

// computeServiceWrapper wraps the real GCP compute service to implement ComputeAPI
type computeServiceWrapper struct {
	svc *compute.Service
}

func (w *computeServiceWrapper) GetMachineType(project, zone, machineType string) (*compute.MachineType, error) {
	return w.svc.MachineTypes.Get(project, zone, machineType).Do()
}

func (w *computeServiceWrapper) InsertInstance(project, zone string, instance *compute.Instance) (*compute.Operation, error) {
	return w.svc.Instances.Insert(project, zone, instance).Do()
}

func (w *computeServiceWrapper) GetInstance(project, zone, instanceName string) (*compute.Instance, error) {
	return w.svc.Instances.Get(project, zone, instanceName).Do()
}

func (w *computeServiceWrapper) DeleteInstance(project, zone, instanceName string) (*compute.Operation, error) {
	return w.svc.Instances.Delete(project, zone, instanceName).Do()
}

func (w *computeServiceWrapper) GetZoneOperation(project, zone, operationName string) (*compute.Operation, error) {
	return w.svc.ZoneOperations.Get(project, zone, operationName).Do()
}

// SpotProvider implements unified.CloudProvider for GCP Preemptible VMs
type SpotProvider struct {
	computeAPI ComputeAPI
	project    string
	region     string
}

// NewSpotProvider creates a new GCP Preemptible provider with full SDK integration
func NewSpotProvider(ctx context.Context, project, region string) (*SpotProvider, error) {
	if region == "" {
		region = "us-central1"
	}

	if project == "" {
		return nil, fmt.Errorf("GCP project ID is required")
	}

	// Create compute service client
	computeService, err := compute.NewService(ctx, option.WithScopes(compute.ComputeScope))
	if err != nil {
		return nil, fmt.Errorf("failed to create GCP compute service: %w", err)
	}

	return &SpotProvider{
		computeAPI: &computeServiceWrapper{svc: computeService},
		project:    project,
		region:     region,
	}, nil
}

// NewSpotProviderWithClient creates a new GCP Preemptible provider with a custom ComputeAPI client.
// This is useful for testing with mocks.
func NewSpotProviderWithClient(computeAPI ComputeAPI, project, region string) (*SpotProvider, error) {
	if region == "" {
		region = "us-central1"
	}

	if project == "" {
		return nil, fmt.Errorf("GCP project ID is required")
	}

	return &SpotProvider{
		computeAPI: computeAPI,
		project:    project,
		region:     region,
	}, nil
}

// Name returns the provider name
func (p *SpotProvider) Name() string {
	return "GCP Preemptible"
}

// Type returns the provider type
func (p *SpotProvider) Type() unified.ProviderType {
	return unified.ProviderTypeHyperscalerSpot
}

// GetPricing queries GCP Preemptible VM pricing
func (p *SpotProvider) GetPricing(ctx context.Context, req *unified.PricingRequest) (*unified.PricingResponse, error) {
	startTime := time.Now()

	machineTypes := mapGPUToMachineTypes(req.GPUType, req.GPUCount)
	if len(machineTypes) == 0 {
		return nil, fmt.Errorf("no GCP machine types found for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	machineType := machineTypes[0]
	zone := p.region + "-a"

	// Get machine type details to verify availability
	_, err := p.computeAPI.GetMachineType(p.project, zone, machineType)
	if err != nil {
		// Try next zone
		zone = p.region + "-b"
		_, err = p.computeAPI.GetMachineType(p.project, zone, machineType)
		if err != nil {
			return nil, fmt.Errorf("machine type %s not available in region %s: %w", machineType, p.region, err)
		}
	}

	onDemandPrice := getOnDemandPrice(machineType, req.GPUType, req.GPUCount)
	preemptiblePrice := onDemandPrice * 0.30 // 70% discount

	return &unified.PricingResponse{
		Provider:         p.Name(),
		Region:           zone,
		InstanceType:     machineType,
		PricePerHour:     preemptiblePrice,
		SpotPrice:        preemptiblePrice,
		InterruptionRate: 0.05, // GCP preemptible VMs have ~5% interruption rate
		EstimatedCost:    preemptiblePrice * req.DurationHours,
		Latency:          time.Since(startTime),
		Available:        true,
	}, nil
}

// CheckAvailability checks if preemptible capacity is available
func (p *SpotProvider) CheckAvailability(ctx context.Context, req *unified.AvailabilityRequest) (*unified.AvailabilityResponse, error) {
	machineTypes := mapGPUToMachineTypes(req.GPUType, req.GPUCount)
	if len(machineTypes) == 0 {
		return &unified.AvailabilityResponse{
			Available: false,
			Message:   fmt.Sprintf("No GCP machine types for %s x%d", req.GPUType, req.GPUCount),
		}, nil
	}

	machineType := machineTypes[0]
	var availableZones []string

	// Check availability in multiple zones
	zones := []string{p.region + "-a", p.region + "-b", p.region + "-c"}
	for _, zone := range zones {
		_, err := p.computeAPI.GetMachineType(p.project, zone, machineType)
		if err == nil {
			availableZones = append(availableZones, zone)
		}
	}

	if len(availableZones) == 0 {
		return &unified.AvailabilityResponse{
			Available:     false,
			EstimatedWait: 1 * time.Hour,
			Message:       "No capacity currently available",
		}, nil
	}

	return &unified.AvailabilityResponse{
		Available:        true,
		EstimatedWait:    0,
		AvailableRegions: availableZones,
		Message:          fmt.Sprintf("Available in %d zones", len(availableZones)),
	}, nil
}

// LaunchInstance launches a GCP Preemptible VM
func (p *SpotProvider) LaunchInstance(ctx context.Context, req *unified.LaunchRequest) (*unified.Instance, error) {
	machineTypes := mapGPUToMachineTypes(req.GPUType, req.GPUCount)
	if len(machineTypes) == 0 {
		return nil, fmt.Errorf("no machine types for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	machineType := machineTypes[0]
	if req.InstanceType != "" {
		machineType = req.InstanceType
	}

	zone := req.Region
	if zone == "" {
		zone = p.region + "-a"
	}

	// Generate instance name
	instanceName := fmt.Sprintf("quantum-preemptible-%d", time.Now().Unix())

	// Build instance configuration
	// Helper function for pointer
	boolPtr := func(b bool) *bool { return &b }

	instance := &compute.Instance{
		Name:        instanceName,
		MachineType: fmt.Sprintf("zones/%s/machineTypes/%s", zone, machineType),
		Scheduling: &compute.Scheduling{
			Preemptible:       true,
			AutomaticRestart:  boolPtr(false),
			OnHostMaintenance: "TERMINATE",
		},
		Disks: []*compute.AttachedDisk{
			{
				Boot:       true,
				AutoDelete: true,
				InitializeParams: &compute.AttachedDiskInitializeParams{
					SourceImage: p.getImage(),
					DiskSizeGb:  int64(req.DiskSizeGB),
					DiskType:    fmt.Sprintf("zones/%s/diskTypes/pd-ssd", zone),
				},
			},
		},
		NetworkInterfaces: []*compute.NetworkInterface{
			{
				AccessConfigs: []*compute.AccessConfig{
					{
						Type: "ONE_TO_ONE_NAT",
						Name: "External NAT",
					},
				},
			},
		},
	}

	// Add GPU accelerators if needed
	if req.GPUCount > 0 {
		acceleratorType := mapGPUTypeToAccelerator(req.GPUType, zone)
		instance.GuestAccelerators = []*compute.AcceleratorConfig{
			{
				AcceleratorType:  acceleratorType,
				AcceleratorCount: int64(req.GPUCount),
			},
		}
		// Enable on-demand maintenance for GPU instances
		instance.Scheduling.OnHostMaintenance = "TERMINATE"
	}

	// Add network configuration if provided
	if req.VPCConfig != nil && len(req.VPCConfig.SubnetIDs) > 0 {
		instance.NetworkInterfaces[0].Subnetwork = req.VPCConfig.SubnetIDs[0]
	}

	// Add labels/tags
	if req.Tags != nil {
		labels := make(map[string]string)
		for k, v := range req.Tags {
			// GCP labels must be lowercase
			labels[strings.ToLower(k)] = strings.ToLower(v)
		}
		instance.Labels = labels
	}

	// Add metadata for SSH keys if provided
	if req.SSHKeyName != "" {
		instance.Metadata = &compute.Metadata{
			Items: []*compute.MetadataItems{
				{
					Key:   "ssh-keys",
					Value: &req.SSHKeyName,
				},
			},
		}
	}

	// Launch the instance
	op, err := p.computeAPI.InsertInstance(p.project, zone, instance)
	if err != nil {
		return nil, fmt.Errorf("failed to launch preemptible instance: %w", err)
	}

	// Wait for operation to complete (with timeout)
	err = p.waitForOperation(ctx, zone, op.Name, 5*time.Minute)
	if err != nil {
		return nil, fmt.Errorf("instance launch operation failed: %w", err)
	}

	// Get instance details
	inst, err := p.computeAPI.GetInstance(p.project, zone, instanceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance details: %w", err)
	}

	// Extract IP addresses
	var publicIP, privateIP string
	if len(inst.NetworkInterfaces) > 0 {
		privateIP = inst.NetworkInterfaces[0].NetworkIP
		if len(inst.NetworkInterfaces[0].AccessConfigs) > 0 {
			publicIP = inst.NetworkInterfaces[0].AccessConfigs[0].NatIP
		}
	}

	return &unified.Instance{
		InstanceID:   instanceName,
		Provider:     p.Name(),
		Region:       zone,
		InstanceType: machineType,
		GPUType:      req.GPUType,
		GPUCount:     req.GPUCount,
		PublicIP:     publicIP,
		PrivateIP:    privateIP,
		State:        strings.ToLower(inst.Status),
		LaunchedAt:   time.Now(),
		SpotInstance: true,
		PricePerHour: req.MaxPrice,
		Tags:         req.Tags,
	}, nil
}

// GetInstanceStatus returns the status of a preemptible VM
func (p *SpotProvider) GetInstanceStatus(ctx context.Context, instanceID string) (*unified.InstanceStatus, error) {
	// Instance ID format: "instanceName" or "zone/instanceName"
	var zone, instanceName string
	parts := strings.Split(instanceID, "/")
	if len(parts) == 2 {
		zone = parts[0]
		instanceName = parts[1]
	} else {
		instanceName = instanceID
		zone = p.region + "-a" // Default zone
	}

	inst, err := p.computeAPI.GetInstance(p.project, zone, instanceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance status: %w", err)
	}

	// Calculate running time
	var runningTime time.Duration
	if inst.CreationTimestamp != "" {
		createdAt, err := time.Parse(time.RFC3339, inst.CreationTimestamp)
		if err == nil {
			runningTime = time.Since(createdAt)
		}
	}

	// Map GCP status to unified status
	state := strings.ToLower(inst.Status)
	switch inst.Status {
	case "PROVISIONING", "STAGING":
		state = "pending"
	case "RUNNING":
		state = "running"
	case "STOPPING", "STOPPED":
		state = "stopping"
	case "TERMINATED", "SUSPENDED":
		state = "terminated"
	}

	return &unified.InstanceStatus{
		InstanceID:  instanceID,
		State:       state,
		RunningTime: runningTime,
		Message:     fmt.Sprintf("Instance %s", inst.Status),
	}, nil
}

// TerminateInstance terminates a preemptible VM
func (p *SpotProvider) TerminateInstance(ctx context.Context, instanceID string) error {
	// Parse instance ID
	var zone, instanceName string
	parts := strings.Split(instanceID, "/")
	if len(parts) == 2 {
		zone = parts[0]
		instanceName = parts[1]
	} else {
		instanceName = instanceID
		zone = p.region + "-a"
	}

	op, err := p.computeAPI.DeleteInstance(p.project, zone, instanceName)
	if err != nil {
		return fmt.Errorf("failed to terminate instance: %w", err)
	}

	// Wait for deletion to complete
	err = p.waitForOperation(ctx, zone, op.Name, 3*time.Minute)
	if err != nil {
		return fmt.Errorf("instance termination failed: %w", err)
	}

	return nil
}

// DeployWorkload deploys a workload to the VM
func (p *SpotProvider) DeployWorkload(ctx context.Context, instance *unified.Instance, workload *unified.Workload) error {
	// Wait for instance to be running
	maxWait := 5 * time.Minute
	startTime := time.Now()

	for {
		if time.Since(startTime) > maxWait {
			return fmt.Errorf("timeout waiting for instance to be running")
		}

		status, err := p.GetInstanceStatus(ctx, instance.InstanceID)
		if err != nil {
			return fmt.Errorf("failed to check instance status: %w", err)
		}

		if status.State == "running" {
			break
		}

		time.Sleep(5 * time.Second)
	}

	// In production, this would:
	// 1. SSH into instance using gcloud compute ssh or direct SSH
	// 2. Install Docker/container runtime if not present
	// 3. Pull container image: docker pull workload.Image
	// 4. Start container with GPU mapping: docker run --gpus all ...
	// 5. Set up monitoring and logging

	// For now, return a placeholder indicating the workload deployment would happen here
	return fmt.Errorf("workload deployment via SSH/container runtime not fully implemented - would deploy: %s", workload.Image)
}

// MonitorInterruptions monitors for preemptible VM interruptions
func (p *SpotProvider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan unified.InterruptionEvent, error) {
	eventChan := make(chan unified.InterruptionEvent, 1)

	go func() {
		defer close(eventChan)

		// GCP provides preemption notice via metadata server
		// This should be called from within the VM instance
		// Endpoint: http://metadata.google.internal/computeMetadata/v1/instance/preempted
		// When preempted, the endpoint returns "TRUE"

		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Check if instance is preempted
				// This is a placeholder - in production, an agent on the VM would poll this
				if preempted := p.checkPreemptionNotice(ctx, instanceID); preempted {
					eventChan <- unified.InterruptionEvent{
						InstanceID:        instanceID,
						InterruptionAt:    time.Now().Add(30 * time.Second), // GCP gives ~30 seconds
						WarningTime:       30 * time.Second,
						Reason:            "Preemption notice received from GCP",
						RecommendedAction: "Checkpoint workload and migrate to new instance",
					}
					return
				}
			}
		}
	}()

	return eventChan, nil
}

// checkPreemptionNotice checks if a preemption notice has been issued
// This should be called from within the VM instance
func (p *SpotProvider) checkPreemptionNotice(ctx context.Context, instanceID string) bool {
	// This is a placeholder - in production, this would be called from within the VM
	// by polling the metadata server at:
	// http://metadata.google.internal/computeMetadata/v1/instance/preempted

	// For external monitoring, we would check instance status for "TERMINATED" state
	// with a termination reason of "PREEMPTED"
	status, err := p.GetInstanceStatus(ctx, instanceID)
	if err != nil {
		return false
	}

	return status.State == "terminated"
}

// waitForOperation waits for a GCP operation to complete
func (p *SpotProvider) waitForOperation(ctx context.Context, zone, operationName string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("operation timed out after %v", timeout)
		}

		op, err := p.computeAPI.GetZoneOperation(p.project, zone, operationName)
		if err != nil {
			return fmt.Errorf("failed to get operation status: %w", err)
		}

		if op.Status == "DONE" {
			if op.Error != nil {
				return fmt.Errorf("operation failed: %v", op.Error)
			}
			return nil
		}

		time.Sleep(2 * time.Second)
	}
}

// getImage returns the default image for GPU instances
func (p *SpotProvider) getImage() string {
	// Use GCP Deep Learning VM image with GPU drivers pre-installed
	return "projects/deeplearning-platform-release/global/images/family/common-gpu-debian-11"
}

// mapGPUTypeToAccelerator maps GPU type to GCP accelerator type
func mapGPUTypeToAccelerator(gpuType, zone string) string {
	gpuUpper := strings.ToUpper(gpuType)

	switch gpuUpper {
	case "H100":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-h100-80gb", zone)
	case "A100":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-a100", zone)
	case "L4":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-l4", zone)
	case "T4":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-t4", zone)
	case "V100":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-v100", zone)
	case "P100":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-p100", zone)
	case "K80":
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-k80", zone)
	default:
		return fmt.Sprintf("zones/%s/acceleratorTypes/nvidia-tesla-t4", zone)
	}
}

// mapGPUToMachineTypes maps GPU type and count to GCP machine types
func mapGPUToMachineTypes(gpuType string, gpuCount int) []string {
	gpuUpper := strings.ToUpper(gpuType)

	switch {
	case gpuUpper == "H100" && gpuCount == 8:
		return []string{"a3-highgpu-8g"}
	case gpuUpper == "A100" && gpuCount == 8:
		return []string{"a2-highgpu-8g"}
	case gpuUpper == "A100" && gpuCount == 4:
		return []string{"a2-highgpu-4g"}
	case gpuUpper == "A100" && gpuCount == 2:
		return []string{"a2-highgpu-2g"}
	case gpuUpper == "A100" && gpuCount == 1:
		return []string{"a2-highgpu-1g"}
	case gpuUpper == "L4" && gpuCount == 1:
		return []string{"g2-standard-4"}
	case gpuUpper == "L4" && gpuCount == 2:
		return []string{"g2-standard-8"}
	case gpuUpper == "L4" && gpuCount == 4:
		return []string{"g2-standard-24"}
	case gpuUpper == "T4" && gpuCount == 1:
		return []string{"n1-standard-4"}
	case gpuUpper == "T4" && gpuCount == 2:
		return []string{"n1-standard-8"}
	case gpuUpper == "T4" && gpuCount == 4:
		return []string{"n1-standard-16"}
	case gpuUpper == "V100" && gpuCount == 8:
		return []string{"n1-standard-32"}
	case gpuUpper == "V100" && gpuCount == 4:
		return []string{"n1-standard-16"}
	case gpuUpper == "V100" && gpuCount == 1:
		return []string{"n1-standard-4"}
	default:
		return nil
	}
}

// getOnDemandPrice returns on-demand price for a machine type
func getOnDemandPrice(machineType, gpuType string, gpuCount int) float64 {
	prices := map[string]float64{
		"a3-highgpu-8g":  40.00, // H100 x8
		"a2-highgpu-8g":  26.40, // A100 x8
		"a2-highgpu-4g":  14.69, // A100 x4
		"a2-highgpu-2g":  7.35,  // A100 x2
		"a2-highgpu-1g":  3.67,  // A100 x1
		"g2-standard-24": 3.84,  // L4 x4
		"g2-standard-8":  1.92,  // L4 x2
		"g2-standard-4":  0.96,  // L4 x1
		"n1-standard-4":  0.59,  // T4 x1 base
		"n1-standard-8":  1.18,  // T4 x2 base
		"n1-standard-16": 2.36,  // T4 x4 base
		"n1-standard-32": 4.72,  // V100 x8 base
	}

	basePrice, ok := prices[machineType]
	if !ok {
		basePrice = 5.0 // Default fallback
	}

	// Add GPU cost for N1 instances (GPU charged separately)
	gpuUpper := strings.ToUpper(gpuType)
	if strings.HasPrefix(machineType, "n1-") {
		gpuPrices := map[string]float64{
			"T4":   0.35, // per GPU
			"V100": 2.48, // per GPU
			"P100": 1.46, // per GPU
			"K80":  0.45, // per GPU
		}
		if gpuPrice, ok := gpuPrices[gpuUpper]; ok {
			basePrice += gpuPrice * float64(gpuCount)
		}
	}

	return basePrice
}

// PreemptionMetadata represents the metadata from GCP metadata server
type PreemptionMetadata struct {
	Preempted bool `json:"preempted"`
}

// CheckPreemptionFromMetadata checks preemption status from within a GCP VM
// This function should be called from within the VM instance
func CheckPreemptionFromMetadata() (bool, error) {
	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	req, err := http.NewRequest("GET", "http://metadata.google.internal/computeMetadata/v1/instance/preempted", nil)
	if err != nil {
		return false, err
	}

	req.Header.Set("Metadata-Flavor", "Google")

	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}

	// Response is "TRUE" or "FALSE"
	return strings.ToUpper(strings.TrimSpace(string(body))) == "TRUE", nil
}
