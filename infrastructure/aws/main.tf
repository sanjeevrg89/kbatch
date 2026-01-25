# QuantumHPC - AWS EKS Auto Mode Infrastructure
# Zero node management - AWS handles everything automatically!

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.23"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.11"
    }
  }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project     = "QuantumHPC"
      Environment = var.environment
      ManagedBy   = "Terraform"
      CostCenter  = var.cost_center
    }
  }
}

# These providers will be configured after EKS cluster is created
provider "kubernetes" {
  host                   = module.eks.cluster_endpoint
  cluster_ca_certificate = base64decode(module.eks.cluster_certificate_authority_data)

  exec {
    api_version = "client.authentication.k8s.io/v1beta1"
    command     = "aws"
    args = ["eks", "get-token", "--cluster-name", module.eks.cluster_name, "--region", var.region]
  }
}

provider "helm" {
  kubernetes {
    host                   = module.eks.cluster_endpoint
    cluster_ca_certificate = base64decode(module.eks.cluster_certificate_authority_data)

    exec {
      api_version = "client.authentication.k8s.io/v1beta1"
      command     = "aws"
      args = ["eks", "get-token", "--cluster-name", module.eks.cluster_name, "--region", var.region]
    }
  }
}

# Data sources
data "aws_availability_zones" "available" {
  state = "available"
}

data "aws_caller_identity" "current" {}

# Local values
locals {
  name   = "${var.cluster_name}-${var.environment}"
  region = var.region
  azs    = slice(data.aws_availability_zones.available.names, 0, 3)

  tags = {
    "quantum.io/cluster"                  = local.name
    "kubernetes.io/cluster/${local.name}" = "shared"
  }
}

# VPC
module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.0"

  name = "${local.name}-vpc"
  cidr = var.vpc_cidr

  azs             = local.azs
  private_subnets = [for k, v in local.azs : cidrsubnet(var.vpc_cidr, 4, k)]
  public_subnets  = [for k, v in local.azs : cidrsubnet(var.vpc_cidr, 8, k + 48)]

  enable_nat_gateway   = true
  single_nat_gateway   = true
  enable_dns_hostnames = true
  enable_dns_support   = true

  public_subnet_tags = merge(local.tags, {
    "kubernetes.io/role/elb" = "1"
  })

  private_subnet_tags = merge(local.tags, {
    "kubernetes.io/role/internal-elb" = "1"
  })

  tags = local.tags
}

# EKS Auto Mode Cluster - Zero node management!
module "eks" {
  source  = "terraform-aws-modules/eks/aws"
  version = "~> 20.36"

  cluster_name    = local.name
  cluster_version = var.kubernetes_version

  cluster_endpoint_public_access  = var.cluster_endpoint_public_access
  cluster_endpoint_private_access = var.cluster_endpoint_private_access

  vpc_id     = module.vpc.vpc_id
  subnet_ids = module.vpc.private_subnets

  # 🎯 EKS Auto Mode Configuration (for CPU workloads)
  cluster_compute_config = {
    enabled    = true  # Enable Auto Mode
    node_pools = ["general-purpose", "system"]
    # Built-in node pools:
    # - "system": For critical EKS addons (CoreDNS, kube-proxy, etc.)
    # - "general-purpose": For regular CPU workloads (zero-ops!)
  }

  # 🎮 GPU Managed Node Groups (Auto Mode GPU support is limited)
  # Hybrid approach: Auto Mode for CPU, Managed Node Groups for GPU
  eks_managed_node_groups = {
    gpu-training = {
      name = "gpu-training"

      instance_types = ["g5.xlarge", "g5.2xlarge", "g5.4xlarge"]
      capacity_type  = "ON_DEMAND"

      # Scale to zero when not in use
      min_size     = 0
      max_size     = 20
      desired_size = 0

      # Use Bottlerocket GPU-optimized AMI
      ami_type = "BOTTLEROCKET_x86_64_NVIDIA"

      labels = {
        workload-type = "gpu-training"
        gpu-enabled   = "true"
      }

      taints = [{
        key    = "nvidia.com/gpu"
        value  = "true"
        effect = "NO_SCHEDULE"
      }]

      # Enable IMDSv2
      metadata_options = {
        http_endpoint               = "enabled"
        http_tokens                 = "required"
        http_put_response_hop_limit = 1
      }
    }

    gpu-inference = {
      name = "gpu-inference"

      instance_types = ["g5.xlarge", "g5.2xlarge"]
      capacity_type  = "SPOT"  # Cost-optimized for inference

      min_size     = 0
      max_size     = 10
      desired_size = 0

      ami_type = "BOTTLEROCKET_x86_64_NVIDIA"

      labels = {
        workload-type = "gpu-inference"
        gpu-enabled   = "true"
      }

      taints = [{
        key    = "nvidia.com/gpu"
        value  = "true"
        effect = "NO_SCHEDULE"
      }]

      metadata_options = {
        http_endpoint               = "enabled"
        http_tokens                 = "required"
        http_put_response_hop_limit = 1
      }
    }
  }

  # Enable IRSA (IAM Roles for Service Accounts)
  enable_irsa = true

  # Access configuration
  enable_cluster_creator_admin_permissions = true

  tags = local.tags
}

# Note: Kueue and GPU Operator will be installed manually via kubectl after cluster deployment
# This avoids Helm/Terraform circular dependency issues

# GPU Operator installation will be added later after basic cluster testing

# Outputs
output "cluster_name" {
  description = "EKS cluster name"
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "EKS cluster endpoint"
  value       = module.eks.cluster_endpoint
}

output "cluster_certificate_authority_data" {
  description = "EKS cluster certificate authority data"
  value       = module.eks.cluster_certificate_authority_data
  sensitive   = true
}

output "cluster_region" {
  description = "AWS region where cluster is deployed"
  value       = var.region
}

output "kubeconfig_command" {
  description = "Command to configure kubectl"
  value       = "aws eks update-kubeconfig --region ${var.region} --name ${module.eks.cluster_name}"
}

output "auto_mode_enabled" {
  description = "EKS Auto Mode status"
  value       = "Enabled - AWS manages all compute automatically!"
}
