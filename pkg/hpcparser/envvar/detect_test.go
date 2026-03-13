package envvar

import (
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/hpcparser/ir"
)

func TestDetect_BasicSlurm(t *testing.T) {
	script := `#!/bin/bash
echo $SLURM_JOB_ID
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
	if vars[0].Canonical != "job_id" {
		t.Errorf("expected canonical job_id, got %s", vars[0].Canonical)
	}
	if vars[0].Class != "runtime" {
		t.Errorf("expected class runtime, got %s", vars[0].Class)
	}
	if vars[0].Scheduler != "slurm" {
		t.Errorf("expected scheduler slurm, got %s", vars[0].Scheduler)
	}
}

func TestDetect_MultipleVars(t *testing.T) {
	script := `#!/bin/bash
echo $SLURM_JOB_ID $SLURM_JOB_NAME
`
	vars := Detect(script, Slurm)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("first var: expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
	if vars[1].Name != "SLURM_JOB_NAME" {
		t.Errorf("second var: expected SLURM_JOB_NAME, got %s", vars[1].Name)
	}
}

func TestDetect_BracedSyntax(t *testing.T) {
	script := `#!/bin/bash
echo ${SLURM_JOB_ID}
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
}

func TestDetect_CommentSkipping(t *testing.T) {
	script := `#!/bin/bash
# echo $SLURM_JOB_ID
echo hello
`
	vars := Detect(script, Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars from comment line, got %d", len(vars))
	}
}

func TestDetect_DirectiveCommentsNotSkipped(t *testing.T) {
	// Directive lines start with #SBATCH -- they should be scanned.
	script := `#!/bin/bash
#SBATCH --output=output_$SLURM_JOB_ID.log
echo hello
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var from directive, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
}

func TestDetect_SingleQuoteSkipping(t *testing.T) {
	script := `#!/bin/bash
echo '$SLURM_JOB_ID'
`
	vars := Detect(script, Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars from single-quoted string, got %d", len(vars))
	}
}

func TestDetect_DoubleQuoteNotSkipped(t *testing.T) {
	script := `#!/bin/bash
echo "$SLURM_JOB_ID"
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var from double-quoted string, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
}

func TestDetect_PBS(t *testing.T) {
	script := `#!/bin/bash
#PBS -N myjob
echo $PBS_JOBID $PBS_QUEUE
`
	vars := Detect(script, PBS)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}
	if vars[0].Name != "PBS_JOBID" {
		t.Errorf("expected PBS_JOBID, got %s", vars[0].Name)
	}
	if vars[0].Canonical != "job_id" {
		t.Errorf("expected canonical job_id, got %s", vars[0].Canonical)
	}
	if vars[1].Name != "PBS_QUEUE" {
		t.Errorf("expected PBS_QUEUE, got %s", vars[1].Name)
	}
}

func TestDetect_LSF(t *testing.T) {
	script := `#!/bin/bash
#BSUB -J myjob
echo $LSB_JOBID $LS_SUBCWD
`
	vars := Detect(script, LSF)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}
	if vars[0].Name != "LSB_JOBID" {
		t.Errorf("expected LSB_JOBID, got %s", vars[0].Name)
	}
	if vars[1].Name != "LS_SUBCWD" {
		t.Errorf("expected LS_SUBCWD, got %s", vars[1].Name)
	}
}

func TestDetect_GridEngine(t *testing.T) {
	script := `#!/bin/bash
#$ -N myjob
echo $JOB_ID $SGE_TASK_ID $NSLOTS $PE_HOSTFILE $QUEUE
`
	vars := Detect(script, GridEngine)
	if len(vars) != 5 {
		t.Fatalf("expected 5 vars, got %d", len(vars))
	}
	names := make([]string, len(vars))
	for i, v := range vars {
		names[i] = v.Name
	}
	expected := []string{"JOB_ID", "SGE_TASK_ID", "NSLOTS", "PE_HOSTFILE", "QUEUE"}
	for _, exp := range expected {
		found := false
		for _, n := range names {
			if n == exp {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing expected var %s in %v", exp, names)
		}
	}
}

func TestDetect_HTCondor(t *testing.T) {
	script := `#!/bin/bash
echo $_CONDOR_JOB_ID $_CONDOR_SCRATCH_DIR
`
	vars := Detect(script, HTCondor)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}
	if vars[0].Name != "_CONDOR_JOB_ID" {
		t.Errorf("expected _CONDOR_JOB_ID, got %s", vars[0].Name)
	}
	if vars[1].Name != "_CONDOR_SCRATCH_DIR" {
		t.Errorf("expected _CONDOR_SCRATCH_DIR, got %s", vars[1].Name)
	}
}

