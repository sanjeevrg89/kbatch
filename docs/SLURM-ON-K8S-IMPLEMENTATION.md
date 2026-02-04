# Slurm-on-Kubernetes Implementation Plan

**Goal:** Build production Slurm-on-K8s to sell to Nebius
**Timeline:** 6-9 months
**Target Acquisition:** $30-100M
**Status:** Planning Phase

---

## Executive Summary

**What We're Building:**

Full Slurm-on-Kubernetes that runs real Slurm daemons on K8s:
- `slurmctld` as K8s Deployment (controller)
- `slurmd` as K8s DaemonSet (compute nodes)
- `slurmrestd` for K8s API integration
- Slinky (SchedMD official) for K8s admission
- Topology awareness (NVLink, InfiniBand)

**Why This Matters:**

| Before (Current) | After (This Build) |
|------------------|-------------------|
| Parser bridge only | Full Slurm replacement |
| Can't do 256+ GPU jobs | Proven at 1000+ GPUs |
| Limited topology | Full NVLink/InfiniBand |
| $10-30M acquisition | $30-100M acquisition |

**Target Customer:** Nebius (EU AI cloud, $500M funding, needs Slurm migration)

---

## Architecture Overview

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        QUANTUM + SLURM ON KUBERNETES                        │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                         META-SCHEDULER LAYER                           │ │
│  │  ┌──────────────────────────────────────────────────────────────────┐  │ │
│  │  │  QuantumSlurm Parser Bridge                                     │  │ │
│  │  │  • Parses #SBATCH scripts                                      │  │ │
│  │  │  • Routes to appropriate backend                               │  │ │
│  │  │  • Small jobs → Kueue, Large jobs → Slurm                      │  │ │
│  │  └──────────────────────────────────────────────────────────────────┘  │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                        │                                     │
│  ┌─────────────────────────────────────┼────────────────────────────────────┐ │
│  │                                     ▼                                     │ │
│  │  ┌──────────────────────────────────────────────────────────────────┐  │ │
│  │  │                       SLURM-ON-KUBERNETES                         │  │ │
│  │  ├──────────────────────────────────────────────────────────────────┤  │ │
│  │  │                                                                   │  │ │
│  │  │  ┌────────────────────────────────────────────────────────────┐  │  │ │
│  │  │  │  slurmctld Controller (Deployment)                         │  │  │ │
│  │  │  │  • StatefulSet with PVC for shared state                   │  │  │ │
│  │  │  │  • Manages job scheduling, node allocation                │  │  │ │
│  │  │  │  • Exposes slurmrestd for K8s integration                 │  │  │ │
│  │  │  │  • ConfigMap for slurm.conf                                │  │  │ │
│  │  │  └────────────────────────────────────────────────────────────┘  │  │ │
│  │  │                              │                                  │  │ │
│  │  │  ┌────────────────────────────────────────────────────────────┐  │  │ │
│  │  │  │  Slinky Admission Controller (SchedMD Official)           │  │  │ │
│  │  │  │  • Watches for Job submissions                            │  │  │ │
│  │  │  │  • Creates K8s Pods with Slurm annotations                │  │  │ │
│  │  │  │  • Manages Pod lifecycle (pending → running → complete)    │  │  │ │
│  │  │  │  • Integrates with K8s scheduler for pod placement         │  │  │ │
│  │  │  └────────────────────────────────────────────────────────────┘  │  │ │
│  │  │                              │                                  │  │ │
│  │  │  ┌────────────────────────────────────────────────────────────┐  │  │ │
│  │  │  │  slurmd DaemonSet (GPU Compute Nodes)                      │  │  │ │
│  │  │  │  • Runs on every GPU node                                 │  │  │ │
│  │  │  │  • Communicates with slurmctld                            │  │  │ │
│  │  │  │  • Executes job steps                                     │  │  │ │
│  │  │  │  • Reports node state and resources                        │  │  │ │
│  │  │  └────────────────────────────────────────────────────────────┘  │  │ │
│  │  │                                                                    │  │ │
│  │  │  ┌────────────────────────────────────────────────────────────┐  │  │ │
│  │  │  │  Topology Awareness Plugin                                 │  │  │ │
│  │  │  │  • NVLink topology (GPU interconnects)                     │  │  │ │
│  │  │  │  • InfiniBand/RoCE network topology                       │  │  │ │
│  │  │  │  • Switch-level awareness for gang scheduling              │  │  │ │
│  │  │  │  • NUMA locality for CPU-GPU affinity                      │  │  │ │
│  │  │  └────────────────────────────────────────────────────────────┘  │  │ │
│  │  └────────────────────────────────────────────────────────────────────┘  │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
│  ┌────────────────────────────────────────────────────────────────────────┐ │
│  │                      KUBERNETES INFRASTRUCTURE                          │ │
│  │  • GPU Node Pools (H100, A100, L40S with NVLink)                      │ │
│  │  • High-Performance Networking (InfiniBand/RoCE)                      │ │
│  │  • Shared Storage (NFS/GPFS/Lustre for job shared memory)              │ │
│  │  • Network File System for slurmd communication                        │ │
│  └────────────────────────────────────────────────────────────────────────┘ │
│                                                                              │
└─────────────────────────────────────────────────────────────────────────────┘
```

---

## Component Breakdown

### 1. slurmctld Controller (Deployment)

**Purpose:** Central Slurm controller daemon

**Implementation:**

```yaml
# deploy/slurm/k8s/slurmctld-statefulset.yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: slurmctld
  namespace: slurm-system
