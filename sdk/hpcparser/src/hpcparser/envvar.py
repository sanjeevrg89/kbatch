"""Pure-Python environment variable cross-reference table and query API.

Mirrors the Go envvar package (pkg/hpcparser/envvar/tables.go and patterns.go)
so Python users can query variable equivalences without calling the Go binary.

Example usage:
    >>> from hpcparser import envvar
    >>> envvar.lookup_variable("SLURM_JOB_ID", target="pbs")
    'PBS_JOBID'
    >>> envvar.classify_variable("SLURM_JOB_NAME")
    ('job_name', 'derivable')
    >>> envvar.translate_filename_pattern("output_%j_%a.log", source="slurm", target="pbs")
    'output_$PBS_JOBID_$PBS_ARRAY_INDEX.log'
"""

from __future__ import annotations

import re
from typing import Dict, List, Optional, Tuple

# ---------------------------------------------------------------------------
# Scheduler ID constants
# ---------------------------------------------------------------------------
SLURM = "slurm"
PBS = "pbs"
LSF = "lsf"
GRIDENGINE = "gridengine"
HTCONDOR = "htcondor"
LOADLEVELER = "loadleveler"

ALL_SCHEDULERS = [SLURM, PBS, LSF, GRIDENGINE, HTCONDOR, LOADLEVELER]

