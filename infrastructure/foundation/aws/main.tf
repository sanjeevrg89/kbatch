# QuantumHPC - AWS Foundation Layer
# Layer 1: VPCs, IAM, Storage (Run once, rarely changes)

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }

  backend "s3" {
    # Configure via backend.tf or -backend-config
    # bucket = "quantum-terraform-state"
    # key    = "foundation/aws/terraform.tfstate"
    # region = "us-east-1"
  }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project     = "QuantumHPC"
      Layer       = "Foundation"
      ManagedBy   = "Terraform"
      Environment = var.environment
    }
  }
}

data "aws_availability_zones" "available" {
  state = "available"
}

data "aws_caller_identity" "current" {}

locals {
  name   = "quantum-${var.environment}"
  region = var.region
  azs    = slice(data.aws_availability_zones.available.names, 0, 3)

  tags = {
    "quantum.io/foundation" = local.name
  }
}

################################################################################
# VPC for Worker Clusters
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

  # Tags for EKS
  public_subnet_tags = merge(local.tags, {
    "kubernetes.io/role/elb"                    = "1"
    "sigs.k8s.io/cluster-api-provider-aws/role" = "public"
  })

  private_subnet_tags = merge(local.tags, {
    "kubernetes.io/role/internal-elb"           = "1"
    "sigs.k8s.io/cluster-api-provider-aws/role" = "private"
  })

  tags = local.tags
}

################################################################################
# IAM Roles for Cluster API
################################################################################

# Cluster API Controller Role (runs in management cluster)
resource "aws_iam_role" "capi_controller" {
  name               = "${local.name}-capi-controller"
  assume_role_policy = data.aws_iam_policy_document.capi_controller_assume.json

  tags = local.tags
}

data "aws_iam_policy_document" "capi_controller_assume" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]

    principals {
      type        = "Federated"
      identifiers = [var.management_cluster_oidc_arn]  # From management cluster
    }

    condition {
      test     = "StringEquals"
      variable = "${replace(var.management_cluster_oidc_url, "https://", "")}:sub"
      values   = ["system:serviceaccount:capi-system:capa-controller-manager"]
    }
  }
}

resource "aws_iam_role_policy_attachment" "capi_controller" {
  role       = aws_iam_role.capi_controller.name
  policy_arn = aws_iam_policy.capi_controller.arn
}

resource "aws_iam_policy" "capi_controller" {
  name        = "${local.name}-capi-controller"
  description = "Policy for Cluster API AWS Provider"
  policy      = data.aws_iam_policy_document.capi_controller_policy.json
}

data "aws_iam_policy_document" "capi_controller_policy" {
  # Full permissions for Cluster API to manage EKS, EC2, VPC, IAM
  statement {
    sid = "EKSManagement"
    actions = [
      "eks:*",
    ]
    resources = ["*"]
  }

  statement {
    sid = "EC2Management"
    actions = [
      "ec2:*",
      "elasticloadbalancing:*",
      "autoscaling:*",
    ]
    resources = ["*"]
  }

  statement {
    sid = "IAMManagement"
    actions = [
      "iam:CreateServiceLinkedRole",
      "iam:ListAttachedRolePolicies",
      "iam:PutRolePolicy",
      "iam:CreateRole",
      "iam:DeleteRole",
      "iam:GetRole",
      "iam:PassRole",
      "iam:TagRole",
      "iam:UntagRole",
    ]
    resources = ["*"]
  }

  statement {
    sid = "CloudFormation"
    actions = [
      "cloudformation:*",
    ]
    resources = ["*"]
  }

  statement {
    sid = "SSM"
    actions = [
      "ssm:GetParameter",
      "ssm:GetParameters",
    ]
    resources = ["*"]
  }
}

# EKS Cluster Role (for worker clusters)
resource "aws_iam_role" "eks_cluster" {
  name               = "${local.name}-eks-cluster"
  assume_role_policy = data.aws_iam_policy_document.eks_cluster_assume.json

  tags = local.tags
}

data "aws_iam_policy_document" "eks_cluster_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["eks.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy_attachment" "eks_cluster_policy" {
  role       = aws_iam_role.eks_cluster.name
  policy_arn = "arn:aws:iam::aws:policy/AmazonEKSClusterPolicy"
}

# EKS Node Role
resource "aws_iam_role" "eks_nodes" {
  name               = "${local.name}-eks-nodes"
  assume_role_policy = data.aws_iam_policy_document.eks_nodes_assume.json

  tags = local.tags
}

data "aws_iam_policy_document" "eks_nodes_assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["ec2.amazonaws.com"]
    }
  }
}

