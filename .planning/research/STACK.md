# Technology Stack: v3.0 Array Jobs, Dependency Graphs, and WASM Compilation

**Project:** HPC Script Parser & Deployer
**Researched:** 2026-03-15
**Scope:** Stack ADDITIONS for v3.0 features only (array job parsing, dependency graph parsing, WASM compilation for browser/edge)
**Overall Confidence:** HIGH (verified against official docs, codebase analysis, and multiple sources)

---

## Decision Summary

| Feature Area | Recommendation | External Dependency? |
|---|---|---|
| Array job range parsing | Hand-roll parser; stdlib only | NO |
| Dependency graph (DAG) | Hand-roll ~100-line DAG; do NOT use `dominikbraun/graph` | NO |
| WASM compilation (browser) | Standard Go compiler `GOOS=js GOARCH=wasm` | NO (build target only) |
| WASM compilation (edge/WASI) | Standard Go compiler `GOOS=wasip1 GOARCH=wasm` | NO (build target only) |
| WASM binary optimization | `binaryen` (wasm-opt) as build-time tool | YES - build tool, not Go dep |
| JS/WASM bridge glue | Go stdlib `wasm_exec.js` + thin wrapper | NO |

**Net new Go dependencies: 0.** Everything uses stdlib or hand-rolled code. Build tooling additions only.

---

## Array Job Range Parsing: No New Dependency

### What Needs Parsing

Array job index expressions across schedulers:

| Scheduler | Syntax | Examples |
|---|---|---|
| Slurm | `--array=RANGE[%MAX]` | `1-100`, `1-10:2`, `1,3,5,7`, `1-100%10` |
| PBS | `-J RANGE` | `1-100`, `1-100:2` |
| LSF | `-J "name[RANGE]"` | `1-100`, `1-100:2`, `1,3,5` |
| SGE | `-t RANGE` | `1-100`, `1-100:2` |
| HTCondor | `queue N` | `queue 100` (simpler model) |

### Why No Library Needed

Array index expressions are simple: they are comma-separated lists of `start[-end[:step]]` with an optional trailing `%maxConcurrent`. This is a 50-line parser, not a grammar problem. Using participle (already in the project) would be overkill -- the syntax has no nesting, no operator precedence, no ambiguity.

### Recommended IR Type

```go
// ArraySpec is the parsed representation of an array job index expression.
type ArraySpec struct {
    Ranges        []ArrayRange `json:"ranges"`                    // Parsed index ranges
    MaxConcurrent int          `json:"max_concurrent,omitempty"`   // Slurm %N throttle
    Raw           string       `json:"raw"`                        // Original expression
}

// ArrayRange is a single contiguous range within an array spec.
type ArrayRange struct {
    Start int `json:"start"`
    End   int `json:"end"`            // Same as Start for single indices
    Step  int `json:"step,omitempty"` // Default 1
}

// Expand returns all individual indices in the array spec.
func (a *ArraySpec) Expand() []int { ... }

// Count returns the total number of tasks without expanding.
func (a *ArraySpec) Count() int { ... }
```

### Integration Point

The existing `ir.JobSpec.ArrayIndex` field is currently a raw `string`. The change:

```go
// Before (current)
ArrayIndex string `json:"array_index,omitempty"`

// After (v3.0)
ArrayIndex string     `json:"array_index,omitempty"`     // Preserved for compat
ArraySpec  *ArraySpec `json:"array_spec,omitempty"`      // Parsed representation
```

This mirrors the existing pattern where `Constraints` (string) coexists with `ConstraintExpr` (*ConstraintExpr). Same approach, proven pattern.

---

## Dependency Graph (DAG): Hand-Roll, Do NOT Use dominikbraun/graph

### What dominikbraun/graph Offers

