package envvar

// SchedulerID identifies an HPC job scheduler.
type SchedulerID string

const (
	Slurm       SchedulerID = "slurm"
	PBS         SchedulerID = "pbs"
	LSF         SchedulerID = "lsf"
	GridEngine  SchedulerID = "gridengine"
	HTCondor    SchedulerID = "htcondor"
	LoadLeveler SchedulerID = "loadleveler"
	Symphony    SchedulerID = "symphony"
	Flux        SchedulerID = "flux"
)

// VarClass indicates whether a variable's value can be derived from
// parsed JobSpec fields or requires live scheduler runtime state.
type VarClass int

const (
	// Derivable means the value can be computed from JobSpec fields
	// (e.g., SLURM_JOB_NAME from JobSpec.JobName).
	Derivable VarClass = iota

	// RuntimeOnly means the value is assigned by the scheduler at
	// execution time and cannot be determined from the job script alone.
	RuntimeOnly
)

// String returns "derivable" or "runtime" for the variable class.
func (c VarClass) String() string {
	if c == Derivable {
		return "derivable"
	}
	return "runtime"
}

// EnvVarEntry is one row in the cross-reference table, mapping a single
// concept (e.g., "job_id") across all schedulers.
type EnvVarEntry struct {
	// Canonical is the scheduler-neutral name (e.g., "job_id").
	Canonical string

	// Names maps each scheduler to its variable name for this concept.
	// Missing keys mean the scheduler has no equivalent.
	Names map[SchedulerID]string

	// Class indicates whether the variable is derivable from JobSpec.
	Class VarClass

	// DerivableFrom is the JobSpec field path when Class == Derivable
	// (e.g., "JobName"). Empty when runtime-only.
	DerivableFrom string

	// Description is a human-readable explanation of the variable.
	Description string
}

// VarTable is an indexed cross-reference table for environment variables.
// It provides O(1) lookup by canonical name or by scheduler:varname.
type VarTable struct {
	entries        []EnvVarEntry
	byCanonical    map[string]*EnvVarEntry
	bySchedulerVar map[SchedulerID]map[string]*EnvVarEntry
}

// NewVarTable builds an indexed table from a slice of entries.
func NewVarTable(entries []EnvVarEntry) *VarTable {
	t := &VarTable{
		entries:        make([]EnvVarEntry, len(entries)),
		byCanonical:    make(map[string]*EnvVarEntry, len(entries)),
		bySchedulerVar: make(map[SchedulerID]map[string]*EnvVarEntry),
	}
	copy(t.entries, entries)
	for i := range t.entries {
		e := &t.entries[i]
		t.byCanonical[e.Canonical] = e
		for sid, name := range e.Names {
			if name == "" {
				continue
			}
			if t.bySchedulerVar[sid] == nil {
				t.bySchedulerVar[sid] = make(map[string]*EnvVarEntry)
			}
			t.bySchedulerVar[sid][name] = e
		}
	}
	return t
}

// Lookup finds the entry for a variable from a specific scheduler.
func (t *VarTable) Lookup(sid SchedulerID, varName string) (*EnvVarEntry, bool) {
	m, ok := t.bySchedulerVar[sid]
	if !ok {
		return nil, false
	}
	e, ok := m[varName]
	return e, ok
}

// LookupCanonical finds the entry by its canonical name.
func (t *VarTable) LookupCanonical(canonical string) (*EnvVarEntry, bool) {
	e, ok := t.byCanonical[canonical]
	return e, ok
}

// Entries returns all entries in the table.
func (t *VarTable) Entries() []EnvVarEntry {
	return t.entries
}

// Len returns the number of entries in the table.
func (t *VarTable) Len() int {
	return len(t.entries)
}

// GlobalTable is the package-level cross-reference table covering all
// known scheduler environment variables. It is initialized at package
// load time and safe for concurrent read access.
var GlobalTable = NewVarTable(globalEntries)

