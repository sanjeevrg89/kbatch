# KubeTorch Deep Dive - Advanced Concepts
## Primitives, Distributed Computing, and Design Philosophy

**Sources:**
- https://www.run.house/kubetorch/concepts/primitives
- https://www.run.house/kubetorch/concepts/distributed
- https://www.run.house/examples

**Date:** 2025-10-09

---

## 🎯 KubeTorch's Design Philosophy

### Core Insight: "Research to Production in One Interface"

KubeTorch eliminates the gap between:
- Local development → Kubernetes deployment
- Research code → Production code
- Single GPU → Multi-node distributed

**How?** Elegant Python primitives that scale seamlessly.

---

## 🧩 Primitives Deep Dive

### 1. Compute Primitive

**Purpose:** Define "where and how" code runs

**Key Features:**
```python
compute = kt.Compute(
    gpus=1,
    cpus=4,
    memory="12Gi",
    image=kt.Image(image_id="nvcr.io/nvidia/pytorch:23.10-py3")
)

# Add distributed training
compute_distributed = compute.distribute("pytorch", workers=4)
```

**What Makes This Special:**
- **Composable**: Start simple, add complexity
- **Declarative**: Describe what you want, not how
- **Reusable**: Define once, use everywhere

### 2. Image Primitive

**Purpose:** Customize container environment

**Powerful Methods:**
```python
image = kt.Image(image_id="nvcr.io/nvidia/pytorch:23.10-py3")
    .pip_install(["transformers", "datasets", "accelerate"])
    .set_env_vars({"NCCL_DEBUG": "INFO"})
    .sync_package("my_training_lib")  # Sync local code
    .run_bash("apt-get update && apt-get install -y libopenmpi-dev")
```

**What Makes This Special:**
- **Chainable**: Builder pattern for readability
- **Incremental**: Add dependencies as needed
- **Fast**: Only rebuilds changed layers

### 3. Module Primitive (Function/Class Wrapper)

**Purpose:** Make local code remotely executable

**Function Example:**
```python
@kt.fn
def train_model(epochs=10, lr=0.001):
    # Your training code here
    model = create_model()
    for epoch in range(epochs):
        train_epoch(model, lr)
    return model

# Run locally
model = train_model(epochs=5)

# Run remotely (same code!)
remote_train = train_model.to(compute)
model = remote_train(epochs=5)
```

**Class Example:**
```python
@kt.cls
class ModelTrainer:
    def __init__(self, model_name):
        self.model = load_model(model_name)

    def train(self, data):
        # Training logic
        return results

# Local instantiation
trainer = ModelTrainer("resnet50")

# Remote instantiation
remote_trainer = ModelTrainer("resnet50").to(compute)
remote_trainer.train(data)  # Runs on Kubernetes!
```

**What Makes This Special:**
- **Zero changes**: Same code, local or remote
- **Auto-sync**: Code changes propagate instantly
- **Stateful**: Remote objects maintain state

---

## 🌐 Distributed Computing Patterns

### One-Liner Distributed Training

**PyTorch DDP:**
```python
compute = kt.Compute(gpus=1).distribute("pytorch", workers=4)

@kt.fn
def train_ddp():
    # Process group initialized automatically!
    import torch.distributed as dist
    world_size = dist.get_world_size()
    rank = dist.get_rank()

    model = MyModel().to(rank)
    model = DDP(model, device_ids=[rank])
    # Training logic...

remote_train = train_ddp.to(compute)
remote_train()  # Runs on 4 GPUs automatically!
```

**Key Insight:** KubeTorch handles:
- Process group initialization
- Inter-pod communication
- Environment variables (MASTER_ADDR, RANK, etc.)
- Headless service for coordination

### Multi-Framework Support

**Ray Cluster:**
```python
compute = kt.Compute(gpus=1).distribute("ray", workers=8)

@kt.fn
def train_with_ray():
    import ray
    # Ray cluster initialized automatically!
    @ray.remote(num_gpus=1)
    def train_worker():
        # Training logic
        pass

    futures = [train_worker.remote() for _ in range(8)]
    results = ray.get(futures)
    return results
```

**JAX Distributed:**
```python
compute = kt.Compute(gpus=1).distribute("jax", workers=4)

@kt.fn
def train_jax():
    import jax
    # JAX coordinator set up automatically!
    # Use jax.pmap for parallel training
```

