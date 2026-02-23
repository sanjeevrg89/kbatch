# Pitfalls Research

**Domain:** HPC Job Script Parser Library
**Researched:** 2026-02-23
**Confidence:** HIGH (based on extensive existing codebase analysis)

## Critical Pitfalls

### Pitfall 1: Regex-First Parsing Mindset

**What goes wrong:**
Developers reach for regex immediately for parsing directives, creating brittle patterns that fail on valid but unexpected input. Regex cannot handle context-dependent syntax, whitespace variations, or quoted strings with escaped characters.

**Why it happens:**
Directives look simple (`#SBATCH --nodes=4`), so regex seems sufficient. Developers underestimate the complexity of real-world scripts accumulated over decades.

**How to avoid:**
- Use a proper tokenizer/lexer approach: split into tokens, then parse semantics
- Keep regex only for simple, well-defined patterns (numeric extraction, time formats)
- Build parser in layers: lexing -> directive identification -> value extraction -> semantic mapping
- Test against actual production scripts, not synthetic examples

**Warning signs:**
- Regex patterns growing to handle edge cases (`(?:(?:--option|-o)=?)(?:["']?)([^"'\s]+)(?:["']?)`)
- Multiple regex patterns for "the same" directive
- Comments like `# Handle special case where user puts quotes`

**Phase to address:**
Phase 1 (Core Parser) - foundational architecture decision

---

### Pitfall 2: Scheduler Type Detection by Directive Count

**What goes wrong:**
Using directive counting (`if slurmCount > 0`) for scheduler detection fails on mixed scripts, commented-out directives, or scripts embedded in documentation. Priority ordering (Slurm > LSF > PBS) creates silent misclassification.

**Why it happens:**
Counting seems logical, but real scripts have:
- Users who paste examples with multiple scheduler directives "just in case"
- Comments that look like directives (`# This is like #SBATCH...`)
- Documentation scripts showing comparative syntax

**How to avoid:**
- Use directive syntax detection with confidence scoring
- Track directive positions - valid directives appear before script content
- Explicitly reject scripts with mixed directives (or warn loudly)
- Require explicit scheduler type specification for ambiguous scripts
- Consider shebang as additional signal (`#!/usr/bin/env qsub`)

**Warning signs:**
- Test cases with "priority" logic (Slurm takes precedence over PBS)
- Detection returning unexpected types for minimal scripts
- Users reporting "wrong parser used" for valid scripts

**Phase to address:**
Phase 1 (Core Parser) - affects universal parser contract

---

### Pitfall 3: Implicit Coupling to QuantumHPC Internal Types

**What goes wrong:**
Parser returns `slurm.ParseResult` and `slurm.JobSpec` types, creating tight coupling between the parser and the rest of QuantumHPC. The parser cannot be used independently or extended without understanding the full system.

**Why it happens:**
- Code evolved organically within QuantumHPC
- Shared types seemed convenient ("avoid duplication")
- No clear library boundaries were defined early

**How to avoid:**
- Define parser-internal types in a separate package (`parser/types` or `parser/ir`)
- Parser output should be scheduler-agnostic intermediate representation
- Conversion to scheduler-specific types happens in a separate translation layer
- Version the parser API independently from the rest of QuantumHPC

**Warning signs:**
- Parser imports `pkg/slurm/types.go`
- Adding a new scheduler requires modifying shared types
- Cannot run parser tests without QuantumHPC dependencies

**Phase to address:**
Phase 1 (Core Parser) - architectural boundary

---

### Pitfall 4: Silent Default Value Injection

**What goes wrong:**
Parser silently injects default values when directives are missing (`if spec.Nodes == 0 { spec.Nodes = 1 }`). This masks errors and creates jobs that run but with wrong resources.

**Why it happens:**
- "Be helpful" mentality - prevent crashes on partial input
- Defaults seem reasonable for MVP/test scripts
- No distinction between "explicitly set to zero" and "not set"

**How to avoid:**
- Return separate `Defaults` struct indicating what was defaulted
- Track which fields were explicitly parsed vs defaulted
- Provide strict mode that fails on missing required fields
- Document required vs optional fields per scheduler type
- Allow caller to control default behavior

