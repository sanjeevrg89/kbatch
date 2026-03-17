package lsf

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestLSFGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "lsf" {
		t.Errorf("Name() = %q, want %q", g.Name(), "lsf")
	}
}

func TestLSFGenerator_Interface(t *testing.T) {
	var _ generator.Generator = (*LSFGenerator)(nil)
}

func TestLSFGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestLSFGenerator_BasicGeneration(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test-job",
		Queue:   "normal",
		Account: "proj001",
		Resources: ir.Resources{
			CpuCount: 4,
			Memory:   "8G",
			Walltime: 2 * time.Hour,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#!/bin/bash",
		"#BSUB -J test-job",
		"#BSUB -q normal",
		"#BSUB -P proj001",
		"#BSUB -n 4",
		"#BSUB -W 120",
		"#BSUB -M 8192",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestLSFGenerator_WalltimeMinutes(t *testing.T) {
	g := NewGenerator()

	t.Run("exact_hours", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Walltime: 5 * time.Hour},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -W 300") {
			t.Errorf("expected -W 300, got:\n%s", out)
		}
	})

	t.Run("partial_minutes", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Walltime: 90 * time.Minute},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -W 90") {
			t.Errorf("expected -W 90, got:\n%s", out)
		}
	})

	t.Run("round_up", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Walltime: 91 * time.Second},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// 91 seconds = 1.517 minutes, rounds up to 2
		if !strings.Contains(out, "#BSUB -W 2") {
			t.Errorf("expected -W 2, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_MemoryIntMB(t *testing.T) {
	g := NewGenerator()

	t.Run("from_gb", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Memory: "4G"},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// 4G = 4096 MB, LSF uses plain integer
		if !strings.Contains(out, "#BSUB -M 4096") {
			t.Errorf("expected -M 4096, got:\n%s", out)
		}
	})

	t.Run("from_mb", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Memory: "2048M"},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -M 2048") {
			t.Errorf("expected -M 2048, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_GPU(t *testing.T) {
	g := NewGenerator()

	t.Run("gpu_without_type", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{GpuCount: 2},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -gpu \"num=2\"") {
			t.Errorf("expected gpu num=2, got:\n%s", out)
		}
	})

	t.Run("gpu_with_type", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				GpuCount: 4,
				GpuType:  "V100",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -gpu \"num=4:") {
			t.Errorf("expected gpu num=4 with options, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_ResourceReqReconstruction(t *testing.T) {
	g := NewGenerator()

	t.Run("from_raw", func(t *testing.T) {
		spec := &ir.JobSpec{
			ResourceReq: &ir.ResourceRequirement{
				Raw: "select[type==Linux] rusage[mem=4096:duration=60]",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -R \"select[type==Linux] rusage[mem=4096:duration=60]\"") {
			t.Errorf("expected raw -R reconstruction, got:\n%s", out)
		}
	})

	t.Run("from_parsed_sections", func(t *testing.T) {
		spec := &ir.JobSpec{
			ResourceReq: &ir.ResourceRequirement{
				Select: "type==Linux",
				Order:  "r15s:pg",
				Rusage: []ir.RusageEntry{
					{Resource: "mem", Value: "4096", Duration: 60},
				},
				Span: "hosts=1",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "select[type==Linux]") {
			t.Errorf("expected select section, got:\n%s", out)
		}
		if !strings.Contains(out, "order[r15s:pg]") {
			t.Errorf("expected order section, got:\n%s", out)
		}
		if !strings.Contains(out, "rusage[mem=4096:60]") {
			t.Errorf("expected rusage section, got:\n%s", out)
		}
		if !strings.Contains(out, "span[hosts=1]") {
			t.Errorf("expected span section, got:\n%s", out)
		}
	})

	t.Run("with_same", func(t *testing.T) {
		spec := &ir.JobSpec{
			ResourceReq: &ir.ResourceRequirement{
				Same: "model",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "same[model]") {
			t.Errorf("expected same section, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_NodeCountSpan(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  8,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -R \"span[hosts=4]\"") {
		t.Errorf("expected span[hosts=4], got:\n%s", out)
	}
}

func TestLSFGenerator_Mail(t *testing.T) {
	g := NewGenerator()

	t.Run("all", func(t *testing.T) {
		spec := &ir.JobSpec{
			MailUser: "user@example.com",
			MailType: "ALL",
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -u user@example.com") {
			t.Errorf("expected -u, got:\n%s", out)
		}
		if !strings.Contains(out, "#BSUB -B") {
			t.Errorf("expected -B for begin, got:\n%s", out)
		}
		if !strings.Contains(out, "#BSUB -N") {
			t.Errorf("expected -N for end, got:\n%s", out)
		}
	})

	t.Run("begin_only", func(t *testing.T) {
		spec := &ir.JobSpec{
			MailType: "BEGIN",
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -B") {
			t.Errorf("expected -B, got:\n%s", out)
		}
		if strings.Contains(out, "#BSUB -N") {
			t.Errorf("expected no -N, got:\n%s", out)
		}
	})

	t.Run("end_only", func(t *testing.T) {
		spec := &ir.JobSpec{
			MailType: "END",
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#BSUB -N") {
			t.Errorf("expected -N, got:\n%s", out)
		}
		if strings.Contains(out, "#BSUB -B") {
			t.Errorf("expected no -B, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_EnvVarSubstitution(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "test",
		ScriptBody:      "echo $SLURM_JOB_ID $SLURM_JOB_NAME\n",
	}

	t.Run("translation_enabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "$LSB_JOBID") {
			t.Errorf("expected SLURM_JOB_ID translated to LSB_JOBID, got:\n%s", out)
		}
		if !strings.Contains(out, "$LSB_JOBNAME") {
			t.Errorf("expected SLURM_JOB_NAME translated to LSB_JOBNAME, got:\n%s", out)
		}
	})

	t.Run("translation_disabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance(), generator.WithoutEnvVarTranslation())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "$SLURM_JOB_ID") {
			t.Errorf("expected SLURM_JOB_ID unchanged, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_Exclusive(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Extensions: map[string]interface{}{
			"exclusive": true,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -x") {
		t.Errorf("expected -x for exclusive, got:\n%s", out)
	}
}

func TestLSFGenerator_ExclusiveAbsent(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "test",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if strings.Contains(out, "#BSUB -x") {
		t.Errorf("expected no -x without exclusive, got:\n%s", out)
	}
}

func TestLSFGenerator_WorkingDirectory(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		WorkingDirectory: "/scratch/user",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -cwd /scratch/user") {
		t.Errorf("expected -cwd, got:\n%s", out)
	}
}

func TestLSFGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "pbs",
		JobName:         "test",
	}

	t.Run("enabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithSourceFile("job.pbs"))
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "Generated by quantumhpc") {
			t.Errorf("expected provenance, got:\n%s", out)
		}
		if !strings.Contains(out, "pbs -> lsf") {
			t.Errorf("expected pbs -> lsf, got:\n%s", out)
		}
	})

	t.Run("disabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if strings.Contains(out, "Generated by quantumhpc") {
			t.Errorf("expected no provenance, got:\n%s", out)
		}
	})
}

func TestLSFGenerator_Environment(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Environment: map[string]string{
			"MY_VAR":   "hello",
			"DATA_DIR": "/data",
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

func TestLSFGenerator_Shebang(t *testing.T) {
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

func TestLSFGenerator_EmptyFieldsOmitted(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "minimal",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	absent := []string{
		"#BSUB -q ",
		"#BSUB -P ",
		"#BSUB -n ",
		"#BSUB -W ",
		"#BSUB -M ",
		"#BSUB -o ",
		"#BSUB -e ",
		"#BSUB -u ",
		"#BSUB -B",
		"#BSUB -N",
		"#BSUB -w ",
		"#BSUB -gpu",
		"#BSUB -R ",
		"#BSUB -x",
		"#BSUB -cwd",
	}

	for _, a := range absent {
		if strings.Contains(out, a) {
			t.Errorf("output should not contain %q for minimal spec\nGot:\n%s", a, out)
		}
	}
}

func TestLSFGenerator_ArraySpecWithName(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "myname",
		ArraySpec: &ir.ArraySpec{
			Ranges:   []ir.ArrayRange{{Start: 1, End: 100}},
			Throttle: 10,
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -J myname[1-100%10]") {
		t.Errorf("expected '#BSUB -J myname[1-100%%10]', got:\n%s", out)
	}
	// Ensure only one -J directive
	count := strings.Count(out, "#BSUB -J ")
	if count != 1 {
		t.Errorf("expected exactly 1 -J directive, got %d\nOutput:\n%s", count, out)
	}
}

func TestLSFGenerator_ArraySpecWithoutName(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ArraySpec: &ir.ArraySpec{
			Ranges: []ir.ArrayRange{{Start: 1, End: 100}},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -J [1-100]") {
		t.Errorf("expected '#BSUB -J [1-100]', got:\n%s", out)
	}
}

func TestLSFGenerator_JobNameOnly(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "myname",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -J myname") {
		t.Errorf("expected '#BSUB -J myname', got:\n%s", out)
	}
	// Ensure no brackets
	if strings.Contains(out, "#BSUB -J myname[") {
		t.Errorf("expected no brackets for plain job name, got:\n%s", out)
	}
}

func TestLSFGenerator_ArrayIndexFallback(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName:    "myjob",
		ArrayIndex: "1-50",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#BSUB -J myjob[1-50]") {
		t.Errorf("expected '#BSUB -J myjob[1-50]', got:\n%s", out)
	}
}

func TestLSFGenerator_RusageWithDurationAndDecay(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ResourceReq: &ir.ResourceRequirement{
			Rusage: []ir.RusageEntry{
				{Resource: "mem", Value: "4096", Duration: 60, Decay: 1},
			},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "rusage[mem=4096:60:1]") {
		t.Errorf("expected rusage with duration and decay, got:\n%s", out)
	}
}
