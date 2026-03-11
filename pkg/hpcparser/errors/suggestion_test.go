package errors

import "testing"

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
