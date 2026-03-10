# Phase 5: Python SDK - Research

**Researched:** 2026-03-03
**Domain:** Python SDK wrapping Go binary, subprocess communication, PyPI packaging
**Confidence:** HIGH

## Summary

This phase creates a Python SDK (`hpcparser` package) that wraps the Go `hpcparser` CLI binary, providing a native-feeling Python API for parsing, detecting, and validating HPC job scripts. The SDK will bundle platform-specific Go binaries in the Python wheel for seamless installation via `pip install hpcparser`.

The approach uses **subprocess communication with JSON serialization** - Python calls the bundled Go binary via `asyncio.create_subprocess_exec()`, passing input via stdin and receiving JSON output via stdout. This is the recommended pattern for Go-Python interop when complex types are involved.

**Primary recommendation:** Bundle Go binaries in platform-specific wheels, use Pydantic V2 models with `model_validate()` to match Go IR types exactly, and expose `parse()`, `detect()`, `validate()` functions plus async variants.

## Standard Stack

The established libraries/tools for this domain:

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| Pydantic | v2.x | Data models with validation | Industry standard for SDK models; V2 is 5-20x faster than V1; matches Go IR types with validation |
| asyncio | stdlib | Async subprocess execution | Native Python async; no dependencies |
| subprocess | stdlib | Sync subprocess execution | Native Python; mature and well-documented |
| importlib.resources | stdlib (3.9+) | Binary location in wheels | Works with ZIP/wheel files; replaces pkg_resources |

### Build/Packaging
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| setuptools | >=61.0 | Build backend | Standard PEP 517 backend; pyproject.toml native |
| cibuildwheel | latest | Cross-platform wheel building | Builds wheels for Linux/macOS/Windows with bundled binaries |
| build | latest | PEP 517 build frontend | Modern replacement for `python setup.py build` |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| pytest | >=7.0 | Testing | Standard Python testing |
| pytest-asyncio | >=0.21.0 | Async test support | Required for async SDK tests |
| mypy | >=1.0 | Type checking | Full type annotations required |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| subprocess + JSON | cgo + ctypes | cgo requires C toolchain; JSON is simpler, cross-platform, debuggable |
| subprocess + JSON | gopy native bindings | gopy has maintenance concerns; subprocess is more portable |
| subprocess + JSON | gRPC/HTTP service | Overkill for single-binary distribution; adds deployment complexity |
| Pydantic V2 | dataclasses | Pydantic provides validation, serialization, IDE support; CONTEXT.md specifies Pydantic |
| Pydantic V2 | Pydantic V1 | V2 is 5-20x faster; `model_validate()` replaces `parse_obj()` |

**Installation:**
```bash
pip install pydantic>=2.0
pip install pytest pytest-asyncio mypy  # dev dependencies
```

## Architecture Patterns

### Recommended Project Structure
```
sdk/
├── hpcparser/                    # NEW Python SDK root
│   ├── src/
│   │   └── hpcparser/
│   │       ├── __init__.py       # Public API: parse, detect, validate
│   │       ├── _binary.py        # Binary location and execution
│   │       ├── _sync.py          # Sync implementation
│   │       ├── _async.py         # Async implementation
│   │       ├── models.py         # Pydantic models (JobSpec, Directive, etc.)
│   │       ├── errors.py         # Python exceptions
│   │       └── bin/              # Bundled Go binaries (gitignored in source)
│   │           ├── hpcparser-linux-amd64
│   │           ├── hpcparser-linux-arm64
│   │           ├── hpcparser-darwin-amd64
│   │           ├── hpcparser-darwin-arm64
│   │           └── hpcparser-windows-amd64.exe
│   ├── tests/
│   │   ├── __init__.py
│   │   ├── test_parse.py
│   │   ├── test_detect.py
│   │   ├── test_validate.py
│   │   └── test_async.py
│   ├── pyproject.toml
│   └── README.md
├── cmd/hpcparser/               # Existing Go CLI (Phase 4)
└── pkg/hpcparser/               # Existing Go parser library
```

