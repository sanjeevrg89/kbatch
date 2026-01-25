# QuantumHPC - GCP Variables

variable "project_id" {
  description = "GCP Project ID"
  type        = string
}

variable "region" {
  description = "GCP region"
  type        = string
  default     = "us-central1"
}

variable "zone" {
  description = "GCP zone (for zonal resources)"
  type        = string
  default     = "us-central1-a"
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
  description = "Base name for the GKE cluster"
  type        = string
  default     = "quantum"
}

variable "kubernetes_version" {
  description = "Kubernetes version (GKE release channel handles auto-upgrade)"
  type        = string
  default     = "1.28"
}

variable "cost_center" {
  description = "Cost center label for billing"
  type        = string
  default     = "quantum-hpc"
}

# Network Configuration
variable "network_cidr" {
  description = "VPC network CIDR block"
  type        = string
  default     = "10.0.0.0/16"
}

variable "subnet_cidr" {
  description = "Subnet CIDR block"
  type        = string
  default     = "10.0.1.0/24"
}

variable "pods_cidr" {
  description = "CIDR block for pods"
  type        = string
  default     = "10.1.0.0/16"
}

variable "services_cidr" {
  description = "CIDR block for services"
  type        = string
  default     = "10.2.0.0/16"
}

variable "master_ipv4_cidr" {
  description = "CIDR block for GKE master"
  type        = string
  default     = "172.16.0.0/28"
}

# System Node Pool
variable "system_machine_type" {
  description = "Machine type for system nodes"
  type        = string
  default     = "n2-standard-4" # 4 vCPU, 16 GB RAM
}

variable "system_node_count" {
  description = "Number of system nodes"
  type        = number
  default     = 3
}

# CPU Node Pool Configuration
variable "cpu_machine_type" {
  description = "Machine type for CPU nodes"
  type        = string
  default     = "n2-standard-16" # 16 vCPU, 64 GB RAM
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

# GPU Node Pool Configuration
variable "gpu_machine_type" {
  description = "Machine type for GPU nodes"
  type        = string
  default     = "a2-highgpu-1g" # 12 vCPU, 85 GB RAM, 1x A100 40GB
}

variable "gpu_accelerator_type" {
  description = "GPU accelerator type"
  type        = string
  default     = "nvidia-tesla-a100"
}

variable "gpu_accelerator_count" {
  description = "Number of GPUs per node"
  type        = number
  default     = 1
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

# GVNic (Google Virtual NIC) for high-performance networking
variable "enable_gvnic" {
  description = "Enable GVNic for high-performance networking"
  type        = bool
  default     = true
}

# Compact Placement for GPUs (low-latency multi-node)
variable "enable_compact_placement" {
  description = "Enable compact placement for GPU nodes (low-latency)"
  type        = bool
  default     = true
}

# Spot Instances
variable "enable_spot" {
  description = "Enable spot VMs for CPU workloads"
  type        = bool
  default     = false
}

# Filestore Configuration
variable "enable_filestore" {
  description = "Enable Google Cloud Filestore for shared storage"
  type        = bool
  default     = true
}

variable "filestore_tier" {
  description = "Filestore tier (BASIC_HDD, BASIC_SSD, HIGH_SCALE_SSD, ENTERPRISE)"
  type        = string
  default     = "BASIC_SSD"

  validation {
    condition     = contains(["BASIC_HDD", "BASIC_SSD", "HIGH_SCALE_SSD", "ENTERPRISE"], var.filestore_tier)
    error_message = "Invalid Filestore tier."
  }
}

variable "filestore_capacity_gb" {
  description = "Filestore capacity in GB (min 1024 for BASIC_SSD)"
  type        = number
  default     = 1024
}

# GKE Features
variable "enable_workload_identity" {
  description = "Enable Workload Identity for pod-level IAM"
  type        = bool
  default     = true
}

variable "enable_vertical_pod_autoscaling" {
  description = "Enable Vertical Pod Autoscaler"
  type        = bool
  default     = true
}

variable "enable_binary_authorization" {
  description = "Enable Binary Authorization"
  type        = bool
  default     = false
}

variable "release_channel" {
  description = "GKE release channel (RAPID, REGULAR, STABLE)"
  type        = string
  default     = "REGULAR"

  validation {
    condition     = contains(["RAPID", "REGULAR", "STABLE"], var.release_channel)
    error_message = "Release channel must be RAPID, REGULAR, or STABLE."
  }
}

# Monitoring
variable "enable_cloud_logging" {
  description = "Enable Cloud Logging"
  type        = bool
  default     = true
}

variable "enable_cloud_monitoring" {
  description = "Enable Cloud Monitoring"
  type        = bool
  default     = true
}
