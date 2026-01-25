# QuantumHPC Control Plane - Variables

variable "project_id" {
  description = "GCP Project ID"
  type        = string
}

variable "region" {
  description = "GCP region for control plane"
  type        = string
  default     = "us-central1"
}

variable "environment" {
  description = "Environment name (prod, staging, dev)"
  type        = string
  default     = "prod"
}

# ===========================
# GKE Variables
# ===========================

variable "machine_type" {
  description = "Machine type for GKE nodes"
  type        = string
  default     = "n2-standard-4" # 4 vCPU, 16 GB RAM
}

variable "node_count" {
  description = "Initial number of nodes"
  type        = number
  default     = 3
}

variable "min_node_count" {
  description = "Minimum number of nodes for autoscaling"
  type        = number
  default     = 3
}

variable "max_node_count" {
  description = "Maximum number of nodes for autoscaling"
  type        = number
  default     = 10
}

# ===========================
# Database Variables
# ===========================

variable "db_tier" {
  description = "Cloud SQL tier"
  type        = string
  default     = "db-custom-4-16384" # 4 vCPU, 16 GB RAM
}

variable "db_disk_size_gb" {
  description = "Database disk size in GB"
  type        = number
  default     = 100
}

# ===========================
# Redis Variables
# ===========================

variable "redis_memory_gb" {
  description = "Redis memory size in GB"
  type        = number
  default     = 5
}

# ===========================
# Monitoring Variables
# ===========================

variable "enable_monitoring" {
  description = "Enable Cloud Monitoring and Logging"
  type        = bool
  default     = true
}

variable "log_retention_days" {
  description = "Number of days to retain logs"
  type        = number
  default     = 90
}

# ===========================
# Backup Variables
# ===========================

variable "backup_retention_days" {
  description = "Number of days to retain database backups"
  type        = number
  default     = 35 # 5 weeks
}

# ===========================
# Network Variables
# ===========================

variable "master_authorized_networks" {
  description = "CIDR blocks that can access the GKE master"
  type = list(object({
    cidr_block   = string
    display_name = string
  }))
  default = [
    {
      cidr_block   = "0.0.0.0/0"
      display_name = "All networks (temporary)"
    }
  ]
}

# ===========================
# Feature Flags
# ===========================

variable "enable_workload_identity" {
  description = "Enable Workload Identity for secure access to GCP services"
  type        = bool
  default     = true
}

variable "enable_binary_authorization" {
  description = "Enable Binary Authorization for container security"
  type        = bool
  default     = true
}

variable "enable_shielded_nodes" {
  description = "Enable Shielded GKE nodes"
  type        = bool
  default     = true
}
