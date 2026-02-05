# Multi-Region DR Infrastructure for QuantumHPC
# This Terraform configuration sets up hot standby infrastructure in DR region

terraform {
  required_version = ">= 1.0"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }

  backend "gcs" {
    bucket = "quantumhpc-terraform-state"
    prefix = "dr/multi-region"
  }
}

# DR Region Configuration
variable "dr_region" {
  description = "DR region"
  type        = string
  default     = "us-west1"
}

variable "primary_region" {
  description = "Primary region"
  type        = string
  default     = "us-central1"
}

variable "project_id" {
  description = "GCP project ID"
  type        = string
}

variable "cluster_name" {
  description = "Cluster name"
  type        = string
  default     = "quantumhpc-dr"
}

# DR GKE Cluster (Minimized - Hot Standby)
resource "google_container_cluster" "dr_cluster" {
  name     = var.cluster_name
  location = var.dr_region

  # Enable Autopilot for easier management
  enable_autopilot = true

  # Network configuration
  network    = google_compute_network.dr_network.name
  subnetwork = google_compute_subnetwork.dr_subnetwork.name

  # Private cluster
  private_cluster_config {
    enable_private_endpoint = true
    master_ipv4_cidr_block  = "172.16.0.0/28"
  }

  # Release channel
  release_channel {
    channel = "REGULAR"
  }

  # Workload identity
  workload_identity_config {
    workload_pool = "${var.project_id}.svc.id.goog"
  }

  # Maintenance window (different from primary)
  maintenance_policy {
    daily_maintenance_window {
      start_time = "03:00"  # 3 AM in DR region
    }
  }

  # Backup and DR configuration
  backup_config {
    backup_locations = [
      {
        region      = var.primary_region
        managed     = true
        kms_key_url = ""
      }
    ]
  }

  # Labels
  labels = {
    environment = "dr"
    managed-by  = "terraform"
  }

  depends_on = [
    google_compute_network.dr_network,
    google_compute_subnetwork.dr_subnetwork
  ]
}

# DR Network Configuration
resource "google_compute_network" "dr_network" {
  name                    = "quantumhpc-dr-network"
  project                 = var.project_id
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"
}

resource "google_compute_subnetwork" "dr_subnetwork" {
  name          = "quantumhpc-dr-subnetwork"
  project       = var.project_id
  region        = var.dr_region
  network       = google_compute_network.dr_network.name
  ip_cidr_range = "10.2.0.0/16"

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = "10.3.0.0/16"
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = "10.4.0.0/16"
  }

  private_ip_google_access = true
}

# VPC Peering (for cross-region communication)
resource "google_compute_network_peering" "dr_to_primary" {
  name         = "dr-to-primary-peering"
  network      = google_compute_network.dr_network.id
  peer_network = "projects/${var.project_id}/global/networks/quantumhpc-network"

  import_custom_routes = true
  export_custom_routes = true

  depends_on = [
    google_compute_network.dr_network
  ]
}

resource "google_compute_network_peering" "primary_to_dr" {
  name         = "primary-to-dr-peering"
  network      = "projects/${var.project_id}/global/networks/quantumhpc-network"
  peer_network = google_compute_network.dr_network.id

  import_custom_routes = true
  export_custom_routes = true

  depends_on = [
    google_compute_network_peering.dr_to_primary
  ]
}

# Cloud SQL (Standby Instance)
resource "google_sql_database_instance" "dr_database" {
  name             = "quantumhpc-db-dr"
  database_version = "POSTGRES_15"
  region           = var.dr_region

  settings {
    tier = "db-custom-4-16384"  # Smaller than primary (standby)

    # Standby configuration
    availability_type = "REGIONAL"
    activation_policy = "NEVER"  # Hot standby (always off unless failover)
    disk_autoresize  = true
    disk_size        = 100
    disk_type        = "PD_SSD"

    # Backup configuration
    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      transaction_log_retention_days = 7
      retained_backups              = 7
      start_time                     = "03:00"  # Different from primary
    }

    # IP configuration
    ip_configuration {
      ipv4_enabled = true
      require_ssl  = true

      authorized_networks {
        name  = "dr-cluster"
        value = "10.2.0.0/16"
      }
    }

    # Database flags
    database_flags {
      name  = "max_connections"
      value = "100"
    }
  }

  # Replica configuration
  replica_configuration {
    failover_target = false
  }

  deletion_protection = true

  depends_on = [
    google_compute_subnetwork.dr_subnetwork
  ]
}

