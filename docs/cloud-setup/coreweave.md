# CoreWeave Setup

Deploy HPC jobs to CoreWeave using hpcparser and SkyPilot.

## Prerequisites

- A [CoreWeave account](https://www.coreweave.com/) with access to CoreWeave Kubernetes Service (CKS)
- A CKS cluster provisioned in your account
- `kubectl` installed

## Credential Configuration

CoreWeave uses Kubernetes (CKS) as its primary interface but is treated as a first-class cloud provider by SkyPilot, separate from generic Kubernetes.

### Step 1: Download your CKS kubeconfig

1. Log in to the [CoreWeave Cloud dashboard](https://cloud.coreweave.com/).
2. Navigate to your CKS cluster.
3. Download the kubeconfig file.

### Step 2: Configure kubeconfig

Place the kubeconfig where kubectl can find it:

```bash
mkdir -p ~/.kube
cp /path/to/downloaded/kubeconfig ~/.kube/config
```

Or merge with an existing kubeconfig:

```bash
export KUBECONFIG=~/.kube/config:/path/to/coreweave-kubeconfig
kubectl config view --merge --flatten > ~/.kube/merged-config
mv ~/.kube/merged-config ~/.kube/config
```

### Step 3: Configure object storage (optional)

For file transfers, configure CoreWeave object storage credentials:

```bash
mkdir -p ~/.coreweave
```

Create `~/.coreweave/config` with your object storage credentials as needed by your workflow.

### Step 4: Verify cluster access

```bash
kubectl get nodes
```

## Verify Setup

```bash
sky check
```

Expected output includes:

```
CoreWeave: enabled
```

## Example Deployment

Deploy a Slurm job script to CoreWeave:

```bash
hpcparser deploy job.sh --infra coreweave
```

Generate a SkyPilot config without deploying:

```bash
hpcparser sky-config job.sh --infra coreweave -o sky.yaml
```

## GPU Support

CoreWeave is a GPU-specialized cloud provider with extensive GPU availability:

| GPU | VRAM | Notes |
|-----|------|-------|
| H100 (80GB) | 80GB | Large-scale training |
| A100 (40GB / 80GB) | 40-80GB | Training and inference |
| A40 (48GB) | 48GB | Rendering and inference |
| RTX A6000 (48GB) | 48GB | Professional workloads |
| RTX A5000 (24GB) | 24GB | General purpose |

CoreWeave typically has better GPU availability and pricing than hyperscalers for GPU-heavy workloads.

## Troubleshooting

### "No enabled clouds" after `sky check`

- Verify your kubeconfig is properly configured: `kubectl cluster-info`.
- Ensure the CKS cluster is running in the CoreWeave dashboard.

### Connection timeouts

- CKS clusters may have network policies. Ensure your local network can reach the cluster API endpoint.

### Pod scheduling failures

- Check available GPU types in your CKS cluster: `kubectl get nodes -o wide`.
- CoreWeave allocates GPU capacity per account. Contact support if you need higher limits.
