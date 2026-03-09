"""Tests for hpcparser Pydantic models.

Ensures Python SDK models correctly deserialize Go JSON output,
especially fields with camelCase aliases.
"""

from hpcparser.models import JobSpec


def test_jobspec_gpu_type_from_go_json():
    """gpu_type round-trips from Go JSON output (camelCase alias)."""
    data = {
        "gpuCount": 4,
        "gpuType": "a100",
        "jobName": "gpu-job",
    }
    spec = JobSpec.model_validate(data)
    assert spec.gpu_type == "a100"
    assert spec.gpu_count == 4


def test_jobspec_gpu_type_default_empty():
    """gpu_type defaults to empty string when not in JSON."""
    spec = JobSpec.model_validate({})
    assert spec.gpu_type == ""


def test_jobspec_gpu_type_snake_case():
    """gpu_type accessible via snake_case field name."""
    spec = JobSpec(gpu_type="h100", gpu_count=8)
    assert spec.gpu_type == "h100"


def test_jobspec_gpu_type_serialization():
    """gpu_type included in serialized output."""
    spec = JobSpec.model_validate({"gpuType": "v100", "gpuCount": 2})
    dumped = spec.model_dump(by_alias=True)
    assert dumped["gpuType"] == "v100"
