"""Tests for the pure-Python envvar cross-reference query API."""

import pytest

from hpcparser import envvar
from hpcparser.envvar import (
    SLURM,
    PBS,
    LSF,
    GRIDENGINE,
    HTCONDOR,
    LOADLEVELER,
    ALL_SCHEDULERS,
    VARIABLE_TABLE,
    lookup_variable,
    classify_variable,
    translate_filename_pattern,
    list_variables,
)


# ---------------------------------------------------------------------------
# lookup_variable
# ---------------------------------------------------------------------------


class TestLookupVariable:
    def test_slurm_to_pbs(self):
        result = lookup_variable("SLURM_JOB_ID", source=SLURM, target=PBS)
        assert result == "PBS_JOBID"

    def test_pbs_to_slurm(self):
        result = lookup_variable("PBS_JOBID", source=PBS, target=SLURM)
        assert result == "SLURM_JOB_ID"

    def test_slurm_to_lsf(self):
        result = lookup_variable("SLURM_JOB_NAME", source=SLURM, target=LSF)
        assert result == "LSB_JOBNAME"

    def test_no_equivalent(self):
        # SLURM_JOB_QOS is Slurm-only; no PBS equivalent.
        result = lookup_variable("SLURM_JOB_QOS", source=SLURM, target=PBS)
        assert result is None

    def test_auto_detect_source(self):
        # No source given -- should auto-detect SLURM_JOB_ID as Slurm.
        result = lookup_variable("SLURM_JOB_ID", target=PBS)
        assert result == "PBS_JOBID"

    def test_auto_detect_pbs(self):
        result = lookup_variable("PBS_QUEUE", target=SLURM)
        assert result == "SLURM_JOB_PARTITION"

    def test_unknown_variable(self):
        result = lookup_variable("TOTALLY_UNKNOWN_VAR", source=SLURM, target=PBS)
        assert result is None

    def test_unknown_scheduler(self):
        result = lookup_variable("SLURM_JOB_ID", source="nonexistent", target=PBS)
        assert result is None

    def test_gridengine_to_slurm(self):
        result = lookup_variable("JOB_ID", source=GRIDENGINE, target=SLURM)
        assert result == "SLURM_JOB_ID"

    def test_htcondor_to_slurm(self):
        result = lookup_variable("_CONDOR_JOB_ID", source=HTCONDOR, target=SLURM)
        assert result == "SLURM_JOB_ID"

    def test_loadleveler_to_pbs(self):
        result = lookup_variable("LOADL_STEP_ID", source=LOADLEVELER, target=PBS)
        assert result == "PBS_JOBID"


# ---------------------------------------------------------------------------
# classify_variable
# ---------------------------------------------------------------------------


class TestClassifyVariable:
    def test_classify_runtime(self):
        result = classify_variable("SLURM_JOB_ID", scheduler=SLURM)
        assert result == ("job_id", "runtime")

    def test_classify_derivable(self):
        result = classify_variable("SLURM_JOB_NAME", scheduler=SLURM)
        assert result == ("job_name", "derivable")

    def test_classify_unknown(self):
        result = classify_variable("UNKNOWN_VAR", scheduler=SLURM)
        assert result is None

    def test_classify_auto_detect(self):
        result = classify_variable("PBS_JOBID")
        assert result == ("job_id", "runtime")

    def test_classify_pbs_derivable(self):
        result = classify_variable("PBS_NUM_PPN", scheduler=PBS)
        assert result == ("pbs_num_ppn", "derivable")

    def test_classify_gridengine(self):
        result = classify_variable("NSLOTS", scheduler=GRIDENGINE)
        assert result == ("ntasks", "derivable")


# ---------------------------------------------------------------------------
# translate_filename_pattern
# ---------------------------------------------------------------------------