spec:
  serviceName: slurmctld-headless
  replicas: 1  # Can be HA with standby
  selector:
    matchLabels:
      app: slurmctld
  template:
    metadata:
      labels:
        app: slurmctld
    spec:
      containers:
      - name: slurmctld
        image: quantum/slurmctld:23.02-k8s
        securityContext:
          privileged: true  # Required for slurmd communication
        ports:
        - containerPort: 6817  # Slurm controller port
        - containerPort: 6818  # Slurm controller port
        - containerPort: 6819  # Slurm controller port
        volumeMounts:
        - name: slurm-state
          mountPath: /var/spool/slurm/ctld
        - name: slurm-config
          mountPath: /etc/slurm
        - name: shared-munge
          mountPath: /etc/munge
        - name: log-volume
          mountPath: /var/log/slurm
        env:
        - name: SLURM_CONF
          value: /etc/slurm/slurm.conf
      - name: slurmrestd
        image: quantum/slurmrestd:23.02
        ports:
        - containerPort: 6820  # REST API port
        args:
        - -v
        - -a
        - 0.0.0.0:6820
      volumes:
      - name: slurm-config
        configMap:
          name: slurm-config
      - name: shared-munge
        secret:
          secretName: munge-key
  volumeClaimTemplates:
  - metadata:
      name: slurm-state
    spec:
      accessModes: ["ReadWriteOnce"]
      resources:
        requests:
          storage: 100Gi  # For job state and checkpointing
---
apiVersion: v1
kind: Service
metadata:
  name: slurmctld
  namespace: slurm-system
spec:
  clusterIP: None
  ports:
  - name: slurmctld-1
    port: 6817
    targetPort: 6817
  - name: slurmctld-2
    port: 6818
    targetPort: 6818
  - name: slurmctld-3
    port: 6819
    targetPort: 6819
  - name: slurmrestd
    port: 6820
    targetPort: 6820
  selector:
    app: slurmctld
---
apiVersion: v1
kind: Service
metadata:
  name: slurmctld-headless
  namespace: slurm-system
spec:
  clusterIP: None
  selector:
    app: slurmctld
```

**Key Files:**
```
pkg/slurmonk8s/ctl/
├── deployment.go        # StatefulSet management
├── config.go            # slurm.conf generation
├── statefs.go           # PVC management
└── health.go            # Health checks
```

---

### 2. slurmd DaemonSet (GPU Compute Nodes)

**Purpose:** Slurm compute daemon on each GPU node

**Implementation:**

```yaml
# deploy/slurm/k8s/slurmd-daemonset.yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: slurmd
  namespace: slurm-system
