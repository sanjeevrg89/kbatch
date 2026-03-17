# Phase 22: Array Job Parsing & Generation - Research

**Researched:** 2026-03-16
**Domain:** HPC array job directive parsing and generation across 6 schedulers
**Confidence:** HIGH

## Summary

Phase 22 wires up structured array job parsing (producing `ir.ArraySpec`) and generation (consuming `ir.ArraySpec`) across all 6 scheduler parsers and generators. The `ArraySpec` type already exists in `pkg/hpcparser/ir/array.go` (from Phase 21) with `Ranges []ArrayRange`, `Throttle int`, `Name string`, `Raw string`, and methods `Expand()`, `Count()`, `Validate()`, `String()`. The `JobSpec` already has both `ArrayIndex string` (raw) and `ArraySpec *ArraySpec` (structured) fields.

Currently, all 6 parsers populate only `ArrayIndex` (the raw string) and NO parser populates `ArraySpec`. All 6 generators read only `ArrayIndex` for output. There is NO `ParseArraySpec` function to convert raw strings into structured `ArraySpec`. The core work is: (1) write a shared `ParseArraySpec(raw string) (*ArraySpec, error)` function, (2) call it from each scheduler parser to populate `spec.ArraySpec`, (3) update each generator to prefer `ArraySpec` over `ArrayIndex` for output, and (4) add array env vars to the cross-reference table.

**Primary recommendation:** Create a single `ParseArraySpec` function in `pkg/hpcparser/ir/` that handles the Slurm-style syntax (which is the superset: comma-separated ranges with step and throttle), then have each scheduler parser pre-process its native syntax into Slurm-normalized form before calling it.

## Standard Stack

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `pkg/hpcparser/ir` | internal | ArraySpec, ArrayRange types | Already defined in Phase 21 |
| `pkg/hpcparser/ir.ParseResult` | internal | Diagnostic recording, coverage tracking | Established pattern for all parsers |
| `strconv`, `strings`, `regexp` | stdlib | String parsing for array specs | No external deps needed |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `pkg/hpcparser/envvar` | internal | VarTable, EnvVarEntry for cross-reference | Adding array env vars (ARR-12) |
| `pkg/hpcparser/coverage` | internal | Directive coverage registry | Updating coverage entries for array directives |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Single shared ParseArraySpec | Per-scheduler array parsers | Shared function avoids duplication; scheduler-specific pre-processing handles syntax differences |
| Regex-based parsing | PEG/parser combinator | Array syntax is simple enough for regex+strconv; no need for heavy parsing machinery |

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/ir/
  array.go           # Existing ArraySpec type + new ParseArraySpec function
  array_test.go      # Tests for ParseArraySpec (new)

pkg/hpcparser/schedulers/slurm/
  parser.go           # Update: call ParseArraySpec in ArrayIndex case
  generator.go        # Update: prefer ArraySpec over ArrayIndex

pkg/hpcparser/schedulers/pbs/
  parser.go           # Update: call ParseArraySpec in ArrayIndex case
  generator.go        # Update: prefer ArraySpec, emit warning for no throttle

[same pattern for lsf, gridengine, htcondor, loadleveler]

pkg/hpcparser/envvar/
  tables.go           # Add array env var entries to globalEntries

docs/
  array-env-vars.md   # Only if explicitly requested
