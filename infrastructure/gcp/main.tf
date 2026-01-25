# QuantumHPC - GCP GKE Infrastructure
# Multi-cloud abstraction: GCP implementation

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
    google-beta = {
      source  = "hashicorp/google-beta"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.23"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.11"
    }
    kubectl = {
      source  = "gavinbunney/kubectl"
      version = "~> 1.14"
    }
  }

  backend "gcs" {
    # bucket = "quantum-terraform-state"
    # prefix = "gke/terraform.tfstate"
    # Uncomment and configure for production
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}

provider "google-beta" {
  project = var.project_id
  region  = var.region
}

# Local variables
locals {
  cluster_name = "${var.cluster_name}-${var.environment}"

  labels = {
    project     = "quantumhpc"
    environment = var.environment
    managed-by  = "terraform"
    cost-center = var.cost_center
  }
}

# VPC Network
resource "google_compute_network" "quantum" {
  name                    = "vpc-${local.cluster_name}"
  auto_create_subnetworks = false
  project                 = var.project_id
}

# Subnet
resource "google_compute_subnetwork" "quantum" {
  name          = "subnet-${local.cluster_name}"
  ip_cidr_range = var.subnet_cidr
  region        = var.region
  network       = google_compute_network.quantum.id
  project       = var.project_id

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = var.pods_cidr
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = var.services_cidr
  }

  private_ip_google_access = true
}

# Cloud Router for NAT
resource "google_compute_router" "quantum" {
  name    = "router-${local.cluster_name}"
  region  = var.region
  network = google_compute_network.quantum.id
  project = var.project_id
}

# Cloud NAT
resource "google_compute_router_nat" "quantum" {
  name                               = "nat-${local.cluster_name}"
  router                             = google_compute_router.quantum.name
  region                             = var.region
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
  project                            = var.project_id

  log_config {
    enable = true
    filter = "ERRORS_ONLY"
  }
}

# GKE Cluster
resource "google_container_cluster" "quantum" {
  provider = google-beta

  name     = "gke-${local.cluster_name}"
  location = var.region
  project  = var.project_id

  # We manage node pools separately
  remove_default_node_pool = true
  initial_node_count       = 1

  # Kubernetes version
  min_master_version = var.kubernetes_version
  release_channel {
    channel = var.release_channel
  }

  # Network configuration
  network    = google_compute_network.quantum.name
  subnetwork = google_compute_subnetwork.quantum.name

  ip_allocation_policy {
    cluster_secondary_range_name  = "pods"
    services_secondary_range_name = "services"
  }

  # Master authorized networks (private cluster)
  private_cluster_config {
    enable_private_nodes    = true
    enable_private_endpoint = false
    master_ipv4_cidr_block  = var.master_ipv4_cidr
  }

  master_authorized_networks_config {
    cidr_blocks {
      cidr_block   = "0.0.0.0/0"
      display_name = "All networks (adjust for production)"
    }
  }

  # Workload Identity
  dynamic "workload_identity_config" {
    for_each = var.enable_workload_identity ? [1] : []
    content {
      workload_pool = "${var.project_id}.svc.id.goog"
    }
  }

  # Addons
  addons_config {
    http_load_balancing {
      disabled = false
    }
    horizontal_pod_autoscaling {
      disabled = false
    }
    gcp_filestore_csi_driver_config {
      enabled = var.enable_filestore
    }
  }

  # VPA
  dynamic "vertical_pod_autoscaling" {
    for_each = var.enable_vertical_pod_autoscaling ? [1] : []
    content {
      enabled = true
    }
  }

  # Binary Authorization
  dynamic "binary_authorization" {
    for_each = var.enable_binary_authorization ? [1] : []
    content {
      evaluation_mode = "PROJECT_SINGLETON_POLICY_ENFORCE"
    }
  }

  # Monitoring
  logging_config {
    enable_components = var.enable_cloud_logging ? ["SYSTEM_COMPONENTS", "WORKLOADS"] : []
  }

  monitoring_config {
    enable_components = var.enable_cloud_monitoring ? ["SYSTEM_COMPONENTS"] : []
    managed_prometheus {
      enabled = var.enable_cloud_monitoring
    }
  }

  # Maintenance window
  maintenance_policy {
    daily_maintenance_window {
      start_time = "03:00"
    }
  }

  # Resource labels
  resource_labels = local.labels
}

