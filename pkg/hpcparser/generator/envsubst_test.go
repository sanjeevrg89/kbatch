package generator

import (
	"strings"
	"testing"
)

func TestSubstituteEnvVars(t *testing.T) {
	t.Run("slurm_to_pbs_dollar", func(t *testing.T) {
		body := "echo $SLURM_JOB_ID"
		got := SubstituteEnvVars(body, "slurm", "pbs")
		if !strings.Contains(got, "$PBS_JOBID") {
			t.Errorf("expected $PBS_JOBID in output, got: %s", got)
		}
		if strings.Contains(got, "SLURM_JOB_ID") {
			t.Errorf("expected SLURM_JOB_ID to be replaced, got: %s", got)
		}
	})

	t.Run("slurm_to_pbs_braces", func(t *testing.T) {
		body := "echo ${SLURM_JOB_ID}"
		got := SubstituteEnvVars(body, "slurm", "pbs")
		if !strings.Contains(got, "${PBS_JOBID}") {
			t.Errorf("expected ${PBS_JOBID} in output, got: %s", got)
		}
	})

	t.Run("slurm_to_pbs_job_name", func(t *testing.T) {
		body := "echo $SLURM_JOB_NAME running"
		got := SubstituteEnvVars(body, "slurm", "pbs")
		if !strings.Contains(got, "$PBS_JOBNAME") {
			t.Errorf("expected $PBS_JOBNAME in output, got: %s", got)
		}
	})

	t.Run("runtime_only_no_equivalent", func(t *testing.T) {
		// SLURM_NODEID has no PBS equivalent
		body := "echo $SLURM_NODEID"
		got := SubstituteEnvVars(body, "slurm", "pbs")
		if !strings.Contains(got, "$SLURM_NODEID") {
			t.Errorf("expected runtime-only var to be unchanged, got: %s", got)
		}
	})

	t.Run("empty_body", func(t *testing.T) {
		got := SubstituteEnvVars("", "slurm", "pbs")
		if got != "" {
			t.Errorf("expected empty string, got: %q", got)
		}
	})

	t.Run("same_scheduler", func(t *testing.T) {
		body := "echo $SLURM_JOB_ID"
		got := SubstituteEnvVars(body, "slurm", "slurm")
		if got != body {
			t.Errorf("same scheduler should return unchanged body, got: %s", got)
		}
	})

	t.Run("pbs_to_slurm", func(t *testing.T) {
		body := "echo $PBS_JOBID $PBS_JOBNAME"
		got := SubstituteEnvVars(body, "pbs", "slurm")
		if !strings.Contains(got, "$SLURM_JOB_ID") {
			t.Errorf("expected $SLURM_JOB_ID in output, got: %s", got)
		}
		if !strings.Contains(got, "$SLURM_JOB_NAME") {
			t.Errorf("expected $SLURM_JOB_NAME in output, got: %s", got)
		}
	})

	t.Run("multiple_vars_in_line", func(t *testing.T) {
		body := "echo $SLURM_JOB_ID $SLURM_JOB_NAME $SLURM_SUBMIT_DIR"
		got := SubstituteEnvVars(body, "slurm", "pbs")
		if !strings.Contains(got, "$PBS_JOBID") {
			t.Errorf("expected $PBS_JOBID, got: %s", got)
		}
		if !strings.Contains(got, "$PBS_JOBNAME") {
			t.Errorf("expected $PBS_JOBNAME, got: %s", got)
		}
		if !strings.Contains(got, "$PBS_O_WORKDIR") {
			t.Errorf("expected $PBS_O_WORKDIR, got: %s", got)
		}
	})
}
