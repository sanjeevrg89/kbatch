# QuantumHPC - Azure Variables

variable "location" {
  description = "Azure region"
  type        = string
  default     = "eastus"
}

variable "environment" {
  description = "Environment name (dev, staging, prod)"
  type        = string
  default     = "dev"

  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "Environment must be dev, staging, or prod."
  }
}

variable "cluster_name" {
  description = "Base name for the AKS cluster"
  type        = string
  default     = "quantum"
}

variable "kubernetes_version" {
  description = "Kubernetes version"
  type        = string
  default     = "1.28"
}

variable "cost_center" {
  description = "Cost center tag for billing"
  type        = string
  default     = "quantum-hpc"
}

# Network Configuration
variable "vnet_cidr" {
  description = "Virtual Network CIDR block"
  type        = string
  default     = "10.0.0.0/16"
}

variable "subnet_cidr" {
  description = "AKS subnet CIDR block"
  type        = string
  default     = "10.0.1.0/24"
}

# CPU Node Pool Configuration
variable "cpu_vm_size" {
  description = "VM size for CPU nodes"
  type        = string
  default     = "Standard_D8s_v3" # 8 vCPU, 32 GB RAM
}

variable "cpu_min_nodes" {
  description = "Minimum number of CPU nodes"
  type        = number
  default     = 1
}

variable "cpu_max_nodes" {
  description = "Maximum number of CPU nodes"
  type        = number
  default     = 10
}

variable "cpu_node_count" {
  description = "Initial number of CPU nodes"
  type        = number
  default     = 2
}

# GPU Node Pool Configuration
variable "gpu_vm_size" {
  description = "VM size for GPU nodes"
  type        = string
  default     = "Standard_NC24ads_A100_v4" # 24 vCPU, 220 GB RAM, 1x A100 80GB
}

variable "gpu_min_nodes" {
  description = "Minimum number of GPU nodes"
  type        = number
  default     = 0
}

variable "gpu_max_nodes" {
  description = "Maximum number of GPU nodes"
  type        = number
  default     = 20
}

variable "gpu_node_count" {
  description = "Initial number of GPU nodes"
  type        = number
  default     = 0
}

# InfiniBand Configuration (for HPC workloads)
variable "enable_infiniband" {
  description = "Enable InfiniBand for HPC workloads"
  type        = bool
  default     = true
}

# Spot Instances
variable "enable_spot" {
  description = "Enable spot VMs for CPU workloads"
  type        = bool
  default     = false
}

# Azure NetApp Files Configuration
variable "enable_netapp_files" {
  description = "Enable Azure NetApp Files for high-performance storage"
  type        = bool
  default     = true
}

variable "netapp_service_level" {
  description = "Azure NetApp Files service level (Standard, Premium, Ultra)"
  type        = string
  default     = "Premium"

  validation {
    condition     = contains(["Standard", "Premium", "Ultra"], var.netapp_service_level)
    error_message = "Invalid NetApp service level."
  }
}

variable "netapp_size_tb" {
  description = "Azure NetApp Files capacity pool size in TB"
  type        = number
  default     = 4
}

variable "netapp_volume_size_gb" {
  description = "Azure NetApp Files volume size in GB"
  type        = number
  default     = 1024
}

# Container Insights
variable "enable_container_insights" {
  description = "Enable Azure Monitor Container Insights"
  type        = bool
  default     = true
}

# Network Policy
variable "network_policy" {
  description = "Network policy to use (azure, calico)"
  type        = string
  default     = "azure"

  validation {
    condition     = contains(["azure", "calico"], var.network_policy)
    error_message = "Network policy must be azure or calico."
  }
}
