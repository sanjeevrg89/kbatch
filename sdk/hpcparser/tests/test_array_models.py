"""Tests for ArrayRange and ArraySpec Pydantic models.

Simulates Go binary JSON output for array job specifications and verifies
round-trip serialization, count computation, and JobSpec integration.
"""

import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

from hpcparser.models import ArrayRange, ArraySpec, JobSpec


# ---------------------------------------------------------------------------
# ArrayRange tests
# ---------------------------------------------------------------------------


class TestArrayRange:
    """ArrayRange deserialization and round-trip."""

    def test_defaults(self):
        r = ArrayRange.model_validate({})
        assert r.start == 0
        assert r.end == 0
        assert r.step == 0

    def test_basic_range(self):
        r = ArrayRange.model_validate({"start": 1, "end": 10, "step": 2})
        assert r.start == 1
        assert r.end == 10
        assert r.step == 2

    def test_round_trip(self):
        data = {"start": 0, "end": 99, "step": 5}
        r = ArrayRange.model_validate(data)
        dumped = r.model_dump()
        assert dumped["start"] == 0
        assert dumped["end"] == 99
        assert dumped["step"] == 5
        r2 = ArrayRange.model_validate(dumped)
        assert r2 == r

    def test_extra_fields_ignored(self):
        r = ArrayRange.model_validate({"start": 1, "end": 5, "future_field": True})
        assert r.start == 1
        assert r.end == 5


# ---------------------------------------------------------------------------
# ArraySpec tests
# ---------------------------------------------------------------------------


class TestArraySpec:
    """ArraySpec deserialization, count property, and round-trip."""

    def test_defaults(self):
        spec = ArraySpec.model_validate({})
        assert spec.ranges is None
        assert spec.throttle == 0
        assert spec.name == ""
        assert spec.raw == ""
        assert spec.count == 0

    def test_single_range(self):
        data = {
            "ranges": [{"start": 1, "end": 10}],
            "raw": "1-10",
        }
        spec = ArraySpec.model_validate(data)
        assert len(spec.ranges) == 1
        assert spec.ranges[0].start == 1
        assert spec.ranges[0].end == 10
        assert spec.raw == "1-10"

    def test_count_simple(self):
        """1-10 should produce 10 indices."""
        data = {"ranges": [{"start": 1, "end": 10}]}
        spec = ArraySpec.model_validate(data)
        assert spec.count == 10

    def test_count_with_step(self):
        """1-10:2 should produce 5 indices (1,3,5,7,9)."""
        data = {"ranges": [{"start": 1, "end": 10, "step": 2}]}
        spec = ArraySpec.model_validate(data)
        assert spec.count == 5

    def test_count_multi_range(self):
        """1-5,10-20 should produce 5 + 11 = 16 indices."""
        data = {
            "ranges": [
                {"start": 1, "end": 5},
                {"start": 10, "end": 20},
            ],
        }
        spec = ArraySpec.model_validate(data)
        assert spec.count == 16

    def test_count_empty_ranges(self):
        spec = ArraySpec.model_validate({"ranges": []})
        assert spec.count == 0

    def test_throttle(self):
        data = {
            "ranges": [{"start": 0, "end": 99}],
            "throttle": 10,
            "raw": "0-99%10",
        }
        spec = ArraySpec.model_validate(data)
        assert spec.throttle == 10
        assert spec.count == 100

    def test_lsf_name(self):
        data = {
            "ranges": [{"start": 1, "end": 100}],
            "name": "myjob",
            "throttle": 5,
            "raw": "myjob[1-100]%5",
        }
        spec = ArraySpec.model_validate(data)
        assert spec.name == "myjob"

    def test_round_trip(self):
        data = {
            "ranges": [
                {"start": 1, "end": 10, "step": 2},
                {"start": 20, "end": 30},
            ],
            "throttle": 5,
            "raw": "1-10:2,20-30%5",
        }
        spec = ArraySpec.model_validate(data)
        dumped = spec.model_dump()
        spec2 = ArraySpec.model_validate(dumped)
        assert spec2.count == spec.count
        assert spec2.throttle == spec.throttle
        assert spec2.raw == spec.raw
        assert len(spec2.ranges) == 2

    def test_extra_fields_ignored(self):
        data = {
            "ranges": [{"start": 1, "end": 5}],
            "unknown_field": 42,
        }
        spec = ArraySpec.model_validate(data)
        assert spec.count == 5

    def test_count_zero_index(self):
        """0-0 should produce 1 index."""
        data = {"ranges": [{"start": 0, "end": 0}]}
        spec = ArraySpec.model_validate(data)
        assert spec.count == 1


# ---------------------------------------------------------------------------
# JobSpec integration tests
# ---------------------------------------------------------------------------


class TestJobSpecArrayIntegration:
    """JobSpec with array_spec field."""

    def test_jobspec_without_array_spec(self):
        data = {"job_name": "test-job"}
        spec = JobSpec.model_validate(data)
        assert spec.array_spec is None

    def test_jobspec_with_array_spec(self):
        data = {
            "job_name": "array-job",
            "array_index": "1-100:2",
            "array_spec": {
                "ranges": [{"start": 1, "end": 100, "step": 2}],
                "throttle": 10,
                "raw": "1-100:2%10",
            },
        }
        spec = JobSpec.model_validate(data)
        assert spec.array_index == "1-100:2"
        assert spec.array_spec is not None
        assert spec.array_spec.count == 50
        assert spec.array_spec.throttle == 10

    def test_jobspec_array_spec_none_when_absent(self):
        """array_spec should be None when not present in JSON."""
        data = {
            "job_name": "simple-job",
            "resources": {"node_count": 1},
        }
        spec = JobSpec.model_validate(data)
        assert spec.array_spec is None
