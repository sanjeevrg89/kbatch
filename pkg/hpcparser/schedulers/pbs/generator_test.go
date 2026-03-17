package pbs

import (
	"strings"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/generator"
	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestPBSGenerator_Name(t *testing.T) {
	g := NewGenerator()
	if g.Name() != "pbs" {
		t.Errorf("Name() = %q, want %q", g.Name(), "pbs")
	}
}

func TestPBSGenerator_Interface(t *testing.T) {
	var _ generator.Generator = (*PBSGenerator)(nil)
}

func TestPBSGenerator_NilSpec(t *testing.T) {
	g := NewGenerator()
	_, err := g.Generate(nil)
	if err == nil {
		t.Fatal("expected error for nil spec")
	}
}

func TestPBSGenerator_BasicGeneration(t *testing.T) {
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
		"#PBS -N test-job",
		"#PBS -q batch",
		"#PBS -l select=2:ncpus=4:mem=8gb",
		"#PBS -l walltime=02:00:00",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestPBSGenerator_SelectLine(t *testing.T) {
	g := NewGenerator()

	t.Run("single_node_defaults", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				CpuCount: 8,
				Memory:   "16G",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// When NodeCount=0, defaults to 1
		if !strings.Contains(out, "#PBS -l select=1:ncpus=8:mem=16gb") {
			t.Errorf("expected select=1:ncpus=8:mem=16gb, got:\n%s", out)
		}
	})

	t.Run("with_gpu", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				NodeCount: 1,
				CpuCount:  4,
				Memory:    "8G",
				GpuCount:  2,
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -l select=1:ncpus=4:mem=8gb:ngpus=2") {
			t.Errorf("expected select with ngpus, got:\n%s", out)
		}
	})
}

func TestPBSGenerator_MultiChunk(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Chunks: []ir.Chunk{
			{Count: 2, NCpus: 8, Mem: "16G"},
			{Count: 1, NCpus: 4, Mem: "8G", NGpus: 2},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#PBS -l select=2:ncpus=8:mem=16gb+1:ncpus=4:mem=8gb:ngpus=2") {
		t.Errorf("expected multi-chunk select, got:\n%s", out)
	}
}

func TestPBSGenerator_Placement(t *testing.T) {
	g := NewGenerator()

	t.Run("scatter", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{NodeCount: 4, CpuCount: 2},
			Placement: &ir.Placement{Arrangement: ir.PlacementScatter},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -l place=scatter") {
			t.Errorf("expected place=scatter, got:\n%s", out)
		}
	})

	t.Run("pack_excl", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{NodeCount: 2, CpuCount: 4},
			Placement: &ir.Placement{
				Arrangement: ir.PlacementPack,
				Sharing:     "excl",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -l place=pack:excl") {
			t.Errorf("expected place=pack:excl, got:\n%s", out)
		}
	})

	t.Run("group_by", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{NodeCount: 2, CpuCount: 4},
			Placement: &ir.Placement{
				Arrangement: ir.PlacementScatter,
				GroupBy:     "switch",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -l place=scatter:group=switch") {
			t.Errorf("expected place=scatter:group=switch, got:\n%s", out)
		}
	})
}

func TestPBSGenerator_Walltime(t *testing.T) {
	g := NewGenerator()

	t.Run("hours_only", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Walltime: 5 * time.Hour},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -l walltime=05:00:00") {
			t.Errorf("expected walltime=05:00:00, got:\n%s", out)
		}
	})

	t.Run("over_24h", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{Walltime: 48 * time.Hour},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// PBS uses HH:MM:SS where hours can exceed 24
		if !strings.Contains(out, "#PBS -l walltime=48:00:00") {
			t.Errorf("expected walltime=48:00:00, got:\n%s", out)
		}
	})
}

