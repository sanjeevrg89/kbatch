package envvar

import "sort"

// Classify looks up a scheduler-specific variable name in the GlobalTable
// and returns its canonical name, classification, and whether it was found.
func Classify(sid SchedulerID, varName string) (canonical string, class VarClass, found bool) {
	entry, ok := GlobalTable.Lookup(sid, varName)
	if !ok {
		return "", 0, false
	}
	return entry.Canonical, entry.Class, true
}

// LookupBySchedulerVar returns the full cross-reference entry for a
// scheduler-specific variable name.
func LookupBySchedulerVar(sid SchedulerID, varName string) (*EnvVarEntry, bool) {
	return GlobalTable.Lookup(sid, varName)
}

// LookupByCanonical returns the full cross-reference entry for a
// canonical variable name.
func LookupByCanonical(canonical string) (*EnvVarEntry, bool) {
	return GlobalTable.LookupCanonical(canonical)
}

// Translate converts a variable name from one scheduler to another.
// Returns the equivalent variable name in the target scheduler, or
// ("", false) if no mapping exists.
func Translate(varName string, fromScheduler, toScheduler SchedulerID) (string, bool) {
	entry, ok := GlobalTable.Lookup(fromScheduler, varName)
	if !ok {
		return "", false
	}
	target, ok := entry.Names[toScheduler]
	if !ok || target == "" {
		return "", false
	}
	return target, true
}

// AllCanonicals returns a sorted list of all canonical variable names
// in the GlobalTable.
func AllCanonicals() []string {
	entries := GlobalTable.Entries()
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Canonical
	}
	sort.Strings(names)
	return names
}
