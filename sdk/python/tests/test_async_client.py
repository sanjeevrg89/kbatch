"""
Tests for QuantumHPC asynchronous client.
"""

import asyncio
import pytest
from unittest.mock import AsyncMock, patch, MagicMock
from aioresponses import aioresponses

from quantumhpc.async_client import AsyncQuantumClient
from quantumhpc.models import (
    Job,
    JobStatus,
    CloudProvider,
    OptimizeFor,
)
from quantumhpc.exceptions import (
    AuthenticationError,
    JobNotFoundError,
    RateLimitError,
    ValidationError,
    ServerError,
    InvalidAPIKeyError,
    TimeoutError as QuantumTimeoutError,
)


# ============================================
# Client Initialization Tests
# ============================================

@pytest.mark.asyncio
async def test_async_client_init_with_api_key(api_key):
    """Test async client initialization with API key."""
    client = AsyncQuantumClient(api_key=api_key)
    assert client.api_key == api_key
    assert client.endpoint == AsyncQuantumClient.DEFAULT_ENDPOINT
    await client.close()


@pytest.mark.asyncio
async def test_async_client_init_without_api_key():
    """Test async client initialization without API key fails."""
    with patch.dict('os.environ', {}, clear=True):
        with pytest.raises(InvalidAPIKeyError):
            AsyncQuantumClient()


@pytest.mark.asyncio
async def test_async_client_init_with_invalid_api_key(invalid_api_key):
    """Test async client initialization with invalid API key fails."""
    with pytest.raises(InvalidAPIKeyError):
        AsyncQuantumClient(api_key=invalid_api_key)


# ============================================
# Job Submission Tests
# ============================================

@pytest.mark.asyncio
async def test_async_submit_job_success(api_key, sample_script):
    """Test successful async job submission."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "test-job",
                    "status": "PENDING",
                    "cloud": "aws",
                    "gpus": 8,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            job = await client.submit(script=sample_script, name="test-job", gpus=8)

            assert isinstance(job, Job)
            assert job.id == "job-123"
            assert job.name == "test-job"


@pytest.mark.asyncio
async def test_async_submit_job_with_resources(api_key, sample_script):
    """Test async job submission with resource specifications."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "resource-test",
                    "status": "PENDING",
                    "cloud": "aws",
                    "nodes": 2,
                    "gpus": 16,
                    "cpus": 8,
                    "memory_gb": 128,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            job = await client.submit(
                script=sample_script,
                name="resource-test",
                gpus=16,
                nodes=2,
                cpus_per_task=8,
                memory_gb=128,
            )

            assert job.id == "job-123"


