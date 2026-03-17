package errors

import (
	"strings"
	"testing"
)

func TestLevenshteinDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"kitten", "sitting", 3},
		{"", "abc", 3},
		{"abc", "", 3},
		{"abc", "abc", 0},
		{"--nodes", "--nods", 1},
		{"a", "b", 1},
		{"", "", 0},
		{"flaw", "lawn", 2},
	}
	for _, tt := range tests {
		got := LevenshteinDistance(tt.a, tt.b)
		if got != tt.want {
			t.Errorf("LevenshteinDistance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestSuggestDirective(t *testing.T) {
	tests := []struct {
		unknown   string
		scheduler string
		want      string
	}{
		// Close misspelling should suggest.
		{"--nods", "slurm", "--nodes"},
		{"--parttion", "slurm", "--partition"},
		// Exact match returns "" (not a typo).
		{"--mem-per-cpu", "slurm", ""},
		// Completely unrelated returns "".
		{"--zzzzzzzzz", "slurm", ""},
		// Unknown scheduler returns "".
		{"--nodes", "unknown", ""},
		// HTCondor keyword.
		{"requirments", "htcondor", "requirements"},
	}
	for _, tt := range tests {
		got := SuggestDirective(tt.unknown, tt.scheduler)
		if got != tt.want {
			t.Errorf("SuggestDirective(%q, %q) = %q, want %q", tt.unknown, tt.scheduler, got, tt.want)
		}
	}
}

func TestSuggestDirectiveSingleChar(t *testing.T) {
	// Single-char flags should never get suggestions.
	tests := []struct {
		unknown   string
		scheduler string
	}{
		{"-N", "pbs"},
		{"-l", "pbs"},
		{"-q", "lsf"},
		{"-V", "gridengine"},
	}
	for _, tt := range tests {
		got := SuggestDirective(tt.unknown, tt.scheduler)
		if got != "" {
			t.Errorf("SuggestDirective(%q, %q) = %q, want empty (single-char flags should not get suggestions)", tt.unknown, tt.scheduler, got)
		}
	}
}

func TestDetectTypo(t *testing.T) {
	tests := []struct {
		line    string
		wantNil bool
		wantFix string
	}{
		{"#SBATCH --mem 4G", false, "--mem=VALUE"},
		{"#SBATCH --mem=4G", true, ""},
		{"#SBATCH --time 01:00:00", false, "--time=VALUE"},
		{"#SBATCH --time=01:00:00", true, ""},
		{"#SBATCH --gres gpu:2", false, "--gres=gpu:N"},
		{"#SBATCH --gres=gpu:2", true, ""},
		{"echo hello", true, ""},
	}
	for _, tt := range tests {
		got := DetectTypo(tt.line)
		if tt.wantNil {
			if got != nil {
				t.Errorf("DetectTypo(%q) = %+v, want nil", tt.line, got)
			}
		} else {
			if got == nil {
				t.Errorf("DetectTypo(%q) = nil, want fix %q", tt.line, tt.wantFix)
			} else if got.Fix != tt.wantFix {
				t.Errorf("DetectTypo(%q).Fix = %q, want %q", tt.line, got.Fix, tt.wantFix)
			}
		}
	}
}

func TestDetectTypoCrossSchedulerArray(t *testing.T) {
	tests := []struct {
		line       string
		wantNil    bool
		wantFix    string
		wantMsgSub string // substring expected in Message
	}{
		// PBS -J array syntax inside Slurm script -> suggest --array
		{"#SBATCH -J 1-10", false, "#SBATCH --array=RANGE", ""},
		// Slurm --array syntax inside PBS script -> suggest -J
		{"#PBS --array=1-10", false, "#PBS -J RANGE", ""},
		// SGE -t range syntax inside Slurm script -> mention SGE
		{"#SBATCH -t 1-100", false, "#SBATCH --array=START-END", "SGE"},
		// Correct Slurm array syntax -> no match
		{"#SBATCH --array=1-10", true, "", ""},
		// Correct PBS array syntax -> no match
		{"#PBS -J 1-10", true, "", ""},
	}
	for _, tt := range tests {
		got := DetectTypo(tt.line)
		if tt.wantNil {
			if got != nil {
				t.Errorf("DetectTypo(%q) = %+v, want nil", tt.line, got)
			}
		} else {
			if got == nil {
				t.Errorf("DetectTypo(%q) = nil, want fix %q", tt.line, tt.wantFix)
			} else {
				if got.Fix != tt.wantFix {
					t.Errorf("DetectTypo(%q).Fix = %q, want %q", tt.line, got.Fix, tt.wantFix)
				}
				if tt.wantMsgSub != "" && !strings.Contains(got.Message, tt.wantMsgSub) {
					t.Errorf("DetectTypo(%q).Message = %q, want substring %q", tt.line, got.Message, tt.wantMsgSub)
				}
			}
		}
	}
}

func TestDetectTypoCrossSchedulerDependency(t *testing.T) {
	tests := []struct {
		line    string
		wantNil bool
		wantFix string
	}{
		// SGE -hold_jid inside Slurm script
		{"#SBATCH -hold_jid 12345", false, "#SBATCH --dependency=afterok:JOBID"},
		// Slurm --dependency inside PBS script
		{"#PBS --dependency=afterok:123", false, "#PBS -W depend=afterok:JOBID"},
		// PBS -W depend inside Slurm script
		{"#SBATCH -W depend=afterok:123", false, "#SBATCH --dependency=TYPE:JOBID"},
		// Slurm --dependency inside SGE script
		{"#$ --dependency=afterok:123", false, "#$ -hold_jid JOBID"},
		// Slurm --dependency inside LSF script
		{"#BSUB --dependency=afterok:123", false, "#BSUB -w \"done(JOBID)\""},
		// Correct Slurm dependency syntax -> no match
		{"#SBATCH --dependency=afterok:123", true, ""},
	}
	for _, tt := range tests {
		got := DetectTypo(tt.line)
		if tt.wantNil {
			if got != nil {
				t.Errorf("DetectTypo(%q) = %+v, want nil", tt.line, got)
			}
		} else {
			if got == nil {
				t.Errorf("DetectTypo(%q) = nil, want fix %q", tt.line, tt.wantFix)
			} else if got.Fix != tt.wantFix {
				t.Errorf("DetectTypo(%q).Fix = %q, want %q", tt.line, got.Fix, tt.wantFix)
			}
		}
	}
}

func TestSuggestDirectiveArrayDep(t *testing.T) {
	tests := []struct {
		unknown   string
		scheduler string
		want      string
	}{
		// Close misspelling of -hold_jid in gridengine
		{"-hold_jidd", "gridengine", "-hold_jid"},
		// Close misspelling of --dependency in slurm
		{"--depndency", "slurm", "--dependency"},
	}
	for _, tt := range tests {
		got := SuggestDirective(tt.unknown, tt.scheduler)
		if got != tt.want {
			t.Errorf("SuggestDirective(%q, %q) = %q, want %q", tt.unknown, tt.scheduler, got, tt.want)
		}
	}
}

func TestDetectCrossScheduler(t *testing.T) {
	tests := []struct {
		line      string
		current   string
		wantSched string
		wantFound bool
	}{
		{"#PBS -l nodes=4", "slurm", "pbs", true},
		{"#BSUB -J myJob", "slurm", "lsf", true},
		{"#SBATCH --nodes=4", "slurm", "", false},
		{"#$ -N myJob", "slurm", "gridengine", true},
		{"#@ job_name = test", "slurm", "loadleveler", true},
		{"echo hello", "slurm", "", false},
		// PBS line in PBS context is not foreign.
		{"#PBS -l nodes=4", "pbs", "", false},
	}
	for _, tt := range tests {
		sched, found := DetectCrossScheduler(tt.line, tt.current)
		if sched != tt.wantSched || found != tt.wantFound {
			t.Errorf("DetectCrossScheduler(%q, %q) = (%q, %v), want (%q, %v)",
				tt.line, tt.current, sched, found, tt.wantSched, tt.wantFound)
		}
	}
}