```

### Pattern 1: Shared ParseArraySpec with Scheduler Pre-Processing
**What:** A single `ParseArraySpec(raw string) (*ArraySpec, error)` function that handles the canonical "comma-separated ranges with :step and %throttle" syntax. Each scheduler parser pre-processes its native syntax into this canonical form before calling ParseArraySpec.
**When to use:** Always -- this is the core parsing pattern.
**Example:**
```go
// In pkg/hpcparser/ir/array.go
func ParseArraySpec(raw string) (*ArraySpec, error) {
    spec := &ArraySpec{Raw: raw}
    // Split off %throttle suffix
    // Split remaining by comma
    // For each part, parse start-end:step or single index
    return spec, nil
}
```

### Pattern 2: Generator Preference Chain (ArraySpec > ArrayIndex)
**What:** Generators check `spec.ArraySpec != nil` first, use `ArraySpec.String()` for output. Fall back to `spec.ArrayIndex` for backward compatibility. Emit diagnostics for lossy translations.
**When to use:** In every generator's array directive emission.
**Example:**
```go
// In generator
var arrayStr string
if spec.ArraySpec != nil {
    arrayStr = formatArrayForScheduler(spec.ArraySpec)
} else if spec.ArrayIndex != "" {
    arrayStr = spec.ArrayIndex
}
if arrayStr != "" {
    writeDirective(&b, "--array", arrayStr)
}
```

### Pattern 3: LSF -J Name Extraction
**What:** LSF embeds array spec inside the -J flag as `name[range]%throttle`. The parser must split this into `JobSpec.JobName` (the name part) and `ArraySpec` (the range/throttle part).
**When to use:** LSF parser only.
**Example:**
```go
// Parse "myarray[1-100]%10" into name="myarray", raw="1-100%10"
if idx := strings.Index(value, "["); idx != -1 {
    name := value[:idx]
    rest := value[idx+1:]
    rest = strings.TrimSuffix(rest, "]")
    // Parse rest as array spec
}
```

### Pattern 4: HTCondor Queue-to-ArraySpec Mapping
**What:** HTCondor `queue N` maps to ArraySpec with range 0..N-1. Advanced forms (`queue in`, `queue matching`) go to Extensions with a diagnostic.
**When to use:** HTCondor parser only.
**Example:**
```go
if n, err := strconv.Atoi(args); err == nil && n > 1 {
    spec.ArraySpec = &ir.ArraySpec{
        Ranges: []ir.ArrayRange{{Start: 0, End: n - 1}},
        Raw:    args,
    }
}
```

### Pattern 5: LoadLeveler Multi-Step Diagnostic
**What:** LoadLeveler multi-step jobs (separated by `# @ queue` directives) are NOT array jobs. When multiple `queue` directives are detected, emit a diagnostic explaining this is a multi-step job, not an array job.
**When to use:** LoadLeveler parser only.
**Example:**
```go
result.AddDiagnostic(ir.ParseDiagnostic{
    Severity: ir.SeverityInfo,
    Field:    "ArraySpec",
    Message:  "LoadLeveler multi-step jobs are not array jobs; each step is a distinct job phase, not an independent task index",
})
```

### Anti-Patterns to Avoid
- **Duplicating parse logic per scheduler:** The core range/step/throttle parsing is identical across schedulers; only the directive syntax differs. Use shared ParseArraySpec.
- **Silently dropping features during generation:** Per CONTEXT.md, always emit a diagnostic for lossy translations (e.g., PBS has no throttle, HTCondor collapses multi-range to count).
- **Overwriting JobName in LSF:** The LSF `-J "name[range]"` must set BOTH JobName and ArraySpec. Don't lose the job name.
- **Treating `queue 1` as an array job in HTCondor:** A single-item queue is the default, not an array. Only `queue N` where N > 1 should produce an ArraySpec.

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| Range/step/throttle parsing | Per-scheduler regex parsers | Shared `ParseArraySpec` in `ir/` | All schedulers use similar range notation; only wrapper syntax differs |
| ArraySpec serialization | Custom formatting per generator | `ArraySpec.String()` method (already exists) | Handles all edge cases (single index, step, throttle) |
| Array spec validation | Custom validation per scheduler | `ArraySpec.Validate()` method (already exists) | Catches inverted ranges, excessive size, negative throttle |
| Env var cross-reference | Hardcoded per-file tables | `envvar.GlobalTable` with `EnvVarEntry` | Established pattern, O(1) lookup, used by env var detection |

**Key insight:** Phase 21 already built the data structures (`ArraySpec`, `ArrayRange`) and utility methods (`Expand`, `Count`, `Validate`, `String`). Phase 22 is purely about wiring: parsing raw strings into these structures and generating from them.

## Common Pitfalls

