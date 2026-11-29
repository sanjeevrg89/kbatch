"""Synchronous API for parsing HPC job scripts.

These functions wrap the hpcparser Go binary via subprocess.
"""

import json
import subprocess
from typing import List, Optional

from ._binary import get_binary_path
from .errors import ParseError, SubprocessError, TimeoutError
from .models import JobSpec, DetectionResult, ValidationResult, ParseResult, ParseDiagnostic


def _run_binary(
    args: List[str],
    input_data: str,
    timeout: int = 30,
) -> dict:
    """Execute hpcparser binary with JSON I/O.

    Args:
        args: Command-line arguments (e.g., ["parse", "--format", "json"])
        input_data: Script content to pass via stdin
        timeout: Timeout in seconds (default: 30)

    Returns:
        Parsed JSON output as dict

    Raises:
        SubprocessError: Binary exited with non-zero code
        TimeoutError: Binary execution timed out
        ParseError: Invalid JSON output from binary
    """
    binary_path = get_binary_path()

    try:
        result = subprocess.run(
            [str(binary_path)] + args,
            input=input_data,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=timeout,
        )
    except subprocess.TimeoutExpired as e:
        raise TimeoutError(timeout) from e
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    # Check exit code
    if result.returncode != 0:
        # Try to extract structured error from stderr
        stderr_text = result.stderr.strip()

        # Parse error format: "parse error: line X: field: message"
        # or just raw stderr text
        raise SubprocessError(
            return_code=result.returncode,
            stderr=stderr_text or "Unknown error",
        )

    # Parse JSON output
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError as e:
        raise ParseError(
            f"Invalid JSON output from binary: {e}",
            raw=result.stdout[:500] if result.stdout else "",
        )


