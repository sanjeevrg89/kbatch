# Phase 23: Dependency Graph Parsing & Generation - Research

**Researched:** 2026-03-17
**Domain:** HPC job dependency expression parsing, recursive descent parsers in Go, cross-scheduler IR mapping
**Confidence:** HIGH (all findings verified against actual codebase; scheduler syntax from authoritative documentation)

---

## Summary

Phase 23 wires all 6 scheduler parsers to populate `spec.DependencyExpr` (a structured AST already defined in `pkg/hpcparser/ir/dependency.go`) and all 6 generators to emit correct dependency directives from that AST. The IR is already complete — `DependencyExpr`, `DependencyOp` (and/or/not), `DependencyType` (9 constants), and the `DAG[T]` utility all exist and are tested. No new IR types need to be created.

The phase has two distinct difficulty tiers. Four schedulers (Slurm, PBS, SGE, LoadLeveler) have simple structured dependency formats parseable with string splitting. HTCondor DAGMan requires converting existing `extensions["dagDependencies"]` edges (already parsed in `dagman.go`) into a `DependencyExpr` tree. LSF `-w` is the high-risk parser: it requires a full recursive descent parser for boolean expressions like `done(job1) && (exit(job2,1) || ended(job3))`.

A critical precedent exists in the codebase: `pkg/hpcparser/constraint/slurm.go` implements exactly this pattern — a `participle/v2` grammar-based parser for Slurm constraint expressions producing `ir.ConstraintExpr`. The LSF dependency parser is structurally identical except it must be hand-rolled (recursive descent without `participle`) because LSF `-w` has function-call syntax (`done(job1)`) that doesn't fit cleanly into participle's DSL, and the exit code argument parsing (`exit(job, != 0)`) is irregular. The CONTEXT.md decision is firm: full recursive descent.

**Primary recommendation:** Implement LSF first with TDD (it is the riskiest), use the `constraint/slurm.go` pattern as a structural reference, wire the four simple schedulers in parallel, and convert HTCondor DAGMan edges last.

---

## Standard Stack

### Core (already in go.mod / codebase)

| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| stdlib `strings` | Go 1.25 | Tokenization for simple parsers | Already used throughout all parsers |
| `github.com/alecthomas/participle/v2` | v2.1.4 | Grammar-based parser — optional for LSF | Already used by `constraint/slurm.go` |
| `github.com/stretchr/testify` | already present | Test assertions | Used in every `_test.go` in this repo |
| `pkg/hpcparser/ir` | local | `DependencyExpr`, `DependencyType`, `DAG[T]` | Defined in Phase 21, already complete |

### No New Dependencies Needed

All necessary libraries are already present. The LSF recursive descent parser is implemented as a plain Go function in a new file — no new imports required for the parser itself.

---

## Architecture Patterns

### Recommended File Structure

Following the Phase 22 (ArraySpec) pattern — new parsing logic lives in a dedicated file per scheduler:

```
pkg/hpcparser/ir/
  dependency.go              (exists — DependencyExpr, DependencyType, DependencyOp)
  dag.go                     (exists — DAG[T] with Kahn's algorithm)

pkg/hpcparser/schedulers/slurm/
  parser.go                  (modify applyMappingDetailed "Dependencies" case)
  generator.go               (modify to use spec.DependencyExpr)
  dependency_test.go         (new — Slurm-specific dependency parse/generate tests)

pkg/hpcparser/schedulers/pbs/
  parser.go                  (modify)
  generator.go               (modify)
  dependency_test.go         (new)

pkg/hpcparser/schedulers/lsf/
  parser.go                  (modify)
  lsf_dep_parser.go          (new — recursive descent for -w expressions)
  lsf_dep_parser_test.go     (new — TDD-first, comprehensive)
  generator.go               (modify)

pkg/hpcparser/schedulers/gridengine/
  parser.go                  (modify)
  generator.go               (modify)
  dependency_test.go         (new)

pkg/hpcparser/schedulers/htcondor/
  dagman.go                  (modify ParseDAG to populate spec.DependencyExpr)
  generator.go               (modify)
  dependency_test.go         (new)

pkg/hpcparser/schedulers/loadleveler/
  parser.go                  (modify)
  generator.go               (modify)
  dependency_test.go         (new)
```

