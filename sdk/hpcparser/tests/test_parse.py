"""Tests for parse function."""

import json
import pytest
from unittest.mock import patch, MagicMock

import sys
sys.path.insert(0, '/Users/lifeiscrazy/Documents/quantumhpc/sdk/hpcparser/src')

from hpcparser import (
    parse, parse_detailed, JobSpec, ParseError, SubprocessError,
    ParseResult, ParseDiagnostic, ParseCoverage, SourceLoc,
)


from hpcparser._sync import _run_binary


# Sample Slurm script for testing
SLURM_SCRIPT = """#!/bin/bash
#SBATCH --job-name=test-job
#SBATCH --output=test.out
#SBATCH --nodes=2
#SBATCH --time=01:00:00
srun hostname
"""

# Sample Go binary output
MOCK_JOBSPEC_JSON = {
    "nodeCount": 2,
    "cpuCount": 0,
    "gpuCount": 0,
    "memory": "",
    "walltime": 3600000000000,
    "jobName": "test-job",
    "outputFile": "test.out",
    "errorFile": "",
    "workingDirectory": "",
    "queue": "",
    "account": "",
    "qos": "",
    "dependencies": None,
    "mailType": "",
    "mailUser": "",
    "environment": {},
    "arrayIndex": "",
    "arrayStep": 0,
    "scriptBody": "srun hostname\n",
    "constraints": "",
    "sourceScheduler": "slurm",
    "extensions": {"workloadType": "GenericBatch"},
    "directives": [
        {
            "line": 2,
            "key": "job-name",
            "value": "test-job",
            "raw": "#SBATCH --job-name=test-job",
            "explicit": True
        }
    ],
    "detectedScheduler": "slurm",
    "confidenceScore": 1.0,
    "detectionReasons": ["found #SBATCH directive"],
}


class TestParse:
    """Tests for the parse function."""

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_basic(self, mock_run, mock_binary_path, tmp_path):
        """Test basic parse functionality."""
        # Setup mock
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps(MOCK_JOBSPEC_JSON)
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        # Execute
        spec = parse(SLURM_SCRIPT)

        # Verify
        assert isinstance(spec, JobSpec)
        assert spec.job_name == "test-job"
        assert spec.node_count == 2
        assert spec.output_file == "test.out"

        # Verify walltime conversion
        assert spec.walltime == 3600000000000
        td = spec.walltime_timedelta
        assert td.total_seconds == 3600

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_with_scheduler_hint(self, mock_run, mock_binary_path, tmp_path):
        """Test parse with explicit scheduler."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps(MOCK_JOBSPEC_JSON)
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        spec = parse(SLURM_SCRIPT, scheduler="slurm")

        # Verify scheduler flag was passed
        call_args = mock_run.call_args[0][0]
        assert "--scheduler" in call_args
        assert "slurm" in call_args

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_strict_mode(self, mock_run, mock_binary_path, tmp_path):
        """Test parse with strict mode."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps(MOCK_JOBSPEC_JSON)
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        spec = parse(SLURM_SCRIPT, strict=True)

        # Verify strict flag was passed
        call_args = mock_run.call_args[0][0]
        assert "--strict" in call_args

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_error(self, mock_run, mock_binary_path, tmp_path):
        """Test parse error handling."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 1
        mock_result.stdout = ""
        mock_result.stderr = "parse error: line 5: invalid directive"
        mock_run.return_value = mock_result

        with pytest.raises(SubprocessError) as exc_info:
            parse(SLURM_SCRIPT)

        assert exc_info.value.return_code == 1
        assert "parse error" in exc_info.value.stderr

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_timeout(self, mock_run, mock_binary_path, tmp_path):
        """Test parse timeout handling."""
        import subprocess

        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_run.side_effect = subprocess.TimeoutExpired(cmd="timeout")

        from hpcparser.errors import TimeoutError as PyTimeoutError

        with pytest.raises(PyTimeoutError):
            parse(SLURM_SCRIPT, timeout=1)

    @patch("hpcparser._sync.get_binary_path")
    def test_parse_binary_not_found(self, mock_binary_path, tmp_path):
        """Test binary not found error."""
        mock_binary_path.return_value = tmp_path / "hpcparser"

        # The binary doesn't exist
        (tmp_path / "hpcparser").unlink(missing_ok=True)

        from hpcparser.errors import BinaryNotFoundError

        with pytest.raises(BinaryNotFoundError):
            parse(SLURM_SCRIPT)

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_with_null_dependencies(self, mock_run, mock_binary_path, tmp_path):
        """Test parse handles null dependencies from Go JSON."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        # Go binary returns null for dependencies
        mock_result.stdout = json.dumps(MOCK_JOBSPEC_JSON)
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        spec = parse(SLURM_SCRIPT)

        # Verify dependencies was converted to empty list
        assert spec.dependencies == []


