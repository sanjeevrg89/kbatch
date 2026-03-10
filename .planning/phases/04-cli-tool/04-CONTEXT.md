# Phase 4: CLI Tool - Context

**Gathered:** 2026-03-02
**Status:** Ready for planning

<domain>
## Phase Boundary

Build `hpcparser` CLI with parse, validate, and detect subcommands. Users can parse HPC scripts to JobSpec, validate syntax, and detect scheduler types from the command line. Output is formatted for both human reading and programmatic use.

Python SDK integration and Sky Pilot deployment are separate phases.

</domain>

<decisions>
## Implementation Decisions

### Output format
- Both JSON and YAML supported via `--format` flag (JSON default)
- Parse output only - just the JobSpec, no metadata headers, clean for piping
- Silent by default - errors go to stderr, output to stdout
- Plain text output - no colors, ASCII tables for wide compatibility

### Flag design
- Both short and long flags available (e.g., `-o`, `--output`; `-f`, `--format`)
- Input file is positional argument - no `--file` flag needed
- Read from stdin if no file argument provided (enables piping)
- Parse command flags:
  - `--strict` / `-s` - fail on missing required fields
  - `--format` / `-f` - output format (json/yaml)
  - `--scheduler` - hint for scheduler type (bypasses detection)

### Error handling
- Standard Unix exit codes: 0=success, 1=error, 2=usage error
- Errors to stderr, output to stdout (standard separation)
- Concise error messages: "parse error: line 5: unknown directive"
- Fail fast on errors - stop at first error, report it, exit

### User experience
- Subcommand structure: `hpcparser parse`, `hpcparser detect`, `hpcparser validate`
- Help output includes examples for each command
- No shell completion in this phase
- Standard `--version` / `-v` flag shows version

### Claude's Discretion
- Exact help text formatting
- Error message phrasing
- Output key ordering in JSON/YAML
- Binary name confirmation (hpcparser vs hpc-parser)

</decisions>

<specifics>
## Specific Ideas

- Commands should feel familiar to anyone who has used `kubectl`, `gh`, or `docker`
- Output should be pipe-friendly for integration with other tools
- No interactive prompts - CLI is for scripts and pipelines

</specifics>

<deferred>
## Deferred Ideas

None — discussion stayed within phase scope.

</deferred>

---

*Phase: 04-cli-tool*
*Context gathered: 2026-03-02*
