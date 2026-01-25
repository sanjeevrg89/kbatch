# QuantumHPC - GCP Outputs

output "project_id" {
  description = "GCP Project ID"
  value       = var.project_id
}

output "region" {
  description = "GCP region"
  value       = var.region
}

output "cluster_name" {
  description = "GKE cluster name"
  value       = google_container_cluster.quantum.name
}

output "cluster_id" {
  description = "GKE cluster ID"
  value       = google_container_cluster.quantum.id
}

output "cluster_endpoint" {
  description = "GKE cluster endpoint"
  value       = google_container_cluster.quantum.endpoint
  sensitive   = true
}

output "cluster_ca_certificate" {
  description = "GKE cluster CA certificate"
  value       = google_container_cluster.quantum.master_auth[0].cluster_ca_certificate
  sensitive   = true
}

output "configure_kubectl" {
  description = "Command to configure kubectl"
  value       = "gcloud container clusters get-credentials ${google_container_cluster.quantum.name} --region ${var.region} --project ${var.project_id}"
}

output "network_name" {
  description = "VPC network name"
  value       = google_compute_network.quantum.name
}

output "subnet_name" {
  description = "Subnet name"
  value       = google_compute_subnetwork.quantum.name
}

output "filestore_ip" {
  description = "Filestore instance IP address"
  value       = var.enable_filestore ? google_filestore_instance.quantum[0].networks[0].ip_addresses[0] : null
}

output "filestore_mount_path" {
  description = "Filestore mount path"
  value       = var.enable_filestore ? "/quantum_data" : null
}
