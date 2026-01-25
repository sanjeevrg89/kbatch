"""
QuantumHPC Python SDK

A production-grade SDK for submitting and managing HPC workloads on Kubernetes
without writing any YAML. Built for data scientists and ML engineers.

Example usage:
    >>> from quantumhpc import QuantumClient
    >>> client = QuantumClient(api_key="qhpc_...")
    >>> job = client.submit(script="train.sh", gpus=8)
    >>> job.wait()
    >>> print(f"Cost: ${job.cost}")
"""

__version__ = "0.1.0"
__author__ = "QuantumHPC Team"
__license__ = "MIT"

from quantumhpc.client import QuantumClient
from quantumhpc.async_client import AsyncQuantumClient
from quantumhpc.models import (
    Job,
    JobStatus,
    CloudProvider,
    WorkloadType,
    OptimizeFor,
    NotificationConfig,
)
from quantumhpc.exceptions import (
    QuantumAPIError,
    AuthenticationError,
    JobNotFoundError,
    RateLimitError,
    ValidationError,
)

__all__ = [
    # Version
    "__version__",

    # Clients
    "QuantumClient",
    "AsyncQuantumClient",

    # Models
    "Job",
    "JobStatus",
    "CloudProvider",
    "WorkloadType",
    "OptimizeFor",
    "NotificationConfig",

    # Exceptions
    "QuantumAPIError",
    "AuthenticationError",
    "JobNotFoundError",
    "RateLimitError",
    "ValidationError",
]