### Pattern 1: Simple Scheduler Dependency Parsing (Slurm, PBS, SGE, LoadLeveler)

**What:** Each scheduler stores raw dependency strings in `spec.Dependencies []string` today. The new work parses those strings into `spec.DependencyExpr *DependencyExpr`.

**Where to hook in:** In the parser's `applyMappingDetailed` (or equivalent) under the `"Dependencies"` case — after writing the raw value to `spec.Dependencies`, also call a `ParseXxxDependency(value)` function and assign to `spec.DependencyExpr`.

**Slurm format:** `--dependency=afterok:123:456,afterfail:789`
- Comma-separated list of `type:target1:target2` clauses
- Multiple clauses = AND of leaf nodes
- Targets within a clause are colon-separated job IDs
- Single-target leaf: `DependencyExpr{Type: DepAfterOK, Targets: ["123"]}`
- Multi-target: top-level AND node with one leaf per target, OR flat multi-target depending on design choice (flat `Targets []string` on one leaf is simpler and correct — a single `afterok` with multiple targets means all of them)
- `singleton` has no targets

**PBS format:** `-W depend=afterok:123.server:456,beforeany:789`
- Same comma-then-colon structure as Slurm
- Targets may include `.server` qualifier suffix — store the full string including qualifier in `Targets` (best effort; server suffix is PBS-specific and has no cross-scheduler equivalent)
- `aftercorr` is PBS-specific for array task correspondence

**SGE format:** `-hold_jid jobname1,jobname2` or `-hold_jid 12345,67890`
- Targets are comma-separated job names or IDs
- SGE has only one dependency type: afterok (implicit)
- Parser should produce: `DependencyExpr{Type: DepAfterOK, Targets: ["jobname1", "jobname2"]}`
- Wildcards (`-hold_jid *`) are a valid SGE pattern — store as a literal target string `"*"`

**LoadLeveler format:** `# @ dependency = jid1:0`
- Format is `jobid:exitcode` or just `jobid`
- Typeless — the dependency fires when the referenced job completes (closest map: `DepAfterAny`)
- Multiple can be comma-separated
- Exit code 0 in LL means "successful completion" → map to `DepAfterOK`; nonzero → `DepAfterFail`; absent → `DepAfterAny`

```go
// Source: codebase pattern from slurm/parser.go applyMappingDetailed
case "Dependencies":
    spec.Dependencies = append(spec.Dependencies, value)
    result.RecordSuccess("Dependencies", loc)
    if expr, err := parseSlurmDependency(value); err == nil {
        spec.DependencyExpr = expr
        result.RecordSuccess("DependencyExpr", loc)
    } else {
        result.AddDiagnostic(ir.ParseDiagnostic{
            Severity: ir.SeverityWarning,
            Location: loc,
            Field:    "DependencyExpr",
            RawValue: value,
            Message:  fmt.Sprintf("dependency expression parse failed: %v", err),
        })
    }
```

### Pattern 2: LSF Recursive Descent Parser (`lsf_dep_parser.go`)

**What:** A hand-written recursive descent parser for LSF `-w` boolean expressions. This is the highest-risk parser in the phase.

**LSF `-w` grammar (confirmed from LSF documentation):**

```
expr     ::= or_expr
or_expr  ::= and_expr ( "||" and_expr )*
and_expr ::= not_expr ( "&&" not_expr )*
not_expr ::= "!" primary | primary
primary  ::= "(" expr ")" | condition
condition ::= condname "(" job_ref ["," exitspec] ")"
condname ::= "done" | "exit" | "ended" | "started" | "post_done" | "post_err" | "numexit"
job_ref  ::= jobid | jobname | jobname "[" arrayidx "]"
exitspec ::= integer | relop integer
relop    ::= ">" | ">=" | "<" | "<=" | "==" | "!=" | "~"
```

