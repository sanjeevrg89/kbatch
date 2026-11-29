"""hpcparser - Python SDK for parsing HPC job scripts.

A native-feeling Python wrapper around the hpcparser Go binary.

Example usage:
    >>> from kbatch import parse, detect, validate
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
    >>> from kbatch import parse_async
    >>>
    >>> spec = asyncio.run(parse_async(script_content))
"""

__version__ = "0.1.0"

# Models
from .models import (
    JobSpec,
    Directive,
    DetectedVar,
    DetectionResult,
    ValidationResult,
    ValidationErrorDetail,
    SourceLoc,
    ParseDiagnostic,
    ParseCoverage,
    ParseResult,
    ConstraintExpr,
    Chunk,
    Placement,
    ResourceRequirement,
    RusageEntry,
    ArrayRange,
    ArraySpec,
    DependencyExpr,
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

# Environment variable cross-reference module
from . import envvar

# Sync functions
from ._sync import parse, parse_detailed, detect, validate, k8s, intelligence, convert
# Async functions
from ._async import parse_async, parse_detailed_async, detect_async, validate_async
__all__ = [
    # Version
    "__version__",
    # Sync functions
    "parse",
    "parse_detailed",
    "detect",
    "validate",
    "k8s",
    "intelligence",
    "convert",
    # Async functions
    "parse_async",
    "parse_detailed_async",
    "detect_async",
    "validate_async",
    # Models
    "JobSpec",
    "Directive",
    "DetectedVar",
    "DetectionResult",
    "ValidationResult",
    "ValidationErrorDetail",
    "SourceLoc",
    "ParseDiagnostic",
    "ParseCoverage",
    "ParseResult",
    "ConstraintExpr",
    "Chunk",
    "Placement",
    "ResourceRequirement",
    "RusageEntry",
    "ArrayRange",
    "ArraySpec",
    "DependencyExpr",
    # Exceptions
    "HPCParserError",
    "ParseError",
    "DetectionError",
    "ValidationError",
    "BinaryNotFoundError",
    "TimeoutError",
    "SubprocessError",
    # Environment variable module
    "envvar",
]
