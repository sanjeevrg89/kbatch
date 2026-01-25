"""
Pytest fixtures for QuantumHPC SDK tests.
"""

import json
import pytest
import responses
from datetime import datetime
from typing import Dict, List, Optional

from quantumhpc.models import JobStatus, CloudProvider, WorkloadType


# ============================================
# Mock API Server
# ============================================

class MockQuantumAPI:
    """Mock QuantumHPC API for testing."""

    def __init__(self):
        self.jobs: Dict[str, Dict] = {}
        self.job_counter = 1
        self.rate_limit_hits = 0
        self.should_rate_limit = False

    def add_job(
        self,
        job_id: Optional[str] = None,
        name: str = "test-job",
        status: JobStatus = JobStatus.PENDING,
        cloud: CloudProvider = CloudProvider.AWS,
        gpus: int = 8,
    ) -> Dict:
        """Add a mock job to the API."""
        if job_id is None:
            job_id = f"job-{self.job_counter}"
            self.job_counter += 1

        job = {
            "id": job_id,
            "name": name,
            "status": status.value,
            "cloud": cloud.value,
            "region": "us-east-1",
            "workload_type": "pytorch",
            "submit_time": datetime.now().isoformat(),
            "nodes": 1,
            "gpus": gpus,
            "cpus": 8,
            "memory_gb": 64,
            "cost": 12.50,
            "duration_seconds": 3600,
        }

        self.jobs[job_id] = job
        return job

    def get_job(self, job_id: str) -> Optional[Dict]:
        """Get a job by ID."""
        return self.jobs.get(job_id)

    def list_jobs(
        self,
        status: Optional[str] = None,
        limit: int = 50,
        offset: int = 0,
    ) -> Dict:
        """List jobs with filters."""
        jobs = list(self.jobs.values())

        if status:
            jobs = [j for j in jobs if j["status"] == status]

        total = len(jobs)
        jobs = jobs[offset:offset + limit]

        return {
            "jobs": jobs,
            "total": total,
            "page": 1,
            "per_page": limit,
        }

    def set_rate_limit(self, enabled: bool):
        """Enable/disable rate limiting."""
        self.should_rate_limit = enabled

    def clear(self):
        """Clear all jobs."""
        self.jobs.clear()
        self.job_counter = 1


# ============================================
# Pytest Fixtures
# ============================================

@pytest.fixture
def mock_api():
    """Provide a mock API instance."""
    return MockQuantumAPI()


@pytest.fixture
def mock_responses():
    """Activate responses for mocking HTTP requests."""
    with responses.RequestsMock() as rsps:
        yield rsps


@pytest.fixture
def setup_mock_api(mock_responses, mock_api):
    """Setup responses mocks for QuantumHPC API endpoints."""
    base_url = "https://api.quantumhpc.com/api/v1"

    # POST /jobs - Submit job
    def submit_job_callback(request):
        if mock_api.should_rate_limit:
            mock_api.rate_limit_hits += 1
            if mock_api.rate_limit_hits > 2:
                return (429, {}, json.dumps({
                    "error": "rate_limit_exceeded",
                    "message": "Too many requests"
                }))

        body = json.loads(request.body)
        job = mock_api.add_job(
            name=body.get("name", "test-job"),
            status=JobStatus.PENDING,
        )

        return (201, {}, json.dumps({"job": job}))

    mock_responses.add_callback(
        responses.POST,
        f"{base_url}/jobs",
        callback=submit_job_callback,
        content_type="application/json",
    )

    # GET /jobs - List jobs
    def list_jobs_callback(request):
        params = {k: v[0] for k, v in request.params.items()}
        result = mock_api.list_jobs(
            status=params.get("status"),
            limit=int(params.get("limit", 50)),
            offset=int(params.get("offset", 0)),
        )
        return (200, {}, json.dumps(result))

    mock_responses.add_callback(
        responses.GET,
        f"{base_url}/jobs",
        callback=list_jobs_callback,
        content_type="application/json",
    )

    # GET /jobs/{id} - Get job
    def get_job_callback(request):
        job_id = request.url.split("/")[-1]
        job = mock_api.get_job(job_id)

        if job is None:
            return (404, {}, json.dumps({
                "error": "not_found",
                "message": f"Job {job_id} not found"
            }))

        return (200, {}, json.dumps({"job": job}))

    mock_responses.add_callback(
        responses.GET,
        responses.matchers.path_matcher(f"/api/v1/jobs/[^/]+$"),
        callback=get_job_callback,
        content_type="application/json",
    )

    # POST /jobs/{id}/cancel - Cancel job
    def cancel_job_callback(request):
        job_id = request.url.split("/")[-2]
        job = mock_api.get_job(job_id)

        if job is None:
            return (404, {}, json.dumps({
                "error": "not_found",
                "message": f"Job {job_id} not found"
            }))

        job["status"] = "CANCELLED"
        return (200, {}, json.dumps({"status": "ok"}))

    mock_responses.add_callback(
        responses.POST,
        responses.matchers.path_matcher(f"/api/v1/jobs/[^/]+/cancel$"),
        callback=cancel_job_callback,
        content_type="application/json",
    )

    # GET /jobs/{id}/logs - Get logs
    def get_logs_callback(request):
        job_id = request.url.split("/")[-2]
        job = mock_api.get_job(job_id)

        if job is None:
            return (404, {}, json.dumps({
                "error": "not_found",
                "message": f"Job {job_id} not found"
            }))

        logs = [
            "Starting job...",
            "Loading model...",
            "Training epoch 1/10...",
            "Training complete!",
        ]

        return (200, {}, json.dumps({"logs": logs}))

    mock_responses.add_callback(
        responses.GET,
        responses.matchers.path_matcher(f"/api/v1/jobs/[^/]+/logs$"),
        callback=get_logs_callback,
        content_type="application/json",
    )

    # GET /clusters - List clusters
    mock_responses.add(
        responses.GET,
        f"{base_url}/clusters",
        json={
            "clusters": [
                {
                    "name": "aws-us-east-1",
                    "cloud": "aws",
                    "region": "us-east-1",
                    "available_gpus": 128,
                    "gpu_types": ["a100", "h100"],
                    "queue_depth": 5,
                    "cost_per_gpu_hour": 3.50,
                },
            ],
        },
        status=200,
    )

    return mock_api


