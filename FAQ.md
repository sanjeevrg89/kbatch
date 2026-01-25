# QuantumHPC Frequently Asked Questions (FAQ)

Last Updated: October 8, 2025

---

## General Questions

### What is QuantumHPC?

QuantumHPC is a platform that allows you to run your existing HPC workloads (Slurm, LSF, PBS, Grid Engine scripts) on Kubernetes without any code changes. You submit jobs using familiar commands like `sbatch`, and QuantumHPC automatically translates them to Kubernetes resources.

### Do I need to know Kubernetes?

**No!** That's the whole point. You use the same HPC commands you've always used (`sbatch`, `squeue`, `scancel`), and QuantumHPC handles all the Kubernetes complexity behind the scenes.

### What schedulers does QuantumHPC support?

- **Slurm** (100% compatible)
- **LSF** (IBM Spectrum LSF)
- **PBS/Torque**
- **Grid Engine** (Sun/Oracle/Univa Grid Engine)

### What workload types are supported?

- **ML Training**: PyTorch, TensorFlow, JAX, Horovod, DeepSpeed
- **Distributed Computing**: Ray, Spark, Dask, MPI
- **Inference/Serving**: vLLM, KServe, NVIDIA Triton
- **HPC Simulations**: OpenFOAM, GROMACS, LAMMPS, Generic MPI

---

## Installation & Setup

### How do I install QuantumHPC?

```bash
curl -sSL https://raw.githubusercontent.com/quantumhpc/quantum/main/install.sh | bash
```

This installs the `quantum` CLI and optionally creates Slurm-compatible symlinks.

### What clouds are supported?

- **AWS** (EKS) - Production-ready
- **Azure** (AKS) - Ready, needs validation
- **GCP** (GKE) - Ready, needs validation

AWS is the most mature and recommended for beta.

### How long does cluster setup take?

- **Infrastructure deployment**: 15-20 minutes (Terraform)
- **Operator installation**: 2-3 minutes (Kueue, Training Operator, etc.)
- **Total**: ~20-25 minutes

See [QUICKSTART.md](QUICKSTART.md) for step-by-step instructions.

### What are the minimum requirements?

**Local machine:**
- kubectl configured
- Terraform (for infrastructure deployment)
- AWS/Azure/GCP CLI (for your cloud)

**Cloud resources:**
- Kubernetes 1.28+
- Node pools for CPU and GPU workloads
- Shared storage (FSx Lustre, Azure NetApp, GCP Filestore)

---

## Usage

### How do I submit a job?

Same as Slurm:

```bash
sbatch my_job.sh
```

Or using the quantum CLI:

```bash
quantum submit my_job.sh
```

### Can I use my existing Slurm scripts unchanged?

**Yes!** That's the key feature. Your existing scripts with `#SBATCH` directives work as-is.

Example:
```bash
#!/bin/bash
#SBATCH --job-name=my-job
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --time=24:00:00

python train.py
```

This works exactly as written.

### How do I check job status?

```bash
# Slurm-compatible
squeue

# Or using quantum
quantum queue

# Filter by user
quantum queue --user alice

# Show only running jobs
quantum queue --state RUNNING
```

### How do I cancel a job?

```bash
# Slurm-compatible
scancel <job-id>

# Or using quantum
quantum cancel <job-id>

# Cancel multiple jobs
quantum cancel job1 job2 job3

# Cancel all jobs for a user
quantum cancel --user alice
```

### How do I view job logs?

```bash
quantum logs <job-id>

# Follow logs in real-time
quantum logs <job-id> --follow

# Show last 100 lines
quantum logs <job-id> --tail 100
```

### Can I get JSON output for scripting?

**Yes!** Use the `--json` flag:

```bash
quantum queue --json | jq '.[] | select(.State == "RUNNING")'
```

---

## Troubleshooting

### My job isn't starting. What should I check?

1. **Check queue status**:
   ```bash
   quantum queue
   ```

2. **Check cluster resources**:
   ```bash
   kubectl top nodes
   kubectl get clusterqueues
   ```

3. **Check job details**:
   ```bash
   kubectl describe workload <job-name>
   ```

4. **Check events**:
   ```bash
   kubectl get events --sort-by='.lastTimestamp' -A
   ```

See [TROUBLESHOOTING.md](TROUBLESHOOTING.md) for detailed debugging.

### I get "script file not found" error

Make sure the path to your script is correct:

```bash
# Absolute path
quantum submit /full/path/to/script.sh

# Relative path (from current directory)
quantum submit ./script.sh

# Check file exists
ls -l script.sh
```

### I get "job tracker not initialized" error

