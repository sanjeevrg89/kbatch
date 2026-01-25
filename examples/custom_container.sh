#!/bin/bash
#SBATCH --job-name=custom-container
#SBATCH --nodes=2
#SBATCH --gres=gpu:4
#SBATCH --cpus-per-task=16
#SBATCH --mem=128G
#SBATCH --time=02:00:00
#SBATCH --partition=gpu-queue
#SBATCH --account=CUSTOM_TEAM
#SBATCH --output=logs/custom-container-%j.out
#SBATCH --error=logs/custom-container-%j.err

# Custom Container Example
# This example demonstrates how to use your own Docker container
# with QuantumHPC for specialized workloads

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "⚛️  Custom Container Example"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Job Configuration:"
echo "  Nodes:        ${SLURM_NNODES}"
echo "  GPUs/Node:    4"
echo "  Total GPUs:   $((SLURM_NNODES * 4))"
echo "  CPUs/Task:    ${SLURM_CPUS_PER_TASK}"
echo "  Container:    Custom PyTorch + CUDA + Apex"
echo ""

# Environment setup
export PYTHONUNBUFFERED=1
export NCCL_DEBUG=INFO

# Custom container image
# In production, push your container to ECR/ACR/GCR and reference it here
CUSTOM_IMAGE="${CUSTOM_IMAGE:-nvcr.io/nvidia/pytorch:24.01-py3}"

echo "Using container image: $CUSTOM_IMAGE"
echo ""

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Building Custom Container (Example)"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

cat > /tmp/Dockerfile.custom << 'DOCKERFILE'
# Custom Container Example for QuantumHPC
# Base: NVIDIA PyTorch NGC Container
FROM nvcr.io/nvidia/pytorch:24.01-py3

# Install additional dependencies
RUN pip install --no-cache-dir \
    transformers==4.36.0 \
    datasets==2.16.0 \
    accelerate==0.25.0 \
    wandb==0.16.2 \
    tensorboard==2.15.1 \
    ninja==1.11.1

# Install Apex for mixed precision training
RUN git clone https://github.com/NVIDIA/apex /tmp/apex && \
    cd /tmp/apex && \
    pip install -v --disable-pip-version-check --no-cache-dir \
        --no-build-isolation \
        --config-settings "--build-option=--cpp_ext" \
        --config-settings "--build-option=--cuda_ext" \
        ./ && \
    rm -rf /tmp/apex

# Install custom packages
COPY requirements.txt /tmp/
RUN pip install --no-cache-dir -r /tmp/requirements.txt || true

# Set working directory
WORKDIR /workspace

# Environment variables
ENV PYTORCH_CUDA_ALLOC_CONF=max_split_size_mb:512
ENV CUDA_DEVICE_ORDER=PCI_BUS_ID

# Default command
CMD ["/bin/bash"]
DOCKERFILE

echo "✓ Dockerfile created at /tmp/Dockerfile.custom"
echo ""

cat > /tmp/requirements.txt << 'REQUIREMENTS'
# Custom Python requirements
flash-attn==2.5.0
einops==0.7.0
triton==2.1.0
bitsandbytes==0.42.0
peft==0.7.1
trl==0.7.10
REQUIREMENTS

echo "✓ Requirements file created"
echo ""

echo "To build and push your custom container:"
echo ""
echo "  # Build locally"
echo "  docker build -t my-registry/quantum-pytorch:latest -f /tmp/Dockerfile.custom ."
echo ""
echo "  # Push to registry (ECR example)"
echo "  aws ecr get-login-password --region us-east-1 | docker login --username AWS --password-stdin 123456789.dkr.ecr.us-east-1.amazonaws.com"
echo "  docker tag my-registry/quantum-pytorch:latest 123456789.dkr.ecr.us-east-1.amazonaws.com/quantum-pytorch:latest"
echo "  docker push 123456789.dkr.ecr.us-east-1.amazonaws.com/quantum-pytorch:latest"
echo ""
echo "  # Then use in your job:"
echo "  export CUSTOM_IMAGE=123456789.dkr.ecr.us-east-1.amazonaws.com/quantum-pytorch:latest"
echo ""

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Training with Custom Container"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# Create training script that uses custom container features
cat > /tmp/train_custom.py << 'PYTHON_EOF'
#!/usr/bin/env python3
"""
Custom Container Training Example
Demonstrates using container-specific libraries and optimizations
"""

import torch
import torch.distributed as dist
from torch.nn.parallel import DistributedDataParallel as DDP
import os

# Check for Apex (custom container has it)
try:
    from apex import amp
    APEX_AVAILABLE = True
    print("✓ Apex available for mixed precision training")
except ImportError:
    APEX_AVAILABLE = False
    print("⚠️  Apex not available")