@pytest.fixture
def api_key():
    """Provide a valid API key."""
    return "qhpc_test_key_123456789"


@pytest.fixture
def invalid_api_key():
    """Provide an invalid API key."""
    return "invalid_key"


@pytest.fixture
def sample_script():
    """Provide a sample training script."""
    return """#!/bin/bash
#SBATCH --gres=gpu:8
#SBATCH --nodes=2

python train.py --epochs 10
"""


@pytest.fixture
def sample_job_data():
    """Provide sample job data."""
    return {
        "id": "job-123",
        "name": "test-job",
        "status": "PENDING",
        "cloud": "aws",
        "region": "us-east-1",
        "workload_type": "pytorch",
        "submit_time": "2024-01-01T00:00:00Z",
        "start_time": None,
        "end_time": None,
        "nodes": 2,
        "gpus": 16,
        "cpus": 32,
        "memory_gb": 128,
        "cost": 0.0,
        "duration_seconds": None,
        "gpu_utilization": None,
        "metadata": {},
    }


@pytest.fixture
def mock_auth_error(mock_responses):
    """Mock authentication error."""
    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={"error": "unauthorized"},
        status=401,
    )


@pytest.fixture
def mock_rate_limit_error(mock_responses):
    """Mock rate limit error."""
    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={"error": "rate_limit_exceeded"},
        status=429,
        headers={"Retry-After": "60"},
    )


@pytest.fixture
def mock_server_error(mock_responses):
    """Mock server error."""
    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={"error": "internal_server_error"},
        status=500,
    )


@pytest.fixture
def mock_validation_error(mock_responses):
    """Mock validation error."""
    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={
            "error": "validation_error",
            "message": "Invalid parameter",
            "field": "gpus",
        },
        status=400,
    )


# ============================================
# Async Fixtures
# ============================================

@pytest.fixture
async def async_mock_api():
    """Provide an async mock API instance."""
    return MockQuantumAPI()


# ============================================
# Parametrized Test Data
# ============================================

@pytest.fixture(params=[
    (JobStatus.PENDING, "job should be pending"),
    (JobStatus.RUNNING, "job should be running"),
    (JobStatus.COMPLETED, "job should be completed"),
    (JobStatus.FAILED, "job should be failed"),
])
def job_status_param(request):
    """Parametrize job status tests."""
    return request.param


@pytest.fixture(params=[1, 2, 4, 8, 16])
def gpu_count_param(request):
    """Parametrize GPU count tests."""
    return request.param


@pytest.fixture(params=[
    CloudProvider.AWS,
    CloudProvider.GCP,
    CloudProvider.AZURE,
])
def cloud_provider_param(request):
    """Parametrize cloud provider tests."""
    return request.param