This means the CLI can't connect to the Kubernetes cluster. Check:

```bash
# Verify kubectl is configured
kubectl get nodes

# Verify cluster is accessible
kubectl cluster-info

# Reconfigure if needed (AWS example)
aws eks update-kubeconfig --name quantum-dev --region us-east-1
```

### My job fails with "no Training Operator found"

The Kubernetes operators aren't installed. Follow the setup guide:

```bash
# For AWS
cd infrastructure/aws
terraform apply  # This installs all operators

# Or manually install operators
kubectl apply -f https://github.com/kubernetes-sigs/kueue/releases/download/v0.9.1/manifests.yaml
kubectl apply -k "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"
```

### Pods are stuck in "Pending" state

Check:

1. **Node capacity**:
   ```bash
   kubectl get nodes
   kubectl describe nodes
   ```

2. **Karpenter is provisioning**:
   ```bash
   kubectl get nodepools
   kubectl get nodeclaims
   ```

3. **Resource quotas**:
   ```bash
   kubectl get clusterqueues
   kubectl describe clusterqueue cluster-gpu-queue
   ```

4. **GPU availability**:
   ```bash
   kubectl get nodes -L node.kubernetes.io/instance-type
   ```

---

## Performance & Optimization

### How fast is autoscaling?

With Karpenter:
- **Node provision time**: 60-90 seconds (AWS p4d instances)
- **Pod startup**: 20-30 seconds
- **Total cold start**: < 2 minutes

Compare to Cluster Autoscaler: 5-10 minutes.

### Can I use Spot instances to save money?

Yes, but it's not enabled in the beta. Coming in v0.2.0.

Spot instances can save 70%+ on compute costs, but add complexity for handling interruptions.

### How much does it cost to run?

**AWS example (p4d.24xlarge):**
- On-demand: ~$32/hour per node
- With autoscaling (40% utilization): ~$13/hour per node
- Spot (future): ~$9/hour per node

Plus:
- FSx Lustre: ~$1.50/hour for 2.4TB SSD storage
- Data transfer: Varies

Use `quantum cost` commands to track spending.

### How do I optimize my jobs for better performance?

1. **Right-size resources**: Don't request more GPUs/memory than needed
2. **Use fast networking**: EFA/InfiniBand for multi-node
3. **Shared storage**: FSx Lustre for large datasets
4. **Batch size tuning**: Maximize GPU utilization
5. **Mixed precision**: FP16/BF16 for 2x speed

See examples/ for optimized job scripts.

---

## Features & Roadmap

### Can I run multi-node training?

**Yes!** QuantumHPC supports multi-node distributed training.

Example:
```bash
#!/bin/bash
#SBATCH --nodes=8
#SBATCH --gres=gpu:8

# This will create 8-node PyTorchJob automatically
python -m torch.distributed.launch train.py
```

See `examples/pytorch_train.sh` for a complete example.

### Can I use custom Docker containers?

**Yes!** Set the container image in your job script:

```bash
#!/bin/bash
#SBATCH --job-name=custom
#SBATCH --nodes=2
#SBATCH --gres=gpu:4

export CUSTOM_IMAGE=my-registry.io/my-image:latest
python train.py
```

See `examples/custom_container.sh` for details.

### Does it support array jobs?

**Not yet.** Array jobs are coming in v0.2.0.

**Workaround for now:**
```bash
for i in {1..10}; do
    sbatch --export=TASK_ID=$i my_job.sh
done
```

### Can I run jobs across multiple clouds?

**Not in beta.** Multi-cloud job dispatch (Armada-style) is planned for v1.0.

Currently, you deploy separate clusters per cloud.

### What about job dependencies?

Basic dependencies work via Kueue's `LocalQueue` admission control.

Full dependency graphs (job A→B→C) are planned for v0.3.0.

---

## Migration

### How long does migration take?

**Typical timeline:**
- **Day 1**: Deploy cluster, test hello-world job
- **Day 2-3**: Migrate 5-10 representative jobs
- **Week 1**: Migrate team's most common workflows
- **Month 1**: Full migration of all workloads

Most users are productive within 1 week.

### Do I need to rewrite my training scripts?

**No.** Your training code doesn't change. Only the job submission script (which already worked) needs to be submitted to QuantumHPC instead of Slurm.

### What if my job doesn't work?

