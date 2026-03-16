"""Tests for DependencyExpr Pydantic model.

Simulates Go binary JSON output for dependency expressions and verifies
round-trip serialization, recursive deserialization, and JobSpec integration.
"""

import sys, os
sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))

from hpcparser.models import DependencyExpr, JobSpec


# ---------------------------------------------------------------------------
# DependencyExpr leaf node tests
# ---------------------------------------------------------------------------


class TestDependencyExprLeaf:
    """Leaf node deserialization and properties."""

    def test_simple_afterok(self):
        expr = DependencyExpr.model_validate({"type": "afterok", "targets": ["12345"]})
        assert expr.type == "afterok"
        assert expr.targets == ["12345"]
        assert expr.op == ""
        assert expr.is_leaf

    def test_singleton(self):
        expr = DependencyExpr.model_validate({"type": "singleton"})
        assert expr.type == "singleton"
        assert expr.targets is None
        assert expr.is_leaf

    def test_afterany_multiple_targets(self):
        expr = DependencyExpr.model_validate(
            {"type": "afterany", "targets": ["100", "200", "300"]}
        )
        assert expr.type == "afterany"
        assert len(expr.targets) == 3
        assert expr.is_leaf

    def test_afterfail(self):
        expr = DependencyExpr.model_validate({"type": "afterfail", "targets": ["999"]})
        assert expr.type == "afterfail"
        assert expr.is_leaf

    def test_afterstart(self):
        expr = DependencyExpr.model_validate({"type": "afterstart", "targets": ["42"]})
        assert expr.type == "afterstart"

    def test_aftercorr(self):
        expr = DependencyExpr.model_validate({"type": "aftercorr", "targets": ["55"]})
        assert expr.type == "aftercorr"

    def test_before_types(self):
        for dep_type in ["before", "beforeok", "beforefail"]:
            expr = DependencyExpr.model_validate({"type": dep_type, "targets": ["1"]})
            assert expr.type == dep_type
            assert expr.is_leaf

    def test_empty_is_not_leaf(self):
        expr = DependencyExpr.model_validate({})
        assert not expr.is_leaf
        assert expr.op == ""
        assert expr.type == ""

    def test_negate(self):
        expr = DependencyExpr.model_validate({"type": "afterok", "negate": True})
        assert expr.negate is True
        assert expr.is_leaf

    def test_exit_code(self):
        expr = DependencyExpr.model_validate(
            {"type": "afterok", "targets": ["1"], "exit_code": 42}
        )
        assert expr.exit_code == 42


# ---------------------------------------------------------------------------
# DependencyExpr interior node tests
# ---------------------------------------------------------------------------


class TestDependencyExprInterior:
    """Interior (operator) node deserialization."""

    def test_and_two_deps(self):
        data = {
            "op": "and",
            "children": [
                {"type": "afterok", "targets": ["100"]},
                {"type": "afterok", "targets": ["200"]},
            ],
        }
        expr = DependencyExpr.model_validate(data)
        assert expr.op == "and"
        assert not expr.is_leaf
        assert len(expr.children) == 2
        assert expr.children[0].type == "afterok"
        assert expr.children[1].targets == ["200"]

    def test_or_two_deps(self):
        data = {
            "op": "or",
            "children": [
                {"type": "afterok", "targets": ["100"]},
                {"type": "afterfail", "targets": ["200"]},
            ],
        }
        expr = DependencyExpr.model_validate(data)
        assert expr.op == "or"
        assert not expr.is_leaf
        assert len(expr.children) == 2

    def test_not_single_child(self):
        data = {
            "op": "not",
            "children": [
                {"type": "afterok", "targets": ["100"]},
            ],
        }
        expr = DependencyExpr.model_validate(data)
        assert expr.op == "not"
        assert len(expr.children) == 1
        assert expr.children[0].is_leaf


# ---------------------------------------------------------------------------
# DependencyExpr nested/recursive tests
# ---------------------------------------------------------------------------


class TestDependencyExprNested:
    """Nested/recursive expression deserialization."""

    def test_and_with_nested_or(self):
        """afterok(100) AND (afterfail(200) OR afterany(300))"""
        data = {
            "op": "and",
            "children": [
                {"type": "afterok", "targets": ["100"]},
                {
                    "op": "or",
                    "children": [
                        {"type": "afterfail", "targets": ["200"]},
                        {"type": "afterany", "targets": ["300"]},
                    ],
                },
            ],
            "raw": "afterok:100,afterfail:200?afterany:300",
        }
        expr = DependencyExpr.model_validate(data)
        assert expr.op == "and"
        assert expr.raw == "afterok:100,afterfail:200?afterany:300"
        assert expr.children[0].is_leaf
        assert expr.children[0].type == "afterok"
        assert expr.children[1].op == "or"
        assert expr.children[1].children[0].type == "afterfail"
        assert expr.children[1].children[1].type == "afterany"

    def test_three_level_nesting(self):
        """NOT(AND(afterok(1), OR(afterfail(2), afterany(3))))"""
        data = {
            "op": "not",
            "children": [
                {
                    "op": "and",
                    "children": [
                        {"type": "afterok", "targets": ["1"]},
                        {
                            "op": "or",
                            "children": [
                                {"type": "afterfail", "targets": ["2"]},
                                {"type": "afterany", "targets": ["3"]},
                            ],
                        },
                    ],
                },
            ],
        }
        expr = DependencyExpr.model_validate(data)
        assert expr.op == "not"
        assert expr.children[0].op == "and"
        assert expr.children[0].children[1].op == "or"
        assert expr.children[0].children[1].children[0].type == "afterfail"


