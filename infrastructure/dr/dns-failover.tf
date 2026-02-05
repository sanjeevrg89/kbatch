# DNS Failover Configuration
# Manages DNS routing for failover scenarios

terraform {
  required_version = ">= 1.0"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }
}

# Cloud DNS Managed Zone
resource "google_dns_managed_zone" "primary_zone" {
  name        = "quantumhpc-zone"
  dns_name    = "quantumhpc.io."
  description = "QuantumHPC primary DNS zone"

  labels = {
    environment = "production"
  }

  dnssec_config {
    state = "on"
  }
}

# Primary Region Records
resource "google_dns_record_set" "api_primary" {
  name         = "api.${google_dns_managed_zone.primary_zone.dns_name}"
  type         = "A"
  ttl          = 60
  managed_zone = google_dns_managed_zone.primary_zone.name

  # Load balancer IPs for primary region
  rrdatas = [
    var.primary_lb_ips[0],
    var.primary_lb_ips[1],
    var.primary_lb_ips[2]
  ]
}

resource "google_dns_record_set" "app_primary" {
  name         = "app.${google_dns_managed_zone.primary_zone.dns_name}"
  type         = "CNAME"
  ttl          = 60
  managed_zone = google_dns_managed_zone.primary_zone.name

  rrdatas = ["api.${google_dns_managed_zone.primary_zone.dns_name}"]
}

# DR Region Records (initially empty or pointing to health check endpoint)
resource "google_dns_record_set" "api_dr" {
  name         = "api-dr.${google_dns_managed_zone.primary_zone.dns_name}"
  type         = "A"
  ttl          = 60
  managed_zone = google_dns_managed_zone.primary_zone.name

  # DR load balancer IPs (empty initially, populated during failover)
  rrdatas = var.dr_enabled ? var.dr_lb_ips : []
}

# Health Check Records
resource "google_dns_record_set" "health_check" {
  name         = "health.${google_dns_managed_zone.primary_zone.dns_name}"
  type         = "A"
  ttl          = 60
  managed_zone = google_dns_managed_zone.primary_zone.name

  # Global health check endpoint
  rrdatas = ["1.2.3.4"]  # Replace with actual health check IP
}

# DNS Failover Automation
resource "google_compute_health_check" "primary_region" {
  name                = "quantumhpc-primary-health-check"
  check_interval_sec  = 10
  timeout_sec         = 5
  healthy_threshold   = 2
  unhealthy_threshold = 3

  http_health_check {
    port         = 8080
    request_path = "/health"
    proxy_header = "NONE"
  }

  log_config {
    enable = true
  }
}

resource "google_compute_health_check" "dr_region" {
  name                = "quantumhpc-dr-health-check"
  check_interval_sec  = 10
  timeout_sec         = 5
  healthy_threshold   = 2
  unhealthy_threshold = 3

  http_health_check {
    port         = 8080
    request_path = "/health"
    proxy_header = "NONE"
  }

  log_config {
    enable = true
  }
}

# Backend Services for Routing
resource "google_compute_backend_service" "primary_backend" {
  name        = "quantumhpc-primary-backend"
  port_name   = "http"
  protocol    = "HTTP"
  timeout_sec = 30

  health_checks = [google_compute_health_check.primary_region.id]

  load_balancing_scheme = "INTERNAL_MANAGED"

  backend {
    group = google_compute_region_network_endpoint_group.primary_mig.id
  }
}

resource "google_compute_backend_service" "dr_backend" {
  name        = "quantumhpc-dr-backend"
  port_name   = "http"
  protocol    = "HTTP"
  timeout_sec = 30

  health_checks = [google_compute_health_check.dr_region.id]

  load_balancing_scheme = "INTERNAL_MANAGED"

  backend {
    group = google_compute_region_network_endpoint_group.dr_mig.id
  }

  # DR backend is disabled initially
  enable_cdn = false
}

# URL Map for Routing Logic
resource "google_compute_url_map" "failover_router" {
  name            = "quantumhpc-failover-router"
  description     = "Routes traffic based on region health"

  default_service = google_compute_backend_service.primary_backend.id

  host_rule {
    hosts        = ["*"]
    path_matcher = "failover-matcher"
  }

  path_matcher {
    name            = "failover-matcher"
    default_service = google_compute_backend_service.primary_backend.id

    route_rules {
      priority       = 100
      match_rules {
        full_path_match = "/failover-to-dr"
      }
      url_redirect {
        https_redirect = true
        host_redirect  = "api-dr.quantumhpc.io"
        path_redirect  = "/"
        redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
      }
    }
  }
}

# Target HTTP Proxy
resource "google_compute_target_http_proxy" "failover_proxy" {
  name    = "quantumhpc-failover-proxy"
  url_map = google_compute_url_map.failover_router.id
}

# Global Forwarding Rule
resource "google_compute_global_forwarding_rule" "failover_rule" {
  name       = "quantumhpc-failover-rule"
  target     = google_compute_target_http_proxy.failover_proxy.id
  port_range = "80"
  ip_protocol = "TCP"
}

# Failover State Storage
resource "google_storage_bucket_object" "failover_state" {
  name   = "failover-state.json"
  bucket = google_storage_bucket.failover_state.name
  content = jsonencode({
    active_region = "primary"
    last_failover = null
    failback_enabled = true
    health_checks = {
      primary_healthy = true
      dr_healthy = true
    }
  })
}

resource "google_storage_bucket" "failover_state" {
  name          = "quantumhpc-failover-state-${var.project_id}"
  location      = "US"
  force_destroy = false
  storage_class = "STANDARD"

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      num_newer_versions = 5
    }
    action {
      type = "Delete"
    }
  }
}

# Variables
variable "primary_lb_ips" {
  description = "Primary region load balancer IPs"
  type        = list(string)
  default     = []
}

variable "dr_lb_ips" {
  description = "DR region load balancer IPs"
  type        = list(string)
  default     = []
}

variable "dr_enabled" {
  description = "Enable DR region"
  type        = bool
  default     = false
}

# Outputs
output "primary_api_endpoint" {
  description = "Primary API endpoint"
  value       = "https://api.quantumhpc.io"
}

output "dr_api_endpoint" {
  description = "DR API endpoint"
  value       = "https://api-dr.quantumhpc.io"
}

output "health_check_endpoint" {
  description = "Health check endpoint"
  value       = "https://health.quantumhpc.io"
}

output "failover_state_url" {
  description = "URL to check failover state"
  value       = "gs://${google_storage_bucket.failover_state.name}/failover-state.json"
}