resource "aws_iam_role_policy_attachment" "eks_nodes_policies" {
  for_each = toset([
    "arn:aws:iam::aws:policy/AmazonEKSWorkerNodePolicy",
    "arn:aws:iam::aws:policy/AmazonEKS_CNI_Policy",
    "arn:aws:iam::aws:policy/AmazonEC2ContainerRegistryReadOnly",
    "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore",
  ])

  role       = aws_iam_role.eks_nodes.name
  policy_arn = each.value
}

################################################################################
# S3 Buckets for Data Storage
################################################################################

resource "aws_s3_bucket" "data" {
  bucket = "${local.name}-data"

  tags = merge(local.tags, {
    Purpose = "HPC Data Storage"
  })
}

resource "aws_s3_bucket_versioning" "data" {
  bucket = aws_s3_bucket.data.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "data" {
  bucket = aws_s3_bucket.data.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm     = "aws:kms"
      kms_master_key_id = aws_kms_key.data.arn
    }
  }
}

resource "aws_s3_bucket_public_access_block" "data" {
  bucket = aws_s3_bucket.data.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# Model registry bucket
resource "aws_s3_bucket" "models" {
  bucket = "${local.name}-models"

  tags = merge(local.tags, {
    Purpose = "ML Model Registry"
  })
}

resource "aws_s3_bucket_versioning" "models" {
  bucket = aws_s3_bucket.models.id

  versioning_configuration {
    status = "Enabled"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "models" {
  bucket = aws_s3_bucket.models.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm     = "aws:kms"
      kms_master_key_id = aws_kms_key.data.arn
    }
  }
}

resource "aws_s3_bucket_public_access_block" "models" {
  bucket = aws_s3_bucket.models.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

################################################################################
# KMS Keys for Encryption
################################################################################

resource "aws_kms_key" "data" {
  description             = "KMS key for QuantumHPC data encryption"
  deletion_window_in_days = 10
  enable_key_rotation     = true

  tags = local.tags
}

resource "aws_kms_alias" "data" {
  name          = "alias/${local.name}-data"
  target_key_id = aws_kms_key.data.key_id
}

resource "aws_kms_key" "eks" {
  description             = "KMS key for EKS secrets encryption"
  deletion_window_in_days = 10
  enable_key_rotation     = true

  tags = local.tags
}

resource "aws_kms_alias" "eks" {
  name          = "alias/${local.name}-eks"
  target_key_id = aws_kms_key.eks.key_id
}

################################################################################
# ECR Repository for Container Images
################################################################################

resource "aws_ecr_repository" "framework_images" {
  for_each = toset([
    "pytorch",
    "tensorflow",
    "ray",
    "mpi",
    "spark",
    "dask",
  ])

  name                 = "quantum/${each.key}"
  image_tag_mutability = "MUTABLE"

  image_scanning_configuration {
    scan_on_push = true
  }

  encryption_configuration {
    encryption_type = "KMS"
    kms_key         = aws_kms_key.data.arn
  }

  tags = local.tags
}

resource "aws_ecr_lifecycle_policy" "framework_images" {
  for_each   = aws_ecr_repository.framework_images
  repository = each.value.name

  policy = jsonencode({
    rules = [{
      rulePriority = 1
      description  = "Keep last 10 images"
      selection = {
        tagStatus     = "any"
        countType     = "imageCountMoreThan"
        countNumber   = 10
      }
      action = {
        type = "expire"
      }
    }]
  })
}

################################################################################
# Outputs (Used by Cluster API)
################################################################################

output "vpc_id" {
  description = "VPC ID for worker clusters"
  value       = module.vpc.vpc_id
}

output "private_subnet_ids" {
  description = "Private subnet IDs for worker nodes"
  value       = module.vpc.private_subnets
}

output "public_subnet_ids" {
  description = "Public subnet IDs for load balancers"
  value       = module.vpc.public_subnets
}

output "eks_cluster_role_arn" {
  description = "IAM role ARN for EKS clusters"
  value       = aws_iam_role.eks_cluster.arn
}

output "eks_node_role_arn" {
  description = "IAM role ARN for EKS worker nodes"
  value       = aws_iam_role.eks_nodes.arn
}

output "capi_controller_role_arn" {
  description = "IAM role ARN for Cluster API controller"
  value       = aws_iam_role.capi_controller.arn
}

output "kms_key_arn" {
  description = "KMS key ARN for EKS encryption"
  value       = aws_kms_key.eks.arn
}

output "s3_data_bucket" {
  description = "S3 bucket for HPC data"
  value       = aws_s3_bucket.data.id
}

output "s3_models_bucket" {
  description = "S3 bucket for ML models"
  value       = aws_s3_bucket.models.id
}

output "ecr_repositories" {
  description = "ECR repository URLs"
  value = {
    for k, v in aws_ecr_repository.framework_images : k => v.repository_url
  }
}

output "region" {
  description = "AWS region"
  value       = var.region
}
