//go:build ignore

package aws

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/unified"
)

// mockEC2Client implements the EC2 API methods we need for testing
type mockEC2Client struct {
	describeSpotPriceHistoryFunc     func(context.Context, *ec2.DescribeSpotPriceHistoryInput, ...func(*ec2.Options)) (*ec2.DescribeSpotPriceHistoryOutput, error)
	describeInstanceTypeOfferingsFunc func(context.Context, *ec2.DescribeInstanceTypeOfferingsInput, ...func(*ec2.Options)) (*ec2.DescribeInstanceTypeOfferingsOutput, error)
	requestSpotInstancesFunc          func(context.Context, *ec2.RequestSpotInstancesInput, ...func(*ec2.Options)) (*ec2.RequestSpotInstancesOutput, error)
	describeSpotInstanceRequestsFunc  func(context.Context, *ec2.DescribeSpotInstanceRequestsInput, ...func(*ec2.Options)) (*ec2.DescribeSpotInstanceRequestsOutput, error)
	describeInstancesFunc             func(context.Context, *ec2.DescribeInstancesInput, ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error)
	terminateInstancesFunc            func(context.Context, *ec2.TerminateInstancesInput, ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error)
}

func (m *mockEC2Client) DescribeSpotPriceHistory(ctx context.Context, input *ec2.DescribeSpotPriceHistoryInput, opts ...func(*ec2.Options)) (*ec2.DescribeSpotPriceHistoryOutput, error) {
	if m.describeSpotPriceHistoryFunc != nil {
		return m.describeSpotPriceHistoryFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func (m *mockEC2Client) DescribeInstanceTypeOfferings(ctx context.Context, input *ec2.DescribeInstanceTypeOfferingsInput, opts ...func(*ec2.Options)) (*ec2.DescribeInstanceTypeOfferingsOutput, error) {
	if m.describeInstanceTypeOfferingsFunc != nil {
		return m.describeInstanceTypeOfferingsFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func (m *mockEC2Client) RequestSpotInstances(ctx context.Context, input *ec2.RequestSpotInstancesInput, opts ...func(*ec2.Options)) (*ec2.RequestSpotInstancesOutput, error) {
	if m.requestSpotInstancesFunc != nil {
		return m.requestSpotInstancesFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func (m *mockEC2Client) DescribeSpotInstanceRequests(ctx context.Context, input *ec2.DescribeSpotInstanceRequestsInput, opts ...func(*ec2.Options)) (*ec2.DescribeSpotInstanceRequestsOutput, error) {
	if m.describeSpotInstanceRequestsFunc != nil {
		return m.describeSpotInstanceRequestsFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func (m *mockEC2Client) DescribeInstances(ctx context.Context, input *ec2.DescribeInstancesInput, opts ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
	if m.describeInstancesFunc != nil {
		return m.describeInstancesFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func (m *mockEC2Client) TerminateInstances(ctx context.Context, input *ec2.TerminateInstancesInput, opts ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error) {
	if m.terminateInstancesFunc != nil {
		return m.terminateInstancesFunc(ctx, input, opts...)
	}
	return nil, errors.New("not implemented")
}

func TestSpotProvider_Name(t *testing.T) {
	provider := &SpotProvider{region: "us-east-1"}
	assert.Equal(t, "AWS Spot", provider.Name())
}

func TestSpotProvider_Type(t *testing.T) {
	provider := &SpotProvider{region: "us-east-1"}
	assert.Equal(t, unified.ProviderTypeHyperscalerSpot, provider.Type())
}

func TestSpotProvider_GetPricing(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.PricingRequest
		mockResponse *ec2.DescribeSpotPriceHistoryOutput
		mockError    error
		wantPrice    float64
		wantError    bool
		checkFields  func(*testing.T, *unified.PricingResponse)
	}{
		{
			name: "A100 pricing in us-east-1",
			request: &unified.PricingRequest{
				GPUType:       "A100",
				GPUCount:      8,
				DurationHours: 1.0,
				Regions:       []string{"us-east-1"},
			},
			mockResponse: &ec2.DescribeSpotPriceHistoryOutput{
				SpotPriceHistory: []types.SpotPrice{
					{
						SpotPrice:        aws.String("2.19"),
						InstanceType:     types.InstanceTypeP4d24xlarge,
						AvailabilityZone: aws.String("us-east-1a"),
						Timestamp:        aws.Time(time.Now()),
					},
				},
			},
			wantPrice: 2.19,
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, "AWS Spot", resp.Provider)
				assert.Equal(t, "us-east-1a", resp.Region)
				assert.Equal(t, "p4d.24xlarge", resp.InstanceType)
				assert.Equal(t, 2.19, resp.SpotPrice)
				assert.True(t, resp.Available)
				assert.Greater(t, resp.InterruptionRate, 0.0)
				assert.LessOrEqual(t, resp.InterruptionRate, 1.0)
			},
		},
		{
			name: "H100 pricing",
			request: &unified.PricingRequest{
				GPUType:       "H100",
				GPUCount:      8,
				DurationHours: 2.0,
			},
			mockResponse: &ec2.DescribeSpotPriceHistoryOutput{
				SpotPriceHistory: []types.SpotPrice{
					{
						SpotPrice:        aws.String("15.50"),
						InstanceType:     types.InstanceTypeP548xlarge,
						AvailabilityZone: aws.String("us-east-1b"),
						Timestamp:        aws.Time(time.Now()),
					},
				},
			},
			wantPrice: 15.50,
			wantError: false,
			checkFields: func(t *testing.T, resp *unified.PricingResponse) {
				assert.Equal(t, 31.00, resp.EstimatedCost) // 15.50 * 2 hours
			},
		},
		{
			name: "no pricing data available",
			request: &unified.PricingRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: &ec2.DescribeSpotPriceHistoryOutput{
				SpotPriceHistory: []types.SpotPrice{},
			},
			wantError: true,
		},
		{
			name: "API error",
			request: &unified.PricingRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockError: errors.New("API rate limit exceeded"),
			wantError: true,
		},
		{
			name: "unsupported GPU type",
			request: &unified.PricingRequest{
				GPUType:  "UNSUPPORTED",
				GPUCount: 1,
			},
			wantError: true,
		},
		{
			name: "multiple prices - selects lowest",
			request: &unified.PricingRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: &ec2.DescribeSpotPriceHistoryOutput{
				SpotPriceHistory: []types.SpotPrice{
					{
						SpotPrice:        aws.String("3.50"),
						InstanceType:     types.InstanceTypeP4d24xlarge,
						AvailabilityZone: aws.String("us-east-1a"),
						Timestamp:        aws.Time(time.Now()),
					},
					{
						SpotPrice:        aws.String("2.10"), // Lowest
						InstanceType:     types.InstanceTypeP4d24xlarge,
						AvailabilityZone: aws.String("us-east-1b"),
						Timestamp:        aws.Time(time.Now()),
					},
					{
						SpotPrice:        aws.String("4.00"),
						InstanceType:     types.InstanceTypeP4d24xlarge,
						AvailabilityZone: aws.String("us-east-1c"),
						Timestamp:        aws.Time(time.Now()),
					},
				},
			},
			wantPrice: 2.10,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockEC2Client{
				describeSpotPriceHistoryFunc: func(ctx context.Context, input *ec2.DescribeSpotPriceHistoryInput, opts ...func(*ec2.Options)) (*ec2.DescribeSpotPriceHistoryOutput, error) {
					if tt.mockError != nil {
						return nil, tt.mockError
					}
					return tt.mockResponse, nil
				},
			}

			provider := &SpotProvider{
				ec2Client: mockClient,
				region:    "us-east-1",
			}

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

func TestSpotProvider_CheckAvailability(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.AvailabilityRequest
		mockResponse *ec2.DescribeInstanceTypeOfferingsOutput
		mockError    error
		wantAvail    bool
		wantRegions  int
	}{
		{
			name: "A100 available in multiple zones",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: &ec2.DescribeInstanceTypeOfferingsOutput{
				InstanceTypeOfferings: []types.InstanceTypeOffering{
					{InstanceType: types.InstanceTypeP4d24xlarge, Location: aws.String("us-east-1a")},
					{InstanceType: types.InstanceTypeP4d24xlarge, Location: aws.String("us-east-1b")},
					{InstanceType: types.InstanceTypeP4d24xlarge, Location: aws.String("us-east-1c")},
				},
			},
			wantAvail:   true,
			wantRegions: 3,
		},
		{
			name: "no capacity available",
			request: &unified.AvailabilityRequest{
				GPUType:  "H100",
				GPUCount: 8,
			},
			mockResponse: &ec2.DescribeInstanceTypeOfferingsOutput{
				InstanceTypeOfferings: []types.InstanceTypeOffering{},
			},
			wantAvail:   false,
			wantRegions: 0,
		},
		{
			name: "API error",
			request: &unified.AvailabilityRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockError: errors.New("service unavailable"),
			wantAvail: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockEC2Client{
				describeInstanceTypeOfferingsFunc: func(ctx context.Context, input *ec2.DescribeInstanceTypeOfferingsInput, opts ...func(*ec2.Options)) (*ec2.DescribeInstanceTypeOfferingsOutput, error) {
					if tt.mockError != nil {
						return nil, tt.mockError
					}
					return tt.mockResponse, nil
				},
			}

			provider := &SpotProvider{
				ec2Client: mockClient,
				region:    "us-east-1",
			}

			ctx := context.Background()
			resp, err := provider.CheckAvailability(ctx, tt.request)

			if tt.mockError != nil {
				assert.Error(t, err)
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

func TestSpotProvider_LaunchInstance(t *testing.T) {
	tests := []struct {
		name         string
		request      *unified.LaunchRequest
		mockResponse *ec2.RequestSpotInstancesOutput
		mockError    error
		wantError    bool
		checkResult  func(*testing.T, *unified.Instance)
	}{
		{
			name: "successful launch",
			request: &unified.LaunchRequest{
				GPUType:      "A100",
				GPUCount:     8,
				Region:       "us-east-1",
				SpotInstance: true,
				MaxPrice:     5.0,
				SSHKeyName:   "my-key",
			},
			mockResponse: &ec2.RequestSpotInstancesOutput{
				SpotInstanceRequests: []types.SpotInstanceRequest{
					{
						SpotInstanceRequestId: aws.String("sir-12345"),
						State:                 types.SpotInstanceStateOpen,
					},
				},
			},
			wantError: false,
			checkResult: func(t *testing.T, inst *unified.Instance) {
				assert.Equal(t, "sir-12345", inst.InstanceID)
				assert.Equal(t, "AWS Spot", inst.Provider)
				assert.Equal(t, "us-east-1", inst.Region)
				assert.True(t, inst.SpotInstance)
				assert.Equal(t, "A100", inst.GPUType)
				assert.Equal(t, 8, inst.GPUCount)
			},
		},
		{
			name: "launch with VPC config",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
				VPCConfig: &unified.VPCConfig{
					VPCID:            "vpc-123",
					SubnetIDs:        []string{"subnet-abc"},
					SecurityGroupIDs: []string{"sg-xyz"},
				},
			},
			mockResponse: &ec2.RequestSpotInstancesOutput{
				SpotInstanceRequests: []types.SpotInstanceRequest{
					{SpotInstanceRequestId: aws.String("sir-67890")},
				},
			},
			wantError: false,
		},
		{
			name: "API error - capacity exceeded",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockError: errors.New("InsufficientInstanceCapacity"),
			wantError: true,
		},
		{
			name: "no instance request created",
			request: &unified.LaunchRequest{
				GPUType:  "A100",
				GPUCount: 8,
			},
			mockResponse: &ec2.RequestSpotInstancesOutput{
				SpotInstanceRequests: []types.SpotInstanceRequest{},
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockEC2Client{
				requestSpotInstancesFunc: func(ctx context.Context, input *ec2.RequestSpotInstancesInput, opts ...func(*ec2.Options)) (*ec2.RequestSpotInstancesOutput, error) {
					if tt.mockError != nil {
						return nil, tt.mockError
					}
					return tt.mockResponse, nil
				},
			}

			provider := &SpotProvider{
				ec2Client: mockClient,
				region:    "us-east-1",
			}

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

func TestSpotProvider_GetInstanceStatus(t *testing.T) {
	now := time.Now()
	oneHourAgo := now.Add(-1 * time.Hour)

	tests := []struct {
		name              string
		instanceID        string
		mockSpotResp      *ec2.DescribeSpotInstanceRequestsOutput
		mockInstanceResp  *ec2.DescribeInstancesOutput
		wantState         string
		wantRunningTime   bool
	}{
		{
			name:       "running instance",
			instanceID: "i-123456",
			mockSpotResp: &ec2.DescribeSpotInstanceRequestsOutput{
				SpotInstanceRequests: []types.SpotInstanceRequest{
					{
						InstanceId: aws.String("i-123456"),
						State:      types.SpotInstanceStateActive,
					},
				},
			},
			mockInstanceResp: &ec2.DescribeInstancesOutput{
				Reservations: []types.Reservation{
					{
						Instances: []types.Instance{
							{
								InstanceId: aws.String("i-123456"),
								State:      &types.InstanceState{Name: types.InstanceStateNameRunning},
								LaunchTime: &oneHourAgo,
							},
						},
					},
				},
			},
			wantState:       "running",
			wantRunningTime: true,
		},
		{
			name:       "pending spot request",
			instanceID: "sir-12345",
			mockSpotResp: &ec2.DescribeSpotInstanceRequestsOutput{
				SpotInstanceRequests: []types.SpotInstanceRequest{
					{
						SpotInstanceRequestId: aws.String("sir-12345"),
						State:                 types.SpotInstanceStateOpen,
					},
				},
			},
			wantState: "pending",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockEC2Client{
				describeSpotInstanceRequestsFunc: func(ctx context.Context, input *ec2.DescribeSpotInstanceRequestsInput, opts ...func(*ec2.Options)) (*ec2.DescribeSpotInstanceRequestsOutput, error) {
					return tt.mockSpotResp, nil
				},
				describeInstancesFunc: func(ctx context.Context, input *ec2.DescribeInstancesInput, opts ...func(*ec2.Options)) (*ec2.DescribeInstancesOutput, error) {
					if tt.mockInstanceResp != nil {
						return tt.mockInstanceResp, nil
					}
					return nil, errors.New("instance not found")
				},
			}

			provider := &SpotProvider{
				ec2Client: mockClient,
				region:    "us-east-1",
			}

			ctx := context.Background()
			status, err := provider.GetInstanceStatus(ctx, tt.instanceID)

			require.NoError(t, err)
			require.NotNil(t, status)
			assert.Equal(t, tt.wantState, status.State)

			if tt.wantRunningTime {
				assert.Greater(t, status.RunningTime, time.Duration(0))
			}
		})
	}
}

func TestSpotProvider_TerminateInstance(t *testing.T) {
	tests := []struct {
		name       string
		instanceID string
		mockError  error
		wantError  bool
	}{
		{
			name:       "successful termination",
			instanceID: "i-123456",
			wantError:  false,
		},
		{
			name:       "API error",
			instanceID: "i-123456",
			mockError:  errors.New("InvalidInstanceID.NotFound"),
			wantError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockClient := &mockEC2Client{
				terminateInstancesFunc: func(ctx context.Context, input *ec2.TerminateInstancesInput, opts ...func(*ec2.Options)) (*ec2.TerminateInstancesOutput, error) {
					if tt.mockError != nil {
						return nil, tt.mockError
					}
					return &ec2.TerminateInstancesOutput{}, nil
				},
			}

			provider := &SpotProvider{
				ec2Client: mockClient,
				region:    "us-east-1",
			}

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

func TestSpotProvider_MapGPUToInstanceTypes(t *testing.T) {
	tests := []struct {
		gpuType   string
		gpuCount  int
		wantTypes []types.InstanceType
	}{
		{
			gpuType:   "H100",
			gpuCount:  8,
			wantTypes: []types.InstanceType{types.InstanceTypeP548xlarge},
		},
		{
			gpuType:   "A100",
			gpuCount:  8,
			wantTypes: []types.InstanceType{types.InstanceTypeP4d24xlarge, types.InstanceTypeP4de24xlarge},
		},
		{
			gpuType:   "A10G",
			gpuCount:  1,
			wantTypes: []types.InstanceType{types.InstanceTypeG5Xlarge},
		},
		{
			gpuType:   "T4",
			gpuCount:  4,
			wantTypes: []types.InstanceType{types.InstanceTypeG4dn12xlarge},
		},
		{
			gpuType:   "V100",
			gpuCount:  8,
			wantTypes: []types.InstanceType{types.InstanceTypeP316xlarge, types.InstanceTypeP3dn24xlarge},
		},
		{
			gpuType:   "UNSUPPORTED",
			gpuCount:  1,
			wantTypes: nil,
		},
	}

	provider := &SpotProvider{}
	for _, tt := range tests {
		t.Run(tt.gpuType, func(t *testing.T) {
			result := provider.mapGPUToInstanceTypes(tt.gpuType, tt.gpuCount)
			assert.Equal(t, tt.wantTypes, result)
		})
	}
}

func TestSpotProvider_GetOnDemandPrice(t *testing.T) {
	provider := &SpotProvider{}

	tests := []struct {
		instanceType types.InstanceType
		wantPrice    float64
	}{
		{types.InstanceTypeP548xlarge, 98.32},
		{types.InstanceTypeP4d24xlarge, 32.77},
		{types.InstanceTypeG548xlarge, 16.288},
		{types.InstanceTypeG4dnXlarge, 0.526},
		{"unknown-type", 10.0}, // Fallback
	}

	for _, tt := range tests {
		t.Run(string(tt.instanceType), func(t *testing.T) {
			price := provider.getOnDemandPrice(tt.instanceType)
			assert.Equal(t, tt.wantPrice, price)
		})
	}
}

func TestSpotProvider_MonitorInterruptions(t *testing.T) {
	provider := &SpotProvider{
		region: "us-east-1",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	eventChan, err := provider.MonitorInterruptions(ctx, "i-123456")
	require.NoError(t, err)
	require.NotNil(t, eventChan)

	// Should not block and eventually close
	select {
	case <-eventChan:
		// Channel should eventually close
	case <-time.After(200 * time.Millisecond):
		t.Fatal("expected event channel to close")
	}
}