**What Makes This Special:**
- **Framework-agnostic**: Same pattern, different frameworks
- **Automatic setup**: No manual coordinator config
- **Efficient**: Tree-based communication for scaling

---

## 💡 Brilliant Design Patterns

### Pattern 1: Heterogeneous Compute

**Problem:** Different components need different resources

**KubeTorch Solution:**
```python
# Preprocessor needs CPU
preprocess_compute = kt.Compute(cpus=8, memory="32Gi")

@kt.fn
def preprocess_data(raw_data):
    # CPU-intensive preprocessing
    return processed_data

# Trainer needs GPU
train_compute = kt.Compute(gpus=8).distribute("pytorch", workers=4)

@kt.fn
def train_model(data):
    # GPU training
    return model

# Inference needs different GPU type
inference_compute = kt.Compute(gpus=1, gpu_type="t4")

@kt.fn
def serve_model(model):
    # Inference serving
    pass

# Compose pipeline
preprocessor = preprocess_data.to(preprocess_compute)
trainer = train_model.to(train_compute)
server = serve_model.to(inference_compute)

# Run pipeline
processed = preprocessor(raw_data)
model = trainer(processed)
server(model)
```

**Why This Is Brilliant:**
- Each function gets optimal resources
- No over-provisioning
- Clear separation of concerns

### Pattern 2: Fast Iteration (Hot Reloading)

**Problem:** Code changes require full redeploy (5-10 minutes)

**KubeTorch Solution:**
```python
compute = kt.Compute(gpus=1)

@kt.fn
def train_model():
    from my_module import train_fn  # Import inside function
    return train_fn()

remote_train = train_model.to(compute)

# First run: Full deploy (2 minutes)
remote_train()

# Edit my_module.py locally
# Second run: Only sync changed files (1-2 seconds!)
remote_train()
```

**How It Works:**
1. Watch for file changes
2. rsync changed files to remote pod
3. Reload Python modules
4. Re-run function (no container restart!)

**Why This Is Brilliant:**
- 100x faster iteration
- Keep pod warm (no provisioning delay)
- Maintain state between runs

### Pattern 3: Unified Local/Remote Development

**Problem:** Different code paths for local vs remote

**KubeTorch Solution:**
```python
@kt.fn
def train_model(data, epochs=10):
    # Your training code
    model = create_model()
    for epoch in range(epochs):
        train_epoch(model, data)
    return model

# Local development (fast iteration)
model = train_model(small_data, epochs=1)

# Remote execution (same code!)
compute = kt.Compute(gpus=8).distribute("pytorch", workers=4)
remote_train = train_model.to(compute)
model = remote_train(full_data, epochs=100)
```

**Why This Is Brilliant:**
- Zero code duplication
- Test locally, scale remotely
- Reproducible results

---

## 🚀 Example Workflows

### Workflow 1: Hyperparameter Tuning

```python
compute = kt.Compute(gpus=1)

@kt.fn
def train_with_hparams(lr, batch_size):
    model = train_model(lr=lr, batch_size=batch_size)
    return evaluate(model)

# Run multiple trials in parallel
remote_train = train_with_hparams.to(compute)

results = []
for lr in [0.001, 0.01, 0.1]:
    for bs in [32, 64, 128]:
        result = remote_train(lr=lr, batch_size=bs)  # Async
        results.append(result)
```

### Workflow 2: Reinforcement Learning

```python
# Trainer needs GPU
train_compute = kt.Compute(gpus=4).distribute("ray", workers=8)

# Evaluator needs CPU (many parallel envs)
eval_compute = kt.Compute(cpus=32)

@kt.fn
def train_policy():
    import ray
    policy = PPOPolicy()
    for iteration in range(1000):
        policy.train()
    return policy

@kt.fn
def evaluate_policy(policy):
    # Run evaluation in parallel environments
    return results

trainer = train_policy.to(train_compute)
evaluator = evaluate_policy.to(eval_compute)

# Train and evaluate in parallel
policy = trainer()
eval_results = evaluator(policy)
```

### Workflow 3: Large-Scale Inference

```python
# Inference server
serve_compute = kt.Compute(gpus=1, gpu_type="t4")

@kt.cls
class vLLMServer:
    def __init__(self, model_name):
        from vllm import LLM
        self.llm = LLM(model_name)

    def generate(self, prompts):
        return self.llm.generate(prompts)

# Deploy server
server = vLLMServer("meta-llama/Llama-2-7b").to(serve_compute)

# Use from anywhere
prompts = ["Tell me about AI", "What is ML?"]
responses = server.generate(prompts)
```