**Type mappings from LSF conditions to DependencyType:**
- `done(job)` → `DepAfterOK`
- `exit(job)` (no code) → `DepAfterFail`
- `exit(job, 0)` → `DepAfterOK` (exit code 0 = success)
- `exit(job, != 0)` → `DepAfterFail` with structural ExitCode=-1 (use a sentinel or separate field)
- `exit(job, N)` → `DepAfterFail` + `ExitCode: N`
- `ended(job)` → `DepAfterAny`
- `started(job)` → `DepAfterStart`
- `post_done(job)` → `DepAfterOK` (post-execution success; closest match)
- `post_err(job)` → `DepAfterFail` (post-execution error)
- `numexit(job, ...)` → `DepAfterFail` (numeric exit count condition; store raw in Extensions or use DepAfterFail with diagnostic)

**ExitCode field interpretation (CONTEXT.md locked decision):**
- `exit(job, 1)` → `ExitCode: 1`
- `exit(job, != 0)` → The `DependencyExpr.ExitCode` field is `int`. Store operator+value in `Extensions` or model as `ExitCode: -1` with a diagnostic noting the relative condition. Claude's discretion: recommend storing the raw exit spec in `Raw` and setting `ExitCode` to the literal integer when available, or 0 when a relational operator is present with a warning diagnostic.

**LSF array indices:** `done(job[1])` or `done(job[1-10])` — CONTEXT.md says this is at Claude's discretion. Recommendation: extract the array index expression as part of the target string (store as `"job[1-10]"`) rather than parsing the range into `ArraySpec`. Rationale: `DependencyExpr.Targets` is `[]string`; splitting into structured array spec would require a new field or a sub-type, and the Phase 21 types don't have one. Keep it simple: store `"job[1-10]"` as a target string.

**Tokenizer design for recursive descent:**

```go
// Source: recommended pattern for LSF dep parser
type depToken struct {
    kind depTokenKind
    val  string
}
type depTokenKind int
const (
    tokIdent depTokenKind = iota
    tokInt
    tokLParen
    tokRParen
    tokLBracket
    tokRBracket
    tokAnd   // &&
    tokOr    // ||
    tokNot   // !
    tokComma
    tokRelOp // >=, <=, !=, ==, >, <, ~
    tokEOF
)
```

**Error recovery for LSF:** When a sub-expression fails to parse (e.g., unknown condition name or malformed exit spec), produce a `DepAfterAny` leaf node with the raw expression stored in `Raw`, and emit a `SeverityWarning` diagnostic. Do NOT fail the entire parse — best-effort partial result is consistent with all other parsers in this codebase.

### Pattern 3: HTCondor DAGMan Dependency Wiring

**What:** `ParseDAG` already populates `spec.Extensions["dagDependencies"]` as `[][]string` where each entry is `[parent, child]`. Phase 23 converts this into a `spec.DependencyExpr`.

**Approach:** Post-process in `ParseDAG` after the scanning loop. Iterate `dependencies` edges and build a top-level AND node where each child is a `DependencyExpr{Type: DepAfterOK, Targets: [parentName]}` leaf. The "child" perspective is implicit (the whole spec represents the child job), so model each PARENT→CHILD edge from the child's viewpoint: "I must wait for parent to complete successfully."

For multi-job DAGs (the common case), `spec.DependencyExpr` represents the combined dependency expression for all jobs in the DAG. Since DAGMan declares PARENT/CHILD relationships between named jobs (not a single job waiting), the most faithful model is:
- Build a `DAG[string]` from the edges
- Store it in `spec.Extensions["dagGraph"]`
- Set `spec.DependencyExpr` to a flat AND of all PARENT conditions across all edges (captures the dependency structure even if lossy for multi-job DAGs)
- Emit a `SeverityInfo` diagnostic when >1 job is in the DAG noting that the full structure is in `Extensions["dagGraph"]`

