# QuantumHPC API Stability Policy

> **Version:** 1.0.0
> **Status:** Enforced
> **Effective:** 2025-02-07

---

## Table of Contents

- [Overview](#overview)
- [API Versioning](#api-versioning)
- [Stability Levels](#stability-levels)
- [Deprecation Policy](#deprecation-policy)
- [Migration Guide](#migration-guide)

---

## Overview

QuantumHPC follows semantic versioning and provides clear stability guarantees for all APIs.

### Versioning Format

```
MAJOR.MINOR.PATCH
```

- **MAJOR**: Incompatible API changes
- **MINOR**: New features in a backwards-compatible manner
- **PATCH**: Backwards-compatible bug fixes

### Current Version

**v1.0.0** - Stable production release

---

## API Versioning

### CRD Versioning

All Custom Resource Definitions (CRDs) use the `quantumhpc.io/v1alpha1` API group:

```yaml
apiVersion: quantumhpc.io/v1alpha1
kind: SlurmJob
metadata:
  name: my-job
spec:
  cluster: "slurm-prod"
  partition: "gpu"
```

### API Stability Guarantees

| API Group | Stability | Guarantees |
|-----------|----------|------------|
| `quantumhpc.io/v1alpha1` | **Alpha** | May change, but will be documented |
| `quantumhpc.io/v1` | **Stable** | Production-ready, backwards compatible |
| Internal packages | **Internal** | No stability guarantees |

---

## Stability Levels

### Stable

**Definition:** APIs marked as Stable are production-ready and backwards compatible within a major version.

**Guarantees:**
- Backwards compatible for all minor versions
- Deprecation requires at least 2 minor versions notice
- Breaking changes require major version bump
- 12-month support window after deprecation

### Alpha

**Definition:** APIs marked as Alpha are under active development.

**Guarantees:**
- May change in backwards-incompatible ways
- No deprecation notice required
- Not recommended for production use

### Internal

**Definition:** Internal packages are not part of the public API.

**Guarantees:**
- No stability guarantees
- May change at any time

### Internal Packages (Non-Exhaustive)

```
pkg/scheduler/internal/
pkg/quantumlink/internal/
pkg/orchestration/internal/
```

---

## Deprecation Policy

### Deprecation Process

1. **Announcement** - Feature marked as deprecated in documentation
2. **Grace Period** - 2 minor versions minimum
3. **Removal** - Feature removed in major version bump

### Example Timeline

```
v1.0.0: Feature introduced
v1.1.0: Feature stable
v1.2.0: Feature deprecated (documented)
v1.3.0: Feature still available (grace period)
v1.4.0: Feature still available (grace period)
v2.0.0: Feature removed (major version bump)
```

---

## Supported APIs

### Core Resources

| Resource | API Group | Stability |
|----------|-----------|----------|
| `SlurmJob` | `quantumhpc.io/v1alpha1` | Alpha |
| `SchedulerRegistry` | `quantumhpc.io/v1alpha1` | Alpha |
| `CloudProvider` | `quantumhpc.io/v1alpha1` | Alpha |
| `SLADefinition` | `quantumhpc.io/v1alpha1` | Alpha |

### CLI Commands

| Command | Stability | Guarantees |
|---------|----------|------------|
| `quantum submit` | Stable | v1.x backwards compatible |
| `quantum queue` | Stable | v1.x backwards compatible |
| `quantum logs` | Stable | v1.x backwards compatible |
| `quantum cancel` | Stable | v1.x backwards compatible |

---

## API Changes

### Allowed Changes (Minor Version)

- Adding new optional fields
- Adding new resources
- Adding new CLI commands
- Bug fixes that don't change behavior

### Breaking Changes (Major Version)

- Removing or renaming fields
- Changing field types
- Removing or renaming resources
- Changing CLI command syntax

---

## Migration Guide

### Example: v1alpha1 to v1

When APIs graduate from alpha to stable:

**Before (v1alpha1):**
```yaml
apiVersion: quantumhpc.io/v1alpha1
kind: SlurmJob
metadata:
  name: my-job
spec:
  cluster: "slurm-prod"
```

**After (v1):**
```yaml
apiVersion: quantumhpc.io/v1
kind: SlurmJob
metadata:
  name: my-job
spec:
  cluster: "slurm-prod"
```

### Automated Migration

QuantumHPC provides migration tools:

```bash
# Migrate v1alpha1 resources to v1
quantum migrate --from=v1alpha1 --to=v1 --dry-run
quantum migrate --from=v1alpha1 --to=v1 --apply
```

---

## Feedback Channels

- **GitHub Issues**: https://github.com/quantum/quantumhpc/issues
- **Discord**: https://discord.gg/quantumhpc
- **Email**: api-feedback@quantumhpc.io

---

*For more information, see [CONTRIBUTING.md](../../CONTRIBUTING.md)*