### Pattern 1: Binary Bundling and Location (importlib.resources)
**What:** Include compiled Go binaries in the wheel, locate at runtime
**When to use:** Always - this is the distribution strategy
**Example:**
```python
# Source: Python stdlib importlib.resources (3.9+)
# src/hpcparser/_binary.py
import sys
import platform
from pathlib import Path
from importlib import resources

def get_binary_path() -> Path:
    """Locate the bundled hpcparser binary for the current platform."""
    # Determine platform-specific binary name
    system = platform.system().lower()
    machine = platform.machine().lower()

    # Map platform to binary name
    if system == "linux":
        if machine in ("x86_64", "amd64"):
            binary_name = "hpcparser-linux-amd64"
        elif machine in ("aarch64", "arm64"):
            binary_name = "hpcparser-linux-arm64"
    elif system == "darwin":
        if machine in ("x86_64", "amd64"):
            binary_name = "hpcparser-darwin-amd64"
        elif machine in ("aarch64", "arm64"):
            binary_name = "hpcparser-darwin-arm64"
    elif system == "windows":
        binary_name = "hpcparser-windows-amd64.exe"
    else:
        raise RuntimeError(f"Unsupported platform: {system}/{machine}")

    # Use modern importlib.resources.files() API (Python 3.9+)
    try:
        bin_path = resources.files("hpcparser.bin") / binary_name
        # as_file() extracts from wheel/zip if needed
        with resources.as_file(bin_path) as extracted_path:
            return extracted_path
    except (TypeError, AttributeError):
        # Fallback for development/editable installs
        binary_path = Path(__file__).parent / "bin" / binary_name

    if not binary_path.exists():
        raise RuntimeError(f"hpcparser binary not found: {binary_path}")

    return binary_path
```

### Pattern 2: Sync Subprocess Execution
**What:** Use subprocess.run() for synchronous parsing
**When to use:** All sync API functions (parse, detect, validate)
**Example:**
```python
# Source: Python subprocess best practices 2026
# src/hpcparser/_sync.py
import subprocess
import json
from typing import Optional, List

from ._binary import get_binary_path
from .models import JobSpec, DetectionResult, ValidationResult
from .errors import ParseError, DetectionError, ValidationError

def _run_binary(args: List[str], input_data: str, timeout: int = 30) -> dict:
    """Execute hpcparser binary with JSON I/O."""
    binary_path = get_binary_path()

    result = subprocess.run(
        [str(binary_path)] + args,
        input=input_data,
        capture_output=True,
        text=True,
        encoding='utf-8',
        timeout=timeout,
    )

    if result.returncode != 0:
        # Parse error from stderr
        error_msg = result.stderr.strip() or "Unknown error"
        raise ParseError(error_msg)

    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError as e:
        raise ParseError(f"Invalid JSON output: {e}")

def parse(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
) -> JobSpec:
    """Parse an HPC job script and return a JobSpec.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint (slurm, pbs, lsf, etc.)
        strict: Enable strict validation mode

    Returns:
        JobSpec object with parsed data

    Raises:
        ParseError: If parsing fails
    """
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = _run_binary(args, script)
    return JobSpec.model_validate(data)  # Pydantic V2 API

def detect(script: str) -> DetectionResult:
    """Detect the scheduler type of a job script.

    Args:
        script: The job script content

    Returns:
        DetectionResult with scheduler, confidence, and reasons
    """
    args = ["detect", "--format", "json"]
    data = _run_binary(args, script)
    return DetectionResult.model_validate(data)

def validate(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
) -> ValidationResult:
    """Validate a job script.

    Args:
        script: The job script content
        scheduler: Optional scheduler hint
        strict: Enable strict validation

    Returns:
        ValidationResult with valid flag and any errors
    """
    args = ["validate", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = _run_binary(args, script)
    return ValidationResult.model_validate(data)
```

