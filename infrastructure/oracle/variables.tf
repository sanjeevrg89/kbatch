# Oracle OKE Infrastructure Variables

# TODO: Define all required variables for Oracle infrastructure

# OCI Authentication
variable "tenancy_ocid" {
  description = "OCID of the tenancy"
  type        = string
  # Can be set via TF_VAR_tenancy_ocid or from OCI CLI config
}

variable "user_ocid" {
  description = "OCID of the user"
  type        = string
  # Can be set via TF_VAR_user_ocid or from OCI CLI config
}

variable "fingerprint" {
  description = "Fingerprint for the API key"
  type        = string
  # Can be set via TF_VAR_fingerprint or from OCI CLI config
}

variable "private_key_path" {
  description = "Path to the private API key"
  type        = string
  default     = "~/.oci/oci_api_key.pem"
}

variable "region" {
  description = "OCI region (e.g., us-ashburn-1, us-phoenix-1)"
  type        = string
  default     = "us-ashburn-1"
}

# Cluster Configuration
variable "cluster_name" {
  description = "Name of the OKE cluster"
  type        = string
  default     = "quantum-oke"
}

variable "environment" {
  description = "Environment (dev, staging, prod)"
  type        = string
  default     = "prod"
}

variable "cost_center" {
  description = "Cost center for billing"
  type        = string
  default     = "engineering"
}

variable "kubernetes_version" {
  description = "Kubernetes version"
  type        = string
  default     = "v1.28.2"
}

# Network Configuration
variable "vcn_cidr" {
  description = "CIDR block for VCN"
  type        = string
  default     = "10.0.0.0/16"
}

variable "public_subnet_cidr" {
  description = "CIDR block for public subnet"
  type        = string
  default     = "10.0.1.0/24"
}

variable "private_subnet_cidr" {
  description = "CIDR block for private subnet"
  type        = string
  default     = "10.0.2.0/24"
}

variable "pods_cidr" {
  description = "CIDR block for pods"
  type        = string
  default     = "10.244.0.0/16"
}

variable "services_cidr" {
  description = "CIDR block for services"
  type        = string
  default     = "10.96.0.0/16"
}

# Node Pool Configuration
variable "system_node_shape" {
  description = "Shape for system nodes"
  type        = string
  default     = "VM.Standard.E4.Flex"
}

variable "system_node_count" {
  description = "Number of system nodes"
  type        = number
  default     = 2
}

variable "system_node_ocpus" {
  description = "OCPUs per system node (for flexible shapes)"
  type        = number
  default     = 4
}

variable "system_node_memory_gb" {
  description = "Memory in GB per system node (for flexible shapes)"
  type        = number
  default     = 16
}

# GPU Node Pool Configuration
variable "gpu_node_shape" {
  description = "Shape for GPU nodes (VM.GPU.A100.1, VM.GPU.H100-1-80GB, BM.GPU4.8)"
  type        = string
  default     = "VM.GPU.A100.1"
}

variable "gpu_node_count_min" {
  description = "Minimum number of GPU nodes (can be 0)"
  type        = number
  default     = 0
}

variable "gpu_node_count_max" {
  description = "Maximum number of GPU nodes"
  type        = number
  default     = 10
}

variable "gpu_node_boot_volume_size_gb" {
  description = "Boot volume size in GB for GPU nodes"
  type        = number
  default     = 100
}

# Storage Configuration
variable "enable_block_volumes" {
  description = "Enable OCI Block Volumes for persistent storage"
  type        = bool
  default     = true
}

variable "enable_file_storage" {
  description = "Enable OCI File Storage for shared NFS"
  type        = bool
  default     = true
}

# Operator Configuration
variable "kueue_version" {
  description = "Kueue Helm chart version"
  type        = string
  default     = "0.14.0"
}

variable "training_operator_version" {
  description = "Training Operator Helm chart version"
  type        = string
  default     = "1.7.0"
}

variable "kuberay_version" {
  description = "KubeRay Operator Helm chart version"
  type        = string
  default     = "1.0.0"
}

variable "mpi_operator_version" {
  description = "MPI Operator Helm chart version"
  type        = string
  default     = "0.4.0"
}

variable "spark_operator_version" {
  description = "Spark Operator Helm chart version"
  type        = string
  default     = "1.1.27"
}

# Monitoring Configuration
variable "enable_monitoring" {
  description = "Enable OCI Monitoring integration"
  type        = bool
  default     = true
}

variable "enable_logging" {
  description = "Enable OCI Logging integration"
  type        = bool
  default     = true
}

# TODO: Add more variables as needed:
# - Availability domain configuration
# - Network security rules
# - IAM policy configurations
# - Backup policies
# - Encryption keys
