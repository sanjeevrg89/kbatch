# QuantumHPC Python SDK - Quick Start

## Installation

```bash
pip install quantumhpc
```

## Usage

### 1. Set API Key

```bash
export QUANTUM_API_KEY="qhpc_your_api_key"
```

### 2. Submit a Job

```python
from quantumhpc import QuantumClient

client = QuantumClient()

job = client.submit(
    script="train.sh",
    gpus=8,
)

print(f"Job: {job.id}")
job.wait()
print(f"Cost: ${job.cost}")
```

### 3. Async (10x faster)

```python
import asyncio
from quantumhpc import AsyncQuantumClient

async def main():
    async with AsyncQuantumClient() as client:
        jobs = await asyncio.gather(*[
            client.submit(script=f"job{i}.sh", gpus=8)
            for i in range(10)
        ])
        print(f"Submitted {len(jobs)} jobs!")

asyncio.run(main())
```

## Examples

See `examples/` for complete examples:
- `quick_start.py` - Minimal example
- `example_basic.py` - Full features
- `example_async.py` - Async/await
- `example_batch.py` - Batch processing
- `example_monitoring.py` - Real-time monitoring

## Documentation

Full docs: https://docs.quantumhpc.com

## Support

- GitHub: https://github.com/quantumhpc/quantum
- Email: hello@quantumhpc.com