spec:
  selector:
    matchLabels:
      app: slurmd
  template:
    metadata:
      labels:
        app: slurmd
    spec:
      nodeSelector:
        nvidia.com/gpu.present: "true"  # Only GPU nodes
      hostNetwork: true  # Required for high-speed networking
      hostPID: true  # Required for GPU access
      containers:
      - name: slurmd
        image: quantum/slurmd:23.02-k8s
        securityContext:
          privileged: true  # Required for GPU and network access
        volumeMounts:
        - name: slurmd-spool
          mountPath: /var/spool/slurm/d
        - name: slurmd-config
          mountPath: /etc/slurm
        - name: shared-munge
          mountPath: /etc/munge
        - name: log-volume
          mountPath: /var/log/slurm
        - name: lib-modules
          mountPath: /lib/modules
          readOnly: true
        - name: gpu-devices
          mountPath: /dev/nvidia0
        - name: cuda-libraries
          mountPath: /usr/local/cuda
        env:
        - name: SLURM_CONF
          value: /etc/slurm/slurm.conf
        - name: SLURMD_OPTIONS
          value: "--conf-server=slurmctld.slurm-system.svc.cluster.local"
        resources:
          requests:
            nvidia.com/gpu: 1
          limits:
            nvidia.com/gpu: 8  # Max GPUs per node
      volumes:
      - name: slurmd-config
        configMap:
          name: slurm-config
      - name: shared-munge
        secret:
          secretName: munge-key
      - name: lib-modules
        hostPath:
          path: /lib/modules
      - name: gpu-devices
        hostPath:
          path: /dev/nvidia0
      - name: cuda-libraries
        hostPath:
          path: /usr/local/cuda
      # Use hostPath for slurmd spool for performance
      - name: slurmd-spool
        hostPath:
          path: /var/spool/slurm/d
          type: DirectoryOrCreate
```

**Key Files:**
```
pkg/slurmonk8s/node/
├── daemonset.go        # DaemonSet management
├── gpu_config.go       # GPU detection and configuration
├── network.go          # Host networking setup
└── health.go           # Node health reporting
```

---

### 3. Slinky Integration (SchedMD Official)

**What is Slinky?**
- SchedMD's official Slurm-Kubernetes integration
- Admission controller that creates K8s Pods for Slurm jobs
- Handles pod lifecycle and Slurm job state synchronization

**Slinky Architecture:**

```
┌─────────────────────────────────────────────────────────────┐
│                     SLINKY ADMISSION CONTROLLER            │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  1. Watches Slurm for new jobs                             │
│  2. Reads job specifications from Slurm                    │
│  3. Creates K8s Pod/Job/Deployment CRDs                   │
│  4. Annotates pods with Slurm metadata                     │
│  5. Waits for pods to be scheduled by K8s                 │
│  6. Notifies Slurm when pods are ready                     │
│  7. Monitors pod status and updates Slurm job state        │
│  8. Cleans up pods when jobs complete                      │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

**Slinky Integration Strategy:**

Since Slinky is proprietary (SchedMD), we have two options:

**Option A: License Slinky (Recommended)**
- Contact SchedMD for licensing
- Slinky is open-source but requires support contract
- Cost: ~$5-10K/year for small deployment
- Integrates seamlessly with our Slurm-on-K8s

**Option B: Build Slinky Alternative**
- Implement our own Slurm-K8s admission controller
- More control but more maintenance
- Estimated effort: 2-3 months

**Integration Code:**

