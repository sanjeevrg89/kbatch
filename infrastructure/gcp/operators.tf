# QuantumHPC - GCP Kubernetes Operators
# Install all required operators for HPC workloads

# Wait for cluster to be ready
resource "time_sleep" "wait_for_cluster" {
  depends_on      = [google_container_cluster.quantum]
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

# NVIDIA GPU Operator (manages GPU drivers and device plugins)
resource "helm_release" "gpu_operator" {
  depends_on = [google_container_node_pool.gpu]

  name             = "gpu-operator"
  namespace        = "gpu-operator"
  create_namespace = true
  repository       = "https://nvidia.github.io/gpu-operator"
  chart            = "gpu-operator"
  version          = "v23.9.0"

  set {
    name  = "driver.enabled"
    value = "false" # GKE manages drivers
  }

  set {
    name  = "toolkit.enabled"
    value = "true"
  }

  set {
    name  = "devicePlugin.enabled"
    value = "true"
  }

  set {
    name  = "dcgmExporter.enabled"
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

  set {
    name  = "sparkJobNamespace"
    value = "default"
  }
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

# Storage Class for Filestore
resource "kubernetes_storage_class" "filestore" {
  count = var.enable_filestore ? 1 : 0

  metadata {
    name = "filestore"
    annotations = {
      "storageclass.kubernetes.io/is-default-class" = "false"
    }
  }

  storage_provisioner = "filestore.csi.storage.gke.io"
  reclaim_policy      = "Retain"
  allow_volume_expansion = true
  volume_binding_mode = "Immediate"

  parameters = {
    tier    = var.filestore_tier
    network = google_compute_network.quantum.name
  }
}

# Create PV for Filestore
resource "kubernetes_persistent_volume" "filestore" {
  count = var.enable_filestore ? 1 : 0

  metadata {
    name = "filestore-pv"
  }

  spec {
    capacity = {
      storage = "${var.filestore_capacity_gb}Gi"
    }

    access_modes = ["ReadWriteMany"]
    persistent_volume_reclaim_policy = "Retain"

    persistent_volume_source {
      nfs {
        server = google_filestore_instance.quantum[0].networks[0].ip_addresses[0]
        path   = "/quantum_data"
      }
    }

    mount_options = ["hard", "nfsvers=3"]
  }
}

# Create PVC for shared storage
resource "kubernetes_persistent_volume_claim" "shared_storage" {
  count = var.enable_filestore ? 1 : 0

  metadata {
    name      = "quantum-shared-storage"
    namespace = "default"
  }

  spec {
    access_modes = ["ReadWriteMany"]
    volume_name  = kubernetes_persistent_volume.filestore[0].metadata[0].name

    resources {
      requests = {
        storage = "${var.filestore_capacity_gb}Gi"
      }
    }
  }
}
