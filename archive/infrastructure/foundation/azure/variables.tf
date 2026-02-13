# QuantumHPC - Azure Foundation Variables

variable "subscription_id" {
  description = "Azure subscription ID"
  type        = string
}

variable "location" {
  description = "Azure region"
  type        = string
  default     = "eastus"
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

variable "vnet_cidr" {
  description = "CIDR block for virtual network"
  type        = string
  default     = "10.2.0.0/16"
}

variable "subnet_cidr" {
  description = "CIDR block for AKS nodes subnet"
  type        = string
  default     = "10.2.0.0/20"
}

variable "geo_replication_location" {
  description = "Secondary region for ACR geo-replication"
  type        = string
  default     = "westus"
}
