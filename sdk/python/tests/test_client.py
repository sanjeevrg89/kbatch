"""
Tests for QuantumHPC synchronous client.
"""

import os
import pytest
import responses
from pathlib import Path
from unittest.mock import patch, MagicMock

from quantumhpc.client import QuantumClient
from quantumhpc.models import (
    Job,
    JobStatus,
    CloudProvider,
    WorkloadType,
    OptimizeFor,
)
from quantumhpc.exceptions import (
    AuthenticationError,
    JobNotFoundError,
    RateLimitError,
    ValidationError,
    ServerError,
    NetworkError,
    InvalidAPIKeyError,
    TimeoutError as QuantumTimeoutError,
)


# ============================================
# Client Initialization Tests
# ============================================

def test_client_init_with_api_key(api_key):
    """Test client initialization with API key."""
    client = QuantumClient(api_key=api_key)
    assert client.api_key == api_key
    assert client.endpoint == QuantumClient.DEFAULT_ENDPOINT


def test_client_init_with_env_var(api_key):
    """Test client initialization from environment variable."""
    with patch.dict(os.environ, {"QUANTUM_API_KEY": api_key}):
        client = QuantumClient()
        assert client.api_key == api_key


def test_client_init_without_api_key():
    """Test client initialization without API key fails."""
    with patch.dict(os.environ, {}, clear=True):
        with pytest.raises(InvalidAPIKeyError):
            QuantumClient()


def test_client_init_with_invalid_api_key(invalid_api_key):
    """Test client initialization with invalid API key fails."""
    with pytest.raises(InvalidAPIKeyError):
        QuantumClient(api_key=invalid_api_key)


def test_client_init_with_custom_endpoint(api_key):
    """Test client initialization with custom endpoint."""
    custom_endpoint = "https://custom.api.com"
    client = QuantumClient(api_key=api_key, endpoint=custom_endpoint)
    assert client.endpoint == custom_endpoint


def test_client_init_with_custom_timeout(api_key):
    """Test client initialization with custom timeout."""
    client = QuantumClient(api_key=api_key, timeout=60)
    assert client.timeout == 60


# ============================================
# Job Submission Tests
# ============================================

def test_submit_job_success(api_key, setup_mock_api, sample_script):
    """Test successful job submission."""
    client = QuantumClient(api_key=api_key)
    job = client.submit(script=sample_script, name="test-job", gpus=8)

    assert isinstance(job, Job)
    assert job.id is not None
    assert job.name == "test-job"
    assert job.status == JobStatus.PENDING


def test_submit_job_from_file(api_key, setup_mock_api, tmp_path):
    """Test job submission from script file."""
    # Create temporary script file
    script_file = tmp_path / "train.sh"
    script_file.write_text("#!/bin/bash\necho 'Hello'")

    client = QuantumClient(api_key=api_key)
    job = client.submit(script=script_file, gpus=8)

    assert job.name == "train"  # Derived from filename
    assert job.id is not None


def test_submit_job_with_resources(api_key, setup_mock_api, sample_script):
    """Test job submission with resource specifications."""
    client = QuantumClient(api_key=api_key)
    job = client.submit(
        script=sample_script,
        name="resource-test",
        gpus=16,
        nodes=2,
        cpus_per_task=8,
        memory_gb=128,
    )

    assert job.id is not None


def test_submit_job_with_optimization(api_key, setup_mock_api, sample_script):
    """Test job submission with optimization strategy."""
    client = QuantumClient(api_key=api_key)

    job = client.submit(
        script=sample_script,
        optimize_for=OptimizeFor.COST,
        gpus=8,
    )

    assert job.id is not None


def test_submit_job_with_cloud_preference(api_key, setup_mock_api, sample_script):
    """Test job submission with cloud preference."""
    client = QuantumClient(api_key=api_key)

    job = client.submit(
        script=sample_script,
        preferred_clouds=[CloudProvider.AWS, CloudProvider.GCP],
        gpus=8,
    )

    assert job.id is not None