---

## 🎓 Key Learnings for QuantumHPC

### 1. **Primitives Over Complex APIs**

❌ Bad (too much boilerplate):
```python
job_spec = JobSpec(
    image=ImageSpec(
        base_image="pytorch:latest",
        pip_packages=["transformers"],
        env_vars={"CUDA_VISIBLE_DEVICES": "0"}
    ),
    resources=ResourceSpec(
        cpu_request="4",
        memory_request="16Gi",
        gpu_count=1
    ),
    distributed=DistributedSpec(
        framework="pytorch",
        workers=4,
        backend="nccl"
    )
)
```

✅ Good (composable primitives):
```python
compute = quantum.Compute(cpus=4, memory="16Gi", gpus=1)
    .image("pytorch:latest")
    .pip_install(["transformers"])
    .distribute("pytorch", workers=4)
```

### 2. **Function Decoration Over Job Submission**

❌ Bad (explicit job submission):
```python
quantum.submit(
    script="train.py",
    args=["--epochs", "10", "--lr", "0.001"]
)
```

✅ Good (function decoration):
```python
@quantum.fn
def train(epochs=10, lr=0.001):
    # Training code
    pass

# Local or remote, same code
train(epochs=10)  # Local
train.to(compute)(epochs=10)  # Remote
```

### 3. **Heterogeneous Compute for Components**

✅ Each component gets optimal resources:
```python
# Preprocessing: CPU-heavy
preprocess = quantum.fn(preprocess_data).to(
    quantum.Compute(cpus=32, memory="128Gi")
)

# Training: GPU-heavy
train = quantum.fn(train_model).to(
    quantum.Compute(gpus=8).distribute("pytorch", workers=4)
)

# Inference: Cheap GPU
serve = quantum.fn(serve_model).to(
    quantum.Compute(gpus=1, gpu_type="t4")
)
```

### 4. **Auto-Sync for Fast Iteration**

```python
@quantum.fn
def train():
    from my_training_lib import train_fn
    return train_fn()

remote = train.to(compute)
remote()  # First run: 2 minutes (provision + deploy)

# Edit my_training_lib.py
remote()  # Second run: 2 seconds (rsync + reload)!
```

---

## 🔥 What QuantumHPC Should Build

### Priority 1: Primitive-Based API (High Impact)

```python
import quantum

# Compute primitive
compute = quantum.Compute(
    gpus=8,
    gpu_type="h100",
    cpus=96,
    memory="512Gi",
    cloud="auto"  # QuantumHPC unique feature!
).image("nvcr.io/nvidia/pytorch:23.10-py3")
 .pip_install(["transformers", "datasets"])
 .distribute("pytorch", workers=4)

# Function decoration
@quantum.fn
def train_model(epochs=10):
    import torch.distributed as dist
    # Process group initialized automatically
    model = create_model()
    model = DDP(model)
    train(model, epochs)
    return model

# Local execution
model = train_model(epochs=1)

# Remote execution (same code!)
remote_train = train_model.to(compute)
model = remote_train(epochs=100)
```

### Priority 2: Hot Reloading / Dev Mode

```python
compute = quantum.Compute(gpus=1).dev_mode()  # Keep warm

@quantum.fn
def train():
    from my_lib import train_fn
    return train_fn()

remote = train.to(compute)

# First run: Full deploy
remote()

# Edit my_lib.py
# Second run: 2-second rsync!
remote()
```

### Priority 3: Heterogeneous Pipeline

```python
# Define different compute for each stage
preprocess_compute = quantum.Compute(cpus=32, memory="128Gi")
train_compute = quantum.Compute(gpus=8, gpu_type="h100").distribute("pytorch", workers=4)
inference_compute = quantum.Compute(gpus=1, gpu_type="t4")

@quantum.fn
def preprocess(data):
    return clean_data(data)

@quantum.fn
def train(data):
    return train_model(data)

@quantum.fn
def serve(model):
    return deploy_model(model)

# Build pipeline
pipeline = quantum.Pipeline([
    preprocess.to(preprocess_compute),
    train.to(train_compute),
    serve.to(inference_compute)
])

# Run end-to-end
pipeline.run(raw_data)
```

