"""Async API for parsing HPC job scripts.

These functions wrap the hpcparser Go binary via asyncio subprocess.
"""

import asyncio
import json
from typing import List, Optional

from ._binary import get_binary_path
from .errors import ParseError, TimeoutError, SubprocessError
from .models import JobSpec, DetectionResult, ValidationResult


from .models import ValidationErrorDetail


async def _run_binary_async(
    args: List[str],
    input_data: str,
    timeout: int = 30,
) -> dict:
    """Execute hpcparser binary asynchronously with JSON I/O.

    Args:
        args: Command-line arguments
        input_data: Script content to pass via stdin
        timeout: Timeout in seconds

    Returns:
        Parsed JSON output as dict

    Raises:
        SubprocessError: Binary exited with non-zero code
        TimeoutError: Binary execution timed out
        ParseError: Invalid JSON output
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
            process.communicate(input_data.encode("utf-8")),
            timeout=timeout,
        )
    except asyncio.TimeoutError:
        process.kill()
        await process.wait()
        raise TimeoutError(timeout)

    if process.returncode != 0:
        stderr_text = stderr.decode("utf-8").strip()
        raise SubprocessError(
            return_code=process.returncode,
            stderr=stderr_text or "Unknown error",
        )

    try:
        return json.loads(stdout.decode("utf-8"))
    except json.JSONDecodeError as e:
        raise ParseError(
            f"Invalid JSON output from binary: {e}",
            raw=stdout.decode("utf-8")[:500] if stdout else "",
        )


async def parse_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
    timeout: int = 30,
) -> JobSpec:
    """Async parse an HPC job script.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint
        strict: Enable strict validation
        timeout: Timeout in seconds

    Returns:
        JobSpec object

    Example:
        >>> import asyncio
        >>> spec = asyncio.run(parse_async(script))
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = await _run_binary_async(args, script, timeout=timeout)
    return JobSpec.model_validate(data)


async def detect_async(
    script: str,
    *,
    timeout: int = 30,
) -> DetectionResult:
    """Async detect scheduler type.

    Args:
        script: The job script content
        timeout: Timeout in seconds

    Returns:
        DetectionResult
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
    """Async validate a job script.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint
        strict: Enable strict validation
        timeout: Timeout in seconds

    Returns:
        ValidationResult
    """
    # Note: validate command doesn't support --format json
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
            process.communicate(script.encode("utf-8")),
            timeout=timeout,
        )
    except asyncio.TimeoutError:
        process.kill()
        await process.wait()
        raise TimeoutError(timeout)

    # Check exit code - 0 means valid, 1 means invalid
    if process.returncode == 0:
        return ValidationResult(valid=True, errors=[])
    else:
        # Parse error messages from stderr
        stderr_text = stderr.decode("utf-8").strip()
        errors = _parse_validation_errors_async(stderr_text)
        return ValidationResult(valid=False, errors=errors)


def _parse_validation_errors_async(stderr: str) -> List:
    """Parse validation errors from stderr output.

    Args:
        stderr: The stderr output from the validate command

    Returns:
        List of ValidationErrorDetail objects
    """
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
