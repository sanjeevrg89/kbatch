# QuantumHPC - Management Cluster
# Small EKS cluster for Cluster API controllers, MultiKueue, and control plane services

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
  }

  backend "s3" {
    # bucket = "quantum-terraform-state"
    # key    = "management/terraform.tfstate"
    # region = "us-east-1"
  }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project     = "QuantumHPC"
      Component   = "Management"
      ManagedBy   = "Terraform"
      Environment = "production"
    }
  }
}

provider "kubernetes" {
  host                   = module.eks.cluster_endpoint
  cluster_ca_certificate = base64decode(module.eks.cluster_certificate_authority_data)

  exec {
    api_version = "client.authentication.k8s.io/v1beta1"
    command     = "aws"
    args        = ["eks", "get-token", "--cluster-name", module.eks.cluster_name, "--region", var.region]
  }
}

data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  name = "quantum-management"
  azs  = slice(data.aws_availability_zones.available.names, 0, 3)

  tags = {
    "quantum.io/cluster" = local.name
    "quantum.io/role"    = "management"
  }
}

################################################################################
# VPC for Management Cluster
################################################################################

module "vpc" {
  source  = "terraform-aws-modules/vpc/aws"
  version = "~> 5.0"

  name = "${local.name}-vpc"
  cidr = var.vpc_cidr

  azs             = local.azs
  private_subnets = [for k, v in local.azs : cidrsubnet(var.vpc_cidr, 4, k)]
  public_subnets  = [for k, v in local.azs : cidrsubnet(var.vpc_cidr, 8, k + 48)]

  enable_nat_gateway   = true
  single_nat_gateway   = false  # HA: One NAT per AZ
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

################################################################################
# EKS Management Cluster (Small, HA)
################################################################################

module "eks" {
  source  = "terraform-aws-modules/eks/aws"
  version = "~> 20.0"

  cluster_name    = local.name
  cluster_version = var.kubernetes_version

  cluster_endpoint_public_access  = true
  cluster_endpoint_private_access = true

  vpc_id     = module.vpc.vpc_id
  subnet_ids = module.vpc.private_subnets

  # Enable IRSA
  enable_irsa = true

  # Cluster access
  enable_cluster_creator_admin_permissions = true

  # Control plane logging
  cluster_enabled_log_types = [
    "api",
    "audit",
    "authenticator",
    "controllerManager",
    "scheduler",
  ]

  # Managed node group for control plane workloads
  eks_managed_node_groups = {
    control-plane = {
      name = "control-plane"

      instance_types = ["t3.large"]
      capacity_type  = "ON_DEMAND"

      min_size     = 3
      max_size     = 6
      desired_size = 3

      # Spread across AZs for HA
      subnet_ids = module.vpc.private_subnets

      labels = {
        role = "control-plane"
      }

      tags = merge(local.tags, {
        Name = "${local.name}-control-plane"
      })
    }
  }

  # EBS CSI Driver addon
  cluster_addons = {
    coredns = {
      most_recent = true
    }
    kube-proxy = {
      most_recent = true
    }
    vpc-cni = {
      most_recent = true
    }
    aws-ebs-csi-driver = {
      most_recent = true
    }
  }

  tags = local.tags
}

################################################################################
# PostgreSQL for Cost Tracking (RDS)
################################################################################

module "db" {
  source  = "terraform-aws-modules/rds/aws"
  version = "~> 6.0"

  identifier = "${local.name}-postgres"

  engine               = "postgres"
  engine_version       = "15"
  family               = "postgres15"
  major_engine_version = "15"
  instance_class       = "db.t4g.medium"

  allocated_storage     = 100
  max_allocated_storage = 500

  db_name  = "quantum"
  username = "quantum"
  port     = 5432

  multi_az               = true  # HA
  db_subnet_group_name   = module.vpc.database_subnet_group_name
  vpc_security_group_ids = [aws_security_group.rds.id]

  backup_retention_period = 7
  skip_final_snapshot     = false
  deletion_protection     = true

  enabled_cloudwatch_logs_exports = ["postgresql", "upgrade"]

  tags = local.tags
}

resource "aws_security_group" "rds" {
  name_prefix = "${local.name}-rds-"
  vpc_id      = module.vpc.vpc_id

  ingress {
    from_port   = 5432
    to_port     = 5432
    protocol    = "tcp"
    cidr_blocks = module.vpc.private_subnets_cidr_blocks
  }

  tags = local.tags
}

################################################################################
# Install Cluster API via Helm
################################################################################

# Cluster API CRDs and controllers will be installed via clusterctl
# after cluster is ready, not via Terraform to avoid circular dependencies

################################################################################
# Outputs
################################################################################

output "cluster_name" {
  description = "Management cluster name"
  value       = module.eks.cluster_name
}

output "cluster_endpoint" {
  description = "Management cluster endpoint"
  value       = module.eks.cluster_endpoint
}

output "cluster_certificate_authority_data" {
  description = "Management cluster CA data"
  value       = module.eks.cluster_certificate_authority_data
  sensitive   = true
}

output "cluster_oidc_issuer_url" {
  description = "OIDC issuer URL"
  value       = module.eks.cluster_oidc_issuer_url
}

output "oidc_provider_arn" {
  description = "OIDC provider ARN"
  value       = module.eks.oidc_provider_arn
}

output "kubeconfig_command" {
  description = "Command to configure kubectl"
  value       = "aws eks update-kubeconfig --region ${var.region} --name ${module.eks.cluster_name}"
}

output "database_endpoint" {
  description = "RDS endpoint"
  value       = module.db.db_instance_endpoint
}

output "database_name" {
  description = "Database name"
  value       = module.db.db_instance_name
}

output "database_secret_arn" {
  description = "Database password secret ARN"
  value       = module.db.db_instance_master_user_secret_arn
}

output "region" {
  description = "AWS region"
  value       = var.region
}
