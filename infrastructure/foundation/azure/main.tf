# QuantumHPC - Azure Foundation Layer
# Layer 1: VNets, IAM, Storage (Run once, rarely changes)

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 3.0"
    }
    azuread = {
      source  = "hashicorp/azuread"
      version = "~> 2.0"
    }
  }

  backend "azurerm" {
    # Configure via backend.tf or -backend-config
    # resource_group_name  = "quantum-terraform-state"
    # storage_account_name = "quantumtfstate"
    # container_name       = "tfstate"
    # key                  = "foundation/azure/terraform.tfstate"
  }
}

provider "azurerm" {
  features {
    resource_group {
      prevent_deletion_if_contains_resources = true
    }

    key_vault {
      purge_soft_delete_on_destroy = false
    }
  }

  subscription_id = var.subscription_id
}

provider "azuread" {}

data "azurerm_client_config" "current" {}

locals {
  name     = "quantum-${var.environment}"
  location = var.location

  tags = {
    Project     = "QuantumHPC"
    Layer       = "Foundation"
    Environment = var.environment
    ManagedBy   = "Terraform"
  }
}

################################################################################
# Resource Group
################################################################################

resource "azurerm_resource_group" "foundation" {
  name     = "${local.name}-foundation"
  location = local.location

  tags = local.tags
}

################################################################################
# Virtual Network for Worker Clusters
################################################################################

resource "azurerm_virtual_network" "vnet" {
  name                = "${local.name}-vnet"
  location            = azurerm_resource_group.foundation.location
  resource_group_name = azurerm_resource_group.foundation.name
  address_space       = [var.vnet_cidr]

  tags = local.tags
}

# Subnet for AKS nodes
resource "azurerm_subnet" "aks_nodes" {
  name                 = "${local.name}-aks-nodes"
  resource_group_name  = azurerm_resource_group.foundation.name
  virtual_network_name = azurerm_virtual_network.vnet.name
  address_prefixes     = [var.subnet_cidr]

  # Required for AKS
  service_endpoints = [
    "Microsoft.Storage",
    "Microsoft.KeyVault",
    "Microsoft.ContainerRegistry",
  ]
}

# Network Security Group
resource "azurerm_network_security_group" "aks" {
  name                = "${local.name}-aks-nsg"
  location            = azurerm_resource_group.foundation.location
  resource_group_name = azurerm_resource_group.foundation.name

  tags = local.tags
}

resource "azurerm_subnet_network_security_group_association" "aks" {
  subnet_id                 = azurerm_subnet.aks_nodes.id
  network_security_group_id = azurerm_network_security_group.aks.id
}

################################################################################
# Managed Identity for Cluster API
################################################################################

resource "azurerm_user_assigned_identity" "capi_controller" {
  name                = "${local.name}-capi-controller"
  location            = azurerm_resource_group.foundation.location
  resource_group_name = azurerm_resource_group.foundation.name

  tags = local.tags
}

# Grant permissions to Cluster API controller
resource "azurerm_role_assignment" "capi_contributor" {
  scope                = data.azurerm_subscription.current.id
  role_definition_name = "Contributor"
  principal_id         = azurerm_user_assigned_identity.capi_controller.principal_id
}

data "azurerm_subscription" "current" {
  subscription_id = var.subscription_id
}

# Managed Identity for AKS nodes
resource "azurerm_user_assigned_identity" "aks_nodes" {
  name                = "${local.name}-aks-nodes"
  location            = azurerm_resource_group.foundation.location
  resource_group_name = azurerm_resource_group.foundation.name

  tags = local.tags
}

resource "azurerm_role_assignment" "aks_nodes_network" {
  scope                = azurerm_virtual_network.vnet.id
  role_definition_name = "Network Contributor"
  principal_id         = azurerm_user_assigned_identity.aks_nodes.principal_id
}

################################################################################
# Storage Account for Data
################################################################################

resource "azurerm_storage_account" "data" {
  name                     = replace("${local.name}data", "-", "")
  resource_group_name      = azurerm_resource_group.foundation.name
  location                 = azurerm_resource_group.foundation.location
  account_tier             = "Standard"
  account_replication_type = "GRS"
  account_kind             = "StorageV2"

  enable_https_traffic_only = true
  min_tls_version           = "TLS1_2"

  blob_properties {
    versioning_enabled = true

    delete_retention_policy {
      days = 30
    }
  }

  tags = local.tags
}

