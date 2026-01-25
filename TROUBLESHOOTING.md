# QuantumHPC Troubleshooting Guide

This guide helps you diagnose and fix common issues with QuantumHPC.

**Last Updated:** October 8, 2025

---

## Table of Contents

- [Installation Issues](#installation-issues)
- [Cluster Connection](#cluster-connection)
- [Job Submission](#job-submission)
- [Job Execution](#job-execution)
- [Performance Issues](#performance-issues)
- [Networking Problems](#networking-problems)
- [Storage Issues](#storage-issues)
- [Debugging Tools](#debugging-tools)

---

## Installation Issues

### `quantum` command not found

**Problem:** After installation, `quantum` command doesn't work.

**Solution:**

1. Check if binary exists:
   ```bash
   ls -l /usr/local/bin/quantum
   ```

2. Check PATH:
   ```bash
   echo $PATH | grep /usr/local/bin
   ```

3. If not in PATH, add to `.bashrc` or `.zshrc`:
   ```bash
   export PATH="/usr/local/bin:$PATH"
   source ~/.bashrc  # or ~/.zshrc
   ```

4. Verify installation:
   ```bash
   which quantum
   quantum --version
   ```

### Permission denied when running `quantum`

**Problem:** `bash: /usr/local/bin/quantum: Permission denied`

**Solution:**

```bash
# Make executable
chmod +x /usr/local/bin/quantum

# Verify
ls -l /usr/local/bin/quantum
# Should show: -rwxr-xr-x
```

### Slurm symlinks not working

**Problem:** `sbatch` command not found after installation.

**Solution:**

1. Check if symlinks exist:
   ```bash
   ls -l /usr/local/bin/sbatch
   ls -l /usr/local/bin/squeue
   ls -l /usr/local/bin/scancel
   ```

2. Create manually if missing:
   ```bash
   sudo ln -sf /usr/local/bin/quantum /usr/local/bin/sbatch
   sudo ln -sf /usr/local/bin/quantum /usr/local/bin/squeue
   sudo ln -sf /usr/local/bin/quantum /usr/local/bin/scancel
   sudo ln -sf /usr/local/bin/quantum /usr/local/bin/sinfo
   sudo ln -sf /usr/local/bin/quantum /usr/local/bin/sacct
   ```

3. Verify:
   ```bash
   which sbatch
   sbatch --version
   ```

---

## Cluster Connection

### "job tracker not initialized" error

**Problem:**
```
Error: job tracker not initialized
```

**Cause:** Cannot connect to Kubernetes cluster.

**Solution:**

1. **Check kubectl is configured:**
   ```bash
   kubectl cluster-info
   kubectl get nodes
   ```

2. **Reconfigure kubectl (AWS example):**
   ```bash
   aws eks update-kubeconfig --name quantum-dev --region us-east-1
   ```

3. **Check kubeconfig:**
   ```bash
   echo $KUBECONFIG
   cat ~/.kube/config
   ```

4. **Test connection:**
   ```bash
   kubectl get pods -A
   ```

### "kubernetes client not initialized"

**Problem:** CLI can't create Kubernetes client.

**Solution:**

1. **Verify kubeconfig exists:**
   ```bash
   ls -l ~/.kube/config
   ```

2. **Check permissions:**
   ```bash
   chmod 600 ~/.kube/config
   ```

3. **Test with kubectl:**
   ```bash
   kubectl version
   kubectl get nodes
   ```

4. **Check for multiple contexts:**
   ```bash
   kubectl config get-contexts
   kubectl config use-context quantum-dev
   ```

### Connection timeout to cluster

**Problem:** Commands hang or timeout.

**Cause:** Network issues or cluster down.

**Solution:**

1. **Check cluster status (AWS):**
   ```bash
   aws eks describe-cluster --name quantum-dev --region us-east-1
   ```

2. **Check VPN/network:**
   - Ensure you're on corporate VPN if required
   - Check firewall rules
   - Test network connectivity

3. **Check API server:**
   ```bash
   kubectl cluster-info dump | grep -A 5 "API Server"
   ```

4. **Increase timeout:**
   ```bash
   kubectl config set-context --current --timeout=30s
   ```

---

## Job Submission

### "script file not found"

**Problem:**
```
Error: script file not found: myjob.sh
```

**Solution:**

1. **Check file exists:**
   ```bash
   ls -l myjob.sh
   pwd  # Check you're in the right directory
   ```

2. **Use absolute path:**
   ```bash
   quantum submit /full/path/to/myjob.sh
   ```

3. **Check file permissions:**
   ```bash
   chmod +r myjob.sh
   ```

### "failed to parse script"

**Problem:**
```
Error: failed to parse script
Tip: Ensure your script has valid #SBATCH, #BSUB, #PBS, or #$ directives
```

**Cause:** Invalid or missing directives.

**Solution:**

1. **Check script has shebang:**
   ```bash
   #!/bin/bash
   #SBATCH --job-name=test
   ```

2. **Validate directives:**
   ```bash
   # Slurm uses #SBATCH
   #SBATCH --nodes=1

   # LSF uses #BSUB
   #BSUB -n 4

   # PBS uses #PBS
   #PBS -l nodes=1

   # Grid Engine uses #$
   #$ -N jobname
   ```

3. **Check for typos:**
   ```bash
   # Wrong: #SBTACH (typo)
   # Right: #SBATCH
   ```

4. **Test with minimal script:**
   ```bash
   #!/bin/bash
   #SBATCH --job-name=test
   #SBATCH --nodes=1

   echo "Hello World"
   ```

### "no Training Operator found"

**Problem:**
```
❌ Job submission failed: no Training Operator found
```

**Cause:** Kubernetes operators not installed.

**Solution:**

1. **Check if operators are installed:**
   ```bash
   kubectl get pods -n kubeflow
   kubectl get crd | grep kubeflow
   ```

2. **Install Training Operator:**
   ```bash
   kubectl apply -k \
     "github.com/kubeflow/training-operator/manifests/overlays/standalone?ref=v1.8.0"
   ```

3. **Install Kueue:**
   ```bash
   kubectl apply --server-side -f \
     https://github.com/kubernetes-sigs/kueue/releases/download/v0.9.1/manifests.yaml
   ```

4. **Verify installation:**
   ```bash
   kubectl get pods -n kubeflow
   kubectl get pods -n kueue-system
   ```

5. **Check CRDs:**
   ```bash
   kubectl get crd | grep -E "pytorchjobs|workloads"
   ```

---

## Job Execution

### Job stuck in PENDING state

**Problem:** Job submitted but never starts.

**Diagnosis:**

```bash
# Check job status
quantum queue

# Check workload
kubectl get workloads -A

# Describe workload
kubectl describe workload <job-name>
```

**Common Causes:**

#### 1. Insufficient Resources

**Check:**
```bash
kubectl top nodes
kubectl get clusterqueues
kubectl describe clusterqueue cluster-gpu-queue
```

**Solution:**
- Wait for autoscaling
- Or reduce resource requests in job script

#### 2. No GPU Nodes Available

**Check:**
```bash
kubectl get nodes -L node.kubernetes.io/instance-type
kubectl get nodepools  # Karpenter
```

**Solution:**
```bash
# Check Karpenter is working
kubectl logs -n kube-system -l app.kubernetes.io/name=karpenter

# Check NodePool limits
kubectl get nodepool gpu-p4d -o yaml | grep -A 5 limits
```

#### 3. Admission Control Blocking

**Check:**
```bash
kubectl describe workload <job-name> | grep -A 10 "Conditions"
```

**Solution:**
- Check LocalQueue exists: `kubectl get localqueue`
- Check ClusterQueue has capacity
- Check resource quotas

### Pods failing to start

**Problem:** Pods created but fail with errors.

**Diagnosis:**

```bash
# List pods
kubectl get pods -A

# Describe failing pod
kubectl describe pod <pod-name> -n <namespace>

# Check events
kubectl get events --sort-by='.lastTimestamp' -n <namespace>
```

**Common Errors:**

#### ImagePullBackOff

**Cause:** Can't pull container image.

**Solution:**

1. **Check image exists:**
   ```bash
   docker pull pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime
   ```

2. **Check image registry authentication (ECR example):**
   ```bash
   aws ecr get-login-password --region us-east-1 | \
     docker login --username AWS --password-stdin \
     123456789.dkr.ecr.us-east-1.amazonaws.com
   ```

3. **Use public image for testing:**
   ```bash
   # Change to public image temporarily
   pytorch/pytorch:2.5.0-cuda12.4-cudnn9-runtime
   ```

#### CrashLoopBackOff

**Cause:** Container starts but immediately crashes.

**Solution:**

1. **Check logs:**
   ```bash
   kubectl logs <pod-name> -n <namespace>
   kubectl logs <pod-name> -n <namespace> --previous
   ```

2. **Common causes:**
   - Script has errors
   - Missing dependencies
   - GPU driver mismatch
   - Insufficient memory

3. **Debug interactively:**
   ```bash
   # Change entrypoint to sleep
   kubectl run debug --image=pytorch/pytorch:latest \
     --restart=Never -it -- /bin/bash
   ```

#### Pending (Unschedulable)

**Cause:** Can't find suitable node.

**Check:**
```bash
kubectl describe pod <pod-name> | grep -A 5 "Events:"
```

**Common reasons:**
- No nodes with required GPUs
- No nodes with enough memory
- Node selectors don't match
- Taints preventing scheduling

**Solution:**

1. **Check node labels:**
   ```bash
   kubectl get nodes --show-labels
   ```

2. **Check taints:**
   ```bash
   kubectl describe nodes | grep -A 5 Taints
   ```

3. **Wait for Karpenter to provision nodes:**
   ```bash
   kubectl get nodeclaims
   kubectl logs -n kube-system -l app.kubernetes.io/name=karpenter -f
   ```

### Job completes but logs show errors

**Problem:** Job marked as complete, but training failed.

**Solution:**

1. **Check all pod logs:**
   ```bash
   # Master pod
   quantum logs <job-id>

   # Worker pods
   kubectl logs -l training.kubeflow.org/job-name=<job-name>
   ```

2. **Check exit codes:**
   ```bash
   kubectl get pods -l training.kubeflow.org/job-name=<job-name> \
     -o jsonpath='{range .items[*]}{.metadata.name}: {.status.containerStatuses[0].state.terminated.exitCode}{"\n"}{end}'
   ```

3. **Check for OOM kills:**
   ```bash
   kubectl describe pod <pod-name> | grep -i "OOMKilled"
   ```

4. **Increase resources if needed:**
   ```bash
   #SBATCH --mem=256G  # Increase memory
   ```

---

## Performance Issues

### Slow job startup (> 5 minutes)

**Problem:** Long time between submission and execution.

**Diagnosis:**

```bash
# Check autoscaling status
kubectl get nodeclaims
kubectl describe nodeclaim <claim-name>

# Check Karpenter logs
kubectl logs -n kube-system -l app.kubernetes.io/name=karpenter -f
```

**Solutions:**

1. **Use node pools with min nodes > 0:**
   ```yaml
   # NodePool with warm pool
   spec:
     disruption:
       consolidationPolicy: WhenUnderutilized
       consolidateAfter: 30s
   ```

2. **Pre-pull images:**
   ```bash
   # DaemonSet to pre-pull common images
   kubectl apply -f image-prepuller.yaml
   ```

3. **Check cloud quotas:**
   ```bash
   # AWS
   aws service-quotas get-service-quota \
     --service-code ec2 \
     --quota-code L-417A185B  # p4d instances
   ```

### Poor training performance

**Problem:** Training slower than expected.

**Diagnosis:**

1. **Check GPU utilization:**
   ```bash
   # SSH to node and run
   nvidia-smi dmon -s u
   ```

2. **Check network bandwidth:**
   ```bash
   # In PyTorch training, look for NCCL logs
   export NCCL_DEBUG=INFO
   ```

3. **Check storage I/O:**
   ```bash
   # Monitor FSx metrics (AWS)
   aws cloudwatch get-metric-statistics \
     --namespace AWS/FSx \
     --metric-name DataReadBytes \
     --dimensions Name=FileSystemId,Value=fs-xxx \
     --start-time 2025-10-08T00:00:00Z \
     --end-time 2025-10-08T23:59:59Z \
     --period 300 \
     --statistics Average
   ```

**Common Fixes:**

1. **Optimize batch size:**
   - Increase until GPU memory is ~90% full
   - Use gradient accumulation if needed

2. **Enable mixed precision:**
   ```python
   # PyTorch
   from torch.cuda.amp import autocast, GradScaler
   scaler = GradScaler()
   ```

3. **Optimize data loading:**
   - Increase num_workers in DataLoader
   - Use pin_memory=True
   - Prefetch to GPU

4. **Check NCCL configuration:**
   ```bash
   export NCCL_ALGO=Ring
   export NCCL_IB_HCA=efa0,efa1,efa2,efa3
   ```

### Nodes not autoscaling down

**Problem:** Nodes stay up even when idle.

**Check:**
```bash
kubectl get nodeclaims
kubectl describe nodeclaim <claim-name> | grep -A 5 "consolidation"
```

**Solution:**

1. **Check Karpenter disruption settings:**
   ```yaml
   spec:
     disruption:
       consolidationPolicy: WhenUnderutilized
       consolidateAfter: 30s  # Reduce if too slow
   ```

2. **Check for pods preventing eviction:**
   ```bash
   kubectl get pods --all-namespaces \
     -o jsonpath='{range .items[?(@.spec.nodeName=="<node-name>")]}{.metadata.name}{"\n"}{end}'
   ```

3. **Force consolidation:**
   ```bash
   kubectl annotate nodeclaim <claim-name> \
     karpenter.sh/do-not-consolidate=false --overwrite
   ```

---

## Networking Problems

### Multi-node training hangs

**Problem:** Distributed training hangs during initialization.

**Diagnosis:**

```bash
# Check NCCL logs
export NCCL_DEBUG=INFO
export NCCL_DEBUG_SUBSYS=INIT,GRAPH,ENV

# Run training again and check logs
quantum logs <job-id> --follow
```

**Common Causes:**

#### 1. Wrong Network Interface

**Check:**
```bash
# In training script, verify interface
ip addr show | grep -E "(eth0|ens)"
```

**Fix:**
```bash
export NCCL_SOCKET_IFNAME=eth0  # Or your actual interface
export NCCL_IB_HCA=efa0,efa1,efa2,efa3
```

#### 2. Security Group Rules

**Check (AWS):**
```bash
aws ec2 describe-security-groups --group-ids <sg-id>
```

**Fix:** Ensure all ports are open between nodes in same security group.

#### 3. Wrong MASTER_ADDR

**Check:**
```bash
echo $MASTER_ADDR
echo $MASTER_PORT
```

**Fix:** These are automatically set by PyTorchJob operator. If missing, operator may not be working.

### High network latency

**Problem:** Slow communication between nodes.

**Diagnosis:**

```bash
# Test bandwidth between nodes
# On node 1:
iperf3 -s

# On node 2:
iperf3 -c <node1-ip> -P 4
```

**Solutions:**

1. **Enable EFA (AWS):**
   - Use p4d/p5 instances (have EFA)
   - Check EFA device: `fi_info -p efa`

2. **Use instance types with high bandwidth:**
   - AWS: p4d.24xlarge (400 Gbps)
   - Azure: ND96asr_v4 (200 Gbps InfiniBand)

3. **Optimize placement:**
   - Use placement groups (AWS)
   - Use compact placement (GCP)

---

## Storage Issues

### "No such file or directory" errors

**Problem:** Can't access shared storage.

**Check:**

```bash
# Verify PVC is bound
kubectl get pvc

# Check mount in pod
kubectl exec <pod-name> -- df -h
kubectl exec <pod-name> -- ls -la /scratch
```

**Solution:**

1. **Check FSx filesystem (AWS):**
   ```bash
   aws fsx describe-file-systems --file-system-ids fs-xxx
   ```

2. **Check PV/PVC:**
   ```bash
   kubectl get pv
   kubectl get pvc
   kubectl describe pvc fsx-lustre-claim
   ```

3. **Manually mount to test:**
   ```bash
   kubectl exec -it <pod-name> -- /bin/bash
   mount | grep fsx
   ```

### Slow data loading

**Problem:** Training bottlenecked on data I/O.

**Solutions:**

1. **Use faster storage tier:**
   - AWS: FSx Lustre SSD (not HDD)
   - Azure: Premium tier
   - Set higher throughput

2. **Optimize data format:**
   - Use binary formats (HDF5, TFRecord)
   - Pre-process and cache

3. **Load data to node-local SSD:**
   ```bash
   # Copy dataset to ephemeral storage first
   cp -r /scratch/dataset /tmp/dataset
   # Then train from /tmp
   ```

4. **Use data prefetching:**
   ```python
   # PyTorch
   dataloader = DataLoader(..., prefetch_factor=2)
   ```

### Out of disk space

**Problem:**
```
Error: no space left on device
```

**Check:**

```bash
kubectl exec <pod-name> -- df -h
```

**Solutions:**

1. **Increase node disk size:**
   ```yaml
   # Karpenter NodePool
   spec:
     template:
       spec:
         blockDeviceMappings:
         - deviceName: /dev/xvda
           ebs:
             volumeSize: 500Gi  # Increase
   ```

2. **Clean up intermediate files:**
   ```python
   # In training script
   import shutil
   shutil.rmtree('/tmp/intermediate')
   ```

3. **Use shared storage:**
   ```bash
   # Write checkpoints to FSx, not local disk
   export CHECKPOINT_DIR=/scratch/checkpoints
   ```

---

## Debugging Tools

### Verbose Mode

Get detailed logging:

```bash
quantum submit train.sh --verbose
quantum queue --verbose
```

### JSON Output for Scripting

```bash
# Get all running jobs
quantum queue --json | jq '.[] | select(.State == "RUNNING")'

# Count jobs by state
quantum queue --json | jq 'group_by(.State) | map({state: .[0].State, count: length})'
```

### Kubernetes Debugging

```bash
# Get all resources for a job
kubectl get all -l training.kubeflow.org/job-name=<job-name>

# Describe workload
kubectl describe workload <job-name>

# Get events
kubectl get events --sort-by='.lastTimestamp' -A | grep <job-name>

# Check logs from all pods
kubectl logs -l training.kubeflow.org/job-name=<job-name> --all-containers
```

### Karpenter Debugging

```bash
# Check provisioning
kubectl logs -n kube-system -l app.kubernetes.io/name=karpenter -f

# Check NodeClaims
kubectl get nodeclaims
kubectl describe nodeclaim <claim-name>

# Check NodePools
kubectl get nodepools
kubectl describe nodepool gpu-p4d
```

### Test Cluster Health

```bash
# Submit validation job
sbatch examples/multinode_validation.sh

# This tests:
# - GPU detection
# - Network connectivity
# - NCCL communication
# - Shared storage
# - Multi-node coordination
```

---

## Getting Help

If you're still stuck:

1. **Check FAQ:** [FAQ.md](FAQ.md)
2. **Search Issues:** https://github.com/quantumhpc/quantum/issues
3. **File a Bug:** Include:
   - QuantumHPC version: `quantum --version`
   - Kubernetes version: `kubectl version`
   - Error messages
   - Job script (sanitized)
   - Output of `kubectl describe workload <job-name>`

4. **Community Support:** https://github.com/quantumhpc/quantum/discussions

---

*⚛️ QuantumHPC - Quantum leap in cloud HPC*