### Pattern 3: Async Subprocess Execution
**What:** Use asyncio.create_subprocess_exec() for async API
**When to use:** All async API functions (parse_async, detect_async, validate_async)
**Example:**
```python
# Source: asyncio subprocess best practices 2026
# src/hpcparser/_async.py
import asyncio
import json
from typing import Optional, List

from ._binary import get_binary_path
from .models import JobSpec, DetectionResult, ValidationResult
from .errors import ParseError

async def _run_binary_async(args: List[str], input_data: str, timeout: int = 30) -> dict:
    """Execute hpcparser binary asynchronously with JSON I/O."""
    binary_path = get_binary_path()

    process = await asyncio.create_subprocess_exec(
        str(binary_path),
        *args,
        stdin=asyncio.subprocess.PIPE,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
    )

    try:
        stdout, stderr = await asyncio.wait_for(
            process.communicate(input_data.encode('utf-8')),
            timeout=timeout
        )
    except asyncio.TimeoutError:
        process.kill()
        raise ParseError(f"Binary execution timed out after {timeout}s")

    if process.returncode != 0:
        error_msg = stderr.decode('utf-8').strip() or "Unknown error"
        raise ParseError(error_msg)

    try:
        return json.loads(stdout.decode('utf-8'))
    except json.JSONDecodeError as e:
        raise ParseError(f"Invalid JSON output: {e}")

async def parse_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
) -> JobSpec:
    """Async parse an HPC job script."""
    args = ["parse", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = await _run_binary_async(args, script)
    return JobSpec.model_validate(data)

async def detect_async(script: str) -> DetectionResult:
    """Async detect scheduler type."""
    args = ["detect", "--format", "json"]
    data = await _run_binary_async(args, script)
    return DetectionResult.model_validate(data)

async def validate_async(
    script: str,
    *,
    scheduler: Optional[str] = None,
    strict: bool = False,
) -> ValidationResult:
    """Async validate a job script."""
    args = ["validate", "--format", "json"]
    if scheduler:
        args.extend(["--scheduler", scheduler])
    if strict:
        args.append("--strict")

    data = await _run_binary_async(args, script)
    return ValidationResult.model_validate(data)
```

### Pattern 4: Pydantic V2 Models Matching Go IR
**What:** Pydantic V2 models that exactly match Go IR types (verified against types.go, directive.go, detection.go)
**When to use:** All data structures returned by the SDK
**Example:**
```python
# Source: pkg/hpcparser/ir/types.go, directive.go, parser/detection.go
# src/hpcparser/models.py
from typing import Optional, List, Dict, Any
from pydantic import BaseModel, Field
from datetime import timedelta

class Directive(BaseModel):
    """Source provenance for a parsed job directive.

    Matches Go: ir.Directive in directive.go
    """

    line: int = Field(description="Line number in source file (1-based)")
    key: str = Field(description="Directive name (e.g., 'nodes', 'time')")
    value: str = Field(description="Parsed value from directive")
    raw: str = Field(description="Original text from source")
    explicit: bool = Field(
        default=True,
        description="True if explicitly parsed, False if default"
    )

class JobSpec(BaseModel):
    """Scheduler-agnostic job specification matching Go IR.

    Matches Go: ir.JobSpec in types.go with embedded Resources.
    """

    # Resources (from embedded Resources struct in Go)
    node_count: int = Field(default=0, alias="nodeCount", ge=0)
    cpu_count: int = Field(default=0, alias="cpuCount", ge=0)
    gpu_count: int = Field(default=0, alias="gpuCount", ge=0)
    memory: str = Field(default="", description="Memory request (e.g., '4G')")
    walltime: int = Field(
        default=0,
        description="Walltime in nanoseconds (Go time.Duration)",
    )

    # Job identity
    job_name: str = Field(default="", alias="jobName")
    output_file: str = Field(default="", alias="outputFile")
    error_file: str = Field(default="", alias="errorFile")
    working_directory: str = Field(default="", alias="workingDirectory")

    # Scheduling
    queue: str = Field(default="")
    account: str = Field(default="")
    qos: str = Field(default="")
    dependencies: List[str] = Field(default_factory=list)

    # Notifications
    mail_type: str = Field(default="", alias="mailType")
    mail_user: str = Field(default="", alias="mailUser")

    # Environment
    environment: Dict[str, str] = Field(default_factory=dict)

    # Array jobs
    array_index: str = Field(default="", alias="arrayIndex")
    array_step: int = Field(default=0, alias="arrayStep", ge=0)

    # Script content
    script_body: str = Field(default="", alias="scriptBody")
    constraints: str = Field(default="")

    # Source tracking
    source_scheduler: str = Field(default="", alias="sourceScheduler")
    extensions: Dict[str, Any] = Field(default_factory=dict)
    directives: List[Directive] = Field(default_factory=list)

    # Detection metadata
    detected_scheduler: str = Field(default="", alias="detectedScheduler")
    confidence_score: float = Field(
        default=0.0,
        alias="confidenceScore",
        ge=0.0,
        le=1.0,
    )
    detection_reasons: List[str] = Field(
        default_factory=list,
        alias="detectionReasons",
    )

    model_config = {
        "populate_by_name": True,  # Allow both field names and aliases
        "extra": "ignore",         # Ignore unknown fields from Go JSON
    }

    @property
    def walltime_timedelta(self) -> timedelta:
        """Convert walltime from nanoseconds to timedelta."""
        return timedelta(microseconds=self.walltime / 1000)

class DetectionResult(BaseModel):
    """Scheduler detection result.

    Matches Go: parser.DetectionResult in detection.go
    """

    scheduler: str = Field(description="Detected scheduler name")
    confidence: float = Field(ge=0.0, le=1.0, description="Detection confidence")
    reasons: List[str] = Field(
        default_factory=list,
        description="Why this scheduler was detected",
    )

class ValidationErrorDetail(BaseModel):
    """Single validation error.

    Matches Go: hpcerrors.ValidationError in errors.go
    """

    line: int = Field(ge=0, description="Line number (0 if unknown)")
    field: str = Field(description="Field that failed validation")
    message: str = Field(description="Error description")
    value: str = Field(description="Invalid value")

class ValidationResult(BaseModel):
    """Validation result from validate command."""

    valid: bool = Field(description="Whether the script is valid")
    errors: List[ValidationErrorDetail] = Field(
        default_factory=list,
        description="Validation errors if any",
    )
```