func TestPBSGenerator_MemoryLowercase(t *testing.T) {
	g := NewGenerator()

	t.Run("exact_gb", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				NodeCount: 1,
				Memory:    "4096M",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// 4096M = 4GB exactly, FormatMemory prefers gb when exact
		if !strings.Contains(out, "mem=4gb") {
			t.Errorf("expected lowercase mem=4gb, got:\n%s", out)
		}
	})

	t.Run("non_exact_gb", func(t *testing.T) {
		spec := &ir.JobSpec{
			Resources: ir.Resources{
				NodeCount: 1,
				Memory:    "3000M",
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		// 3000M is not exact GB, stays as mb
		if !strings.Contains(out, "mem=3000mb") {
			t.Errorf("expected lowercase mem=3000mb, got:\n%s", out)
		}
	})
}

func TestPBSGenerator_MailType(t *testing.T) {
	g := NewGenerator()

	tests := []struct {
		name     string
		mailType string
		want     string
	}{
		{"begin", "BEGIN", "#PBS -m b"},
		{"end", "END", "#PBS -m e"},
		{"fail", "FAIL", "#PBS -m a"},
		{"all", "ALL", "#PBS -m abe"},
		{"begin_end", "BEGIN,END", "#PBS -m be"},
		{"none", "NONE", "#PBS -m n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := &ir.JobSpec{
				MailType: tt.mailType,
				MailUser: "user@example.com",
			}
			out, err := g.Generate(spec, generator.WithoutProvenance())
			if err != nil {
				t.Fatalf("Generate error: %v", err)
			}
			if !strings.Contains(out, tt.want) {
				t.Errorf("expected %q, got:\n%s", tt.want, out)
			}
		})
	}
}

func TestPBSGenerator_OutputFiles(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		OutputFile: "output-%j.log",
		ErrorFile:  "error-%j.log",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#PBS -o output-%j.log") {
		t.Errorf("expected output file, got:\n%s", out)
	}
	if !strings.Contains(out, "#PBS -e error-%j.log") {
		t.Errorf("expected error file, got:\n%s", out)
	}
}

func TestPBSGenerator_EnvVarSubstitution(t *testing.T) {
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
		if !strings.Contains(out, "$PBS_JOBID") {
			t.Errorf("expected SLURM_JOB_ID translated to PBS_JOBID, got:\n%s", out)
		}
		if !strings.Contains(out, "$PBS_JOBNAME") {
			t.Errorf("expected SLURM_JOB_NAME translated to PBS_JOBNAME, got:\n%s", out)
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

func TestPBSGenerator_Environment(t *testing.T) {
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

	// Verify alphabetical order
	dataIdx := strings.Index(out, "DATA_DIR")
	myIdx := strings.Index(out, "MY_VAR")
	if dataIdx > myIdx {
		t.Error("expected alphabetical ordering: DATA_DIR before MY_VAR")
	}
}

func TestPBSGenerator_Dependencies(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Dependencies: []string{"afterok:100", "afterany:200"},
	}
	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#PBS -W depend=afterok:100,afterany:200") {
		t.Errorf("expected dependency directive, got:\n%s", out)
	}
}

func TestPBSGenerator_ArrayIndex(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		ArrayIndex: "1-100:2",
	}
	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#PBS -J 1-100:2") {
		t.Errorf("expected array directive, got:\n%s", out)
	}
}

