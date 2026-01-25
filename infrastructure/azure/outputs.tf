# QuantumHPC - Azure Outputs

output "resource_group_name" {
  description = "Resource group name"
  value       = azurerm_resource_group.quantum.name
}

output "cluster_name" {
  description = "AKS cluster name"
  value       = azurerm_kubernetes_cluster.quantum.name
}

output "cluster_id" {
  description = "AKS cluster ID"
  value       = azurerm_kubernetes_cluster.quantum.id
}

output "cluster_fqdn" {
  description = "AKS cluster FQDN"
  value       = azurerm_kubernetes_cluster.quantum.fqdn
}

output "kube_config" {
  description = "Kubernetes config (sensitive)"
  value       = azurerm_kubernetes_cluster.quantum.kube_config_raw
  sensitive   = true
}

output "configure_kubectl" {
  description = "Command to configure kubectl"
  value       = "az aks get-credentials --resource-group ${azurerm_resource_group.quantum.name} --name ${azurerm_kubernetes_cluster.quantum.name}"
}

output "cluster_identity_principal_id" {
  description = "AKS cluster identity principal ID"
  value       = azurerm_kubernetes_cluster.quantum.identity[0].principal_id
}

output "vnet_id" {
  description = "Virtual Network ID"
  value       = azurerm_virtual_network.quantum.id
}

output "subnet_id" {
  description = "AKS subnet ID"
  value       = azurerm_subnet.aks.id
}

output "netapp_volume_mount_target" {
  description = "NetApp Files volume mount target"
  value       = var.enable_netapp_files ? azurerm_netapp_volume.quantum[0].mount_ip_addresses[0] : null
}

output "log_analytics_workspace_id" {
  description = "Log Analytics Workspace ID"
  value       = var.enable_container_insights ? azurerm_log_analytics_workspace.quantum[0].id : null
}
