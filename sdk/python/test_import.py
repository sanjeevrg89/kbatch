"""Quick test to verify SDK imports work correctly."""

# Test basic imports
from quantumhpc import (
    QuantumClient,
    AsyncQuantumClient,
    Job,
    JobStatus,
    CloudProvider,
    WorkloadType,
    OptimizeFor,
    QuantumAPIError,
)

print("✓ All imports successful!")
print(f"✓ QuantumClient: {QuantumClient}")
print(f"✓ AsyncQuantumClient: {AsyncQuantumClient}")
print(f"✓ Job: {Job}")
print(f"✓ Enums: {JobStatus}, {CloudProvider}, {WorkloadType}, {OptimizeFor}")
print(f"✓ Exceptions: {QuantumAPIError}")
print()
print("SDK is ready to use!")
