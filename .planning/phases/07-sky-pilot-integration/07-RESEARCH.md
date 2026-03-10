# Phase 7: Sky Pilot Integration - Research

**Researched:** 2026-03-05
**Domain:** SkyPilot CLI integration, YAML generation, HPC-to-cloud resource mapping
**Confidence:** MEDIUM-HIGH

## Summary

This phase integrates SkyPilot into the hpcparser CLI so users can convert parsed HPC JobSpec into Sky Pilot task YAML and launch/manage cloud jobs. The core challenge is threefold: (1) mapping HPC resource semantics to Sky Pilot YAML fields, (2) generating YAML with provenance comments using Go's yaml.v3 Node API, and (3) shelling out to the `sky` CLI with real-time output streaming via Go's os/exec.

The user has locked several key decisions: shell out to `sky` CLI (no Python SDK embedding), Sky Pilot is optional (commands fail gracefully if not installed), output YAML to stdout, embed script body inline in the `run` section, and include provenance comments. The approach is straightforward subprocess wrapping with a YAML generation layer that maps JobSpec fields to Sky Pilot resource fields.

SkyPilot v0.11.2 (released March 2025) is the current stable version. The YAML spec is well-documented and stable. The CLI commands needed (`sky launch`, `sky status`, `sky cancel`, `sky logs`, `sky down`) all support the flags required for our use cases (--yes, --dryrun, --down, --no-follow, --tail).

**Primary recommendation:** Build a `pkg/hpcparser/skypilot` package that handles JobSpec-to-YAML conversion using yaml.v3 Node API for comments, and a `pkg/hpcparser/skypilot/runner` package that wraps `sky` CLI subprocess execution with streaming output.

## Standard Stack

The established libraries/tools for this domain:

### Core
| Library | Version | Purpose | Why Standard |
|---------|---------|---------|--------------|
| `gopkg.in/yaml.v3` | v3 (already in project) | YAML generation with comments | Only Go YAML lib supporting Node-level comments (HeadComment, LineComment, FootComment) |
| `os/exec` | stdlib | Subprocess execution for `sky` CLI | Standard Go approach, no external deps needed |
| `bufio` | stdlib | Real-time line-by-line output streaming | Used with cmd.StdoutPipe() for streaming sky output |
| `github.com/spf13/cobra` | (already in project) | CLI subcommand registration | Already used for parse/validate/detect commands |

### Supporting
| Library | Version | Purpose | When to Use |
|---------|---------|---------|-------------|
| `os` | stdlib | File operations, temp file for YAML | Writing generated YAML to temp file for `sky launch` |
| `io` | stdlib | Stream piping | Connecting subprocess stdout/stderr to terminal |
| `fmt` | stdlib | User-facing output formatting | Resource summary display, confirmation prompts |
| `strings` | stdlib | Memory string parsing | Converting "4G" to "4GB" for Sky Pilot format |

### Alternatives Considered
| Instead of | Could Use | Tradeoff |
|------------|-----------|----------|
| Shell out to `sky` CLI | SkyPilot Python SDK via cgo/subprocess | Much more complex, user decision locks CLI approach |
| `gopkg.in/yaml.v3` Node API | `text/template` for YAML generation | Templates are simpler but can't guarantee valid YAML; Node API ensures correctness |
| `gopkg.in/yaml.v3` Node API | `goccy/go-yaml` | goccy has comment support too, but yaml.v3 is already a dependency |

**Installation:**
```bash
# No new dependencies needed - yaml.v3 and cobra already in go.mod
# SkyPilot is a runtime dependency installed by the user:
pip install "skypilot[aws,gcp,azure]"  # or any cloud extras
```

## Architecture Patterns

### Recommended Project Structure
```
pkg/hpcparser/
├── skypilot/
│   ├── convert.go        # JobSpec -> SkyPilot YAML conversion
│   ├── convert_test.go   # Conversion tests
│   ├── yamlgen.go        # yaml.v3 Node builder with comments
│   ├── yamlgen_test.go   # YAML generation tests
│   ├── resources.go      # HPC resource mapping logic
│   ├── resources_test.go # Resource mapping tests
│   ├── runner.go         # sky CLI subprocess wrapper
│   ├── runner_test.go    # Runner tests (with mock)
│   └── errors.go         # Sky Pilot specific errors
cmd/hpcparser/
├── skyconfig.go          # sky-config subcommand
├── deploy.go             # deploy subcommand
├── status.go             # status subcommand (wraps sky status)
├── cancel.go             # cancel subcommand (wraps sky cancel)
├── logs.go               # logs subcommand (wraps sky logs)
└── main.go               # Updated to register new subcommands
```