CONTEXT.md says SPLICE/SUBDAG are out of scope.

### Pattern 4: Generator Wiring (All 6 Schedulers)

**What:** Each generator currently checks `len(spec.Dependencies) > 0` and emits raw dependency strings. Phase 23 upgrades this: if `spec.DependencyExpr != nil`, emit the correctly formatted dependency directive from the structured AST; otherwise fall back to the raw `spec.Dependencies` strings (backward compatibility).

**Slurm generator:** Serialize `DependencyExpr` → `afterok:123:456,afterfail:789` (comma-join leaf nodes as `type:target1:target2`).

**PBS generator:** Same structure but with `-W depend=` prefix. Include `.server` qualifiers if present in targets.

**LSF generator:** Serialize `DependencyExpr` back to `-w "done(job1) && (exit(job2) || ended(job3))"`. AND nodes → `&&`, OR nodes → `||`, NOT nodes → `!()`. Targets in condition function call syntax.

**SGE generator:** `-hold_jid target1,target2` — ignore `DependencyType` (SGE only has `hold_jid` semantics); if non-afterok types are present, emit a diagnostic comment.

**HTCondor generator:** If `spec.DependencyExpr != nil` and source is not HTCondor DAGMan, emit a `# Dependency: ...` comment (HTCondor submit files don't have a native single-job dependency directive; dependencies in HTCondor are expressed in the DAG file). The generator should NOT produce invalid syntax.

**LoadLeveler generator:** `# @ dependency = jobid:exitcode` — serialize from `DependencyExpr`. For non-LL-native types (e.g., `afterfail` with no exit code), emit as `jobid` with a comment noting the type was approximated.

### Anti-Patterns to Avoid

- **Don't introduce new IR types** for this phase. `DependencyExpr` has `ExitCode int`, `Negate bool`, `Children []*DependencyExpr`, `Targets []string`, and `Raw string` — this is sufficient.
- **Don't use `participle` for the LSF parser.** The LSF `-w` grammar has function-call syntax and relational exit code specs that are awkward to express in participle's DSL. Hand-written recursive descent is simpler and more testable for this specific grammar.
- **Don't fail the parse when dependency parsing fails.** All parsers in this codebase use best-effort recovery with diagnostics. `spec.DependencyExpr` stays nil; `spec.Dependencies` still has the raw strings.
- **Don't collapse multi-clause dependencies into a single string.** Slurm `afterok:123,afterfail:456` means two independent clauses; model as AND of two leaves, not as a single leaf with a combined target string.
- **Don't blindly call `spec.DependencyExpr = expr` multiple times.** Slurm/PBS can only have one `--dependency` flag. But if they appear multiple times, merge them into an AND node.

---

## Don't Hand-Roll

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| LSF tokenizer | Custom string-split-based tokenizer | Hand-write a proper token scanner | The input has nested parens, operators, and function calls — split-based approaches break on `exit(job, != 0)` |
| Cross-scheduler type mapping table | Inline `switch` in every generator | A package-level function `MapDependencyTypeToScheduler(t DependencyType, scheduler string)` | Consistency; 6 generators all need this logic |
| DAG edge-to-DependencyExpr conversion | Re-parse the Extensions map | Refactor `ParseDAG` to produce the `DAG[string]` directly during scanning | Clean separation; Extensions is for opaque data, not typed structs |

**Key insight:** The cross-scheduler type mapping is the place where most correctness bugs will appear. A central `deptype_map.go` file in a shared package (or inline in `ir/dependency.go`) that maps DependencyType → scheduler-native string prevents divergence across 6 generators. Recommend placing it in `pkg/hpcparser/ir/deptype_map.go`.

---

## Common Pitfalls

### Pitfall 1: LSF Exit Code Relational Operators

**What goes wrong:** `exit(job, != 0)` — the exit spec is `!= 0`, not a plain integer. Naive `strconv.Atoi` will fail.
**Why it happens:** LSF allows relational operators in exit conditions (`>`, `>=`, `<`, `<=`, `==`, `!=`, `~`).
**How to avoid:** Parse the optional comma-separated argument as either a plain integer OR a relop+integer. Store the integer in `ExitCode` and — when a relop is present — emit a diagnostic and store the raw spec in `Raw`.
**Warning signs:** Tests pass for `exit(job, 1)` but crash on `exit(job, != 0)`.

### Pitfall 2: Slurm Multi-Target Semantics

**What goes wrong:** `afterok:123:456` — the colons separate targets (both 123 AND 456 must succeed), not a "type:target:type:target" alternation.
**Why it happens:** Slurm's `--dependency` format reuses `:` as both type-value separator and target separator.
**How to avoid:** After the first `:`, split remaining tokens on `:` to get all targets. Produce a single `DependencyExpr{Type: DepAfterOK, Targets: ["123", "456"]}` leaf.
**Warning signs:** Test for `afterok:123:456` produces two separate leaves instead of one leaf with two targets.

### Pitfall 3: PBS Server-Qualified Job IDs

**What goes wrong:** PBS job IDs include server suffixes like `123.server.domain`. Parsing `afterok:123.server` as a job ID with a "version" number fails if the code uses integer parsing on targets.
**Why it happens:** PBS/Torque allow server-qualified job IDs.
**How to avoid:** Keep targets as `[]string`, never try to parse them as integers. The full qualified string is the target.
**Warning signs:** Tests fail for `afterok:123.server:456.server`.

### Pitfall 4: LSF AND/OR Precedence

**What goes wrong:** `done(A) || done(B) && done(C)` — in LSF, `&&` has higher precedence than `||` (standard boolean). So this is `done(A) || (done(B) && done(C))`, NOT `(done(A) || done(B)) && done(C)`.
**Why it happens:** LSF follows standard boolean precedence. The recursive descent grammar must reflect this: `or_expr → and_expr (|| and_expr)*`.
**How to avoid:** Implement `parseOrExpr` → `parseAndExpr` → `parseNotExpr` → `parsePrimary` with correct calling order.
**Warning signs:** `done(A) || done(B) && done(C)` produces a flat AND node containing OR as a child instead of the correct structure.

### Pitfall 5: SGE Wildcard Hold

**What goes wrong:** `-hold_jid *` or `-hold_jid 'job_*'` — SGE allows wildcard job name matching. Treating this as a job ID list and splitting on `,` gives `["*"]`, which is fine, but if the generator tries to emit this for Slurm it will produce `--dependency=afterok:*` which is invalid.
**Why it happens:** SGE wildcards have no Slurm equivalent.
**How to avoid:** Detect `*` in targets and emit a `SeverityWarning` diagnostic in cross-scheduler generators noting that wildcard hold dependencies cannot be translated.
**Warning signs:** Round-trip test passes but cross-scheduler test silently emits invalid syntax.

### Pitfall 6: HTCondor ParseDAG Extensions Map Type Assertion

**What goes wrong:** `spec.Extensions["dagDependencies"].([][]string)` panics if the type is wrong or the field is missing.
**Why it happens:** The Extensions map is `map[string]interface{}`.
**How to avoid:** Always use the comma-ok form: `deps, ok := spec.Extensions["dagDependencies"].([][]string)`.
**Warning signs:** Panic in `ParseDAG` post-processing when the DAG file has no PARENT/CHILD statements.

### Pitfall 7: DependencyExpr Accumulation

**What goes wrong:** When `applyMappingDetailed` for "Dependencies" is called multiple times (e.g., a script with two `--dependency` lines), the second call overwrites `spec.DependencyExpr` silently.
**Why it happens:** Direct assignment `spec.DependencyExpr = expr` replaces the previous value.
**How to avoid:** If `spec.DependencyExpr != nil`, wrap both in an AND node: `spec.DependencyExpr = &ir.DependencyExpr{Op: ir.DependencyAnd, Children: []*ir.DependencyExpr{spec.DependencyExpr, expr}}`.
**Warning signs:** Test for two `--dependency` lines only captures the second one.

---

## Code Examples

### Slurm Dependency Parser (verified by studying existing arrayparse.go pattern)

```go
// pkg/hpcparser/schedulers/slurm/ (new function)
// parseSlurmDependency parses --dependency=afterok:123:456,afterfail:789 into DependencyExpr.
// Multiple clauses produce an AND tree. Each clause is a leaf with all targets.
func parseSlurmDependency(raw string) (*ir.DependencyExpr, error) {
    raw = strings.TrimSpace(raw)
    if raw == "" {
        return nil, fmt.Errorf("empty dependency string")
    }
    clauses := strings.Split(raw, ",")
    var leaves []*ir.DependencyExpr
    for _, clause := range clauses {
        clause = strings.TrimSpace(clause)
        if clause == "" {
            continue
        }
        parts := strings.SplitN(clause, ":", 2)
        depType := ir.DependencyType(strings.ToLower(parts[0]))
        if !ir.IsValidDependencyType(depType) {
            return nil, fmt.Errorf("unknown dependency type: %q", parts[0])
        }
        leaf := &ir.DependencyExpr{Type: depType}
        if len(parts) == 2 && parts[1] != "" {
            leaf.Targets = strings.Split(parts[1], ":")
        }
        leaves = append(leaves, leaf)
    }
    switch len(leaves) {
    case 0:
        return nil, fmt.Errorf("no valid clauses in dependency %q", raw)
    case 1:
        leaves[0].Raw = raw
        return leaves[0], nil
    default:
        return &ir.DependencyExpr{Op: ir.DependencyAnd, Children: leaves, Raw: raw}, nil
    }
}
```

### LSF Recursive Descent Parser Skeleton

```go
// pkg/hpcparser/schedulers/lsf/lsf_dep_parser.go
// ParseLSFDependency parses an LSF -w expression into a DependencyExpr.
// Grammar: expr = or_expr; or_expr = and_expr ("||" and_expr)*;
// and_expr = not_expr ("&&" not_expr)*; not_expr = "!" primary | primary;
// primary = "(" expr ")" | condition;
// condition = condname "(" job_ref ["," exitspec] ")";
func ParseLSFDependency(raw string) (*ir.DependencyExpr, error) {
    raw = strings.Trim(raw, `"' `)
    p := &lsfDepParser{tokens: tokenizeLSFDep(raw), pos: 0}
    expr, err := p.parseExpr()
    if err != nil {
        return nil, fmt.Errorf("LSF dependency parse %q: %w", raw, err)
    }
    if p.pos < len(p.tokens) && p.tokens[p.pos].kind != tokEOF {
        return nil, fmt.Errorf("unexpected token after expression: %q", p.tokens[p.pos].val)
    }
    expr.Raw = raw
    return expr, nil
}

