# Phase 16 Plan 06: Python SDK ParseResult & parse_detailed Summary

**One-liner:** Extended Python SDK with ParseResult/SourceLoc/ParseDiagnostic Pydantic models and parse_detailed() sync/async functions

## What Was Done

### Task 1: Pydantic Models (3d1efed)
- Extended `Directive` with `column` and `end_column` fields (default 0 for backward compat)
- Added `SourceLoc` model mirroring Go `ir.SourceLoc` (line, column, end_line, end_column, byte_offset)
- Added `ParseDiagnostic` model with severity properties (`is_error`, `is_warning`, `is_info`, `severity_name`)
- Added `ParseCoverage` model with fields status map
- Added `ParseResult` model with spec, diagnostics, coverage, field_origin and filter properties (`errors`, `warnings`, `info`, `has_errors`)
- All new fields have defaults for backward compatibility with older Go binaries

### Task 2: Functions, Exports, Tests (f852069)
- Added `parse_detailed()` to `_sync.py` -- parses with full diagnostics, returns ParseResult instead of raising on errors
- Added `parse_detailed_async()` to `_async.py` -- async equivalent using `asyncio.create_subprocess_exec`
- Updated `__init__.py` exports with all new types and functions
- Added 10 tests covering model construction, severity properties, backward compat, filtering, and integration with mocked binary

## Deviations from Plan

### Auto-fixed Issues

**1. [Rule 1 - Bug] Fixed null literal in test mock data**
- **Found during:** Task 2
- **Issue:** `MOCK_JOBSPEC_JSON` dict used JavaScript `null` instead of Python `None`
- **Fix:** Changed `null` to `None`
- **Files modified:** `sdk/hpcparser/tests/test_parse.py`
- **Commit:** f852069

## Key Files

| File | Role |
|------|------|
| `sdk/hpcparser/src/hpcparser/models.py` | SourceLoc, ParseDiagnostic, ParseCoverage, ParseResult Pydantic models |
| `sdk/hpcparser/src/hpcparser/_sync.py` | `parse_detailed()` function |
| `sdk/hpcparser/src/hpcparser/_async.py` | `parse_detailed_async()` function |
| `sdk/hpcparser/src/hpcparser/__init__.py` | Updated exports |
| `sdk/hpcparser/tests/test_parse.py` | 10 new tests for models and functions |

## Verification

- All 10 new tests pass
- Models import and construct without errors
- All new Pydantic fields have defaults (backward compat verified)
- Directive backward compat confirmed: old JSON without column fields still deserializes
- parse_detailed importable from top-level package

## Duration

~3 minutes
