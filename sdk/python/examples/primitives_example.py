"""
QuantumHPC Primitives API Examples
KubeTorch-inspired elegant API for ML/HPC workloads
"""

import quantum

# ==============================================================================
# Example 1: Simple Function Execution
# ==============================================================================

@quantum.fn
def train_model(epochs=10, lr=0.001):
    """Simple training function"""
    print(f"Training for {epochs} epochs with lr={lr}")

    # Your training code here
    import torch
    model = torch.nn.Linear(10, 1)
    optimizer = torch.optim.Adam(model.parameters(), lr=lr)

    for epoch in range(epochs):
        # Training loop
        loss = torch.rand(1)  # Simulated loss
        print(f"Epoch {epoch+1}/{epochs}, Loss: {loss.item():.4f}")

    return model

# Local execution (for testing)
print("=" * 80)
print("Example 1: Local Execution")
print("=" * 80)
model = train_model(epochs=3)
print(f"Trained model: {model}")

# Remote execution on 8x H100 GPUs
print("\n" + "=" * 80)
print("Example 1: Remote Execution")
print("=" * 80)
compute = quantum.h100(count=8, cpus=96, memory="512Gi")
remote_train = train_model.to(compute)
print(f"Remote function: {remote_train}")
# model = remote_train(epochs=100)  # Runs on Kubernetes!


# ==============================================================================
# Example 2: Distributed Training with PyTorch
# ==============================================================================

@quantum.fn
def train_distributed():
    """Distributed training with PyTorch DDP"""
    import torch
    import torch.distributed as dist

    # Process group initialized automatically by QuantumHPC!
    rank = dist.get_rank()
    world_size = dist.get_world_size()

    print(f"Process {rank}/{world_size} starting training")

    # Your distributed training code
    model = torch.nn.Linear(10, 1).to(rank)
    from torch.nn.parallel import DistributedDataParallel as DDP
    model = DDP(model, device_ids=[rank])

    # Training loop...
    for epoch in range(10):
        print(f"Rank {rank}: Epoch {epoch+1}/10")

    return "training_complete"

print("\n" + "=" * 80)
print("Example 2: Distributed Training")
print("=" * 80)

# Distributed compute: 4 workers, each with 8 GPUs
compute = (
    quantum.Compute(gpus=8, gpu_type="h100", cpus=96, memory="512Gi")
    .image("nvcr.io/nvidia/pytorch:23.10-py3")
    .pip_install(["transformers", "datasets", "accelerate"])
    .set_env_vars({"NCCL_DEBUG": "INFO"})
    .distribute("pytorch", workers=4)
)

print(f"Compute config: {compute}")
remote_train = train_distributed.to(compute)
# result = remote_train()  # Runs on 4 nodes x 8 GPUs = 32 GPUs!


# ==============================================================================
# Example 3: Stateful Class (Remote Object)
# ==============================================================================

@quantum.cls
class ModelTrainer:
    """Stateful trainer that maintains model state"""

    def __init__(self, model_name, learning_rate=0.001):
        print(f"Initializing trainer with {model_name}")
        import torch
        self.model_name = model_name
        self.learning_rate = learning_rate
        self.model = torch.nn.Linear(100, 10)  # Simulated model
        self.optimizer = torch.optim.Adam(self.model.parameters(), lr=learning_rate)
        self.epoch = 0

    def train_epoch(self, batch_size=32):
        """Train one epoch"""
        self.epoch += 1
        loss = 0.1 / self.epoch  # Simulated decreasing loss
        print(f"{self.model_name} - Epoch {self.epoch}: loss={loss:.4f}")
        return loss

    def evaluate(self):
        """Evaluate model"""
        accuracy = 0.9 + (0.1 * self.epoch / 100)  # Simulated improving accuracy
        print(f"{self.model_name} - Evaluation: accuracy={accuracy:.4f}")
        return accuracy

    def save_checkpoint(self, path):
        """Save model checkpoint"""
        print(f"Saving checkpoint to {path}")
        return f"{path}/checkpoint_epoch_{self.epoch}.pt"

print("\n" + "=" * 80)
print("Example 3: Stateful Remote Object")
print("=" * 80)

# Local instantiation (for testing)
trainer = ModelTrainer("resnet50", learning_rate=0.001)
trainer.train_epoch()
trainer.train_epoch()
acc = trainer.evaluate()
print(f"Final accuracy: {acc:.4f}")

# Remote instantiation
compute = quantum.a100(count=8).distribute("pytorch", workers=4)
RemoteTrainer = ModelTrainer.to(compute)
# remote_trainer = RemoteTrainer("resnet50", learning_rate=0.001)
# for epoch in range(10):
#     loss = remote_trainer.train_epoch()
#     if epoch % 2 == 0:
#         acc = remote_trainer.evaluate()
#     checkpoint = remote_trainer.save_checkpoint(f"s3://my-bucket/checkpoints")


# ==============================================================================
# Example 4: Heterogeneous Compute Pipeline
# ==============================================================================

@quantum.fn
def preprocess_data(data_path):
    """CPU-intensive preprocessing"""
    print(f"Preprocessing data from {data_path}")
    # Simulate preprocessing
    return {"features": "preprocessed_features", "labels": "labels"}

