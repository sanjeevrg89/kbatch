package aws

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// EC2API defines the interface for EC2 operations used by SpotProvider.
// This allows for easy mocking in tests.
type EC2API interface {
	DescribeSpotPriceHistory(ctx context.Context, params *ec2.DescribeSpotPriceHistoryInput, optFns ...func(*ec2.Options)) (*ec2.DescribeSpotPriceHistoryOutput, error)
	DescribeInstanceTypeOfferings(ctx context.Context, params *ec2.DescribeInstanceTypeOfferingsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstanceTypeOfferingsOutput, error)
	RequestSpotInstances(ctx context.Context, params *ec2.RequestSpotInstancesInput, optFns ...func(*ec2.Options)) (*ec2.RequestSpotInstancesOutput, error)
	DescribeSpotInstanceRequests(ctx context.Context, params *ec2.DescribeSpotInstanceRequestsInput, optFns ...func(*ec2.Options)) (*ec2.DescribeSpotInstanceRequestsOutput, error)
	DescribeInstances(ctx context.Context, params *ec2.DescribeInstancesInput, optFns ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	TerminateInstances(ctx context.Context, params *ec2.TerminateInstancesInput, optFns ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error)
}

// SpotProvider implements unified.CloudProvider for AWS EC2 Spot Instances
type SpotProvider struct {
	ec2Client EC2API
	region    string
}

// NewSpotProvider creates a new AWS Spot provider
func NewSpotProvider(ctx context.Context, region string) (*SpotProvider, error) {
	if region == "" {
		region = "us-east-1"
	}

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	return &SpotProvider{
		ec2Client: ec2.NewFromConfig(cfg),
		region:    region,
	}, nil
}

// Name returns the provider name
func (p *SpotProvider) Name() string {
	return "AWS Spot"
}

// Type returns the provider type
func (p *SpotProvider) Type() unified.ProviderType {
	return unified.ProviderTypeHyperscalerSpot
}

// GetPricing queries AWS EC2 Spot pricing
func (p *SpotProvider) GetPricing(ctx context.Context, req *unified.PricingRequest) (*unified.PricingResponse, error) {
	startTime := time.Now()

	// Map GPU type to AWS instance types
	instanceTypes := p.mapGPUToInstanceTypes(req.GPUType, req.GPUCount)
	if len(instanceTypes) == 0 {
		return nil, fmt.Errorf("no AWS instance types found for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	// Query spot price history for these instance types
	// Use the last hour of data to get current pricing
	now := time.Now()
	oneHourAgo := now.Add(-1 * time.Hour)

	input := &ec2.DescribeSpotPriceHistoryInput{
		InstanceTypes:       instanceTypes,
		ProductDescriptions: []string{"Linux/UNIX"},
		StartTime:           &oneHourAgo,
		EndTime:             &now,
	}

	// Filter by regions if specified
	if len(req.Regions) > 0 {
		// For simplicity, use the first preferred region
		// In production, would query all regions in parallel
		// Since ec2Client is region-specific, we're already in the right region
	}

	resp, err := p.ec2Client.DescribeSpotPriceHistory(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to query spot prices: %w", err)
	}

	if len(resp.SpotPriceHistory) == 0 {
		return nil, fmt.Errorf("no spot pricing data available")
	}

	// Find the lowest current spot price
	var bestPrice *types.SpotPrice
	lowestPrice := 999999.0

	for i := range resp.SpotPriceHistory {
		price := resp.SpotPriceHistory[i]
		if price.SpotPrice == nil {
			continue
		}

		// Parse price
		var priceFloat float64
		_, err := fmt.Sscanf(*price.SpotPrice, "%f", &priceFloat)
		if err != nil {
			continue
		}

		if priceFloat < lowestPrice {
			lowestPrice = priceFloat
			bestPrice = &resp.SpotPriceHistory[i]
		}
	}

	if bestPrice == nil {
		return nil, fmt.Errorf("no valid spot prices found")
	}

	// Get on-demand price for comparison
	onDemandPrice := p.getOnDemandPrice(bestPrice.InstanceType)

	// Calculate interruption rate (historical data)
	// For this implementation, use a simplified model:
	// Interruption rate = (spot_price / on_demand_price)
	// Lower ratio = lower interruption risk
	interruptionRate := lowestPrice / onDemandPrice
	if interruptionRate > 1.0 {
		interruptionRate = 1.0
	}

	// Check if capacity is currently available
	// This would require calling DescribeInstanceTypeOfferings
	// For now, assume available if recent pricing data exists
	available := time.Since(*bestPrice.Timestamp) < 5*time.Minute

	estimatedCost := lowestPrice * req.DurationHours

	return &unified.PricingResponse{
		Provider:         p.Name(),
		Region:           *bestPrice.AvailabilityZone,
		InstanceType:     string(bestPrice.InstanceType),
		PricePerHour:     lowestPrice,
		SpotPrice:        lowestPrice,
		InterruptionRate: interruptionRate,
		EstimatedCost:    estimatedCost,
		Latency:          time.Since(startTime),
		Available:        available,
	}, nil
}

// CheckAvailability checks if spot capacity is available
func (p *SpotProvider) CheckAvailability(ctx context.Context, req *unified.AvailabilityRequest) (*unified.AvailabilityResponse, error) {
	instanceTypes := p.mapGPUToInstanceTypes(req.GPUType, req.GPUCount)
	if len(instanceTypes) == 0 {
		return &unified.AvailabilityResponse{
			Available: false,
			Message:   fmt.Sprintf("No AWS instance types for %s x%d", req.GPUType, req.GPUCount),
		}, nil
	}

	// Query instance type offerings
	input := &ec2.DescribeInstanceTypeOfferingsInput{
		LocationType: types.LocationTypeAvailabilityZone,
		Filters: []types.Filter{
			{
				Name:   aws.String("instance-type"),
				Values: convertToStrings(instanceTypes),
			},
		},
	}

	resp, err := p.ec2Client.DescribeInstanceTypeOfferings(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to check availability: %w", err)
	}

	if len(resp.InstanceTypeOfferings) == 0 {
		return &unified.AvailabilityResponse{
			Available:     false,
			EstimatedWait: 2 * time.Hour,
			Message:       "No capacity currently available",
		}, nil
	}

	// Collect available regions/zones
	var availableRegions []string
	seenZones := make(map[string]bool)

	for _, offering := range resp.InstanceTypeOfferings {
		if offering.Location != nil && !seenZones[*offering.Location] {
			availableRegions = append(availableRegions, *offering.Location)
			seenZones[*offering.Location] = true
		}
	}

	return &unified.AvailabilityResponse{
		Available:        true,
		EstimatedWait:    0,
		AvailableRegions: availableRegions,
		Message:          fmt.Sprintf("Available in %d zones", len(availableRegions)),
	}, nil
}

// LaunchInstance launches an AWS Spot instance
func (p *SpotProvider) LaunchInstance(ctx context.Context, req *unified.LaunchRequest) (*unified.Instance, error) {
	instanceTypes := p.mapGPUToInstanceTypes(req.GPUType, req.GPUCount)
	if len(instanceTypes) == 0 {
		return nil, fmt.Errorf("no instance types for GPU: %s x%d", req.GPUType, req.GPUCount)
	}

	instanceType := instanceTypes[0]
	if req.InstanceType != "" {
		instanceType = types.InstanceType(req.InstanceType)
	}

	// Build launch specification
	launchSpec := &types.RequestSpotLaunchSpecification{
		ImageId:      aws.String(p.getAMI()),
		InstanceType: instanceType,
		KeyName:      aws.String(req.SSHKeyName),
	}

	// Add network configuration if provided
	if req.VPCConfig != nil && len(req.VPCConfig.SubnetIDs) > 0 {
		launchSpec.SubnetId = aws.String(req.VPCConfig.SubnetIDs[0])
	}

	// Add security groups
	if req.VPCConfig != nil && len(req.VPCConfig.SecurityGroupIDs) > 0 {
		launchSpec.SecurityGroupIds = req.VPCConfig.SecurityGroupIDs
	}

	// Set max price
	var maxPrice *string
	if req.MaxPrice > 0 {
		maxPrice = aws.String(fmt.Sprintf("%.4f", req.MaxPrice))
	}

	// Request spot instance
	input := &ec2.RequestSpotInstancesInput{
		InstanceCount:       aws.Int32(1),
		LaunchSpecification: launchSpec,
		SpotPrice:           maxPrice,
		Type:                types.SpotInstanceTypeOneTime,
	}

	resp, err := p.ec2Client.RequestSpotInstances(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to request spot instance: %w", err)
	}

	if len(resp.SpotInstanceRequests) == 0 {
		return nil, fmt.Errorf("no spot instance request created")
	}

	spotReq := resp.SpotInstanceRequests[0]

	// Wait for instance ID to be assigned (can take a few seconds)
	// In production, would poll for status
	// For now, return with spot request ID

	instance := &unified.Instance{
		InstanceID:   *spotReq.SpotInstanceRequestId,
		Provider:     p.Name(),
		Region:       p.region,
		InstanceType: string(instanceType),
		GPUType:      req.GPUType,
		GPUCount:     req.GPUCount,
		State:        "pending",
		LaunchedAt:   time.Now(),
		SpotInstance: true,
		PricePerHour: req.MaxPrice,
		Tags:         req.Tags,
	}

	return instance, nil
}

// GetInstanceStatus returns the status of a spot instance
func (p *SpotProvider) GetInstanceStatus(ctx context.Context, instanceID string) (*unified.InstanceStatus, error) {
	// Check if this is a spot request ID or instance ID
	var instanceIDs []string

	// Try as spot request first
	spotInput := &ec2.DescribeSpotInstanceRequestsInput{
		SpotInstanceRequestIds: []string{instanceID},
	}

	spotResp, err := p.ec2Client.DescribeSpotInstanceRequests(ctx, spotInput)
	if err == nil && len(spotResp.SpotInstanceRequests) > 0 {
		spotReq := spotResp.SpotInstanceRequests[0]
		if spotReq.InstanceId != nil {
			instanceIDs = []string{*spotReq.InstanceId}
		} else {
			// Still pending
			return &unified.InstanceStatus{
				InstanceID: instanceID,
				State:      "pending",
				Message:    "Waiting for spot instance to be fulfilled",
			}, nil
		}
	} else {
		// Assume it's an instance ID
		instanceIDs = []string{instanceID}
	}

	// Query instance status
	input := &ec2.DescribeInstancesInput{
		InstanceIds: instanceIDs,
	}

	resp, err := p.ec2Client.DescribeInstances(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance status: %w", err)
	}

	if len(resp.Reservations) == 0 || len(resp.Reservations[0].Instances) == 0 {
		return nil, fmt.Errorf("instance not found")
	}

	inst := resp.Reservations[0].Instances[0]

	var runningTime time.Duration
	if inst.LaunchTime != nil {
		runningTime = time.Since(*inst.LaunchTime)
	}

	return &unified.InstanceStatus{
		InstanceID:  instanceID,
		State:       string(inst.State.Name),
		RunningTime: runningTime,
		Message:     fmt.Sprintf("Instance %s", inst.State.Name),
	}, nil
}

// TerminateInstance terminates a spot instance
func (p *SpotProvider) TerminateInstance(ctx context.Context, instanceID string) error {
	input := &ec2.TerminateInstancesInput{
		InstanceIds: []string{instanceID},
	}

	_, err := p.ec2Client.TerminateInstances(ctx, input)
	if err != nil {
		return fmt.Errorf("failed to terminate instance: %w", err)
	}

	return nil
}

// DeployWorkload deploys a workload to the instance (placeholder)
func (p *SpotProvider) DeployWorkload(ctx context.Context, instance *unified.Instance, workload *unified.Workload) error {
	// In production, this would:
	// 1. Wait for instance to be running
	// 2. SSH into instance
	// 3. Pull container image
	// 4. Start workload with proper GPU mapping
	// 5. Set up monitoring

	return fmt.Errorf("workload deployment not yet implemented")
}

// MonitorInterruptions monitors for spot instance interruption warnings
func (p *SpotProvider) MonitorInterruptions(ctx context.Context, instanceID string) (<-chan unified.InterruptionEvent, error) {
	eventChan := make(chan unified.InterruptionEvent)

	go func() {
		defer close(eventChan)

		// AWS provides 2-minute warning via instance metadata
		// Would need to poll metadata service from within the instance
		// For now, this is a placeholder that would be implemented by an agent running on the instance

		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				// Check metadata service for interruption notice
				// http://169.254.169.254/latest/meta-data/spot/instance-action
				// If interruption notice exists, send event
			}
		}
	}()

	return eventChan, nil
}

// mapGPUToInstanceTypes maps a GPU type and count to AWS instance types
func (p *SpotProvider) mapGPUToInstanceTypes(gpuType string, gpuCount int) []types.InstanceType {
	gpuUpper := strings.ToUpper(gpuType)

	// Map GPU types to AWS instance families
	switch {
	case gpuUpper == "H100" && gpuCount == 8:
		return []types.InstanceType{types.InstanceTypeP548xlarge}
	case gpuUpper == "H100":
		return []types.InstanceType{types.InstanceTypeP548xlarge}

	case gpuUpper == "A100" && gpuCount == 8:
		return []types.InstanceType{
			types.InstanceTypeP4d24xlarge,  // 8x A100 40GB
			types.InstanceTypeP4de24xlarge, // 8x A100 80GB
		}
	case gpuUpper == "A100" && gpuCount == 1:
		// No single A100 instance, use smallest multi-GPU
		return []types.InstanceType{types.InstanceTypeP4d24xlarge}

	case gpuUpper == "A10G" && gpuCount == 8:
		return []types.InstanceType{types.InstanceTypeG548xlarge}
	case gpuUpper == "A10G" && gpuCount == 4:
		return []types.InstanceType{types.InstanceTypeG512xlarge}
	case gpuUpper == "A10G" && gpuCount == 1:
		return []types.InstanceType{types.InstanceTypeG5Xlarge}
	case gpuUpper == "A10G":
		return []types.InstanceType{
			types.InstanceTypeG5Xlarge,
			types.InstanceTypeG512xlarge,
			types.InstanceTypeG548xlarge,
		}

	case gpuUpper == "A10" && gpuCount == 1:
		return []types.InstanceType{types.InstanceTypeG5Xlarge}

	case gpuUpper == "L4" && gpuCount == 1:
		return []types.InstanceType{types.InstanceTypeG6Xlarge}

	case gpuUpper == "T4" && gpuCount == 4:
		return []types.InstanceType{types.InstanceTypeG4dn12xlarge}
	case gpuUpper == "T4" && gpuCount == 1:
		return []types.InstanceType{types.InstanceTypeG4dnXlarge}
	case gpuUpper == "T4":
		return []types.InstanceType{
			types.InstanceTypeG4dnXlarge,
			types.InstanceTypeG4dn12xlarge,
		}

	case gpuUpper == "V100" && gpuCount == 8:
		return []types.InstanceType{
			types.InstanceTypeP316xlarge,
			types.InstanceTypeP3dn24xlarge,
		}
	case gpuUpper == "V100" && gpuCount == 4:
		return []types.InstanceType{types.InstanceTypeP38xlarge}
	case gpuUpper == "V100" && gpuCount == 1:
		return []types.InstanceType{types.InstanceTypeP32xlarge}

	default:
		return nil
	}
}

// getOnDemandPrice returns the on-demand price for an instance type
// In production, would query AWS Pricing API
func (p *SpotProvider) getOnDemandPrice(instanceType types.InstanceType) float64 {
	// Hardcoded prices for common GPU instances (as of Oct 2024)
	prices := map[types.InstanceType]float64{
		types.InstanceTypeP548xlarge:    98.32,
		types.InstanceTypeP4d24xlarge:   32.77,
		types.InstanceTypeP4de24xlarge:  40.96,
		types.InstanceTypeG548xlarge:    16.288,
		types.InstanceTypeG512xlarge:    5.672,
		types.InstanceTypeG5Xlarge:      1.006,
		types.InstanceTypeG6Xlarge:      1.12,
		types.InstanceTypeG4dn12xlarge:  3.912,
		types.InstanceTypeG4dnXlarge:    0.526,
		types.InstanceTypeP316xlarge:    24.48,
		types.InstanceTypeP38xlarge:     12.24,
		types.InstanceTypeP32xlarge:     3.06,
		types.InstanceTypeP3dn24xlarge:  31.212,
	}

	if price, ok := prices[instanceType]; ok {
		return price
	}

	return 10.0 // Default fallback
}

// getAMI returns a default AMI for GPU instances
// In production, would query for latest Deep Learning AMI
func (p *SpotProvider) getAMI() string {
	// This is a placeholder - in production would query for:
	// AWS Deep Learning AMI (Ubuntu) or similar
	return "ami-0c55b159cbfafe1f0" // Example AMI ID
}

// convertToStrings converts instance types to string slice
func convertToStrings(instanceTypes []types.InstanceType) []string {
	result := make([]string, len(instanceTypes))
	for i, it := range instanceTypes {
		result[i] = string(it)
	}
	return result
}