### Pattern 1: JobSpec to SkyPilot YAML Conversion
**What:** A pure function that takes a JobSpec and returns a yaml.v3 Node tree with provenance comments
**When to use:** Both `sky-config` (output only) and `deploy` (generate then launch) use this
**Example:**
```go
// Source: Sky Pilot YAML spec https://docs.skypilot.co/en/stable/reference/yaml-spec.html
package skypilot

import "gopkg.in/yaml.v3"

// SkyTask represents a Sky Pilot task YAML structure
type SkyTask struct {
    Name      string            `yaml:"name,omitempty"`
    NumNodes  int               `yaml:"num_nodes,omitempty"`
    Resources SkyResources      `yaml:"resources"`
    Envs      map[string]string `yaml:"envs,omitempty"`
    Run       string            `yaml:"run"`
}

type SkyResources struct {
    Accelerators string `yaml:"accelerators,omitempty"` // e.g., "V100:2"
    Cpus         string `yaml:"cpus,omitempty"`         // e.g., "4+"
    Memory       string `yaml:"memory,omitempty"`       // e.g., "32GB"
    DiskSize     int    `yaml:"disk_size,omitempty"`    // in GB
    Autostop     *SkyAutostop `yaml:"autostop,omitempty"`
}

type SkyAutostop struct {
    IdleMinutes int  `yaml:"idle_minutes"`
    Down        bool `yaml:"down"`
}

// Convert transforms a JobSpec into a SkyTask
func Convert(spec *ir.JobSpec) (*SkyTask, []Warning) {
    task := &SkyTask{}
    var warnings []Warning

    // Map job name
    if spec.JobName != "" {
        task.Name = spec.JobName
    }

    // Map resources
    task.Resources = mapResources(spec, &warnings)

    // Embed script body inline
    task.Run = spec.ScriptBody

    // Map environment variables
    if len(spec.Environment) > 0 {
        task.Envs = spec.Environment
    }

    // Map node count (only if > 1, since 1 is default)
    if spec.NodeCount > 1 {
        task.NumNodes = spec.NodeCount
    }

    return task, warnings
}
```

### Pattern 2: YAML Node Builder with Provenance Comments
**What:** Use yaml.v3 Node API to build YAML with inline comments showing source HPC directives
**When to use:** When generating the final YAML output
**Example:**
```go
// Source: gopkg.in/yaml.v3 Node API
// yaml.v3 supports HeadComment, LineComment, FootComment on Node

func BuildYAMLWithComments(task *SkyTask, directives []ir.Directive) (*yaml.Node, error) {
    doc := &yaml.Node{Kind: yaml.DocumentNode}
    root := &yaml.Node{Kind: yaml.MappingNode}
    doc.Content = append(doc.Content, root)

    // Add "resources" mapping with comments
    resourcesKey := &yaml.Node{Kind: yaml.ScalarNode, Value: "resources"}
    resourcesVal := &yaml.Node{Kind: yaml.MappingNode}

    if task.Resources.Cpus != "" {
        cpuKey := &yaml.Node{Kind: yaml.ScalarNode, Value: "cpus"}
        cpuVal := &yaml.Node{
            Kind:        yaml.ScalarNode,
            Value:       task.Resources.Cpus,
            LineComment: "# from --cpus-per-task=4",  // provenance
        }
        resourcesVal.Content = append(resourcesVal.Content, cpuKey, cpuVal)
    }

    root.Content = append(root.Content, resourcesKey, resourcesVal)
    return doc, nil
}
```

