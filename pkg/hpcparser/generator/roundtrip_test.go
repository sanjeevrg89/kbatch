package generator_test

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/schedulers"
)

// assertJobSpecEquivalent compares the critical fields of two JobSpecs for
// semantic equivalence. Fields that are scheduler-specific metadata
// (SourceScheduler, Directives, Extensions) are intentionally excluded.
func assertJobSpecEquivalent(t *testing.T, label string, want, got *ir.JobSpec) {
	t.Helper()

	if want.JobName != got.JobName {
		t.Errorf("%s: JobName mismatch: want %q, got %q", label, want.JobName, got.JobName)
	}
	if want.Queue != got.Queue {
		t.Errorf("%s: Queue mismatch: want %q, got %q", label, want.Queue, got.Queue)
	}
	if want.Account != got.Account {
		t.Errorf("%s: Account mismatch: want %q, got %q", label, want.Account, got.Account)
	}
	if want.OutputFile != got.OutputFile {
		t.Errorf("%s: OutputFile mismatch: want %q, got %q", label, want.OutputFile, got.OutputFile)
	}
	if want.ErrorFile != got.ErrorFile {
		t.Errorf("%s: ErrorFile mismatch: want %q, got %q", label, want.ErrorFile, got.ErrorFile)
	}
	if want.MailUser != got.MailUser {
		t.Errorf("%s: MailUser mismatch: want %q, got %q", label, want.MailUser, got.MailUser)
	}

	// Resources
	if want.Resources.NodeCount != got.Resources.NodeCount {
		t.Errorf("%s: Resources.NodeCount mismatch: want %d, got %d",
			label, want.Resources.NodeCount, got.Resources.NodeCount)
	}
	if want.Resources.CpuCount != got.Resources.CpuCount {
		t.Errorf("%s: Resources.CpuCount mismatch: want %d, got %d",
			label, want.Resources.CpuCount, got.Resources.CpuCount)
	}
	if want.Resources.GpuCount != got.Resources.GpuCount {
		t.Errorf("%s: Resources.GpuCount mismatch: want %d, got %d",
			label, want.Resources.GpuCount, got.Resources.GpuCount)
	}
	if want.Resources.Walltime != got.Resources.Walltime {
		t.Errorf("%s: Resources.Walltime mismatch: want %v, got %v",
			label, want.Resources.Walltime, got.Resources.Walltime)
	}

	// Memory comparison: normalize both to check equivalence
	if normalizeMemory(want.Resources.Memory) != normalizeMemory(got.Resources.Memory) {
		t.Errorf("%s: Resources.Memory mismatch: want %q, got %q",
			label, want.Resources.Memory, got.Resources.Memory)
	}

	// ScriptBody: compare trimmed content (whitespace may differ)
	wantBody := strings.TrimSpace(want.ScriptBody)
	gotBody := strings.TrimSpace(got.ScriptBody)
	if wantBody != gotBody {
		t.Errorf("%s: ScriptBody mismatch:\n  want: %q\n  got:  %q", label, wantBody, gotBody)
	}

	// Environment
	if len(want.Environment) != len(got.Environment) {
		t.Errorf("%s: Environment length mismatch: want %d, got %d",
			label, len(want.Environment), len(got.Environment))
	} else {
		for k, wv := range want.Environment {
			if gv, ok := got.Environment[k]; !ok {
				t.Errorf("%s: Environment missing key %q", label, k)
			} else if wv != gv {
				t.Errorf("%s: Environment[%q] mismatch: want %q, got %q", label, k, wv, gv)
			}
		}
	}

	// ArraySpec comparison (excludes Name and Raw — scheduler-specific metadata)
	assertArraySpecEquivalent(t, label, want.ArraySpec, got.ArraySpec)

	// DependencyExpr comparison (excludes Raw — only for round-trip preservation)
	assertDepExprEquivalent(t, label+".DependencyExpr", want.DependencyExpr, got.DependencyExpr)
}