# Redis (Memorystore)
resource "google_redis_instance" "dr_redis" {
  name           = "quantumhpc-redis-dr"
  region         = var.dr_region
  memory_size_gb = 1  # Smaller than primary

  auth_enabled = true
  tier         = "STANDARD_HA"

  location_id             = "${var.dr_region}-a"
  alternative_location_id = "${var.dr_region}-b"

  redis_version     = "REDIS_7_X"
  display_name      = "QuantumHPC DR Redis"
  reserved_ip_range = "10.5.0.0/29"

  labels = {
    environment = "dr"
  }

  maintenance_policy {
    weekly_maintenance_window {
      day = "SUNDAY"
      start_time {
        hours   = 3
        minutes = 0
      }
    }
  }
}

# Cloud Storage (for cross-region replication)
resource "google_storage_bucket" "dr_storage" {
  name          = "quantumhpc-dr-${var.project_id}"
  location      = var.dr_region
  force_destroy = false
  storage_class = "NEARLINE"

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      age = 90
    }
    action {
      type = "Delete"
    }
  }

  logging {
    log_bucket = google_storage_bucket.logging_bucket.id
  }
}

# Logging bucket
resource "google_storage_bucket" "logging_bucket" {
  name          = "quantumhpc-dr-logs-${var.project_id}"
  location      = var.dr_region
  force_destroy = false
  storage_class = "COLDLINE"

  uniform_bucket_level_access = true
}

# Cloud DNS (for failover)
resource "google_dns_record_set" "dr_api" {
  name = "api.quantumhpc.io."
  type = "A"
  ttl  = 60

  managed_zone = data.google_dns_managed_zone.primary_zone.name

  rrdatas = []  # Empty initially (pointed to during failover)
}

data "google_dns_managed_zone" "primary_zone" {
  name = "quantumhpc-zone"
}

# Pub/Sub (for cross-region replication)
resource "google_pubsub_topic" "dr_replication" {
  name = "quantumhpc-dr-replication"

  labels = {
    environment = "dr"
  }
}

resource "google_pubsub_subscription" "dr_replication_sub" {
  name  = "quantumhpc-dr-replication-sub"
  topic = google_pubsub_topic.dr_replication.id

  ack_deadline_seconds = 600

  push_config {
    push_endpoint = ""  # Set to primary region endpoint
  }

  expiration_policy {
    ttl = ""  # Never expire
  }

  message_retention_duration = "604800s"  # 7 days
}

# Cloud NAT (for outbound internet access)
resource "google_compute_router" "dr_router" {
  name    = "quantumhpc-dr-router"
  region  = var.dr_region
  network = google_compute_network.dr_network.id
}

resource "google_compute_router_nat" "dr_nat" {
  name                               = "quantumhpc-dr-nat"
  router                             = google_compute_router.dr_router.name
  region                             = var.dr_region
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"

  log_config {
    enable = true
    filter = "ERRORS_ONLY"
  }
}

# Outputs
output "dr_cluster_name" {
  description = "DR cluster name"
  value       = google_container_cluster.dr_cluster.name
}

output "dr_cluster_endpoint" {
  description = "DR cluster endpoint"
  value       = google_container_cluster.dr_cluster.endpoint
}

output "dr_database_instance" {
  description = "DR database instance"
  value       = google_sql_database_instance.dr_database.connection_name
}

output "dr_redis_host" {
  description = "DR Redis host"
  value       = google_redis_instance.dr_redis.host
}

output "dr_network_name" {
  description = "DR network name"
  value       = google_compute_network.dr_network.name
}

output "dr_subnetwork_name" {
  description = "DR subnetwork name"
  value       = google_compute_subnetwork.dr_subnetwork.name
}