### Pattern 3: Sky CLI Subprocess Runner with Streaming
**What:** Execute `sky` commands as subprocesses with real-time output
**When to use:** `deploy`, `status`, `cancel`, `logs` commands
**Example:**
```go
// Source: Go stdlib os/exec, bufio
package skypilot

import (
    "bufio"
    "fmt"
    "os"
    "os/exec"
)

type Runner struct {
    SkyBinary string // path to sky binary, found via exec.LookPath
}

func NewRunner() (*Runner, error) {
    path, err := exec.LookPath("sky")
    if err != nil {
        return nil, fmt.Errorf("sky CLI not found: install SkyPilot with 'pip install skypilot': %w", err)
    }
    return &Runner{SkyBinary: path}, nil
}

// Launch runs sky launch with real-time output streaming
func (r *Runner) Launch(yamlPath string, clusterName string, dryRun bool) error {
    args := []string{"launch", yamlPath, "-c", clusterName}
    if dryRun {
        args = append(args, "--dryrun")
    } else {
        args = append(args, "--yes")  // after user confirms in our CLI
    }

    cmd := exec.Command(r.SkyBinary, args...)

    // Stream stdout in real-time
    stdout, err := cmd.StdoutPipe()
    if err != nil {
        return err
    }
    cmd.Stderr = os.Stderr  // pass through stderr

    if err := cmd.Start(); err != nil {
        return err
    }

    scanner := bufio.NewScanner(stdout)
    for scanner.Scan() {
        fmt.Println(scanner.Text())
    }

    return cmd.Wait()
}
```

### Pattern 4: Optional Dependency Check
**What:** Graceful handling when Sky Pilot is not installed
**When to use:** All sky-dependent commands
**Example:**
```go
func requireSky(cmd *cobra.Command, args []string) error {
    _, err := exec.LookPath("sky")
    if err != nil {
        fmt.Fprintf(os.Stderr, "Error: SkyPilot is not installed.\n")
        fmt.Fprintf(os.Stderr, "Install it with: pip install 'skypilot[aws,gcp,azure]'\n")
        fmt.Fprintf(os.Stderr, "See: https://docs.skypilot.co/en/stable/getting-started/installation.html\n")
        os.Exit(1)
    }
    return nil
}

// Use as PersistentPreRunE on sky-related commands
deployCmd.PersistentPreRunE = requireSky
```

### Anti-Patterns to Avoid
- **Embedding Python/SkyPilot SDK:** Do not try to call SkyPilot's Python API from Go. The user decided to shell out to the CLI.
- **Custom YAML string concatenation:** Never build YAML by concatenating strings. Use yaml.v3 Node API or struct marshaling to guarantee valid YAML.
- **Hardcoding cloud providers:** YAML must be cloud-agnostic. Never include `cloud:`, `region:`, or `zone:` fields in generated YAML.
- **Blocking on subprocess without streaming:** Always use StdoutPipe + scanner for `sky launch` output, not CombinedOutput() which buffers everything.
- **GPU type mapping:** Do not try to map HPC GPU types (e.g., "v100") to Sky Pilot accelerator names. Map count only, let Sky Pilot pick the cheapest.

## Don't Hand-Roll

Problems that look simple but have existing solutions:

| Problem | Don't Build | Use Instead | Why |
|---------|-------------|-------------|-----|
| YAML generation with comments | String templates, fmt.Sprintf | yaml.v3 Node API | Escaping, indentation, multi-line strings are all handled correctly |
| Memory format conversion | Custom regex parser | Simple string normalization function | Memory is already a string like "4G", just normalize to Sky Pilot format "4GB" |
| Finding sky binary | Hardcoded /usr/bin/sky | exec.LookPath("sky") | Handles PATH, virtualenvs, conda envs correctly |
| Confirmation prompts | Custom stdin reader | bufio.NewReader + ReadString | Edge cases with terminal modes, EOF |
| Temp file cleanup | Manual defer os.Remove | os.CreateTemp + defer cleanup | Handles crashes, signals properly |
| Cluster name generation | UUID-based names | Job name sanitization (lowercase, alphanumeric, hyphens) | Sky Pilot has naming constraints |

**Key insight:** The heavy lifting (cloud provisioning, instance selection, failover) is all done by Sky Pilot. Our code is a thin translation layer and subprocess wrapper. Keep it thin.

## Common Pitfalls

### Pitfall 1: Memory Format Mismatch
**What goes wrong:** HPC scripts use varied memory formats ("4G", "4096M", "4096", "4gb", "4096mb") but Sky Pilot expects specific formats ("4GB", "4096MB", or just a number in GB).
**Why it happens:** Different schedulers store memory differently. Slurm uses "4G" or "4096M". PBS uses "4gb". Grid Engine uses "8G".
**How to avoid:** Build a normalizeMemory() function that parses the raw string and converts to Sky Pilot's format: `<number><unit>` where unit is KB/MB/GB/TB/PB. Sky Pilot is flexible and accepts formats like "32", "32+", "64GB".
**Warning signs:** Tests with different scheduler inputs producing invalid Sky Pilot memory values.

