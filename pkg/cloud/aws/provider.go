package aws

import (
	"context"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	"github.com/sirupsen/logrus"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
)

// AWSProvider implements cloud.ClusterProvider for AWS
type AWSProvider struct {
	region    string
	accountID string
	stsClient *sts.Client
	config    aws.Config
	logger    *logrus.Logger
}

// NewAWSProvider creates a new AWS cluster provider
func NewAWSProvider(region string) (*AWSProvider, error) {
	if region == "" {
		region = "us-east-1" // Default region
	}

	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})

	// Use a short timeout for config loading to avoid hanging in tests
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	stsClient := sts.NewFromConfig(cfg)

	// Try to get account ID, but don't fail if we can't
	// Use a short timeout to avoid hanging when no credentials are available
	ctx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var accountID string
	stsOutput, err := stsClient.GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err == nil {
		accountID = aws.ToString(stsOutput.Account)
	} else {
		logger.WithError(err).Warn("Failed to get AWS account ID (may not have credentials yet)")
		accountID = "unknown"
	}

	return &AWSProvider{
		region:    region,
		accountID: accountID,
		stsClient: stsClient,
		config:    cfg,
		logger:    logger,
	}, nil
}

// CreateCluster creates an EKS cluster with all required components
//
// DEPRECATED: Cluster creation should be managed by Terraform or EKS CLI.
// This method is kept for backward compatibility but should not be used in production.
// Use Terraform modules or eksctl for cluster provisioning instead.
//
// For production deployments, use:
// - Terraform with the EKS module: https://github.com/terraform-aws-modules/terraform-aws-eks
// - eksctl: https://eksctl.io/
//
// Example Terraform usage:
// terraform {
//   required_providers {
//     aws = {
//       source  = "hashicorp/aws"
//       version = "~> 5.0"
//     }
//   }
// }
//
// module "eks" {
//   source  = "terraform-aws-modules/eks/aws"
//   version = "~> 19.0"
//
//   cluster_name    = var.cluster_name
//   cluster_version = var.cluster_version
//
//   vpc_id     = module.vpc.vpc_id
//   subnet_ids = module.vpc.private_subnets
//
//   # Enable EFA for HPC workloads
//   enable_irsa = true
//
//   cluster_addons = {
//     aws-ebs-csi-driver = {
//       most_recent = true
//     }
//   }
// }
func (p *AWSProvider) CreateCluster(ctx context.Context, config *cloud.ClusterConfig) error {
	p.logger.WithFields(logrus.Fields{
		"cluster": config.Name,
		"region":  p.region,
	}).Warn("EKS cluster creation via API is deprecated. Use Terraform or eksctl instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.CreateCluster",
		Message: "EKS cluster creation should be managed by Terraform or eksctl",
		Documentation: "https://github.com/terraform-aws-modules/terraform-aws-eks",
	}
}

// DeleteCluster deletes an EKS cluster and associated resources
//
// DEPRECATED: Cluster deletion should be managed by Terraform or EKS CLI.
// This method is kept for backward compatibility but should not be used in production.
//
// To delete a cluster:
// - Terraform: terraform destroy
// - eksctl: eksctl delete cluster --name=<cluster-name> --region=<region>
func (p *AWSProvider) DeleteCluster(ctx context.Context, name string) error {
	p.logger.WithFields(logrus.Fields{
		"cluster": name,
		"region":  p.region,
	}).Warn("EKS cluster deletion via API is deprecated. Use Terraform or eksctl instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.DeleteCluster",
		Message: "EKS cluster deletion should be managed by Terraform or eksctl",
		Documentation: "https://eksctl.io",
	}
}