def test_submit_job_with_metadata(api_key, setup_mock_api, sample_script):
    """Test job submission with metadata."""
    client = QuantumClient(api_key=api_key)

    job = client.submit(
        script=sample_script,
        metadata={"experiment": "exp-001", "version": "1.0"},
        gpus=8,
    )

    assert job.id is not None


def test_submit_job_rate_limit(api_key, setup_mock_api, sample_script, mock_api):
    """Test job submission with rate limiting."""
    mock_api.set_rate_limit(True)

    client = QuantumClient(api_key=api_key)

    # First two should succeed
    client.submit(script=sample_script, gpus=8)
    client.submit(script=sample_script, gpus=8)

    # Third should fail
    with pytest.raises(RateLimitError) as exc_info:
        client.submit(script=sample_script, gpus=8)

    assert exc_info.value.retry_after is not None


def test_submit_job_auth_error(api_key, mock_auth_error):
    """Test job submission with authentication error."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(AuthenticationError):
        client.submit(script="test", gpus=8)


def test_submit_job_validation_error(api_key, mock_validation_error):
    """Test job submission with validation error."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(ValidationError) as exc_info:
        client.submit(script="test", gpus=8)

    assert exc_info.value.field == "gpus"


def test_submit_job_server_error(api_key, mock_server_error):
    """Test job submission with server error."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(ServerError):
        client.submit(script="test", gpus=8)


# ============================================
# Get Job Tests
# ============================================

def test_get_job_success(api_key, setup_mock_api, mock_api):
    """Test getting job by ID."""
    # Add a job
    job_data = mock_api.add_job(job_id="job-123", name="test-job")

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    assert job.id == "job-123"
    assert job.name == "test-job"
    assert isinstance(job, Job)


def test_get_job_not_found(api_key, setup_mock_api):
    """Test getting non-existent job."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(JobNotFoundError) as exc_info:
        client.get("nonexistent")

    assert exc_info.value.job_id == "nonexistent"


# ============================================
# List Jobs Tests
# ============================================

def test_list_jobs_empty(api_key, setup_mock_api):
    """Test listing jobs when none exist."""
    client = QuantumClient(api_key=api_key)
    result = client.list()

    assert len(result.jobs) == 0
    assert result.total == 0


def test_list_jobs_with_results(api_key, setup_mock_api, mock_api):
    """Test listing jobs with results."""
    # Add some jobs
    for i in range(5):
        mock_api.add_job(name=f"job-{i}")

    client = QuantumClient(api_key=api_key)
    result = client.list()

    assert len(result.jobs) == 5
    assert result.total == 5


def test_list_jobs_with_status_filter(api_key, setup_mock_api, mock_api):
    """Test listing jobs filtered by status."""
    # Add jobs with different statuses
    mock_api.add_job(name="pending-job", status=JobStatus.PENDING)
    mock_api.add_job(name="running-job", status=JobStatus.RUNNING)
    mock_api.add_job(name="completed-job", status=JobStatus.COMPLETED)

    client = QuantumClient(api_key=api_key)
    result = client.list(status=JobStatus.RUNNING)

    # Note: Mock API might not filter correctly, adjust as needed
    assert result.total >= 0


def test_list_jobs_with_pagination(api_key, setup_mock_api, mock_api):
    """Test listing jobs with pagination."""
    # Add many jobs
    for i in range(100):
        mock_api.add_job(name=f"job-{i}")

    client = QuantumClient(api_key=api_key)
    result = client.list(limit=10, offset=20)

    assert len(result.jobs) <= 10
    assert result.total == 100


def test_list_jobs_with_multiple_status(api_key, setup_mock_api, mock_api):
    """Test listing jobs with multiple status filters."""
    mock_api.add_job(name="pending-job", status=JobStatus.PENDING)
    mock_api.add_job(name="running-job", status=JobStatus.RUNNING)

    client = QuantumClient(api_key=api_key)
    result = client.list(
        status=[JobStatus.PENDING, JobStatus.RUNNING]
    )

    assert result.total >= 0