func TestDetect_LoadLeveler(t *testing.T) {
	script := `#!/bin/bash
#@ job_name = test
echo $LOADL_STEP_ID $LOADL_HOSTFILE
`
	vars := Detect(script, LoadLeveler)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}
	if vars[0].Name != "LOADL_STEP_ID" {
		t.Errorf("expected LOADL_STEP_ID, got %s", vars[0].Name)
	}
	if vars[1].Name != "LOADL_HOSTFILE" {
		t.Errorf("expected LOADL_HOSTFILE, got %s", vars[1].Name)
	}
}

func TestDetect_GridEngineFalsePositiveGuard(t *testing.T) {
	// $JOB_ID with sourceScheduler=Slurm should NOT match because
	// the Slurm regex only looks for SLURM_* prefixed variables.
	script := `#!/bin/bash
echo $JOB_ID
`
	vars := Detect(script, Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars (JOB_ID is not a Slurm var), got %d: %v", len(vars), vars)
	}
}

func TestDetect_UnknownVariable(t *testing.T) {
	script := `#!/bin/bash
echo $SLURM_UNKNOWN_VAR
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d", len(vars))
	}
	if vars[0].Canonical != "" {
		t.Errorf("expected empty canonical for unknown var, got %s", vars[0].Canonical)
	}
	if vars[0].Class != "unknown" {
		t.Errorf("expected class unknown, got %s", vars[0].Class)
	}
}

func TestDetect_LineColumnAccuracy(t *testing.T) {
	script := "#!/bin/bash\necho $SLURM_JOB_ID\n  echo $SLURM_JOB_NAME"
	vars := Detect(script, Slurm)
	if len(vars) != 2 {
		t.Fatalf("expected 2 vars, got %d", len(vars))
	}

	// Line 2: "echo $SLURM_JOB_ID"
	if vars[0].Line != 2 {
		t.Errorf("first var: expected line 2, got %d", vars[0].Line)
	}
	// $ is at index 5 in "echo $SLURM_JOB_ID", column is 1-based = 6
	if vars[0].Column != 6 {
		t.Errorf("first var: expected column 6, got %d", vars[0].Column)
	}

	// Line 3: "  echo $SLURM_JOB_NAME"
	if vars[1].Line != 3 {
		t.Errorf("second var: expected line 3, got %d", vars[1].Line)
	}
	// $ is at index 7 in "  echo $SLURM_JOB_NAME", column is 1-based = 8
	if vars[1].Column != 8 {
		t.Errorf("second var: expected column 8, got %d", vars[1].Column)
	}
}

func TestDetectInString(t *testing.T) {
	s := "output_$SLURM_JOB_ID.log"
	vars := DetectInString(s, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_ID" {
		t.Errorf("expected SLURM_JOB_ID, got %s", vars[0].Name)
	}
	if vars[0].Line != 0 {
		t.Errorf("expected line 0, got %d", vars[0].Line)
	}
	// $ is at index 7
	if vars[0].Column != 7 {
		t.Errorf("expected column 7, got %d", vars[0].Column)
	}
}

func TestDetect_EmptyInput(t *testing.T) {
	vars := Detect("", Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars for empty input, got %d", len(vars))
	}
}

func TestDetect_UnknownScheduler(t *testing.T) {
	vars := Detect("echo $SLURM_JOB_ID", SchedulerID("unknown"))
	if vars != nil {
		t.Fatalf("expected nil for unknown scheduler, got %v", vars)
	}
}

func TestDetect_ShebangNotScanned(t *testing.T) {
	// The shebang line starts with # so should be skipped as comment.
	script := "#!/bin/bash\necho hello\n"
	vars := Detect(script, Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars, got %d", len(vars))
	}
}

func TestDetect_IndentedComment(t *testing.T) {
	script := "#!/bin/bash\n  # $SLURM_JOB_ID in comment\necho hello\n"
	vars := Detect(script, Slurm)
	if len(vars) != 0 {
		t.Fatalf("expected 0 vars from indented comment, got %d", len(vars))
	}
}

func TestDetect_MixedQuoting(t *testing.T) {
	// Single-quoted part should be ignored, double-quoted part should detect.
	script := `#!/bin/bash
echo '$SLURM_JOB_ID' "$SLURM_JOB_NAME"
`
	vars := Detect(script, Slurm)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d", len(vars))
	}
	if vars[0].Name != "SLURM_JOB_NAME" {
		t.Errorf("expected SLURM_JOB_NAME, got %s", vars[0].Name)
	}
}

func TestDetect_MultipleOnOneLine(t *testing.T) {
	script := "#!/bin/bash\necho $SLURM_JOB_ID $SLURM_NTASKS $SLURM_JOB_NAME\n"
	vars := Detect(script, Slurm)
	if len(vars) != 3 {
		t.Fatalf("expected 3 vars, got %d", len(vars))
	}
	// Verify sorted by column within same line.
	for i := 1; i < len(vars); i++ {
		if vars[i].Column <= vars[i-1].Column {
			t.Errorf("vars not sorted by column: %d <= %d", vars[i].Column, vars[i-1].Column)
		}
	}
}

func TestDetect_GridEngineDirective(t *testing.T) {
	// #$ directive lines should NOT be skipped.
	script := `#!/bin/bash
#$ -o output_$JOB_ID.log
echo hello
`
	vars := Detect(script, GridEngine)
	if len(vars) != 1 {
		t.Fatalf("expected 1 var from #$ directive, got %d", len(vars))
	}
	if vars[0].Name != "JOB_ID" {
		t.Errorf("expected JOB_ID, got %s", vars[0].Name)
	}
}

func TestDetect_LoadLevelerDirective(t *testing.T) {
	// #@ directive lines should NOT be skipped.
	script := `#!/bin/bash
#@ output = output_$(LOADL_STEP_ID).log
echo $LOADL_HOSTFILE
`
	vars := Detect(script, LoadLeveler)
	// Only $LOADL_HOSTFILE on line 3 should be detected ($(LOADL_STEP_ID) uses $() not ${}).
	if len(vars) != 1 {
		t.Fatalf("expected 1 var, got %d: %v", len(vars), vars)
	}
	if vars[0].Name != "LOADL_HOSTFILE" {
		t.Errorf("expected LOADL_HOSTFILE, got %s", vars[0].Name)
	}
}

// TestDetect_AllSchedulerClassifications verifies that known variables from
// each scheduler are properly classified.
func TestDetect_AllSchedulerClassifications(t *testing.T) {
	tests := []struct {
		scheduler SchedulerID
		script    string
		wantName  string
		wantClass string
	}{
		{Slurm, "echo $SLURM_JOB_NAME", "SLURM_JOB_NAME", "derivable"},
		{PBS, "echo $PBS_JOBID", "PBS_JOBID", "runtime"},
		{LSF, "echo $LSB_JOBNAME", "LSB_JOBNAME", "derivable"},
		{GridEngine, "echo $JOB_NAME", "JOB_NAME", "derivable"},
		{HTCondor, "echo $_CONDOR_JOB_ID", "_CONDOR_JOB_ID", "runtime"},
		{LoadLeveler, "echo $LOADL_STEP_ID", "LOADL_STEP_ID", "runtime"},
	}
	for _, tt := range tests {
		t.Run(string(tt.scheduler), func(t *testing.T) {
			vars := Detect(tt.script, tt.scheduler)
			if len(vars) != 1 {
				t.Fatalf("expected 1 var, got %d", len(vars))
			}
			if vars[0].Name != tt.wantName {
				t.Errorf("name: got %s, want %s", vars[0].Name, tt.wantName)
			}
			if vars[0].Class != tt.wantClass {
				t.Errorf("class: got %s, want %s", vars[0].Class, tt.wantClass)
			}
		})
	}
}

// Ensure the ir import is actually used.
var _ ir.DetectedVar