@quantum.fn
def train_model_gpu(data):
    """GPU training"""
    print(f"Training model on GPU with data: {data}")
    return "trained_model"

@quantum.fn
def deploy_model(model):
    """Deploy to inference server"""
    print(f"Deploying model: {model}")
    return "deployed_successfully"

print("\n" + "=" * 80)
print("Example 4: Heterogeneous Pipeline")
print("=" * 80)

# Different compute for each stage
preprocess_compute = quantum.Compute(cpus=32, memory="128Gi")  # CPU-only
train_compute = quantum.h100(count=8).distribute("pytorch", workers=4)  # Training
deploy_compute = quantum.t4(count=1)  # Inference

# Build pipeline
preprocessor = preprocess_data.to(preprocess_compute)
trainer = train_model_gpu.to(train_compute)
deployer = deploy_model.to(deploy_compute)

print(f"Preprocessor: {preprocessor}")
print(f"Trainer: {trainer}")
print(f"Deployer: {deployer}")

# Run pipeline
# data = preprocessor("quantum://datasets/imagenet")
# model = trainer(data)
# result = deployer(model)


# ==============================================================================
# Example 5: Multi-Cloud with Intelligent Routing
# ==============================================================================

@quantum.fn
def train_with_routing():
    """Training with automatic cloud selection"""
    import torch
    print("Training started - QuantumHPC selected optimal cloud!")
    # Training code...
    return "model"

print("\n" + "=" * 80)
print("Example 5: Multi-Cloud Intelligent Routing")
print("=" * 80)

# Auto-routing across AWS, GCP, Azure
compute = (
    quantum.Compute(
        gpus=8,
        gpu_type="h100",
        cloud="auto"  # QuantumHPC chooses best cloud!
    )
    .distribute("pytorch", workers=4)
)

print(f"Compute (auto-routing): {compute}")
remote_train = train_with_routing.to(compute)
# job = remote_train()
# print(f"Routed to: {job.cloud}")
# print(f"Instance: {job.instance_type}")
# print(f"Routing score: {job.routing_score}")


# ==============================================================================
# Example 6: TPU Training on GCP
# ==============================================================================

@quantum.fn
def train_with_tpu():
    """Training on Google TPUs"""
    import jax
    print("Training on TPU with JAX!")
    # JAX + TPU training code...
    return "model"

print("\n" + "=" * 80)
print("Example 6: TPU Training")
print("=" * 80)

# TPU compute (auto-routes to GCP)
compute = (
    quantum.tpu(count=256, version="v5p")  # 256 TPU cores
    .distribute("jax", workers=32)
)

print(f"TPU compute: {compute}")
remote_train = train_with_tpu.to(compute)
# model = remote_train()


# ==============================================================================
# Example 7: AWS Inferentia for Cost-Effective Inference
# ==============================================================================

@quantum.fn
def serve_with_inferentia(model_name):
    """Inference on AWS Inferentia"""
    print(f"Serving {model_name} on Inferentia (70% cheaper than GPU!)")
    # Inference code...
    return "inference_server"

print("\n" + "=" * 80)
print("Example 7: AWS Inferentia Inference")
print("=" * 80)

# Inferentia compute
compute = quantum.inferentia(count=12, generation="inf2")

print(f"Inferentia compute: {compute}")
remote_serve = serve_with_inferentia.to(compute)
# server = remote_serve("meta-llama/Llama-2-7b")


# ==============================================================================
# Example 8: Real-time Monitoring and Cost Tracking
# ==============================================================================

@quantum.fn
def train_with_monitoring():
    """Training with real-time monitoring"""
    import torch
    import time

    model = torch.nn.Linear(1000, 100)
    optimizer = torch.optim.Adam(model.parameters())

    for epoch in range(100):
        # Training step
        loss = torch.rand(1)
        print(f"Epoch {epoch+1}: loss={loss.item():.4f}")
        time.sleep(0.1)

    return model

print("\n" + "=" * 80)
print("Example 8: Monitoring and Cost Tracking")
print("=" * 80)

compute = quantum.h100(count=8)
remote_train = train_with_monitoring.to(compute)

# In a real scenario:
# job = remote_train()
#
# # Monitor in real-time
# for line in job.logs(follow=True):
#     print(line, end='')
#
# # Get metrics
# metrics = job.metrics()
# print(f"GPU Utilization: {metrics.gpu_util}%")
# print(f"Throughput: {metrics.samples_per_sec} samples/sec")
#
# # Get cost
# cost = job.cost()
# print(f"Current cost: ${cost.billed:.2f}")
# print(f"Margin: ${cost.margin:.2f}")


print("\n" + "=" * 80)
print("All Examples Complete!")
print("=" * 80)
print("\nKey Takeaways:")
print("1. @quantum.fn makes functions remotely executable")
print("2. @quantum.cls makes classes remotely instantiable")
print("3. .to(compute) sends code to specified compute")
print("4. Same code works locally and remotely!")
print("5. QuantumHPC handles multi-cloud routing, TPUs, and cost tracking")