**Warning signs:**
- Test cases expect default values that weren't in input
- Production jobs running with 1 node when user forgot to specify
- No way to distinguish "user set 0" from "user didn't set"

**Phase to address:**
Phase 1 (Core Parser) - affects output contract

---

### Pitfall 5: Incomplete Directive Coverage

**What goes wrong:**
Parser handles common directives but silently ignores others. Users expect full directive support and are surprised when `--begin`, `--array`, or site-specific directives are dropped.

**Why it happens:**
- Implementing "what we need right now"
- TODO comments accumulate without being addressed
- No tracking of coverage per scheduler type

Current gaps in existing code:
- `TODO: spec.Array = match[1]` (array jobs - PBS/SGE)
- `TODO: Add Priority field to JobSpec` (priority handling)
- `TODO: Parse relative offset` (begin time parsing)

**How to avoid:**
- Enumerate ALL directives per scheduler from official documentation
- Track directive coverage as a metric
- For unimplemented directives: preserve in `RawDirectives` map
- Fail fast in strict mode on unknown directives
- Document coverage matrix per scheduler

**Warning signs:**
- TODO comments in parser files
- Directives appearing in scripts but not in output
- Users asking "why doesn't X work?"

**Phase to address:**
Phase 2 (Scheduler Implementations) - must be systematic per scheduler

---

## Technical Debt Patterns

| Shortcut | Immediate Benefit | Long-term Cost | When Acceptable |
|----------|-------------------|----------------|-----------------|
| Single shared JobSpec type | Faster initial dev | Cannot support scheduler-specific features; tight coupling | Never - separate IR from the start |
| Regex for directive parsing | Quick implementation | Brittle; fails on edge cases; hard to extend | Prototyping only |
| Hardcoded default values | Simpler output | Masks user errors; impossible to know intent | Only with explicit opt-in |
| Skip unknown directives | "Fail gracefully" | Silent data loss; debugging nightmare | Never - preserve in raw map |
| Ignore time format variations | Simpler parsing | Valid scripts rejected | Never |

---

## Integration Gotchas

| Integration | Common Mistake | Correct Approach |
|-------------|----------------|------------------|
| Variable expansion (`$PBS_JOBID` -> `${SLURM_JOB_ID}`) | Do during parsing | Preserve original, expand at translation time |
| Queue -> QOS mapping | Hardcoded heuristics (`contains("gpu")` -> "high") | Externalized, configurable mapping rules |
| Memory units | Assume single unit | Normalize to bytes internally, format on output |
| Time formats | Support only HH:MM:SS | Support all documented formats per scheduler (MM, MM:SS, DD-HH:MM:SS, etc.) |

---

## Performance Traps

| Trap | Symptoms | Prevention | When It Breaks |
|------|----------|------------|----------------|
| Regex compilation on every parse | Slower with each additional directive pattern | Pre-compile regex at package init | ~1000+ parses/sec |
| String concatenation for script content | Memory pressure on large scripts | Use strings.Builder | Scripts > 1MB |
| Full file read before parsing | Memory spike on large scripts | Stream parsing with bufio.Scanner | Scripts > 10MB |

---

## "Looks Done But Isn't" Checklist

- [ ] **Array jobs:** Often missing array directive handling - verify `-J`, `-t`, `--array` parsing
- [ ] **Priority fields:** Often left as TODO - verify priority preservation/transformation
- [ ] **Begin time:** Often partially implemented - verify `--begin`, relative times
- [ ] **Dependencies:** Often simplified - verify all dependency types (afterok, afterany, afternotok, after)
- [ ] **Node constraints:** Often ignored - verify constraint/features parsing
- [ ] **Mail types:** Often mapped incorrectly - verify per-scheduler mail type semantics
- [ ] **Exit code handling:** Often not captured - verify how exit codes flow through

---

## Parser-Specific Anti-Patterns

### Anti-Pattern 1: The "Last One Wins" Pattern

**What:** Multiple directives for same field silently overwrite