`dominikbraun/graph` v0.23.0 (latest, released July 2023) is a generic graph library with:
- Topological sort (Kahn's algorithm)
- Cycle detection
- Transitive reduction
- Zero external dependencies
- ~90% test coverage

### Why NOT to Use It

1. **API instability.** The library is v0.x ("the public API shouldn't be considered stable"). For a library embedded in our IR, API churn is unacceptable.

2. **Massive over-abstraction.** We need exactly 3 operations: add edge, detect cycles, topological sort. `dominikbraun/graph` provides ~40 graph algorithms we will never use. The useful surface area is <5% of the library.

3. **Our graph is tiny.** HPC dependency graphs have 2-20 nodes typically, 100 nodes in extreme cases. Performance characteristics of graph algorithms are irrelevant at this scale. A naive O(V+E) topological sort on 20 nodes takes nanoseconds.

4. **Last release 2+ years ago** (July 2023). While zero-dependency libraries age well, the lack of activity combined with v0 status is a yellow flag.

5. **Serialization mismatch.** Our IR serializes to JSON with `omitempty`. `dominikbraun/graph` uses its own internal representation that does not map cleanly to our existing JSON schema.

### What to Build Instead

A ~100-line `dag` package with:

```go
package dag

// Graph is a simple directed acyclic graph for job dependencies.
type Graph struct {
    nodes map[string]*Node
    edges map[string][]Edge
}

type Node struct {
    JobID   string            `json:"job_id"`
    Name    string            `json:"name,omitempty"`
    Meta    map[string]string `json:"meta,omitempty"`
}

type Edge struct {
    From      string         `json:"from"`
    To        string         `json:"to"`
    Type      DependencyType `json:"type"`
}

type DependencyType string

const (
    AfterOK    DependencyType = "afterok"
    AfterAny   DependencyType = "afterany"
    AfterNotOK DependencyType = "afternotok"
    After      DependencyType = "after"
    Singleton  DependencyType = "singleton"
)

// AddNode adds a job to the graph.
func (g *Graph) AddNode(id, name string) error { ... }

// AddEdge adds a dependency. Returns error if it would create a cycle.
func (g *Graph) AddEdge(from, to string, depType DependencyType) error { ... }

// TopologicalSort returns nodes in valid execution order.
func (g *Graph) TopologicalSort() ([]string, error) { ... }

// Validate checks for cycles and dangling references.
func (g *Graph) Validate() []error { ... }
```

This is ~100 lines of implementation. Topological sort is Kahn's algorithm in ~30 lines. Cycle detection is a byproduct of topological sort (if not all nodes are visited, there is a cycle).

### Dependency Expression Parsing

The dependency expressions also need parsing. These are scheduler-specific:

| Scheduler | Syntax | Example |
|---|---|---|
| Slurm | `--dependency=TYPE:JOBID[:JOBID...]` | `afterok:12345:12346`, `afterany:100,afterok:200` |
| PBS | `-W depend=TYPE:JOBID[:JOBID...]` | `afterok:123.pbs01` |
| LSF | `-w "done(JOBID) && started(JOBID)"` | `done(12345) && exit(12346,1)` |
| HTCondor | `PARENT/CHILD` in DAGMan `.dag` files | `PARENT A CHILD B C` |

Slurm/PBS are simple colon-separated parsing (no library needed). LSF's `-w` expressions use `done()`, `exit()`, `started()`, `ended()` functions with `&&`/`||` operators -- this COULD use participle, but the expressions are simple enough for hand-written parsing.

### IR Addition

```go
// DependencySpec is the parsed representation of job dependencies.
type DependencySpec struct {
    Rules []DependencyRule `json:"rules"`
    Graph *dag.Graph       `json:"graph,omitempty"` // Built when multiple jobs parsed together
}

type DependencyRule struct {
    Type   string   `json:"type"`    // "afterok", "afterany", etc.
    JobIDs []string `json:"job_ids"` // Referenced job IDs
    Raw    string   `json:"raw"`     // Original expression
}
```

---

## WASM Compilation: Standard Go Compiler, NOT TinyGo

### The Critical Constraint: participle Requires Full Reflection

This project uses `alecthomas/participle/v2` for constraint grammar parsing. Participle relies heavily on Go's `reflect` package:
- `reflect.Type.NumField()` for struct tag parsing
- `reflect.Type.Method()` for grammar construction
- `reflect.Value.Set()` for AST node population

**TinyGo's reflect package is incomplete.** Key methods like `reflect.Type.Method()`, `reflect.Type.NumOut()`, and `reflect.Value.Method()` are unimplemented. This means participle CANNOT compile under TinyGo.

**Verdict: TinyGo is ruled out.** Use the standard Go compiler for all WASM targets.

### Two WASM Targets

| Target | Command | Use Case | JS Interop |
|---|---|---|---|
| Browser | `GOOS=js GOARCH=wasm go build` | Browser-based parser playground, in-page validation | YES via `syscall/js` |
| Edge/WASI | `GOOS=wasip1 GOARCH=wasm go build` | Cloudflare Workers, Deno Deploy, server-side WASM | NO (WASI syscalls) |

### Browser Target (`GOOS=js GOARCH=wasm`)

**How it works:**
1. Compile parser library to `.wasm` binary
2. Include Go's `wasm_exec.js` (must match Go compiler version exactly)
3. Expose Go functions via `syscall/js` to JavaScript
4. JavaScript calls `parse(script)` and gets back JSON

**API Surface for WASM:**
```go
// Only expose the core parsing functions. Keep the WASM surface minimal.
// File: cmd/hpcparser-wasm/main.go

func main() {
    js.Global().Set("hpcparse", js.FuncOf(parseScript))
    js.Global().Set("hpcdetect", js.FuncOf(detectScheduler))
    js.Global().Set("hpcvalidate", js.FuncOf(validateScript))
    select {} // Block forever
}

func parseScript(this js.Value, args []js.Value) interface{} {
    script := args[0].String()
    // ... parse and return JSON
}
```

**Required build flags:**
```bash
GOOS=js GOARCH=wasm go build \
    -ldflags="-w -s" \
    -o hpcparser.wasm \
    ./cmd/hpcparser-wasm/
```

**Expected binary size:**
- Without optimization: ~5-8 MB (parser + all 6 scheduler plugins + constraint grammars + participle runtime)
- With `-ldflags="-w -s"`: ~4-6 MB
- Gzipped: ~1.5-2 MB (estimated)
- After `wasm-opt -Oz`: ~1-1.5 MB gzipped (estimated)

### Edge/WASI Target (`GOOS=wasip1 GOARCH=wasm`)

**How it works:**
1. Compile to WASI-compatible module
2. Uses WASI Preview 1 syscall API for I/O
3. Runs in Wasmtime, Wazero, Cloudflare Workers (via WASI shim), Deno Deploy
4. No JavaScript interop -- communicates via stdin/stdout or exported functions

**Go 1.24+ enhancement:** `go:wasmexport` directive allows exporting Go functions directly:
```go
//go:wasmexport parse
func parse(scriptPtr, scriptLen uint32) uint64 { ... }
```

This avoids the stdin/stdout overhead and enables direct function calls from the host.

**Build command:**
```bash
GOOS=wasip1 GOARCH=wasm go build \
    -ldflags="-w -s" \
    -o hpcparser.wasm \
    ./cmd/hpcparser-wasi/
```

### Edge Runtime Compatibility

| Runtime | WASM Support | Size Limit | Memory Limit | Recommendation |
|---|---|---|---|---|
| Cloudflare Workers | YES (WASM import) | 10 MB (paid), 3 MB (free) gzipped | 128 MB per isolate | Use `GOOS=js` target; gzipped ~1.5 MB fits paid plan |
| Deno Deploy | YES (WebAssembly.instantiate) | 20 MB per deployment | 512 MB | Either target works |
| Vercel Edge | YES (WASM import) | 4 MB compressed | 128 MB | Tight; may need to strip schedulers |
| Node.js/Bun | YES (WASI or JS target) | No practical limit | System memory | Either target works |

**Key risk: Cloudflare free plan (3 MB).** The full parser with all 6 schedulers + constraint grammars may exceed 3 MB gzipped. Mitigations:
1. Build scheduler-specific WASM modules (parse only Slurm = smaller binary)
2. Use paid plan (10 MB limit)
3. Lazy-load scheduler plugins

### WASM Binary Size Optimization

**Build-time tool: `wasm-opt` from Binaryen**

```bash
# Install (macOS)
brew install binaryen

# Optimize for size
wasm-opt hpcparser.wasm --enable-bulk-memory -Oz -o hpcparser.opt.wasm
```

`wasm-opt` is a build tool, not a Go dependency. Add it to the Makefile and CI pipeline.

**Makefile targets:**
```makefile
.PHONY: wasm wasm-browser wasm-wasi

wasm: wasm-browser wasm-wasi

wasm-browser:
	GOOS=js GOARCH=wasm go build -ldflags="-w -s" -o dist/hpcparser.wasm ./cmd/hpcparser-wasm/
	cp "$(shell go env GOROOT)/lib/wasm/wasm_exec.js" dist/
	wasm-opt dist/hpcparser.wasm --enable-bulk-memory -Oz -o dist/hpcparser.opt.wasm
	gzip -9 -k dist/hpcparser.opt.wasm

wasm-wasi:
	GOOS=wasip1 GOARCH=wasm go build -ldflags="-w -s" -o dist/hpcparser-wasi.wasm ./cmd/hpcparser-wasi/
	wasm-opt dist/hpcparser-wasi.wasm --enable-bulk-memory -Oz -o dist/hpcparser-wasi.opt.wasm
```

### What About go:wasmexport (Go 1.24+)?

Go 1.24 introduced `//go:wasmexport` for the `wasip1` target. This allows exporting Go functions as WASM exports without the stdin/stdout overhead. Since the project already requires Go 1.25+, this is available.

However, `go:wasmexport` currently only works with `GOOS=wasip1`, NOT `GOOS=js`. For browser targets, you still need `syscall/js` for JS interop.

**Recommendation:** Use `go:wasmexport` for the WASI target, `syscall/js` for the browser target.

---

## Alternatives Considered and Rejected

### TinyGo for Smaller WASM Binaries

| Criterion | Standard Go | TinyGo |
|---|---|---|
| Binary size | ~5-8 MB (1.5-2 MB gzipped) | ~200-500 KB |
| Reflection support | Full | Incomplete -- breaks participle |
| `encoding/json` | Full | Partial (reflection issues) |
| Goroutine support | Full | Limited scheduler |
| Maintenance risk | None (official toolchain) | Separate project, different release cycle |

**Rejected because:** participle uses reflection extensively and will not compile under TinyGo. Rewriting the constraint parsers without reflection (e.g., hand-written recursive descent) to support TinyGo would eliminate the main benefit of participle and add hundreds of lines of code just to save ~3 MB of WASM binary size. Not worth the tradeoff.

### dominikbraun/graph for DAG Operations

**Rejected because:** v0 API instability, last release July 2023, 95% of the library is unused surface area, and our graphs are tiny (2-20 nodes). A hand-rolled 100-line DAG with JSON-friendly serialization is superior for this use case.

### Third-party array range parser

No established Go library exists for HPC array job range parsing. The syntax is too domain-specific and too simple to warrant a dependency.

---

## Complete Dependency Table (v3.0 Additions)

| Dependency | Version | Type | Purpose |
|---|---|---|---|
| (none) | -- | -- | No new Go module dependencies |

**Build tools only:**

| Tool | Purpose | Installation |
|---|---|---|
| `binaryen` (wasm-opt) | WASM binary size optimization | `brew install binaryen` / apt / GitHub releases |

---

## Integration with Existing Stack

### No Changes Required

| Existing Component | Status |
|---|---|
| Go 1.25+ | Compatible; `GOOS=js/wasip1` fully supported |
| participle/v2 v2.1.4 | Compatible; works with standard Go WASM compiler |
| testify v1.11 | Compatible; WASM tests run via `GOOS=js go test` with Node.js |
| cobra v1.10 | NOT included in WASM build (CLI is separate from library) |
| goreleaser | Extend to produce WASM artifacts alongside native binaries |
| Python SDK | Unaffected; WASM is a parallel distribution channel |

### New Packages

| Package | Purpose |
|---|---|
| `pkg/hpcparser/ir` (extend) | Add `ArraySpec`, `DependencySpec`, `DependencyRule` types |
| `pkg/hpcparser/dag` | Simple DAG implementation (~100 lines) |
| `pkg/hpcparser/array` | Array range parser (~50 lines) |
| `cmd/hpcparser-wasm` | Browser WASM entry point (`GOOS=js`) |
| `cmd/hpcparser-wasi` | Edge/WASI entry point (`GOOS=wasip1`) |

### Changes to Existing Packages

| Package | Change |
|---|---|
| `pkg/hpcparser/ir/types.go` | Add `ArraySpec`, `DependencySpec` fields to `JobSpec` |
| `pkg/hpcparser/schedulers/*/parser.go` | Parse array and dependency directives into structured types |
| `Makefile` | Add `wasm`, `wasm-browser`, `wasm-wasi` targets |
| `.goreleaser.yml` | Add WASM build targets |

### WASM Build Isolation

The WASM entry points (`cmd/hpcparser-wasm/`, `cmd/hpcparser-wasi/`) import ONLY the parser library packages. They do NOT import:
- `cobra` (CLI framework)
- `cloud.google.com/*` (cloud SDKs)
- `k8s.io/*` (Kubernetes)
- Any network/database packages

This is critical for binary size. The WASM build should pull in only `pkg/hpcparser/` and its sub-packages.

---

## Performance Considerations

**Array parsing is trivial.** Parsing `1-100:2,200-300` takes microseconds. No optimization needed.

**DAG operations on tiny graphs are instant.** Topological sort of 20 nodes is <1 microsecond. Even 1000 nodes (unrealistic for HPC dependencies) would take <1ms.

**WASM startup is the real concern.** A 5 MB WASM binary takes 200-500ms to compile on first load in browsers. Mitigations:
1. Use `WebAssembly.compileStreaming()` for parallel download+compile
2. Cache compiled modules in IndexedDB
3. Consider lazy initialization (compile on first parse call, not page load)

**WASM runtime performance.** Go WASM runs at roughly 40-60% of native speed. For parsing HPC scripts (typically <100 lines), this is not a bottleneck. A parse that takes 1ms natively takes ~2ms in WASM -- imperceptible to users.

---

## goreleaser Integration

Add WASM targets to `.goreleaser.yml`:

```yaml
builds:
  - id: hpcparser-wasm-browser
    main: ./cmd/hpcparser-wasm
    binary: hpcparser
    env:
      - CGO_ENABLED=0
    goos: [js]
    goarch: [wasm]
    ldflags: -w -s
    hooks:
      post:
        - cmd: wasm-opt {{ .Path }} --enable-bulk-memory -Oz -o {{ .Path }}.opt

  - id: hpcparser-wasm-wasi
    main: ./cmd/hpcparser-wasi
    binary: hpcparser
    env:
      - CGO_ENABLED=0
    goos: [wasip1]
    goarch: [wasm]
    ldflags: -w -s
```

---

## Sources

- [Go Wiki: WebAssembly](https://go.dev/wiki/WebAssembly) - Official Go WASM documentation (HIGH confidence)
- [WASI support in Go](https://go.dev/blog/wasi) - Official Go blog on wasip1 port (HIGH confidence)
- [Extensible Wasm Applications with Go](https://go.dev/blog/wasmexport) - Official Go blog on go:wasmexport (HIGH confidence)
- [Cloudflare Workers Limits](https://developers.cloudflare.com/workers/platform/limits/) - Official Cloudflare docs, 10 MB/3 MB limits (HIGH confidence)
- [Cloudflare Workers WASM](https://developers.cloudflare.com/workers/runtime-apis/webassembly/) - Official WASM integration docs (HIGH confidence)
- [dominikbraun/graph](https://github.com/dominikbraun/graph) - v0.23.0, July 2023, zero deps (HIGH confidence)
- [TinyGo reflect limitations](https://tinygo.org/docs/reference/lang-support/) - Official TinyGo docs on reflect gaps (HIGH confidence)
- [TinyGo reflect issue #2660](https://github.com/tinygo-org/tinygo/issues/2660) - Ongoing reflect support tracking (HIGH confidence)
- [Go WASM binary size analysis](https://dev.bitolog.com/minimizing-go-webassembly-binary-size/) - Community analysis with measurements (MEDIUM confidence)
- [proposal: wasip3/wasm port](https://github.com/golang/go/issues/77141) - Future WASI P3 with goroutine support (MEDIUM confidence)
- Existing codebase analysis: `pkg/hpcparser/constraint/slurm_grammar.go` uses participle reflection (HIGH confidence)

---

*Stack research for: v3.0 Array Jobs, Dependency Graphs, and WASM Compilation*
*Researched: 2026-03-15*
