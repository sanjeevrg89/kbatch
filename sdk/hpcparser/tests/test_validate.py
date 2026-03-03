"""Tests for validate function."""

import json
import pytest
from unittest.mock import patch, MagicMock
import sys
sys.path.insert(0, '/Users/lifeiscrazy/Documents/quantumhpc/sdk/hpcparser/src')

from hpcparser import validate, ValidationResult


# Sample script for testing
SCRIPT = """#!/bin/bash
#SBATCH --job-name=test
#SBATCH --nodes=2
srun hostname
"""


class TestValidate:
    """Tests for the validate function."""

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_validate_valid(self, mock_run, mock_binary_path, tmp_path):
        """Test validation of valid script."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 0
        mock_result.stdout = ""
        mock_result.stderr = "OK: valid"
        mock_run.return_value = mock_result

        result = validate(SCRIPT)

        assert isinstance(result, ValidationResult)
        assert result.valid is True
        assert len(result.errors) == 0

    @patch("hpcparser._sync.get_binary_path")
    @patch("subprocess.run")
    def test_validate_invalid(self, mock_run, mock_binary_path, tmp_path):
        """Test validation of invalid script."""
        mock_binary_path.return_value = tmp_path / "hpcparser"
        mock_result = MagicMock()
        mock_result.returncode = 1
        mock_result.stdout = ""
        mock_result.stderr = "Validation failed:\n  line 5: time: invalid format"
        mock_run.return_value = mock_result

        result = validate(SCRIPT)

        assert isinstance(result, ValidationResult)
        assert result.valid is False
        assert len(result.errors) == 1
        assert result.errors[0].message == "time: invalid format"