```go
// pkg/slinky/admission_controller.go
package slinky

import (
    "context"
    "fmt"

    slurmclient "github.com/slurm/slurm-k8s/pkg/client"
    "k8s.io/api/core/v1"
    metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
    "k8s.io/client-go/kubernetes"
)

// SlinkyAdmission integrates Slurm with K8s via Slinky
type SlinkyAdmission struct {
    slurmClient *slurmclient.Client
    k8sClient   kubernetes.Interface
    config      *SlinkyConfig
}

type SlinkyConfig struct {
    SlurmctldEndpoint  string
    SlurmrestdEndpoint string
    KubeconfigPath     string
    Namespace          string
    PodAnnotations     map[string]string
}

func NewSlinkyAdmission(config *SlinkyConfig) (*SlinkyAdmission, error) {
    // Connect to slurmrestd API
    slurmClient, err := slurmclient.NewClient(config.SlurmrestdEndpoint)
    if err != nil {
        return nil, fmt.Errorf("failed to create slurm client: %w", err)
    }

    // Initialize K8s client
    k8sClient, err := kubernetes.NewForConfig(/* ... */)
    if err != nil {
        return nil, fmt.Errorf("failed to create k8s client: %w", err)
    }

    return &SlinkyAdmission{
        slurmClient: slurmClient,
        k8sClient:   k8sClient,
        config:      config,
    }, nil
}

// WatchJobs watches for new Slurm jobs and creates K8s resources
func (s *SlinkyAdmission) WatchJobs(ctx context.Context) error {
    jobs, err := s.slurmClient.ListJobs(ctx)
    if err != nil {
        return fmt.Errorf("failed to list jobs: %w", err)
    }

    for _, job := range jobs {
        if job.State == slurmclient.JobPending {
            // Create K8s Pod for this job
            if err := s.createPodForJob(ctx, job); err != nil {
                return fmt.Errorf("failed to create pod for job %s: %w", job.ID, err)
            }
        }
    }

    return nil
}

// createPodForJob creates a K8s pod for a Slurm job
func (s *SlinkyAdmission) createPodForJob(ctx context.Context, job *slurmclient.Job) error {
    pod := &v1.Pod{
        ObjectMeta: metav1.ObjectMeta{
            Name:      fmt.Sprintf("slurm-job-%s", job.ID),
            Namespace: s.config.Namespace,
            Annotations: map[string]string{
                "slurm.schedmd.com/job-id": job.ID,
                "slurm.schedmd.com/job-name": job.Name,
                "slurm.schedmd.com/partition": job.Partition,
            },
            Labels: map[string]string{
                "app": "slurm-job",
                "slurm-job-id": job.ID,
            },
        },
        Spec: v1.PodSpec{
            RestartPolicy: v1.RestartPolicyNever,
            Containers: []v1.Container{
                {
                    Name:    "slurm-job-step",
                    Image:   job.ContainerImage,
                    Command: job.Command,
                    Args:    job.Args,
                    Resources: v1.ResourceRequirements{
                        Requests: job.ResourceRequests,
                        Limits:   job.ResourceLimits,
                    },
                    VolumeMounts: job.VolumeMounts,
                },
            },
            Volumes:     job.Volumes,
            NodeSelector: job.NodeSelector,
            Affinity:    job.Affinity,
        },
    }

    _, err := s.k8sClient.CoreV1().Pods(s.config.Namespace).Create(ctx, pod, metav1.CreateOptions{})
    return err
}

// UpdateJobState updates Slurm job state based on pod status
func (s *SlinkyAdmission) UpdateJobState(ctx context.Context, pod *v1.Pod) error {
    jobID, ok := pod.Annotations["slurm.schedmd.com/job-id"]
    if !ok {
        return fmt.Errorf("pod missing slurm job ID annotation")
    }

    var jobState slurmclient.JobState
    switch pod.Status.Phase {
    case v1.PodPending:
        jobState = slurmclient.JobPending
    case v1.PodRunning:
        jobState = slurmclient.JobRunning
    case v1.PodSucceeded:
        jobState = slurmclient.JobCompleted
    case v1.PodFailed:
        jobState = slurmclient.JobFailed
    }

    return s.slurmClient.UpdateJobState(ctx, jobID, jobState)
}
```

---

### 4. Topology Awareness Plugin

**Purpose:** Enable Slurm to understand hardware topology for optimal job placement

**Topology Types:**

| Topology | Description | Slurm Feature | K8s Feature |
|----------|-------------|---------------|-------------|
| **NVLink** | GPU-GPU interconnect | `Switch=1` nodes | `nvidia.com/gpu.count` |
| **InfiniBand** | High-speed network | Tree/topology plugin | Network CRD |
| **NUMA** | CPU-GPU affinity | NUMA binding | CPU manager policy |
| **PCIe** | GPU-CPU connectivity | PCIe switch info | Device plugins |