# System Node Pool
resource "google_container_node_pool" "system" {
  name       = "system"
  location   = var.region
  cluster    = google_container_cluster.quantum.name
  node_count = var.system_node_count
  project    = var.project_id

  node_config {
    machine_type = var.system_machine_type
    disk_size_gb = 100
    disk_type    = "pd-standard"

    labels = merge(local.labels, {
      "quantum.io/node-type" = "system"
    })

    taint {
      key    = "quantum.io/system"
      value  = "true"
      effect = "NO_SCHEDULE"
    }

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform"
    ]

    dynamic "workload_metadata_config" {
      for_each = var.enable_workload_identity ? [1] : []
      content {
        mode = "GKE_METADATA"
      }
    }

    metadata = {
      disable-legacy-endpoints = "true"
    }
  }
}

# CPU Node Pool
resource "google_container_node_pool" "cpu" {
  name     = "cpu"
  location = var.region
  cluster  = google_container_cluster.quantum.name
  project  = var.project_id

  autoscaling {
    min_node_count = var.cpu_min_nodes
    max_node_count = var.cpu_max_nodes
  }

  node_config {
    machine_type = var.cpu_machine_type
    disk_size_gb = 200
    disk_type    = "pd-ssd"
    spot         = var.enable_spot

    labels = merge(local.labels, {
      "quantum.io/node-type" = "cpu"
      "workload"             = "compute"
    })

    dynamic "gvnic" {
      for_each = var.enable_gvnic ? [1] : []
      content {
        enabled = true
      }
    }

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform"
    ]

    dynamic "workload_metadata_config" {
      for_each = var.enable_workload_identity ? [1] : []
      content {
        mode = "GKE_METADATA"
      }
    }

    metadata = {
      disable-legacy-endpoints = "true"
    }
  }
}

# GPU Node Pool
resource "google_container_node_pool" "gpu" {
  provider = google-beta

  name     = "gpu"
  location = var.region
  cluster  = google_container_cluster.quantum.name
  project  = var.project_id

  autoscaling {
    min_node_count = var.gpu_min_nodes
    max_node_count = var.gpu_max_nodes
  }

  # Compact placement for low-latency multi-node GPU jobs
  dynamic "placement_policy" {
    for_each = var.enable_compact_placement ? [1] : []
    content {
      type = "COMPACT"
    }
  }

  node_config {
    machine_type = var.gpu_machine_type
    disk_size_gb = 200
    disk_type    = "pd-ssd"

    guest_accelerator {
      type  = var.gpu_accelerator_type
      count = var.gpu_accelerator_count
      gpu_driver_installation_config {
        gpu_driver_version = "DEFAULT"
      }
    }

    labels = merge(local.labels, {
      "quantum.io/node-type" = "gpu"
      "workload"             = "gpu"
      "nvidia.com/gpu"       = "true"
    })

    taint {
      key    = "nvidia.com/gpu"
      value  = "true"
      effect = "NO_SCHEDULE"
    }

    dynamic "gvnic" {
      for_each = var.enable_gvnic ? [1] : []
      content {
        enabled = true
      }
    }

    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform"
    ]

    dynamic "workload_metadata_config" {
      for_each = var.enable_workload_identity ? [1] : []
      content {
        mode = "GKE_METADATA"
      }
    }

    metadata = {
      disable-legacy-endpoints = "true"
    }
  }
}

# Filestore Instance (High-performance NFS)
resource "google_filestore_instance" "quantum" {
  count = var.enable_filestore ? 1 : 0

  name     = "filestore-${local.cluster_name}"
  location = var.zone
  tier     = var.filestore_tier
  project  = var.project_id

  file_shares {
    capacity_gb = var.filestore_capacity_gb
    name        = "quantum_data"
  }

  networks {
    network = google_compute_network.quantum.name
    modes   = ["MODE_IPV4"]
  }

  labels = local.labels
}

# Provider configuration for Kubernetes resources
data "google_client_config" "default" {}

provider "kubernetes" {
  host  = "https://${google_container_cluster.quantum.endpoint}"
  token = data.google_client_config.default.access_token
  cluster_ca_certificate = base64decode(
    google_container_cluster.quantum.master_auth[0].cluster_ca_certificate
  )
}

provider "helm" {
  kubernetes {
    host  = "https://${google_container_cluster.quantum.endpoint}"
    token = data.google_client_config.default.access_token
    cluster_ca_certificate = base64decode(
      google_container_cluster.quantum.master_auth[0].cluster_ca_certificate
    )
  }
}
