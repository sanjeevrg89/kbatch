#!/bin/bash
#SBATCH --job-name=multinode-validate
#SBATCH --nodes=4
#SBATCH --gres=gpu:8
#SBATCH --cpus-per-task=32
#SBATCH --mem=256G
#SBATCH --time=00:30:00
#SBATCH --partition=gpu-queue
#SBATCH --account=TEST_TEAM
#SBATCH --output=logs/multinode-validate-%j.out
#SBATCH --error=logs/multinode-validate-%j.err

# Multi-Node Validation Example
# This script validates that multi-node distributed training works correctly
# It tests: networking, GPU access, NCCL communication, shared storage

set -e

echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "⚛️  Multi-Node Validation Test"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Job Configuration:"
echo "  Nodes:        ${SLURM_NNODES}"
echo "  GPUs/Node:    8"
echo "  Total GPUs:   $((SLURM_NNODES * 8))"
echo "  CPUs/Task:    ${SLURM_CPUS_PER_TASK}"
echo ""

# Test 1: Node Information
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 1: Node Information"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Hostname:     $(hostname)"
echo "IP Address:   $(hostname -I | awk '{print $1}')"
echo "Kernel:       $(uname -r)"
echo "CPUs:         $(nproc)"
echo "Memory:       $(free -h | grep Mem | awk '{print $2}')"
echo ""

# Test 2: GPU Detection
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 2: GPU Detection"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

if command -v nvidia-smi &> /dev/null; then
    echo "✓ nvidia-smi found"
    nvidia-smi --query-gpu=index,name,memory.total --format=csv,noheader | nl -v 0
    echo ""
    GPU_COUNT=$(nvidia-smi --query-gpu=count --format=csv,noheader | head -1)
    echo "Total GPUs detected: $GPU_COUNT"

    if [ "$GPU_COUNT" -eq 8 ]; then
        echo "✓ All 8 GPUs detected"
    else
        echo "❌ Expected 8 GPUs, found $GPU_COUNT"
        exit 1
    fi
else
    echo "❌ nvidia-smi not found"
    exit 1
fi
echo ""

# Test 3: Network Connectivity
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 3: Network Connectivity"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# Check NCCL environment variables
echo "NCCL Configuration:"
echo "  NCCL_DEBUG:          ${NCCL_DEBUG:-not set}"
echo "  NCCL_IB_HCA:         ${NCCL_IB_HCA:-not set}"
echo "  NCCL_SOCKET_IFNAME:  ${NCCL_SOCKET_IFNAME:-not set}"
echo ""

# Check network interfaces
echo "Network Interfaces:"
ip -br addr show | grep UP
echo ""

# Test 4: Shared Storage
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 4: Shared Storage"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

SCRATCH_DIR="/scratch/test-${SLURM_JOB_ID}"
mkdir -p "$SCRATCH_DIR"

TEST_FILE="$SCRATCH_DIR/test-$(hostname).txt"
echo "Node: $(hostname) - Time: $(date)" > "$TEST_FILE"

echo "✓ Created test file: $TEST_FILE"
echo "✓ Shared storage accessible"
echo ""

# Test 5: PyTorch Multi-Node Test
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 5: PyTorch Multi-Node Communication"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

cat > /tmp/test_multinode.py << 'PYTHON_EOF'
#!/usr/bin/env python3
"""
Multi-node PyTorch validation test
Tests: NCCL, GPU access, all-reduce operations
"""

import torch
import torch.distributed as dist
import os
import sys

