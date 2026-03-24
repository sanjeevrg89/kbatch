"""Tests for detect function."""

import json
import pytest
from unittest.mock import patch, MagicMock

import sys
sys.path.insert(0, '/Users/lifeiscrazy/Documents/quantumhpc/sdk/hpcparser/src')

from hpcparser import detect, DetectionResult


# Sample Slurm script for testing
SLURM_SCRIPT = """#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
srun hostname
"""


class TestDetect:
    """Tests for the detect function."""

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_detect_slurm(self, mock_run, mock_binary_path, tmp_path):
        """Test Slurm detection."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps({
            "scheduler": "slurm",
            "confidence": 1.0,
            "reasons": ["found #SBATCH directive"],
        })
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        result = detect(SLURM_SCRIPT)

        assert isinstance(result, DetectionResult)
        assert result.scheduler == "slurm"
        assert result.confidence == 1.0
        assert "found #SBATCH directive" in result.reasons

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_detect_pbs(self, mock_run, mock_binary_path, tmp_path):
        """Test PBS detection."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = json.dumps({
            "scheduler": "pbs",
            "confidence": 0.8,
            "reasons": ["found #PBS directive"],
        })
        mock_result.stderr = ""
        mock_run.return_value = mock_result

        result = detect(PBS_SCRIPT)

        assert result.scheduler == "pbs"
        assert result.confidence == 0.8