# ---------------------------------------------------------------------------
# Round-trip tests
# ---------------------------------------------------------------------------


class TestDependencyExprRoundTrip:
    """JSON round-trip through model_validate -> model_dump."""

    def test_leaf_round_trip(self):
        data = {"type": "afterok", "targets": ["100", "200"]}
        expr = DependencyExpr.model_validate(data)
        dumped = expr.model_dump()
        expr2 = DependencyExpr.model_validate(dumped)
        assert expr2.type == expr.type
        assert expr2.targets == expr.targets

    def test_nested_round_trip(self):
        data = {
            "op": "and",
            "children": [
                {"type": "afterok", "targets": ["100"]},
                {
                    "op": "or",
                    "children": [
                        {"type": "afterfail", "targets": ["200"]},
                        {"type": "singleton"},
                    ],
                },
            ],
            "raw": "afterok:100,afterfail:200?singleton",
        }
        expr = DependencyExpr.model_validate(data)
        dumped = expr.model_dump()
        expr2 = DependencyExpr.model_validate(dumped)
        assert expr2.op == "and"
        assert expr2.raw == data["raw"]
        assert len(expr2.children) == 2
        assert expr2.children[1].op == "or"
        assert expr2.children[1].children[1].type == "singleton"

    def test_extra_fields_ignored(self):
        expr = DependencyExpr.model_validate(
            {"type": "afterok", "targets": ["1"], "future_field": "ignored"}
        )
        assert expr.type == "afterok"


# ---------------------------------------------------------------------------
# DependencyType string values match Go constants
# ---------------------------------------------------------------------------


class TestDependencyTypeValues:
    """Verify Python string values match Go DependencyType/DependencyOp constants."""

    def test_dependency_ops(self):
        """Go: DependencyAnd='and', DependencyOr='or', DependencyNot='not'."""
        for op_val in ["and", "or", "not"]:
            expr = DependencyExpr.model_validate({"op": op_val, "children": []})
            assert expr.op == op_val

    def test_dependency_types(self):
        """Go constants: afterok, afterfail, afterany, afterstart, aftercorr,
        singleton, before, beforeok, beforefail."""
        go_types = [
            "afterok", "afterfail", "afterany", "afterstart",
            "aftercorr", "singleton", "before", "beforeok", "beforefail",
        ]
        for dep_type in go_types:
            expr = DependencyExpr.model_validate({"type": dep_type})
            assert expr.type == dep_type


# ---------------------------------------------------------------------------
# JobSpec integration tests
# ---------------------------------------------------------------------------


class TestJobSpecDependencyIntegration:
    """JobSpec with dependency_expr field."""

    def test_jobspec_without_dependency_expr(self):
        data = {"job_name": "test-job"}
        spec = JobSpec.model_validate(data)
        assert spec.dependency_expr is None

    def test_jobspec_with_dependency_expr(self):
        data = {
            "job_name": "dep-job",
            "dependencies": ["100", "200"],
            "dependency_expr": {
                "op": "and",
                "children": [
                    {"type": "afterok", "targets": ["100"]},
                    {"type": "afterok", "targets": ["200"]},
                ],
                "raw": "afterok:100,afterok:200",
            },
        }
        spec = JobSpec.model_validate(data)
        assert spec.dependencies == ["100", "200"]
        assert spec.dependency_expr is not None
        assert spec.dependency_expr.op == "and"
        assert len(spec.dependency_expr.children) == 2
        assert spec.dependency_expr.children[0].type == "afterok"

    def test_jobspec_dependency_expr_none_when_absent(self):
        """dependency_expr should be None when not present in JSON."""
        data = {
            "job_name": "simple-job",
            "resources": {"node_count": 1},
        }
        spec = JobSpec.model_validate(data)
        assert spec.dependency_expr is None

    def test_jobspec_with_both_array_and_dependency(self):
        """Both array_spec and dependency_expr on a single JobSpec."""
        data = {
            "job_name": "complex-job",
            "array_spec": {
                "ranges": [{"start": 1, "end": 10}],
                "raw": "1-10",
            },
            "dependency_expr": {
                "type": "afterok",
                "targets": ["999"],
            },
        }
        spec = JobSpec.model_validate(data)
        assert spec.array_spec is not None
        assert spec.array_spec.count == 10
        assert spec.dependency_expr is not None
        assert spec.dependency_expr.is_leaf
        assert spec.dependency_expr.type == "afterok"