### Pattern 5: Python Exception Hierarchy
**What:** Custom exceptions matching Go error types
**When to use:** All error conditions from SDK functions
**Example:**
```python
# Source: pkg/hpcparser/errors/errors.go
# src/hpcparser/errors.py
from typing import Optional, List

class HPCParserError(Exception):
    """Base exception for all hpcparser errors."""

class ParseError(HPCParserError):
    """Error during parsing.

    Matches Go: hpcerrors.ParseError
    """

    def __init__(
        self,
        message: str,
        *,
        line: Optional[int] = None,
        field: Optional[str] = None,
        raw: Optional[str] = None,
    ):
        self.line = line
        self.field = field
        self.raw = raw
        super().__init__(message)

    def __str__(self) -> str:
        parts = []
        if self.line:
            parts.append(f"line {self.line}")
        if self.field:
            parts.append(self.field)
        if parts:
            return f"{': '.join(parts)}: {self.args[0]}"
        return self.args[0]

class DetectionError(HPCParserError):
    """Error during scheduler detection.

    Matches Go: parser.DetectionError (when confidence < 0.3)
    """

    def __init__(self, message: str, *, confidence: float = 0.0):
        self.confidence = confidence
        super().__init__(message)

class ValidationError(HPCParserError):
    """Validation failed.

    Matches Go: hpcerrors.ErrorList with validation errors
    """

    def __init__(self, errors: List["ValidationErrorDetail"]):
        self.errors = errors
        error_strs = [f"line {e.line}: {e.field}: {e.message}" for e in errors]
        super().__init__(f"Validation failed: {'; '.join(error_strs)}")

class BinaryNotFoundError(HPCParserError):
    """Bundled binary not found for current platform."""

class TimeoutError(HPCParserError):
    """Binary execution timed out."""
```

