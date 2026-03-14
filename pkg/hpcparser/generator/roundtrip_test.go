package generator_test

import (
	"fmt"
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