### Pitfall 1: LSF -J Ambiguity
**What goes wrong:** LSF uses `-J` for BOTH job name AND array spec. `#BSUB -J myname` is just a name, `#BSUB -J myname[1-100]` is a name+array. Current parser maps `-J` to `JobName` only.
**Why it happens:** The LSF types.go maps `-J -> JobName` with no array awareness.
**How to avoid:** In the LSF parser's `applyMappingDetailed` for `JobName`, detect `[` in the value. If present, split into name + array spec. Set both `spec.JobName` and `spec.ArraySpec`. Keep `spec.ArrayIndex` as the raw range for backward compat.
**Warning signs:** LSF test data `006-array-jobs.sh` has `#BSUB -J array-test[1-100]` -- if the test only checks JobName, the array part is being lost.

### Pitfall 2: SGE -t and -tc Are Separate Directives
**What goes wrong:** SGE specifies array range with `-t` and throttle with a separate `-tc` directive. If parsed independently, the throttle gets lost or stored elsewhere.
**Why it happens:** The gridengine types.go only has `-t -> ArrayIndex` mapping. There is NO `-tc` mapping defined.
**How to avoid:** Add `-tc` to gridengine directive mappings. In the parser, when processing `-tc`, set the throttle on the existing ArraySpec (or store temporarily and merge when ArraySpec is built).
**Warning signs:** No `-tc` in gridengine types.go or parser.go. The test data `006-array-jobs.sh` does not include `-tc`.

### Pitfall 3: HTCondor queue N Generates Wrong When N=1
**What goes wrong:** Current HTCondor generator hardcodes `queue 1`. If ArraySpec exists with N > 1, the hardcoded value would override it.
**How to avoid:** Replace the hardcoded `queue 1` with logic that checks ArraySpec first, then defaults to `queue 1`.
**Warning signs:** Line 136 of htcondor/generator.go: `b.WriteString("\nqueue 1\n")` -- this is always emitted regardless of ArraySpec.

### Pitfall 4: PBS Has No Native Throttle
**What goes wrong:** PBS `-J` supports ranges and step but NOT throttle. If a JobSpec with throttle is generated for PBS, the throttle is silently dropped.
**Why it happens:** PBS has no equivalent of Slurm's `%N` or SGE's `-tc`.
**How to avoid:** When generating PBS output from an ArraySpec with Throttle > 0, emit a diagnostic warning that throttle was dropped, with a suggestion to use PBS `qsub -J` with a wrapper script or resource limits as a workaround.
**Warning signs:** Generated PBS script looks correct but behaves differently from source (all tasks run at once).

### Pitfall 5: Backward Compatibility with ArrayIndex
**What goes wrong:** External consumers may rely on `ArrayIndex` (the raw string). If parsers stop populating it, downstream breaks.
**Why it happens:** Temptation to only populate ArraySpec and drop ArrayIndex.
**How to avoid:** Always populate BOTH `ArrayIndex` (raw string) and `ArraySpec` (structured) during parsing. Generators should prefer `ArraySpec` but fall back to `ArrayIndex`.
**Warning signs:** Tests that check `spec.ArrayIndex` fail after changes.

### Pitfall 6: HTCondor Multi-Range Generation Loss
**What goes wrong:** HTCondor `queue N` can only express a single contiguous 0-based range. A multi-range ArraySpec (e.g., `1,3,5-10,20`) cannot be faithfully represented.
**Why it happens:** HTCondor's queue command is fundamentally less expressive than Slurm/PBS/SGE array specs.
**How to avoid:** Per CONTEXT.md decision: emit `queue N` using total count with a diagnostic explaining index mapping differs. The diagnostic should suggest using `queue in (list)` for advanced forms or storing the original spec as a comment.

## Code Examples

