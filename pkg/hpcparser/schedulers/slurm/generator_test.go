package slurm

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestSlurmGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "slurm" {
		t.Errorf("Name() = %q, want %q", g.Name(), "slurm")
	}
}

func TestSlurmGenerator_Interface(t *testing.T) {
	// Compile-time check that SlurmGenerator implements generator.Generator
	var _ generator.Generator = (*SlurmGenerator)(nil)
}

func TestSlurmGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestSlurmGenerator_BasicGeneration(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test-job",
		Queue:   "batch",
		Resources: ir.Resources{
			NodeCount: 2,
			CpuCount:  4,
			Memory:    "8G",
			Walltime:  2 * time.Hour,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#!/bin/bash",
		"#SBATCH --job-name=test-job",
		"#SBATCH --partition=batch",
		"#SBATCH --nodes=2",
		"#SBATCH --cpus-per-task=4",
		"#SBATCH --mem=8G",
		"#SBATCH --time=02:00:00",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestSlurmGenerator_GPU(t *testing.T) {
	g := NewGenerator()

	t.Run("gpu_with_type", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				GpuCount: 4,
				GpuType:  "A100",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#SBATCH --gres=gpu:A100:4") {
			t.Errorf("expected gpu:A100:4, got:\n%s", out)
		}
	})

	t.Run("gpu_without_type", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				GpuCount: 2,
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#SBATCH --gres=gpu:2") {
			t.Errorf("expected gpu:2, got:\n%s", out)
		}
	})
}

func TestSlurmGenerator_AllFields(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler:  "pbs",
		JobName:          "full-job",
		Queue:            "gpu",
		Account:          "proj123",
		QoS:              "high",
		OutputFile:       "out-%j.log",
		ErrorFile:        "err-%j.log",
		WorkingDirectory: "/scratch/user",
		MailUser:         "user@example.com",
		MailType:         "ALL",
		Dependencies:     []string{"afterok:12345", "afterok:67890"},
		ArrayIndex:       "1-100:2",
		Constraints:      "haswell&gpu",
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  8,
			Memory:    "16G",
			GpuCount:  2,
			GpuType:   "V100",
			Walltime:  48 * time.Hour,
		},
		Environment: map[string]string{
			"MY_VAR":   "hello",
			"DATA_DIR": "/data",
		},
		ScriptBody: "echo running\n",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#SBATCH --job-name=full-job",
		"#SBATCH --partition=gpu",
		"#SBATCH --account=proj123",
		"#SBATCH --qos=high",
		"#SBATCH --nodes=4",
		"#SBATCH --cpus-per-task=8",
		"#SBATCH --mem=16G",
		"#SBATCH --gres=gpu:V100:2",
		"#SBATCH --time=2-00:00:00",
		"#SBATCH --output=out-%j.log",
		"#SBATCH --error=err-%j.log",
		"#SBATCH --chdir=/scratch/user",
		"#SBATCH --mail-user=user@example.com",
		"#SBATCH --mail-type=ALL",
		"#SBATCH --dependency=afterok:12345,afterok:67890",
		"#SBATCH --array=1-100:2",
		"#SBATCH --constraint=haswell&gpu",
		`export DATA_DIR="/data"`,
		`export MY_VAR="hello"`,
		"echo running",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestSlurmGenerator_EmptyFieldsOmitted(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "minimal",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// These should NOT appear since their values are zero/empty
	absent := []string{
		"--partition=",
		"--account=",
		"--qos=",
		"--nodes=",
		"--cpus-per-task=",
		"--mem=",
		"--gres=",
		"--time=",
		"--output=",
		"--error=",
		"--chdir=",
		"--mail-user=",
		"--mail-type=",
		"--dependency=",
		"--array=",
		"--constraint=",
	}

	for _, a := range absent {
		if strings.Contains(out, a) {
			t.Errorf("output should not contain %q for empty spec\nGot:\n%s", a, out)
		}
	}
}

func TestSlurmGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		JobName:         "test",
	}

	t.Run("provenance_enabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithSourceFile("job.pbs"))
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "Generated by quantumhpc") {
			t.Errorf("expected provenance header, got:\n%s", out)
		}
		if !strings.Contains(out, "pbs -> slurm") {
			t.Errorf("expected source -> target, got:\n%s", out)
		}
		if !strings.Contains(out, "job.pbs") {
			t.Errorf("expected source file, got:\n%s", out)
		}
	})

	t.Run("provenance_disabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if strings.Contains(out, "Generated by quantumhpc") {
			t.Errorf("expected no provenance header, got:\n%s", out)
		}
	})
}

