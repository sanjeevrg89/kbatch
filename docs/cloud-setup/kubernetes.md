# Kubernetes Setup

Deploy HPC jobs to a Kubernetes cluster using hpcparser and SkyPilot.

## Prerequisites

- A Kubernetes cluster (any distribution: EKS, GKE, AKS, k3s, kubeadm, etc.)
- `kubectl` installed and configured
- Cluster admin access (for SkyPilot to create pods and services)

## Credential Configuration

### Step 1: Configure kubeconfig

SkyPilot uses your standard kubeconfig at `~/.kube/config`. Ensure it points to your target cluster:

```bash
kubectl config current-context
```

If you have multiple clusters, switch to the correct context:

```bash
kubectl config use-context my-cluster-context
```

### Step 2: Verify cluster access

```bash
kubectl get nodes
kubectl cluster-info
```

### Step 3: Ensure required permissions

SkyPilot needs to create pods, services, and persistent volume claims. Verify your user has cluster-admin or equivalent permissions:

```bash
kubectl auth can-i create pods
kubectl auth can-i create services
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
Kubernetes: enabled
```

## Example Deployment

Deploy a Slurm job script to Kubernetes:

```bash
hpcparser deploy job.sh --infra kubernetes
```

Target a specific kubeconfig context:

```bash
hpcparser deploy job.sh --infra k8s/my-context
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra kubernetes -o sky.yaml
```

## Important: Absolute Path Warning

> **Warning:** HPC scripts commonly use absolute paths that exist on HPC clusters but not inside Kubernetes pods. Paths like `/scratch/user/data`, `/home/user/project`, or `/shared/datasets` will likely fail because these directories do not exist in the pod filesystem.

**Workarounds:**

1. **Persistent Volumes:** Mount shared storage as a PersistentVolumeClaim and update paths in your script.
2. **Cloud Storage:** Use `sky storage` or cloud object storage (S3, GCS) to transfer data.
3. **Relative Paths:** Rewrite scripts to use relative paths within the working directory.

Example with storage mount in SkyPilot YAML:

```yaml
file_mounts:
  /data:
    source: s3://my-bucket/datasets
```

## GPU Support

GPU availability on Kubernetes depends on your cluster configuration:

### Requirements for GPU workloads

1. **GPU nodes** -- Your cluster must have nodes with GPUs attached.
2. **NVIDIA GPU Operator** or **NVIDIA device plugin** -- Required for Kubernetes to detect and schedule GPUs.
3. **GPU resource limits** -- Pods request GPUs via `nvidia.com/gpu` resource.

### Verify GPU availability

```bash
kubectl get nodes -o json | grep -i nvidia
kubectl describe node <gpu-node> | grep -A5 "Allocatable"
```

### Common GPU setups

| Environment | GPU Setup |
|-------------|-----------|
| EKS | Install NVIDIA device plugin DaemonSet |
| GKE | Enable GPU node pools (auto-installs drivers) |
| AKS | Enable GPU node pools with NVIDIA driver extension |
| On-prem | Install NVIDIA GPU Operator via Helm |

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify kubeconfig exists: `ls ~/.kube/config`.
- Check current context is valid: `kubectl cluster-info`.

### Pods stuck in "Pending"

- Insufficient resources. Check node capacity: `kubectl describe nodes`.
- GPU pods pending: verify GPU operator is installed and GPUs are allocatable.

### "Forbidden" errors

- Your kubeconfig user lacks permissions. Bind cluster-admin role:
  ```bash
  kubectl create clusterrolebinding my-admin --clusterrole=cluster-admin --user=your-user
  ```

### File not found errors in running pods

- This is likely due to absolute paths in the HPC script. See the "Absolute Path Warning" section above.

### Image pull errors

- Ensure your cluster can pull container images. For private registries, configure imagePullSecrets.