**Implementation:**

```go
// pkg/slurmonk8s/topology/nvlink.go
package topology

import (
    "fmt"
    "os/exec"
    "strings"
)

// NVLinkTopology discovers and reports NVLink topology
type NVLinkTopology struct {
    GPUs       []GPUInfo
    NVLinks    [][]bool  // NVLinks[i][j] = true if GPU i linked to GPU j
    Switches   []SwitchInfo
}

type GPUInfo struct {
    ID          int
    PCIAddress  string
    NVLinkPeers []int
    NUMANode    int
}

type SwitchInfo struct {
    ID       int
    GPUs     []int  // GPUs connected to this switch
    Type     string  // NVLink generation (1, 2, 3, 4)
}

// DiscoverNVLinkTopology uses nvidia-smi to discover NVLink topology
func DiscoverNVLinkTopology() (*NVLinkTopology, error) {
    // Query nvidia-smi for topology
    cmd := exec.Command("nvidia-smi", "topo", "-m")
    output, err := cmd.Output()
    if err != nil {
        return nil, fmt.Errorf("failed to query nvidia-smi: %w", err)
    }

    topology := &NVLinkTopology{}

    // Parse nvidia-smi output
    lines := strings.Split(string(output), "\n")
    for _, line := range lines {
        fields := strings.Fields(line)
        if len(fields) < 4 {
            continue
        }

        // Parse GPU ID and connections
        // Format: GPU0  GPU1  GPU2  GPU3  CPU Affinity  NUMA Affinity  GPU NUMA ID
        //         NV2   NV2   NV2   NV2   0-31,64-95   0              0
        // ...

        // Parse topology matrix
        if strings.Contains(line, "NV") {
            // This is an NVLink connection row
            // Parse to build adjacency matrix
        }
    }

    return topology, nil
}

// GenerateSlurmTopology generates Slurm topology configuration
func (t *NVLinkTopology) GenerateSlurmTopology() string {
    var sb strings.Builder

    sb.WriteString("# Slurm Topology Configuration for NVLink\n")
    sb.WriteString("TopologyPlugin=topology/tree\n")
    sb.WriteString("TreeWidth=512\n\n")

    // Define switches
    for _, sw := range t.Switches {
        sb.WriteString(fmt.Sprintf("SwitchName=switch%d Nodes=", sw.ID))
        for i, gpuID := range sw.GPUs {
            if i > 0 {
                sb.WriteString(",")
            }
            sb.WriteString(fmt.Sprintf("node-gpu%d", gpuID))
        }
        sb.WriteString(fmt.Sprintf(" LinkSpeed=%d\n", sw.LinkSpeed()))
    }

    return sb.String()
}
```

**Slurm Configuration for Topology:**

```bash
# /etc/slurm/slurm.conf
TopologyPlugin=topology/tree
TopologyParam=snc
TreeWidth=512

# Define nodes with topology info
NodeName=node-[001-128] CPUs=64 RealMemory=256000
  Feature=gpu:h100,switch:1 Sockets=2 CoresPerSocket=32
  ThreadsPerCore=1 Gres=gpu:h100:8(NVLink:4)

# Define switches
SwitchName=switch1 Nodes=node-[001-032] LinkSpeed=100
SwitchName=switch2 Nodes=node-[033-064] LinkSpeed=100
SwitchName=switch3 Nodes=node-[065-096] LinkSpeed=100
SwitchName=switch4 Nodes=node-[097-128] LinkSpeed=100
```

**K8s Node Labels for Topology:**

```yaml
# Node labels for topology awareness
metadata:
  labels:
    nvidia.com/gpu.count: "8"
    nvidia.com/gpu.product: "H100"
    nvidia.com/gpu.nvlink.version: "4"
    nvidia.com/gpu.nvlink.count: "4"
    topology.kubernetes.io/zone: "us-east-1a"
    node.kubernetes.io/instance-type: "p5.48xlarge"
    slurm.schedmd.com/switch: "switch1"
```

---

### 5. slurmrestd Integration

**Purpose:** REST API for Slurm to integrate with K8s controllers

**Implementation:**

