package htcondor

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestHTCondorGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "htcondor" {
		t.Errorf("Name() = %q, want %q", g.Name(), "htcondor")
	}
}

func TestHTCondorGenerator_Interface(t *testing.T) {
	var _ generator.Generator = (*HTCondorGenerator)(nil)
}

func TestHTCondorGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestHTCondorGenerator_ClassAdFormat(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test-job",
		Resources: ir.Resources{
			CpuCount: 4,
			Memory:   "8G",
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// No shebang in HTCondor submit files
	if strings.HasPrefix(out, "#!") {
		t.Errorf("HTCondor submit files should not have shebang, got:\n%s", out)
	}

	// ClassAd key = value format
	expectations := []string{
		"universe = vanilla",
		"executable = job.sh",
		"request_cpus = 4",
		"request_memory = 8192",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestHTCondorGenerator_ResourceRequests(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			CpuCount: 8,
			Memory:   "16G",
			GpuCount: 2,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"request_cpus = 8",
		"request_memory = 16384",
		"request_gpus = 2",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestHTCondorGenerator_QueueTerminator(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// queue must be the last line (trimming trailing newline)
	trimmed := strings.TrimRight(out, "\n")
	lines := strings.Split(trimmed, "\n")
	lastLine := lines[len(lines)-1]
	if lastLine != "queue 1" {
		t.Errorf("last line should be 'queue 1', got %q\nFull output:\n%s", lastLine, out)
	}
}

func TestHTCondorGenerator_Environment(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Environment: map[string]string{
			"DATA_DIR": "/data",
			"MY_VAR":   "hello",
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Environment should be quoted key=value pairs
	if !strings.Contains(out, "environment = ") {
		t.Errorf("expected environment ClassAd, got:\n%s", out)
	}
	if !strings.Contains(out, "DATA_DIR=/data") {
		t.Errorf("expected DATA_DIR in environment, got:\n%s", out)
	}
	if !strings.Contains(out, "MY_VAR=hello") {
		t.Errorf("expected MY_VAR in environment, got:\n%s", out)
	}
}

func TestHTCondorGenerator_Notification(t *testing.T) {
	g := NewGenerator()

	tests := []struct {
		name     string
		mailType string
		expected string
	}{
		{"all", "ALL", "notification = Always"},
		{"end", "END", "notification = Complete"},
		{"fail", "FAIL", "notification = Error"},
		{"none", "NONE", "notification = Never"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &ir.JobSpec{
				MailUser: "user@example.com",
				MailType: tt.mailType,
			}
			out, err := g.Generate(spec, generator.WithoutProvenance())
			if err != nil {
				t.Fatalf("Generate error: %v", err)
			}
			if !strings.Contains(out, tt.expected) {
				t.Errorf("expected %q, got:\n%s", tt.expected, out)
			}
			if !strings.Contains(out, "notify_user = user@example.com") {
				t.Errorf("expected notify_user, got:\n%s", out)
			}
		})
	}
}

func TestHTCondorGenerator_OutputFiles(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		OutputFile: "out.$(Cluster).log",
		ErrorFile:  "err.$(Cluster).log",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"output = out.$(Cluster).log",
		"error = err.$(Cluster).log",
		"log = condor.log",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestHTCondorGenerator_Walltime(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			Walltime: 2 * time.Hour,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "+MaxWallTimeMins = 120") {
		t.Errorf("expected MaxWallTimeMins = 120, got:\n%s", out)
	}
}

func TestHTCondorGenerator_WorkingDirectory(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		WorkingDirectory: "/scratch/user",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "initialdir = /scratch/user") {
		t.Errorf("expected initialdir, got:\n%s", out)
	}
}

func TestHTCondorGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "test",
	}

	out, err := g.Generate(spec, generator.WithSourceFile("job.slurm"))
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "slurm -> htcondor") {
		t.Errorf("expected provenance header, got:\n%s", out)
	}
}

func TestHTCondorGenerator_ScriptBodyAsComment(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ScriptBody: "echo hello\necho world\n",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "# echo hello") {
		t.Errorf("expected commented script body, got:\n%s", out)
	}
	if !strings.Contains(out, "# echo world") {
		t.Errorf("expected commented script body, got:\n%s", out)
	}
}

func TestHTCondorGenerator_ArraySpec_QueueN(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "array-job",
		ArraySpec: &ir.ArraySpec{
			Ranges: []ir.ArrayRange{{Start: 0, End: 9}},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Should produce "queue 10"
	trimmed := strings.TrimRight(out, "\n")
	lines := strings.Split(trimmed, "\n")
	lastLine := lines[len(lines)-1]
	if lastLine != "queue 10" {
		t.Errorf("last line should be 'queue 10', got %q\nFull output:\n%s", lastLine, out)
	}

	// 0-based contiguous range should NOT have a warning
	if strings.Contains(out, "WARNING") {
		t.Errorf("0-based contiguous range should not produce warning, got:\n%s", out)
	}
}

func TestHTCondorGenerator_ArraySpec_NonZeroStart(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "array-job-offset",
		ArraySpec: &ir.ArraySpec{
			Ranges: []ir.ArrayRange{{Start: 5, End: 14}},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Should produce "queue 10" (count of indices)
	if !strings.Contains(out, "queue 10") {
		t.Errorf("expected 'queue 10', got:\n%s", out)
	}

	// Non-zero start should produce warning
	if !strings.Contains(out, "WARNING") {
		t.Errorf("non-zero start range should produce warning, got:\n%s", out)
	}
	if !strings.Contains(out, "5-14") {
		t.Errorf("warning should contain original spec '5-14', got:\n%s", out)
	}
}

func TestHTCondorGenerator_ArraySpec_MultiRange(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "array-multi",
		ArraySpec: &ir.ArraySpec{
			Ranges: []ir.ArrayRange{
				{Start: 0, End: 4},
				{Start: 10, End: 14},
			},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Multi-range: total count = 5 + 5 = 10
	if !strings.Contains(out, "queue 10") {
		t.Errorf("expected 'queue 10', got:\n%s", out)
	}

	// Multi-range should produce warning
	if !strings.Contains(out, "WARNING") {
		t.Errorf("multi-range should produce warning, got:\n%s", out)
	}
}

func TestHTCondorGenerator_ArraySpec_NoArray(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "single-job",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	trimmed := strings.TrimRight(out, "\n")
	lines := strings.Split(trimmed, "\n")
	lastLine := lines[len(lines)-1]
	if lastLine != "queue 1" {
		t.Errorf("last line should be 'queue 1', got %q\nFull output:\n%s", lastLine, out)
	}
}

func TestHTCondorGenerator_ArraySpec_StepProducesWarning(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "array-step",
		ArraySpec: &ir.ArraySpec{
			Ranges: []ir.ArrayRange{{Start: 0, End: 20, Step: 2}},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Count = (20-0)/2 + 1 = 11
	if !strings.Contains(out, "queue 11") {
		t.Errorf("expected 'queue 11', got:\n%s", out)
	}

	// Step > 1 should produce warning
	if !strings.Contains(out, "WARNING") {
		t.Errorf("step > 1 should produce warning, got:\n%s", out)
	}
}