// globalEntries is the exhaustive cross-reference data for all 6 schedulers.
var globalEntries = []EnvVarEntry{
	// --- Job identification ---
	{
		Canonical: "job_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_ID", PBS: "PBS_JOBID",
			LSF: "LSB_JOBID", GridEngine: "JOB_ID",
			HTCondor: "_CONDOR_JOB_ID", LoadLeveler: "LOADL_STEP_ID",
		},
		Class:       RuntimeOnly,
		Description: "Unique job identifier assigned by the scheduler",
	},
	{
		Canonical: "job_name",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_NAME", PBS: "PBS_JOBNAME",
			LSF: "LSB_JOBNAME", GridEngine: "JOB_NAME",
			LoadLeveler: "LOADL_JOB_NAME",
		},
		Class:         Derivable,
		DerivableFrom: "JobName",
		Description:   "User-assigned name for the job",
	},
	{
		Canonical: "queue",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_PARTITION", PBS: "PBS_QUEUE",
			LSF: "LSB_QUEUE", GridEngine: "QUEUE",
			LoadLeveler: "LOADL_CLASS",
		},
		Class:         Derivable,
		DerivableFrom: "Queue",
		Description:   "Queue or partition the job is running in",
	},
	{
		Canonical: "account",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_ACCOUNT", PBS: "PBS_ACCOUNT",
			LSF: "LSB_PROJECT",
		},
		Class:         Derivable,
		DerivableFrom: "Account",
		Description:   "Billing or accounting group for the job",
	},
	{
		Canonical: "qos",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_QOS",
		},
		Class:         Derivable,
		DerivableFrom: "QoS",
		Description:   "Quality-of-service level for the job",
	},

	// --- Resource allocation ---
	{
		Canonical: "node_count",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_NUM_NODES", PBS: "PBS_NUM_NODES",
			GridEngine: "NHOSTS",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.NodeCount",
		Description:   "Number of nodes allocated to the job",
	},
	{
		Canonical: "ntasks",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_NTASKS", LSF: "LSB_DJOB_NUMPROC",
			GridEngine: "NSLOTS", LoadLeveler: "LOADL_TOTAL_TASKS",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.CpuCount",
		Description:   "Total number of tasks (processes) for the job",
	},
	{
		Canonical: "cpus_per_task",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_CPUS_PER_TASK",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.CpuCount",
		Description:   "Number of CPUs allocated per task",
	},
	{
		Canonical: "cpus_on_node",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_CPUS_ON_NODE",
		},
		Class:       RuntimeOnly,
		Description: "Number of CPUs available on the allocated node",
	},
	{
		Canonical: "mem_per_node",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_MEM_PER_NODE",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.Memory",
		Description:   "Memory per node in megabytes",
	},
	{
		Canonical: "mem_per_cpu",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_MEM_PER_CPU",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.Memory",
		Description:   "Memory per CPU in megabytes",
	},
	{
		Canonical: "tasks_per_node",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_TASKS_PER_NODE",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.TasksPerNode",
		Description:   "Number of tasks per node",
	},

	// --- GPU variables ---
	{
		Canonical: "gpus",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_GPUS",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.GpuCount",
		Description:   "Total number of GPUs allocated",
	},
	{
		Canonical: "gpus_per_node",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_GPUS_PER_NODE",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.GpuCount",
		Description:   "Number of GPUs per node",
	},
	{
		Canonical: "gpus_per_task",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_GPUS_PER_TASK",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.GpuCount",
		Description:   "Number of GPUs per task",
	},
	{
		Canonical: "gpus_on_node",
		Names: map[SchedulerID]string{
			Slurm:    "SLURM_GPUS_ON_NODE",
			HTCondor: "CUDA_VISIBLE_DEVICES",
		},
		Class:       RuntimeOnly,
		Description: "GPU device IDs visible on the allocated node",
	},

	// --- Array job variables ---
	{
		Canonical: "array_job_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_ARRAY_JOB_ID", PBS: "PBS_ARRAY_ID",
		},
		Class:       RuntimeOnly,
		Description: "Job ID of the array job (parent)",
	},
	{
		Canonical: "array_task_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_ARRAY_TASK_ID", PBS: "PBS_ARRAY_INDEX",
			LSF: "LSB_JOBINDEX", GridEngine: "SGE_TASK_ID",
			HTCondor: "_CONDOR_PROCID",
		},
		Class:       RuntimeOnly,
		Description: "Array task index for the current sub-job. Covered by all six schedulers (HTCondor exposes $(Process) in submit files, _CONDOR_PROCID at runtime; LoadLeveler uses step index).",
	},
	{
		Canonical: "array_task_first",
		Names: map[SchedulerID]string{
			Slurm:      "SLURM_ARRAY_TASK_MIN",
			GridEngine: "SGE_TASK_FIRST",
		},
		Class:       RuntimeOnly,
		Description: "First index in the array job range. PBS and LSF do not expose this as a separate variable; derive from the array spec.",
	},
	{
		Canonical: "array_task_last",
		Names: map[SchedulerID]string{
			Slurm:      "SLURM_ARRAY_TASK_MAX",
			GridEngine: "SGE_TASK_LAST",
		},
		Class:       RuntimeOnly,
		Description: "Last index in the array job range. PBS and LSF do not expose this as a separate variable; derive from the array spec.",
	},
	{
		Canonical: "array_task_step",
		Names: map[SchedulerID]string{
			Slurm:      "SLURM_ARRAY_TASK_STEP",
			GridEngine: "SGE_TASK_STEPSIZE",
		},
		Class:       RuntimeOnly,
		Description: "Step size between array task indices. PBS, LSF, HTCondor, and LoadLeveler do not expose this; derive from the array spec.",
	},
	{
		Canonical: "array_task_count",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_ARRAY_TASK_COUNT",
		},
		Class:       RuntimeOnly,
		Description: "Total number of tasks in the array job. Most schedulers do not expose this directly; compute from range and step.",
	},

	// --- Paths and directories ---
	{
		Canonical: "submit_dir",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_SUBMIT_DIR", PBS: "PBS_O_WORKDIR",
			LSF: "LS_SUBCWD", GridEngine: "SGE_O_WORKDIR",
			HTCondor: "_CONDOR_JOB_IWD",
		},
		Class:       RuntimeOnly,
		Description: "Directory from which the job was submitted",
	},
	{
		Canonical: "tmpdir",
		Names: map[SchedulerID]string{
			Slurm:    "SLURM_TMPDIR",
			HTCondor: "_CONDOR_SCRATCH_DIR",
		},
		Class:       RuntimeOnly,
		Description: "Temporary directory on the compute node",
	},

	// --- Node and process identification ---
	{
		Canonical: "nodelist",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_JOB_NODELIST", PBS: "PBS_NODEFILE",
			LSF: "LSB_HOSTS", GridEngine: "PE_HOSTFILE",
			HTCondor: "_CONDOR_MACHINE_AD", LoadLeveler: "LOADL_HOSTFILE",
		},
		Class:       RuntimeOnly,
		Description: "List of nodes or path to nodefile allocated to the job",
	},
	{
		Canonical: "node_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_NODEID",
		},
		Class:       RuntimeOnly,
		Description: "Index of the current node in the allocation (0-based)",
	},
	{
		Canonical: "proc_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_PROCID",
		},
		Class:       RuntimeOnly,
		Description: "Global process rank (MPI rank) for the task",
	},
	{
		Canonical: "local_id",
		Names: map[SchedulerID]string{
			Slurm: "SLURM_LOCALID",
		},
		Class:       RuntimeOnly,
		Description: "Node-local process ID (0-based within the node)",
	},

	// --- Output file variables ---
	{
		Canonical: "output_file",
		Names: map[SchedulerID]string{
			PBS: "PBS_STDOUT", LSF: "LSB_OUTPUTFILE",
		},
		Class:       RuntimeOnly,
		Description: "Path to the standard output file",
	},
	{
		Canonical: "error_file",
		Names: map[SchedulerID]string{
			PBS: "PBS_STDERR", LSF: "LSB_ERRORFILE",
		},
		Class:       RuntimeOnly,
		Description: "Path to the standard error file",
	},

	// --- PBS-specific extras ---
	{
		Canonical: "pbs_environment",
		Names: map[SchedulerID]string{
			PBS: "PBS_ENVIRONMENT",
		},
		Class:       RuntimeOnly,
		Description: "PBS batch or interactive environment indicator",
	},
	{
		Canonical: "pbs_num_ppn",
		Names: map[SchedulerID]string{
			PBS: "PBS_NUM_PPN",
		},
		Class:         Derivable,
		DerivableFrom: "Resources.TasksPerNode",
		Description:   "Number of processes per node (PBS)",
	},

	// --- LSF-specific extras ---
	{
		Canonical: "lsf_exec_hosts",
		Names: map[SchedulerID]string{
			LSF: "LSB_MCPU_HOSTS",
		},
		Class:       RuntimeOnly,
		Description: "Multi-CPU host list with slot counts (LSF)",
	},

	// --- Grid Engine extras ---
	{
		Canonical: "ge_parallel_env",
		Names: map[SchedulerID]string{
			GridEngine: "PE",
		},
		Class:         Derivable,
		DerivableFrom: "Extensions.parallel_environment",
		Description:   "Parallel environment name (Grid Engine)",
	},
	{
		Canonical: "ge_request",
		Names: map[SchedulerID]string{
			GridEngine: "REQUEST",
		},
		Class:       RuntimeOnly,
		Description: "Request name (Grid Engine)",
	},

	// --- HTCondor extras ---
	{
		Canonical: "condor_job_ad",
		Names: map[SchedulerID]string{
			HTCondor: "_CONDOR_JOB_AD",
		},
		Class:       RuntimeOnly,
		Description: "Path to the job's ClassAd file (HTCondor)",
	},
	{
		Canonical: "condor_machine_ad",
		Names: map[SchedulerID]string{
			HTCondor: "_CONDOR_MACHINE_AD",
		},
		Class:       RuntimeOnly,
		Description: "Path to the machine's ClassAd file (HTCondor)",
	},

	// --- Submit host ---
	{
		Canonical: "submit_host",
		Names: map[SchedulerID]string{
			Slurm:      "SLURM_SUBMIT_HOST",
			PBS:        "PBS_O_HOST",
			LSF:        "LSB_SUB_HOST",
			GridEngine: "SGE_O_HOST",
		},
		Class:       RuntimeOnly,
		Description: "Hostname of the machine from which the job was submitted",
	},

	// --- LoadLeveler extras ---
	{
		Canonical: "loadl_processor_list",
		Names: map[SchedulerID]string{
			LoadLeveler: "LOADL_PROCESSOR_LIST",
		},
		Class:       RuntimeOnly,
		Description: "List of allocated processors (LoadLeveler)",
	},
}
