package gridengine

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestGridEngineGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "gridengine" {
		t.Errorf("Name() = %q, want %q", g.Name(), "gridengine")
	}
}

func TestGridEngineGenerator_Interface(t *testing.T) {
	var _ generator.Generator = (*GridEngineGenerator)(nil)
}

func TestGridEngineGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestGridEngineGenerator_BasicGeneration(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test-job",
		Queue:   "all.q",
		Resources: ir.Resources{
			CpuCount: 4,
			Walltime: 2 * time.Hour,
			Memory:   "8G",
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#!/bin/bash",
		"#$ -cwd",
		"#$ -N test-job",
		"#$ -q all.q",
		"#$ -pe smp 4",
		"#$ -l h_rt=02:00:00",
		"#$ -l h_vmem=8G",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestGridEngineGenerator_ParallelEnvironment(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			CpuCount: 16,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "#$ -pe smp 16") {
		t.Errorf("expected -pe smp 16, got:\n%s", out)
	}
}

func TestGridEngineGenerator_WalltimeAndMemory(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			Walltime: 30 * time.Minute,
			Memory:   "4096M",
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "#$ -l h_rt=00:30:00") {
		t.Errorf("expected h_rt=00:30:00, got:\n%s", out)
	}
	if !strings.Contains(out, "#$ -l h_vmem=4G") {
		t.Errorf("expected h_vmem=4G, got:\n%s", out)
	}
}

func TestGridEngineGenerator_GPU(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			GpuCount: 2,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "#$ -l gpu=2") {
		t.Errorf("expected -l gpu=2, got:\n%s", out)
	}
}

func TestGridEngineGenerator_CWD(t *testing.T) {
	g := NewGenerator()

	t.Run("default_cwd", func(t *testing.T) {
		spec := &ir.JobSpec{JobName: "test"}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -cwd") {
			t.Errorf("expected -cwd directive, got:\n%s", out)
		}
	})

	t.Run("explicit_workdir", func(t *testing.T) {
		spec := &ir.JobSpec{
			JobName:          "test",
			WorkingDirectory: "/scratch/user",
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -wd /scratch/user") {
			t.Errorf("expected -wd /scratch/user, got:\n%s", out)
		}
	})
}

func TestGridEngineGenerator_Mail(t *testing.T) {
	g := NewGenerator()

	tests := []struct {
		name     string
		mailType string
		expected string
	}{
		{"begin", "BEGIN", "-m b"},
		{"end", "END", "-m e"},
		{"fail", "FAIL", "-m a"},
		{"all", "ALL", "-m bea"},
		{"none", "NONE", "-m n"},
		{"begin_end", "BEGIN,END", "-m be"},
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
			if !strings.Contains(out, "#$ "+tt.expected) {
				t.Errorf("expected %q, got:\n%s", tt.expected, out)
			}
			if !strings.Contains(out, "#$ -M user@example.com") {
				t.Errorf("expected -M directive, got:\n%s", out)
			}
		})
	}
}

func TestGridEngineGenerator_Dependencies(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Dependencies: []string{"job1", "job2"},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "#$ -hold_jid job1,job2") {
		t.Errorf("expected -hold_jid directive, got:\n%s", out)
	}
}

func TestGridEngineGenerator_ArrayIndex(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ArrayIndex: "1-100:2",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "#$ -t 1-100:2") {
		t.Errorf("expected -t 1-100:2, got:\n%s", out)
	}
}

func TestGridEngineGenerator_ArraySpec(t *testing.T) {
	g := NewGenerator()

	t.Run("arrayspec_no_throttle", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArraySpec: &ir.ArraySpec{
				Ranges: []ir.ArrayRange{{Start: 1, End: 100}},
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -t 1-100") {
			t.Errorf("expected -t 1-100, got:\n%s", out)
		}
		if strings.Contains(out, "-tc") {
			t.Error("should not emit -tc when throttle is 0")
		}
	})

	t.Run("arrayspec_with_throttle", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArraySpec: &ir.ArraySpec{
				Ranges:   []ir.ArrayRange{{Start: 1, End: 100}},
				Throttle: 4,
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -t 1-100") {
			t.Errorf("expected -t 1-100, got:\n%s", out)
		}
		if strings.Contains(out, "#$ -t 1-100%4") {
			t.Error("throttle should not be embedded in -t directive for SGE")
		}
		if !strings.Contains(out, "#$ -tc 4") {
			t.Errorf("expected separate -tc 4 directive, got:\n%s", out)
		}
	})

	t.Run("arrayspec_preferred_over_arrayindex", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArrayIndex: "old-value",
			ArraySpec: &ir.ArraySpec{
				Ranges: []ir.ArrayRange{{Start: 0, End: 15, Step: 2}},
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -t 0-15:2") {
			t.Errorf("expected ArraySpec-based directive, got:\n%s", out)
		}
		if strings.Contains(out, "old-value") {
			t.Error("should not use ArrayIndex when ArraySpec is present")
		}
	})

	t.Run("falls_back_to_arrayindex", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArrayIndex: "1-50",
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#$ -t 1-50") {
			t.Errorf("expected fallback to ArrayIndex, got:\n%s", out)
		}
	})
}

func TestGridEngineGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "test",
	}

	out, err := g.Generate(spec, generator.WithSourceFile("job.slurm"))
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	if !strings.Contains(out, "Generated by quantumhpc") {
		t.Errorf("expected provenance header, got:\n%s", out)
	}
	if !strings.Contains(out, "slurm -> gridengine") {
		t.Errorf("expected source -> target, got:\n%s", out)
	}
}

func TestGridEngineGenerator_Environment(t *testing.T) {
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

	if !strings.Contains(out, `export DATA_DIR="/data"`) {
		t.Errorf("expected DATA_DIR export, got:\n%s", out)
	}
	if !strings.Contains(out, `export MY_VAR="hello"`) {
		t.Errorf("expected MY_VAR export, got:\n%s", out)
	}
}

func TestGridEngineGenerator_ScriptBody(t *testing.T) {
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