### Pitfall 2: Walltime to Autostop Mapping
**What goes wrong:** HPC walltime is a hard limit (job killed at expiry). Sky Pilot autostop is an idle timer (cluster stops after N minutes of idleness). These are fundamentally different concepts.
**Why it happens:** Users expect walltime = total job duration, but autostop only triggers when the cluster is idle (no running jobs).
**How to avoid:** Map walltime to autostop with `down: true` as the user decided, but add a provenance comment explaining the semantic difference. Use `idle_minutes` set to the walltime duration. Document clearly that this is "auto-terminate after walltime expires AND job is idle" not "kill job after walltime."
**Warning signs:** Jobs running longer than walltime because autostop only checks idleness.

### Pitfall 3: Node Count vs num_nodes Semantics
**What goes wrong:** HPC `--nodes=4` means 4 separate nodes. Sky Pilot `num_nodes: 4` also means multi-node, BUT requires distributed setup in the run script.
**Why it happens:** In HPC, the scheduler handles inter-node communication (MPI, etc.). In Sky Pilot, multi-node requires explicit IP coordination.
**How to avoid:** Map NodeCount > 1 to `num_nodes` but add a warning that multi-node jobs may need additional setup for inter-node communication. For Phase 7, warn and proceed.
**Warning signs:** Multi-node jobs failing silently because run script assumes MPI/NCCL is configured.

### Pitfall 4: ScriptBody with HPC-Specific Commands
**What goes wrong:** HPC scripts contain scheduler-specific commands like `srun`, `mpirun`, `module load` that don't exist on cloud VMs.
**Why it happens:** Script body is embedded verbatim in Sky Pilot's `run` section.
**How to avoid:** This is a known limitation for Phase 7. Do NOT try to rewrite script commands. Pass through verbatim and let the user modify. Optionally add a warning if known HPC-only commands are detected (srun, mpirun, ibrun, module load).
**Warning signs:** Deployed jobs failing immediately because of missing commands.

### Pitfall 5: yaml.v3 Node Comment Placement
**What goes wrong:** Comments on map key nodes produce malformed YAML. LineComment must go on the value node, not the key node.
**Why it happens:** yaml.v3 has a specific rule: for MappingNode, LineComment on key nodes can produce incorrect output.
**How to avoid:** Always place LineComment on the value Node, HeadComment on the key Node.
**Warning signs:** Generated YAML has comments in wrong places or is unparseable.

### Pitfall 6: Subprocess Error Handling
**What goes wrong:** `sky launch` failures are not properly propagated. Exit codes are lost. Partial output is swallowed.
**Why it happens:** Using CombinedOutput or not checking cmd.Wait() error properly.
**How to avoid:** Always stream output in real-time. Check cmd.Wait() for the exit code. Map sky CLI exit codes to hpcparser exit codes.
**Warning signs:** Deploy command exits 0 even when sky launch fails.

## Code Examples

### Sky Pilot Task YAML Format (Target Output)
```yaml
# Generated by hpcparser from Slurm script
# Source: job.sh

name: my-training-job  # from --job-name=my-training-job

num_nodes: 4  # from --nodes=4

resources:
  cpus: 8  # from --cpus-per-task=8
  memory: 32GB  # from --mem=32G
  accelerators: "GPU:2"  # from --gres=gpu:2
  autostop:
    idle_minutes: 120  # from --time=02:00:00
    down: true

envs:
  LEARNING_RATE: "0.001"  # from export LEARNING_RATE=0.001

run: |
  echo "Starting training..."
  python train.py --epochs 100
```
Source: https://docs.skypilot.co/en/stable/reference/yaml-spec.html

### Memory Normalization
```go
// normalizeMemory converts HPC memory strings to Sky Pilot format
// Input examples: "4G", "4096M", "4gb", "4096mb", "4096"
// Output: Sky Pilot format like "4GB", "4096MB"
func normalizeMemory(raw string) (string, error) {
    raw = strings.TrimSpace(raw)
    if raw == "" {
        return "", nil
    }

    // Extract numeric part and unit
    var numStr, unit string
    for i, c := range raw {
        if c < '0' || c > '9' {
            numStr = raw[:i]
            unit = strings.ToUpper(raw[i:])
            break
        }
    }
    if numStr == "" {
        numStr = raw // all numeric, assume MB
        unit = "MB"
    }

    // Normalize unit
    switch unit {
    case "K", "KB":
        unit = "KB"
    case "M", "MB":
        unit = "MB"
    case "G", "GB":
        unit = "GB"
    case "T", "TB":
        unit = "TB"
    default:
        return "", fmt.Errorf("unknown memory unit: %s", unit)
    }

    return numStr + unit, nil
}
```