# Check for Flash Attention (custom container has it)
try:
    import flash_attn
    FLASH_ATTN_AVAILABLE = True
    print("✓ Flash Attention available")
except ImportError:
    FLASH_ATTN_AVAILABLE = False
    print("⚠️  Flash Attention not available")

def main():
    print("=" * 60)
    print("Custom Container Training")
    print("=" * 60)
    print("")

    # Initialize distributed
    dist.init_process_group(backend='nccl')

    rank = dist.get_rank()
    world_size = dist.get_world_size()
    local_rank = int(os.environ.get('LOCAL_RANK', 0))

    if rank == 0:
        print(f"Distributed Setup:")
        print(f"  World Size:  {world_size}")
        print(f"  Backend:     NCCL")

    # Set device
    device = torch.device(f'cuda:{local_rank}')
    torch.cuda.set_device(device)

    if rank == 0:
        print(f"\nGPU Info:")
        print(f"  Device:      {torch.cuda.get_device_name(device)}")
        print(f"  Memory:      {torch.cuda.get_device_properties(device).total_memory / 1e9:.1f} GB")
        print(f"  Compute Cap: {torch.cuda.get_device_capability(device)}")

    # Create model
    if rank == 0:
        print(f"\nModel Configuration:")
        print(f"  Architecture: GPT-2 Large")
        print(f"  Parameters:   ~774M")

    from transformers import GPT2Config, GPT2LMHeadModel

    config = GPT2Config(
        vocab_size=50257,
        n_positions=1024,
        n_embd=1280,
        n_layer=36,
        n_head=20,
    )

    model = GPT2LMHeadModel(config).to(device)

    # Wrap with DDP
    model = DDP(model, device_ids=[local_rank])

    if rank == 0:
        param_count = sum(p.numel() for p in model.parameters())
        print(f"  Total Params: {param_count / 1e6:.1f}M")

    # Optimizer
    optimizer = torch.optim.AdamW(model.parameters(), lr=1e-4)

    # Optional: Use Apex for mixed precision
    if APEX_AVAILABLE and rank == 0:
        print(f"\nUsing Apex O2 mixed precision")
        model, optimizer = amp.initialize(
            model, optimizer, opt_level="O2"
        )

    # Training loop (simplified)
    if rank == 0:
        print(f"\n" + "=" * 60)
        print("Starting Training")
        print("=" * 60)

    model.train()

    for step in range(100):  # 100 steps for demo
        # Dummy batch
        batch_size = 4
        seq_len = 512

        input_ids = torch.randint(0, 50257, (batch_size, seq_len)).to(device)
        labels = input_ids.clone()

        # Forward pass
        outputs = model(input_ids=input_ids, labels=labels)
        loss = outputs.loss

        # Backward pass
        optimizer.zero_grad()

        if APEX_AVAILABLE:
            with amp.scale_loss(loss, optimizer) as scaled_loss:
                scaled_loss.backward()
        else:
            loss.backward()

        optimizer.step()

        # Log progress
        if step % 20 == 0 and rank == 0:
            print(f"  Step {step:3d} | Loss: {loss.item():.4f}")

    if rank == 0:
        print(f"\n" + "=" * 60)
        print("✅ Training Complete!")
        print("=" * 60)
        print(f"\nContainer Features Used:")
        print(f"  • Apex Mixed Precision:  {'✓' if APEX_AVAILABLE else '✗'}")
        print(f"  • Flash Attention:       {'✓' if FLASH_ATTN_AVAILABLE else '✗'}")
        print(f"  • Custom Optimizations:  ✓")

    dist.destroy_process_group()

if __name__ == '__main__':
    main()
PYTHON_EOF

chmod +x /tmp/train_custom.py

echo "Running training with custom container features..."
echo ""

python3 /tmp/train_custom.py

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ Custom Container Example Complete!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Key Takeaways:"
echo "  ✓ Custom containers give you full control"
echo "  ✓ Install any library or optimization"
echo "  ✓ Pin exact versions for reproducibility"
echo "  ✓ Works seamlessly with QuantumHPC"
echo ""
echo "Best Practices:"
echo "  • Use official base images (NVIDIA NGC, etc.)"
echo "  • Layer your customizations on top"
echo "  • Push to private registry (ECR/ACR/GCR)"
echo "  • Tag with git commit SHA for versioning"
echo "  • Test locally before deploying"
echo ""
echo "Example registries:"
echo "  • AWS ECR:   123456789.dkr.ecr.us-east-1.amazonaws.com/my-image:tag"
echo "  • Azure ACR: myregistry.azurecr.io/my-image:tag"
echo "  • GCP GCR:   gcr.io/my-project/my-image:tag"
echo "  • Docker Hub: docker.io/myuser/my-image:tag"
echo ""
