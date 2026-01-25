# QuantumHPC Control Plane - Outputs

# ===========================
# GKE Outputs
# ===========================

output "cluster_name" {
  description = "Name of the GKE cluster"
  value       = google_container_cluster.quantum_control.name
}

output "cluster_endpoint" {
  description = "GKE cluster endpoint"
  value       = google_container_cluster.quantum_control.endpoint
  sensitive   = true
}

output "cluster_ca_certificate" {
  description = "GKE cluster CA certificate"
  value       = google_container_cluster.quantum_control.master_auth[0].cluster_ca_certificate
  sensitive   = true
}

output "cluster_location" {
  description = "GKE cluster location"
  value       = google_container_cluster.quantum_control.location
}

output "get_credentials_command" {
  description = "Command to configure kubectl"
  value       = "gcloud container clusters get-credentials ${google_container_cluster.quantum_control.name} --region ${var.region} --project ${var.project_id}"
}

# ===========================
# Database Outputs
# ===========================

output "database_instance_name" {
  description = "Cloud SQL instance name"
  value       = google_sql_database_instance.quantum_db.name
}

output "database_connection_name" {
  description = "Cloud SQL connection name (for Cloud SQL Proxy)"
  value       = google_sql_database_instance.quantum_db.connection_name
}

output "database_private_ip" {
  description = "Cloud SQL private IP address"
  value       = google_sql_database_instance.quantum_db.private_ip_address
  sensitive   = true
}

output "database_name" {
  description = "Database name"
  value       = google_sql_database.quantum.name
}

output "database_user" {
  description = "Database user"
  value       = google_sql_user.quantum.name
  sensitive   = true
}

# ===========================
# Redis Outputs
# ===========================

output "redis_host" {
  description = "Redis instance host"
  value       = google_redis_instance.quantum_cache.host
  sensitive   = true
}

output "redis_port" {
  description = "Redis instance port"
  value       = google_redis_instance.quantum_cache.port
}

output "redis_memory_size_gb" {
  description = "Redis memory size in GB"
  value       = google_redis_instance.quantum_cache.memory_size_gb
}

# ===========================
# Secret Manager Outputs
# ===========================

output "coreweave_kubeconfig_secret" {
  description = "Secret Manager secret name for CoreWeave kubeconfig"
  value       = google_secret_manager_secret.coreweave_kubeconfig.secret_id
}

output "oracle_kubeconfig_secret" {
  description = "Secret Manager secret name for Oracle Cloud kubeconfig"
  value       = google_secret_manager_secret.oracle_kubeconfig.secret_id
}

output "gcp_kubeconfig_secret" {
  description = "Secret Manager secret name for GCP Autopilot kubeconfig"
  value       = google_secret_manager_secret.gcp_kubeconfig.secret_id
}

output "db_password_secret" {
  description = "Secret Manager secret name for database password"
  value       = google_secret_manager_secret.db_password.secret_id
}

# ===========================
# Service Account Outputs
# ===========================

output "controller_service_account_email" {
  description = "Email of the controller service account"
  value       = google_service_account.quantum_controller.email
}

output "status_sync_service_account_email" {
  description = "Email of the status sync service account"
  value       = google_service_account.quantum_status_sync.email
}

# ===========================
# Network Outputs
# ===========================

output "vpc_name" {
  description = "VPC network name"
  value       = google_compute_network.control_vpc.name
}

output "subnet_name" {
  description = "Subnet name"
  value       = google_compute_subnetwork.control_subnet.name
}

# ===========================
# Deployment Information
# ===========================

output "deployment_summary" {
  description = "Summary of deployed resources"
  value       = <<-EOT
    QuantumHPC Control Plane Deployment Summary
    ==========================================

    GKE Cluster: ${google_container_cluster.quantum_control.name}
    Region: ${var.region}

    Configure kubectl:
    $ ${local.kubectl_config_command}

    Database Connection:
    Host: ${google_sql_database_instance.quantum_db.private_ip_address}
    Database: ${google_sql_database.quantum.name}
    User: ${google_sql_user.quantum.name}

    Redis Cache:
    Host: ${google_redis_instance.quantum_cache.host}:${google_redis_instance.quantum_cache.port}

    Next Steps:
    1. Upload kubeconfigs to Secret Manager:
       - ${google_secret_manager_secret.coreweave_kubeconfig.secret_id}
       - ${google_secret_manager_secret.oracle_kubeconfig.secret_id}
       - ${google_secret_manager_secret.gcp_kubeconfig.secret_id}

    2. Deploy Kubernetes manifests:
       $ kubectl apply -f k8s/

    3. Verify deployments:
       $ kubectl get pods -n default
  EOT
}

# ===========================
# Locals
# ===========================

locals {
  kubectl_config_command = "gcloud container clusters get-credentials ${google_container_cluster.quantum_control.name} --region ${var.region} --project ${var.project_id}"
}