@pytest.mark.asyncio
async def test_async_submit_job_auth_error(api_key):
    """Test async job submission with authentication error."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={"error": "unauthorized"},
            status=401,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            with pytest.raises(AuthenticationError):
                await client.submit(script="test", gpus=8)


@pytest.mark.asyncio
async def test_async_submit_job_rate_limit_with_retry(api_key, sample_script):
    """Test async job submission with rate limit and retry."""
    with aioresponses() as m:
        # First request rate limited
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={"error": "rate_limit_exceeded"},
            status=429,
            headers={"Retry-After": "1"},
        )

        # Second request succeeds
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "test",
                    "status": "PENDING",
                    "cloud": "aws",
                    "gpus": 8,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key, max_retries=3) as client:
            # Should retry and succeed
            job = await client.submit(script=sample_script, gpus=8)
            assert job.id == "job-123"


# ============================================
# Get Job Tests
# ============================================

@pytest.mark.asyncio
async def test_async_get_job_success(api_key):
    """Test async getting job by ID."""
    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs/job-123",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "test-job",
                    "status": "RUNNING",
                    "cloud": "aws",
                    "gpus": 8,
                }
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            job = await client.get("job-123")

            assert job.id == "job-123"
            assert job.status == JobStatus.RUNNING


@pytest.mark.asyncio
async def test_async_get_job_not_found(api_key):
    """Test async getting non-existent job."""
    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs/nonexistent",
            payload={"error": "not_found"},
            status=404,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            with pytest.raises(JobNotFoundError):
                await client.get("nonexistent")


# ============================================
# List Jobs Tests
# ============================================

@pytest.mark.asyncio
async def test_async_list_jobs_empty(api_key):
    """Test async listing jobs when none exist."""
    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "jobs": [],
                "total": 0,
                "page": 1,
                "per_page": 50,
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            result = await client.list()

            assert len(result.jobs) == 0
            assert result.total == 0


@pytest.mark.asyncio
async def test_async_list_jobs_with_results(api_key):
    """Test async listing jobs with results."""
    jobs_data = [
        {
            "id": f"job-{i}",
            "name": f"job-{i}",
            "status": "PENDING",
            "cloud": "aws",
            "gpus": 8,
        }
        for i in range(5)
    ]

    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "jobs": jobs_data,
                "total": 5,
                "page": 1,
                "per_page": 50,
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            result = await client.list()

            assert len(result.jobs) == 5
            assert result.total == 5


@pytest.mark.asyncio
async def test_async_list_jobs_with_filters(api_key):
    """Test async listing jobs with filters."""
    with aioresponses() as m:
        # Match any URL with query parameters
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "jobs": [],
                "total": 0,
                "page": 1,
                "per_page": 10,
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            result = await client.list(
                status=JobStatus.RUNNING,
                limit=10,
                offset=0,
            )

            assert result.total == 0


# ============================================
# Cancel Job Tests
# ============================================

@pytest.mark.asyncio
async def test_async_cancel_job_success(api_key):
    """Test async cancelling a job."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs/job-123/cancel",
            payload={"status": "ok"},
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            await client.cancel("job-123")


@pytest.mark.asyncio
async def test_async_cancel_job_not_found(api_key):
    """Test async cancelling non-existent job."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs/nonexistent/cancel",
            payload={"error": "not_found"},
            status=404,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            with pytest.raises(JobNotFoundError):
                await client.cancel("nonexistent")


# ============================================
# Get Logs Tests
# ============================================

@pytest.mark.asyncio
async def test_async_get_logs_success(api_key):
    """Test async getting job logs."""
    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/jobs/job-123/logs",
            payload={
                "logs": [
                    "Starting job...",
                    "Training...",
                    "Complete!",
                ]
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            logs = await client.logs("job-123")

            assert isinstance(logs, list)
            assert len(logs) == 3


# ============================================
# Concurrent Operations Tests
# ============================================

@pytest.mark.asyncio
async def test_async_concurrent_job_submission(api_key, sample_script):
    """Test submitting multiple jobs concurrently."""
    with aioresponses() as m:
        # Mock multiple job submissions
        for i in range(10):
            m.post(
                "https://api.quantumhpc.com/api/v1/jobs",
                payload={
                    "job": {
                        "id": f"job-{i}",
                        "name": f"test-{i}",
                        "status": "PENDING",
                        "cloud": "aws",
                        "gpus": 8,
                    }
                },
                status=201,
            )

        async with AsyncQuantumClient(api_key=api_key) as client:
            # Submit 10 jobs concurrently
            tasks = [
                client.submit(script=sample_script, name=f"test-{i}", gpus=8)
                for i in range(10)
            ]

            jobs = await asyncio.gather(*tasks)

            assert len(jobs) == 10
            assert all(isinstance(job, Job) for job in jobs)


@pytest.mark.asyncio
async def test_async_concurrent_job_queries(api_key):
    """Test querying multiple jobs concurrently."""
    with aioresponses() as m:
        # Mock multiple job queries
        for i in range(10):
            m.get(
                f"https://api.quantumhpc.com/api/v1/jobs/job-{i}",
                payload={
                    "job": {
                        "id": f"job-{i}",
                        "name": f"test-{i}",
                        "status": "RUNNING",
                        "cloud": "aws",
                        "gpus": 8,
                    }
                },
                status=200,
            )

        async with AsyncQuantumClient(api_key=api_key) as client:
            # Query 10 jobs concurrently
            tasks = [client.get(f"job-{i}") for i in range(10)]

            jobs = await asyncio.gather(*tasks)

            assert len(jobs) == 10
            assert all(job.status == JobStatus.RUNNING for job in jobs)


# ============================================
# Context Manager Tests
# ============================================

@pytest.mark.asyncio
async def test_async_client_context_manager(api_key):
    """Test async client as context manager."""
    async with AsyncQuantumClient(api_key=api_key) as client:
        assert client._session is None or not client._session.closed

    assert client._closed


# ============================================
# Error Handling Tests
# ============================================

@pytest.mark.asyncio
async def test_async_server_error_with_retry(api_key, sample_script):
    """Test async handling of server errors with retry."""
    with aioresponses() as m:
        # First two requests fail
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={"error": "internal_error"},
            status=500,
        )
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={"error": "internal_error"},
            status=500,
        )

        # Third request succeeds
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "test",
                    "status": "PENDING",
                    "cloud": "aws",
                    "gpus": 8,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key, max_retries=3) as client:
            job = await client.submit(script=sample_script, gpus=8)
            assert job.id == "job-123"


@pytest.mark.asyncio
async def test_async_validation_error(api_key):
    """Test async handling of validation errors."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "error": "validation_error",
                "message": "Invalid GPU count",
                "field": "gpus",
            },
            status=400,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            with pytest.raises(ValidationError) as exc_info:
                await client.submit(script="test", gpus=-1)

            assert exc_info.value.field == "gpus"