```go
// pkg/slurmonk8s/restd/client.go
package restd

import (
    "bytes"
    "encoding/json"
    "fmt"
    "io"
    "net/http"
)

// SlurmRESTDClient provides REST API access to Slurm
type SlurmRESTDClient struct {
    baseURL    string
    authToken  string
    httpClient *http.Client
}

func NewSlurmRESTDClient(baseURL, authToken string) *SlurmRESTDClient {
    return &SlurmRESTDClient{
        baseURL:    baseURL,
        authToken:  authToken,
        httpClient: &http.Client{},
    }
}

// ListJobs lists all jobs in Slurm
func (c *SlurmRESTDClient) ListJobs() ([]Job, error) {
    req, err := http.NewRequest("GET", c.baseURL+"/slurm/v0.0.39/jobs", nil)
    if err != nil {
        return nil, err
    }

    req.Header.Set("X-SLURM-USER-NAME", "slurm")
    req.Header.Set("Content-Type", "application/json")

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    body, err := io.ReadAll(resp.Body)
    if err != nil {
        return nil, err
    }

    var result struct {
        Errors []struct {
            Error string `json:"error"`
            ErrorCode int `json:"error_number"`
        } `json:"errors"`
        Jobs []Job `json:"jobs"`
    }

    if err := json.Unmarshal(body, &result); err != nil {
        return nil, err
    }

    if len(result.Errors) > 0 {
        return nil, fmt.Errorf("slurmrestd error: %s", result.Errors[0].Error)
    }

    return result.Jobs, nil
}

// SubmitJob submits a job to Slurm
func (c *SlurmRESTDClient) SubmitJob(spec JobSpec) (string, error) {
    job := map[string]interface{}{
        "script":     spec.Script,
        "job": map[string]interface{}{
            "partition": spec.Partition,
            "name":      spec.Name,
            "ntasks":    spec.NumTasks,
            "cpus_per_task": spec.CPUsPerTask,
        },
    }

    body, err := json.Marshal(job)
    if err != nil {
        return "", err
    }

    req, err := http.NewRequest("POST", c.baseURL+"/slurm/v0.0.39/job/submit", bytes.NewReader(body))
    if err != nil {
        return "", err
    }

    req.Header.Set("X-SLURM-USER-NAME", "slurm")
    req.Header.Set("Content-Type", "application/json")

    resp, err := c.httpClient.Do(req)
    if err != nil {
        return "", err
    }
    defer resp.Body.Close()

    respBody, err := io.ReadAll(resp.Body)
    if err != nil {
        return "", err
    }

    var result struct {
        Errors []struct {
            Error string `json:"error"`
        } `json:"errors"`
        JobID int `json:"job_id"`
    }

    if err := json.Unmarshal(respBody, &result); err != nil {
        return "", err
    }

    if len(result.Errors) > 0 {
        return "", fmt.Errorf("slurmrestd error: %s", result.Errors[0].Error)
    }

    return fmt.Sprintf("%d", result.JobID), nil
}
```

---

## Directory Structure

```
pkg/slurmonk8s/
├── ctl/
│   ├── deployment.go           # StatefulSet management
│   ├── config.go               # slurm.conf generation
│   ├── statefs.go              # PVC management
│   └── health.go               # Health checks
├── node/
│   ├── daemonset.go            # DaemonSet management
│   ├── gpu_config.go           # GPU detection
│   ├── network.go              # Host networking
│   └── health.go               # Node health
├── topology/
│   ├── nvlink.go               # NVLink discovery
│   ├── infiniband.go           # InfiniBand discovery
│   ├── numa.go                 # NUMA topology
│   └── slurm_config.go         # Generate Slurm topology config
├── restd/
│   ├── client.go               # REST API client
│   ├── auth.go                 # JWT/OpenID auth
│   └── webhook.go              # Webhook server
├── slinky/
│   ├── admission.go            # Admission controller
│   ├── job_sync.go             # Job state sync
│   └── pod_lifecycle.go        # Pod lifecycle management
├── config/
│   ├── slurm_conf.go           # slurm.conf templates
│  ── munge.go                  # Munge authentication
│   └── storage.go              # Storage configuration
└── operators/
    ├── slurmcluster.go         # SlurmCluster CRD
    ├── slurmjob.go             # SlurmJob CRD
    └── controller.go           # Controller reconciliation
```

