# QuantumHPC - Azure AKS Infrastructure
# Multi-cloud abstraction: Azure implementation

terraform {
  required_version = ">= 1.5.0"

  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 3.80"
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

  backend "azurerm" {
    # resource_group_name  = "quantum-terraform-state"
    # storage_account_name = "quantumtfstate"
    # container_name       = "tfstate"
    # key                  = "aks/terraform.tfstate"
    # Uncomment and configure for production
  }
}

provider "azurerm" {
  features {
    resource_group {
      prevent_deletion_if_contains_resources = false
    }
  }
}

# Local variables
locals {
  cluster_name = "${var.cluster_name}-${var.environment}"

  tags = {
    Project     = "QuantumHPC"
    Environment = var.environment
    ManagedBy   = "Terraform"
    CostCenter  = var.cost_center
  }
}

# Resource Group
resource "azurerm_resource_group" "quantum" {
  name     = "rg-${local.cluster_name}"
  location = var.location
  tags     = local.tags
}

# Virtual Network
resource "azurerm_virtual_network" "quantum" {
  name                = "vnet-${local.cluster_name}"
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  address_space       = [var.vnet_cidr]
  tags                = local.tags
}

# AKS Subnet
resource "azurerm_subnet" "aks" {
  name                 = "snet-aks-${local.cluster_name}"
  resource_group_name  = azurerm_resource_group.quantum.name
  virtual_network_name = azurerm_virtual_network.quantum.name
  address_prefixes     = [var.subnet_cidr]
}

# Log Analytics Workspace (for Container Insights)
resource "azurerm_log_analytics_workspace" "quantum" {
  count               = var.enable_container_insights ? 1 : 0
  name                = "log-${local.cluster_name}"
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  sku                 = "PerGB2018"
  retention_in_days   = 30
  tags                = local.tags
}

# AKS Cluster
resource "azurerm_kubernetes_cluster" "quantum" {
  name                = "aks-${local.cluster_name}"
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  dns_prefix          = local.cluster_name
  kubernetes_version  = var.kubernetes_version

  # System node pool (required)
  default_node_pool {
    name                = "system"
    vm_size             = "Standard_D4s_v3"
    enable_auto_scaling = true
    min_count           = 2
    max_count           = 4
    node_count          = 2
    vnet_subnet_id      = azurerm_subnet.aks.id
    type                = "VirtualMachineScaleSets"

    node_labels = {
      "quantum.io/node-type" = "system"
    }

    tags = local.tags
  }

  # Identity
  identity {
    type = "SystemAssigned"
  }

  # Network Configuration
  network_profile {
    network_plugin     = "azure"
    network_policy     = var.network_policy
    dns_service_ip     = "10.2.0.10"
    service_cidr       = "10.2.0.0/24"
    load_balancer_sku  = "standard"
  }

  # RBAC
  azure_active_directory_role_based_access_control {
    managed            = true
    azure_rbac_enabled = true
  }

  # Monitoring
  dynamic "oms_agent" {
    for_each = var.enable_container_insights ? [1] : []
    content {
      log_analytics_workspace_id = azurerm_log_analytics_workspace.quantum[0].id
    }
  }

  # Auto-upgrade
  automatic_channel_upgrade = "patch"

  tags = local.tags
}

# CPU Node Pool
resource "azurerm_kubernetes_cluster_node_pool" "cpu" {
  name                  = "cpu"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.quantum.id
  vm_size               = var.cpu_vm_size
  enable_auto_scaling   = true
  min_count             = var.cpu_min_nodes
  max_count             = var.cpu_max_nodes
  node_count            = var.cpu_node_count
  vnet_subnet_id        = azurerm_subnet.aks.id
  priority              = var.enable_spot ? "Spot" : "Regular"
  eviction_policy       = var.enable_spot ? "Delete" : null
  spot_max_price        = var.enable_spot ? -1 : null

  node_labels = {
    "quantum.io/node-type" = "cpu"
    "workload"             = "compute"
  }

  tags = local.tags
}

# GPU Node Pool
resource "azurerm_kubernetes_cluster_node_pool" "gpu" {
  name                  = "gpu"
  kubernetes_cluster_id = azurerm_kubernetes_cluster.quantum.id
  vm_size               = var.gpu_vm_size
  enable_auto_scaling   = true
  min_count             = var.gpu_min_nodes
  max_count             = var.gpu_max_nodes
  node_count            = var.gpu_node_count
  vnet_subnet_id        = azurerm_subnet.aks.id
  priority              = "Regular" # No spot for GPU in production

  node_labels = {
    "quantum.io/node-type" = "gpu"
    "workload"             = "gpu"
    "nvidia.com/gpu"       = "true"
  }

  node_taints = [
    "nvidia.com/gpu=true:NoSchedule"
  ]

  tags = local.tags
}

# Azure NetApp Files (High-performance shared storage)
resource "azurerm_netapp_account" "quantum" {
  count               = var.enable_netapp_files ? 1 : 0
  name                = "netapp-${local.cluster_name}"
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  tags                = local.tags
}

resource "azurerm_netapp_pool" "quantum" {
  count               = var.enable_netapp_files ? 1 : 0
  name                = "pool-${local.cluster_name}"
  account_name        = azurerm_netapp_account.quantum[0].name
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  service_level       = var.netapp_service_level
  size_in_tb          = var.netapp_size_tb
  tags                = local.tags
}

# Subnet for NetApp Files
resource "azurerm_subnet" "netapp" {
  count                = var.enable_netapp_files ? 1 : 0
  name                 = "snet-netapp-${local.cluster_name}"
  resource_group_name  = azurerm_resource_group.quantum.name
  virtual_network_name = azurerm_virtual_network.quantum.name
  address_prefixes     = ["10.0.2.0/24"]

  delegation {
    name = "netapp"
    service_delegation {
      name    = "Microsoft.Netapp/volumes"
      actions = ["Microsoft.Network/networkinterfaces/*", "Microsoft.Network/virtualNetworks/subnets/join/action"]
    }
  }
}

resource "azurerm_netapp_volume" "quantum" {
  count               = var.enable_netapp_files ? 1 : 0
  name                = "vol-${local.cluster_name}"
  location            = azurerm_resource_group.quantum.location
  resource_group_name = azurerm_resource_group.quantum.name
  account_name        = azurerm_netapp_account.quantum[0].name
  pool_name           = azurerm_netapp_pool.quantum[0].name
  volume_path         = "quantum-data"
  service_level       = var.netapp_service_level
  subnet_id           = azurerm_subnet.netapp[0].id
  protocols           = ["NFSv3"]
  storage_quota_in_gb = var.netapp_volume_size_gb

  export_policy_rule {
    rule_index        = 1
    allowed_clients   = ["0.0.0.0/0"]
    protocols_enabled = ["NFSv3"]
    unix_read_write   = true
    root_access_enabled = true
  }

  tags = local.tags
}

# Provider configuration for Kubernetes resources
provider "kubernetes" {
  host                   = azurerm_kubernetes_cluster.quantum.kube_config[0].host
  client_certificate     = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].client_certificate)
  client_key             = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].client_key)
  cluster_ca_certificate = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].cluster_ca_certificate)
}

provider "helm" {
  kubernetes {
    host                   = azurerm_kubernetes_cluster.quantum.kube_config[0].host
    client_certificate     = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].client_certificate)
    client_key             = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].client_key)
    cluster_ca_certificate = base64decode(azurerm_kubernetes_cluster.quantum.kube_config[0].cluster_ca_certificate)
  }
}