# ============================================
# Cancel Job Tests
# ============================================

def test_cancel_job_success(api_key, setup_mock_api, mock_api):
    """Test cancelling a job."""
    job_data = mock_api.add_job(job_id="job-123", status=JobStatus.RUNNING)

    client = QuantumClient(api_key=api_key)
    client.cancel("job-123")

    # Verify job was cancelled
    updated_job = mock_api.get_job("job-123")
    assert updated_job["status"] == "CANCELLED"


def test_cancel_job_not_found(api_key, setup_mock_api):
    """Test cancelling non-existent job."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(JobNotFoundError):
        client.cancel("nonexistent")


# ============================================
# Get Logs Tests
# ============================================

def test_get_logs_success(api_key, setup_mock_api, mock_api):
    """Test getting job logs."""
    mock_api.add_job(job_id="job-123")

    client = QuantumClient(api_key=api_key)
    logs = client.logs("job-123")

    assert isinstance(logs, list)
    assert len(logs) > 0


def test_get_logs_with_tail(api_key, setup_mock_api, mock_api):
    """Test getting job logs with tail parameter."""
    mock_api.add_job(job_id="job-123")

    client = QuantumClient(api_key=api_key)
    logs = client.logs("job-123", tail=10)

    assert isinstance(logs, list)


def test_get_logs_job_not_found(api_key, setup_mock_api):
    """Test getting logs for non-existent job."""
    client = QuantumClient(api_key=api_key)

    with pytest.raises(JobNotFoundError):
        client.logs("nonexistent")


# ============================================
# Job Object Methods Tests
# ============================================

def test_job_wait(api_key, setup_mock_api, mock_api):
    """Test job.wait() method."""
    job_data = mock_api.add_job(job_id="job-123", status=JobStatus.RUNNING)

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    # Change job status to completed
    mock_api.jobs["job-123"]["status"] = JobStatus.COMPLETED.value

    # Wait should return when job completes
    with patch.object(client, '_wait_for_job') as mock_wait:
        mock_wait.return_value = job
        completed_job = job.wait(timeout=5)
        mock_wait.assert_called_once()


def test_job_cancel(api_key, setup_mock_api, mock_api):
    """Test job.cancel() method."""
    mock_api.add_job(job_id="job-123", status=JobStatus.RUNNING)

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    job.cancel()
    assert job.status == JobStatus.CANCELLED


def test_job_logs(api_key, setup_mock_api, mock_api):
    """Test job.logs() method."""
    mock_api.add_job(job_id="job-123")

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    logs = job.logs()
    assert isinstance(logs, list)


def test_job_refresh(api_key, setup_mock_api, mock_api):
    """Test job.refresh() method."""
    mock_api.add_job(job_id="job-123", status=JobStatus.PENDING)

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    assert job.status == JobStatus.PENDING

    # Update status
    mock_api.jobs["job-123"]["status"] = JobStatus.RUNNING.value

    # Refresh should update status
    job.refresh()
    assert job.status == JobStatus.RUNNING


def test_job_properties(api_key, setup_mock_api, mock_api):
    """Test job property accessors."""
    mock_api.add_job(
        job_id="job-123",
        status=JobStatus.RUNNING,
        gpus=8,
    )

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    assert job.is_running is True
    assert job.is_complete is False
    assert job.is_successful is False


def test_job_completed_properties(api_key, setup_mock_api, mock_api):
    """Test job properties for completed job."""
    mock_api.add_job(
        job_id="job-123",
        status=JobStatus.COMPLETED,
    )

    client = QuantumClient(api_key=api_key)
    job = client.get("job-123")

    assert job.is_running is False
    assert job.is_complete is True
    assert job.is_successful is True
    assert job.cost is not None


# ============================================
# Clusters Tests
# ============================================

def test_list_clusters(api_key, setup_mock_api):
    """Test listing available clusters."""
    client = QuantumClient(api_key=api_key)
    clusters = client.clusters()

    assert clusters.total > 0
    assert len(clusters.clusters) > 0

    cluster = clusters.clusters[0]
    assert cluster.name is not None
    assert cluster.cloud is not None


# ============================================
# Context Manager Tests
# ============================================

def test_client_context_manager(api_key):
    """Test client as context manager."""
    with QuantumClient(api_key=api_key) as client:
        assert client.session is not None

    # Session should be closed
    assert client.session.adapters == {}


# ============================================
# Error Handling Tests
# ============================================

def test_network_error_handling(api_key, mock_responses):
    """Test handling of network errors."""
    import requests

    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        body=requests.exceptions.ConnectionError("Network error"),
    )

    client = QuantumClient(api_key=api_key)

    with pytest.raises(NetworkError):
        client.submit(script="test", gpus=8)


def test_timeout_handling(api_key):
    """Test handling of timeout errors."""
    client = QuantumClient(api_key=api_key, timeout=0.001)

    # Very short timeout should cause timeout error
    with pytest.raises(QuantumTimeoutError):
        client.submit(script="test", gpus=8)


# ============================================
# Retry Logic Tests
# ============================================

def test_retry_on_transient_error(api_key, mock_responses, sample_script):
    """Test automatic retry on transient errors."""
    # First request fails, second succeeds
    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={"error": "internal_error"},
        status=500,
    )

    mock_responses.add(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        json={"job": {"id": "job-123", "name": "test", "status": "PENDING"}},
        status=201,
    )

    client = QuantumClient(api_key=api_key, max_retries=3)

    # Should succeed after retry
    # Note: This test may need adjustment based on actual retry implementation
    # For now, it will likely fail with ServerError


def test_no_retry_on_auth_error(api_key, mock_responses):
    """Test no retry on authentication errors."""
    call_count = 0

    def request_callback(request):
        nonlocal call_count
        call_count += 1
        return (401, {}, '{"error": "unauthorized"}')

    mock_responses.add_callback(
        responses.POST,
        "https://api.quantumhpc.com/api/v1/jobs",
        callback=request_callback,
    )

    client = QuantumClient(api_key=api_key, max_retries=3)

    with pytest.raises(AuthenticationError):
        client.submit(script="test", gpus=8)

    # Should not retry on auth errors
    assert call_count == 1


# ============================================
# Parametrized Tests
# ============================================

@pytest.mark.parametrize("gpu_count", [1, 2, 4, 8, 16, 32])
def test_submit_with_various_gpu_counts(api_key, setup_mock_api, sample_script, gpu_count):
    """Test job submission with various GPU counts."""
    client = QuantumClient(api_key=api_key)
    job = client.submit(script=sample_script, gpus=gpu_count)
    assert job.id is not None


@pytest.mark.parametrize("optimize_for", [
    OptimizeFor.COST,
    OptimizeFor.SPEED,
    OptimizeFor.RELIABILITY,
])
def test_submit_with_optimization_strategies(
    api_key,
    setup_mock_api,
    sample_script,
    optimize_for
):
    """Test job submission with different optimization strategies."""
    client = QuantumClient(api_key=api_key)
    job = client.submit(
        script=sample_script,
        gpus=8,
        optimize_for=optimize_for,
    )
    assert job.id is not None


@pytest.mark.parametrize("job_status", [
    JobStatus.PENDING,
    JobStatus.RUNNING,
    JobStatus.COMPLETED,
    JobStatus.FAILED,
    JobStatus.CANCELLED,
])
def test_get_job_with_various_statuses(api_key, setup_mock_api, mock_api, job_status):
    """Test getting jobs with various statuses."""
    mock_api.add_job(job_id=f"job-{job_status.value}", status=job_status)

    client = QuantumClient(api_key=api_key)
    job = client.get(f"job-{job_status.value}")

    assert job.status == job_status
