# QuantumHPC Production - US-WEST-2 Variables

variable "region" {
  description = "AWS region"
  type        = string
  default     = "us-west-2"
}

variable "primary_region" {
  description = "Primary region"
  type        = string
  default     = "us-east-1"
}

variable "environment" {
  description = "Environment name"
  type        = string
  default     = "prod"
}

variable "cluster_name" {
  description = "Base name for the EKS cluster"
  type        = string
  default     = "quantum"
}

variable "kubernetes_version" {
  description = "Kubernetes version"
  type        = string
  default     = "1.32"
}

# Network Configuration
variable "vpc_cidr" {
  description = "VPC CIDR block"
  type        = string
  default     = "10.1.0.0/16"
}

variable "cluster_endpoint_public_access" {
  description = "Enable public API server endpoint"
  type        = bool
  default     = true
}

# RDS Configuration
variable "primary_rds_arn" {
  description = "ARN of the primary RDS instance to replicate from"
  type        = string
}

variable "db_instance_class" {
  description = "RDS instance class"
  type        = string
  default     = "db.r6g.xlarge"
}

# Redis Configuration
variable "redis_node_type" {
  description = "ElastiCache Redis node type"
  type        = string
  default     = "cache.r6g.large"
}

# FSx Configuration
variable "fsx_storage_capacity" {
  description = "FSx Lustre storage capacity in GB"
  type        = number
  default     = 10240  # 10TB
}