### ParseArraySpec Core Function
```go
// In pkg/hpcparser/ir/array.go

// ParseArraySpec parses a raw array spec string into a structured ArraySpec.
// Accepted formats:
//   "1-100"           -> single range
//   "1-100:2"         -> range with step
//   "1-100%4"         -> range with throttle
//   "1-100:2%4"       -> range with step and throttle
//   "1,3,5-10,20"     -> comma-separated mixed indices and ranges
//   "0-15:2%4"        -> full form (ranges=[0-15], step=2, throttle=4)
func ParseArraySpec(raw string) (*ArraySpec, error) {
    if raw == "" {
        return nil, fmt.Errorf("empty array spec")
    }
    spec := &ArraySpec{Raw: raw}

    // Split off %throttle suffix
    work := raw
    if idx := strings.LastIndex(work, "%"); idx != -1 {
        throttleStr := work[idx+1:]
        t, err := strconv.Atoi(throttleStr)
        if err != nil {
            return nil, fmt.Errorf("invalid throttle %q: %w", throttleStr, err)
        }
        spec.Throttle = t
        work = work[:idx]
    }

    // Split by comma for multiple ranges
    parts := strings.Split(work, ",")
    for _, part := range parts {
        part = strings.TrimSpace(part)
        if part == "" {
            continue
        }
        r, err := parseArrayRange(part)
        if err != nil {
            return nil, fmt.Errorf("invalid range %q: %w", part, err)
        }
        spec.Ranges = append(spec.Ranges, r)
    }

    if len(spec.Ranges) == 0 {
        return nil, fmt.Errorf("no valid ranges in array spec %q", raw)
    }
    return spec, nil
}

func parseArrayRange(s string) (ArrayRange, error) {
    // Check for step: "start-end:step"
    var stepStr string
    if idx := strings.Index(s, ":"); idx != -1 {
        stepStr = s[idx+1:]
        s = s[:idx]
    }

    // Check for range: "start-end"
    if idx := strings.Index(s, "-"); idx != -1 {
        // Handle negative start numbers carefully
        startStr := s[:idx]
        endStr := s[idx+1:]
        start, err := strconv.Atoi(startStr)
        if err != nil {
            return ArrayRange{}, fmt.Errorf("invalid start: %w", err)
        }
        end, err := strconv.Atoi(endStr)
        if err != nil {
            return ArrayRange{}, fmt.Errorf("invalid end: %w", err)
        }
        r := ArrayRange{Start: start, End: end}
        if stepStr != "" {
            step, err := strconv.Atoi(stepStr)
            if err != nil {
                return ArrayRange{}, fmt.Errorf("invalid step: %w", err)
            }
            r.Step = step
        }
        return r, nil
    }

    // Single index
    n, err := strconv.Atoi(s)
    if err != nil {
        return ArrayRange{}, fmt.Errorf("invalid index: %w", err)
    }
    return ArrayRange{Start: n, End: n}, nil
}
```

### Slurm Parser Integration
```go
// In slurm/parser.go, update the ArrayIndex case:
case "ArrayIndex":
    spec.ArrayIndex = value
    if arraySpec, err := ir.ParseArraySpec(value); err == nil {
        spec.ArraySpec = arraySpec
        result.RecordSuccess("ArraySpec", loc)
    } else {
        result.AddDiagnostic(ir.ParseDiagnostic{
            Severity: ir.SeverityWarning,
            Location: loc,
            Field:    "ArraySpec",
            RawValue: value,
            Message:  fmt.Sprintf("array spec parse failed: %v", err),
        })
    }
    result.RecordSuccess("ArrayIndex", loc)
```

### LSF Parser -J Handling
```go
// In lsf/parser.go, update the JobName case:
case "JobName":
    if idx := strings.Index(value, "["); idx != -1 {
        // LSF array job: "name[range]" or "name[range]%throttle"
        spec.JobName = value[:idx]
        arrayPart := value[idx+1:]
        arrayPart = strings.TrimSuffix(arrayPart, "]")
        spec.ArrayIndex = arrayPart
        if arraySpec, err := ir.ParseArraySpec(arrayPart); err == nil {
            spec.ArraySpec = arraySpec
            spec.ArraySpec.Name = spec.JobName
            result.RecordSuccess("ArraySpec", loc)
        } else {
            result.AddDiagnostic(ir.ParseDiagnostic{
                Severity: ir.SeverityWarning,
                Location: loc, Field: "ArraySpec",
                RawValue: arrayPart,
                Message:  fmt.Sprintf("LSF array spec parse failed: %v", err),
            })
        }
    } else {
        spec.JobName = value
    }
    result.RecordSuccess("JobName", loc)
```