### Pattern 6: Public API Surface
**What:** Clean public API matching CONTEXT.md requirements
**When to use:** Package __init__.py exports
**Example:**
```python
# Source: CONTEXT.md API requirements
# src/hpcparser/__init__.py
"""
hpcparser - Python SDK for parsing HPC job scripts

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
"""

__version__ = "0.1.0"

from .models import (
    JobSpec,
    Directive,
    DetectionResult,
    ValidationResult,
    ValidationErrorDetail,
)
from .errors import (
    HPCParserError,
    ParseError,
    DetectionError,
    ValidationError,
    BinaryNotFoundError,
    TimeoutError,
)
from ._sync import parse, detect, validate
from ._async import parse_async, detect_async, validate_async

__all__ = [
    # Version
    "__version__",
    # Sync functions
    "parse",
    "detect",
    "validate",
    # Async functions
    "parse_async",
    "detect_async",
    "validate_async",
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
]
```

### Anti-Patterns to Avoid
- **Using `shell=True` in subprocess** - Security risk, use list args
- **Blocking calls in async functions** - Defeats purpose of async API
- **Hardcoding binary path** - Use importlib.resources for wheel compatibility
- **Ignoring return codes** - Always check `process.returncode` before parsing output
- **Using Pydantic V1 API** - Use `model_validate()` not `parse_obj()`
- **Using `MyModel(**data)` directly** - Bypasses validation; always use `model_validate()`

## Don't Hand-Roll

Problems that look simple but have existing solutions:

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Binary location | Manual path construction | `importlib.resources.files()` | Works in wheels and editable installs; handles ZIP extraction |
| JSON parsing | Manual dict access | Pydantic `model_validate()` | Validation, type coercion, IDE support |
| Async subprocess | `subprocess.run` in thread | `asyncio.create_subprocess_exec()` | Native async, no thread overhead |
| Error formatting | String concatenation | Custom exception `__str__` | Consistent formatting, traceback support |
| Platform detection | Manual sys.platform checks | `platform.system()` + `platform.machine()` | Handles aliases (amd64 vs x86_64) |
| Cross-platform wheels | Manual wheel building | `cibuildwheel` | Automated matrix builds, manylinux compliance |

**Key insight:** The Go CLI (Phase 4) already handles all parsing logic. The Python SDK is a thin wrapper that handles subprocess communication and data model mapping - do not reimplement parsing logic.

## Common Pitfalls

### Pitfall 1: Binary Not Found in Wheel
**What goes wrong:** `BinaryNotFoundError` when installed from PyPI
**Why it happens:** Binary not included in wheel due to missing pyproject.toml config
**How to avoid:**
1. Use `[tool.setuptools.package-data]` in pyproject.toml: `hpcparser = ["bin/*"]`
2. Test wheel contents with `unzip -l dist/*.whl | grep bin`
**Warning signs:** Works in development, fails after `pip install`

### Pitfall 2: Deadlock on Large Input
**What goes wrong:** Process hangs when parsing large scripts
**Why it happens:** Using `stdin=PIPE` and `stdout=PIPE` without `communicate()` can deadlock
**How to avoid:** Always use `communicate()` (sync) or `await process.communicate()` (async)
**Warning signs:** Timeout errors on scripts >1MB

### Pitfall 3: Encoding Issues
**What goes wrong:** UnicodeDecodeError on non-UTF8 scripts
**Why it happens:** Go outputs UTF-8, but Python defaults to system encoding on Windows
**How to avoid:** Explicitly use `.decode('utf-8')` on stdout bytes, or `text=True` with `encoding='utf-8'`
**Warning signs:** Works on Linux, fails on Windows with accent characters

### Pitfall 4: Field Name Mismatches (camelCase vs snake_case)
**What goes wrong:** Pydantic validation errors on valid JSON from Go
**Why it happens:** Go uses `camelCase` JSON keys (e.g., `nodeCount`), Python uses `snake_case` (e.g., `node_count`)
**How to avoid:** Use Pydantic `alias` for all fields matching Go JSON tags; enable `populate_by_name=True` in model_config
**Warning signs:** `ValidationError: field required` for fields that exist with different casing

