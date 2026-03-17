package loadleveler

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestLoadLevelerGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "loadleveler" {
		t.Errorf("Name() = %q, want %q", g.Name(), "loadleveler")
	}
}

func TestLoadLevelerGenerator_Interface(t *testing.T) {
	var _ generator.Generator = (*LoadLevelerGenerator)(nil)
}

func TestLoadLevelerGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestLoadLevelerGenerator_DirectiveFormat(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test-job",
		Queue:   "normal",
		Account: "proj123",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Verify # @ key = value format
	expectations := []string{
		"# @ job_name = test-job",
		"# @ class = normal",
		"# @ account_no = proj123",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestLoadLevelerGenerator_QueueTerminator(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// queue must appear and be the last directive
	if !strings.Contains(out, "# @ queue") {
		t.Errorf("expected '# @ queue' directive, got:\n%s", out)
	}

	// Find # @ queue and verify no other # @ directives follow it
	lines := strings.Split(out, "\n")
	foundQueue := false
	for _, line := range lines {
		if strings.TrimSpace(line) == "# @ queue" {
			foundQueue = true
			continue
		}
		if foundQueue && strings.HasPrefix(line, "# @ ") && strings.Contains(line, "=") {
			t.Errorf("found directive after # @ queue: %q\nFull output:\n%s", line, out)
		}
	}
	if !foundQueue {
		t.Errorf("'# @ queue' not found in output:\n%s", out)
	}
}

func TestLoadLevelerGenerator_WallClockLimit(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			Walltime: 2*time.Hour + 30*time.Minute,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "# @ wall_clock_limit = 02:30:00") {
		t.Errorf("expected wall_clock_limit = 02:30:00, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_NodeAndTasks(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  32,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "# @ node = 4") {
		t.Errorf("expected node = 4, got:\n%s", out)
	}
	if !strings.Contains(out, "# @ total_tasks = 32") {
		t.Errorf("expected total_tasks = 32, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_Memory(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			Memory: "8G",
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "# @ resources = ConsumableMemory(8192)") {
		t.Errorf("expected ConsumableMemory(8192), got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_Notification(t *testing.T) {
	g := NewGenerator()

	tests := []struct {
		name     string
		mailType string
		expected string
	}{
		{"all", "ALL", "notification = always"},
		{"end", "END", "notification = complete"},
		{"fail", "FAIL", "notification = error"},
		{"none", "NONE", "notification = never"},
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
			if !strings.Contains(out, "# @ "+tt.expected) {
				t.Errorf("expected %q, got:\n%s", tt.expected, out)
			}
			if !strings.Contains(out, "# @ notify_user = user@example.com") {
				t.Errorf("expected notify_user directive, got:\n%s", out)
			}
		})
	}
}

func TestLoadLevelerGenerator_OutputFiles(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		OutputFile: "out.$(jobid).log",
		ErrorFile:  "err.$(jobid).log",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "# @ output = out.$(jobid).log") {
		t.Errorf("expected output directive, got:\n%s", out)
	}
	if !strings.Contains(out, "# @ error = err.$(jobid).log") {
		t.Errorf("expected error directive, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "test",
	}

	out, err := g.Generate(spec, generator.WithSourceFile("job.slurm"))
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "slurm -> loadleveler") {
		t.Errorf("expected provenance header, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_Environment(t *testing.T) {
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

	// Environment exports should come after # @ queue
	if !strings.Contains(out, `export DATA_DIR="/data"`) {
		t.Errorf("expected DATA_DIR export, got:\n%s", out)
	}
	if !strings.Contains(out, `export MY_VAR="hello"`) {
		t.Errorf("expected MY_VAR export, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_ScriptBody(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ScriptBody: "echo hello world\n",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "echo hello world") {
		t.Errorf("expected script body, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_ArraySpec_Warning(t *testing.T) {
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

	// Should have warning about no array job support
	if !strings.Contains(out, "WARNING: LoadLeveler does not support array jobs") {
		t.Errorf("expected array job warning, got:\n%s", out)
	}
	if !strings.Contains(out, "0-9") {
		t.Errorf("expected original spec '0-9' in warning, got:\n%s", out)
	}
	if !strings.Contains(out, "10 tasks") {
		t.Errorf("expected task count in warning, got:\n%s", out)
	}

	// Should still have # @ queue
	if !strings.Contains(out, "# @ queue") {
		t.Errorf("expected '# @ queue' directive, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_ArraySpec_NoArray(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "single-job",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// No warning when no ArraySpec
	if strings.Contains(out, "WARNING") {
		t.Errorf("expected no warning without ArraySpec, got:\n%s", out)
	}

	// Should still have # @ queue
	if !strings.Contains(out, "# @ queue") {
		t.Errorf("expected '# @ queue' directive, got:\n%s", out)
	}
}

func TestLoadLevelerGenerator_FullJob(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "full-job",
		Queue:   "large",
		Account: "acct123",
		Resources: ir.Resources{
			NodeCount: 8,
			CpuCount:  64,
			Memory:    "16G",
			Walltime:  24 * time.Hour,
		},
		OutputFile: "out.log",
		ErrorFile:  "err.log",
		MailUser:   "user@example.com",
		MailType:   "ALL",
		ScriptBody: "mpirun ./a.out\n",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#!/bin/bash",
		"# @ job_name = full-job",
		"# @ class = large",
		"# @ account_no = acct123",
		"# @ node = 8",
		"# @ total_tasks = 64",
		"# @ wall_clock_limit = 24:00:00",
		"# @ output = out.log",
		"# @ error = err.log",
		"# @ notify_user = user@example.com",
		"# @ notification = always",
		"# @ queue",
		"mpirun ./a.out",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}
