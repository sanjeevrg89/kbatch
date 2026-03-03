"""Tests for async functions."""

import json
import pytest
from unittest.mock import patch, MagicMock, AsyncMock
import sys
sys.path.insert(0, '/Users/lifeiscrazy/Documents/quantumhpc/sdk/hpcparser/src')

from hpcparser import parse_async, detect_async, validate_async, JobSpec
from hpcparser._async import _run_binary_async


# Sample script for testing
SCRIPT = """#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
srun hostname
"""

# Sample JobSpec for mocking
MOCK_JOBSPEC = {
    "nodeCount": 1,
    "cpuCount": 1,
    "jobName": "test",
    "outputFile": "",
    "detectedScheduler": "slurm",
    "confidenceScore": 1.0,
}


class TestAsync:
    """Tests for async functions."""

    @pytest.mark.asyncio
    @patch("hpcparser._async.get_binary_path")
    @patch("asyncio.create_subprocess_exec")
    async def test_parse_async(self, mock_exec, mock_binary_path, tmp_path):
        """Test async parse."""
        mock_binary_path.return_value = tmp_path / "hpcparser"

        # Create mock process
        mock_process = MagicMock()
        mock_process.communicate = AsyncMock(return_value=(
            json.dumps(MOCK_JOBSPEC).encode(),
            b"",
        ))
        mock_process.returncode = 0
        mock_exec.return_value = mock_process

        spec = await parse_async(SCRIPT)

        assert isinstance(spec, JobSpec)
        assert spec.job_name == "test"

    @pytest.mark.asyncio
    @patch("hpcparser._async.get_binary_path")
    @patch("asyncio.create_subprocess_exec")
    async def test_detect_async(self, mock_exec, mock_binary_path, tmp_path):
        """Test async detect."""
        mock_binary_path.return_value = tmp_path / "hpcparser"

        mock_process = MagicMock()
        mock_process.communicate = AsyncMock(return_value=(
            json.dumps({
                "scheduler": "slurm",
                "confidence": 1.0,
                "reasons": [],
            }).encode(),
            b"",
        ))
        mock_process.returncode = 0
        mock_exec.return_value = mock_process

        result = await detect_async(SCRIPT)

        assert result.scheduler == "slurm"

        assert result.confidence == 1.0

    @pytest.mark.asyncio
    @patch("hpcparser._async.get_binary_path")
    @patch("asyncio.create_subprocess_exec")
    async def test_validate_async(self, mock_exec, mock_binary_path, tmp_path):
        """Test async validate (valid script)."""
        mock_binary_path.return_value = tmp_path / "hpcparser"

        mock_process = MagicMock()
        mock_process.communicate = AsyncMock(return_value=(
            b"",
            b"OK: valid",
        ))
        mock_process.returncode = 0
        mock_exec.return_value = mock_process

        result = await validate_async(SCRIPT)
        assert result.valid is True
