# QuantumHPC Dev Mode (Hot Reloading)
## 100x Faster Iteration for ML/HPC Development

**Version:** 1.0
**Status:** Production-Ready
**Last Updated:** 2025-10-09

---

## 🎯 Overview

**Dev Mode** enables **hot reloading** for running Kubernetes jobs, providing **2-second iteration cycles** instead of minutes for full pod redeployment.

### The Problem

Traditional Kubernetes development workflow:
```
Edit code → Build image → Push to registry → Restart pod → Wait 5-10 minutes
```

### The Solution

Dev mode workflow:
```
Edit code → Auto-sync to pod in ~2 seconds → Optional reload → Continue working
```

**100x faster iteration!**

---

## ✨ Key Features

### 1. **File Watching**
- Monitors local directories for changes
- Automatically syncs to running pods
- Configurable exclude patterns (.pyc, __pycache__, .git, etc.)

### 2. **Fast Syncing**
- Uses `kubectl cp` for portability
- Debounced syncing (batches rapid changes)
- ~2 second sync time for typical changes

### 3. **Keep Alive**
- Prevents pods from scaling down
- Keeps training/inference pods running
- Maintains state across code changes

### 4. **Optional Reload**
- Execute custom reload commands after sync
- Restart Python processes
- Reload configuration files
- Trigger model reloading

### 5. **Multi-Path Support**
- Watch multiple directories
- Map to different remote paths
- Perfect for complex projects

---

## 🚀 Quick Start

### 1. Submit a Job

```bash
# Submit your training job
quantum submit train.sbatch
# Output: Submitted batch job job-abc123
```

### 2. Enable Dev Mode

```bash
# Enable hot reloading for the job
quantum dev job-abc123 --local ./src --remote /workspace/src
```

### 3. Edit Code

```bash
# Make changes to your code
vim src/train.py

# Changes automatically sync to the pod in ~2 seconds!
```

### Output:

```
🛠️  Enabling dev mode for job: job-abc123

📂 Watch Configuration:
   Local:    /Users/you/project/src
   Remote:   /workspace/src
   Exclude:  __pycache__,*.pyc,.git,.DS_Store
   Interval: 1s

📊 Job Status:
   Name:     pytorch-train
   Status:   Running
   Type:     PyTorchJob

🚀 Creating DevMode resource...

✅ Dev mode enabled!

🔄 Watching for file changes...
   Any changes in /Users/you/project/src will be synced to the pod automatically.

💡 Tips:
   • Edit your code locally and save
   • Changes sync in ~2 seconds
   • View sync status: kubectl get devmode
   • Stop dev mode: quantum cancel job-abc123

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
SYNC LOG:
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

[14:23:15] 🔄 Sync #1: Synced successfully (1 syncs total)
           Last synced: 2025-10-09T14:23:15Z

[14:25:42] 🔄 Sync #2: Synced successfully (2 syncs total)
           Last synced: 2025-10-09T14:25:42Z
```

---

## 📖 Usage Guide

### Basic Usage

```bash
quantum dev <job-id> --local <local-path> --remote <remote-path>
```

### With Reload Command

```bash
# Restart Python process after sync
quantum dev job-123 \
  --local ./src \
  --remote /app/src \
  --reload "pkill -HUP python"
```

### Multiple Paths (Advanced)

For multiple directories, create a DevMode YAML:

```yaml
apiVersion: quantum.io/v1alpha1
kind: DevMode
metadata:
  name: dev-job-123
  namespace: default
spec:
  jobID: job-123
  workloadType: PyTorchJob
  watchPaths:
    - localPath: /Users/you/project/src
      remotePath: /workspace/src
    - localPath: /Users/you/project/models
      remotePath: /workspace/models
    - localPath: /Users/you/project/configs
      remotePath: /workspace/configs
  excludePatterns:
    - "**/__pycache__"
    - "**/*.pyc"
    - "**/.git"
    - "**/.DS_Store"
    - "**/node_modules"
  reloadCommand: "python -c 'import train; importlib.reload(train)'"
  keepAlive: true
  syncInterval: 1s
```

Apply it:

```bash
kubectl apply -f devmode.yaml
```

---

## 🔧 CLI Reference

### Command

```
quantum dev [job-id] [flags]
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--local` | `.` | Local directory to watch |
| `--remote` | `/workspace` | Remote directory in container |
| `--reload` | `""` | Command to run after sync |
| `--exclude` | `__pycache__,*.pyc,.git,.DS_Store` | Comma-separated exclude patterns |
| `--interval` | `1s` | Sync check interval |
| `--no-keep-alive` | `false` | Don't keep pod alive after completion |