func TestSlurmGenerator_EnvVarSubstitution(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		JobName:         "test",
		ScriptBody:      "echo $PBS_JOBID $PBS_JOBNAME\n",
	}

	t.Run("translation_enabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "$SLURM_JOB_ID") {
			t.Errorf("expected PBS_JOBID translated to SLURM_JOB_ID, got:\n%s", out)
		}
		if !strings.Contains(out, "$SLURM_JOB_NAME") {
			t.Errorf("expected PBS_JOBNAME translated to SLURM_JOB_NAME, got:\n%s", out)
		}
	})

	t.Run("translation_disabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance(), generator.WithoutEnvVarTranslation())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "$PBS_JOBID") {
			t.Errorf("expected PBS_JOBID unchanged, got:\n%s", out)
		}
	})
}

func TestSlurmGenerator_Shebang(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{}
	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.HasPrefix(out, "#!/bin/bash\n") {
		t.Errorf("expected shebang as first line, got:\n%s", out)
	}
}

func TestSlurmGenerator_Dependencies(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Dependencies: []string{"afterok:100", "afterany:200"},
	}
	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#SBATCH --dependency=afterok:100,afterany:200") {
		t.Errorf("expected dependency directive, got:\n%s", out)
	}
}

func TestSlurmGenerator_SourceSchedulerOption(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName:    "test",
		ScriptBody: "echo $PBS_JOBID\n",
	}

	// Use WithSourceScheduler option instead of spec.SourceScheduler
	out, err := g.Generate(spec,
		generator.WithoutProvenance(),
		generator.WithSourceScheduler("pbs"),
	)
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "$SLURM_JOB_ID") {
		t.Errorf("expected PBS_JOBID translated via option, got:\n%s", out)
	}
}

func TestSlurmGenerator_DirectiveOrder(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "ordered",
		Queue:   "batch",
		Account: "acct",
		Resources: ir.Resources{
			NodeCount: 1,
			CpuCount:  2,
			Memory:    "4G",
			Walltime:  time.Hour,
		},
		OutputFile: "out.log",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	// Verify canonical ordering
	lines := strings.Split(out, "\n")
	directiveOrder := []string{}
	for _, line := range lines {
		if strings.HasPrefix(line, "#SBATCH") {
			directiveOrder = append(directiveOrder, line)
		}
	}

	expected := []string{
		"#SBATCH --job-name=ordered",
		"#SBATCH --partition=batch",
		"#SBATCH --account=acct",
		"#SBATCH --nodes=1",
		"#SBATCH --cpus-per-task=2",
		"#SBATCH --mem=4G",
		"#SBATCH --time=01:00:00",
		"#SBATCH --output=out.log",
	}

	if len(directiveOrder) != len(expected) {
		t.Fatalf("expected %d directives, got %d:\n%v", len(expected), len(directiveOrder), directiveOrder)
	}

	for i, exp := range expected {
		if directiveOrder[i] != exp {
			t.Errorf("directive[%d] = %q, want %q", i, directiveOrder[i], exp)
		}
	}
}

func TestSlurmGenerator_ArraySpec(t *testing.T) {
	g := NewGenerator()

	t.Run("arrayspec_preferred_over_arrayindex", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArrayIndex: "old-value",
			ArraySpec: &ir.ArraySpec{
				Ranges:   []ir.ArrayRange{{Start: 0, End: 15, Step: 2}},
				Throttle: 4,
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#SBATCH --array=0-15:2%4") {
			t.Errorf("expected ArraySpec-based directive, got:\n%s", out)
		}
		if strings.Contains(out, "old-value") {
			t.Error("should not use ArrayIndex when ArraySpec is present")
		}
	})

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
		if !strings.Contains(out, "#SBATCH --array=1-100") {
			t.Errorf("expected --array=1-100, got:\n%s", out)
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
		if !strings.Contains(out, "#SBATCH --array=1-50") {
			t.Errorf("expected fallback to ArrayIndex, got:\n%s", out)
		}
	})
}

func TestSlurmGenerator_Registry(t *testing.T) {
	reg := generator.NewGeneratorRegistry()
	reg.Register("slurm", NewGenerator())

	spec := &ir.JobSpec{
		JobName: "registry-test",
	}

	out, err := reg.Generate("slurm", spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Registry Generate error: %v", err)
	}
	if !strings.Contains(out, "#SBATCH --job-name=registry-test") {
		t.Errorf("expected job-name directive from registry, got:\n%s", out)
	}

	// Test missing generator
	_, err = reg.Generate("pbs", spec)
	if err == nil {
		t.Fatal("expected error for unregistered generator")
	}
}