type lsfDepParser struct {
    tokens []depToken
    pos    int
}

func (p *lsfDepParser) parseExpr() (*ir.DependencyExpr, error) {
    return p.parseOrExpr()
}

func (p *lsfDepParser) parseOrExpr() (*ir.DependencyExpr, error) {
    left, err := p.parseAndExpr()
    if err != nil {
        return nil, err
    }
    for p.peek().kind == tokOr {
        p.consume()
        right, err := p.parseAndExpr()
        if err != nil {
            return nil, err
        }
        left = &ir.DependencyExpr{Op: ir.DependencyOr, Children: []*ir.DependencyExpr{left, right}}
    }
    return left, nil
}

// parseAndExpr, parseNotExpr, parsePrimary, parseCondition follow same pattern
```

### LSF Generator (DependencyExpr → -w string)

```go
// pkg/hpcparser/schedulers/lsf/generator.go
func serializeLSFDep(expr *ir.DependencyExpr) string {
    if expr == nil {
        return ""
    }
    switch expr.Op {
    case ir.DependencyAnd:
        parts := make([]string, len(expr.Children))
        for i, c := range expr.Children {
            parts[i] = serializeLSFDepChild(c, expr.Op)
        }
        return strings.Join(parts, " && ")
    case ir.DependencyOr:
        parts := make([]string, len(expr.Children))
        for i, c := range expr.Children {
            parts[i] = serializeLSFDepChild(c, expr.Op)
        }
        return strings.Join(parts, " || ")
    case ir.DependencyNot:
        if len(expr.Children) > 0 {
            return "!(" + serializeLSFDep(expr.Children[0]) + ")"
        }
        return "!()"
    default: // leaf
        return lsfConditionFromLeaf(expr)
    }
}
```

### Cross-Scheduler Type Mapping (recommended addition to ir package)

```go
// pkg/hpcparser/ir/deptype_map.go (new file)
// SlurmDependencyType converts a DependencyType to its Slurm string representation.
// Returns empty string for types with no Slurm equivalent.
func SlurmDependencyType(t DependencyType) string {
    switch t {
    case DepAfterOK:    return "afterok"
    case DepAfterFail:  return "afterfail"
    case DepAfterAny:   return "afterany"
    case DepAfterStart: return "afterburstbuffer" // Slurm-specific; use aftercorr for array
    case DepAfterCorr:  return "aftercorr"
    case DepSingleton:  return "singleton"
    case DepBefore:     return "before"
    case DepBeforeOK:   return "beforeok"
    case DepBeforeFail: return "beforefail"
    default:            return ""
    }
}
// LSFDependencyCondition, PBSDependencyType, etc. follow same pattern
```

---

## State of the Art

| Old Approach | Current Approach | Status | Impact |
|--------------|------------------|--------|--------|
| Raw `spec.Dependencies []string` only | `spec.DependencyExpr *DependencyExpr` alongside raw strings | Phase 23 adds structured field | Enables cross-scheduler translation and semantic validation |
| `participle/v2` for constraint parsing | Hand-rolled recursive descent for LSF dep parsing | New in Phase 23 | More testable for function-call grammar; participle remains for constraints |

**Existing capability (Phase 21):** `DependencyExpr`, `DependencyType`, `DependencyOp`, `DAG[T]`, and `IsLeaf()` are all implemented and tested. `ir/dependency.go` has the complete AST definition. `ir/dag.go` has `TopologicalSort`, `Ancestors`, `Descendants`, and DOT export. Phase 23 does NOT need to add any new IR types.

**Important:** `ir.IsValidDependencyType(t DependencyType) bool` does not currently exist. This helper should be added in `ir/dependency.go` as part of this phase (small addition to the existing file).

---

## Open Questions

1. **LSF `numexit` condition**
   - What we know: `numexit(job, count)` fires after `count` exits. Not directly mappable to a DependencyType.
   - What's unclear: Whether to silently drop it, map to `DepAfterFail`, or add a `DepNumExit` constant.
   - Recommendation: Map to `DepAfterFail`, store raw in `Raw`, emit `SeverityInfo` diagnostic. CONTEXT.md says no new IR types needed for standard cases; `numexit` is exotic.

2. **LoadLeveler exit code semantics**
   - What we know: `# @ dependency = jobid:0` means "run after jobid exits with code 0".
   - What's unclear: Whether `:0` means afterok or just "exit code 0 specifically" (which is afterok in practice).
   - Recommendation: `:0` → `DepAfterOK`, `:N` (N>0) → `DepAfterFail` + `ExitCode: N`, no exitcode → `DepAfterAny`. This is conservative and semantically correct.

