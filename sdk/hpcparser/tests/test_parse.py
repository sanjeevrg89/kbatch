"""Tests for parse function."""

import json
import pytest
from unittest.mock import patch, MagicMock

import sys
sys.path.insert(0, '/Users/lifeiscrazy/Documents/quantumhpc/sdk/hpcparser/src')

from hpcparser import parse, JobSpec, ParseError, SubprocessError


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
    "dependencies": null,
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
