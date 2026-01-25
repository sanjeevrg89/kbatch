"""
Asynchronous client for QuantumHPC API.
"""

import asyncio
import logging
import os
from pathlib import Path
from typing import AsyncIterator, Dict, List, Optional, Union

import aiohttp

from quantumhpc.models import (
    Job,
    JobList,
    JobStatus,
    CloudProvider,
    WorkloadType,
    OptimizeFor,
    NotificationConfig,
    ClusterInfo,
    ClusterList,
    JobMetrics,
)
from quantumhpc.exceptions import (
    QuantumAPIError,
    AuthenticationError,
    JobNotFoundError,
    RateLimitError,
    ValidationError,
    ServerError,
    NetworkError,
    InvalidAPIKeyError,
    TimeoutError as QuantumTimeoutError,
)

logger = logging.getLogger(__name__)


class AsyncQuantumClient:
    """
    Asynchronous client for QuantumHPC API.

    This client provides async/await interface for non-blocking I/O,
    perfect for handling multiple jobs concurrently.

    Example:
        >>> async with AsyncQuantumClient(api_key="qhpc_...") as client:
        ...     jobs = await asyncio.gather(*[
        ...         client.submit(script=f"job{i}.sh", gpus=8)
        ...         for i in range(10)
        ...     ])
        ...     await asyncio.gather(*[job.wait() for job in jobs])
    """

    DEFAULT_ENDPOINT = "https://api.quantumhpc.com"
    DEFAULT_TIMEOUT = 30  # seconds

    def __init__(
        self,
        api_key: Optional[str] = None,
        endpoint: Optional[str] = None,
        timeout: int = DEFAULT_TIMEOUT,
        max_retries: int = 3,
        verify_ssl: bool = True,
    ):
        """
        Initialize async QuantumHPC client.

        Args:
            api_key: API key (or set QUANTUM_API_KEY env var)
            endpoint: API endpoint URL (or set QUANTUM_ENDPOINT env var)
            timeout: Request timeout in seconds
            max_retries: Maximum number of retry attempts
            verify_ssl: Whether to verify SSL certificates

        Raises:
            InvalidAPIKeyError: If API key is missing or invalid
        """
        self.api_key = api_key or os.getenv("QUANTUM_API_KEY")
        if not self.api_key:
            raise InvalidAPIKeyError()

        if not self.api_key.startswith("qhpc_"):
            raise InvalidAPIKeyError()

        self.endpoint = endpoint or os.getenv("QUANTUM_ENDPOINT", self.DEFAULT_ENDPOINT)
        self.timeout = aiohttp.ClientTimeout(total=timeout)
        self.verify_ssl = verify_ssl
        self.max_retries = max_retries

        self._session: Optional[aiohttp.ClientSession] = None
        self._closed = False

        logger.info(f"Initialized AsyncQuantumClient: endpoint={self.endpoint}")

    async def _get_session(self) -> aiohttp.ClientSession:
        """Get or create aiohttp session."""
        if self._session is None or self._session.closed:
            connector = aiohttp.TCPConnector(
                limit=20,  # Connection pool size
                limit_per_host=10,
                verify_ssl=self.verify_ssl,
            )

            self._session = aiohttp.ClientSession(
                connector=connector,
                timeout=self.timeout,
                headers={
                    "Authorization": f"Bearer {self.api_key}",
                    "Content-Type": "application/json",
                    "User-Agent": "quantumhpc-python-async/0.1.0",
                },
            )

        return self._session

    async def _request(
        self,
        method: str,
        path: str,
        json: Optional[Dict] = None,
        params: Optional[Dict] = None,
        **kwargs,
    ) -> Dict:
        """
        Make async HTTP request with error handling and retries.

        Args:
            method: HTTP method
            path: API path
            json: JSON body
            params: Query parameters
            **kwargs: Additional aiohttp kwargs

        Returns:
            Response JSON dict

        Raises:
            QuantumAPIError: For various API errors
        """
        url = f"{self.endpoint}/api/v1{path}"
        session = await self._get_session()

        last_exception = None

        for attempt in range(self.max_retries):
            try:
                async with session.request(
                    method=method,
                    url=url,
                    json=json,
                    params=params,
                    **kwargs,
                ) as response:
                    # Handle different status codes
                    if response.status == 401:
                        raise AuthenticationError()
                    elif response.status == 404:
                        raise JobNotFoundError(path.split("/")[-1])
                    elif response.status == 429:
                        retry_after = int(response.headers.get("Retry-After", 60))
                        if attempt < self.max_retries - 1:
                            await asyncio.sleep(retry_after)
                            continue
                        raise RateLimitError(retry_after=retry_after)
                    elif response.status == 400:
                        error_data = await response.json() if response.content else {}
                        raise ValidationError(
                            error_data.get("message", "Validation error"),
                            field=error_data.get("field"),
                        )
                    elif response.status >= 500:
                        if attempt < self.max_retries - 1:
                            await asyncio.sleep(2 ** attempt)  # Exponential backoff
                            continue
                        raise ServerError(
                            f"Server error: {response.status}",
                            status_code=response.status,
                        )

                    response.raise_for_status()

                    # Parse JSON response
                    if response.content_length:
                        return await response.json()
                    return {}

            except asyncio.TimeoutError as e:
                last_exception = e
                if attempt < self.max_retries - 1:
                    await asyncio.sleep(2 ** attempt)
                    continue
            except aiohttp.ClientError as e:
                last_exception = e
                if attempt < self.max_retries - 1:
                    await asyncio.sleep(2 ** attempt)
                    continue

        # All retries exhausted
        if isinstance(last_exception, asyncio.TimeoutError):
            raise QuantumTimeoutError() from last_exception
        elif last_exception:
            raise NetworkError(
                "Request failed after retries",
                original_error=last_exception,
            ) from last_exception

        return {}

    async def submit(
        self,
        script: Union[str, Path],
        *,
        name: Optional[str] = None,
        gpus: int = 0,
        nodes: int = 1,
        cpus_per_task: int = 1,
        memory_gb: Optional[int] = None,
        framework: Optional[WorkloadType] = WorkloadType.AUTO,
        optimize_for: OptimizeFor = OptimizeFor.COST,
        preferred_clouds: Optional[List[CloudProvider]] = None,
        gpu_type: Optional[str] = None,
        max_cost: Optional[float] = None,
        checkpoint_interval: Optional[int] = None,
        notify: Optional[NotificationConfig] = None,
        env: Optional[Dict[str, str]] = None,
        metadata: Optional[Dict[str, str]] = None,
    ) -> Job:
        """
        Submit a job to QuantumHPC (async).

        Args:
            script: Path to job script or script content
            name: Job name (auto-generated if not provided)
            gpus: Number of GPUs per node
            nodes: Number of nodes
            cpus_per_task: CPUs per task
            memory_gb: Memory in GB
            framework: Workload framework (auto-detected if None)
            optimize_for: Optimization strategy (cost/speed/reliability)
            preferred_clouds: Preferred cloud providers
            gpu_type: Specific GPU type (h100, a100, etc.)
            max_cost: Maximum cost in USD
            checkpoint_interval: Checkpoint interval in seconds
            notify: Notification configuration
            env: Environment variables
            metadata: Custom metadata

        Returns:
            Job object

        Raises:
            ValidationError: If parameters are invalid
            QuantumAPIError: If submission fails
        """
        # Read script if it's a file path
        script_content = script
        script_path = Path(script)

        if script_path.exists():
            with open(script_path, "r") as f:
                script_content = f.read()

            if name is None:
                name = script_path.stem

        # Build request payload
        payload = {
            "script": script_content,
            "name": name,
            "resources": {
                "nodes": nodes,
                "gpus": gpus,
                "cpus_per_task": cpus_per_task,
            },
            "framework": framework.value if framework else "auto",
            "optimize_for": optimize_for.value,
        }

        if memory_gb:
            payload["resources"]["memory_gb"] = memory_gb

        if preferred_clouds:
            payload["preferred_clouds"] = [c.value for c in preferred_clouds]

        if gpu_type:
            payload["gpu_type"] = gpu_type

        if max_cost:
            payload["max_cost"] = max_cost

        if checkpoint_interval:
            payload["checkpoint_interval"] = checkpoint_interval

        if notify:
            payload["notifications"] = {
                k: v for k, v in notify.__dict__.items() if v is not None
            }

        if env:
            payload["env"] = env

        if metadata:
            payload["metadata"] = metadata

        logger.info(f"Submitting job: {name or 'unnamed'}")

        response = await self._request("POST", "/jobs", json=payload)

        job = self._parse_job(response["job"])
        job._client = self

        logger.info(f"Job submitted: {job.id}")

        return job

    async def get(self, job_id: str) -> Job:
        """
        Get job by ID (async).

        Args:
            job_id: Job ID

        Returns:
            Job object

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        response = await self._request("GET", f"/jobs/{job_id}")
        job = self._parse_job(response["job"])
        job._client = self
        return job

    async def list(
        self,
        *,
        status: Optional[Union[JobStatus, List[JobStatus]]] = None,
        limit: int = 50,
        offset: int = 0,
        account: Optional[str] = None,
        user: Optional[str] = None,
    ) -> JobList:
        """
        List jobs (async).

        Args:
            status: Filter by status (or list of statuses)
            limit: Maximum number of jobs to return
            offset: Pagination offset
            account: Filter by account
            user: Filter by user

        Returns:
            JobList object
        """
        params = {"limit": limit, "offset": offset}

        if status:
            if isinstance(status, JobStatus):
                params["status"] = status.value
            else:
                params["status"] = ",".join(s.value for s in status)

        if account:
            params["account"] = account

        if user:
            params["user"] = user

        response = await self._request("GET", "/jobs", params=params)

        jobs = [self._parse_job(j) for j in response["jobs"]]

        # Associate jobs with this client
        for job in jobs:
            job._client = self

        return JobList(
            jobs=jobs,
            total=response.get("total", len(jobs)),
            page=response.get("page", 1),
            per_page=response.get("per_page", limit),
        )

    async def cancel(self, job_id: str) -> None:
        """
        Cancel a job (async).

        Args:
            job_id: Job ID

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        logger.info(f"Cancelling job: {job_id}")
        await self._request("POST", f"/jobs/{job_id}/cancel")

    async def logs(
        self,
        job_id: str,
        *,
        follow: bool = False,
        tail: Optional[int] = None,
    ) -> Union[List[str], AsyncIterator[str]]:
        """
        Get job logs (async).

        Args:
            job_id: Job ID
            follow: Stream logs in real-time
            tail: Only return last N lines

        Returns:
            List of log lines (or async iterator if follow=True)

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        params = {}
        if tail:
            params["tail"] = tail

        if follow:
            return self._stream_logs(job_id, params)

        response = await self._request("GET", f"/jobs/{job_id}/logs", params=params)
        return response.get("logs", [])

    async def _stream_logs(
        self, job_id: str, params: Dict
    ) -> AsyncIterator[str]:
        """Stream logs in real-time (async)."""
        params["follow"] = "true"

        url = f"{self.endpoint}/api/v1/jobs/{job_id}/logs"
        session = await self._get_session()

        async with session.get(url, params=params, timeout=None) as response:
            response.raise_for_status()

            async for line in response.content:
                decoded_line = line.decode("utf-8").strip()
                if decoded_line:
                    yield decoded_line

    async def _wait_for_job(
        self,
        job_id: str,
        timeout: Optional[int] = None,
        poll_interval: int = 5,
    ) -> Job:
        """
        Wait for job to complete (async).

        Args:
            job_id: Job ID
            timeout: Maximum time to wait in seconds
            poll_interval: Polling interval in seconds

        Returns:
            Completed Job object

        Raises:
            TimeoutError: If timeout is exceeded
        """
        start_time = asyncio.get_event_loop().time()

        while True:
            job = await self.get(job_id)

            if job.is_complete:
                return job

            elapsed = asyncio.get_event_loop().time() - start_time
            if timeout and elapsed >= timeout:
                raise QuantumTimeoutError(
                    f"Job {job_id} did not complete within {timeout}s"
                )

            await asyncio.sleep(poll_interval)

    async def clusters(self) -> ClusterList:
        """
        List available clusters (async).

        Returns:
            ClusterList object
        """
        response = await self._request("GET", "/clusters")

        clusters = [
            ClusterInfo(
                name=c["name"],
                cloud=CloudProvider(c["cloud"]),
                region=c["region"],
                available_gpus=c["available_gpus"],
                gpu_types=c["gpu_types"],
                queue_depth=c["queue_depth"],
                cost_per_gpu_hour=c["cost_per_gpu_hour"],
            )
            for c in response["clusters"]
        ]

        return ClusterList(
            clusters=clusters,
            total=len(clusters),
        )

    def _parse_job(self, data: Dict) -> Job:
        """Parse job data from API response."""
        from datetime import datetime

        def parse_datetime(s: Optional[str]) -> Optional[datetime]:
            if not s:
                return None
            return datetime.fromisoformat(s.replace("Z", "+00:00"))

        metrics = JobMetrics(
            duration_seconds=data.get("duration_seconds"),
            cost_usd=data.get("cost"),
            gpu_utilization_percent=data.get("gpu_utilization"),
            cost_per_gpu_hour=data.get("cost_per_gpu_hour"),
            estimated_remaining_seconds=data.get("estimated_remaining_seconds"),
        )

        return Job(
            id=data["id"],
            name=data["name"],
            status=JobStatus(data["status"]),
            cloud=CloudProvider(data["cloud"]) if data.get("cloud") else None,
            region=data.get("region"),
            workload_type=(
                WorkloadType(data["workload_type"])
                if data.get("workload_type")
                else None
            ),
            submit_time=parse_datetime(data.get("submit_time")),
            start_time=parse_datetime(data.get("start_time")),
            end_time=parse_datetime(data.get("end_time")),
            nodes=data.get("nodes", 1),
            gpus=data.get("gpus", 0),
            cpus=data.get("cpus", 1),
            memory_gb=data.get("memory_gb"),
            metrics=metrics,
            reason=data.get("reason"),
            exit_code=data.get("exit_code"),
            node_list=data.get("node_list", []),
            metadata=data.get("metadata", {}),
        )

    async def close(self) -> None:
        """Close the client session."""
        if self._session and not self._session.closed:
            await self._session.close()
        self._closed = True

    async def __aenter__(self) -> "AsyncQuantumClient":
        """Async context manager support."""
        return self

    async def __aexit__(self, exc_type, exc_val, exc_tb) -> None:
        """Async context manager cleanup."""
        await self.close()
