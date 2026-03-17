package ir

// SlurmDependencyType converts a DependencyType to its Slurm native string.
// Returns an empty string for unsupported types.
// Note: DepAfterStart maps to Slurm "after" (starts after job begins executing).
func SlurmDependencyType(t DependencyType) string {
	switch t {
	case DepAfterOK:
		return "afterok"
	case DepAfterFail:
		return "afterfail"
	case DepAfterAny:
		return "afterany"
	case DepAfterStart:
		return "after"
	case DepAfterCorr:
		return "aftercorr"
	case DepSingleton:
		return "singleton"
	case DepBefore:
		return "before"
	case DepBeforeOK:
		return "beforeok"
	case DepBeforeFail:
		return "beforefail"
	default:
		return ""
	}
}

// PBSDependencyType converts a DependencyType to its PBS native string.
// Returns an empty string for unsupported types.
// Note: PBS has no "singleton" type. DepBeforeFail maps to "beforenotok" in PBS.
// DepAfterStart maps to "after" (same as Slurm semantics).
func PBSDependencyType(t DependencyType) string {
	switch t {
	case DepAfterOK:
		return "afterok"
	case DepAfterFail:
		return "afterfail"
	case DepAfterAny:
		return "afterany"
	case DepAfterStart:
		return "after"
	case DepAfterCorr:
		return "aftercorr"
	case DepBefore:
		return "before"
	case DepBeforeOK:
		return "beforeok"
	case DepBeforeFail:
		return "beforenotok"
	default:
		// DepSingleton has no PBS equivalent
		return ""
	}
}

// SGESupportsDepType reports whether a DependencyType is supported by SGE.
// SGE only has hold_jid which maps to afterok semantics.
func SGESupportsDepType(t DependencyType) bool {
	return t == DepAfterOK
}

// LSFDependencyCondition converts a DependencyType to its LSF condition name.
// Returns an empty string for types with no LSF equivalent.
// LSF uses condition names in -w "done(job)" style expressions.
func LSFDependencyCondition(t DependencyType) string {
	switch t {
	case DepAfterOK:
		return "done"
	case DepAfterFail:
		return "exit"
	case DepAfterAny:
		return "ended"
	case DepAfterStart:
		return "started"
	default:
		return ""
	}
}

// LoadLevelerDependencyType converts a DependencyType to its LoadLeveler exit-code
// condition string. LoadLeveler uses "jobid:exitcode" format.
// Returns "0" for DepAfterOK (success), empty for DepAfterFail and DepAfterAny
// (no specific exit code means any), and empty for unsupported types.
func LoadLevelerDependencyType(t DependencyType) string {
	switch t {
	case DepAfterOK:
		return "0"
	case DepAfterFail:
		return ""
	case DepAfterAny:
		return ""
	default:
		return ""
	}
}
