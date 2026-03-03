"""hpcparser - Python SDK for parsing HPC job scripts.

A native-feeling Python wrapper around the hpcparser Go binary.

Example usage:
    >>> from hpcparser import parse, detect, validate
    >>>
    >>> # Parse a job script
    >>> spec = parse(script_content, scheduler="slurm")
    >>> print(f"Job: {spec.job_name}, Nodes: {spec.node_count}")
    >>>
    >>> # Detect scheduler type
    >>> result = detect(script_content)
    >>> print(f"Scheduler: {result.scheduler} ({result.confidence:.0%})")
    >>>
    >>> # Validate a script
    >>> validation = validate(script_content)
    >>> if not validation.valid:
    ...     for err in validation.errors:
    ...         print(f"Error: {err.message}")

Async API:
    >>> import asyncio
    >>> from hpcparser import parse_async
    >>>
    >>> spec = asyncio.run(parse_async(script_content))
"""

__version__ = "0.1.0"

# Models
from .models import (
    JobSpec,
    Directive,
    DetectionResult,
    ValidationResult,
    ValidationErrorDetail,
)

# Exceptions
from .errors import (
    HPCParserError,
    ParseError,
    DetectionError,
    ValidationError,
    BinaryNotFoundError,
    TimeoutError,
    SubprocessError,
)

# Functions (will be implemented in next plan)
# from ._sync import parse, detect, validate
# from ._async import parse_async, detect_async, validate_async

__all__ = [
    # Version
    "__version__",
    # Models
    "JobSpec",
    "Directive",
    "DetectionResult",
    "ValidationResult",
    "ValidationErrorDetail",
    # Exceptions
    "HPCParserError",
    "ParseError",
    "DetectionError",
    "ValidationError",
    "BinaryNotFoundError",
    "TimeoutError",
    "SubprocessError",
    # Functions (added in next plan)
    # "parse",
    # "detect",
    # "validate",
    # "parse_async",
    # "detect_async",
    # "validate_async",
]
