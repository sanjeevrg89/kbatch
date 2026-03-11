"""Asynchronous API for parsing HPC job scripts.

These functions provide async versions of the synchronous parse, detect,
and validate operations. They wrap the hpcparser Go binary via
asyncio.create_subprocess_exec for non-blocking execution.

Example:
    >>> import asyncio
    >>> from hpcparser import parse_async, detect_async, validate_async
    >>>
    >>> async def main():
    ...     spec = await parse_async(script, scheduler="slurm")
    ...     result = await detect_async(script)
    ...     validation = await validate_async(script)
    >>>
    >>> asyncio.run(main())
"""

import asyncio
import json
from typing import List, Optional

from ._binary import get_binary_path
from .errors import ParseError, SubprocessError, TimeoutError
from .models import JobSpec, DetectionResult, ValidationResult, ValidationErrorDetail, ParseResult, ParseDiagnostic


async def _run_binary_async(
    args: List[str],
    input_data: str,
    timeout: int = 30,
) -> dict:
    """Execute hpcparser binary asynchronously with JSON I/O.

    Runs the Go binary in a subprocess using asyncio for non-blocking
    execution, suitable for use in async web frameworks and event loops.

    Args:
        args: Command-line arguments (e.g., ["parse", "--format", "json"]).
        input_data: Script content to pass via stdin.
        timeout: Timeout in seconds (default: 30).

    Returns:
        Parsed JSON output as dict.

    Raises:
        SubprocessError: Binary exited with non-zero code.
        TimeoutError: Binary execution timed out.
        ParseError: Invalid JSON output from binary.
    """
    binary_path = get_binary_path()

    try:
        process = await asyncio.create_subprocess_exec(
            str(binary_path),
            *args,
            stdin=asyncio.subprocess.PIPE,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    try:
        stdout, stderr = await asyncio.wait_for(
            process.communicate(input=input_data.encode("utf-8")),
            timeout=timeout,
        )
    except asyncio.TimeoutError as e:
        process.kill()
        await process.wait()
        raise TimeoutError(timeout) from e

    # Check exit code
    if process.returncode != 0:
        stderr_text = stderr.decode("utf-8").strip()
        raise SubprocessError(
            return_code=process.returncode,
            stderr=stderr_text or "Unknown error",
        )

    # Parse JSON output
    stdout_text = stdout.decode("utf-8")
    try:
        return json.loads(stdout_text)
    except json.JSONDecodeError as e:
        raise ParseError(
            f"Invalid JSON output from binary: {e}",
            raw=stdout_text[:500] if stdout_text else "",
        )


async def parse_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> JobSpec:
    """Parse an HPC job script asynchronously and return a JobSpec.

    Async version of :func:`hpcparser.parse`. Uses asyncio subprocess
    for non-blocking execution, suitable for async web frameworks.

    Args:
        script: The job script content.
        scheduler: Optional scheduler hint
            (slurm, pbs, lsf, gridengine, htcondor, loadleveler).
        strict: Enable strict validation mode.
        timeout: Timeout in seconds (default: 30).

    Returns:
        JobSpec object with parsed data.

    Raises:
        ParseError: If parsing fails.
        SubprocessError: If binary execution fails.
        TimeoutError: If execution times out.

    Example:
        >>> import asyncio
        >>> from hpcparser import parse_async
        >>>
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test
        ... #SBATCH --nodes=2
        ... srun hostname'''
        >>>
        >>> async def main():
        ...     spec = await parse_async(script)
        ...     print(spec.job_name)   # 'test'
        ...     print(spec.node_count) # 2
        >>>
        >>> asyncio.run(main())
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = await _run_binary_async(args, script, timeout=timeout)
    return JobSpec.model_validate(data)


async def parse_detailed_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    source_tracking: bool = False,
    timeout: int = 30,
) -> ParseResult:
    """Parse an HPC job script asynchronously with full diagnostics.

    Async version of :func:`hpcparser.parse_detailed`. Returns a
    :class:`ParseResult` containing a partial JobSpec and diagnostics.

    Args:
        script: The job script content.
        scheduler: Optional scheduler hint.
        strict: Enable strict validation mode.
        source_tracking: Enable source location tracking for field origins.
        timeout: Timeout in seconds (default: 30).

    Returns:
        ParseResult with spec, diagnostics, coverage, and field_origin.

    Raises:
        TimeoutError: If execution times out.
        SubprocessError: If binary cannot be found.

    Example:
        >>> import asyncio
        >>> from hpcparser import parse_detailed_async
        >>>
        >>> async def main():
        ...     result = await parse_detailed_async(script)
        ...     print(result.spec.job_name)
        ...     print(result.has_errors)
        >>>
        >>> asyncio.run(main())
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    binary_path = get_binary_path()

    try:
        process = await asyncio.create_subprocess_exec(
            str(binary_path),
            *args,
            stdin=asyncio.subprocess.PIPE,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    try:
        stdout, stderr = await asyncio.wait_for(
            process.communicate(input=script.encode("utf-8")),
            timeout=timeout,
        )
    except asyncio.TimeoutError as e:
        process.kill()
        await process.wait()
        raise TimeoutError(timeout) from e

    # Parse stdout as JobSpec (both exit 0 and exit 1 may produce stdout)
    spec = None
    stdout_text = stdout.decode("utf-8")
    if stdout_text.strip():
        try:
            spec = JobSpec.model_validate(json.loads(stdout_text))
        except Exception:
            pass

    # Parse stderr as diagnostics JSON array
    diagnostics: List[ParseDiagnostic] = []
    stderr_text = stderr.decode("utf-8")
    if stderr_text.strip():
        try:
            diag_data = json.loads(stderr_text)
            if isinstance(diag_data, list):
                diagnostics = [ParseDiagnostic.model_validate(d) for d in diag_data]
        except Exception:
            pass

    return ParseResult(spec=spec, diagnostics=diagnostics)


async def detect_async(
    script: str,
    *,
    timeout: int = 30,
) -> DetectionResult:
    """Detect the scheduler type of a job script asynchronously.

    Async version of :func:`hpcparser.detect`. Uses asyncio subprocess
    for non-blocking execution.

    Args:
        script: The job script content.
        timeout: Timeout in seconds (default: 30).

    Returns:
        DetectionResult with scheduler, confidence, and reasons.

    Raises:
        SubprocessError: If binary execution fails.
        TimeoutError: If execution times out.

    Example:
        >>> import asyncio
        >>> from hpcparser import detect_async
        >>>
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test'''
        >>>
        >>> async def main():
        ...     result = await detect_async(script)
        ...     print(result.scheduler)     # 'slurm'
        ...     print(result.confidence)    # e.g. 0.95
        >>>
        >>> asyncio.run(main())
    """
    args = ["detect", "--format", "json"]
    data = await _run_binary_async(args, script, timeout=timeout)
    return DetectionResult.model_validate(data)


async def validate_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> ValidationResult:
    """Validate a job script asynchronously.

    Async version of :func:`hpcparser.validate`. Uses asyncio subprocess
    for non-blocking execution.

    Args:
        script: The job script content.
        scheduler: Optional scheduler hint.
        strict: Enable strict validation.
        timeout: Timeout in seconds (default: 30).

    Returns:
        ValidationResult with valid flag and any errors.

    Raises:
        SubprocessError: If binary execution fails.
        TimeoutError: If execution times out.

    Example:
        >>> import asyncio
        >>> from hpcparser import validate_async
        >>>
        >>> script = '''#!/bin/bash
        ... #SBATCH --job-name=test'''
        >>>
        >>> async def main():
        ...     result = await validate_async(script)
        ...     print(result.valid)  # True
        >>>
        >>> asyncio.run(main())
    """
    binary_path = get_binary_path()

    args = ["validate"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    try:
        process = await asyncio.create_subprocess_exec(
            str(binary_path),
            *args,
            stdin=asyncio.subprocess.PIPE,
            stdout=asyncio.subprocess.PIPE,
            stderr=asyncio.subprocess.PIPE,
        )
    except FileNotFoundError as e:
        raise SubprocessError(
            return_code=127,
            stderr=f"Binary not found: {binary_path}",
        ) from e

    try:
        stdout, stderr = await asyncio.wait_for(
            process.communicate(input=script.encode("utf-8")),
            timeout=timeout,
        )
    except asyncio.TimeoutError as e:
        process.kill()
        await process.wait()
        raise TimeoutError(timeout) from e

    # Check exit code - 0 means valid, 1 means invalid
    if process.returncode == 0:
        return ValidationResult(valid=True, errors=[])
    else:
        stderr_text = stderr.decode("utf-8").strip()
        errors = _parse_validation_errors(stderr_text)
        return ValidationResult(valid=False, errors=errors)


def _parse_validation_errors(stderr: str) -> List[ValidationErrorDetail]:
    """Parse validation errors from stderr output.

    Args:
        stderr: The stderr output from the validate command.

    Returns:
        List of ValidationErrorDetail objects.
    """
    import re

    errors = []
    lines = stderr.split("\n")
    for line in lines:
        line = line.strip()
        if not line or line.startswith("Validation failed"):
            continue

        match = re.match(r"line\s+(\d+):\s*(.+?):\s*(.+)", line, re.IGNORECASE)
        if match:
            errors.append(ValidationErrorDetail(
                line=int(match.group(1)),
                field=match.group(2),
                message=match.group(3),
                value="",
            ))
        else:
            errors.append(ValidationErrorDetail(
                line=0,
                field="",
                message=line,
                value="",
            ))

    return errors