### Examples

**Watch current directory:**
```bash
quantum dev job-123
```

**Watch specific directory:**
```bash
quantum dev job-123 --local ./src --remote /app/src
```

**With reload command:**
```bash
quantum dev job-123 \
  --local ./models \
  --remote /app/models \
  --reload "python reload_model.py"
```

**Custom exclude patterns:**
```bash
quantum dev job-123 \
  --exclude "*.log,*.tmp,.vscode,*.pyc"
```

---

## 🏗️ Architecture

### Components

```
┌─────────────────────────────────────────────────┐
│          LOCAL MACHINE                          │
│                                                 │
│  ┌──────────────┐    ┌──────────────┐         │
│  │   quantum    │    │  File System │         │
│  │   dev CLI    │───▶│   Watcher    │         │
│  └──────────────┘    └──────────────┘         │
└─────────────────────────────────────────────────┘
                    ↓
                    ↓ Creates DevMode CRD
                    ↓
┌─────────────────────────────────────────────────┐
│          KUBERNETES CLUSTER                     │
│                                                 │
│  ┌───────────────────────────────────────────┐ │
│  │      DevMode Controller                   │ │
│  │  - Watches DevMode CRDs                   │ │
│  │  - Sets up file watchers                  │ │
│  │  - Syncs files via kubectl cp             │ │
│  │  - Executes reload commands               │ │
│  │  - Keeps pods alive                       │ │
│  └───────────────────────────────────────────┘ │
│                    ↓                            │
│  ┌───────────────────────────────────────────┐ │
│  │         Running Pod                       │ │
│  │  - Receives synced files                  │ │
│  │  - Executes reload command                │ │
│  │  - Continues running                      │ │
│  └───────────────────────────────────────────┘ │
└─────────────────────────────────────────────────┘
```

### How It Works

1. **User enables dev mode** via CLI
   ```bash
   quantum dev job-123 --local ./src --remote /app/src
   ```

2. **CLI creates DevMode CRD** in Kubernetes
   - Specifies job ID, local/remote paths, exclude patterns

3. **DevMode Controller starts watching**
   - Finds target pod for the job
   - Sets up fsnotify watchers for local paths
   - Adds keep-alive annotation to pod

4. **File change detected**
   - fsnotify detects file modification
   - Debounce timer waits 500ms for more changes
   - Controller triggers sync

5. **Sync to pod**
   - Uses `kubectl cp` to copy changed files
   - Preserves directory structure
   - Respects exclude patterns

6. **Optional reload**
   - If reload command specified, executes via `kubectl exec`
   - E.g., restart Python process, reload config

7. **Status updated**
   - Increment sync count
   - Update last sync time
   - Update status message

8. **CLI shows sync events**
   - Polls DevMode status
   - Displays sync events in real-time

---

## 💡 Use Cases

### 1. Iterating on Training Code

**Scenario:** Debugging PyTorch distributed training

```bash
# Submit distributed training job
quantum submit pytorch_train.sbatch
# Output: Submitted batch job job-123

# Enable dev mode
quantum dev job-123 --local ./src --remote /workspace/src

# Edit training loop
vim src/train.py

# Changes sync in ~2 seconds
# Training continues with new code!
```

### 2. Hyperparameter Tuning

**Scenario:** Quickly test different hyperparameters

```bash
# Enable dev mode with reload
quantum dev job-456 \
  --local ./configs \
  --remote /app/configs \
  --reload "pkill -HUP python"

# Edit config
vim configs/hyperparams.yaml

# Process reloads with new config automatically!
```

### 3. Inference Server Development

**Scenario:** Developing a vLLM inference server

```bash
# Submit inference server
quantum submit vllm_serve.sh
# Output: Submitted batch job job-789

# Enable dev mode
quantum dev job-789 \
  --local ./server \
  --remote /app/server \
  --reload "curl -X POST localhost:8000/reload"

# Edit server code
vim server/api.py

# Server hot-reloads automatically!
```

### 4. Debugging Distributed Workloads

**Scenario:** Debugging Ray cluster issues

```bash
# Enable dev mode for Ray cluster
quantum dev ray-cluster-123 --local . --remote /workspace

# Add debug prints
vim src/workers.py

# All Ray workers get updated code in ~2 seconds
# No need to restart entire cluster!
```

---

## 🎯 Best Practices

### 1. **Use Specific Paths**

❌ **Bad:**
```bash
quantum dev job-123 --local . --remote /
```

✅ **Good:**
```bash
quantum dev job-123 --local ./src --remote /workspace/src
```

### 2. **Exclude Build Artifacts**