// GetClusterStatus returns the current status of an EKS cluster
//
// This is a critical function that checks:
// - Cluster existence
// - Cluster health status
// - Endpoint availability
// - Node counts
//
// Note: This implementation requires the AWS EKS SDK. For now, it returns
// a placeholder status. To fully implement, add the EKS SDK dependency:
// go get github.com/aws/aws-sdk-go-v2/service/eks
func (p *AWSProvider) GetClusterStatus(ctx context.Context, name string) (*cloud.ClusterStatus, error) {
	p.logger.WithFields(logrus.Fields{
		"cluster": name,
		"region":  p.region,
	}).Debug("Checking EKS cluster status")

	// TODO: Full implementation requires EKS SDK
	// For now, return a status that indicates the cluster check was attempted
	// In production, you would:
	// 1. Add EKS SDK: go get github.com/aws/aws-sdk-go-v2/service/eks
	// 2. Use eks.DescribeCluster API to get cluster status
	// 3. Check node groups for node count

	// Placeholder implementation - assumes cluster exists
	// In production, this would make an actual API call
	status := &cloud.ClusterStatus{
		Phase:             "Unknown",
		Ready:             false,
		Endpoint:          fmt.Sprintf("https://%s.%s.eks.amazonaws.com", name, p.region),
		NodeCount:         0,
		ErrorMessage:      "EKS SDK not installed - add: github.com/aws/aws-sdk-go-v2/service/eks",
	}

	p.logger.WithFields(logrus.Fields{
		"cluster": name,
		"status":  status.Phase,
	}).Debug("Retrieved EKS cluster status (placeholder)")

	return status, &cloud.NotImplementedError{
		Method:  "AWSProvider.GetClusterStatus",
		Message: "EKS SDK dependency required. Install with: go get github.com/aws/aws-sdk-go-v2/service/eks",
	}
}

// GetKubeConfig retrieves the kubeconfig for an EKS cluster
//
// This method generates the kubeconfig entry for an EKS cluster.
// For actual kubeconfig file generation, use:
// - AWS CLI: aws eks update-kubeconfig --name <cluster-name> --region <region>
// - eksctl: eksctl utils write-kubeconfig --cluster=<cluster-name> --region=<region>
func (p *AWSProvider) GetKubeConfig(ctx context.Context, name string) (string, error) {
	p.logger.WithFields(logrus.Fields{
		"cluster": name,
		"region":  p.region,
	}).Debug("Generating EKS kubeconfig")

	// Return the endpoint URL that can be used to construct a kubeconfig
	endpoint := fmt.Sprintf("https://%s.%s.eks.amazonaws.com", name, p.region)

	p.logger.WithField("cluster", name).Debug("Generated EKS kubeconfig endpoint")

	return fmt.Sprintf("EKS cluster %s endpoint: %s\nUse 'aws eks update-kubeconfig --name %s --region %s' to get full kubeconfig",
		name, endpoint, name, p.region), nil
}

// ScaleNodePool scales an EKS node group
//
// DEPRECATED: Node pool scaling should be managed by:
// - Karpenter for dynamic scaling (recommended)
// - Cluster Autoscaler
// - AWS EKS managed node group autoscaling
//
// For Karpenter setup:
// https://karpenter.sh/docs/getting-started/getting-started-with-eksctl/
func (p *AWSProvider) ScaleNodePool(ctx context.Context, clusterName, poolName string, nodeCount int) error {
	p.logger.WithFields(logrus.Fields{
		"cluster":   clusterName,
		"nodePool":  poolName,
		"nodeCount": nodeCount,
	}).Warn("Node pool scaling via API is deprecated. Use Karpenter or autoscaling instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.ScaleNodePool",
		Message: "Node pool scaling should be managed by Karpenter or cluster autoscaler",
		Documentation: "https://karpenter.sh/docs/",
	}
}

// CreateParallelFS creates FSx for Lustre filesystem
//
// DEPRECATED: FSx for Lustre creation should be managed by Terraform.
// Use the AWS FSx for Lustre Terraform resource:
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/fsx_lustre_file_system
func (p *AWSProvider) CreateParallelFS(ctx context.Context, config *cloud.StorageConfig) error {
	p.logger.WithFields(logrus.Fields{
		"capacity":   config.Capacity,
		"throughput": config.Throughput,
	}).Warn("FSx for Lustre creation via API is deprecated. Use Terraform instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.CreateParallelFS",
		Message: "FSx for Lustre creation should be managed by Terraform",
		Documentation: "https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/fsx_lustre_file_system",
	}
}

// DeleteParallelFS deletes FSx for Lustre filesystem
//
// DEPRECATED: FSx for Lustre deletion should be managed by Terraform.
func (p *AWSProvider) DeleteParallelFS(ctx context.Context, name string) error {
	p.logger.WithField("filesystem", name).Warn("FSx for Lustre deletion via API is deprecated. Use Terraform instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.DeleteParallelFS",
		Message: "FSx for Lustre deletion should be managed by Terraform",
	}
}