# ============================================
# Clusters Tests
# ============================================

@pytest.mark.asyncio
async def test_async_list_clusters(api_key):
    """Test async listing available clusters."""
    with aioresponses() as m:
        m.get(
            "https://api.quantumhpc.com/api/v1/clusters",
            payload={
                "clusters": [
                    {
                        "name": "aws-us-east-1",
                        "cloud": "aws",
                        "region": "us-east-1",
                        "available_gpus": 128,
                        "gpu_types": ["a100", "h100"],
                        "queue_depth": 5,
                        "cost_per_gpu_hour": 3.50,
                    }
                ],
            },
            status=200,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            clusters = await client.clusters()

            assert clusters.total > 0
            assert len(clusters.clusters) > 0


# ============================================
# Parametrized Tests
# ============================================

@pytest.mark.asyncio
@pytest.mark.parametrize("gpu_count", [1, 2, 4, 8, 16])
async def test_async_submit_with_various_gpu_counts(api_key, sample_script, gpu_count):
    """Test async job submission with various GPU counts."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": f"job-{gpu_count}",
                    "name": "test",
                    "status": "PENDING",
                    "cloud": "aws",
                    "gpus": gpu_count,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            job = await client.submit(script=sample_script, gpus=gpu_count)
            assert job.id is not None


@pytest.mark.asyncio
@pytest.mark.parametrize("optimize_for", [
    OptimizeFor.COST,
    OptimizeFor.SPEED,
    OptimizeFor.RELIABILITY,
])
async def test_async_submit_with_optimization(api_key, sample_script, optimize_for):
    """Test async job submission with different optimization strategies."""
    with aioresponses() as m:
        m.post(
            "https://api.quantumhpc.com/api/v1/jobs",
            payload={
                "job": {
                    "id": "job-123",
                    "name": "test",
                    "status": "PENDING",
                    "cloud": "aws",
                    "gpus": 8,
                }
            },
            status=201,
        )

        async with AsyncQuantumClient(api_key=api_key) as client:
            job = await client.submit(
                script=sample_script,
                gpus=8,
                optimize_for=optimize_for,
            )
            assert job.id is not None
