#!/usr/bin/env python3
"""
Quick start example for QuantumHPC SDK.

This is the simplest possible example to get started.
Perfect for copy-pasting into documentation.
"""

from quantumhpc import QuantumClient

# Initialize client
client = QuantumClient(api_key="qhpc_...")

# Submit job
job = client.submit(
    script="train.sh",
    gpus=8,
)

print(f"Job submitted: {job.id}")

# Wait for completion
job.wait()

# Get results
print(f"Status: {job.status}")
print(f"Cost: ${job.cost}")
print(f"Cloud: {job.cloud}")