// EnableHighPerformanceNetwork enables EFA for the cluster
//
// DEPRECATED: EFA enablement should be configured at node pool creation time.
// Use Terraform or eksctl to create node groups with EFA support.
//
// For EFA setup with Terraform:
// https://registry.terraform.io/providers/hashicorp/aws/latest/docs/resources/eks_node_group#enable_efa_support
func (p *AWSProvider) EnableHighPerformanceNetwork(ctx context.Context, clusterName string) error {
	p.logger.WithField("cluster", clusterName).Warn("EFA enablement via API is deprecated. Configure at node pool creation instead.")

	return &cloud.DeprecatedError{
		Method: "AWSProvider.EnableHighPerformanceNetwork",
		Message: "EFA should be enabled at node pool creation time",
		Documentation: "https://docs.aws.amazon.com/eks/latest/userguide/efa.html",
	}
}

// GetClusterCost retrieves cost information from AWS Cost Explorer
//
// DEPRECATED: Cost tracking should be integrated with:
// - AWS Cost Explorer API directly
// - CloudHealth
// - CloudZero
// - Infracost (for Terraform)
//
// For cost monitoring, use:
// - AWS Cost Explorer: https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/ce-what-is.html
// - Infracost: https://www.infracost.io/
func (p *AWSProvider) GetClusterCost(ctx context.Context, clusterName string) (*cloud.ClusterCost, error) {
	p.logger.WithField("cluster", clusterName).Warn("Cost retrieval via this API is deprecated. Use AWS Cost Explorer directly.")

	return nil, &cloud.DeprecatedError{
		Method: "AWSProvider.GetClusterCost",
		Message: "Cost tracking should use AWS Cost Explorer API directly or Infracost",
		Documentation: "https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/ce-what-is.html",
	}
}

// GetRecommendedInstanceTypes returns recommended EC2 instance types based on workload
func GetRecommendedInstanceTypes(gpuCount int, workloadType string) []string {
	if gpuCount == 0 {
		// CPU-only workloads
		return []string{
			"m5.2xlarge",   // 8 vCPU, 32 GB
			"m5.4xlarge",   // 16 vCPU, 64 GB
			"c5.4xlarge",   // 16 vCPU, 32 GB (compute-optimized)
		}
	}

	// GPU workloads
	switch gpuCount {
	case 1:
		return []string{
			"g5.xlarge",    // 1x A10G, 4 vCPU, 16 GB
			"g4dn.xlarge",  // 1x T4, 4 vCPU, 16 GB
		}
	case 4:
		return []string{
			"g5.12xlarge",  // 4x A10G, 48 vCPU, 192 GB
			"p3.8xlarge",   // 4x V100, 32 vCPU, 244 GB
		}
	case 8:
		return []string{
			"p4d.24xlarge", // 8x A100, 96 vCPU, 1152 GB, 400 Gbps EFA
			"p3.16xlarge",  // 8x V100, 64 vCPU, 488 GB
		}
	default:
		return []string{"p4d.24xlarge"}
	}
}

// GetDefaultNodePools returns recommended node pool configuration for AWS
func GetDefaultNodePools() []cloud.NodePool {
	return []cloud.NodePool{
		{
			Name:         "cpu-general",
			InstanceType: "m5.2xlarge",
			MinNodes:     1,
			MaxNodes:     10,
			DiskSize:     100,
			Labels: map[string]string{
				"quantum.io/node-type": "cpu",
				"karpenter.sh/capacity-type": "on-demand",
			},
			Autoscaling: true,
		},
		{
			Name:         "gpu-a100",
			InstanceType: "p4d.24xlarge",
			MinNodes:     0,
			MaxNodes:     20,
			GPUType:      "nvidia-tesla-a100",
			GPUCount:     8,
			DiskSize:     500,
			Labels: map[string]string{
				"quantum.io/node-type": "gpu",
				"quantum.io/gpu-type":  "a100",
				"karpenter.sh/capacity-type": "on-demand",
			},
			Taints: []cloud.Taint{
				{
					Key:    "nvidia.com/gpu",
					Value:  "true",
					Effect: "NoSchedule",
				},
			},
			Autoscaling: true,
		},
	}
}

// ValidateClusterConfig validates AWS-specific cluster configuration
func (p *AWSProvider) ValidateClusterConfig(config *cloud.ClusterConfig) error {
	if config.Name == "" {
		return fmt.Errorf("cluster name is required")
	}

	if config.AWS == nil {
		return fmt.Errorf("AWS configuration is required")
	}

	// Validate Kubernetes version format
	if config.KubernetesVersion != "" {
		// EKS versions are like "1.28"
		if len(config.KubernetesVersion) < 4 {
			return fmt.Errorf("invalid Kubernetes version format: %s", config.KubernetesVersion)
		}
	}

	p.logger.WithField("cluster", config.Name).Debug("AWS cluster configuration validated")
	return nil
}