### Pitfall 5: Async Test Failures
**What goes wrong:** `pytest` fails with `RuntimeError: no running event loop`
**Why it happens:** pytest-asyncio not configured correctly
**How to avoid:** Add `asyncio_mode = "auto"` to pyproject.toml `[tool.pytest.ini_options]`
**Warning signs:** All sync tests pass, all async tests fail with event loop errors

### Pitfall 6: Platform Tag Mismatch
**What goes wrong:** `pip install` fails on Apple Silicon with "no matching distribution"
**Why it happens:** Wheel built only for x86_64, not arm64
**How to avoid:** Build wheels for all platforms: `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64`, `windows/amd64`
**Warning signs:** Works on Intel Mac, fails on M1/M2 Mac

### Pitfall 7: Walltime Type Mismatch
**What goes wrong:** Walltime validation fails or shows wrong value
**Why it happens:** Go `time.Duration` serializes to nanoseconds (int64), not seconds
**How to avoid:** Store walltime as int (nanoseconds), provide `walltime_timedelta` property for convenience
**Warning signs:** Walltime shows as 3600000000000 instead of 1 hour

## Code Examples

Verified patterns from official sources:

### pyproject.toml Configuration
```toml
# Source: Python packaging best practices 2026, setuptools >=61.0
[build-system]
requires = ["setuptools>=61.0", "wheel"]
build-backend = "setuptools.build_meta"

[project]
name = "hpcparser"
version = "0.1.0"
description = "Python SDK for parsing HPC job scripts"
requires-python = ">=3.9"
dependencies = [
    "pydantic>=2.0",
]

[project.optional-dependencies]
dev = [
    "pytest>=7.0",
    "pytest-asyncio>=0.21.0",
    "mypy>=1.0",
]

[tool.setuptools.packages.find]
where = ["src"]

[tool.setuptools.package-data]
hpcparser = ["bin/*"]

[tool.pytest.ini_options]
asyncio_mode = "auto"
testpaths = ["tests"]

[tool.mypy]
python_version = "3.9"
strict = true
```

