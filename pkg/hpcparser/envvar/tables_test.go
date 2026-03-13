package envvar

import "testing"

func TestTableNonNilAndSize(t *testing.T) {
	if GlobalTable == nil {
		t.Fatal("GlobalTable is nil")
	}
	if GlobalTable.Len() < 25 {
		t.Errorf("GlobalTable has %d entries, want at least 25", GlobalTable.Len())
	}
	t.Logf("GlobalTable has %d entries", GlobalTable.Len())
}

func TestTableLookupByCanonical(t *testing.T) {
	entry, ok := GlobalTable.LookupCanonical("job_id")
	if !ok {
		t.Fatal("LookupCanonical(job_id) not found")
	}
	if entry.Names[Slurm] != "SLURM_JOB_ID" {
		t.Errorf("job_id Slurm = %q, want SLURM_JOB_ID", entry.Names[Slurm])
	}
	if entry.Names[PBS] != "PBS_JOBID" {
		t.Errorf("job_id PBS = %q, want PBS_JOBID", entry.Names[PBS])
	}
	if entry.Names[LSF] != "LSB_JOBID" {
		t.Errorf("job_id LSF = %q, want LSB_JOBID", entry.Names[LSF])
	}
	if entry.Names[GridEngine] != "JOB_ID" {
		t.Errorf("job_id GridEngine = %q, want JOB_ID", entry.Names[GridEngine])
	}
	if entry.Class != RuntimeOnly {
		t.Errorf("job_id class = %v, want RuntimeOnly", entry.Class)
	}
}

func TestTableLookupBySchedulerVar(t *testing.T) {
	tests := []struct {
		sid       SchedulerID
		varName   string
		wantCanon string
	}{
		{Slurm, "SLURM_JOB_ID", "job_id"},
		{PBS, "PBS_JOBID", "job_id"},
		{LSF, "LSB_JOBID", "job_id"},
		{GridEngine, "JOB_ID", "job_id"},
		{Slurm, "SLURM_JOB_NAME", "job_name"},
		{PBS, "PBS_JOBNAME", "job_name"},
		{Slurm, "SLURM_JOB_PARTITION", "queue"},
		{Slurm, "SLURM_NTASKS", "ntasks"},
		{Slurm, "SLURM_ARRAY_TASK_ID", "array_task_id"},
		{PBS, "PBS_ARRAY_INDEX", "array_task_id"},
		{Slurm, "SLURM_SUBMIT_DIR", "submit_dir"},
		{Slurm, "SLURM_GPUS", "gpus"},
		{Slurm, "SLURM_GPUS_PER_NODE", "gpus_per_node"},
		{Slurm, "SLURM_GPUS_PER_TASK", "gpus_per_task"},
		{Slurm, "SLURM_CPUS_PER_TASK", "cpus_per_task"},
		{Slurm, "SLURM_CPUS_ON_NODE", "cpus_on_node"},
		{Slurm, "SLURM_MEM_PER_NODE", "mem_per_node"},
		{Slurm, "SLURM_MEM_PER_CPU", "mem_per_cpu"},
		{Slurm, "SLURM_JOB_ACCOUNT", "account"},
		{Slurm, "SLURM_JOB_QOS", "qos"},
		{Slurm, "SLURM_TMPDIR", "tmpdir"},
		{Slurm, "SLURM_NODEID", "node_id"},
		{Slurm, "SLURM_PROCID", "proc_id"},
		{Slurm, "SLURM_LOCALID", "local_id"},
		{Slurm, "SLURM_JOB_NODELIST", "nodelist"},
		{Slurm, "SLURM_JOB_NUM_NODES", "node_count"},
		{Slurm, "SLURM_ARRAY_JOB_ID", "array_job_id"},
		{LoadLeveler, "LOADL_STEP_ID", "job_id"},
		{HTCondor, "_CONDOR_JOB_ID", "job_id"},
	}

	for _, tt := range tests {
		t.Run(string(tt.sid)+"/"+tt.varName, func(t *testing.T) {
			entry, ok := GlobalTable.Lookup(tt.sid, tt.varName)
			if !ok {
				t.Fatalf("Lookup(%s, %s) not found", tt.sid, tt.varName)
			}
			if entry.Canonical != tt.wantCanon {
				t.Errorf("got canonical %q, want %q", entry.Canonical, tt.wantCanon)
			}
		})
	}
}

func TestTableNoDuplicateCanonicals(t *testing.T) {
	seen := make(map[string]bool)
	for _, e := range GlobalTable.Entries() {
		if seen[e.Canonical] {
			t.Errorf("duplicate canonical name: %q", e.Canonical)
		}
		seen[e.Canonical] = true
	}
}

func TestTableAllEntriesHaveSchedulerName(t *testing.T) {
	for _, e := range GlobalTable.Entries() {
		hasName := false
		for _, name := range e.Names {
			if name != "" {
				hasName = true
				break
			}
		}
		if !hasName {
			t.Errorf("entry %q has no scheduler names", e.Canonical)
		}
	}
}

func TestTableUnknownVariableNotFound(t *testing.T) {
	_, ok := GlobalTable.Lookup(Slurm, "NOT_A_REAL_VARIABLE")
	if ok {
		t.Error("expected unknown variable to return false")
	}
}

func TestVarClassString(t *testing.T) {
	if Derivable.String() != "derivable" {
		t.Errorf("Derivable.String() = %q, want derivable", Derivable.String())
	}
	if RuntimeOnly.String() != "runtime" {
		t.Errorf("RuntimeOnly.String() = %q, want runtime", RuntimeOnly.String())
	}
}