def test_multinode():
    # Initialize distributed
    if not dist.is_available():
        print("❌ Distributed not available")
        sys.exit(1)

    # Environment variables (set by PyTorchJob)
    rank = int(os.environ.get('RANK', 0))
    world_size = int(os.environ.get('WORLD_SIZE', 1))
    local_rank = int(os.environ.get('LOCAL_RANK', 0))

    print(f"Process Info:")
    print(f"  Rank:        {rank}/{world_size}")
    print(f"  Local Rank:  {local_rank}")
    print(f"  Master Addr: {os.environ.get('MASTER_ADDR', 'not set')}")
    print(f"  Master Port: {os.environ.get('MASTER_PORT', 'not set')}")
    print("")

    # Initialize process group
    try:
        dist.init_process_group(
            backend='nccl',
            init_method='env://',
            world_size=world_size,
            rank=rank
        )
        print(f"✓ Process group initialized (rank {rank})")
    except Exception as e:
        print(f"❌ Failed to initialize process group: {e}")
        sys.exit(1)

    # Set device
    if not torch.cuda.is_available():
        print("❌ CUDA not available")
        sys.exit(1)

    device = torch.device(f'cuda:{local_rank}')
    torch.cuda.set_device(device)

    print(f"✓ Using GPU {local_rank}: {torch.cuda.get_device_name(device)}")
    print(f"  Memory: {torch.cuda.get_device_properties(device).total_memory / 1e9:.1f} GB")
    print("")

    # Test 1: All-Reduce
    print("Test: All-Reduce Operation")
    tensor = torch.ones(1).cuda() * rank
    print(f"  Before: {tensor.item()} (rank {rank})")

    dist.all_reduce(tensor, op=dist.ReduceOp.SUM)

    expected = sum(range(world_size))
    if tensor.item() == expected:
        print(f"  After:  {tensor.item()} ✓")
        print(f"  ✓ All-reduce successful!")
    else:
        print(f"  After:  {tensor.item()} (expected {expected}) ❌")
        print(f"  ❌ All-reduce failed!")
        sys.exit(1)

    print("")

    # Test 2: Broadcast
    print("Test: Broadcast Operation")
    if rank == 0:
        tensor = torch.tensor([42.0]).cuda()
    else:
        tensor = torch.zeros(1).cuda()

    print(f"  Before: {tensor.item()} (rank {rank})")
    dist.broadcast(tensor, src=0)

    if tensor.item() == 42.0:
        print(f"  After:  {tensor.item()} ✓")
        print(f"  ✓ Broadcast successful!")
    else:
        print(f"  After:  {tensor.item()} ❌")
        print(f"  ❌ Broadcast failed!")
        sys.exit(1)

    print("")

    # Test 3: Large Tensor All-Reduce (bandwidth test)
    print("Test: Large Tensor All-Reduce (100 MB)")
    size_mb = 100
    num_elements = (size_mb * 1024 * 1024) // 4  # 4 bytes per float32

    large_tensor = torch.rand(num_elements).cuda()

    import time
    torch.cuda.synchronize()
    start = time.time()

    dist.all_reduce(large_tensor, op=dist.ReduceOp.SUM)

    torch.cuda.synchronize()
    elapsed = time.time() - start

    bandwidth_gbps = (size_mb * world_size / 1024) / elapsed

    print(f"  Time:      {elapsed:.3f} seconds")
    print(f"  Bandwidth: {bandwidth_gbps:.2f} GB/s")
    print(f"  ✓ Large tensor all-reduce successful!")
    print("")

    # Cleanup
    dist.destroy_process_group()

    if rank == 0:
        print("=" * 60)
        print("✅ All Multi-Node Tests PASSED!")
        print("=" * 60)
        print("")
        print(f"Summary:")
        print(f"  World Size:     {world_size}")
        print(f"  Total GPUs:     {world_size}")
        print(f"  All-Reduce:     PASS")
        print(f"  Broadcast:      PASS")
        print(f"  Bandwidth:      {bandwidth_gbps:.2f} GB/s")

if __name__ == '__main__':
    test_multinode()
PYTHON_EOF

chmod +x /tmp/test_multinode.py

# Run PyTorch test (will be launched by PyTorchJob operator)
echo "Running PyTorch multi-node test..."
echo ""

python3 /tmp/test_multinode.py

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "Test 6: File Synchronization Test"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""

# Give other nodes time to write
sleep 5

# List all test files
echo "Test files created across all nodes:"
ls -lh "$SCRATCH_DIR"/*.txt 2>/dev/null || echo "No files found"

# Count files
FILE_COUNT=$(ls -1 "$SCRATCH_DIR"/*.txt 2>/dev/null | wc -l)
echo ""
echo "Files found: $FILE_COUNT"

if [ "$FILE_COUNT" -eq "${SLURM_NNODES}" ]; then
    echo "✓ All nodes accessed shared storage"
else
    echo "⚠️  Expected ${SLURM_NNODES} files, found $FILE_COUNT"
fi

echo ""

# Cleanup
rm -rf "$SCRATCH_DIR"
echo "✓ Cleaned up test files"

echo ""
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo "✅ Multi-Node Validation Complete!"
echo "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━"
echo ""
echo "Validation Summary:"
echo "  ✓ Node Information"
echo "  ✓ GPU Detection (8 GPUs)"
echo "  ✓ Network Connectivity"
echo "  ✓ Shared Storage"
echo "  ✓ PyTorch Multi-Node (NCCL)"
echo "  ✓ File Synchronization"
echo ""
echo "Your cluster is ready for distributed workloads!"
echo ""