### GitHub Actions for Cross-Platform Wheels
```yaml
# Source: cibuildwheel documentation
name: Build Wheels

on:
  release:
    types: [published]
  workflow_dispatch:

jobs:
  build_wheels:
    runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]

    steps:
      - uses: actions/checkout@v4

      - name: Setup Go
        uses: actions/setup-go@v5
        with:
          go-version: '1.21'

      - name: Build Go binaries
        shell: bash
        run: |
          mkdir -p sdk/hpcparser/src/hpcparser/bin

          # Build for current platform
          cd cmd/hpcparser

          if [ "${{ matrix.os }}" == "ubuntu-latest" ]; then
            GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o ../../sdk/hpcparser/src/hpcparser/bin/hpcparser-linux-amd64
            GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o ../../sdk/hpcparser/src/hpcparser/bin/hpcparser-linux-arm64
          elif [ "${{ matrix.os }}" == "macos-latest" ]; then
            GOOS=darwin GOARCH=amd64 go build -ldflags="-s -w" -o ../../sdk/hpcparser/src/hpcparser/bin/hpcparser-darwin-amd64
            GOOS=darwin GOARCH=arm64 go build -ldflags="-s -w" -o ../../sdk/hpcparser/src/hpcparser/bin/hpcparser-darwin-arm64
          elif [ "${{ matrix.os }}" == "windows-latest" ]; then
            GOOS=windows GOARCH=amd64 go build -ldflags="-s -w" -o ../../sdk/hpcparser/src/hpcparser/bin/hpcparser-windows-amd64.exe
          fi

      - name: Build wheel
        uses: pypa/cibuildwheel@v2.16
        with:
          package-dir: sdk/hpcparser
        env:
          CIBW_SKIP: "cp36-* cp37-* cp38-* pp* *-musllinux_*"
          CIBW_ARCHS_LINUX: "x86_64 aarch64"
          CIBW_ARCHS_MACOS: "x86_64 arm64"
          CIBW_ARCHS_WINDOWS: "AMD64"

      - uses: actions/upload-artifact@v4
        with:
          name: wheels-${{ matrix.os }}
          path: wheelhouse/*.whl
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| setup.py | pyproject.toml (PEP 517) | 2022+ | Modern build system, no setup.py needed |
| Pydantic V1 `parse_obj()` | Pydantic V2 `model_validate()` | 2023+ | 5-20x faster, cleaner API |
| dataclasses | Pydantic V2 BaseModel | 2023+ | Validation, serialization, aliases |
| subprocess.run() only | asyncio.create_subprocess_exec() | Python 3.7+ | Native async, no thread pool |
| Single wheel | Platform-specific wheels | 2019+ | Bundled binaries, no post-install |
| pkg_resources | importlib.resources | Python 3.9+ | Works with wheels/ZIPs, no overhead |
| Manual CI | cibuildwheel | 2020+ | Automated cross-platform builds |

**Deprecated/outdated:**
- `setup.py` as build interface: Use pyproject.toml
- `subprocess.Popen` with manual pipe management: Use `communicate()`
- `sys.platform` for platform detection: Use `platform` module
- Pydantic V1: Use V2 with `model_validate()` instead of `parse_obj()`
- `dict()` on Pydantic models: Use `model_dump()`
- `json()` on Pydantic models: Use `model_dump_json()`

## Open Questions

1. **Binary size optimization**
   - What we know: Go binaries are ~5-10MB; can be reduced with `-ldflags "-s -w"`
   - What's unclear: Target size threshold for PyPI (should be <50MB per wheel)
   - Recommendation: Use `-ldflags "-s -w"` (strips debug info), expect ~5MB per binary

2. **CLI error format for structured parsing**
   - What we know: CLI outputs errors to stderr as text; format is "line X: field: message"
   - What's unclear: Should CLI add `--error-format json` for structured error output?
   - Recommendation: Parse stderr text as fallback; consider CLI enhancement in future

3. **Wheel platform tags for musl (Alpine)**
   - What we know: manylinux uses glibc; musllinux is separate tag
   - What's unclear: Is musllinux support required for HPC users?
   - Recommendation: Skip musllinux initially; add if requested (HPC typically uses RHEL/Ubuntu)

## Sources

### Primary (HIGH confidence)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/types.go` - Go JobSpec definition (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/ir/directive.go` - Go Directive definition (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/errors/errors.go` - Go error types (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/pkg/hpcparser/parser/detection.go` - Go DetectionResult (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/cmd/hpcparser/parse.go` - CLI parse command implementation (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/cmd/hpcparser/detect.go` - CLI detect command implementation (verified)
- `/Users/lifeiscrazy/Documents/quantumhpc/.planning/phases/05-python-sdk/05-CONTEXT.md` - User decisions (verified)
- [Python asyncio subprocess documentation](https://docs.python.org/3/library/asyncio-subprocess.html) - Async patterns
- [Pydantic V2 documentation](https://docs.pydantic.dev/latest/) - Model patterns, model_validate API
- [Python importlib.resources documentation](https://docs.python.org/3/library/importlib.resources.html) - Binary location

### Secondary (MEDIUM confidence)
- [cibuildwheel documentation](https://cibuildwheel.readthedocs.io/) - Cross-platform wheel building
- [Python packaging guide](https://packaging.python.org/en/latest/) - pyproject.toml patterns
- [setuptools package_data](https://setuptools.pypa.io/en/latest/userguide/datafiles.html) - Binary inclusion
- WebSearch for Pydantic V2 best practices 2026 (verified against official docs)
- WebSearch for asyncio subprocess best practices 2026 (verified against official docs)

### Tertiary (LOW confidence)
- WebSearch for cibuildwheel Go binary bundling (limited results, verified against cibuildwheel docs)

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - Pydantic V2, asyncio, subprocess, importlib.resources are mature and well-documented
- Architecture: HIGH - Patterns verified against existing Go CLI implementation and Python best practices
- Pitfalls: HIGH - Common subprocess and packaging issues, well-documented in official sources

**Research date:** 2026-03-03
**Valid until:** 2026-04-03 (30 days - stable Python ecosystem)
