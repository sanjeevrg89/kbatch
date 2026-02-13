# Hot Standby Configuration
# Maintains minimal resources in DR region ready for immediate scale-up

terraform {
  required_version = ">= 1.0"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 5.0"
    }
  }
}

# Hot Standby State Machine
variable "hot_standby_enabled" {
  description = "Enable hot standby mode"
  type        = bool
  default     = true
}

variable "standby_state" {
  description = "Current standby state (active, warm, cold)"
  type        = string
  default     = "warm"

  validation {
    condition     = contains(["active", "warm", "cold"], var.standby_state)
    error_message = "State must be one of: active, warm, cold."
  }
}

# Warm Standby: Minimal resources, fast scale-up (default)
module "warm_standby" {
  source = "./modules/warm-standby"

  count   = var.standby_state == "warm" ? 1 : 0
  project = var.project_id
  region  = var.dr_region

  # Warm standby configuration
  api_replicas          = 1  # Minimal replicas
  controller_replicas   = 1
  status_sync_replicas  = 1

  # Resource limits (minimal)
  api_cpu          = "500m"
  api_memory       = "1Gi"
  controller_cpu   = "500m"
  controller_memory = "1Gi"

  # Auto-scaling configuration
  api_min_replicas      = 1
  api_max_replicas      = 10
  controller_min_replicas = 1
  controller_max_replicas = 5
}

# Active Standby: Full resources, handling traffic (failover state)
module "active_standby" {
  source = "./modules/active-standby"

  count   = var.standby_state == "active" ? 1 : 0
  project = var.project_id
  region  = var.dr_region

  # Active configuration (same as primary)
  api_replicas          = 5
  controller_replicas   = 2
  status_sync_replicas  = 2

  # Resource limits (full capacity)
  api_cpu          = "2000m"
  api_memory       = "4Gi"
  controller_cpu   = "1000m"
  controller_memory = "2Gi"

  # Auto-scaling configuration
  api_min_replicas      = 3
  api_max_replicas      = 20
  controller_min_replicas = 2
  controller_max_replicas = 10
}

# Cold Standby: Infrastructure only, manual scale-up
module "cold_standby" {
  source = "./modules/cold-standby"

  count   = var.standby_state == "cold" ? 1 : 0
  project = var.project_id
  region  = var.dr_region

  # Cold standby: No running pods, just infrastructure
  infrastructure_only = true
}

# Failover Automation
resource "google_cloudfunctions2_function" "failover_function" {
  name        = "quantumhpc-failover"
  location    = var.dr_region
  description = "Automated failover function"

  build_config {
    runtime = "python311"
    entry_point = "failover_handler"

    source {
      storage_source {
        bucket = google_storage_bucket.function_source.name
        object = "failover_function.zip"
      }
    }
  }

  service_config {
    available_memory   = "256M"
    timeout_seconds    = 300
    max_instance_count = 1

    environment_variables = {
      PROJECT_ID          = var.project_id
      PRIMARY_REGION      = var.primary_region
      DR_REGION           = var.dr_region
      CLUSTER_NAME        = var.cluster_name
      DATABASE_INSTANCE   = google_sql_database_instance.dr_database.name
      REDIS_INSTANCE      = google_redis_instance.dr_redis.name
    }

    secret_environment_variables {
      key = "SLACK_WEBHOOK_URL"
      secret = google_secret_manager_secret.slack_webhook.secret_id
    }
  }

  event_trigger {
    trigger_region = var.dr_region
    event_type     = "google.cloud.pubsub.topic.v1.messagePublished"
    pubsub_topic   = google_pubsub_topic.failover_topic.id
    retry_policy   = "RETRY_POLICY_DO_NOT_RETRY"
  }
}

# Pub/Sub topic for failover triggers
resource "google_pubsub_topic" "failover_topic" {
  name = "quantumhpc-failover"

  labels = {
    purpose = "disaster-recovery"
  }
}

# Monitoring and Health Checks
resource "google_monitoring_uptime_check_config" "dr_health_check" {
  display_name        = "DR Region Health Check"
  monitored_resource {
    type      = "uptime_url"
    labels    = {
      project_id = var.project_id
      host       = "api-dr.quantumhpc.io"
    }
  }

  http_check {
    path         = "/health"
    port         = 443
    use_ssl      = true
    validate_ssl = true
  }

  timeout         = "10s"
  check_interval  = "60s"
  selected_regions = ["USA", "EUROPE", "ASIA_PACIFIC"]
}

# Alert policies for failover
resource "google_monitoring_alert_policy" "failover_alert" {
  display_name = "DR Failover Required"
  combiner     = "OR"

  conditions {
    display_name = "Primary region down"
    condition_threshold {
      filter          = "resource.type=\"gce_instance\" AND resource.labels.zone:\"${var.primary_region}\""
      comparison      = "COMPARISON_LT"
      threshold_value = 1
      duration        = "300s"
      aggregations {
        alignment_period     = "60s"
        per_series_aligner  = "ALIGN_COUNT"
        cross_series_reducer = "REDUCE_COUNT"
      }
    }
  }

  alert_strategy {
    notification_rate_limit {
      period = "300s"
    }
  }

  notification_channels = [
    google_monitoring_notification_channel.email.id,
    google_monitoring_notification_channel.slack.id
  ]

  documentation {
    content = "Primary region is down. Initiate failover to DR region."
    mime_type = "text/markdown"
  }
}

# Notification channels
resource "google_monitoring_notification_channel" "email" {
  display_name = "Email Notifications"
  type         = "email"
  labels = {
    email_address = "ops@quantumhpc.io"
  }
}

resource "google_monitoring_notification_channel" "slack" {
  display_name = "Slack Notifications"
  type         = "slack"
  labels = {
    channel_name = "#incidents"
    team_name    = "QuantumHPC Ops"
  }
}

# State management
resource "google_storage_bucket_object" "standby_state" {
  name   = "current-standby-state.json"
  bucket = google_storage_bucket.dr_state_bucket.name
  content = jsonencode({
    state      = var.standby_state
    updated_at = timestamp()
    updated_by = "terraform"
    region     = var.dr_region
  })
}

resource "google_storage_bucket" "dr_state_bucket" {
  name          = "quantumhpc-dr-state-${var.project_id}"
  location      = var.dr_region
  force_destroy = false
  storage_class = "STANDARD"

  uniform_bucket_level_access = true

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      num_newer_versions = 10
    }
    action {
      type = "Delete"
    }
  }
}

# Outputs
output "standby_state" {
  description = "Current standby state"
  value       = var.standby_state
}

output "failover_function_url" {
  description = "URL to trigger failover"
  value       = google_cloudfunctions2_function.failover_function.url
}

output "health_check_url" {
  description = "DR health check URL"
  value       = "https://api-dr.quantumhpc.io/health"
}
