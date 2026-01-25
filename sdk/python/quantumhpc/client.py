"""
Synchronous client for QuantumHPC API.
"""

import logging
import os
import time
from typing import Dict, Iterator, List, Optional, Union
from pathlib import Path

import requests
from requests.adapters import HTTPAdapter
from urllib3.util.retry import Retry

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


class QuantumClient:
    """
    Synchronous client for QuantumHPC API.

    This client handles job submission, monitoring, and management
    with automatic retries and connection pooling.

    Example:
        >>> client = QuantumClient(api_key="qhpc_...")
        >>> job = client.submit(script="train.sh", gpus=8)
        >>> job.wait()
        >>> print(f"Cost: ${job.cost}")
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
        Initialize QuantumHPC client.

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
        self.timeout = timeout
        self.verify_ssl = verify_ssl

        # Setup session with retry and connection pooling
        self.session = requests.Session()

        retry_strategy = Retry(
            total=max_retries,
            backoff_factor=1,  # 1s, 2s, 4s, etc.
            status_forcelist=[429, 500, 502, 503, 504],
            allowed_methods=["GET", "POST", "PUT", "DELETE", "PATCH"],
        )

        adapter = HTTPAdapter(
            max_retries=retry_strategy,
            pool_connections=10,
            pool_maxsize=20,
        )

        self.session.mount("http://", adapter)
        self.session.mount("https://", adapter)

        # Default headers
        self.session.headers.update(
            {
                "Authorization": f"Bearer {self.api_key}",
                "Content-Type": "application/json",
                "User-Agent": "quantumhpc-python/0.1.0",
            }
        )

        logger.info(f"Initialized QuantumClient: endpoint={self.endpoint}")

    def _request(
        self,
        method: str,
        path: str,
        json: Optional[Dict] = None,
        params: Optional[Dict] = None,
        **kwargs,
    ) -> Dict:
        """
        Make HTTP request with error handling.

        Args:
            method: HTTP method
            path: API path
            json: JSON body
            params: Query parameters
            **kwargs: Additional requests kwargs

        Returns:
            Response JSON dict

        Raises:
            QuantumAPIError: For various API errors
        """
        url = f"{self.endpoint}/api/v1{path}"

        try:
            response = self.session.request(
                method=method,
                url=url,
                json=json,
                params=params,
                timeout=self.timeout,
                verify=self.verify_ssl,
                **kwargs,
            )

            # Handle different status codes
            if response.status_code == 401:
                raise AuthenticationError()
            elif response.status_code == 404:
                raise JobNotFoundError(path.split("/")[-1])
            elif response.status_code == 429:
                retry_after = int(response.headers.get("Retry-After", 60))
                raise RateLimitError(retry_after=retry_after)
            elif response.status_code == 400:
                error_data = response.json() if response.content else {}
                raise ValidationError(
                    error_data.get("message", "Validation error"),
                    field=error_data.get("field"),
                )
            elif response.status_code >= 500:
                raise ServerError(
                    f"Server error: {response.status_code}",
                    status_code=response.status_code,
                )

            response.raise_for_status()

            # Parse JSON response
            if response.content:
                return response.json()
            return {}

        except requests.exceptions.Timeout as e:
            raise QuantumTimeoutError() from e
        except requests.exceptions.ConnectionError as e:
            raise NetworkError("Connection failed", original_error=e) from e
        except requests.exceptions.RequestException as e:
            if not isinstance(e, requests.exceptions.HTTPError):
                raise NetworkError(str(e), original_error=e) from e
            raise

    def submit(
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
        Submit a job to QuantumHPC.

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

        response = self._request("POST", "/jobs", json=payload)

        job = self._parse_job(response["job"])
        job._client = self

        logger.info(f"Job submitted: {job.id}")

        return job

    def get(self, job_id: str) -> Job:
        """
        Get job by ID.

        Args:
            job_id: Job ID

        Returns:
            Job object

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        response = self._request("GET", f"/jobs/{job_id}")
        job = self._parse_job(response["job"])
        job._client = self
        return job

    def list(
        self,
        *,
        status: Optional[Union[JobStatus, List[JobStatus]]] = None,
        limit: int = 50,
        offset: int = 0,
        account: Optional[str] = None,
        user: Optional[str] = None,
    ) -> JobList:
        """
        List jobs.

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

        response = self._request("GET", "/jobs", params=params)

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

    def cancel(self, job_id: str) -> None:
        """
        Cancel a job.

        Args:
            job_id: Job ID

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        logger.info(f"Cancelling job: {job_id}")
        self._request("POST", f"/jobs/{job_id}/cancel")

    def logs(
        self,
        job_id: str,
        *,
        follow: bool = False,
        tail: Optional[int] = None,
    ) -> Union[List[str], Iterator[str]]:
        """
        Get job logs.

        Args:
            job_id: Job ID
            follow: Stream logs in real-time
            tail: Only return last N lines

        Returns:
            List of log lines (or iterator if follow=True)

        Raises:
            JobNotFoundError: If job doesn't exist
        """
        params = {}
        if tail:
            params["tail"] = tail

        if follow:
            return self._stream_logs(job_id, params)

        response = self._request("GET", f"/jobs/{job_id}/logs", params=params)
        return response.get("logs", [])

    def _stream_logs(self, job_id: str, params: Dict) -> Iterator[str]:
        """Stream logs in real-time."""
        params["follow"] = "true"

        url = f"{self.endpoint}/api/v1/jobs/{job_id}/logs"

        with self.session.get(
            url,
            params=params,
            stream=True,
            timeout=None,  # No timeout for streaming
        ) as response:
            response.raise_for_status()

            for line in response.iter_lines(decode_unicode=True):
                if line:
                    yield line

    def _wait_for_job(
        self,
        job_id: str,
        timeout: Optional[int] = None,
        poll_interval: int = 5,
    ) -> Job:
        """
        Wait for job to complete.

        Args:
            job_id: Job ID
            timeout: Maximum time to wait in seconds
            poll_interval: Polling interval in seconds

        Returns:
            Completed Job object

        Raises:
            TimeoutError: If timeout is exceeded
        """
        start_time = time.time()

        while True:
            job = self.get(job_id)

            if job.is_complete:
                return job

            elapsed = time.time() - start_time
            if timeout and elapsed >= timeout:
                raise QuantumTimeoutError(
                    f"Job {job_id} did not complete within {timeout}s"
                )

            time.sleep(poll_interval)

    def clusters(self) -> ClusterList:
        """
        List available clusters.

        Returns:
            ClusterList object
        """
        response = self._request("GET", "/clusters")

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

    def close(self) -> None:
        """Close the client session."""
        self.session.close()

    def __enter__(self) -> "QuantumClient":
        """Context manager support."""
        return self

    def __exit__(self, exc_type, exc_val, exc_tb) -> None:
        """Context manager cleanup."""
        self.close()
