package envvar

import "testing"

func TestTranslateFilenamePatternSlurmToPBS(t *testing.T) {
	result := TranslateFilenamePattern("output_%j.log", Slurm, PBS)
	want := "output_$PBS_JOBID.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternCompoundSlurmToPBS(t *testing.T) {
	// %A has no PBS equivalent (left unchanged), %a becomes $PBS_ARRAY_INDEX
	result := TranslateFilenamePattern("output_%A_%a.log", Slurm, PBS)
	want := "output_%A_$PBS_ARRAY_INDEX.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternPBSToSlurm(t *testing.T) {
	result := TranslateFilenamePattern("output_$PBS_JOBID.log", PBS, Slurm)
	want := "output_%j.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternNoTokens(t *testing.T) {
	result := TranslateFilenamePattern("output.log", Slurm, PBS)
	if result != "output.log" {
		t.Errorf("got %q, want output.log", result)
	}
}

func TestTranslateFilenamePatternMultipleTokens(t *testing.T) {
	result := TranslateFilenamePattern("job-%j-node-%N.out", Slurm, HTCondor)
	want := "job-$(ClusterId)-node-$(Node).out"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternSlurmToLSF(t *testing.T) {
	result := TranslateFilenamePattern("output_%j.log", Slurm, LSF)
	want := "output_%J.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternArraySlurmToLSF(t *testing.T) {
	result := TranslateFilenamePattern("output_%A_%a.log", Slurm, LSF)
	// %A has no LSF equivalent (left unchanged), %a becomes %I
	want := "output_%A_%I.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternPBSToLSF(t *testing.T) {
	result := TranslateFilenamePattern("output_$PBS_JOBID.log", PBS, LSF)
	want := "output_%J.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternSlurmToGridEngine(t *testing.T) {
	result := TranslateFilenamePattern("output_%j_%a.log", Slurm, GridEngine)
	want := "output_$JOB_ID_$SGE_TASK_ID.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternSameScheduler(t *testing.T) {
	result := TranslateFilenamePattern("output_%j.log", Slurm, Slurm)
	if result != "output_%j.log" {
		t.Errorf("same-scheduler translation should be identity, got %q", result)
	}
}

func TestTranslateFilenamePatternHTCondorToPBS(t *testing.T) {
	result := TranslateFilenamePattern("output_$(ClusterId).log", HTCondor, PBS)
	want := "output_$PBS_JOBID.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestTranslateFilenamePatternLoadLevelerToSlurm(t *testing.T) {
	result := TranslateFilenamePattern("output_$(jobid)_$(stepid).log", LoadLeveler, Slurm)
	want := "output_%j_%a.log"
	if result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestFilenameTokenTableCompleteness(t *testing.T) {
	if len(FilenameTokenTable) < 5 {
		t.Errorf("FilenameTokenTable has %d entries, want at least 5", len(FilenameTokenTable))
	}

	// Verify essential entries exist
	canonicals := make(map[string]bool)
	for _, ft := range FilenameTokenTable {
		canonicals[ft.Canonical] = true
	}
	for _, want := range []string{"job_id", "array_index", "array_job_id", "job_name", "hostname"} {
		if !canonicals[want] {
			t.Errorf("FilenameTokenTable missing %q", want)
		}
	}
}
