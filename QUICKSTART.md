# QuantumHPC Quick Start Guide

Get up and running with QuantumHPC in **5 minutes**.

---

## Step 1: Install QuantumHPC (30 seconds)

```bash
curl -sSL https://raw.githubusercontent.com/quantumhpc/quantum/main/install.sh | bash
```

When prompted, say **yes** to create Slurm-compatible symlinks.

**Verify installation:**
```bash
quantum --version
# Output: quantum version 0.1.0-beta

which sbatch
# Output: /usr/local/bin/sbatch
```

---

## Step 2: Deploy a Cluster (15 minutes)

### Prerequisites

- AWS account with CLI configured
- Terraform installed

### Deploy

```bash
# Clone repo
git clone https://github.com/quantumhpc/quantum.git
cd quantum/infrastructure/aws

# Create config
cat > terraform.tfvars <<EOF
region = "us-east-1"
environment = "dev"
cluster_name = "quantum"
cpu_min_nodes = 1
cpu_max_nodes = 5
gpu_min_nodes = 0
gpu_max_nodes = 10
EOF

# Deploy (takes 15-20 minutes)
terraform init
terraform apply -auto-approve
```

### Configure kubectl

```bash
aws eks update-kubeconfig --name quantum-dev --region us-east-1
kubectl get nodes
```

---

## Step 3: Submit Your First Job (1 minute)

### Create a Test Job

```bash
cat > hello.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=hello-quantum
#SBATCH --nodes=1
#SBATCH --time=00:05:00
#SBATCH --output=hello-%j.out

echo "Hello from QuantumHPC!"
echo "Running on: $(hostname)"
echo "Date: $(date)"
sleep 10
echo "Job complete!"
EOF
```

### Submit with Slurm Command

```bash
sbatch hello.sh
# Output: Submitted batch job hello-quantum-1234567890
```

### Check Queue

```bash
squeue
# Output:
# JOBID                      PARTITION  NAME           USER   ST  TIME   NODES
# hello-quantum-1234567890   default    hello-quantum  alice  R   0:05   1
```

### View Logs

```bash
quantum logs hello-quantum-1234567890
# Output:
# Hello from QuantumHPC!
# Running on: ip-10-0-1-123.ec2.internal
# Date: Mon Oct  7 12:00:00 UTC 2025
# Job complete!
```

---

## Step 4: Run a Real Workload (2 minutes)

### PyTorch Distributed Training

```bash
cat > pytorch_train.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=pytorch-mnist
#SBATCH --nodes=2
#SBATCH --gres=gpu:4
#SBATCH --cpus-per-task=16
#SBATCH --mem=128G
#SBATCH --time=01:00:00
#SBATCH --partition=default-queue

# Your existing PyTorch training script
torchrun \
    --nnodes=2 \
    --nproc_per_node=4 \
    train.py \
    --model resnet50 \
    --dataset imagenet \
    --batch-size 64 \
    --epochs 10
EOF

sbatch pytorch_train.sh
```

### MPI Simulation

```bash
cat > mpi_sim.sh <<'EOF'
#!/bin/bash
#SBATCH --job-name=mpi-cfd
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=32
#SBATCH --time=02:00:00

mpirun -np 128 ./simulation config.xml
EOF

sbatch mpi_sim.sh
```

---

## Common Commands

### Slurm-Compatible Commands

```bash
# Submit job
sbatch job.sh

# List jobs
squeue
squeue --user alice
squeue --partition gpu

# Cancel job
scancel <job-id>
scancel --user alice

# Job accounting (basic)
sacct -j <job-id>
```

### QuantumHPC Commands

```bash
# Submit job
quantum submit job.sh

# List jobs (with more detail)
quantum queue
quantum queue --all        # Include completed
quantum queue --user alice

# Stream logs (live)
quantum logs <job-id>
quantum logs <job-id> --follow

# Cancel job
quantum cancel <job-id>

# Show version
quantum --version

# Get help
quantum --help
quantum submit --help
```

---

## Next Steps

### Learn More

- **[Deployment Guide](docs/deployment.md)** - Deploy on Azure/GCP
- **[Migration from Slurm](docs/migrate-from-slurm.md)** - Comprehensive guide
- **[Migration from LSF](docs/migrate-from-lsf.md)** - LSF → QuantumHPC
- **[Migration from PBS](docs/migrate-from-pbs.md)** - PBS → QuantumHPC
- **[Migration from Grid Engine](docs/migrate-from-gridengine.md)** - SGE → QuantumHPC

### Example Workloads

See `test/fixtures/` for example scripts:
- `pytorch_train.sh` - PyTorch distributed training
- `tensorflow_train.sh` - TensorFlow BERT training
- `ray_cluster.sh` - Ray RL training
- `mpi_simulation.sh` - MPI CFD simulation
- `spark_job.sh` - Spark ETL
- `dask_analytics.sh` - Dask analytics
- `vllm_inference.sh` - vLLM LLM serving

### Customize Your Cluster

Edit `infrastructure/aws/terraform.tfvars`:

```hcl
# Scale up GPU nodes
gpu_min_nodes = 2
gpu_max_nodes = 20

# Use different instance types
gpu_instance_types = ["p4d.24xlarge"]  # 8x A100

# Enable spot instances (dev only)
enable_spot = true

# Larger storage
fsx_storage_capacity = 2400  # 2.4 TB
```

Apply changes:
```bash
terraform apply
```

---

## Troubleshooting

### Job Not Starting

```bash
# Check resources
kubectl top nodes

# Check queue
kubectl get clusterqueues

# Check workload
kubectl describe workload <job-name>
```

### Pod Errors

```bash
# Get pods
kubectl get pods -A

# Describe pod
kubectl describe pod <pod-name>

# Check events
kubectl get events --sort-by='.lastTimestamp' -A
```

### Can't Connect to Cluster

```bash
# Verify kubectl config
kubectl config current-context

# Reconfigure
aws eks update-kubeconfig --name quantum-dev --region us-east-1

# Test connection
kubectl get nodes
```

---

## Clean Up

### Delete Jobs

```bash
# Cancel all running jobs
for job in $(quantum queue -o json | jq -r '.[] | .id'); do
  quantum cancel $job
done
```

### Destroy Cluster

```bash
cd infrastructure/aws
terraform destroy -auto-approve
```

**Note:** This will delete all data. Back up important results first!

---

## Get Help

- **Documentation:** https://github.com/quantumhpc/quantum
- **Bug Reports:** https://github.com/quantumhpc/quantum/issues
- **Discussions:** https://github.com/quantumhpc/quantum/discussions

---

## What's Next?

1. ✅ You've installed QuantumHPC
2. ✅ You've deployed a cluster
3. ✅ You've submitted your first job

**Now:**
- Submit your real workloads
- Explore the documentation
- Join the community
- Give us feedback!

---

*⚛️ Happy computing with QuantumHPC!*