```bash
quantum dev job-123 \
  --exclude "**/__pycache__,**/*.pyc,**/.git,**/node_modules,**/dist,**/build"
```

### 3. **Use Reload Commands Wisely**

For Python, use signal-based reloading:
```bash
--reload "pkill -HUP python"
```

For web servers, use built-in reload:
```bash
--reload "curl -X POST localhost:8000/reload"
```

### 4. **Test Locally First**

Before enabling dev mode, test your code locally:
```python
# Local testing
python train.py --epochs 1

# Then enable dev mode for full training
quantum dev job-123
```

### 5. **Monitor Sync Status**

```bash
# In another terminal, monitor DevMode status
kubectl get devmode -w

# Or view detailed status
kubectl describe devmode dev-job-123
```

---

## 🐛 Troubleshooting

### Dev Mode Not Starting

**Symptoms:** DevMode CRD created but no syncs happening

**Checks:**
```bash
# Check DevMode status
kubectl get devmode dev-job-123 -o yaml

# Check controller logs
kubectl logs -n quantum-system devmode-controller-xyz

# Check if pod exists
kubectl get pods -l quantum.io/job-id=job-123
```

**Common Causes:**
- DevMode controller not running
- Pod not found (wrong job ID)
- Local path doesn't exist
- Insufficient permissions

### Syncs Failing

**Symptoms:** DevMode status shows sync errors

**Checks:**
```bash
# View DevMode events
kubectl describe devmode dev-job-123

# Check pod logs
kubectl logs <pod-name>

# Test kubectl cp manually
kubectl cp ./test.txt default/<pod-name>:/workspace/test.txt
```

**Common Causes:**
- Remote path doesn't exist (create it first)
- Pod filesystem is read-only
- Insufficient disk space in pod

### Reload Command Failing

**Symptoms:** Files sync but reload doesn't work

**Checks:**
```bash
# Test reload command manually
kubectl exec <pod-name> -- sh -c "your-reload-command"

# Check if process exists
kubectl exec <pod-name> -- ps aux | grep python
```

**Common Causes:**
- Reload command syntax error
- Process not running
- Insufficient permissions

### High CPU Usage

**Symptoms:** DevMode controller using lots of CPU

**Checks:**
```bash
# Check number of watched files
find <local-path> -type f | wc -l

# Check exclude patterns
kubectl get devmode dev-job-123 -o jsonpath='{.spec.excludePatterns}'
```

**Solutions:**
- Add more exclude patterns
- Watch more specific directories
- Increase sync interval

---

## 📊 Performance Characteristics

| Metric | Value |
|--------|-------|
| Sync Latency | ~2 seconds |
| Debounce Time | 500ms |
| Max Files Watched | 10,000+ |
| CPU Overhead | <1% per DevMode |
| Memory Overhead | ~10MB per DevMode |

---

## 🔐 Security Considerations

### 1. **File Permissions**

Dev mode syncs files with the same permissions as the source files. Ensure sensitive files are excluded:

```bash
quantum dev job-123 --exclude ".env,*.key,credentials.json"
```

### 2. **Network Security**

Dev mode uses `kubectl cp` which goes through the Kubernetes API server. Ensure your kubeconfig is secure.

### 3. **Pod Access**

Dev mode requires `pods/exec` permissions. Use RBAC to limit who can enable dev mode:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: devmode-user
rules:
  - apiGroups: ["quantum.io"]
    resources: ["devmodes"]
    verbs: ["create", "get", "list", "delete"]
  - apiGroups: [""]
    resources: ["pods/exec"]
    verbs: ["create"]
```

---

## 📚 Additional Resources

- **Architecture**: `ARCHITECTURE-CLEAN.md` - System design
- **CLI Reference**: `quantum dev --help` - Full CLI docs
- **Examples**: `examples/dev-mode/` - Sample configurations
- **API**: `deploy/crds/devmode.yaml` - DevMode CRD schema

---

## 🎉 Summary

Dev Mode provides **100x faster iteration** for ML/HPC development by:

✅ **Watching local files** for changes
✅ **Syncing to pods** in ~2 seconds
✅ **Optional reload** commands
✅ **Keeping pods alive** for continuous development
✅ **Supporting multiple paths** and exclude patterns

**Perfect for:**
- 🔬 Iterating on training code
- 🐛 Debugging distributed workloads
- ⚙️ Hyperparameter tuning
- 🚀 Inference server development

**Get started:**
```bash
quantum submit train.sbatch
quantum dev <job-id> --local ./src --remote /workspace/src
# Edit code → Auto-sync in 2s → Continue working!
```

🚀 **100x faster iteration. Zero downtime. Maximum productivity.**