### Walltime to Autostop Minutes
```go
// walltimeToIdleMinutes converts a time.Duration walltime to autostop idle minutes
func walltimeToIdleMinutes(walltime time.Duration) int {
    minutes := int(walltime.Minutes())
    if minutes < 1 {
        minutes = 1  // minimum 1 minute
    }
    return minutes
}
```

### GPU Count Mapping (Count Only, No Type)
```go
// mapGPU maps HPC GPU count to Sky Pilot accelerators string
// Per user decision: count only, let Sky Pilot pick cheapest type
func mapGPU(gpuCount int) string {
    if gpuCount <= 0 {
        return ""
    }
    return fmt.Sprintf("GPU:%d", gpuCount)
}
```

### Confirmation Prompt
```go
// confirmDeploy shows resource summary and asks for y/n confirmation
func confirmDeploy(task *SkyTask, warnings []Warning) (bool, error) {
    fmt.Fprintf(os.Stderr, "\n=== Deploy Summary ===\n")
    fmt.Fprintf(os.Stderr, "Name:     %s\n", task.Name)
    if task.NumNodes > 1 {
        fmt.Fprintf(os.Stderr, "Nodes:    %d\n", task.NumNodes)
    }
    if task.Resources.Cpus != "" {
        fmt.Fprintf(os.Stderr, "CPUs:     %s\n", task.Resources.Cpus)
    }
    if task.Resources.Memory != "" {
        fmt.Fprintf(os.Stderr, "Memory:   %s\n", task.Resources.Memory)
    }
    if task.Resources.Accelerators != "" {
        fmt.Fprintf(os.Stderr, "GPUs:     %s\n", task.Resources.Accelerators)
    }
    if task.Resources.Autostop != nil {
        fmt.Fprintf(os.Stderr, "Autodown: %d min\n", task.Resources.Autostop.IdleMinutes)
    }

    if len(warnings) > 0 {
        fmt.Fprintf(os.Stderr, "\nWarnings:\n")
        for _, w := range warnings {
            fmt.Fprintf(os.Stderr, "  - %s\n", w.Message)
        }
    }

    fmt.Fprintf(os.Stderr, "\nProceed? [y/N] ")
    reader := bufio.NewReader(os.Stdin)
    answer, err := reader.ReadString('\n')
    if err != nil {
        return false, err
    }
    answer = strings.TrimSpace(strings.ToLower(answer))
    return answer == "y" || answer == "yes", nil
}
```

## State of the Art

| Old Approach | Current Approach | When Changed | Impact |
|--------------|------------------|--------------|--------|
| SkyPilot v0.5 YAML ("Task YAML") | SkyPilot v0.11 YAML ("SkyPilot YAML") | v0.9+ | Field names stable, autostop moved into resources section |
| `resources.cloud` required | Cloud-agnostic default | v0.6+ | YAML works without specifying cloud |
| `autostop` as CLI flag only | `resources.autostop` in YAML | v0.11 | Can now set autostop in YAML directly |
| Separate `idle_minutes_to_autostop` | `resources.autostop.idle_minutes` | v0.11 | Cleaner nested config |

**Deprecated/outdated:**
- `resources.cloud` / `resources.region`: Still supported but we intentionally omit per user decision (cloud-agnostic YAML)
- Older `autostop` top-level field: Replaced by `resources.autostop` nested object in v0.11

## Discretionary Decisions (Claude's Recommendations)

The CONTEXT.md grants discretion on several items:

### 1. Lifecycle commands scope: Wrap ANY Sky Pilot job
**Recommendation:** Wrap any Sky Pilot job/cluster, not just hpcparser-launched ones. This makes `hpcparser status`, `hpcparser cancel`, `hpcparser logs` genuinely useful as thin wrappers around `sky status`, `sky cancel`, `sky logs`. Users don't need to remember which tool launched the job. These commands simply pass through to sky CLI with the same arguments.

### 2. State management: Remain stateless
**Recommendation:** Stay stateless. Do not store job history or local state. Reasons: (a) Sky Pilot already tracks cluster/job state, (b) adding state introduces complexity (where to store, cleanup, corruption), (c) stateless tools compose better in Unix pipelines. The `sky status` command already provides comprehensive state.

