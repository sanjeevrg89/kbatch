# QuantumHPC - AWS Foundation Variables

variable "region" {
  description = "AWS region"
  type        = string
  default     = "us-east-1"
}

variable "environment" {
  description = "Environment name"
  type        = string
  default     = "prod"

  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "Environment must be dev, staging, or prod."
  }
}

variable "vpc_cidr" {
  description = "VPC CIDR block"
  type        = string
  default     = "10.0.0.0/16"
}

variable "management_cluster_oidc_arn" {
  description = "OIDC provider ARN from management cluster (for IRSA)"
  type        = string
  default     = ""  # Will be populated after management cluster is created
}

variable "management_cluster_oidc_url" {
  description = "OIDC provider URL from management cluster"
  type        = string
  default     = ""  # Will be populated after management cluster is created
}
