# QuantumHPC - Azure Kubernetes Operators
# Install all required operators for HPC workloads

# Wait for cluster to be ready
resource "time_sleep" "wait_for_cluster" {
  depends_on      = [azurerm_kubernetes_cluster.quantum]
  create_duration = "30s"
}

# Kueue (Job Scheduling)
resource "helm_release" "kueue" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "kueue"
  namespace        = "kueue-system"
  create_namespace = true
  repository       = "https://kubernetes-sigs.github.io/kueue"
  chart            = "kueue"
  version          = "0.9.1"

  set {
    name  = "manager.replicas"
    value = "2"
  }

  set {
    name  = "enablePrometheus"
    value = "true"
  }
}

# Kubeflow Training Operator (PyTorch, TensorFlow, XGBoost, etc.)
resource "helm_release" "training_operator" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "training-operator"
  namespace        = "kubeflow"
  create_namespace = true
  repository       = "https://kubeflow.github.io/manifests/charts"
  chart            = "training-operator"
  version          = "1.8.0"

  set {
    name  = "gangScheduler.name"
    value = "kueue"
  }
}

# NVIDIA Device Plugin
resource "helm_release" "nvidia_device_plugin" {
  depends_on = [azurerm_kubernetes_cluster_node_pool.gpu]

  name             = "nvidia-device-plugin"
  namespace        = "kube-system"
  repository       = "https://nvidia.github.io/k8s-device-plugin"
  chart            = "nvidia-device-plugin"
  version          = "0.14.3"

  set {
    name  = "gfd.enabled"
    value = "true"
  }
}

# KubeRay Operator (Ray distributed computing)
resource "helm_release" "kuberay_operator" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "kuberay-operator"
  namespace        = "kuberay-system"
  create_namespace = true
  repository       = "https://ray-project.github.io/kuberay-helm"
  chart            = "kuberay-operator"
  version          = "1.1.0"
}

# Spark Operator
resource "helm_release" "spark_operator" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "spark-operator"
  namespace        = "spark-operator"
  create_namespace = true
  repository       = "https://googlecloudplatform.github.io/spark-on-k8s-operator"
  chart            = "spark-operator"
  version          = "1.2.0"

  set {
    name  = "webhook.enable"
    value = "true"
  }
}

# Dask Operator
resource "kubectl_manifest" "dask_operator" {
  depends_on = [time_sleep.wait_for_cluster]

  yaml_body = <<-YAML
    apiVersion: v1
    kind: Namespace
    metadata:
      name: dask-operator
  YAML
}

# MPI Operator
resource "helm_release" "mpi_operator" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "mpi-operator"
  namespace        = "mpi-operator"
  create_namespace = true
  repository       = "https://kubeflow.github.io/manifests/charts"
  chart            = "mpi-operator"
  version          = "0.4.0"
}

# Prometheus (Monitoring)
resource "helm_release" "prometheus" {
  depends_on = [time_sleep.wait_for_cluster]

  name             = "prometheus"
  namespace        = "monitoring"
  create_namespace = true
  repository       = "https://prometheus-community.github.io/helm-charts"
  chart            = "kube-prometheus-stack"
  version          = "54.0.0"

  values = [<<-YAML
    prometheus:
      prometheusSpec:
        retention: 7d
        storageSpec:
          volumeClaimTemplate:
            spec:
              accessModes: ["ReadWriteOnce"]
              resources:
                requests:
                  storage: 50Gi
    grafana:
      enabled: true
      adminPassword: "admin"
      persistence:
        enabled: true
        size: 10Gi
  YAML
  ]
}

# Metrics Server (already installed in AKS by default)
# But ensure it's configured properly
resource "kubectl_manifest" "metrics_server_config" {
  depends_on = [time_sleep.wait_for_cluster]

  yaml_body = <<-YAML
    apiVersion: v1
    kind: ConfigMap
    metadata:
      name: metrics-server-config
      namespace: kube-system
    data:
      config: |
        # Metrics server is pre-installed in AKS
        # This is a placeholder for custom configuration
  YAML
}

# Create default Kueue resources
resource "kubectl_manifest" "kueue_resourceflavor_cpu" {
  depends_on = [helm_release.kueue]

  yaml_body = <<-YAML
    apiVersion: kueue.x-k8s.io/v1beta1
    kind: ResourceFlavor
    metadata:
      name: default-cpu
    spec:
      nodeLabels:
        quantum.io/node-type: cpu
  YAML
}

resource "kubectl_manifest" "kueue_resourceflavor_gpu" {
  depends_on = [helm_release.kueue]

  yaml_body = <<-YAML
    apiVersion: kueue.x-k8s.io/v1beta1
    kind: ResourceFlavor
    metadata:
      name: default-gpu
    spec:
      nodeLabels:
        quantum.io/node-type: gpu
  YAML
}

resource "kubectl_manifest" "kueue_clusterqueue" {
  depends_on = [
    kubectl_manifest.kueue_resourceflavor_cpu,
    kubectl_manifest.kueue_resourceflavor_gpu
  ]

  yaml_body = <<-YAML
    apiVersion: kueue.x-k8s.io/v1beta1
    kind: ClusterQueue
    metadata:
      name: cluster-queue
    spec:
      namespaceSelector: {}
      resourceGroups:
      - coveredResources: ["cpu", "memory"]
        flavors:
        - name: default-cpu
          resources:
          - name: "cpu"
            nominalQuota: 1000
          - name: "memory"
            nominalQuota: 4000Gi
      - coveredResources: ["nvidia.com/gpu"]
        flavors:
        - name: default-gpu
          resources:
          - name: "nvidia.com/gpu"
            nominalQuota: 100
  YAML
}

resource "kubectl_manifest" "kueue_localqueue" {
  depends_on = [kubectl_manifest.kueue_clusterqueue]

  yaml_body = <<-YAML
    apiVersion: kueue.x-k8s.io/v1beta1
    kind: LocalQueue
    metadata:
      name: default-queue
      namespace: default
    spec:
      clusterQueue: cluster-queue
  YAML
}

# Storage Class for NetApp Files
resource "kubernetes_storage_class" "netapp_files" {
  count = var.enable_netapp_files ? 1 : 0

  metadata {
    name = "netapp-files"
    annotations = {
      "storageclass.kubernetes.io/is-default-class" = "false"
    }
  }

  storage_provisioner = "file.csi.azure.com"
  reclaim_policy      = "Retain"
  allow_volume_expansion = true

  parameters = {
    protocol      = "nfs"
    skuName       = var.netapp_service_level
  }
}

# Create PVC for shared storage
resource "kubernetes_persistent_volume_claim" "shared_storage" {
  count = var.enable_netapp_files ? 1 : 0

  metadata {
    name      = "quantum-shared-storage"
    namespace = "default"
  }

  spec {
    access_modes = ["ReadWriteMany"]
    storage_class_name = kubernetes_storage_class.netapp_files[0].metadata[0].name

    resources {
      requests = {
        storage = "1024Gi"
      }
    }
  }
}