func TestPBSGenerator_Provenance(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler: "slurm",
		JobName:         "test",
	}

	t.Run("provenance_enabled", func(t *testing.T) {
		out, err := g.Generate(spec, generator.WithSourceFile("job.slurm"))
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "Generated by quantumhpc") {
			t.Errorf("expected provenance header, got:\n%s", out)
		}
		if !strings.Contains(out, "slurm -> pbs") {
			t.Errorf("expected source -> target, got:\n%s", out)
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

func TestPBSGenerator_EmptyFieldsOmitted(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		JobName: "minimal",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	absent := []string{
		"#PBS -q ",
		"#PBS -A ",
		"#PBS -l ",
		"#PBS -o ",
		"#PBS -e ",
		"#PBS -M ",
		"#PBS -m ",
		"#PBS -W ",
		"#PBS -J ",
	}

	for _, a := range absent {
		if strings.Contains(out, a) {
			t.Errorf("output should not contain %q for minimal spec\nGot:\n%s", a, out)
		}
	}
}

func TestPBSGenerator_AllFields(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		SourceScheduler:  "slurm",
		JobName:          "full-job",
		Queue:            "gpu",
		Account:          "proj123",
		OutputFile:       "out.log",
		ErrorFile:        "err.log",
		WorkingDirectory: "/scratch/user",
		MailUser:         "user@example.com",
		MailType:         "ALL",
		Dependencies:     []string{"afterok:12345"},
		ArrayIndex:       "1-10",
		Resources: ir.Resources{
			NodeCount: 4,
			CpuCount:  8,
			Memory:    "16G",
			GpuCount:  2,
			Walltime:  24 * time.Hour,
		},
		Placement: &ir.Placement{
			Arrangement: ir.PlacementScatter,
			Sharing:     "excl",
		},
		Environment: map[string]string{
			"MY_VAR": "hello",
		},
		ScriptBody: "echo running\n",
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}

	expectations := []string{
		"#PBS -N full-job",
		"#PBS -q gpu",
		"#PBS -A proj123",
		"#PBS -l select=4:ncpus=8:mem=16gb:ngpus=2",
		"#PBS -l walltime=24:00:00",
		"#PBS -l place=scatter:excl",
		"#PBS -o out.log",
		"#PBS -e err.log",
		"#PBS -M user@example.com",
		"#PBS -m abe",
		"#PBS -W depend=afterok:12345",
		"#PBS -J 1-10",
		`export MY_VAR="hello"`,
		"echo running",
	}

	for _, exp := range expectations {
		if !strings.Contains(out, exp) {
			t.Errorf("output missing %q\nGot:\n%s", exp, out)
		}
	}
}

func TestPBSGenerator_Shebang(t *testing.T) {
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

func TestPBSGenerator_ArraySpec(t *testing.T) {
	g := NewGenerator()

	t.Run("arrayspec_no_throttle", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArraySpec: &ir.ArraySpec{
				Ranges: []ir.ArrayRange{{Start: 0, End: 15, Step: 2}},
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -J 0-15:2") {
			t.Errorf("expected -J 0-15:2, got:\n%s", out)
		}
	})

	t.Run("arrayspec_with_throttle_emits_warning", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArraySpec: &ir.ArraySpec{
				Ranges:   []ir.ArrayRange{{Start: 0, End: 15, Step: 2}},
				Throttle: 4,
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "# WARNING: PBS -J does not support throttle (was: %4)") {
			t.Errorf("expected throttle warning comment, got:\n%s", out)
		}
		if !strings.Contains(out, "#PBS -J 0-15:2") {
			t.Errorf("expected -J without throttle, got:\n%s", out)
		}
		// Must NOT contain %4 in the directive itself
		if strings.Contains(out, "#PBS -J 0-15:2%4") {
			t.Errorf("PBS -J must not include throttle, got:\n%s", out)
		}
	})

	t.Run("arrayspec_preferred_over_arrayindex", func(t *testing.T) {
		spec := &ir.JobSpec{
			ArrayIndex: "old-value",
			ArraySpec: &ir.ArraySpec{
				Ranges: []ir.ArrayRange{{Start: 1, End: 100, Step: 2}},
			},
		}
		out, err := g.Generate(spec, generator.WithoutProvenance())
		if err != nil {
			t.Fatalf("Generate error: %v", err)
		}
		if !strings.Contains(out, "#PBS -J 1-100:2") {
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
		if !strings.Contains(out, "#PBS -J 1-50") {
			t.Errorf("expected fallback to ArrayIndex, got:\n%s", out)
		}
	})
}

func TestPBSGenerator_ChunkWithMpiProcs(t *testing.T) {
	g := NewGenerator()
	spec := &ir.JobSpec{
		Chunks: []ir.Chunk{
			{Count: 4, NCpus: 8, Mem: "16G", MpiProcs: 8},
		},
	}

	out, err := g.Generate(spec, generator.WithoutProvenance())
	if err != nil {
		t.Fatalf("Generate error: %v", err)
	}
	if !strings.Contains(out, "#PBS -l select=4:ncpus=8:mem=16gb:mpiprocs=8") {
		t.Errorf("expected mpiprocs in chunk, got:\n%s", out)
	}
}