# ---------------------------------------------------------------------------
# Variable table -- mirrors Go globalEntries exactly (34 entries)
# ---------------------------------------------------------------------------
VARIABLE_TABLE: List[Dict] = [
    # --- Job identification ---
    {
        "canonical": "job_id",
        "names": {
            SLURM: "SLURM_JOB_ID", PBS: "PBS_JOBID",
            LSF: "LSB_JOBID", GRIDENGINE: "JOB_ID",
            HTCONDOR: "_CONDOR_JOB_ID", LOADLEVELER: "LOADL_STEP_ID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Unique job identifier assigned by the scheduler",
    },
    {
        "canonical": "job_name",
        "names": {
            SLURM: "SLURM_JOB_NAME", PBS: "PBS_JOBNAME",
            LSF: "LSB_JOBNAME", GRIDENGINE: "JOB_NAME",
            LOADLEVELER: "LOADL_JOB_NAME",
        },
        "class": "derivable",
        "derivable_from": "JobName",
        "description": "User-assigned name for the job",
    },
    {
        "canonical": "queue",
        "names": {
            SLURM: "SLURM_JOB_PARTITION", PBS: "PBS_QUEUE",
            LSF: "LSB_QUEUE", GRIDENGINE: "QUEUE",
            LOADLEVELER: "LOADL_CLASS",
        },
        "class": "derivable",
        "derivable_from": "Queue",
        "description": "Queue or partition the job is running in",
    },
    {
        "canonical": "account",
        "names": {
            SLURM: "SLURM_JOB_ACCOUNT", PBS: "PBS_ACCOUNT",
            LSF: "LSB_PROJECT",
        },
        "class": "derivable",
        "derivable_from": "Account",
        "description": "Billing or accounting group for the job",
    },
    {
        "canonical": "qos",
        "names": {
            SLURM: "SLURM_JOB_QOS",
        },
        "class": "derivable",
        "derivable_from": "QoS",
        "description": "Quality-of-service level for the job",
    },

    # --- Resource allocation ---
    {
        "canonical": "node_count",
        "names": {
            SLURM: "SLURM_JOB_NUM_NODES", PBS: "PBS_NUM_NODES",
            GRIDENGINE: "NHOSTS",
        },
        "class": "derivable",
        "derivable_from": "Resources.NodeCount",
        "description": "Number of nodes allocated to the job",
    },
    {
        "canonical": "ntasks",
        "names": {
            SLURM: "SLURM_NTASKS", LSF: "LSB_DJOB_NUMPROC",
            GRIDENGINE: "NSLOTS", LOADLEVELER: "LOADL_TOTAL_TASKS",
        },
        "class": "derivable",
        "derivable_from": "Resources.CpuCount",
        "description": "Total number of tasks (processes) for the job",
    },
    {
        "canonical": "cpus_per_task",
        "names": {
            SLURM: "SLURM_CPUS_PER_TASK",
        },
        "class": "derivable",
        "derivable_from": "Resources.CpuCount",
        "description": "Number of CPUs allocated per task",
    },
    {
        "canonical": "cpus_on_node",
        "names": {
            SLURM: "SLURM_CPUS_ON_NODE",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Number of CPUs available on the allocated node",
    },
    {
        "canonical": "mem_per_node",
        "names": {
            SLURM: "SLURM_MEM_PER_NODE",
        },
        "class": "derivable",
        "derivable_from": "Resources.Memory",
        "description": "Memory per node in megabytes",
    },
    {
        "canonical": "mem_per_cpu",
        "names": {
            SLURM: "SLURM_MEM_PER_CPU",
        },
        "class": "derivable",
        "derivable_from": "Resources.Memory",
        "description": "Memory per CPU in megabytes",
    },
    {
        "canonical": "tasks_per_node",
        "names": {
            SLURM: "SLURM_TASKS_PER_NODE",
        },
        "class": "derivable",
        "derivable_from": "Resources.TasksPerNode",
        "description": "Number of tasks per node",
    },

    # --- GPU variables ---
    {
        "canonical": "gpus",
        "names": {
            SLURM: "SLURM_GPUS",
        },
        "class": "derivable",
        "derivable_from": "Resources.GpuCount",
        "description": "Total number of GPUs allocated",
    },
    {
        "canonical": "gpus_per_node",
        "names": {
            SLURM: "SLURM_GPUS_PER_NODE",
        },
        "class": "derivable",
        "derivable_from": "Resources.GpuCount",
        "description": "Number of GPUs per node",
    },
    {
        "canonical": "gpus_per_task",
        "names": {
            SLURM: "SLURM_GPUS_PER_TASK",
        },
        "class": "derivable",
        "derivable_from": "Resources.GpuCount",
        "description": "Number of GPUs per task",
    },
    {
        "canonical": "gpus_on_node",
        "names": {
            SLURM: "SLURM_GPUS_ON_NODE",
            HTCONDOR: "CUDA_VISIBLE_DEVICES",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "GPU device IDs visible on the allocated node",
    },

    # --- Array job variables ---
    {
        "canonical": "array_job_id",
        "names": {
            SLURM: "SLURM_ARRAY_JOB_ID", PBS: "PBS_ARRAY_ID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Job ID of the array job (parent)",
    },
    {
        "canonical": "array_task_id",
        "names": {
            SLURM: "SLURM_ARRAY_TASK_ID", PBS: "PBS_ARRAY_INDEX",
            LSF: "LSB_JOBINDEX", GRIDENGINE: "SGE_TASK_ID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Array task index for the current sub-job",
    },

    # --- Paths and directories ---
    {
        "canonical": "submit_dir",
        "names": {
            SLURM: "SLURM_SUBMIT_DIR", PBS: "PBS_O_WORKDIR",
            LSF: "LS_SUBCWD", GRIDENGINE: "SGE_O_WORKDIR",
            HTCONDOR: "_CONDOR_JOB_IWD",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Directory from which the job was submitted",
    },
    {
        "canonical": "tmpdir",
        "names": {
            SLURM: "SLURM_TMPDIR",
            HTCONDOR: "_CONDOR_SCRATCH_DIR",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Temporary directory on the compute node",
    },

    # --- Node and process identification ---
    {
        "canonical": "nodelist",
        "names": {
            SLURM: "SLURM_JOB_NODELIST", PBS: "PBS_NODEFILE",
            LSF: "LSB_HOSTS", GRIDENGINE: "PE_HOSTFILE",
            HTCONDOR: "_CONDOR_MACHINE_AD", LOADLEVELER: "LOADL_HOSTFILE",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "List of nodes or path to nodefile allocated to the job",
    },
    {
        "canonical": "node_id",
        "names": {
            SLURM: "SLURM_NODEID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Index of the current node in the allocation (0-based)",
    },
    {
        "canonical": "proc_id",
        "names": {
            SLURM: "SLURM_PROCID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Global process rank (MPI rank) for the task",
    },
    {
        "canonical": "local_id",
        "names": {
            SLURM: "SLURM_LOCALID",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Node-local process ID (0-based within the node)",
    },

    # --- Output file variables ---
    {
        "canonical": "output_file",
        "names": {
            PBS: "PBS_STDOUT", LSF: "LSB_OUTPUTFILE",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Path to the standard output file",
    },
    {
        "canonical": "error_file",
        "names": {
            PBS: "PBS_STDERR", LSF: "LSB_ERRORFILE",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Path to the standard error file",
    },

    # --- PBS-specific extras ---
    {
        "canonical": "pbs_environment",
        "names": {
            PBS: "PBS_ENVIRONMENT",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "PBS batch or interactive environment indicator",
    },
    {
        "canonical": "pbs_num_ppn",
        "names": {
            PBS: "PBS_NUM_PPN",
        },
        "class": "derivable",
        "derivable_from": "Resources.TasksPerNode",
        "description": "Number of processes per node (PBS)",
    },

    # --- LSF-specific extras ---
    {
        "canonical": "lsf_exec_hosts",
        "names": {
            LSF: "LSB_MCPU_HOSTS",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Multi-CPU host list with slot counts (LSF)",
    },

    # --- Grid Engine extras ---
    {
        "canonical": "ge_parallel_env",
        "names": {
            GRIDENGINE: "PE",
        },
        "class": "derivable",
        "derivable_from": "Extensions.parallel_environment",
        "description": "Parallel environment name (Grid Engine)",
    },
    {
        "canonical": "ge_request",
        "names": {
            GRIDENGINE: "REQUEST",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Request name (Grid Engine)",
    },

    # --- HTCondor extras ---
    {
        "canonical": "condor_job_ad",
        "names": {
            HTCONDOR: "_CONDOR_JOB_AD",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Path to the job's ClassAd file (HTCondor)",
    },
    {
        "canonical": "condor_machine_ad",
        "names": {
            HTCONDOR: "_CONDOR_MACHINE_AD",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "Path to the machine's ClassAd file (HTCondor)",
    },

    # --- LoadLeveler extras ---
    {
        "canonical": "loadl_processor_list",
        "names": {
            LOADLEVELER: "LOADL_PROCESSOR_LIST",
        },
        "class": "runtime",
        "derivable_from": "",
        "description": "List of allocated processors (LoadLeveler)",
    },
]

# ---------------------------------------------------------------------------
# Filename token table -- mirrors Go FilenameTokenTable (7 entries)
# ---------------------------------------------------------------------------
FILENAME_TOKEN_TABLE: List[Dict] = [
    {
        "canonical": "job_id",
        "tokens": {SLURM: "%j", PBS: "$PBS_JOBID", LSF: "%J", GRIDENGINE: "$JOB_ID", HTCONDOR: "$(ClusterId)", LOADLEVELER: "$(jobid)"},
        "description": "Job identifier in output filename",
    },
    {
        "canonical": "array_job_id",
        "tokens": {SLURM: "%A"},
        "description": "Array parent job ID in output filename (Slurm only)",
    },
    {
        "canonical": "array_index",
        "tokens": {SLURM: "%a", PBS: "$PBS_ARRAY_INDEX", LSF: "%I", GRIDENGINE: "$SGE_TASK_ID", HTCONDOR: "$(ProcId)", LOADLEVELER: "$(stepid)"},
        "description": "Array task index in output filename",
    },
    {
        "canonical": "job_name",
        "tokens": {SLURM: "%x"},
        "description": "Job name in output filename (Slurm only)",
    },
    {
        "canonical": "user_name",
        "tokens": {SLURM: "%u"},
        "description": "User name in output filename (Slurm only)",
    },
    {
        "canonical": "hostname",
        "tokens": {SLURM: "%N", HTCONDOR: "$(Node)", LOADLEVELER: "$(hostname)"},
        "description": "Node hostname in output filename",
    },
    {
        "canonical": "task_id",
        "tokens": {SLURM: "%t"},
        "description": "Task ID in output filename (Slurm only)",
    },
]

# ---------------------------------------------------------------------------
# Index construction (built at module load time for O(1) lookup)
# ---------------------------------------------------------------------------
_by_canonical: Dict[str, Dict] = {}
_by_scheduler_var: Dict[str, Dict[str, Dict]] = {}

for _entry in VARIABLE_TABLE:
    _by_canonical[_entry["canonical"]] = _entry
    for _sid, _varname in _entry["names"].items():
        if _varname:
            if _sid not in _by_scheduler_var:
                _by_scheduler_var[_sid] = {}
            _by_scheduler_var[_sid][_varname] = _entry

# Clean up module-level loop variables
del _entry, _sid, _varname


# ---------------------------------------------------------------------------
# Public API
# ---------------------------------------------------------------------------


def lookup_variable(
    var_name: str,
    source: str = "",
    target: str = "",
) -> Optional[str]:
    """Look up the equivalent variable name in a target scheduler.

    If *source* is given, resolves *var_name* within that scheduler first.
    If *source* is empty, auto-detects by searching all schedulers.

    Returns the target scheduler's equivalent variable name, or ``None``
    if no mapping exists.

    Args:
        var_name: Variable name to look up (e.g., "SLURM_JOB_ID").
        source: Source scheduler ID. Empty string to auto-detect.
        target: Target scheduler ID. Required for cross-reference.

    Returns:
        Equivalent variable name in target scheduler, or None.
    """
    entry = _resolve_entry(var_name, source)
    if entry is None:
        return None
    return entry["names"].get(target) or None


def classify_variable(
    var_name: str,
    scheduler: str = "",
) -> Optional[Tuple[str, str]]:
    """Return the canonical name and classification for a variable.

    Args:
        var_name: Variable name to classify (e.g., "SLURM_JOB_NAME").
        scheduler: Scheduler ID to scope the lookup. Empty to auto-detect.

    Returns:
        Tuple of (canonical_name, class) where class is "derivable" or
        "runtime", or None if the variable is unknown.
    """
    entry = _resolve_entry(var_name, scheduler)
    if entry is None:
        return None
    return (entry["canonical"], entry["class"])


def translate_filename_pattern(
    pattern: str,
    source: str,
    target: str,
) -> str:
    """Translate filename pattern tokens from source to target scheduler.

    Mirrors Go ``TranslateFilenamePattern``. Uses single-pass regex
    replacement with longest-match-first ordering.

    Args:
        pattern: Filename pattern string (e.g., "output_%j_%a.log").
        source: Source scheduler ID.
        target: Target scheduler ID.

    Returns:
        Pattern with tokens replaced for the target scheduler.
        Tokens with no equivalent in the target are left unchanged.
    """
    replacements: Dict[str, str] = {}
    for ft in FILENAME_TOKEN_TABLE:
        src_tok = ft["tokens"].get(source, "")
        if not src_tok:
            continue
        dst_tok = ft["tokens"].get(target, "")
        if not dst_tok:
            continue
        replacements[src_tok] = dst_tok

    if not replacements:
        return pattern

    # Sort by length descending for longest-match-first.
    tokens_sorted = sorted(replacements.keys(), key=len, reverse=True)
    escaped = [re.escape(tok) for tok in tokens_sorted]
    regex = re.compile("|".join(escaped))

    return regex.sub(lambda m: replacements.get(m.group(0), m.group(0)), pattern)


def list_variables(scheduler: str = "") -> List[Dict]:
    """List known environment variables.

    If *scheduler* is given, returns entries that have a mapping for that
    scheduler (each dict includes "var_name" for the scheduler-specific name).
    If empty, returns all canonical entries.

    Args:
        scheduler: Scheduler ID to filter by, or empty for all.

    Returns:
        List of variable entry dicts.
    """
    if scheduler:
        result = []
        sched_map = _by_scheduler_var.get(scheduler)
        if not sched_map:
            return result
        for var_name, entry in sched_map.items():
            result.append({
                "var_name": var_name,
                "canonical": entry["canonical"],
                "class": entry["class"],
                "description": entry["description"],
            })
        return result
    return list(VARIABLE_TABLE)


# ---------------------------------------------------------------------------
# Internal helpers
# ---------------------------------------------------------------------------


def _resolve_entry(var_name: str, scheduler: str) -> Optional[Dict]:
    """Find the table entry for a variable, optionally scoped to a scheduler."""
    if scheduler:
        sched_map = _by_scheduler_var.get(scheduler)
        if not sched_map:
            return None
        return sched_map.get(var_name)

    # Auto-detect: try all schedulers.
    for sched_map in _by_scheduler_var.values():
        entry = sched_map.get(var_name)
        if entry is not None:
            return entry
    return None
