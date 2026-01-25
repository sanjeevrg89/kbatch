# QuantumHPC Control Plane - GKE Infrastructure
# This provisions the centralized control plane on Google Cloud

terraform {
  required_version = ">= 1.0"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.24"
    }
  }

  backend "gcs" {
    bucket = "quantumhpc-terraform-state"
    prefix = "control-plane"
  }
}

provider "google" {
  project = var.project_id
  region  = var.region
}

# ===========================
# GKE Cluster (Control Plane)
# ===========================

resource "google_container_cluster" "quantum_control" {
  name     = "quantumhpc-control"
  location = var.region

  # We use Standard mode (not Autopilot) for more control
  initial_node_count       = 1
  remove_default_node_pool = true

  # Network configuration
  network    = google_compute_network.control_vpc.name
  subnetwork = google_compute_subnetwork.control_subnet.name

  # IP allocation for pods and services
  ip_allocation_policy {
    cluster_secondary_range_name  = "pods"
    services_secondary_range_name = "services"
  }

  # Master authorized networks (restrict access)
  master_authorized_networks_config {
    cidr_blocks {
      cidr_block   = "0.0.0.0/0" # TODO: Restrict to office/VPN IPs
      display_name = "All networks (temp)"
    }
  }

  # Enable Workload Identity for secure secret access
  workload_identity_config {
    workload_pool = "${var.project_id}.svc.id.goog"
  }

  # Maintenance window
  maintenance_policy {
    daily_maintenance_window {
      start_time = "03:00" # 3 AM UTC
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
  }

  # Enable binary authorization
  binary_authorization {
    evaluation_mode = "PROJECT_SINGLETON_POLICY_ENFORCE"
  }
}

# Node pool for control plane workloads
resource "google_container_node_pool" "control_pool" {
  name       = "control-pool"
  cluster    = google_container_cluster.quantum_control.id
  location   = var.region
  node_count = var.node_count

  autoscaling {
    min_node_count = var.min_node_count
    max_node_count = var.max_node_count
  }

  node_config {
    machine_type = var.machine_type # n2-standard-4 (4 vCPU, 16 GB)
    disk_size_gb = 100
    disk_type    = "pd-standard"

    # Service account with minimal permissions
    service_account = google_service_account.gke_nodes.email
    oauth_scopes = [
      "https://www.googleapis.com/auth/cloud-platform"
    ]

    # Workload Identity
    workload_metadata_config {
      mode = "GKE_METADATA"
    }

    # Labels for organization
    labels = {
      environment = "production"
      component   = "control-plane"
    }

    # Node metadata
    metadata = {
      disable-legacy-endpoints = "true"
    }

    # Shielded VM options
    shielded_instance_config {
      enable_secure_boot          = true
      enable_integrity_monitoring = true
    }
  }

  management {
    auto_repair  = true
    auto_upgrade = true
  }
}

# ===========================
# Networking
# ===========================

resource "google_compute_network" "control_vpc" {
  name                    = "quantumhpc-control-vpc"
  auto_create_subnetworks = false
}

resource "google_compute_subnetwork" "control_subnet" {
  name          = "quantumhpc-control-subnet"
  ip_cidr_range = "10.0.0.0/20"
  region        = var.region
  network       = google_compute_network.control_vpc.id

  secondary_ip_range {
    range_name    = "pods"
    ip_cidr_range = "10.4.0.0/14"
  }

  secondary_ip_range {
    range_name    = "services"
    ip_cidr_range = "10.8.0.0/20"
  }
}

# Cloud NAT for outbound internet access
resource "google_compute_router" "control_router" {
  name    = "quantumhpc-control-router"
  region  = var.region
  network = google_compute_network.control_vpc.id
}

resource "google_compute_router_nat" "control_nat" {
  name                               = "quantumhpc-control-nat"
  router                             = google_compute_router.control_router.name
  region                             = google_compute_router.control_router.region
  nat_ip_allocate_option             = "AUTO_ONLY"
  source_subnetwork_ip_ranges_to_nat = "ALL_SUBNETWORKS_ALL_IP_RANGES"
}

# ===========================
# Cloud SQL (PostgreSQL)
# ===========================

resource "google_sql_database_instance" "quantum_db" {
  name             = "quantumhpc-db-${var.environment}"
  database_version = "POSTGRES_15"
  region           = var.region

  settings {
    tier              = var.db_tier # db-custom-4-16384 (4 vCPU, 16 GB)
    availability_type = "REGIONAL"  # Multi-zone HA
    disk_size         = 100
    disk_type         = "PD_SSD"

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "02:00" # 2 AM UTC

      backup_retention_settings {
        retained_backups = 35 # 5 weeks
        retention_unit   = "COUNT"
      }
    }

    ip_configuration {
      ipv4_enabled    = false # Private IP only
      private_network = google_compute_network.control_vpc.id
    }

    database_flags {
      name  = "max_connections"
      value = "200"
    }

    database_flags {
      name  = "shared_buffers"
      value = "4194304" # 4 GB in 8KB pages
    }

    insights_config {
      query_insights_enabled  = true
      query_plans_per_minute  = 5
      query_string_length     = 1024
      record_application_tags = true
    }
  }

  deletion_protection = true
}