// assertArraySpecEquivalent compares two ArraySpec values for semantic equivalence.
// It compares Ranges (sorted by Start) and Throttle. It intentionally excludes
// Name (LSF-specific bracket syntax) and Raw (original string for round-trip).
func assertArraySpecEquivalent(t *testing.T, label string, want, got *ir.ArraySpec) {
	t.Helper()

	if want == nil && got == nil {
		return
	}
	if want == nil && got != nil {
		t.Errorf("%s: ArraySpec: want nil, got non-nil (%s)", label, got.String())
		return
	}
	if want != nil && got == nil {
		t.Errorf("%s: ArraySpec: want non-nil (%s), got nil", label, want.String())
		return
	}

	// Sort ranges by Start for deterministic comparison.
	wantRanges := sortedRanges(want.Ranges)
	gotRanges := sortedRanges(got.Ranges)

	if len(wantRanges) != len(gotRanges) {
		t.Errorf("%s: ArraySpec.Ranges length mismatch: want %d, got %d",
			label, len(wantRanges), len(gotRanges))
	} else {
		for i, wr := range wantRanges {
			gr := gotRanges[i]
			if wr.Start != gr.Start {
				t.Errorf("%s: ArraySpec.Ranges[%d].Start mismatch: want %d, got %d", label, i, wr.Start, gr.Start)
			}
			if wr.End != gr.End {
				t.Errorf("%s: ArraySpec.Ranges[%d].End mismatch: want %d, got %d", label, i, wr.End, gr.End)
			}
			// Normalize Step: 0 and 1 are both "step 1"
			wStep := wr.Step
			if wStep <= 0 {
				wStep = 1
			}
			gStep := gr.Step
			if gStep <= 0 {
				gStep = 1
			}
			if wStep != gStep {
				t.Errorf("%s: ArraySpec.Ranges[%d].Step mismatch: want %d, got %d", label, i, wStep, gStep)
			}
		}
	}

	if want.Throttle != got.Throttle {
		t.Errorf("%s: ArraySpec.Throttle mismatch: want %d, got %d", label, want.Throttle, got.Throttle)
	}
}

// sortedRanges returns a copy of the range slice sorted by Start.
func sortedRanges(ranges []ir.ArrayRange) []ir.ArrayRange {
	if len(ranges) == 0 {
		return ranges
	}
	out := make([]ir.ArrayRange, len(ranges))
	copy(out, ranges)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Start < out[j].Start
	})
	return out
}

// assertDepExprEquivalent recursively compares two DependencyExpr trees for
// semantic equivalence. It compares Op, Type, and Targets (sorted). It
// intentionally excludes Raw (only set on root for round-trip) and ExitCode
// (only compared when both are non-zero).
func assertDepExprEquivalent(t *testing.T, label string, want, got *ir.DependencyExpr) {
	t.Helper()

	if want == nil && got == nil {
		return
	}
	if want == nil && got != nil {
		t.Errorf("%s: want nil, got non-nil (%s)", label, got.String())
		return
	}
	if want != nil && got == nil {
		t.Errorf("%s: want non-nil (%s), got nil", label, want.String())
		return
	}

	// Compare Op
	if want.Op != got.Op {
		t.Errorf("%s: Op mismatch: want %q, got %q", label, want.Op, got.Op)
	}

	// Leaf node comparisons
	if want.Op == "" {
		if want.Type != got.Type {
			t.Errorf("%s: Type mismatch: want %q, got %q", label, want.Type, got.Type)
		}
		wantTargets := sortedStrings(want.Targets)
		gotTargets := sortedStrings(got.Targets)
		if len(wantTargets) != len(gotTargets) {
			t.Errorf("%s: Targets length mismatch: want %d, got %d",
				label, len(wantTargets), len(gotTargets))
		} else {
			for i, wt := range wantTargets {
				if wt != gotTargets[i] {
					t.Errorf("%s: Targets[%d] mismatch: want %q, got %q", label, i, wt, gotTargets[i])
				}
			}
		}
		// ExitCode: only compare when both non-zero
		if want.ExitCode != 0 && got.ExitCode != 0 && want.ExitCode != got.ExitCode {
			t.Errorf("%s: ExitCode mismatch: want %d, got %d", label, want.ExitCode, got.ExitCode)
		}
		return
	}

	// Interior node: compare children recursively
	if len(want.Children) != len(got.Children) {
		t.Errorf("%s: Children length mismatch: want %d, got %d",
			label, len(want.Children), len(got.Children))
		return
	}
	for i := range want.Children {
		assertDepExprEquivalent(t, fmt.Sprintf("%s.Children[%d]", label, i), want.Children[i], got.Children[i])
	}
}