resource "azurerm_storage_container" "datasets" {
  name                  = "datasets"
  storage_account_name  = azurerm_storage_account.data.name
  container_access_type = "private"
}

resource "azurerm_storage_container" "models" {
  name                  = "models"
  storage_account_name  = azurerm_storage_account.data.name
  container_access_type = "private"
}

################################################################################
# Key Vault for Secrets
################################################################################

resource "azurerm_key_vault" "quantum" {
  name                       = "${local.name}-kv"
  location                   = azurerm_resource_group.foundation.location
  resource_group_name        = azurerm_resource_group.foundation.name
  tenant_id                  = data.azurerm_client_config.current.tenant_id
  sku_name                   = "standard"
  soft_delete_retention_days = 7
  purge_protection_enabled   = true

  enable_rbac_authorization = true

  tags = local.tags
}

# Grant Key Vault access to AKS identity
resource "azurerm_role_assignment" "aks_keyvault" {
  scope                = azurerm_key_vault.quantum.id
  role_definition_name = "Key Vault Secrets User"
  principal_id         = azurerm_user_assigned_identity.aks_nodes.principal_id
}

################################################################################
# Container Registry
################################################################################

resource "azurerm_container_registry" "quantum" {
  name                = replace("${local.name}acr", "-", "")
  resource_group_name = azurerm_resource_group.foundation.name
  location            = azurerm_resource_group.foundation.location
  sku                 = "Premium"
  admin_enabled       = false

  georeplications {
    location = var.geo_replication_location
    tags     = local.tags
  }

  tags = local.tags
}

# Grant AKS nodes access to ACR
resource "azurerm_role_assignment" "aks_acr" {
  scope                = azurerm_container_registry.quantum.id
  role_definition_name = "AcrPull"
  principal_id         = azurerm_user_assigned_identity.aks_nodes.principal_id
}

################################################################################
# Log Analytics Workspace
################################################################################

resource "azurerm_log_analytics_workspace" "quantum" {
  name                = "${local.name}-logs"
  location            = azurerm_resource_group.foundation.location
  resource_group_name = azurerm_resource_group.foundation.name
  sku                 = "PerGB2018"
  retention_in_days   = 30

  tags = local.tags
}

################################################################################
# Outputs (Used by Cluster API)
################################################################################

output "resource_group_name" {
  description = "Resource group name"
  value       = azurerm_resource_group.foundation.name
}

output "vnet_name" {
  description = "Virtual network name"
  value       = azurerm_virtual_network.vnet.name
}

output "vnet_id" {
  description = "Virtual network ID"
  value       = azurerm_virtual_network.vnet.id
}

output "subnet_name" {
  description = "Subnet name for AKS nodes"
  value       = azurerm_subnet.aks_nodes.name
}

output "subnet_id" {
  description = "Subnet ID for AKS nodes"
  value       = azurerm_subnet.aks_nodes.id
}

output "capi_identity_client_id" {
  description = "Client ID of managed identity for Cluster API"
  value       = azurerm_user_assigned_identity.capi_controller.client_id
}

output "capi_identity_principal_id" {
  description = "Principal ID of managed identity for Cluster API"
  value       = azurerm_user_assigned_identity.capi_controller.principal_id
}

output "aks_identity_client_id" {
  description = "Client ID of managed identity for AKS nodes"
  value       = azurerm_user_assigned_identity.aks_nodes.client_id
}

output "aks_identity_principal_id" {
  description = "Principal ID of managed identity for AKS nodes"
  value       = azurerm_user_assigned_identity.aks_nodes.principal_id
}

output "storage_account_name" {
  description = "Storage account name for data"
  value       = azurerm_storage_account.data.name
}

output "storage_account_key" {
  description = "Storage account primary access key"
  value       = azurerm_storage_account.data.primary_access_key
  sensitive   = true
}

output "container_registry_url" {
  description = "Azure Container Registry URL"
  value       = azurerm_container_registry.quantum.login_server
}

output "key_vault_id" {
  description = "Key Vault ID"
  value       = azurerm_key_vault.quantum.id
}

output "log_analytics_workspace_id" {
  description = "Log Analytics Workspace ID"
  value       = azurerm_log_analytics_workspace.quantum.id
}

output "location" {
  description = "Azure region"
  value       = var.location
}

output "subscription_id" {
  description = "Azure subscription ID"
  value       = var.subscription_id
}
