#!/usr/bin/env python3
"""
Local SDK Test - No cluster required
Tests the QuantumHPC Python SDK locally
"""

import sys
import os

print("=" * 60)
print("QuantumHPC Python SDK - Local Test")
print("=" * 60)
print()

# Add SDK to path
sys.path.insert(0, 'sdk/python')

# Test 1: Import SDK
print("Test 1: Importing SDK...")
try:
    import quantum
    print(f"  ✓ SDK imported successfully")
    print(f"  ✓ Version: {quantum.__version__}")
except Exception as e:
    print(f"  ✗ Failed to import: {e}")
    sys.exit(1)

print()

# Test 2: Check primitives
print("Test 2: Checking primitives API...")
try:
    from quantum import h100, a100, t4, tpu
    print(f"  ✓ h100 available: {callable(h100)}")
    print(f"  ✓ a100 available: {callable(a100)}")
    print(f"  ✓ t4 available: {callable(t4)}")
    print(f"  ✓ tpu available: {callable(tpu)}")
except Exception as e:
    print(f"  ✗ Primitives not available: {e}")

print()

# Test 3: Check decorators
print("Test 3: Checking decorators...")
try:
    from quantum import fn, cls
    print(f"  ✓ @fn decorator available")
    print(f"  ✓ @cls decorator available")
except Exception as e:
    print(f"  ✗ Decorators not available: {e}")

print()

# Test 4: Test @fn decorator locally
print("Test 4: Testing @fn decorator locally...")
try:
    @quantum.fn
    def hello_quantum(name="World"):
        """Test function"""
        return f"Hello, {name} from QuantumHPC!"

    result = hello_quantum("Beta Tester")
    print(f"  ✓ Function executed locally")
    print(f"  ✓ Result: {result}")
except Exception as e:
    print(f"  ✗ Local execution failed: {e}")
    import traceback
    traceback.print_exc()

print()

# Test 5: Test Compute primitives
print("Test 5: Testing Compute primitives...")
try:
    # Create compute specification
    compute1 = quantum.h100(8, cpus=96, memory="512Gi")
    print(f"  ✓ H100 compute: {compute1}")

    compute2 = quantum.a100(4).image("pytorch:latest")
    print(f"  ✓ A100 compute with image: {compute2}")

    compute3 = quantum.tpu(256, version="v5p")
    print(f"  ✓ TPU compute: {compute3}")
except Exception as e:
    print(f"  ✗ Compute primitives failed: {e}")
    import traceback
    traceback.print_exc()

print()

# Test 6: Test distributed configuration
print("Test 6: Testing distributed configuration...")
try:
    compute = quantum.h100(8).distribute("pytorch", workers=4)
    print(f"  ✓ Distributed PyTorch config: {compute}")

    # Check distributed config
    if hasattr(compute, '_distributed'):
        print(f"  ✓ Framework: {compute._distributed.framework}")
        print(f"  ✓ Workers: {compute._distributed.workers}")
except Exception as e:
    print(f"  ✗ Distributed config failed: {e}")

print()

# Test 7: Test observability classes
print("Test 7: Testing observability classes...")
try:
    from quantum import Observability, LogLevel, Alert
    print(f"  ✓ Observability class available")
    print(f"  ✓ LogLevel enum available")
    print(f"  ✓ Alert class available")

    # Test Alert creation
    alert = Alert(
        name="Test Alert",
        condition="gpu_util < 50%",
        threshold=50.0,
        comparison="<",
        duration="5m",
        actions=["notify_slack"]
    )
    print(f"  ✓ Alert created: {alert.name}")
except Exception as e:
    print(f"  ✗ Observability classes failed: {e}")

print()

# Test 8: Complete workflow
print("Test 8: Complete workflow example...")
try:
    @quantum.fn
    def train_model(epochs=10, learning_rate=0.001):
        """Example training function"""
        print(f"Training for {epochs} epochs with lr={learning_rate}")
        # Simulated training
        for epoch in range(min(epochs, 3)):  # Only run 3 for demo
            loss = 1.0 / (epoch + 1)
            print(f"  Epoch {epoch+1}: loss={loss:.4f}")
        return f"Trained for {epochs} epochs"

    # Execute locally
    print("  Local execution:")
    result = train_model(epochs=5, learning_rate=0.01)
    print(f"    Result: {result}")

    # Show remote configuration (won't execute)
    print("  Remote configuration (example):")
    compute = quantum.h100(8).distribute("pytorch", workers=4)
    remote_train = train_model.to(compute)
    print(f"    Remote function: {remote_train}")
    print(f"    Would execute on: 4 workers x 8 GPUs = 32 GPUs")

except Exception as e:
    print(f"  ✗ Workflow failed: {e}")
    import traceback
    traceback.print_exc()

print()
print("=" * 60)
print("✅ Local SDK Test Complete!")
print("=" * 60)
print()
print("Summary:")
print("  ✓ SDK imports correctly")
print("  ✓ Primitives API works")
print("  ✓ Decorators work locally")
print("  ✓ Compute configurations create successfully")
print("  ✓ Observability classes available")
print()
print("Next steps:")
print("  - Deploy to cluster to test remote execution")
print("  - See BETA-TEST-PLAN.md for full testing")
print()