// sortedStrings returns a sorted copy of a string slice.
func sortedStrings(ss []string) []string {
	if len(ss) == 0 {
		return ss
	}
	out := make([]string, len(ss))
	copy(out, ss)
	sort.Strings(out)
	return out
}

// normalizeMemoryMB normalizes memory strings to megabytes for comparison.
// e.g., "8G", "8gb", "8192mb", "8192M" all normalize to 8192.
func normalizeMemory(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "0"
	}

	// Extract numeric part and suffix
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9') {
		i++
	}
	if i == 0 {
		return s // not parseable, return as-is
	}
	num, err := strconv.Atoi(s[:i])
	if err != nil {
		return s
	}
	suffix := strings.TrimSpace(s[i:])

	// Normalize to MB
	switch suffix {
	case "g", "gb":
		num *= 1024
	case "m", "mb", "":
		// already MB
	case "k", "kb":
		num /= 1024
	case "t", "tb":
		num *= 1024 * 1024
	}

	return fmt.Sprintf("%d", num)
}

// roundTrip performs: parse(sourceScript) -> generate(target) -> parse(target output)
// and returns (original spec, round-tripped spec).
func roundTrip(t *testing.T, sourceScript, sourceScheduler, targetScheduler string) (*ir.JobSpec, *ir.JobSpec) {
	t.Helper()

	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	// Step 1: Parse the source script
	origSpec, err := parserReg.Parse(sourceScheduler, strings.NewReader(sourceScript))
	if err != nil {
		t.Fatalf("failed to parse %s source: %v", sourceScheduler, err)
	}
	origSpec.SourceScheduler = sourceScheduler

	// Step 2: Generate target script
	generated, err := genReg.Generate(targetScheduler, origSpec)
	if err != nil {
		t.Fatalf("failed to generate %s script: %v", targetScheduler, err)
	}

	// Step 3: Parse the generated target script back
	rtSpec, err := parserReg.Parse(targetScheduler, strings.NewReader(generated))
	if err != nil {
		t.Fatalf("failed to parse generated %s script: %v\nGenerated:\n%s", targetScheduler, err, generated)
	}

	return origSpec, rtSpec
}

// doubleRoundTrip performs: parse(A) -> generate(B) -> parse(B) -> generate(A) -> parse(A)
// and returns (original spec, double-round-tripped spec).
func doubleRoundTrip(t *testing.T, sourceScript, schedulerA, schedulerB string) (*ir.JobSpec, *ir.JobSpec) {
	t.Helper()

	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	// Step 1: Parse A
	origSpec, err := parserReg.Parse(schedulerA, strings.NewReader(sourceScript))
	if err != nil {
		t.Fatalf("step 1: parse %s failed: %v", schedulerA, err)
	}
	origSpec.SourceScheduler = schedulerA

	// Step 2: Generate B
	genB, err := genReg.Generate(schedulerB, origSpec)
	if err != nil {
		t.Fatalf("step 2: generate %s failed: %v", schedulerB, err)
	}

	// Step 3: Parse B
	specB, err := parserReg.Parse(schedulerB, strings.NewReader(genB))
	if err != nil {
		t.Fatalf("step 3: parse %s failed: %v\nGenerated:\n%s", schedulerB, err, genB)
	}
	specB.SourceScheduler = schedulerB

	// Step 4: Generate A
	genA, err := genReg.Generate(schedulerA, specB)
	if err != nil {
		t.Fatalf("step 4: generate %s failed: %v", schedulerA, err)
	}

	// Step 5: Parse A back
	finalSpec, err := parserReg.Parse(schedulerA, strings.NewReader(genA))
	if err != nil {
		t.Fatalf("step 5: parse %s failed: %v\nGenerated:\n%s", schedulerA, err, genA)
	}

	return origSpec, finalSpec
}