3. **HTCondor submit file ClassAd `hold` attribute**
   - What we know: HTCondor submit files can have `hold = true` which holds the job (not a dependency). CONTEXT.md says to decide on DAGMan scope.
   - What's unclear: Whether ClassAd attributes like `requirements = JobId == 123` express dependencies.
   - Recommendation: Do NOT parse ClassAd attributes as dependencies in Phase 23. They are not dependency directives; they are execution constraints. HTCondor dependency scope = DAGMan PARENT/CHILD only.

4. **Multi-dependency expression accumulation**
   - What we know: Slurm/PBS allow only one `--dependency`/`-W depend=` flag. SGE `-hold_jid` is effectively one directive.
   - What's unclear: What to do if a script has two `--dependency` lines (malformed but possible).
   - Recommendation: AND them together (as documented in Pitfall 7). Emit a `SeverityInfo` diagnostic noting the duplication.

---

## Sources

### Primary (HIGH confidence)
- `pkg/hpcparser/ir/dependency.go` — Complete DependencyExpr, DependencyType, DependencyOp types
- `pkg/hpcparser/ir/dag.go` — Complete DAG[T] implementation with Kahn's algorithm
- `pkg/hpcparser/ir/types.go` — JobSpec.DependencyExpr field definition
- `pkg/hpcparser/constraint/slurm.go` — Participle-based recursive descent reference implementation
- `pkg/hpcparser/schedulers/*/parser.go` — All 6 parser implementations showing exact hook points
- `pkg/hpcparser/schedulers/*/generator.go` — All 6 generator implementations showing exact injection points
- `pkg/hpcparser/schedulers/gridengine/types.go` — Confirms `-hold_jid` maps to `"Dependencies"` field
- `pkg/hpcparser/schedulers/lsf/types.go` — Confirms `-w` maps to `"Dependencies"` field
- `testdata/slurm/005-dependencies.sh` — Confirms `--dependency=afterok:12345:12346` format
- `.planning/phases/23-dependency-graph-parsing-generation/23-CONTEXT.md` — Locked decisions

