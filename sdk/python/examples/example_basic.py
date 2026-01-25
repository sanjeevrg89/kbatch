#!/usr/bin/env python3
"""
Basic job submission example for QuantumHPC SDK.

This example shows the most common use case: submitting a single job
and waiting for it to complete.
"""

from quantumhpc import QuantumClient, OptimizeFor, CloudProvider

def main():
    """Submit a basic training job."""

    # Initialize client (uses QUANTUM_API_KEY env var)
    client = QuantumClient()

    print("=" * 60)
    print("QuantumHPC SDK - Basic Job Submission")
    print("=" * 60)
    print()

    # Submit a PyTorch training job
    print("Submitting job...")
    job = client.submit(
        script="train.sh",
        name="my-training-job",
        gpus=8,
        nodes=1,
        cpus_per_task=16,
        memory_gb=128,
        framework="pytorch",  # auto-detected if omitted
        optimize_for=OptimizeFor.COST,
        preferred_clouds=[CloudProvider.ORACLE, CloudProvider.GCP],
        max_cost=100.0,  # Max $100
        checkpoint_interval=3600,  # Checkpoint every hour
        env={
            "WANDB_API_KEY": "your-wandb-key",
            "HF_TOKEN": "your-huggingface-token",
        },
        metadata={
            "experiment": "v1.0",
            "model": "llama-7b",
        },
    )

    print(f"✓ Job submitted successfully!")
    print(f"  Job ID: {job.id}")
    print(f"  Name: {job.name}")
    print(f"  Status: {job.status.value}")
    print(f"  Cloud: {job.cloud or 'pending...'}")
    print()

    # Wait for job to complete
    print("Waiting for job to complete...")
    print("(This may take a while. Press Ctrl+C to stop waiting)")
    print()

    try:
        job = job.wait(timeout=3600, poll_interval=10)
    except KeyboardInterrupt:
        print()
        print("Interrupted. Job is still running.")
        print(f"Check status with: client.get('{job.id}')")
        return

    # Print results
    print()
    print("=" * 60)
    print("Job Completed!")
    print("=" * 60)
    print()
    print(f"Status: {job.status.value}")
    print(f"Cloud: {job.cloud}")
    print(f"Region: {job.region}")
    print()
    print(f"Duration: {job.duration:.2f} seconds")
    print(f"Total Cost: ${job.cost:.2f}")
    print(f"Cost/GPU-hour: ${job.metrics.cost_per_gpu_hour:.2f}")
    print()

    if job.is_successful:
        print("✓ Job completed successfully!")
    else:
        print("✗ Job failed.")
        print(f"Reason: {job.reason}")
        print(f"Exit code: {job.exit_code}")

    # Get logs
    print()
    print("Last 10 lines of logs:")
    print("-" * 60)
    logs = client.logs(job.id, tail=10)
    for line in logs:
        print(line)


if __name__ == "__main__":
    main()