const basicSlurmScript = `#!/bin/bash
#SBATCH --job-name=basic-test
#SBATCH --nodes=1
#SBATCH --cpus-per-task=4
#SBATCH --mem=8G
#SBATCH --time=01:00:00
#SBATCH --partition=standard
#SBATCH --output=basic-test-%j.out
#SBATCH --error=basic-test-%j.err

echo "Starting basic test job"
./my_program --input data.txt --output results.txt
echo "Job completed successfully"
`

func TestRoundTripSlurmToSlurm(t *testing.T) {
	orig, rt := roundTrip(t, basicSlurmScript, "slurm", "slurm")
	assertJobSpecEquivalent(t, "slurm->slurm", orig, rt)
}

func TestRoundTripSlurmToPBSToSlurm(t *testing.T) {
	orig, rt := doubleRoundTrip(t, basicSlurmScript, "slurm", "pbs")
	assertJobSpecEquivalent(t, "slurm->pbs->slurm", orig, rt)
}

func TestRoundTripSlurmToLSFToSlurm(t *testing.T) {
	orig, rt := doubleRoundTrip(t, basicSlurmScript, "slurm", "lsf")
	assertJobSpecEquivalent(t, "slurm->lsf->slurm", orig, rt)
}

func TestRoundTripTimeFormats(t *testing.T) {
	tests := []struct {
		name     string
		walltime time.Duration
	}{
		{"1hour", time.Hour},
		{"30min", 30 * time.Minute},
		{"2h30m", 2*time.Hour + 30*time.Minute},
		{"48h", 48 * time.Hour},
	}

	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &ir.JobSpec{
				JobName:         "time-test",
				SourceScheduler: "slurm",
				Resources: ir.Resources{
					NodeCount: 1,
					CpuCount:  1,
					Walltime:  tt.walltime,
				},
				ScriptBody: "echo hello",
			}

			// Generate Slurm -> Parse Slurm
			genSlurm, err := genReg.Generate("slurm", spec)
			if err != nil {
				t.Fatalf("generate slurm failed: %v", err)
			}
			rtSpec, err := parserReg.Parse("slurm", strings.NewReader(genSlurm))
			if err != nil {
				t.Fatalf("parse slurm failed: %v", err)
			}
			if rtSpec.Resources.Walltime != tt.walltime {
				t.Errorf("slurm walltime mismatch: want %v, got %v", tt.walltime, rtSpec.Resources.Walltime)
			}

			// Generate PBS -> Parse PBS
			genPBS, err := genReg.Generate("pbs", spec)
			if err != nil {
				t.Fatalf("generate pbs failed: %v", err)
			}
			rtPBS, err := parserReg.Parse("pbs", strings.NewReader(genPBS))
			if err != nil {
				t.Fatalf("parse pbs failed: %v", err)
			}
			if rtPBS.Resources.Walltime != tt.walltime {
				t.Errorf("pbs walltime mismatch: want %v, got %v", tt.walltime, rtPBS.Resources.Walltime)
			}
		})
	}
}