class TestParseResultModels:
    """Tests for ParseResult, SourceLoc, ParseDiagnostic, ParseCoverage models."""

    def test_parse_result_model_from_json(self):
        """Test ParseResult construction from JSON-like dict."""
        data = {
            "spec": {
                "job_name": "test",
                "source_scheduler": "slurm",
            },
            "diagnostics": [
                {
                    "severity": 1,
                    "location": {"line": 5, "column": 10},
                    "field": "walltime",
                    "raw_value": "99:99:99",
                    "message": "unusual walltime format",
                    "suggestion": "use HH:MM:SS",
                },
            ],
            "coverage": {
                "fields": {"job_name": 0, "walltime": 2, "nodes": 1},
            },
            "field_origin": {
                "job_name": {"line": 2, "column": 0},
            },
        }
        result = ParseResult.model_validate(data)
        assert result.spec is not None
        assert result.spec.job_name == "test"
        assert len(result.diagnostics) == 1
        assert result.diagnostics[0].field == "walltime"
        assert result.coverage is not None
        assert result.coverage.fields["job_name"] == 0
        assert result.field_origin is not None
        assert result.field_origin["job_name"].line == 2

    def test_source_loc_model(self):
        """Test SourceLoc construction and defaults."""
        # Default construction
        loc = SourceLoc()
        assert loc.line == 0
        assert loc.column == 0
        assert loc.end_line == 0
        assert loc.end_column == 0
        assert loc.byte_offset == 0

        # From dict
        loc2 = SourceLoc.model_validate({"line": 10, "column": 5, "byte_offset": 42})
        assert loc2.line == 10
        assert loc2.column == 5
        assert loc2.end_line == 0  # default
        assert loc2.byte_offset == 42

    def test_parse_diagnostic_properties(self):
        """Test ParseDiagnostic severity properties."""
        error = ParseDiagnostic(severity=0, message="bad value")
        assert error.is_error is True
        assert error.is_warning is False
        assert error.is_info is False
        assert error.severity_name == "error"

        warning = ParseDiagnostic(severity=1, message="unusual value")
        assert warning.is_error is False
        assert warning.is_warning is True
        assert warning.severity_name == "warning"

        info = ParseDiagnostic(severity=2, message="note")
        assert info.is_info is True
        assert info.severity_name == "info"

    def test_backward_compat_directive_without_column(self):
        """Test Directive deserialization without column fields (older Go binary)."""
        from hpcparser.models import Directive

        # Old format: no column/end_column fields
        data = {
            "line": 5,
            "key": "job-name",
            "value": "test",
            "raw": "#SBATCH --job-name=test",
            "explicit": True,
        }
        d = Directive.model_validate(data)
        assert d.line == 5
        assert d.column == 0  # default
        assert d.end_column == 0  # default
        assert d.key == "job-name"

    def test_parse_result_filtering(self):
        """Test ParseResult errors/warnings/info filter properties."""
        result = ParseResult(
            diagnostics=[
                ParseDiagnostic(severity=0, message="err1"),
                ParseDiagnostic(severity=0, message="err2"),
                ParseDiagnostic(severity=1, message="warn1"),
                ParseDiagnostic(severity=2, message="info1"),
            ]
        )
        assert len(result.errors) == 2
        assert len(result.warnings) == 1
        assert len(result.info) == 1
        assert result.has_errors is True

        empty = ParseResult()
        assert len(empty.errors) == 0
        assert empty.has_errors is False

    def test_parse_result_defaults(self):
        """Test ParseResult with all defaults (backward compat)."""
        result = ParseResult()
        assert result.spec is None
        assert result.diagnostics == []
        assert result.coverage is None
        assert result.field_origin is None
        assert result.has_errors is False

    def test_parse_coverage_model(self):
        """Test ParseCoverage construction."""
        cov = ParseCoverage(fields={"job_name": 0, "nodes": 1, "walltime": 2})
        assert cov.fields["job_name"] == 0  # success
        assert cov.fields["nodes"] == 1  # default
        assert cov.fields["walltime"] == 2  # failed

        empty = ParseCoverage()
        assert empty.fields == {}

    def test_parse_detailed_import(self):
        """Verify parse_detailed and parse_detailed_async are importable."""
        from hpcparser import parse_detailed, parse_detailed_async
        assert callable(parse_detailed)
        assert callable(parse_detailed_async)

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_detailed_returns_result(self, mock_run, mock_binary_path, tmp_path):
        """Test parse_detailed returns ParseResult with spec."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps({
            "job_name": "test-job",
            "source_scheduler": "slurm",
            "resources": {"node_count": 2},
        })
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        result = parse_detailed(SLURM_SCRIPT)

        assert isinstance(result, ParseResult)
        assert result.spec is not None
        assert result.spec.job_name == "test-job"
        assert result.spec.node_count == 2
        assert result.has_errors is False

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_parse_detailed_with_diagnostics(self, mock_run, mock_binary_path, tmp_path):
        """Test parse_detailed captures stderr diagnostics."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 1
        mock_result.stdout = json.dumps({"job_name": "partial"})
        mock_result.stderr = json.dumps([
            {"severity": 0, "field": "walltime", "message": "invalid format"},
            {"severity": 1, "field": "nodes", "message": "unusual value"},
        ])
        mock_run.return_value = mock_result

        result = parse_detailed(SLURM_SCRIPT)

        assert isinstance(result, ParseResult)
        assert result.spec is not None
        assert result.spec.job_name == "partial"
        assert len(result.diagnostics) == 2
        assert result.has_errors is True
        assert len(result.errors) == 1
        assert len(result.warnings) == 1