class TestTranslateFilenamePattern:
    def test_slurm_to_pbs(self):
        result = translate_filename_pattern("output_%j_%a.log", source=SLURM, target=PBS)
        assert result == "output_$PBS_JOBID_$PBS_ARRAY_INDEX.log"

    def test_pbs_to_slurm(self):
        result = translate_filename_pattern("out_$PBS_JOBID.log", source=PBS, target=SLURM)
        assert result == "out_%j.log"

    def test_slurm_to_lsf(self):
        result = translate_filename_pattern("result_%j_%a.txt", source=SLURM, target=LSF)
        assert result == "result_%J_%I.txt"

    def test_no_tokens(self):
        result = translate_filename_pattern("plain_output.log", source=SLURM, target=PBS)
        assert result == "plain_output.log"

    def test_no_equivalent_token_left_unchanged(self):
        # %x (job_name) is Slurm-only, no PBS equivalent.
        result = translate_filename_pattern("out_%x_%j.log", source=SLURM, target=PBS)
        assert result == "out_%x_$PBS_JOBID.log"

    def test_slurm_to_gridengine(self):
        result = translate_filename_pattern("out_%j_%a", source=SLURM, target=GRIDENGINE)
        assert result == "out_$JOB_ID_$SGE_TASK_ID"

    def test_slurm_hostname_to_htcondor(self):
        result = translate_filename_pattern("log_%N.txt", source=SLURM, target=HTCONDOR)
        assert result == "log_$(Node).txt"

    def test_longest_match_first(self):
        # Ensure $PBS_ARRAY_INDEX is matched before $PBS_ARRAY (which isn't a token).
        result = translate_filename_pattern("$PBS_ARRAY_INDEX", source=PBS, target=SLURM)
        assert result == "%a"


# ---------------------------------------------------------------------------
# list_variables
# ---------------------------------------------------------------------------


class TestListVariables:
    def test_list_all(self):
        result = list_variables()
        assert len(result) == 34
        canonicals = {e["canonical"] for e in result}
        assert "job_id" in canonicals
        assert "job_name" in canonicals

    def test_list_slurm(self):
        result = list_variables(scheduler=SLURM)
        assert len(result) > 10
        var_names = {e["var_name"] for e in result}
        assert "SLURM_JOB_ID" in var_names
        assert "SLURM_JOB_NAME" in var_names
        # Ensure entries have expected keys.
        for entry in result:
            assert "var_name" in entry
            assert "canonical" in entry
            assert "class" in entry

    def test_list_pbs(self):
        result = list_variables(scheduler=PBS)
        var_names = {e["var_name"] for e in result}
        assert "PBS_JOBID" in var_names
        assert "PBS_QUEUE" in var_names

    def test_list_unknown_scheduler(self):
        result = list_variables(scheduler="nonexistent")
        assert result == []


# ---------------------------------------------------------------------------
# Table consistency
# ---------------------------------------------------------------------------


class TestTableConsistency:
    def test_entry_count(self):
        """Table has exactly 34 entries matching Go globalEntries."""
        assert len(VARIABLE_TABLE) == 34

    def test_all_schedulers_represented(self):
        """Every scheduler has at least one variable in the table."""
        schedulers_found = set()
        for entry in VARIABLE_TABLE:
            for sid in entry["names"]:
                schedulers_found.add(sid)
        for sid in ALL_SCHEDULERS:
            assert sid in schedulers_found, f"Scheduler {sid} not in table"

    def test_class_values(self):
        """All class values are 'derivable' or 'runtime'."""
        for entry in VARIABLE_TABLE:
            assert entry["class"] in ("derivable", "runtime"), (
                f"{entry['canonical']} has invalid class: {entry['class']}"
            )

    def test_derivable_has_from(self):
        """Derivable entries have a non-empty derivable_from field."""
        for entry in VARIABLE_TABLE:
            if entry["class"] == "derivable":
                assert entry["derivable_from"], (
                    f"{entry['canonical']} is derivable but has no derivable_from"
                )

    def test_unique_canonical_names(self):
        """All canonical names are unique."""
        canonicals = [e["canonical"] for e in VARIABLE_TABLE]
        assert len(canonicals) == len(set(canonicals))

    def test_index_integrity(self):
        """Module-level indexes cover all entries."""
        from hpcparser.envvar import _by_canonical, _by_scheduler_var

        assert len(_by_canonical) == 34
        # Total indexed vars may be less than total names because
        # duplicate var names across entries (e.g., _CONDOR_MACHINE_AD
        # appears in both 'nodelist' and 'condor_machine_ad') are
        # overwritten -- same behavior as Go's map-based index.
        total_vars = sum(len(m) for m in _by_scheduler_var.values())
        total_unique_names = len({
            (sid, name)
            for e in VARIABLE_TABLE
            for sid, name in e["names"].items()
        })
        assert total_vars == total_unique_names