```go
// Current code: last directive wins
if match := pbsRegex["select"].FindStringSubmatch(line); len(match) > 1 {
    // ... sets Nodes, CPUsPerTask
}
if match := pbsRegex["nodes"].FindStringSubmatch(line); len(match) > 1 {
    // ... overwrites Nodes, CPUsPerTask
}
```

**Why bad:** Valid PBS scripts can have both `select` and `nodes` - behavior is undefined, not error

**Instead:** Detect conflicts, either error or merge intelligently

---

### Anti-Pattern 2: Variable Expansion During Parse

**What:** Expanding `$PBS_JOBID` to `${SLURM_JOB_ID}` during parsing

**Why bad:**
- Parser now knows about target scheduler
- Cannot parse for other targets
- Original variable name lost for validation

**Instead:** Preserve original variables, expand in translation layer

---

### Anti-Pattern 3: Hardcoded Queue Semantics

**What:** `if strings.Contains(queueLower, "gpu") { return "high" }`

**Why bad:**
- Site-specific queue naming conventions
- "gpu-debug" queue might be low priority
- Cannot adapt to different sites

**Instead:** Externalize mapping, allow site configuration

---

## Recovery Strategies

| Pitfall | Recovery Cost | Recovery Steps |
|---------|---------------|----------------|
| Regex-first parsing | HIGH - parser rewrite | 1. Tokenizer layer 2. AST representation 3. Semantic extraction |
| Coupled types | MEDIUM - type extraction | 1. Define IR types 2. Add conversion layer 3. Deprecate direct coupling |
| Silent defaults | LOW - add tracking | 1. Add Defaults struct 2. Track source of each value 3. Add strict mode |
| Incomplete coverage | MEDIUM - systematic work | 1. Document all directives 2. Implement systematically 3. Track coverage metric |

---

## Pitfall-to-Phase Mapping

| Pitfall | Prevention Phase | Verification |
|---------|------------------|--------------|
| Regex-first parsing | Phase 1 (Core Parser) | Code review of parsing architecture; tokenizer-based approach |
| Scheduler detection priority | Phase 1 (Core Parser) | Test mixed-directive scripts; explicit type API |
| Implicit coupling | Phase 1 (Core Parser) | Parser can be imported without QuantumHPC; separate IR types |
| Silent defaults | Phase 1 (Core Parser) | Defaults struct in output; strict mode option |
| Incomplete coverage | Phase 2 (Scheduler Implementations) | Coverage matrix documented; all directives listed |
| Queue/QOS mapping heuristics | Phase 2 (Scheduler Implementations) | Externalized mapping config; no hardcoded semantics |
| Variable expansion in parser | Phase 2 (Scheduler Implementations) | Original variables preserved; test round-trip |

---

## Sources

- **Existing Codebase Analysis:** `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/` - extensive parser implementations
- **Test Files:** `/Users/lifeiscrazy/Documents/quantumhpc/pkg/parser/*_test.go` - reveals edge cases already encountered
- **TODO Comments:** `pkg/parser/pbs.go:208,220`, `pkg/parser/gridengine.go:205,220`, `pkg/slurm/parser.go:283` - known gaps
- **Concerns Documentation:** `.planning/codebase/CONCERNS.md` - tech debt inventory
- **Migration Documentation:** `docs/migrate-from-*.md` - scheduler-specific behavior expectations
- **Personal Experience:** Parser library development patterns, HPC ecosystem conventions

---

## Appendix: Current Parser State Summary

**Schedulers Implemented:**
- Slurm (`pkg/slurm/parser.go`) - Most complete
- PBS (`pkg/parser/pbs.go`) - Good coverage, some TODOs
- LSF (`pkg/parser/lsf.go`) - Basic coverage
- Grid Engine (`pkg/parser/gridengine.go`) - Basic coverage, some TODOs
- HTCondor (`pkg/parser/htcondor.go`) - Minimal
- Symphony (`pkg/symphony/parser.go`) - XML-based, separate architecture

**Known Issues from Codebase:**
- Memory units not normalized (gb vs GB vs G)
- Time format handling inconsistent across schedulers
- Variable expansion conflates parsing and translation
- No structured error reporting
- No position tracking for error messages

---

*Pitfalls research for: HPC Job Script Parser Library*
*Researched: 2026-02-23*
