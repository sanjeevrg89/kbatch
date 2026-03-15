package coverage

import (
	"sort"
	"strings"
)

// ConceptEntry represents a shared concept across schedulers, derived from the
// MapsTo field path. For example, multiple schedulers may have directives that
// map to "JobSpec.Resources.Memory", producing a "memory" concept.
type ConceptEntry struct {
	// Concept is the human-readable concept name derived from the last
	// segment of the MapsTo path (lowercased).
	Concept string `json:"concept"`

	// MapsTo is the shared JobSpec field path (e.g. "JobSpec.Resources.Memory").
	MapsTo string `json:"maps_to"`

	// Schedulers maps scheduler name to the list of canonical directive
	// strings that map to this concept. Multiple directives per scheduler
	// are allowed (e.g. PBS "-A" and "-P" both mapping to Account).
	Schedulers map[string][]string `json:"schedulers"`
}

// EquivalenceMatrix is a cross-scheduler view of directive coverage, grouping
// directives by the JobSpec field they map to. It is derived automatically from
// registry data -- no manual maintenance required.
type EquivalenceMatrix struct {
	// Concepts is the sorted list of concept entries.
	Concepts []ConceptEntry `json:"concepts"`

	// Schedulers is the sorted list of scheduler names present in the matrix.
	Schedulers []string `json:"schedulers"`
}

// BuildEquivalenceMatrix constructs an EquivalenceMatrix from the output of
// Registry.All(). It groups DirectiveCoverage entries by their MapsTo field
// path, skipping entries with empty MapsTo (unsupported directives).
func BuildEquivalenceMatrix(data map[string][]DirectiveCoverage) *EquivalenceMatrix {
	// Group by MapsTo -> scheduler -> directives
	type cellKey struct {
		mapsTo    string
		scheduler string
	}
	mapsToSchedulers := make(map[string]map[string][]string)

	schedulerSet := make(map[string]struct{})

	for scheduler, directives := range data {
		schedulerSet[scheduler] = struct{}{}
		for _, d := range directives {
			if d.MapsTo == "" {
				continue
			}
			if mapsToSchedulers[d.MapsTo] == nil {
				mapsToSchedulers[d.MapsTo] = make(map[string][]string)
			}
			// Use canonical directive only (not aliases)
			mapsToSchedulers[d.MapsTo][scheduler] = append(
				mapsToSchedulers[d.MapsTo][scheduler], d.Directive,
			)
		}
	}

	// Build sorted scheduler list
	schedulers := make([]string, 0, len(schedulerSet))
	for s := range schedulerSet {
		schedulers = append(schedulers, s)
	}
	sort.Strings(schedulers)

	// Build concept entries
	concepts := make([]ConceptEntry, 0, len(mapsToSchedulers))
	for mapsTo, schMap := range mapsToSchedulers {
		concept := conceptFromMapsTo(mapsTo)
		entry := ConceptEntry{
			Concept:    concept,
			MapsTo:     mapsTo,
			Schedulers: make(map[string][]string, len(schMap)),
		}
		for sch, dirs := range schMap {
			sorted := make([]string, len(dirs))
			copy(sorted, dirs)
			sort.Strings(sorted)
			entry.Schedulers[sch] = sorted
		}
		concepts = append(concepts, entry)
	}

	// Sort concepts alphabetically by concept name, then by MapsTo for stability
	sort.Slice(concepts, func(i, j int) bool {
		if concepts[i].Concept != concepts[j].Concept {
			return concepts[i].Concept < concepts[j].Concept
		}
		return concepts[i].MapsTo < concepts[j].MapsTo
	})

	return &EquivalenceMatrix{
		Concepts:   concepts,
		Schedulers: schedulers,
	}
}

// conceptFromMapsTo derives a concept name from a MapsTo field path by
// extracting the last segment and converting to lowercase.
// For example: "JobSpec.Resources.Memory" -> "memory", "JobSpec.Queue" -> "queue".
func conceptFromMapsTo(mapsTo string) string {
	parts := strings.Split(mapsTo, ".")
	if len(parts) == 0 {
		return ""
	}
	return strings.ToLower(parts[len(parts)-1])
}
