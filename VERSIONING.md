# Versioning Policy

hpcparser follows [Semantic Versioning 2.0](https://semver.org/). Every release
is tagged as **MAJOR.MINOR.PATCH**.

## What Constitutes a Breaking Change

The following changes trigger a **MAJOR** version bump:

- **JobSpec field removal or rename.** For example, renaming `Resources.GPUCount`
  to `Resources.NumGPUs` or removing `Environment.Variables`.
- **CLI flag or subcommand removal or rename.** For example, removing
  `hpcparser parse --format` or renaming the `detect` subcommand.
- **Go API signature changes in `pkg/hpcparser` exports.** Any change to
  exported function signatures, struct fields, or interface methods in the
  public `pkg/hpcparser` package.
- **Python SDK public class or method changes.** Removal, rename, or signature
  change of any public class, method, or function in the `hpcparser` Python
  package.

## Non-Breaking Changes

These changes are **MINOR** (new functionality) or **PATCH** (bug fixes) bumps:

- Adding new fields to JobSpec
- Adding new CLI flags or subcommands
- Adding support for a new scheduler
- Bug fixes to parsing logic
- Performance improvements
- New optional parameters with backward-compatible defaults

## Deprecation Policy

Deprecated features follow this process:

1. The feature is marked as deprecated in CHANGELOG.md and, where applicable,
   emits a runtime warning.
2. The deprecation remains for **at least one minor release** before removal.
3. Removal happens no sooner than the **next major version**.

For example, if a field is deprecated in v1.3.0, it will remain available
through all v1.x releases and can only be removed in v2.0.0.

## Stability Guarantees

| Surface              | Stability | Policy                                          |
|----------------------|-----------|-------------------------------------------------|
| `pkg/hpcparser`      | Stable    | Public API covered by semver                    |
| Internal packages    | Unstable  | `pkg/parser/*` and other internals may change without notice |
| CLI interface        | Stable    | Flags, subcommands, and output format covered by semver |
| Python SDK           | Stable    | Covered by semver; version always matches the Go release |