def parse(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> JobSpec:
    """Parse an HPC job script and return a JobSpec.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint (slurm, pbs, lsf, gridengine, htcondor, loadleveler)
        strict: Enable strict validation mode
        timeout: Timeout in seconds (default: 30)

    Returns:
        JobSpec object with parsed data

    Raises:
        ParseError: If parsing fails
        SubprocessError: If binary execution fails
        TimeoutError: If execution times out

    Example:
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test
        ... #SBATCH --nodes=2
        ... srun hostname'''
        >>> spec = parse(script)
        >>> spec.job_name
        'test'
        >>> spec.node_count
        2
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = _run_binary(args, script, timeout=timeout)
    return JobSpec.model_validate(data)


def parse_detailed(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    source_tracking: bool = False,
    timeout: int = 30,
) -> ParseResult:
    """Parse an HPC job script with full diagnostics.

    Unlike :func:`parse` which raises on errors, this function returns
    a :class:`ParseResult` containing a partial JobSpec and any diagnostics
    (errors, warnings, info messages).

    Args:
        script: The job script content.
        scheduler: Optional scheduler hint
            (slurm, pbs, lsf, gridengine, htcondor, loadleveler).
        strict: Enable strict validation mode.
        source_tracking: Enable source location tracking for field origins.
        timeout: Timeout in seconds (default: 30).

    Returns:
        ParseResult with spec, diagnostics, coverage, and field_origin.

    Raises:
        TimeoutError: If execution times out.
        SubprocessError: If binary cannot be found.

    Example:
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test
        ... #SBATCH --nodes=2
        ... srun hostname'''
        >>> result = parse_detailed(script)
        >>> result.spec.job_name
        'test'
        >>> result.has_errors
        False
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    binary_path = get_binary_path()

    try:
        result = subprocess.run(
            [str(binary_path)] + args,
            input=script,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=timeout,
        )
    except subprocess.TimeoutExpired as e:
        raise TimeoutError(timeout) from e
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    # Parse stdout as JobSpec (both exit 0 and exit 1 may produce stdout)
    spec = None
    if result.stdout.strip():
        try:
            spec = JobSpec.model_validate(json.loads(result.stdout))
        except Exception:
            pass

    # Parse stderr as diagnostics JSON array
    diagnostics: List[ParseDiagnostic] = []
    if result.stderr.strip():
        try:
            diag_data = json.loads(result.stderr)
            if isinstance(diag_data, list):
                diagnostics = [ParseDiagnostic.model_validate(d) for d in diag_data]
        except Exception:
            pass

    return ParseResult(spec=spec, diagnostics=diagnostics)


def detect(
    script: str,
    *,
    timeout: int = 30,
) -> DetectionResult:
    """Detect the scheduler type of a job script.

    Args:
        script: The job script content
        timeout: Timeout in seconds (default: 30)

    Returns:
        DetectionResult with scheduler, confidence, and reasons

    Raises:
        SubprocessError: If binary execution fails
        TimeoutError: If execution times out

    Example:
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test'''
        >>> result = detect(script)
        >>> result.scheduler
        'slurm'
        >>> result.confidence > 0.5
        True
    """
    args = ["detect", "--format", "json"]
    data = _run_binary(args, script, timeout=timeout)
    return DetectionResult.model_validate(data)


def validate(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> ValidationResult:
    """Validate a job script.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint
        strict: Enable strict validation
        timeout: Timeout in seconds (default: 30)

    Returns:
        ValidationResult with valid flag and any errors

    Raises:
        SubprocessError: If binary execution fails
        TimeoutError: If execution times out

    Example:
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test'''
        >>> result = validate(script)
        >>> result.valid
        True
    """
    # Note: validate command doesn't support --format json, it outputs to stderr
    # We use _run_binary_validate which handles this differently
    binary_path = get_binary_path()

    args = ["validate"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    try:
        result = subprocess.run(
            [str(binary_path)] + args,
            input=script,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=timeout,
        )
    except subprocess.TimeoutExpired as e:
        raise TimeoutError(timeout) from e
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    # Check exit code - 0 means valid, 1 means invalid
    if result.returncode == 0:
        return ValidationResult(valid=True, errors=[])
    else:
        # Parse error messages from stderr
        stderr_text = result.stderr.strip()
        errors = _parse_validation_errors(stderr_text)
        return ValidationResult(valid=False, errors=errors)


def _parse_validation_errors(stderr: str) -> List:
    """Parse validation errors from stderr output.

    Args:
        stderr: The stderr output from the validate command

    Returns:
        List of ValidationErrorDetail objects
    """
    from .models import ValidationErrorDetail

    errors = []
    # Error format: "Validation failed:" followed by lines like "  line X: field: message"
    lines = stderr.split("\n")
    for line in lines:
        line = line.strip()
        if not line or line.startswith("Validation failed"):
            continue

        # Try to parse "line X: field: message" format
        import re
        match = re.match(r"line\s+(\d+):\s*(.+?):\s*(.+)", line, re.IGNORECASE)
        if match:
            errors.append(ValidationErrorDetail(
                line=int(match.group(1)),
                field=match.group(2),
                message=match.group(3),
                value="",
            ))
        else:
            # Generic error without line number
            errors.append(ValidationErrorDetail(
                line=0,
                field="",
                message=line,
                value="",
            ))

    return errors


def k8s(
    script: str,
    *,
    workload_type: Optional[str] = None,
    namespace: str = "default",
    cloud: str = "generic",
    image: Optional[str] = None,
    pvc: Optional[str] = None,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> str:
    """Compile an HPC job script into a Kubernetes manifest YAML string."""
    binary_path = get_binary_path()
    args = ["k8s", "--namespace", namespace, "--cloud", cloud]
    if workload_type:
        args.extend(["--type", workload_type])
    if image:
        args.extend(["--image", image])
    if pvc:
        args.extend(["--pvc", pvc])
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    try:
        result = subprocess.run(
            [str(binary_path)] + args,
            input=script,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=timeout,
        )
    except subprocess.TimeoutExpired as e:
        raise TimeoutError(timeout) from e
    if result.returncode != 0:
        raise SubprocessError(return_code=result.returncode, stderr=result.stderr.strip())
    return result.stdout


def intelligence(
    script: str,
    *,
    modules: Optional[List[str]] = None,
    workload_type: Optional[str] = None,
    scheduler: Optional[str] = None,
    output_format: str = "json",
    fail_on: Optional[str] = None,
    timeout: int = 30,
) -> dict:
    """Run the 10-module kbatch intelligence engine and return the structured dict."""
    args = ["intelligence", "--format", output_format]
    if modules:
        args.extend(["--modules", ",".join(modules)])
    if workload_type:
        args.extend(["--type", workload_type])
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if fail_on:
        args.extend(["--fail-on", fail_on])
    return _run_binary(args, script, timeout=timeout)


def convert(
    script: str,
    *,
    to_scheduler: str,
    from_scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> str:
    """Convert an HPC job script between any two supported schedulers."""
    binary_path = get_binary_path()
    args = ["convert", "--to", to_scheduler]
    if from_scheduler:
        args.extend(["--from", from_scheduler])
    if strict:
        args.append("--strict")
    try:
        result = subprocess.run(
            [str(binary_path)] + args,
            input=script,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=timeout,
        )
    except subprocess.TimeoutExpired as e:
        raise TimeoutError(timeout) from e
    if result.returncode != 0:
        raise SubprocessError(return_code=result.returncode, stderr=result.stderr.strip())
    return result.stdout