### Priority 4: Stateful Remote Objects (Classes)

```python
@quantum.cls
class ModelTrainer:
    def __init__(self, model_name):
        self.model = load_model(model_name)
        self.optimizer = create_optimizer()

    def train_epoch(self, data):
        loss = train_step(self.model, data)
        return loss

    def evaluate(self):
        return eval_model(self.model)

# Remote instantiation
compute = quantum.Compute(gpus=8).distribute("pytorch", workers=4)
trainer = ModelTrainer("resnet50").to(compute)

# Call methods on remote object
for epoch in range(10):
    loss = trainer.train_epoch(data)
    if epoch % 2 == 0:
        acc = trainer.evaluate()
        print(f"Epoch {epoch}: loss={loss}, acc={acc}")
```

---

## 🎯 QuantumHPC Unique Value Add

While adopting KubeTorch patterns, we maintain our unique advantages:

### Multi-Cloud Intelligence
```python
compute = quantum.Compute(gpus=8, gpu_type="h100", cloud="auto")
# Automatically routes to AWS/GCP/Azure based on:
# - Availability (40%)
# - Cost (30%)
# - Queue depth (20%)
# - Preference (10%)

@quantum.fn
def train():
    pass

remote = train.to(compute)
# Runs on optimal cloud, user doesn't care where!
```

### TPU Support
```python
compute = quantum.Compute(tpus=256, tpu_version="v5p")
# Auto-routes to GCP (only provider with TPUs)

@quantum.fn
def train_with_tpu():
    import jax
    # JAX + TPU training
    pass
```

### Cost Tracking
```python
@quantum.fn
def train():
    pass

remote = train.to(compute)
job = remote()  # Returns Job object

# Real-time cost tracking
cost = job.cost()
print(f"Actual: ${cost.actual:.2f}")
print(f"Billed: ${cost.billed:.2f}")
print(f"Margin: ${cost.margin:.2f}")
```

### HPC Compatibility
```python
# Existing Slurm script
quantum.submit(script="train.sbatch")

# Or use primitives
@quantum.fn
def train():
    pass

# Both work! Zero migration.
```

---

## 📈 Expected Impact

### Developer Experience
- **Before:** Complex YAML, manual Kubernetes setup
- **After:** Pythonic primitives, seamless local→remote
- **Improvement:** 10x faster development

### Iteration Speed
- **Before:** 5-10 minutes per code change
- **After:** 2-3 seconds with hot reload
- **Improvement:** 100x faster iteration

### Resource Efficiency
- **Before:** Over-provision to be safe
- **After:** Right-size each component
- **Improvement:** 30-40% cost savings

### Production Readiness
- **Before:** Rewrite for production
- **After:** Same code, local to production
- **Improvement:** Zero rewrite needed

---

## 🚀 Implementation Roadmap

### Week 1: Primitive API
- [ ] `quantum.Compute` primitive
- [ ] `quantum.Image` builder
- [ ] `@quantum.fn` decorator
- [ ] `.to(compute)` execution

### Week 2: Distributed Support
- [ ] `.distribute("pytorch", workers=N)`
- [ ] `.distribute("ray", workers=N)`
- [ ] Auto process group init
- [ ] Inter-pod communication

### Week 3: Hot Reloading
- [ ] `.dev_mode()` for warm pods
- [ ] File watching and rsync
- [ ] Module reloading
- [ ] 2-second iteration

### Week 4: Advanced Features
- [ ] `@quantum.cls` for stateful objects
- [ ] `quantum.Pipeline` for composition
- [ ] Heterogeneous compute per component
- [ ] Production hardening

---

## 🎉 Final Thoughts

KubeTorch has **world-class API design**. Their primitives-based approach is elegant, intuitive, and scales seamlessly.

**QuantumHPC Strategy:**
1. ✅ Adopt their primitives API (Compute, Image, Module)
2. ✅ Adopt their distributed patterns (one-liner DDP)
3. ✅ Adopt their hot reloading (2-second iteration)
4. ✅ Keep our multi-cloud intelligence (unique!)
5. ✅ Keep our cost tracking (unique!)
6. ✅ Keep our HPC compatibility (unique!)

**Result: Best of both worlds** 🚀
- KubeTorch's developer experience
- QuantumHPC's multi-cloud power

**Ready to build the world's best ML/HPC platform.**