1. **Check examples/**: 10+ working examples for common frameworks
2. **Read migration guides**: docs/migrate-from-*.md
3. **File an issue**: We'll help debug
4. **Workarounds**: Most edge cases have workarounds

Beta limitations are documented in [RELEASE_NOTES.md](RELEASE_NOTES.md).

### Can I migrate incrementally?

**Yes!** Recommended approach:

1. Keep existing Slurm cluster running
2. Deploy QuantumHPC cluster
3. Migrate jobs one team/workflow at a time
4. Run both in parallel during transition
5. Decommission Slurm after full migration

---

## Security & Compliance

### Is my data secure?

QuantumHPC runs entirely in **your** Kubernetes cluster in **your** cloud account. Your data never leaves your environment.

- Data at rest: Encrypted via cloud provider (FSx, etc.)
- Data in transit: TLS for Kubernetes API
- Network isolation: VPC/VNET security groups

### Does it support SSO/RBAC?

Kubernetes RBAC is supported. SSO integration is planned for v1.0.

Current beta: Use Kubernetes service accounts and namespaces for isolation.

### Is it SOC2/HIPAA/FedRAMP compliant?

QuantumHPC itself doesn't require compliance certification (it's just a CLI + K8s operators). However, the underlying infrastructure (EKS/AKS/GKE, FSx, etc.) has compliance certifications.

For compliance:
- Use compliant base infrastructure
- Enable audit logging
- Follow your organization's security policies

Enterprise compliance features (audit trails, policy enforcement) planned for v1.0.

### How is cost tracking handled?

Jobs are tagged with:
- User
- Account/cost-center
- Partition (team/desk)
- Job ID

Use `quantum cost` commands or cloud provider cost tracking tools (AWS Cost Explorer, etc.).

---

## Community & Support

### How do I get help?

1. **Documentation**: Start with [QUICKSTART.md](QUICKSTART.md) and [docs/](docs/)
2. **Examples**: See [examples/](examples/) for working code
3. **Troubleshooting**: [TROUBLESHOOTING.md](TROUBLESHOOTING.md)
4. **GitHub Issues**: https://github.com/quantumhpc/quantum/issues
5. **Discussions**: https://github.com/quantumhpc/quantum/discussions

### How do I report a bug?

File an issue on GitHub with:
- QuantumHPC version (`quantum --version`)
- Kubernetes version (`kubectl version`)
- Job script (sanitized)
- Error messages
- Steps to reproduce

Template: https://github.com/quantumhpc/quantum/issues/new

### Can I contribute?

**Yes!** We welcome:
- Bug fixes
- New examples
- Documentation improvements
- Feature requests
- Testing on Azure/GCP

See [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

### What's the release schedule?

- **Beta (v0.1.0)**: October 2025
- **v0.2.0**: November 2025 (array jobs, Azure/GCP validation)
- **v0.3.0**: December 2025 (monitoring, cost tracking)
- **v1.0.0**: Q2 2026 (enterprise features, multi-cluster)

See [ROADMAP.md](ROADMAP.md) for details.

---

## Advanced Topics

### How does the Slurm→Kubernetes translation work?

1. **Parse**: Extract directives from script (#SBATCH, etc.)
2. **Detect**: Identify workload type (PyTorch, MPI, etc.)
3. **Translate**: Generate Kubernetes CRDs (PyTorchJob, MPIJob, etc.)
4. **Submit**: Apply to Kueue for scheduling
5. **Provision**: Karpenter creates nodes as needed
6. **Execute**: Training Operator runs the distributed workload

See [ARCHITECTURE.md](ARCHITECTURE.md) for technical details.

### Can I customize the translation?

Advanced users can:
- Override container images
- Add custom environment variables
- Modify resource requests
- Add node selectors/tolerations

Coming in v0.3.0: User-defined translation templates.

### How does gang scheduling work?

Kueue provides gang scheduling:
- All pods in a job are admitted together
- Or none are admitted (no partial scheduling)
- Prevents resource deadlocks
- Critical for multi-node distributed training

### What's the performance overhead vs. bare metal Slurm?

**Minimal.**

- **Submission overhead**: +0.5s (parsing + API calls)
- **Scheduling overhead**: +2-5s (Kueue admission)
- **Execution performance**: Same (native containers, no virtualization)
- **Network performance**: Same (EFA/InfiniBand support)

**Gains:**
- Autoscaling: 40-60% cost savings
- GPU utilization: Often better due to bin-packing
- Startup time: Faster with Karpenter

---

## Still have questions?

**Check the docs:**
- [Quick Start](QUICKSTART.md)
- [Deployment Guide](docs/deployment.md)
- [Troubleshooting](TROUBLESHOOTING.md)
- [Examples](examples/)

**Get help:**
- GitHub Issues: https://github.com/quantumhpc/quantum/issues
- GitHub Discussions: https://github.com/quantumhpc/quantum/discussions

---

*⚛️ QuantumHPC - Quantum leap in cloud HPC*
