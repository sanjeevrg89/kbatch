# QuantumHPC - GCP Foundation Variables

variable "project_id" {
  description = "GCP project ID"
  type        = string
}

variable "region" {
  description = "GCP region"
  type        = string
  default     = "us-central1"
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

variable "subnet_cidr" {
  description = "CIDR block for worker nodes subnet"
  type        = string
  default     = "10.1.0.0/20"
}

variable "pods_cidr" {
  description = "CIDR block for GKE pods (secondary range)"
  type        = string
  default     = "10.1.16.0/20"
}

variable "services_cidr" {
  description = "CIDR block for GKE services (secondary range)"
  type        = string
  default     = "10.1.32.0/20"
}

variable "management_cluster_project_id" {
  description = "GCP project ID where management cluster runs (for Workload Identity)"
  type        = string
  default     = ""  # Same as project_id if management cluster is in same project
}
