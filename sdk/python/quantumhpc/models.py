"""
Data models for QuantumHPC SDK.

This module contains all the data models, enums, and response structures
used throughout the SDK.
"""

from dataclasses import dataclass, field
from datetime import datetime
from enum import Enum
from typing import Dict, List, Optional, Any


class JobStatus(str, Enum):
    """Job execution status."""

    PENDING = "PENDING"
    RUNNING = "RUNNING"
    COMPLETED = "COMPLETED"
    FAILED = "FAILED"
    CANCELLED = "CANCELLED"
    PREEMPTED = "PREEMPTED"
    TIMEOUT = "TIMEOUT"
    SUSPENDED = "SUSPENDED"
    NODE_FAIL = "NODE_FAIL"
    REQUEUED = "REQUEUED"


class CloudProvider(str, Enum):
    """Supported cloud providers."""

    AWS = "aws"
    GCP = "gcp"
    AZURE = "azure"
    ORACLE = "oracle"
    LAMBDA = "lambda"
    AUTO = "auto"  # Let QuantumHPC choose optimal cloud


class WorkloadType(str, Enum):
    """Supported workload types."""

    PYTORCH = "pytorch"
    TENSORFLOW = "tensorflow"
    JAX = "jax"
    HOROVOD = "horovod"
    DEEPSPEED = "deepspeed"
    RAY = "ray"
    SPARK = "spark"
    DASK = "dask"
    MPI = "mpi"
    VLLM = "vllm"
    KSERVE = "kserve"
    TRITON = "triton"
    GENERIC = "generic"
    AUTO = "auto"  # Auto-detect from script


class OptimizeFor(str, Enum):
    """Optimization strategy for job placement."""

    COST = "cost"  # Minimize cost (default)
    SPEED = "speed"  # Minimize time to completion
    RELIABILITY = "reliability"  # Use most reliable infrastructure


class GPUType(str, Enum):
    """Common GPU types for workloads."""

    H100 = "h100"
    A100 = "a100"
    A10 = "a10"
    V100 = "v100"
    T4 = "t4"
    L4 = "l4"
    ANY = "any"  # Any available GPU


@dataclass
class NotificationConfig:
    """Configuration for job notifications."""

    slack: Optional[str] = None
    email: Optional[str] = None
    webhook: Optional[str] = None


@dataclass
class ResourceRequirements:
    """Resource requirements for a job."""

    nodes: int = 1
    gpus: int = 0
    gpu_type: Optional[GPUType] = None
    cpus_per_task: int = 1
    memory_gb: Optional[int] = None
    storage_gb: Optional[int] = None


@dataclass
class CheckpointConfig:
    """Configuration for checkpointing."""

    enabled: bool = True
    interval_seconds: int = 3600
    storage_path: Optional[str] = None
    max_checkpoints: int = 3


@dataclass
class JobMetrics:
    """Performance and cost metrics for a job."""

    duration_seconds: Optional[float] = None
    cost_usd: Optional[float] = None
    gpu_utilization_percent: Optional[float] = None
    cost_per_gpu_hour: Optional[float] = None
    estimated_remaining_seconds: Optional[float] = None


@dataclass
class Job:
    """
    Represents a job submitted to QuantumHPC.

    This is the primary interface for interacting with jobs.
    """

    id: str
    name: str
    status: JobStatus
    cloud: Optional[CloudProvider] = None
    region: Optional[str] = None
    workload_type: Optional[WorkloadType] = None

    # Timestamps
    submit_time: Optional[datetime] = None
    start_time: Optional[datetime] = None
    end_time: Optional[datetime] = None

    # Resources
    nodes: int = 1
    gpus: int = 0
    cpus: int = 1
    memory_gb: Optional[int] = None

    # Metrics
    metrics: JobMetrics = field(default_factory=JobMetrics)

    # Additional info
    reason: Optional[str] = None
    exit_code: Optional[int] = None
    node_list: List[str] = field(default_factory=list)
    metadata: Dict[str, Any] = field(default_factory=dict)

    # Client reference (set by SDK)
    _client: Optional[Any] = field(default=None, repr=False)

    @property
    def cost(self) -> Optional[float]:
        """Get job cost in USD."""
        return self.metrics.cost_usd

    @property
    def duration(self) -> Optional[float]:
        """Get job duration in seconds."""
        return self.metrics.duration_seconds

    @property
    def is_running(self) -> bool:
        """Check if job is currently running."""
        return self.status == JobStatus.RUNNING

    @property
    def is_complete(self) -> bool:
        """Check if job has completed (success or failure)."""
        return self.status in {
            JobStatus.COMPLETED,
            JobStatus.FAILED,
            JobStatus.CANCELLED,
            JobStatus.TIMEOUT,
        }

    @property
    def is_successful(self) -> bool:
        """Check if job completed successfully."""
        return self.status == JobStatus.COMPLETED

    def wait(self, timeout: Optional[int] = None, poll_interval: int = 5) -> "Job":
        """
        Wait for job to complete.

        Args:
            timeout: Maximum time to wait in seconds (None = wait forever)
            poll_interval: How often to check status in seconds

        Returns:
            Updated Job object

        Raises:
            TimeoutError: If timeout is exceeded
            QuantumAPIError: If API request fails
        """
        if self._client is None:
            raise RuntimeError("Cannot wait: job not associated with a client")

        return self._client._wait_for_job(self.id, timeout, poll_interval)

    def cancel(self) -> None:
        """
        Cancel this job.

        Raises:
            QuantumAPIError: If cancellation fails
        """
        if self._client is None:
            raise RuntimeError("Cannot cancel: job not associated with a client")

        self._client.cancel(self.id)
        self.status = JobStatus.CANCELLED

    def logs(
        self, follow: bool = False, tail: Optional[int] = None
    ) -> List[str]:
        """
        Get job logs.

        Args:
            follow: Stream logs in real-time
            tail: Only return last N lines

        Returns:
            List of log lines (or iterator if follow=True)

        Raises:
            QuantumAPIError: If log retrieval fails
        """
        if self._client is None:
            raise RuntimeError("Cannot get logs: job not associated with a client")

        return self._client.logs(self.id, follow=follow, tail=tail)

    def refresh(self) -> "Job":
        """
        Refresh job status from server.

        Returns:
            Updated Job object

        Raises:
            QuantumAPIError: If refresh fails
        """
        if self._client is None:
            raise RuntimeError("Cannot refresh: job not associated with a client")

        updated_job = self._client.get(self.id)
        self.__dict__.update(updated_job.__dict__)
        return self


@dataclass
class JobList:
    """Response for listing jobs."""

    jobs: List[Job]
    total: int
    page: int = 1
    per_page: int = 50


@dataclass
class ClusterInfo:
    """Information about available clusters."""

    name: str
    cloud: CloudProvider
    region: str
    available_gpus: int
    gpu_types: List[str]
    queue_depth: int
    cost_per_gpu_hour: float


@dataclass
class ClusterList:
    """Response for listing clusters."""

    clusters: List[ClusterInfo]
    total: int