func TestRoundTripMemoryFormats(t *testing.T) {
	tests := []struct {
		name   string
		memory string
	}{
		{"8G", "8G"},
		{"16G", "16G"},
		{"4096M", "4096M"},
	}

	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &ir.JobSpec{
				JobName:         "mem-test",
				SourceScheduler: "slurm",
				Resources: ir.Resources{
					NodeCount: 1,
					CpuCount:  1,
					Memory:    tt.memory,
					Walltime:  time.Hour,
				},
				ScriptBody: "echo hello",
			}

			// Slurm round-trip
			genSlurm, err := genReg.Generate("slurm", spec)
			if err != nil {
				t.Fatalf("generate slurm failed: %v", err)
			}
			rtSpec, err := parserReg.Parse("slurm", strings.NewReader(genSlurm))
			if err != nil {
				t.Fatalf("parse slurm failed: %v", err)
			}
			if normalizeMemory(rtSpec.Resources.Memory) != normalizeMemory(tt.memory) {
				t.Errorf("slurm memory mismatch: want %q, got %q", tt.memory, rtSpec.Resources.Memory)
			}

			// PBS round-trip
			genPBS, err := genReg.Generate("pbs", spec)
			if err != nil {
				t.Fatalf("generate pbs failed: %v", err)
			}
			rtPBS, err := parserReg.Parse("pbs", strings.NewReader(genPBS))
			if err != nil {
				t.Fatalf("parse pbs failed: %v", err)
			}
			if normalizeMemory(rtPBS.Resources.Memory) != normalizeMemory(tt.memory) {
				t.Errorf("pbs memory mismatch: want %q, got %q", tt.memory, rtPBS.Resources.Memory)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 30-pair round-trip tests for ArraySpec
// ---------------------------------------------------------------------------

// arrayRoundTripPair describes one source→target pair for array round-trip testing.
type arrayRoundTripPair struct {
	source       string
	target       string
	lossExpected bool
	// lossFields lists the diagnostic Field values expected on a lossy translation.
	lossFields []string
}

// allArrayPairs enumerates all 30 cross-scheduler pairs for array translation.
// LoadLeveler is skip-as-source (no native array support).
// HTCondor-as-source is handled separately (count-only, no range semantics).
var allArrayPairs = func() []arrayRoundTripPair {
	// Sources with full range+step+throttle support: slurm, lsf, gridengine
	// Sources with range+step but no throttle: pbs
	// Sources with count-only: htcondor
	// Sources skipped: loadleveler

	// Lossless targets: schedulers that can represent range+step+throttle
	// Lossy targets: htcondor (count only), loadleveler (no array)

	pairs := []arrayRoundTripPair{
		// Slurm as source (array=1-10:2%4 → range [1-10:2], throttle=4)
		{source: "slurm", target: "slurm", lossExpected: false},
		{source: "slurm", target: "pbs", lossExpected: true, lossFields: []string{"ArraySpec.Throttle"}},
		{source: "slurm", target: "lsf", lossExpected: false},
		{source: "slurm", target: "gridengine", lossExpected: false},
		{source: "slurm", target: "htcondor", lossExpected: true, lossFields: []string{"ArraySpec"}},
		{source: "slurm", target: "loadleveler", lossExpected: true, lossFields: []string{"ArraySpec"}},

		// PBS as source (array=-J 1-10:2 → range [1-10:2], throttle=0)
		{source: "pbs", target: "slurm", lossExpected: false},
		{source: "pbs", target: "pbs", lossExpected: false},
		{source: "pbs", target: "lsf", lossExpected: false},
		{source: "pbs", target: "gridengine", lossExpected: false},
		{source: "pbs", target: "htcondor", lossExpected: true, lossFields: []string{"ArraySpec"}},
		{source: "pbs", target: "loadleveler", lossExpected: true, lossFields: []string{"ArraySpec"}},

		// LSF as source (array=[1-10]%4 → range [1-10], throttle=4)
		{source: "lsf", target: "slurm", lossExpected: false},
		{source: "lsf", target: "pbs", lossExpected: true, lossFields: []string{"ArraySpec.Throttle"}},
		{source: "lsf", target: "lsf", lossExpected: false},
		{source: "lsf", target: "gridengine", lossExpected: false},
		{source: "lsf", target: "htcondor", lossExpected: true, lossFields: []string{"ArraySpec"}},
		{source: "lsf", target: "loadleveler", lossExpected: true, lossFields: []string{"ArraySpec"}},

		// SGE as source (#$ -t 1-10:2 / #$ -tc 4 → range [1-10:2], throttle=4)
		{source: "gridengine", target: "slurm", lossExpected: false},
		{source: "gridengine", target: "pbs", lossExpected: true, lossFields: []string{"ArraySpec.Throttle"}},
		{source: "gridengine", target: "lsf", lossExpected: false},
		{source: "gridengine", target: "gridengine", lossExpected: false},
		{source: "gridengine", target: "htcondor", lossExpected: true, lossFields: []string{"ArraySpec"}},
		{source: "gridengine", target: "loadleveler", lossExpected: true, lossFields: []string{"ArraySpec"}},

		// HTCondor as source (queue 10 → {0-9}, no step, no throttle)
		// All pairs are lossless w.r.t. count (the only dimension HTCondor tracks).
		// Lossy targets still lose the count when re-parsed as count (no range native).
		{source: "htcondor", target: "slurm", lossExpected: false},
		{source: "htcondor", target: "pbs", lossExpected: false},
		{source: "htcondor", target: "lsf", lossExpected: false},
		{source: "htcondor", target: "gridengine", lossExpected: false},
		{source: "htcondor", target: "htcondor", lossExpected: false},
		{source: "htcondor", target: "loadleveler", lossExpected: true, lossFields: []string{"ArraySpec"}},
	}
	return pairs
}()

// sourceArrayScript returns a minimal job script for the given scheduler
// containing an array specification suitable for round-trip testing.
func sourceArrayScript(scheduler string) string {
	switch scheduler {
	case "slurm":
		return "#!/bin/bash\n#SBATCH --job-name=arrtest\n#SBATCH --array=1-10:2%4\necho hello\n"
	case "pbs":
		return "#!/bin/bash\n#PBS -N arrtest\n#PBS -J 1-10:2\necho hello\n"
	case "lsf":
		// LSF bracket syntax: -J name[1-10]%4
		return "#!/bin/bash\n#BSUB -J arrtest[1-10]%4\necho hello\n"
	case "gridengine":
		return "#!/bin/bash\n#$ -N arrtest\n#$ -t 1-10:2\n#$ -tc 4\necho hello\n"
	case "htcondor":
		return "universe = vanilla\nexecutable = job.sh\nqueue 10\n"
	default:
		return ""
	}
}

// TestRoundTripArrayAll30Pairs verifies array spec translation across all
// 30 source→target scheduler pairs (6 sources × 5 targets, LoadLeveler
// skipped as source). Lossy pairs assert diagnostic emission; lossless pairs
// assert full semantic equivalence of ArraySpec fields.
func TestRoundTripArrayAll30Pairs(t *testing.T) {
	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	for _, tc := range allArrayPairs {
		name := tc.source + "_to_" + tc.target
		t.Run(name, func(t *testing.T) {
			src := sourceArrayScript(tc.source)
			if src == "" {
				t.Skipf("no source fixture for scheduler %q", tc.source)
			}

			// Step 1: parse source
			origSpec, err := parserReg.Parse(tc.source, strings.NewReader(src))
			if err != nil {
				t.Fatalf("parse %s failed: %v", tc.source, err)
			}
			origSpec.SourceScheduler = tc.source

			// Step 2: generate target (detailed to capture diagnostics)
			result, err := genReg.GenerateDetailed(tc.target, origSpec)
			if err != nil {
				t.Fatalf("generate %s failed: %v", tc.target, err)
			}

			// Step 3: parse generated script back
			rtSpec, err := parserReg.Parse(tc.target, strings.NewReader(result.Script))
			if err != nil {
				t.Fatalf("parse generated %s failed: %v\nScript:\n%s", tc.target, err, result.Script)
			}

			if tc.lossExpected {
				// Assert expected diagnostic fields are present
				for _, wantField := range tc.lossFields {
					if !hasDiagForField(result.Diagnostics, wantField) {
						t.Errorf("expected diagnostic with Field=%q, got diagnostics: %v",
							wantField, diagFields(result.Diagnostics))
					}
				}
			} else {
				// Lossless: assert semantic equivalence
				if tc.source == "htcondor" {
					// HTCondor tracks count only; compare Count() not range details
					wantCount := origSpec.ArraySpec.Count()
					var gotCount int
					if rtSpec.ArraySpec != nil {
						gotCount = rtSpec.ArraySpec.Count()
					}
					if wantCount != gotCount {
						t.Errorf("htcondor array count mismatch: want %d, got %d", wantCount, gotCount)
					}
				} else {
					assertArraySpecEquivalent(t, name, origSpec.ArraySpec, rtSpec.ArraySpec)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// 30-pair round-trip tests for DependencyExpr
// ---------------------------------------------------------------------------

// depRoundTripPair describes one source→target pair for dependency round-trip testing.
type depRoundTripPair struct {
	source       string
	target       string
	lossExpected bool
	lossFields   []string
}

// allDepPairs enumerates all 30 cross-scheduler pairs for dependency translation.
// HTCondor-as-source is skipped (HTCondor has no native dependency directive to parse).
var allDepPairs = func() []depRoundTripPair {
	pairs := []depRoundTripPair{
		// Slurm as source (--dependency=afterok:12345)
		{source: "slurm", target: "slurm", lossExpected: false},
		{source: "slurm", target: "pbs", lossExpected: false},
		{source: "slurm", target: "lsf", lossExpected: false},
		{source: "slurm", target: "gridengine", lossExpected: false},
		{source: "slurm", target: "htcondor", lossExpected: true, lossFields: []string{"DependencyExpr"}},
		{source: "slurm", target: "loadleveler", lossExpected: false},

		// PBS as source (-W depend=afterok:12345)
		{source: "pbs", target: "slurm", lossExpected: false},
		{source: "pbs", target: "pbs", lossExpected: false},
		{source: "pbs", target: "lsf", lossExpected: false},
		{source: "pbs", target: "gridengine", lossExpected: false},
		{source: "pbs", target: "htcondor", lossExpected: true, lossFields: []string{"DependencyExpr"}},
		{source: "pbs", target: "loadleveler", lossExpected: false},

		// LSF as source (-w "done(job1)") → DepAfterOK leaf
		{source: "lsf", target: "slurm", lossExpected: false},
		{source: "lsf", target: "pbs", lossExpected: false},
		{source: "lsf", target: "lsf", lossExpected: false},
		{source: "lsf", target: "gridengine", lossExpected: false},
		{source: "lsf", target: "htcondor", lossExpected: true, lossFields: []string{"DependencyExpr"}},
		{source: "lsf", target: "loadleveler", lossExpected: false},

		// SGE as source (#$ -hold_jid job1) → DepAfterOK leaf
		{source: "gridengine", target: "slurm", lossExpected: false},
		{source: "gridengine", target: "pbs", lossExpected: false},
		{source: "gridengine", target: "lsf", lossExpected: false},
		{source: "gridengine", target: "gridengine", lossExpected: false},
		{source: "gridengine", target: "htcondor", lossExpected: true, lossFields: []string{"DependencyExpr"}},
		{source: "gridengine", target: "loadleveler", lossExpected: false},

		// LoadLeveler as source (# @ dependency = job1:0) → DepAfterOK leaf
		{source: "loadleveler", target: "slurm", lossExpected: false},
		{source: "loadleveler", target: "pbs", lossExpected: false},
		{source: "loadleveler", target: "lsf", lossExpected: false},
		{source: "loadleveler", target: "gridengine", lossExpected: false},
		{source: "loadleveler", target: "htcondor", lossExpected: true, lossFields: []string{"DependencyExpr"}},
		{source: "loadleveler", target: "loadleveler", lossExpected: false},
	}
	return pairs
}()

// sourceDepScript returns a minimal job script for the given scheduler
// containing a simple afterok dependency on "job1" / "12345".
func sourceDepScript(scheduler string) string {
	switch scheduler {
	case "slurm":
		return "#!/bin/bash\n#SBATCH --job-name=deptest\n#SBATCH --dependency=afterok:12345\necho hello\n"
	case "pbs":
		return "#!/bin/bash\n#PBS -N deptest\n#PBS -W depend=afterok:12345\necho hello\n"
	case "lsf":
		return "#!/bin/bash\n#BSUB -J deptest\n#BSUB -w \"done(job1)\"\necho hello\n"
	case "gridengine":
		return "#!/bin/bash\n#$ -N deptest\n#$ -hold_jid job1\necho hello\n"
	case "loadleveler":
		return "#!/bin/bash\n# @ job_name = deptest\n# @ dependency = job1:0\n# @ queue\necho hello\n"
	default:
		return ""
	}
}

// TestRoundTripDependencyAll30Pairs verifies dependency expression translation
// across all 30 source→target scheduler pairs (6 sources × 5 targets,
// HTCondor skipped as source). Lossy pairs assert diagnostic emission; lossless
// pairs assert semantic equivalence of DependencyExpr fields.
func TestRoundTripDependencyAll30Pairs(t *testing.T) {
	parserReg := schedulers.NewDefaultRegistry()
	genReg := schedulers.NewDefaultGeneratorRegistry()

	for _, tc := range allDepPairs {
		name := tc.source + "_to_" + tc.target
		t.Run(name, func(t *testing.T) {
			src := sourceDepScript(tc.source)
			if src == "" {
				t.Skipf("no source fixture for scheduler %q", tc.source)
			}

			// Step 1: parse source
			origSpec, err := parserReg.Parse(tc.source, strings.NewReader(src))
			if err != nil {
				t.Fatalf("parse %s failed: %v", tc.source, err)
			}
			origSpec.SourceScheduler = tc.source

			// Step 2: generate target (detailed to capture diagnostics)
			result, err := genReg.GenerateDetailed(tc.target, origSpec)
			if err != nil {
				t.Fatalf("generate %s failed: %v", tc.target, err)
			}

			// Step 3: parse generated script back
			rtSpec, err := parserReg.Parse(tc.target, strings.NewReader(result.Script))
			if err != nil {
				t.Fatalf("parse generated %s failed: %v\nScript:\n%s", tc.target, err, result.Script)
			}

			if tc.lossExpected {
				// Assert expected diagnostic fields are present (Severity + Field)
				for _, wantField := range tc.lossFields {
					if !hasDiagForField(result.Diagnostics, wantField) {
						t.Errorf("expected diagnostic with Field=%q, got diagnostics: %v",
							wantField, diagFields(result.Diagnostics))
					}
				}
			} else {
				// Lossless: assert semantic equivalence of DependencyExpr
				assertDepExprEquivalent(t, name+".DependencyExpr", origSpec.DependencyExpr, rtSpec.DependencyExpr)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Diagnostic assertion helpers
// ---------------------------------------------------------------------------

// hasDiagForField reports whether any diagnostic in diags has a Field matching
// wantField and a non-zero Severity (i.e. Warning or Error).
func hasDiagForField(diags []ir.ParseDiagnostic, wantField string) bool {
	for _, d := range diags {
		if d.Field == wantField && d.Severity <= ir.SeverityWarning {
			return true
		}
	}
	return false
}

// diagFields returns the Field strings from all diagnostics for error output.
func diagFields(diags []ir.ParseDiagnostic) []string {
	fields := make([]string, 0, len(diags))
	for _, d := range diags {
		fields = append(fields, fmt.Sprintf("%s(%s)", d.Field, d.Severity))
	}
	return fields
}
