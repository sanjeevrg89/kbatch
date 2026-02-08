# QuantumHPC Real-World Validation Pilot Program

## Executive Summary

This pilot program validates QuantumHPC in production-like environments to ensure readiness for real-world HPC workloads. The program covers cluster setup, workload scenarios, migration validation, load testing, and comprehensive metrics collection.

## Table of Contents

1. [Test Cluster Setup](#1-test-cluster-setup)
2. [Workload Scenarios](#2-workload-scenarios)
3. [Migration Validation](#3-migration-validation)
4. [Load Testing](#4-load-testing)
5. [Metrics Collection](#5-metrics-collection)
6. [Execution Timeline](#6-execution-timeline)
7. [Success Criteria](#7-success-criteria)

---

## 1. Test Cluster Setup

### 1.1 Local Development (Kind/Minikube)

**Purpose:** Quick iteration and development testing

**Prerequisites:**
```bash
# Install Docker
# Install Kind
go install sigs.k8s.io/kind@v0.22.0

# Or install Minikube
brew install minikube  # macOS
curl -LO https://storage.googleapis.com/minikube/releases/latest/minikube-linux-amd64  # Linux
```

**Kind Cluster Setup:**
```bash
# Create a 3-node kind cluster
kind create cluster --name quantumhpc-pilot --config test/kind-config.yaml

# Load local images
kind load docker-image quantumhpc-controller:latest --name quantumhpc-pilot
kind load docker-image quantumhpc-api:latest --name quantumhpc-pilot
kind load docker-image quantumhpc-agent:latest --name quantumhpc-pilot

# Verify cluster
kubectl get nodes
kubectl get pods -A
```

**Kind Config (test/kind-config.yaml):**
```yaml
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
name: quantumhpc-pilot
nodes:
- role: control-plane
  image: kindest/node:v1.29.0
- role: worker
  image: kindest/node:v1.29.0
  labels:
    nvidia.com/gpu.present: "true"
- role: worker
  image: kindest/node:v1.29.0
  labels:
    nvidia.com/gpu.present: "true"
```

### 1.2 Cloud Validation (EKS/GKE/AKS)

**Purpose:** Production-like environment testing

#### AWS EKS Setup

```bash
# Create EKS cluster (using eksctl)
eksctl create cluster \
  --name quantumhpc-pilot \
  --region us-east-1 \
  --nodes 3 \
  --node-type p3.2xlarge \
  --nodes-min 1 \
  --nodes-max 10 \
  --managed

# Create GPU node group
eksctl create nodegroup \
  --cluster quantumhpc-pilot \
  --region us-east-1 \
  --name gpu-workers \
  --node-type p3.8xlarge \
  --nodes 2 \
  --nodes-min 0 \
  --nodes-max 10 \
  --node-labels nvidia.com/gpu.present=true \
  --asg-access

# Install NVIDIA device plugin
kubectl apply -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml

# Verify GPU nodes
kubectl get nodes -l nvidia.com/gpu.present=true
kubectl describe node | grep nvidia.com/gpu
```

#### Google GKE Setup

```bash
# Create GKE cluster with GPU nodes
gcloud container clusters create quantumhpc-pilot \
  --region us-central1 \
  --num-nodes 3 \
  --machine-type n1-standard-4 \
  --cluster-version latest

# Create GPU node pool
gcloud container node-pools create gpu-pool \
  --cluster quantumhpc-pilot \
  --region us-central1 \
  --machine-type n1-standard-8 \
  --accelerator type=nvidia-tesla-v100,count=4 \
  --num-nodes 2 \
  --min-nodes 0 \
  --max-nodes 10 \
  --enable-autoscaling

# Install GPU drivers
kubectl apply -f https://raw.githubusercontent.com/GoogleCloudPlatform/container-engine-accelerators/master/nvidia-driver-installer/cos/daemonset-preloaded.yaml

# Verify GPUs
kubectl get pods -n kube-system | grep nvidia
```

#### Azure AKS Setup

```bash
# Create resource group
az group create --name quantumhpc-pilot --location eastus

# Create AKS cluster with GPU nodes
az aks create \
  --resource-group quantumhpc-pilot \
  --name quantumhpc-pilot \
  --node-count 2 \
  --node-vm-size Standard_NC6s_v3 \
  --enable-cluster-autoscaler \
  --min-count 1 \
  --max-count 10 \
  --enable-oidc-issuer

# Get credentials
az aks get-credentials --resource-group quantumhpc-pilot --name quantumhpc-pilot

# Install NVIDIA device plugin
kubectl apply -f https://raw.githubusercontent.com/NVIDIA/k8s-device-plugin/v0.14.0/nvidia-device-plugin.yml
```

### 1.3 On-Premises Cluster (Optional)

**Requirements:**
- Kubernetes 1.24+
- GPU nodes with NVIDIA drivers
- Network connectivity
- Persistent storage

**Setup:**
```bash
# Deploy using kubeadm
# Follow standard kubeadm initialization
# Install NVIDIA drivers on all GPU nodes
# Install k8s-device-plugin
# Verify GPU availability: kubectl describe nodes | grep nvidia.com/gpu
```

### 1.4 GPU Node Pool Configuration

**Labels and Taints:**
```yaml
# Apply to GPU nodes
kubectl label nodes <gpu-node-name> nvidia.com/gpu.present=true
kubectl label nodes <gpu-node-name> accelerator=nvidia-tesla-v100
kubectl label nodes <gpu-node-name> topology.kubernetes.io/zone=us-east-1a

# Optional: Taint for exclusive GPU scheduling
kubectl taint nodes <gpu-node-name> nvidia.com/gpu=true:NoSchedule
```

**Verify Setup:**
```bash
# Check GPU availability
kubectl get nodes -L nvidia.com/gpu.present
kubectl describe node | grep -A 5 nvidia.com/gpu

# Test GPU scheduling
kubectl apply -f test/gpu-test-pod.yaml
kubectl logs gpu-test
```

---

## 2. Workload Scenarios

### 2.1 Small Batch Jobs (100 jobs, 1-10 min each)

**Purpose:** Validate job scheduling, resource management, and basic functionality

**Test Script:**
```bash
#!/bin/bash
# test/scenarios/batch_jobs.sh

NUM_JOBS=100
CONCURRENT=10

for i in $(seq 1 $NUM_JOBS); do
  cat <<EOF | kubectl apply -f -
apiVersion: batch/v1
kind: Job
metadata:
  name: batch-job-$i
  namespace: quantumhpc-test
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: worker
        image: busybox
        command: ["/bin/sh", "-c"]
        args:
        - |
          echo "Job $i started"
          sleep $((RANDOM % 600 + 60))
          echo "Job $i completed"
        resources:
          requests:
            cpu: "100m"
            memory: "128Mi"
          limits:
            cpu: "500m"
            memory: "512Mi"
EOF

  # Control concurrency
  if [ $((i % CONCURRENT)) -eq 0 ]; then
    echo "Submitted $i jobs, waiting for some to complete..."
    sleep 30
  fi
done

# Monitor completion
kubectl wait --for=condition=complete jobs -l batch-job=true --timeout=1h
```

**Validation:**
```bash
# Check job completion rate
kubectl get jobs -n quantumhpc-test -o json | jq '.items | length'

# Check resource usage
kubectl top nodes
kubectl top pods -n quantumhpc-test

# Collect metrics
kubectl get jobs -n quantumhpc-test -o json > metrics/batch_jobs_results.json
```

### 2.2 GPU Training Jobs (PyTorch, TensorFlow)

**Purpose:** Validate GPU scheduling, training workloads, and distributed training

**PyTorch Training Job:**
```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: pytorch-training
  namespace: quantumhpc-test
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: pytorch
        image: pytorch/pytorch:2.0.1-cuda11.7-cudnn8-runtime
        command:
        - python
        - -c
        - |
          import torch
          print(f"CUDA available: {torch.cuda.is_available()}")
          print(f"GPU count: {torch.cuda.device_count()}")
          print(f"GPU name: {torch.cuda.get_device_name(0)}")

          # Simple training loop
          device = torch.device("cuda" if torch.cuda.is_available() else "cpu")
          model = torch.nn.Linear(1000, 10).to(device)
          optimizer = torch.optim.SGD(model.parameters(), lr=0.01)
          criterion = torch.nn.CrossEntropyLoss()

          for epoch in range(10):
              x = torch.randn(32, 1000).to(device)
              y = torch.randint(0, 10, (32,)).to(device)
              optimizer.zero_grad()
              output = model(x)
              loss = criterion(output, y)
              loss.backward()
              optimizer.step()
              print(f"Epoch {epoch}, Loss: {loss.item()}")
        resources:
          limits:
            nvidia.com/gpu: 1
          requests:
            cpu: "2000m"
            memory: "8Gi"
```

**TensorFlow Training Job:**
```yaml
apiVersion: batch/v1
kind: Job
metadata:
  name: tensorflow-training
  namespace: quantumhpc-test
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: tensorflow
        image: tensorflow/tensorflow:2.13.0-gpu
        command:
        - python
        - -c
        - |
          import tensorflow as tf
          print(f"GPUs available: {len(tf.config.list_physical_devices('GPU'))}")

          # Simple model
          model = tf.keras.Sequential([
              tf.keras.layers.Dense(128, activation='relu'),
              tf.keras.layers.Dense(10)
          ])

          model.compile(optimizer='adam',
                       loss='sparse_categorical_crossentropy',
                       metrics=['accuracy'])

          # Generate dummy data
          x_train = tf.random.normal((1000, 100))
          y_train = tf.random.uniform((1000,), maxval=10, dtype=tf.int32)

          # Train
          model.fit(x_train, y_train, epochs=10, batch_size=32)
          print("Training completed")
        resources:
          limits:
            nvidia.com/gpu: 1
          requests:
            cpu: "2000m"
            memory: "8Gi"
```

**Run GPU Jobs:**
```bash
kubectl apply -f test/scenarios/pytorch-training.yaml
kubectl apply -f test/scenarios/tensorflow-training.yaml

# Monitor GPU usage
kubectl logs -f pytorch-training-xxxxx
kubectl describe pod pytorch-training-xxxxx | grep nvidia.com/gpu

# Check GPU metrics
nvidia-smi
kubectl get pods -n gpu-operator  # if using gpu-operator
```

### 2.3 Distributed Training (Ray, MPI)

**Purpose:** Validate multi-node, multi-GPU training workloads

**Ray Cluster:**
```yaml
apiVersion: cluster.io/v1alpha1
kind: RayCluster
metadata:
  name: ray-cluster
  namespace: quantumhpc-test
spec:
  headGroupSpec:
    replicas: 1
    template:
      spec:
        containers:
        - name: ray-head
          image: rayproject/ray:2.8.0-py310
          ports:
          - containerPort: 6379
            name: gcs
          - containerPort: 8265
            name: dashboard
          resources:
            limits:
              cpu: "2"
              memory: "8Gi"
            requests:
              cpu: "1"
              memory: "4Gi"
  workerGroupSpec:
    replicas: 2
    replicas: 2
    template:
      spec:
        containers:
        - name: ray-worker
          image: rayproject/ray:2.8.0-py310
          resources:
            limits:
              nvidia.com/gpu: 2
              cpu: "8"
              memory: "32Gi"
            requests:
              cpu: "4"
              memory: "16Gi"
```

**MPI Job:**
```yaml
apiVersion: kubeflow.org/v1
kind: MPIJob
metadata:
  name: tensorflow-mpi
  namespace: quantumhpc-test
spec:
  slotsPerWorker: 2
  runPolicy:
    cleanPodPolicy: Running
  mpiReplicaSpecs:
    Launcher:
      replicas: 1
      template:
        spec:
          containers:
          - image: mpijob/tensorflow:2.13.0-gpu
            name: mpi-launcher
            command:
            - mpirun
            - -np
            - "4"
            - python
            - /train.py
    Worker:
      replicas: 2
      template:
        spec:
          containers:
          - image: mpijob/tensorflow:2.13.0-gpu
            name: mpi-worker
            resources:
              limits:
                nvidia.com/gpu: 2
```

### 2.4 Long-Running Services

**Purpose:** Validate service management, scaling, and resilience

**Inference Service:**
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: vllm-inference
  namespace: quantumhpc-test
spec:
  replicas: 3
  selector:
    matchLabels:
      app: vllm-inference
  template:
    spec:
      containers:
      - name: vllm
        image: vllm/vllm-openai:latest
        env:
        - name: MODEL_NAME
          value: "meta-llama/Llama-2-7b"
        - name: TENSOR_PARALLEL_SIZE
          value: "2"
        resources:
          limits:
            nvidia.com/gpu: 2
            memory: "16Gi"
          requests:
            cpu: "4000m"
            memory: "12Gi"
        ports:
        - containerPort: 8000
        livenessProbe:
          httpGet:
            path: /health
            port: 8000
          initialDelaySeconds: 30
          periodSeconds: 10
        readinessProbe:
          httpGet:
            path: /ready
            port: 8000
          initialDelaySeconds: 10
          periodSeconds: 5
---
apiVersion: v1
kind: Service
metadata:
  name: vllm-inference
  namespace: quantumhpc-test
spec:
  type: ClusterIP
  selector:
    app: vllm-inference
  ports:
  - port: 80
    targetPort: 8000
```

**Test Long-Running Service:**
```bash
# Deploy
kubectl apply -f test/scenarios/vllm-inference.yaml

# Scale test
kubectl scale deployment vllm-inference --replicas=5

# Load test
while true; do
  curl -X POST http://vllm-inference.quantumhpc-test.svc.cluster.local/v1/completions \
    -H "Content-Type: application/json" \
    -d '{"prompt": "Test prompt", "max_tokens": 50}'
  sleep 0.1
done

# Monitor
kubectl top pods -n quantumhpc-test -l app=vllm-inference
kubectl logs -f deployment/vllm-inference -n quantumhpc-test
```

### 2.5 Failure Injection (Pod/Node Failures)

**Purpose:** Validate resilience and recovery mechanisms

**Pod Failure Test:**
```bash
#!/bin/bash
# test/scenarios/pod_failure.sh

# Deploy test job
kubectl apply -f test/scenarios/resilient-job.yaml

# Wait for job to start
kubectl wait --for=condition=ready pod -l job-name=resilient-job --timeout=5m

# Kill pods randomly
for i in {1..10}; do
  POD=$(kubectl get pods -l job-name=resilient-job -o jsonpath='{.items[0].metadata.name}')
  echo "Deleting pod $POD"
  kubectl delete pod $POD

  # Wait for restart
  sleep 30

  # Verify job still running
  kubectl get pods -l job-name=resilient-job
done
```

**Node Failure Test:**
```bash
#!/bin/bash
# test/scenarios/node_failure.sh

# Get worker nodes
NODES=$(kubectl get nodes -l node-role.kubernetes.io/control-plane!= --no-headers | awk '{print $1}')

# Simulate node failure (cordons and drains)
for NODE in $NODES; do
  echo "Simulating failure on node $NODE"
  kubectl cordon $NODE
  kubectl drain $NODE --ignore-daemonsets --delete-emptydir-data --force

  # Wait for rescheduling
  sleep 60

  # Verify pods rescheduled
  kubectl get pods -A -o wide | grep $NODE

  # Uncordon and recover
  kubectl uncordon $NODE
  sleep 30
done
```

**Chaos Engineering with Litmus:**
```bash
# Install Litmus
kubectl apply -f https://raw.githubusercontent.com/litmuschaos/litmus/master/magicapps/gitops/install.yaml

# Run pod chaos experiment
kubectl apply -f test/scenarios/litmus-pod-kill.yaml

# Run node chaos experiment
kubectl apply -f test/scenarios/litmus-node-drain.yaml

# Check results
kubectl get chaosresults -n litmus
```

---

## 3. Migration Validation

### 3.1 Symphony to Kubernetes Migration

**Purpose:** Validate symphony2k8s tool with real profiles

**Test Symphony Profiles:**
```bash
# Test profile directory
ls test/symphony-profiles/
# - simple_app.xml
# - complex_app.xml
# - gpu_training.xml
# - distributed_app.xml
```

**Migration Workflow:**
```bash
#!/bin/bash
# test/migration/symphony_migration.sh

PROFILE_DIR="test/symphony-profiles"
OUTPUT_DIR="test/migration/output"

for profile in $PROFILE_DIR/*.xml; do
  NAME=$(basename $profile .xml)

  echo "Testing migration: $NAME"

  # Validate profile
  go run cmd/symphony2k8s/main.go validate $profile

  # Generate manifests
  go run cmd/symphony2k8s/main.go generate $profile \
    -o $OUTPUT_DIR/$NAME.yaml \
    --namespace quantumhpc-migrated \
    --scheduler volcano

  # Apply to cluster (dry run first)
  go run cmd/symphony2k8s/main.go migrate $profile \
    --namespace quantumhpc-migrated \
    --dry-run

  # Apply for real
  go run cmd/symphony2k8s/main.go migrate $profile \
    --namespace quantumhpc-migrated

  # Verify deployment
  kubectl get all -n quantumhpc-migrated -l app.kubernetes.io/instance=$NAME

  # Wait for readiness
  kubectl wait --for=condition=ready pod -l app.kubernetes.io/instance=$NAME \
    -n quantumhpc-migrated --timeout=10m
done
```

### 3.2 Resource Usage Comparison

**Before Migration (Symphony):**
```bash
# Collect Symphony metrics
symadmin stat app -j myapp > metrics/symphony_before.txt
symadmin stat resource > metrics/symphony_resources.txt
```

**After Migration (Kubernetes):**
```bash
# Collect Kubernetes metrics
kubectl top pods -n quantumhpc-migrated > metrics/k8s_pods.txt
kubectl top nodes > metrics/k8s_nodes.txt
kubectl describe nodes > metrics/k8s_nodes_detailed.txt

# Get resource requests/limits
kubectl get pods -n quantumhpc-migrated -o jsonpath='{range .items[*]}{.metadata.name}{"\t"}{.spec.containers[*].resources.requests.cpu}{"\t"}{.spec.containers[*].resources.requests.memory}{"\n"}{end}' > metrics/k8s_requests.txt
```

**Comparison Analysis:**
```python
# test/migration/compare_resources.py
import json

def compare_resources(symphony_file, k8s_file):
    """Compare resource usage before and after migration"""

    with open(symphony_file) as f:
        symphony_metrics = parse_symphony(f)

    with open(k8s_file) as f:
        k8s_metrics = parse_k8s(f)

    comparison = {
        'cpu_usage': {
            'before': symphony_metrics['cpu'],
            'after': k8s_metrics['cpu'],
            'difference': k8s_metrics['cpu'] - symphony_metrics['cpu']
        },
        'memory_usage': {
            'before': symphony_metrics['memory'],
            'after': k8s_metrics['memory'],
            'difference': k8s_metrics['memory'] - symphony_metrics['memory']
        },
        'job_duration': {
            'before': symphony_metrics['duration'],
            'after': k8s_metrics['duration'],
            'difference': k8s_metrics['duration'] - symphony_metrics['duration']
        }
    }

    return comparison
```

### 3.3 Job Output Validation

**Test Job with Known Output:**
```bash
# Create test job that produces predictable output
cat <<'EOF' | kubectl apply -f -
apiVersion: batch/v1
kind: Job
metadata:
  name: validation-test
  namespace: quantumhpc-migrated
spec:
  template:
    spec:
      containers:
      - name: test
        image: python:3.11
        command:
        - python
        - -c
        - |
          import hashlib
          import json

          # Generate predictable output
          data = {"test": "data", "numbers": list(range(100))}
          hash_value = hashlib.md5(json.dumps(data).encode()).hexdigest()

          with open("/output/result.json", "w") as f:
              json.dump({"hash": hash_value, "data": data}, f)

          print(f"Test completed. Hash: {hash_value}")
        volumeMounts:
        - name: output
          mountPath: /output
      volumes:
      - name: output
        persistentVolumeClaim:
          claimName: test-pvc
      restartPolicy: Never
EOF

# Validate output
EXPECTED_HASH="098f6bcd4621d373cade4e832627b4f6"
ACTUAL_HASH=$(kubectl exec validation-test-xxxxx -- cat /output/result.json | jq -r '.hash')

if [ "$EXPECTED_HASH" == "$ACTUAL_HASH" ]; then
  echo "✓ Output validation passed"
else
  echo "✗ Output validation failed"
  exit 1
fi
```

### 3.4 Migration Time Measurement

```bash
#!/bin/bash
# test/migration/measure_time.sh

START_TIME=$(date +%s)

# Run migration
go run cmd/symphony2k8s/main.go migrate test/symphony-profiles/complex_app.xml \
  --namespace quantumhpc-migrated

# Measure time to ready
kubectl wait --for=condition=ready pod \
  -l app.kubernetes.io/instance=complex_app \
  -n quantumhpc-migrated --timeout=30m

END_TIME=$(date +%s)
MIGRATION_TIME=$((END_TIME - START_TIME))

echo "Migration completed in $MIGRATION_TIME seconds"
echo $MIGRATION_TIME > metrics/migration_time.txt
```

---

## 4. Load Testing

### 4.1 10,000 Job Submission Test

**Purpose:** Validate system scalability and performance under high load

**Load Test Configuration:**
```yaml
# test/loadtest/loadtest-config.yaml
apiVersion: quantumhpc.io/v1alpha1
kind: LoadTest
metadata:
  name: job-submission-test
spec:
  type: job
  target:
    url: http://quantumhpc-api.quantum-system.svc.cluster.local
    apiKey: ${API_KEY}

  jobs:
    total: 10000
    concurrent: 100
    rampUpDuration: 5m
    timeout: 30s

  jobTypes:
    - pytorch
    - tensorflow
    - mpi
    - ray

  gpuRange:
    min: 1
    max: 8

  monitoring:
    enabled: true
    interval: 10s
```

**Run Load Test:**
```bash
# Build load tester
go build -o bin/loadtest test/loadtest/cmd/main.go

# Run load test
./bin/loadtest \
  --url http://quantumhpc-api.quantum-system.svc.cluster.local \
  --jobs 10000 \
  --concurrency 100 \
  --rampup 5m \
  --output metrics/loadtest_results.json

# Monitor during test
watch -n 5 'kubectl get jobs -n quantumhpc-loadtest --no-headers | wc -l'
kubectl top pods -n quantumhpc-loadtest
kubectl get pods -n quantumhpc-system -l app=quantumhpc-api
```

### 4.2 Concurrent Scheduler Stress Test

**Purpose:** Validate scheduler performance under concurrent submissions

**Stress Test Script:**
```bash
#!/bin/bash
# test/loadtest/scheduler_stress.sh

NUM_WORKERS=50
JOBS_PER_WORKER=200

for worker in $(seq 1 $NUM_WORKERS); do
  (
    for job in $(seq 1 $JOBS_PER_WORKER); do
      cat <<EOF | kubectl apply -f -
apiVersion: batch/v1
kind: Job
metadata:
  name: stress-test-w${worker}-j${job}
  namespace: quantumhpc-loadtest
spec:
  template:
    spec:
      restartPolicy: OnFailure
      containers:
      - name: stress
        image: polinux/stress
        command: ["stress"]
        args: ["--cpu", "1", "--timeout", "60s"]
        resources:
          requests:
            cpu: "100m"
            memory: "128Mi"
          limits:
            cpu: "500m"
            memory: "512Mi"
EOF
    done
  ) &
done

# Wait for all workers
wait

# Monitor scheduling
echo "Monitoring scheduling performance..."
while true; do
  PENDING=$(kubectl get jobs -n quantumhpc-loadtest -o json | jq '.items | map(select(.status.active == null)) | length')
  RUNNING=$(kubectl get jobs -n quantumhpc-loadtest -o json | jq '.items | map(select(.status.active != null)) | length')
  COMPLETED=$(kubectl get jobs -n quantumhpc-loadtest -o json | jq '.items | map(select(.status.succeeded != null)) | length')

  echo "Pending: $PENDING, Running: $RUNNING, Completed: $COMPLETED"
  sleep 5
done
```

### 4.3 Multi-Cloud Failover Test

**Purpose:** Validate multi-cloud resilience and failover capabilities

**Test Setup:**
```yaml
# test/loadtest/multicloud-test.yaml
apiVersion: quantumhpc.io/v1alpha1
kind: MultiCloudTest
metadata:
  name: failover-test
spec:
  primaryCluster:
    name: quantumhpc-eks
    region: us-east-1

  secondaryCluster:
    name: quantumhpc-gke
    region: us-central1

  failoverScenarios:
    - type: networkPartition
      duration: 5m
    - type: apiServerDown
      duration: 3m
    - type: fullClusterFailure
      duration: 10m

  validation:
    checkJobContinuity: true
    checkDataConsistency: true
    maxFailoverTime: 300s
```

**Run Failover Test:**
```bash
# Deploy multi-cluster setup
kubectl apply -f test/loadtest/multicloud-setup.yaml

# Start test jobs
kubectl apply -f test/loadtest/multicloud-test-jobs.yaml

# Simulate failures
./test/loadtest/simulate_network_partition.sh
./test/loadtest/simulate_api_failure.sh

# Monitor failover
kubectl get jobs -A -o wide
kubectl get quantumjobs -A
kubectl describe clusterqueue
```

### 4.4 Network Partition Simulation

**Purpose:** Validate system behavior during network issues

**Chaos Mesh Network Chaos:**
```yaml
# test/loadtest/network-chaos.yaml
apiVersion: chaos-mesh.org/v1alpha1
kind: NetworkChaos
metadata:
  name: network-partition
  namespace: quantumhpc-test
spec:
  action: partition
  mode: all
  selector:
    namespaces:
      - quantumhpc-system
  direction: to
  target:
    selector:
      namespaces:
        - quantumhpc-loadtest
  duration: "5m"
```

**Run Network Partition Test:**
```bash
# Install Chaos Mesh
kubectl apply -f https://raw.githubusercontent.com/chaos-mesh/chaos-mesh/master/manifests/crd.yaml

# Apply network chaos
kubectl apply -f test/loadtest/network-chaos.yaml

# Monitor system behavior
kubectl get pods -n quantumhpc-system -w
kubectl logs -f deployment/quantumhpc-controller -n quantumhpc-system

# Verify recovery after chaos
kubectl delete networkchaos network-partition -n quantumhpc-test
kubectl wait --for=condition=ready pod -l app=quantumhpc-controller -n quantumhpc-system --timeout=5m
```

---

## 5. Metrics Collection

### 5.1 Telemetry Setup

**Install Prometheus and Grafana:**
```bash
# Add Helm repos
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana https://grafana.github.io/helm-charts
helm repo update

# Install Prometheus
helm install prometheus prometheus-community/kube-prometheus-stack \
  --namespace monitoring \
  --create-namespace \
  --values test/metrics/prometheus-values.yaml

# Install Grafana dashboards
kubectl apply -f test/metrics/grafana-dashboards/
```

**Prometheus Configuration:**
```yaml
# test/metrics/prometheus-values.yaml
prometheus:
  prometheusSpec:
    retention: 30d
    retentionSize: 50GB
    resources:
      requests:
        cpu: 500m
        memory: 2Gi
      limits:
        cpu: 1000m
        memory: 4Gi
    serviceMonitorSelectorNilUsesHelmValues: false
    serviceMonitorSelector:
      matchLabels:
        release: prometheus

grafana:
  enabled: true
  adminPassword: admin
  persistence:
    enabled: true
    size: 10Gi

  # QuantumHPC dashboards
  dashboards:
    quantumhpc:
      enabled: true
      files:
        - dashboards/job-scheduling.json
        - dashboards/resource-utilization.json
        - dashboards/multi-cloud.json
        - dashboards/performance.json
```

### 5.2 Key Metrics to Capture

**System Metrics:**
```yaml
# test/metrics/recording-rules.yaml
groups:
  - name: quantumhpc_system
    interval: 30s
    rules:
      # Job scheduling metrics
      - record: job:submission_rate:5m
        expr: rate(quantumhpc_job_submissions_total[5m])

      - record: job:queue_time:p50
        expr: histogram_quantile(0.5, rate(quantumhpc_job_queue_duration_seconds_bucket[5m]))

      - record: job:queue_time:p95
        expr: histogram_quantile(0.95, rate(quantumhpc_job_queue_duration_seconds_bucket[5m]))

      - record: job:queue_time:p99
        expr: histogram_quantile(0.99, rate(quantumhpc_job_queue_duration_seconds_bucket[5m]))

      # Resource utilization
      - record: node:gpu_utilization:percent
        expr: avg(rate(nvidia_gpu_utilization_gpu[5m])) * 100

      - record: node:memory_utilization:percent
        expr: (1 - (node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)) * 100

      - record: pod:resource_usage_ratio
        expr: sum(container_memory_working_set_bytes{namespace="quantumhpc-test"}) / sum(kube_pod_container_resource_limits{namespace="quantumhpc-test", resource="memory"})
```

**Custom Metrics Exporter:**
```go
// pkg/metrics/exporter.go
package metrics

import (
    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promauto"
)

var (
    JobSubmissions = promauto.NewCounterVec(prometheus.CounterOpts{
        Name: "quantumhpc_job_submissions_total",
        Help: "Total number of job submissions",
    }, []string{"type", "scheduler"})

    JobQueueDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
        Name:    "quantumhpc_job_queue_duration_seconds",
        Help:    "Time jobs spend in queue",
        Buckets: prometheus.ExponentialBuckets(1, 2, 15),
    }, []string{"type"})

    JobExecutionDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
        Name:    "quantumhpc_job_execution_duration_seconds",
        Help:    "Job execution duration",
        Buckets: prometheus.ExponentialBuckets(10, 2, 15),
    }, []string{"type"})

    SchedulerDecisions = promauto.NewCounterVec(prometheus.CounterOpts{
        Name: "quantumhpc_scheduler_decisions_total",
        Help: "Total scheduler decisions",
    }, []string{"decision", "backend"})

    MultiCloudFailover = promauto.NewCounterVec(prometheus.CounterOpts{
        Name: "quantumhpc_multicloud_failover_total",
        Help: "Multi-cloud failover events",
    }, []string{"from_cluster", "to_cluster"})
)

func RecordJobSubmission(jobType, scheduler string) {
    JobSubmissions.WithLabelValues(jobType, scheduler).Inc()
}

func RecordJobQueueDuration(jobType string, duration float64) {
    JobQueueDuration.WithLabelValues(jobType).Observe(duration)
}
```

### 5.3 Bottleneck Identification

**Performance Analysis:**
```bash
#!/bin/bash
# test/metrics/analyze_bottlenecks.sh

echo "Analyzing system bottlenecks..."

# Check CPU pressure
echo "=== CPU Pressure ==="
kubectl top nodes | awk '{print $3}' | sort -n | tail -1
kubectl describe nodes | grep -A 5 "Allocated resources"

# Check memory pressure
echo "=== Memory Pressure ==="
kubectl top nodes | awk '{print $5}' | sort -n | tail -1

# Check GPU availability
echo "=== GPU Availability ==="
kubectl describe nodes | grep -A 5 "nvidia.com/gpu"

# Check scheduler queue
echo "=== Scheduler Queue ==="
kubectl get jobs -A -o json | jq '.items | map(select(.status.active == null)) | length'

# Check API server latency
echo "=== API Server Latency ==="
kubectl get --raw /metrics | grep ^apiserver_request_duration_seconds | grep quantile

# Check etcd performance
echo "=== Etcd Performance ==="
kubectl get --raw /metrics | grep ^etcd_request_duration_seconds | grep quantile

# Check network latency
echo "=== Network Latency ==="
kubectl exec -n quantumhpc-system deployment/quantumhpc-api -- ping -c 10 quantumhpc-controller.quantumhpc-system.svc.cluster.local
```

### 5.4 Issue Documentation

**Issue Tracking Template:**
```markdown
# Issue Report Template

## Issue ID: ISSUE-001
**Date:** 2025-01-15
**Severity:** High
**Status:** Open

### Description
[Brief description of the issue]

### Reproduction Steps
1. Step 1
2. Step 2
3. Step 3

### Expected Behavior
[What should happen]

### Actual Behavior
[What actually happened]

### Environment
- Cluster: EKS us-east-1
- Node Type: p3.8xlarge
- Kubernetes Version: 1.28
- QuantumHPC Version: v1.0.0

### Metrics
```
# Relevant metrics截图
```

### Logs
```
# Relevant logs
```

### Impact
- Users affected: X
- Jobs impacted: Y
- Duration: Z minutes

### Root Cause
[Analysis of root cause]

### Resolution
[Steps to resolve]

### Prevention
[How to prevent recurrence]
```

### 5.5 Performance Baselines

**Baseline Metrics:**
```yaml
# test/metrics/baselines.yaml
baseline:
  job_scheduling:
    queue_time_p50: 30s
    queue_time_p95: 120s
    queue_time_p99: 300s
    scheduling_latency: 100ms

  resource_utilization:
    cpu_utilization_target: 70%
    memory_utilization_target: 80%
    gpu_utilization_target: 85%

  throughput:
    jobs_per_minute: 100
    concurrent_jobs: 500
    max_cluster_size: 1000_nodes

  multi_cloud:
    failover_time: 300s
    sync_latency: 5s
    consistency_check: 60s

  api:
    request_latency_p50: 50ms
    request_latency_p95: 200ms
    request_latency_p99: 500ms
    requests_per_second: 1000
```

---

## 6. Execution Timeline

### Week 1: Cluster Setup
- Day 1-2: Local Kind cluster setup
- Day 3-4: Cloud cluster provisioning (EKS/GKE/AKS)
- Day 5: GPU configuration and verification

### Week 2: Basic Workload Testing
- Day 1-2: Small batch jobs (100 jobs)
- Day 3-4: GPU training jobs
- Day 5: Distributed training setup

### Week 3: Migration Validation
- Day 1-2: Symphony profile migration
- Day 3-4: Resource comparison
- Day 5: Output validation

### Week 4: Load Testing
- Day 1-2: 10,000 job submission test
- Day 3-4: Scheduler stress test
- Day 5: Multi-cloud failover test

### Week 5: Metrics and Analysis
- Day 1-2: Metrics collection setup
- Day 3-4: Bottleneck analysis
- Day 5: Performance baseline documentation

---

## 7. Success Criteria

### 7.1 Functional Requirements

| Requirement | Success Criteria | Status |
|-------------|------------------|--------|
| Job Scheduling | 95%+ jobs scheduled within SLA | ☐ |
| GPU Utilization | 80%+ GPU utilization under load | ☐ |
| Resource Management | No OOM kills, proper limits | ☐ |
| Migration | 100% profile compatibility | ☐ |
| Multi-Cloud | Failover < 5min | ☐ |
| API Performance | p99 latency < 500ms | ☐ |
| Throughput | 100+ jobs/minute | ☐ |
| Scalability | Support 10,000 concurrent jobs | ☐ |

### 7.2 Performance Requirements

| Metric | Target | Measured | Pass/Fail |
|--------|--------|----------|-----------|
| Job Queue Time (p50) | < 30s | ___ | ☐ |
| Job Queue Time (p95) | < 120s | ___ | ☐ |
| Job Queue Time (p99) | < 300s | ___ | ☐ |
| Scheduling Latency | < 100ms | ___ | ☐ |
| API Request Latency (p50) | < 50ms | ___ | ☐ |
| API Request Latency (p95) | < 200ms | ___ | ☐ |
| API Request Latency (p99) | < 500ms | ___ | ☐ |
| Multi-Cloud Failover | < 300s | ___ | ☐ |

### 7.3 Reliability Requirements

| Metric | Target | Measured | Pass/Fail |
|--------|--------|----------|-----------|
| System Uptime | 99.9% | ___% | ☐ |
| Job Success Rate | 99% | ___% | ☐ |
| Mean Time to Recovery | < 5min | ___ | ☐ |
| Data Consistency | 100% | ___% | ☐ |

### 7.4 Exit Criteria

The pilot program is considered successful when:

1. ✅ All functional requirements are met
2. ✅ 90%+ of performance requirements are met
3. ✅ All reliability requirements are met
4. ✅ No critical issues remain unresolved
5. ✅ Performance baselines are documented
6. ✅ Migration guide is validated
7. ✅ Operations runbook is complete

---

## Appendix A: Quick Start Commands

```bash
# Quick cluster setup (Kind)
kind create cluster --name quantumhpc-pilot --config test/kind-config.yaml

# Quick deployment
helm install quantumhpc deploy/helm/quantumhpc --values deploy/helm/quantumhpc/values-prod.yaml

# Quick test
kubectl apply -f test/scenarios/quick-test.yaml
kubectl wait --for=condition=complete job/quick-test --timeout=5m

# Quick metrics
kubectl top nodes
kubectl top pods -A
```

## Appendix B: Troubleshooting

**Common Issues:**
- GPU not detected: Check nvidia-device-plugin
- Jobs stuck pending: Check scheduler logs and resource availability
- High API latency: Check database connection pool
- Failover not working: Verify multi-cloud configuration

**Debug Commands:**
```bash
kubectl get events -A --sort-by='.lastTimestamp'
kubectl logs -f deployment/quantumhpc-controller -n quantumhpc-system
kubectl describe pod <pod-name>
kubectl get csr
```

---

*Document Version: 1.0*
*Last Updated: 2025-01-15*
*Maintained By: QuantumHPC Team*