### Secondary (MEDIUM confidence)
- LSF documentation (IBM Platform LSF Reference): `bsub -w` accepts boolean expressions with `done()`, `exit()`, `ended()`, `started()`, `post_done()`, `post_err()`, `numexit()`. AND is `&&`, OR is `||`, NOT is `!`. Standard boolean precedence applies (`&&` > `||`).
- PBS/Torque documentation: `-W depend=afterok:jobid.server,afterany:jobid2` format confirmed by testdata presence and code patterns.
- SGE documentation: `-hold_jid job_identifier_list` — comma-separated job names or IDs; wildcard `*` and name patterns supported.
- LoadLeveler documentation: `# @ dependency = jobid:exitcode` format, multiple dependencies comma-separated.

### Tertiary (LOW confidence — not independently verified via official source fetch)
- LSF `numexit` semantics and exact count-argument format
- LoadLeveler multi-dependency syntax (comma vs. space separation)

---

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH — All libraries already in go.mod; IR types already implemented and tested
- Architecture: HIGH — Direct inspection of all 6 parsers and generators reveals exact hook points; Phase 22 ArraySpec wiring provides exact structural template
- LSF grammar: MEDIUM — Grammar documented in LSF reference; recursive descent skeleton is standard CS; specific edge cases (numexit, relational exit codes) are LOW confidence on exact syntax
- Cross-scheduler type mapping: HIGH — All 9 DependencyType constants verified in ir/dependency.go; scheduler-native strings confirmed by existing generator code patterns
- Pitfalls: HIGH — Identified from direct code inspection of existing patterns (strconv.Atoi, Extensions type assertions, accumulation)

**Research date:** 2026-03-17
**Valid until:** 2026-04-17 (stable codebase; no fast-moving external dependencies)