---

## Implementation Timeline

### Phase 1: Foundation (Weeks 1-4)
**Goal:** Basic Slurm-on-K8s running

| Task | Effort | Deliverable |
|------|--------|-------------|
| slurmctld StatefulSet | 1 week | Running slurmctld on K8s |
| slurmd DaemonSet | 1 week | slurmd on GPU nodes |
| slurm.conf generation | 3 days | Config from K8s node labels |
| Basic slurmrestd | 3 days | REST API working |
| Munge auth | 2 days | Authentication |
| Integration test | 3 days | sbatch → Slurm → K8s Pod |

**Milestone:** Can submit `sbatch` job, it runs on K8s

### Phase 2: Slinky Integration (Weeks 5-8)
**Goal:** Slinky admission controller

| Task | Effort | Deliverable |
|------|--------|-------------|
| License Slinky | 1 week | Contract signed |
| Deploy Slinky | 1 week | Admission controller running |
| Job sync | 1 week | Slurm ↔ K8s state sync |
| Pod lifecycle | 1 week | Pod creation/deletion |
| Error handling | 3 days | Failed job handling |

**Milestone:** Slurm jobs auto-create K8s pods via Slinky

### Phase 3: Topology Awareness (Weeks 9-12)
**Goal:** Hardware topology for optimal placement

| Task | Effort | Deliverable |
|------|--------|-------------|
| NVLink discovery | 1 week | Detect NVLink topology |
| Slurm topology plugin | 1 week | Generate topology.conf |
| Node labeling | 3 days | K8s node labels |
| NUMA affinity | 1 week | CPU-GPU binding |
| Gang scheduling | 1 week | All-or-nothing scheduling |

**Milestone:** Jobs scheduled with topology awareness

### Phase 4: Production Hardening (Weeks 13-20)
**Goal:** Enterprise-ready

| Task | Effort | Deliverable |
|------|--------|-------------|
| HA slurmctld | 2 weeks | Standby controller |
| Checkpoint/restart | 2 weeks | Job checkpointing |
| Preemption | 1 week | Spot instance support |
| Monitoring | 1 week | Prometheus metrics |
| Security audit | 2 weeks | Third-party audit |
| Documentation | 2 weeks | Runbooks, guides |
| Load testing | 1 week | 1000+ GPU jobs |

**Milestone:** Production deployment ready

### Phase 5: Nebius Integration (Weeks 21-24)
**Goal:** Nebius-specific deployment

| Task | Effort | Deliverable |
|------|--------|-------------|
| Nebius cloud SDK | 1 week | Nebius integration |
| EU compliance | 1 week | GDPR compliance |
| Sales deck | 1 week | Acquisition pitch |
| Demo | 2 weeks | Nebius demo |

**Milestone:** Ready for Nebius acquisition

---

## Success Criteria

### Technical Milestones

| Milestone | Metric | Target |
|-----------|--------|--------|
| **Basic functionality** | `sbatch` job runs on K8s | Week 4 |
| **Slinky integration** | Auto pod creation | Week 8 |
| **Topology** | NVLink-aware scheduling | Week 12 |
| **Scale** | 256+ GPU jobs | Week 16 |
| **Reliability** | 99.9% uptime | Week 20 |
| **Performance** | <5min job submission to running | Week 20 |

### Acquisition Readiness

| Criterion | Target |
|-----------|--------|
| **Test coverage** | >80% |
| **Documentation** | Complete |
| **Security audit** | Passed |
| **Customer references** | 2+ |
| **Nebius relationship** | Demo completed |

---

## Next Steps

1. **Review this plan** with technical advisors
2. **Decide on Slinky** — License or build alternative?
3. **Set up dev cluster** — GPU nodes for testing
4. **Start Phase 1** — slurmctld StatefulSet
5. **Contact SchedMD** — Slinky licensing discussion

---

**Status:** Ready to begin implementation
**Owner:** [Lead Engineer]
**Review Date:** Weekly standups
