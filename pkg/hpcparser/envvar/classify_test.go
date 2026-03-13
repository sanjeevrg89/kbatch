package envvar

import (
	"sort"
	"testing"
)

func TestClassifyRuntimeOnly(t *testing.T) {
	canonical, class, found := Classify(Slurm, "SLURM_JOB_ID")
	if !found {
		t.Fatal("Classify(SLURM_JOB_ID) not found")
	}
	if canonical != "job_id" {
		t.Errorf("canonical = %q, want job_id", canonical)
	}
	if class != RuntimeOnly {
		t.Errorf("class = %v, want RuntimeOnly", class)
	}
}

func TestClassifyDerivable(t *testing.T) {
	canonical, class, found := Classify(Slurm, "SLURM_JOB_NAME")
	if !found {
		t.Fatal("Classify(SLURM_JOB_NAME) not found")
	}
	if canonical != "job_name" {
		t.Errorf("canonical = %q, want job_name", canonical)
	}
	if class != Derivable {
		t.Errorf("class = %v, want Derivable", class)
	}
}

func TestClassifyUnknown(t *testing.T) {
	_, _, found := Classify(Slurm, "NOT_A_REAL_VARIABLE")
	if found {
		t.Error("expected unknown variable to return found=false")
	}
}

func TestClassifyPBS(t *testing.T) {
	canonical, class, found := Classify(PBS, "PBS_JOBID")
	if !found {
		t.Fatal("Classify(PBS_JOBID) not found")
	}
	if canonical != "job_id" {
		t.Errorf("canonical = %q, want job_id", canonical)
	}
	if class != RuntimeOnly {
		t.Errorf("class = %v, want RuntimeOnly", class)
	}
}

func TestTranslateSlurmToPBS(t *testing.T) {
	result, ok := Translate("SLURM_JOB_ID", Slurm, PBS)
	if !ok {
		t.Fatal("Translate(SLURM_JOB_ID, slurm, pbs) failed")
	}
	if result != "PBS_JOBID" {
		t.Errorf("got %q, want PBS_JOBID", result)
	}
}

func TestTranslatePBSToSlurm(t *testing.T) {
	result, ok := Translate("PBS_JOBID", PBS, Slurm)
	if !ok {
		t.Fatal("Translate(PBS_JOBID, pbs, slurm) failed")
	}
	if result != "SLURM_JOB_ID" {
		t.Errorf("got %q, want SLURM_JOB_ID", result)
	}
}

func TestTranslateNoEquivalent(t *testing.T) {
	// SLURM_JOB_QOS has no PBS equivalent
	result, ok := Translate("SLURM_JOB_QOS", Slurm, PBS)
	if ok {
		t.Errorf("expected no equivalent, got %q", result)
	}
}

func TestTranslateUnknownSource(t *testing.T) {
	_, ok := Translate("FAKE_VAR", Slurm, PBS)
	if ok {
		t.Error("expected unknown variable to return false")
	}
}

func TestTranslateSlurmToLSF(t *testing.T) {
	result, ok := Translate("SLURM_JOB_ID", Slurm, LSF)
	if !ok {
		t.Fatal("Translate(SLURM_JOB_ID, slurm, lsf) failed")
	}
	if result != "LSB_JOBID" {
		t.Errorf("got %q, want LSB_JOBID", result)
	}
}

func TestLookupBySchedulerVarFunc(t *testing.T) {
	entry, ok := LookupBySchedulerVar(Slurm, "SLURM_SUBMIT_DIR")
	if !ok {
		t.Fatal("LookupBySchedulerVar failed")
	}
	if entry.Canonical != "submit_dir" {
		t.Errorf("canonical = %q, want submit_dir", entry.Canonical)
	}
}

func TestLookupByCanonicalFunc(t *testing.T) {
	entry, ok := LookupByCanonical("queue")
	if !ok {
		t.Fatal("LookupByCanonical(queue) failed")
	}
	if entry.Names[Slurm] != "SLURM_JOB_PARTITION" {
		t.Errorf("Slurm name = %q, want SLURM_JOB_PARTITION", entry.Names[Slurm])
	}
}

func TestAllCanonicalsSorted(t *testing.T) {
	names := AllCanonicals()
	if len(names) < 25 {
		t.Errorf("AllCanonicals() returned %d names, want at least 25", len(names))
	}
	if !sort.StringsAreSorted(names) {
		t.Error("AllCanonicals() not sorted")
	}
	// Verify some expected entries exist
	found := make(map[string]bool)
	for _, n := range names {
		found[n] = true
	}
	for _, expected := range []string{"job_id", "job_name", "queue", "ntasks", "array_task_id"} {
		if !found[expected] {
			t.Errorf("AllCanonicals() missing %q", expected)
		}
	}
}
