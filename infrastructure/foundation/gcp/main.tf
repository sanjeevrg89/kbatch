# QuantumHPC - GCP Foundation Layer
# Layer 1: VPCs, IAM, Storage (Run once, rarely changes)

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }

  backend "gcs" {
    # Configure via backend.tf or -backend-config
    # bucket = "quantum-terraform-state"
    # prefix = "foundation/gcp"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}

locals {
  name = "quantum-${var.environment}"

  labels = {
    project     = "quantumhpc"
    layer       = "foundation"
    environment = var.environment
    managed_by  = "terraform"
  }
}

################################################################################
# VPC for Worker Clusters
################################################################################

resource "google_compute_network" "vpc" {
  name                    = "${local.name}-vpc"
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"

  project = var.project_id
}

# Subnet for worker nodes
resource "google_compute_subnetwork" "private" {
  name          = "${local.name}-private"
  ip_cidr_range = var.subnet_cidr
  region        = var.region
  network       = google_compute_network.vpc.id

  private_ip_google_access = true

  # Secondary IP ranges for GKE pods and services
  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = var.pods_cidr
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = var.services_cidr
  }

  log_config {
    aggregation_interval = "INTERVAL_5_SEC"
    flow_sampling        = 0.5
    metadata             = "INCLUDE_ALL_METADATA"
  }

  project = var.project_id
}

# Cloud Router for NAT
resource "google_compute_router" "router" {
  name    = "${local.name}-router"
  region  = var.region
  network = google_compute_network.vpc.id

  project = var.project_id
}

# Cloud NAT for private nodes to reach internet
resource "google_compute_router_nat" "nat" {
  name   = "${local.name}-nat"
  router = google_compute_router.router.name
  region = var.region

  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"

  log_config {
    enable = true
    filter = "ERRORS_ONLY"
  }

  project = var.project_id
}

# Firewall rules
resource "google_compute_firewall" "allow_internal" {
  name    = "${local.name}-allow-internal"
  network = google_compute_network.vpc.id

  allow {
    protocol = "tcp"
    ports    = ["0-65535"]
  }

  allow {
    protocol = "udp"
    ports    = ["0-65535"]
  }

  allow {
    protocol = "icmp"
  }

  source_ranges = [
    var.subnet_cidr,
    var.pods_cidr,
    var.services_cidr,
  ]

  project = var.project_id
}

resource "google_compute_firewall" "allow_ssh" {
  name    = "${local.name}-allow-ssh"
  network = google_compute_network.vpc.id

  allow {
    protocol = "tcp"
    ports    = ["22"]
  }

  source_ranges = ["35.235.240.0/20"] # IAP CIDR

  project = var.project_id
}

################################################################################
# IAM for Cluster API
################################################################################

# Service account for Cluster API controller
resource "google_service_account" "capi_controller" {
  account_id   = "${local.name}-capi-controller"
  display_name = "Cluster API Controller"
  description  = "Service account for Cluster API GCP provider"

  project = var.project_id
}

# Grant permissions to Cluster API controller
resource "google_project_iam_member" "capi_controller" {
  for_each = toset([
    "roles/compute.admin",
    "roles/iam.serviceAccountUser",
    "roles/container.admin",
    "roles/resourcemanager.projectIamAdmin",
  ])

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.capi_controller.email}"
}

# Workload Identity binding (for CAPI running in management cluster)
resource "google_service_account_iam_member" "capi_workload_identity" {
  service_account_id = google_service_account.capi_controller.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.management_cluster_project_id}.svc.id.goog[capi-system/capg-controller-manager]"
}

# Service account for GKE nodes
resource "google_service_account" "gke_nodes" {
  account_id   = "${local.name}-gke-nodes"
  display_name = "GKE Worker Nodes"
  description  = "Service account for GKE worker nodes"

  project = var.project_id
}

resource "google_project_iam_member" "gke_nodes" {
  for_each = toset([
    "roles/logging.logWriter",
    "roles/monitoring.metricWriter",
    "roles/monitoring.viewer",
    "roles/storage.objectViewer",
  ])

  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.gke_nodes.email}"
}

################################################################################
# GCS Buckets for Data Storage
################################################################################

resource "google_storage_bucket" "data" {
  name          = "${local.name}-data"
  location      = var.region
  force_destroy = false

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  encryption {
    default_kms_key_name = google_kms_crypto_key.data.id
  }

  labels = local.labels

  project = var.project_id
}

resource "google_storage_bucket" "models" {
  name          = "${local.name}-models"
  location      = var.region
  force_destroy = false

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  encryption {
    default_kms_key_name = google_kms_crypto_key.data.id
  }

  labels = local.labels

  project = var.project_id
}

################################################################################
# KMS for Encryption
################################################################################

resource "google_kms_key_ring" "quantum" {
  name     = "${local.name}-keyring"
  location = var.region

  project = var.project_id
}

resource "google_kms_crypto_key" "data" {
  name     = "data-encryption"
  key_ring = google_kms_key_ring.quantum.id

  rotation_period = "7776000s" # 90 days

  lifecycle {
    prevent_destroy = true
  }
}

resource "google_kms_crypto_key" "gke" {
  name     = "gke-encryption"
  key_ring = google_kms_key_ring.quantum.id

  rotation_period = "7776000s" # 90 days

  lifecycle {
    prevent_destroy = true
  }
}

# Grant GKE permission to use encryption key
resource "google_kms_crypto_key_iam_member" "gke" {
  crypto_key_id = google_kms_crypto_key.gke.id
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "serviceAccount:service-${data.google_project.current.number}@container-engine-robot.iam.gserviceaccount.com"
}

data "google_project" "current" {
  project_id = var.project_id
}

################################################################################
# Artifact Registry for Container Images
################################################################################

resource "google_artifact_registry_repository" "frameworks" {
  location      = var.region
  repository_id = "quantum-frameworks"
  description   = "Container images for HPC frameworks"
  format        = "DOCKER"

  labels = local.labels

  project = var.project_id
}

################################################################################
# Outputs (Used by Cluster API)
################################################################################

output "project_id" {
  description = "GCP project ID"
  value       = var.project_id
}

output "network_name" {
  description = "VPC network name"
  value       = google_compute_network.vpc.name
}

output "network_self_link" {
  description = "VPC network self link"
  value       = google_compute_network.vpc.self_link
}

output "subnet_name" {
  description = "Subnet name for worker nodes"
  value       = google_compute_subnetwork.private.name
}

output "subnet_self_link" {
  description = "Subnet self link"
  value       = google_compute_subnetwork.private.self_link
}

output "pods_range_name" {
  description = "Secondary range name for pods"
  value       = "pods"
}

output "services_range_name" {
  description = "Secondary range name for services"
  value       = "services"
}

output "capi_service_account_email" {
  description = "Service account email for Cluster API controller"
  value       = google_service_account.capi_controller.email
}

output "gke_node_service_account_email" {
  description = "Service account email for GKE nodes"
  value       = google_service_account.gke_nodes.email
}

output "kms_key_id" {
  description = "KMS key ID for GKE encryption"
  value       = google_kms_crypto_key.gke.id
}

output "gcs_data_bucket" {
  description = "GCS bucket for HPC data"
  value       = google_storage_bucket.data.name
}

output "gcs_models_bucket" {
  description = "GCS bucket for ML models"
  value       = google_storage_bucket.models.name
}

output "artifact_registry_repository" {
  description = "Artifact Registry repository URL"
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.frameworks.repository_id}"
}

output "region" {
  description = "GCP region"
  value       = var.region
}