### 3. Jobs list command: Direct users to `sky status`
**Recommendation:** Do NOT add a `hpcparser jobs` command. Instead, when users run `hpcparser status` without arguments, show `sky status` output. This avoids feature duplication and keeps hpcparser focused on its core value (parsing + translation).

### 4. Python SDK scope: Parsing-only
**Recommendation:** Keep the Python SDK parsing-only for Phase 7. Sky Pilot already has a Python SDK. Adding deploy/sky-config to our Python SDK would duplicate SkyPilot's native API. Users who want programmatic cloud deployment from Python should use SkyPilot directly.

## Open Questions

Things that couldn't be fully resolved:

1. **GPU accelerator format**
   - What we know: Sky Pilot accepts formats like "V100:4", "A100:8", "GPU:2". Using "GPU:2" is generic.
   - What's unclear: Whether "GPU:2" (without specific type) is officially supported or if Sky Pilot requires a specific accelerator name. The docs show named accelerators.
   - Recommendation: Test with `sky launch --gpus GPU:2` during implementation. If it doesn't work, use `--gpus V100:2` as a fallback default or omit the type entirely and use `accelerators: "2"` (count only). Validate during implementation.

2. **Cluster naming from JobSpec**
   - What we know: Sky Pilot cluster names must be alphanumeric + hyphens, max length unknown
   - What's unclear: Exact naming constraints (max length, allowed characters)
   - Recommendation: Sanitize JobName to lowercase alphanumeric + hyphens, truncate to 40 chars, test during implementation

3. **Multi-node job semantics**
   - What we know: Sky Pilot supports `num_nodes` but multi-node requires the run script to handle distribution
   - What's unclear: Whether warning about this is sufficient or if we should refuse multi-node by default
   - Recommendation: Warn but proceed. Add a clear warning message like "Multi-node job: ensure your run script handles distributed coordination (MPI/NCCL). Sky Pilot provides SKYPILOT_NODE_RANK and SKYPILOT_NUM_NODES environment variables."

4. **Temp file location for deploy**
   - What we know: `deploy` needs to write YAML to a temp file, then pass to `sky launch <file>`
   - What's unclear: Whether to use os.TempDir() or write next to the source script
   - Recommendation: Use os.CreateTemp("", "hpcparser-*.yaml") for isolation and automatic cleanup

## Sources

### Primary (HIGH confidence)
- SkyPilot YAML Spec: https://docs.skypilot.co/en/stable/reference/yaml-spec.html - Full field reference verified
- SkyPilot CLI Reference: https://docs.skypilot.co/en/latest/reference/cli.html - All command flags verified
- SkyPilot Autostop Docs: https://docs.skypilot.co/en/latest/reference/auto-stop.html - autostop/autodown semantics verified
- Go yaml.v3 package: https://pkg.go.dev/gopkg.in/yaml.v3 - Node API comment support verified
- Go os/exec package: https://pkg.go.dev/os/exec - Subprocess streaming patterns verified
- Existing codebase: `pkg/hpcparser/ir/types.go` - JobSpec struct fields verified
- Existing codebase: `cmd/hpcparser/*.go` - CLI command patterns verified

### Secondary (MEDIUM confidence)
- SkyPilot GitHub releases: https://github.com/skypilot-org/skypilot/releases - v0.11.2 confirmed as latest (March 2025)
- yaml.v3 comment placement rules: Multiple Go community sources agree on value-node LineComment pattern

### Tertiary (LOW confidence)
- GPU "GPU:N" generic accelerator format: Not explicitly confirmed in official docs, needs validation during implementation
- Sky Pilot cluster name constraints: Inferred from examples, not formally documented

## Metadata

**Confidence breakdown:**
- Standard stack: HIGH - All libraries already in project or stdlib, well-documented
- Architecture: HIGH - Follows existing CLI patterns, Sky Pilot YAML spec is stable and well-documented
- Resource mapping: MEDIUM - Memory normalization and GPU mapping need validation with actual Sky Pilot runs
- Pitfalls: HIGH - Semantic differences (walltime vs autostop) well-understood from official docs

**Research date:** 2026-03-05
**Valid until:** 2026-04-05 (30 days - Sky Pilot YAML spec is stable; minor releases may add fields but won't break existing ones)
