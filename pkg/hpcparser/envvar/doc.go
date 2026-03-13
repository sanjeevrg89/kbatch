// Package envvar provides cross-reference tables mapping equivalent
// environment variables across all 6 HPC schedulers (Slurm, PBS, LSF,
// Grid Engine, HTCondor, LoadLeveler), variable classification
// (derivable-from-JobSpec vs runtime-only), and filename pattern
// token translation between scheduler formats.
//
// The central data structure is GlobalTable, an indexed cross-reference
// table enabling O(1) lookup by canonical name or scheduler-specific
// variable name. Each entry maps a single concept (e.g., "job_id") to
// its scheduler-specific names, classification, and derivation source.
//
// Filename pattern tokens (e.g., Slurm's %j vs LSF's %J vs PBS's
// $PBS_JOBID) are handled by a separate FilenameTokenTable and the
// TranslateFilenamePattern function.
package envvar
