"""Tests for constraint-related Pydantic models.

Simulates Go binary JSON output for ConstraintExpr, Chunk, Placement,
ResourceRequirement, and JobSpec integration with new fields.
"""

import pytest

import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

from hpcparser.models import (
    ConstraintExpr,
    Chunk,
    Placement,
    ResourceRequirement,
    RusageEntry,
    JobSpec,
)


# ---------------------------------------------------------------------------
# ConstraintExpr tests
# ---------------------------------------------------------------------------


class TestConstraintExprLeaf:
    """Leaf node deserialization and properties."""

    def test_simple_leaf(self):
        expr = ConstraintExpr.model_validate({"feature": "gpu"})
        assert expr.feature == "gpu"
        assert expr.op == ""
        assert expr.count == 0
        assert expr.is_leaf
        assert not expr.is_and
        assert not expr.is_or

    def test_leaf_with_count(self):
        expr = ConstraintExpr.model_validate({"feature": "gpu", "count": 2})
        assert expr.feature == "gpu"
        assert expr.count == 2
        assert expr.is_leaf

    def test_flat_features_single_leaf(self):
        expr = ConstraintExpr.model_validate({"feature": "haswell"})
        features, ok = expr.flat_features()
        assert ok is True
        assert features == ["haswell"]


class TestConstraintExprAnd:
    """AND operator deserialization."""

    def test_and_two_features(self):
        data = {
            "op": "&",
            "children": [
                {"feature": "gpu"},
                {"feature": "haswell"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        assert expr.is_and
        assert not expr.is_leaf
        assert len(expr.children) == 2
        assert expr.children[0].feature == "gpu"
        assert expr.children[1].feature == "haswell"

    def test_flat_features_and_chain(self):
        data = {
            "op": "&",
            "children": [
                {"feature": "gpu"},
                {"feature": "haswell"},
                {"feature": "infiniband"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        features, ok = expr.flat_features()
        assert ok is True
        assert features == ["gpu", "haswell", "infiniband"]


class TestConstraintExprOr:
    """OR operator deserialization."""

    def test_or_two_features(self):
        data = {
            "op": "|",
            "children": [
                {"feature": "a100"},
                {"feature": "v100"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        assert expr.is_or
        assert not expr.is_and
        assert len(expr.children) == 2

    def test_flat_features_or_returns_false(self):
        data = {
            "op": "|",
            "children": [
                {"feature": "a100"},
                {"feature": "v100"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        features, ok = expr.flat_features()
        assert ok is False
        assert features == []


class TestConstraintExprMatchOr:
    """MatchOr (bracket notation) deserialization."""

    def test_match_or(self):
        data = {
            "op": "match_or",
            "children": [
                {"feature": "rack1"},
                {"feature": "rack2"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        assert expr.is_match_or
        assert not expr.is_or
        assert len(expr.children) == 2

    def test_flat_features_match_or_returns_false(self):
        data = {
            "op": "match_or",
            "children": [
                {"feature": "rack1"},
                {"feature": "rack2"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        features, ok = expr.flat_features()
        assert ok is False


class TestConstraintExprNested:
    """Nested/recursive expression deserialization."""

    def test_and_with_nested_or(self):
        """gpu & (a100 | v100) -- nested OR inside AND."""
        data = {
            "op": "&",
            "children": [
                {"feature": "gpu"},
                {
                    "op": "|",
                    "children": [
                        {"feature": "a100"},
                        {"feature": "v100"},
                    ],
                },
            ],
            "raw": "gpu&(a100|v100)",
        }
        expr = ConstraintExpr.model_validate(data)
        assert expr.is_and
        assert expr.raw == "gpu&(a100|v100)"
        assert expr.children[0].is_leaf
        assert expr.children[1].is_or
        assert expr.children[1].children[0].feature == "a100"

    def test_flat_features_nested_returns_false(self):
        """Nested expressions are not flat."""
        data = {
            "op": "&",
            "children": [
                {"feature": "gpu"},
                {
                    "op": "|",
                    "children": [
                        {"feature": "a100"},
                        {"feature": "v100"},
                    ],
                },
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        features, ok = expr.flat_features()
        assert ok is False

    def test_count_on_leaf_in_tree(self):
        """gpu*2 & haswell -- count on leaf within AND."""
        data = {
            "op": "&",
            "children": [
                {"feature": "gpu", "count": 2},
                {"feature": "haswell"},
            ],
        }
        expr = ConstraintExpr.model_validate(data)
        assert expr.children[0].count == 2
        assert expr.children[0].is_leaf

    def test_extra_fields_ignored(self):
        expr = ConstraintExpr.model_validate({"feature": "gpu", "unknown_field": 42})
        assert expr.feature == "gpu"


# ---------------------------------------------------------------------------
# Chunk tests
# ---------------------------------------------------------------------------


class TestChunk:
    """PBS Chunk deserialization."""

    def test_basic_chunk(self):
        data = {"count": 4, "ncpus": 8, "mem": "16gb"}
        chunk = Chunk.model_validate(data)
        assert chunk.count == 4
        assert chunk.ncpus == 8
        assert chunk.mem == "16gb"
        assert chunk.ngpus == 0
        assert chunk.mpiprocs == 0
        assert chunk.custom == {}

    def test_gpu_chunk(self):
        data = {"count": 2, "ncpus": 4, "ngpus": 1, "mem": "8gb"}
        chunk = Chunk.model_validate(data)
        assert chunk.ngpus == 1

    def test_heterogeneous_with_custom(self):
        data = {
            "count": 1,
            "ncpus": 16,
            "mem": "32gb",
            "ngpus": 4,
            "mpiprocs": 16,
            "custom": {"arch": "linux", "interconnect": "hdr"},
        }
        chunk = Chunk.model_validate(data)
        assert chunk.mpiprocs == 16
        assert chunk.custom["arch"] == "linux"
        assert chunk.custom["interconnect"] == "hdr"

    def test_extra_fields_ignored(self):
        data = {"count": 1, "ncpus": 2, "some_future_field": True}
        chunk = Chunk.model_validate(data)
        assert chunk.count == 1


# ---------------------------------------------------------------------------
# Placement tests
# ---------------------------------------------------------------------------


class TestPlacement:
    """PBS Placement deserialization."""

    def test_scatter(self):
        p = Placement.model_validate({"arrangement": "scatter"})
        assert p.arrangement == "scatter"
        assert p.sharing == ""
        assert p.group_by == ""

    def test_pack_excl(self):
        p = Placement.model_validate({"arrangement": "pack", "sharing": "excl"})
        assert p.arrangement == "pack"
        assert p.sharing == "excl"

    def test_group_by(self):
        p = Placement.model_validate(
            {"arrangement": "scatter", "group_by": "switch"}
        )
        assert p.group_by == "switch"

    def test_extra_fields_ignored(self):
        p = Placement.model_validate({"arrangement": "free", "new_field": 99})
        assert p.arrangement == "free"


# ---------------------------------------------------------------------------
# ResourceRequirement tests
# ---------------------------------------------------------------------------


class TestResourceRequirement:
    """LSF ResourceRequirement deserialization."""

    def test_select_only(self):
        rr = ResourceRequirement.model_validate(
            {"select": "type==Linux && mem>4000", "raw": "select[type==Linux && mem>4000]"}
        )
        assert rr.select == "type==Linux && mem>4000"
        assert rr.raw.startswith("select[")

    def test_with_rusage(self):
        data = {
            "select": "ngpus>0",
            "order": "r15s:pg",
            "rusage": [
                {"resource": "mem", "value": "4096", "duration": 60},
                {"resource": "ngpus", "value": "2"},
            ],
            "span": "hosts=1",
            "same": "model",
            "raw": "select[ngpus>0] order[r15s:pg] rusage[mem=4096:duration=60,ngpus=2] span[hosts=1] same[model]",
        }
        rr = ResourceRequirement.model_validate(data)
        assert rr.order == "r15s:pg"
        assert rr.span == "hosts=1"
        assert rr.same == "model"
        assert len(rr.rusage) == 2
        assert rr.rusage[0].resource == "mem"
        assert rr.rusage[0].value == "4096"
        assert rr.rusage[0].duration == 60
        assert rr.rusage[0].decay == 0
        assert rr.rusage[1].resource == "ngpus"

    def test_rusage_with_decay(self):
        entry = RusageEntry.model_validate(
            {"resource": "tmp", "value": "1000", "duration": 120, "decay": 1}
        )
        assert entry.decay == 1
        assert entry.duration == 120


# ---------------------------------------------------------------------------
# JobSpec integration tests
# ---------------------------------------------------------------------------


class TestJobSpecConstraintIntegration:
    """JobSpec backward-compat and new field integration."""

    def test_jobspec_without_new_fields(self):
        """Existing JSON without constraint fields still works."""
        data = {
            "job_name": "test-job",
            "queue": "default",
            "resources": {"node_count": 2, "cpu_count": 4},
        }
        spec = JobSpec.model_validate(data)
        assert spec.job_name == "test-job"
        assert spec.constraint_expr is None
        assert spec.chunks is None
        assert spec.placement is None
        assert spec.resource_req is None

    def test_jobspec_with_constraint_expr(self):
        data = {
            "job_name": "slurm-job",
            "constraints": "gpu&haswell",
            "constraint_expr": {
                "op": "&",
                "children": [
                    {"feature": "gpu"},
                    {"feature": "haswell"},
                ],
                "raw": "gpu&haswell",
            },
        }
        spec = JobSpec.model_validate(data)
        assert spec.constraints == "gpu&haswell"
        assert spec.constraint_expr is not None
        assert spec.constraint_expr.is_and
        features, ok = spec.constraint_expr.flat_features()
        assert ok is True
        assert features == ["gpu", "haswell"]

    def test_jobspec_with_chunks_and_placement(self):
        data = {
            "job_name": "pbs-job",
            "chunks": [
                {"count": 2, "ncpus": 8, "mem": "16gb"},
                {"count": 1, "ncpus": 4, "ngpus": 2, "mem": "32gb"},
            ],
            "placement": {"arrangement": "scatter", "sharing": "excl"},
        }
        spec = JobSpec.model_validate(data)
        assert len(spec.chunks) == 2
        assert spec.chunks[0].ncpus == 8
        assert spec.chunks[1].ngpus == 2
        assert spec.placement.arrangement == "scatter"

    def test_jobspec_with_resource_req(self):
        data = {
            "job_name": "lsf-job",
            "resource_req": {
                "select": "ngpus>0",
                "rusage": [{"resource": "mem", "value": "4096"}],
                "raw": "select[ngpus>0] rusage[mem=4096]",
            },
        }
        spec = JobSpec.model_validate(data)
        assert spec.resource_req is not None
        assert spec.resource_req.select == "ngpus>0"
        assert len(spec.resource_req.rusage) == 1

    def test_jobspec_ignores_unknown_fields(self):
        """extra='ignore' on JobSpec still works with new fields."""
        data = {
            "job_name": "test",
            "completely_unknown_field": "should be ignored",
            "constraint_expr": {"feature": "gpu"},
        }
        spec = JobSpec.model_validate(data)
        assert spec.job_name == "test"
        assert spec.constraint_expr.feature == "gpu"