# Database
resource "google_sql_database" "quantum" {
  name     = "quantum"
  instance = google_sql_database_instance.quantum_db.name
}

# Database user
resource "google_sql_user" "quantum" {
  name     = "quantum"
  instance = google_sql_database_instance.quantum_db.name
  password = random_password.db_password.result
}

# ===========================
# Memorystore Redis
# ===========================

resource "google_redis_instance" "quantum_cache" {
  name           = "quantumhpc-redis-${var.environment}"
  tier           = "STANDARD_HA" # High availability
  memory_size_gb = var.redis_memory_gb
  region         = var.region
  redis_version  = "REDIS_7_0"

  authorized_network = google_compute_network.control_vpc.id
  connect_mode       = "PRIVATE_SERVICE_ACCESS"

  redis_configs = {
    maxmemory-policy = "allkeys-lru"
  }
}

# ===========================
# Secret Manager
# ===========================

# CoreWeave kubeconfig
resource "google_secret_manager_secret" "coreweave_kubeconfig" {
  secret_id = "coreweave-kubeconfig"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_iam_member" "coreweave_accessor" {
  secret_id = google_secret_manager_secret.coreweave_kubeconfig.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.quantum_controller.email}"
}

# Oracle Cloud kubeconfig
resource "google_secret_manager_secret" "oracle_kubeconfig" {
  secret_id = "oracle-kubeconfig"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_iam_member" "oracle_accessor" {
  secret_id = google_secret_manager_secret.oracle_kubeconfig.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.quantum_controller.email}"
}

# GCP Autopilot kubeconfig
resource "google_secret_manager_secret" "gcp_kubeconfig" {
  secret_id = "gke-autopilot-kubeconfig"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_iam_member" "gcp_accessor" {
  secret_id = google_secret_manager_secret.gcp_kubeconfig.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${google_service_account.quantum_controller.email}"
}

# Database password
resource "google_secret_manager_secret" "db_password" {
  secret_id = "quantum-db-password"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "db_password" {
  secret      = google_secret_manager_secret.db_password.id
  secret_data = random_password.db_password.result
}

# ===========================
# Service Accounts
# ===========================

# GKE node service account
resource "google_service_account" "gke_nodes" {
  account_id   = "quantumhpc-gke-nodes"
  display_name = "QuantumHPC GKE Nodes"
}

resource "google_project_iam_member" "gke_nodes_log_writer" {
  project = var.project_id
  role    = "roles/logging.logWriter"
  member  = "serviceAccount:${google_service_account.gke_nodes.email}"
}

resource "google_project_iam_member" "gke_nodes_metric_writer" {
  project = var.project_id
  role    = "roles/monitoring.metricWriter"
  member  = "serviceAccount:${google_service_account.gke_nodes.email}"
}

# Controller service account (for cross-cluster orchestration)
resource "google_service_account" "quantum_controller" {
  account_id   = "quantumhpc-controller"
  display_name = "QuantumHPC Orchestration Controller"
}

resource "google_project_iam_member" "controller_secret_accessor" {
  project = var.project_id
  role    = "roles/secretmanager.secretAccessor"
  member  = "serviceAccount:${google_service_account.quantum_controller.email}"
}

# Workload Identity binding
resource "google_service_account_iam_member" "controller_workload_identity" {
  service_account_id = google_service_account.quantum_controller.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[default/quantum-controller]"
}

# Status sync service account
resource "google_service_account" "quantum_status_sync" {
  account_id   = "quantumhpc-status-sync"
  display_name = "QuantumHPC Status Sync"
}

resource "google_project_iam_member" "status_sync_secret_accessor" {
  project = var.project_id
  role    = "roles/secretmanager.secretAccessor"
  member  = "serviceAccount:${google_service_account.quantum_status_sync.email}"
}

resource "google_service_account_iam_member" "status_sync_workload_identity" {
  service_account_id = google_service_account.quantum_status_sync.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "serviceAccount:${var.project_id}.svc.id.goog[default/quantum-status-sync]"
}

# ===========================
# Supporting Resources
# ===========================

# Random password for database
resource "random_password" "db_password" {
  length  = 32
  special = true
}

# Private service connection for Cloud SQL
resource "google_compute_global_address" "private_ip_address" {
  name          = "quantumhpc-private-ip"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.control_vpc.id
}

resource "google_service_networking_connection" "private_vpc_connection" {
  network                 = google_compute_network.control_vpc.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.private_ip_address.name]
}