### Generator with ArraySpec Preference (Slurm Example)
```go
// In slurm/generator.go, replace the ArrayIndex block:
if spec.ArraySpec != nil {
    writeDirective(&b, "array", spec.ArraySpec.String())
} else if spec.ArrayIndex != "" {
    writeDirective(&b, "array", spec.ArrayIndex)
}
```

### PBS Generator with Throttle Warning
```go
// In pbs/generator.go:
if spec.ArraySpec != nil {
    // PBS -J does not support throttle
    if spec.ArraySpec.Throttle > 0 {
        // Emit diagnostic (requires GenerateResult or similar)
        // For now, strip throttle from output
        noThrottle := *spec.ArraySpec
        noThrottle.Throttle = 0
        writeDirective(&b, "-J", noThrottle.String())
    } else {
        writeDirective(&b, "-J", spec.ArraySpec.String())
    }
} else if spec.ArrayIndex != "" {
    writeDirective(&b, "-J", spec.ArrayIndex)
}
```

### HTCondor Generator with Count-Based Queue
```go
// In htcondor/generator.go, replace hardcoded "queue 1":
if spec.ArraySpec != nil {
    count := spec.ArraySpec.Count()
    if count > 1 {
        b.WriteString(fmt.Sprintf("\nqueue %d\n", count))
    } else {
        b.WriteString("\nqueue 1\n")
    }
} else {
    b.WriteString("\nqueue 1\n")
}
```

