# Phase 5: Python SDK - Context

**Gathered:** 2026-03-02
**Status:** Ready for planning

## Phase Boundary

Python package that wraps the Go `hpcparser` binary, providing a native-feeling API for Python developers to parse, detect, and validate HPC job scripts. Publishing to PyPI is a separate capability.

## Implementation Decisions

### API Surface
- Module functions: `from hpcparser import parse, detect, validate`
- Keyword args for options: `parse(script, scheduler=None, strict=False, format="json")`
- `parse()` returns `ParseResult` dataclass with `.job_spec`, `.directives`, `.detection` fields)
- `parse()` raises `ParseError` on malformed input
- `detect()` returns `DetectionResult` dataclass with `.scheduler`, `.confidence`, `.reasons` fields)
- `validate()` returns `ValidationResult` dataclass with `.valid`, `.errors` fields)
- `validate()` raises `ValidationError` if validation fails
- Async support via `parse_async()`, `detect_async()`, `validate_async()` using asyncio

### Binary Distribution
- Bundle binary in wheel ( recommended approach)
- Simpler distribution, no separate `hpcparser` CLI install step
- Works on all platforms (automatic)
- Binary size: ~5MB per wheel ( cached on PyPI)

### Error Handling
- Python exceptions matching Go error types:- `ParseError`, `DetectionError`, `ValidationError`
- Error objects with `.error`, `.reason` fields for structured error handling
- Not Pythonic - matches Go's structured approach

### Type System
- Pydantic models for rich validation, IDE autocomplete, serialization support
- Fields match Go IR exactly ( Modern, extensible

## Claude's Discretion
- Exact error message wording
- Logging verbosity
- Package versioning strategy

## Specific Ideas

- "Should feel like the native Python library - not `subprocess.run()`"
- API should mirror the Go CLI ( `parse()`, `detect()`, `validate()` + `parse_async()`
 detect()`, validate_async()`

## Deferred Ideas

None — discussion stayed within phase scope

---

*Phase: 05-python-sdk*
*Context gathered: 2026-03-02*
