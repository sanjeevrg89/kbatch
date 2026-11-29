package envvar

import (
	"regexp"
	"sort"
	"strings"

	"github.com/sanjeevrg89/kbatch/pkg/hpcparser/ir"
)

// Scheduler-specific regex patterns, compiled once at package init.
// Each pattern captures the variable name (without the $ or ${} wrapper).
var (
	reSlurm       = regexp.MustCompile(`\$\{?(SLURM_\w+)\}?`)
	rePBS         = regexp.MustCompile(`\$\{?(PBS_\w+)\}?`)
	reLSF         = regexp.MustCompile(`\$\{?(LSB_\w+|LS_SUBCWD)\}?`)
	reGridEngine  = regexp.MustCompile(`\$\{?(SGE_\w+|JOB_ID|JOB_NAME|NSLOTS|NHOSTS|NQUEUES|PE_HOSTFILE|PE|QUEUE|REQUEST)\}?`)
	reHTCondor    = regexp.MustCompile(`\$\{?(_CONDOR_\w+)\}?`)
	reLoadLeveler = regexp.MustCompile(`\$\{?(LOADL_\w+)\}?`)
	reSymphony    = regexp.MustCompile(`\$\{?(SYM_\w+|SOAM_\w+)\}?`)
	reFlux        = regexp.MustCompile(`\$\{?(FLUX_\w+)\}?`)

	// schedulerRegex maps each scheduler to its detection regex.
	schedulerRegex = map[SchedulerID]*regexp.Regexp{
		Slurm:       reSlurm,
		PBS:         rePBS,
		LSF:         reLSF,
		GridEngine:  reGridEngine,
		HTCondor:    reHTCondor,
		LoadLeveler: reLoadLeveler,
		Symphony:    reSymphony,
		Flux:        reFlux,
	}

	// directivePrefixes are comment patterns that should NOT be skipped
	// because they are scheduler directive lines.
	directivePrefixes = []string{
		"#SBATCH",
		"#PBS",
		"#BSUB",
		"#$",     // Grid Engine
		"#@",     // LoadLeveler
		"#SYM",   // Symphony
		"#flux:", // Flux Framework
	}
)

// Detect scans the entire script content for scheduler-specific environment
// variables belonging to sourceScheduler. It returns a slice of DetectedVar
// sorted by line then column.
//
// Comment lines (starting with #) are skipped, except for scheduler directive
// lines (e.g., #SBATCH, #PBS). Content inside single quotes is ignored to
// avoid false positives from literal strings.
func Detect(content string, sourceScheduler SchedulerID) []ir.DetectedVar {
	re, ok := schedulerRegex[sourceScheduler]
	if !ok {
		return nil
	}

	lines := strings.Split(content, "\n")
	var results []ir.DetectedVar

	for lineIdx, line := range lines {
		// Skip pure comment lines that are NOT scheduler directives.
		if isSkippableComment(line) {
			continue
		}

		// Remove single-quoted content before scanning.
		scanLine := removeSingleQuoted(line)

		matches := re.FindAllStringSubmatchIndex(scanLine, -1)
		for _, match := range matches {
			// match[0], match[1] = full match start/end
			// match[2], match[3] = capture group 1 (variable name) start/end
			varName := scanLine[match[2]:match[3]]

			canonical, class, found := Classify(sourceScheduler, varName)
			classStr := ""
			if found {
				classStr = class.String()
			} else {
				classStr = "unknown"
			}

			results = append(results, ir.DetectedVar{
				Name:      varName,
				Scheduler: string(sourceScheduler),
				Canonical: canonical,
				Class:     classStr,
				Line:      lineIdx + 1,  // 1-based
				Column:    match[0] + 1, // 1-based
			})
		}
	}

	// Sort by line, then column.
	sort.Slice(results, func(i, j int) bool {
		if results[i].Line != results[j].Line {
			return results[i].Line < results[j].Line
		}
		return results[i].Column < results[j].Column
	})

	return results
}

// DetectInString scans a single string for scheduler-specific environment
// variables. All results get Line=0 and Column set to the byte offset
// within the string.
func DetectInString(s string, sourceScheduler SchedulerID) []ir.DetectedVar {
	re, ok := schedulerRegex[sourceScheduler]
	if !ok {
		return nil
	}

	matches := re.FindAllStringSubmatchIndex(s, -1)
	var results []ir.DetectedVar

	for _, match := range matches {
		varName := s[match[2]:match[3]]

		canonical, class, found := Classify(sourceScheduler, varName)
		classStr := ""
		if found {
			classStr = class.String()
		} else {
			classStr = "unknown"
		}

		results = append(results, ir.DetectedVar{
			Name:      varName,
			Scheduler: string(sourceScheduler),
			Canonical: canonical,
			Class:     classStr,
			Line:      0,
			Column:    match[0],
		})
	}

	return results
}

// isSkippableComment returns true if the line is a comment that should be
// skipped (i.e., NOT a scheduler directive line).
func isSkippableComment(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if len(trimmed) == 0 || trimmed[0] != '#' {
		return false
	}
	// It starts with #. Check if it's a scheduler directive.
	for _, prefix := range directivePrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return false
		}
	}
	return true
}

// removeSingleQuoted replaces content within single quotes with spaces
// of the same length, preserving byte offsets for column calculation.
func removeSingleQuoted(s string) string {
	var buf []byte
	inSingle := false
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			inSingle = !inSingle
			buf = append(buf, '\'')
		} else if inSingle {
			buf = append(buf, ' ')
		} else {
			buf = append(buf, s[i])
		}
	}
	return string(buf)
}