### Array Env Var Entries
```go
// Add to pkg/hpcparser/envvar/tables.go globalEntries:
{
    Canonical: "array_task_first",
    Names: map[SchedulerID]string{
        Slurm: "SLURM_ARRAY_TASK_MIN",
        GridEngine: "SGE_TASK_FIRST",
    },
    Class:       RuntimeOnly,
    Description: "First index in the array task range",
},
{
    Canonical: "array_task_last",
    Names: map[SchedulerID]string{
        Slurm: "SLURM_ARRAY_TASK_MAX",
        GridEngine: "SGE_TASK_LAST",
    },
    Class:       RuntimeOnly,
    Description: "Last index in the array task range",
},
{
    Canonical: "array_task_step",
    Names: map[SchedulerID]string{
        Slurm: "SLURM_ARRAY_TASK_STEP",
        GridEngine: "SGE_TASK_STEPSIZE",
    },
    Class:       RuntimeOnly,
    Description: "Step size between array task indices",
},
{
    Canonical: "array_task_count",
    Names: map[SchedulerID]string{
        Slurm: "SLURM_ARRAY_TASK_COUNT",
    },
    Class:       RuntimeOnly,
    Description: "Total number of tasks in the array job",
},
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| `ArrayIndex` string only | `ArraySpec` struct + `ArrayIndex` string | Phase 21 (types added) | Phase 22 wires up parsing and generation |
| No array env vars in cross-reference | `array_job_id` and `array_task_id` exist | Prior phases | Phase 22 adds first/last/step/count vars |
| HTCondor hardcoded `queue 1` | Dynamic queue N from ArraySpec | Phase 22 (to do) | Enables array job round-trip |

**Key current state:**
- `ArraySpec` type: EXISTS (Phase 21), fully functional with Expand/Count/Validate/String
- `ParseArraySpec` function: DOES NOT EXIST -- must be created
- Parser integration: NONE -- all 6 parsers only set `ArrayIndex` string
- Generator integration: NONE -- all 6 generators only read `ArrayIndex` string
- SGE `-tc` directive: NOT MAPPED in gridengine types.go
- LSF `-J` array detection: NOT IMPLEMENTED (treated as plain JobName)
- HTCondor queue: stores count in Extensions, no ArraySpec mapping
- LoadLeveler: no array concept; multi-step `queue` is a job separator

## Open Questions

1. **Generator diagnostic emission mechanism**
   - What we know: Generators return `(string, error)` -- no structured diagnostic channel. CONTEXT.md requires diagnostics for lossy translations.
   - What's unclear: Should generators return `(string, []ir.ParseDiagnostic, error)` or use a different mechanism (e.g., GenerateResult struct)?
   - Recommendation: Introduce a `GenerateResult` struct with `Script string`, `Diagnostics []ir.ParseDiagnostic` and a new `GenerateDetailed` method, mirroring the `ParseDetailed` pattern. Keep existing `Generate` for backward compat.

2. **SGE -tc directive addition**
   - What we know: SGE uses a separate `-tc N` directive for throttle. It is NOT in the current gridengine types.go or parser.go.
   - What's unclear: Whether `-tc` should be a separate directive mapping or handled as a special case in the `-t` processing.
   - Recommendation: Add `-tc` as a separate directive mapping to `Extensions.ArrayThrottle`, then merge into ArraySpec during post-processing or inline in the `-t` case.

3. **Round-trip test scope**
   - What we know: CONTEXT.md marks this as Claude's Discretion. Success criteria #4 says "verified by re-parsing generated output."
   - What's unclear: Whether to implement full parse-generate-parse round-trip tests in Phase 22 or defer to Phase 24 (GEN-03).
   - Recommendation: Implement basic same-scheduler round-trip tests for array directives in Phase 22 (parse Slurm array -> generate Slurm -> parse again -> compare ArraySpec). Defer cross-scheduler round-trip to Phase 24.

4. **HTCondor implicit `queue 1` / `queue` with no args**
   - What we know: CONTEXT.md marks this as Claude's Discretion. Current parser stores `Extensions["queue"] = 1` for bare `queue`.
   - What's unclear: Whether `queue 1` or bare `queue` should produce a nil ArraySpec or an ArraySpec with range [0,0].
   - Recommendation: Nil ArraySpec for `queue 1` and bare `queue` (not an array job). Only `queue N` where N > 1 produces ArraySpec with range [0, N-1].

## Sources

### Primary (HIGH confidence)
- `pkg/hpcparser/ir/array.go` -- ArraySpec type definition, Expand/Count/Validate/String methods
- `pkg/hpcparser/ir/types.go` -- JobSpec with ArrayIndex and ArraySpec fields
- `pkg/hpcparser/ir/parseresult.go` -- ParseResult, ParseDiagnostic, RecordSuccess/RecordError patterns
- `pkg/hpcparser/envvar/tables.go` -- GlobalTable, EnvVarEntry, existing array_job_id and array_task_id entries
- `pkg/hpcparser/schedulers/*/parser.go` -- All 6 parser implementations showing current ArrayIndex-only handling
- `pkg/hpcparser/schedulers/*/generator.go` -- All 6 generator implementations showing current ArrayIndex-only output
- `pkg/hpcparser/schedulers/*/types.go` -- Directive mapping tables for all 6 schedulers
- `testdata/*/006-array-jobs.*` -- Existing array job test data for Slurm, PBS, LSF, GridEngine, HTCondor

### Secondary (MEDIUM confidence)
- Slurm documentation: `--array` syntax supports `N`, `N-M`, `N-M:S`, comma-separated, `%throttle` suffix
- PBS documentation: `-J` supports `N-M` and `N-M:S`, no throttle
- LSF documentation: `-J "name[N-M]%throttle"` embeds array spec in job name
- SGE documentation: `-t N-M:S` for range, separate `-tc N` for throttle
- HTCondor documentation: `queue N` for simple count, `queue VAR in (list)` and `queue matching` for advanced forms
- LoadLeveler documentation: multi-step jobs use `# @ queue` as step separator, not array jobs

### Tertiary (LOW confidence)
- HTCondor `$(Process)` variable as array task ID equivalent -- needs verification against HTCondor 10+ docs
- LoadLeveler `LOADL_STEP_ID` as closest equivalent to array task ID -- may not map semantically

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH -- all types/patterns are verified from the existing codebase
- Architecture: HIGH -- follows established parser/generator patterns visible in all 6 scheduler implementations
- Pitfalls: HIGH -- identified from direct code inspection (LSF -J dual-purpose, missing SGE -tc, HTCondor hardcoded queue 1)
- Env vars: MEDIUM -- existing entries verified; new entries (first/last/step/count) based on scheduler documentation knowledge

**Research date:** 2026-03-16
**Valid until:** 2026-04-16 (stable -- internal codebase patterns, not external dependencies)
