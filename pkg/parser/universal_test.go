package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewUniversalParser tests parser creation
func TestNewUniversalParser(t *testing.T) {
	parser := NewUniversalParser()
	assert.NotNil(t, parser)
}

// TestDetectSchedulerType tests scheduler type detection
func TestDetectSchedulerType(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected SchedulerType
	}{
		{
			name:     "Slurm script",
			content:  "#!/bin/bash\n#SBATCH --nodes=2\n#SBATCH --ntasks=4",
			expected: SchedulerSlurm,
		},
		{
			name:     "LSF script",
			content:  "#!/bin/bash\n#BSUB -n 4\n#BSUB -R span[hosts=1]",
			expected: SchedulerLSF,
		},
		{
			name:     "PBS script",
			content:  "#!/bin/bash\n#PBS -l nodes=2\n#PBS -l walltime=1:00:00",
			expected: SchedulerPBS,
		},
		{
			name:     "GridEngine script",
			content:  "#!/bin/bash\n#$ -l h_rt=1:00:00\n#$ -pe openmpi 4",
			expected: SchedulerGridEngine,
		},
		{
			name:     "empty script",
			content:  "",
			expected: SchedulerUnknown,
		},
		{
			name:     "unknown script",
			content:  "#!/bin/bash\necho 'hello'",
			expected: SchedulerUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := DetectSchedulerType(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestDetectSchedulerType_Priority tests priority when multiple directives exist
func TestDetectSchedulerType_Priority(t *testing.T) {
	t.Run("Slurm takes precedence", func(t *testing.T) {
		content := "#!/bin/bash\n#SBATCH --nodes=2\n#BSUB -n 4\n#PBS -l nodes=1"
		result := DetectSchedulerType(content)
		assert.Equal(t, SchedulerSlurm, result)
	})

	t.Run("LSF detected without Slurm", func(t *testing.T) {
		content := "#!/bin/bash\n#BSUB -n 4\n#PBS -l nodes=1"
		result := DetectSchedulerType(content)
		assert.Equal(t, SchedulerLSF, result)
	})
}

// TestUniversalParser_ParseString tests ParseString method
func TestUniversalParser_ParseString(t *testing.T) {
	parser := NewUniversalParser()

	t.Run("parse Slurm script string", func(t *testing.T) {
		content := `#!/bin/bash
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --time=1:00:00
srun hostname`

		result, err := parser.ParseString(content)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.NotNil(t, result.Spec)
	})

	t.Run("parse empty script string", func(t *testing.T) {
		result, err := parser.ParseString("")
		// Should fallback to Slurm parser and handle gracefully
		assert.NoError(t, err)
		assert.NotNil(t, result)
	})
}

// TestUniversalParser_Parse_FileErrorHandling tests file error handling
func TestUniversalParser_Parse_FileErrorHandling(t *testing.T) {
	parser := NewUniversalParser()

	t.Run("parse non-existent file", func(t *testing.T) {
		_, err := parser.Parse("/nonexistent/path/script.sh")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to read script")
	})

	t.Run("parse empty file path", func(t *testing.T) {
		_, err := parser.Parse("")
		assert.Error(t, err)
	})
}

// TestUniversalParser_Parse_WithRealFile tests parsing with actual files
func TestUniversalParser_Parse_WithRealFile(t *testing.T) {
	parser := NewUniversalParser()

	t.Run("parse Slurm batch script from file", func(t *testing.T) {
		// Create a temporary Slurm script
		tmpDir := t.TempDir()
		scriptPath := filepath.Join(tmpDir, "job.sh")
		content := `#!/bin/bash
#SBATCH --nodes=2
#SBATCH --ntasks-per-node=4
#SBATCH --time=1:00:00
#SBATCH --job-name=test-job
srun hostname`

		err := os.WriteFile(scriptPath, []byte(content), 0644)
		require.NoError(t, err)

		result, err := parser.Parse(scriptPath)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.NotNil(t, result.Spec)
		assert.Contains(t, result.Spec.Name, "test-job")
	})

	t.Run("parse LSF script from file", func(t *testing.T) {
		tmpDir := t.TempDir()
		scriptPath := filepath.Join(tmpDir, "job.sh")
		content := `#!/bin/bash
#BSUB -J test-job
#BSUB -n 8
#BSUB -R span[hosts=1]
#BSUB -W 1:00
./my_app`

		err := os.WriteFile(scriptPath, []byte(content), 0644)
		require.NoError(t, err)

		result, err := parser.Parse(scriptPath)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.NotNil(t, result.Spec)
	})

	t.Run("parse PBS script from file", func(t *testing.T) {
		tmpDir := t.TempDir()
		scriptPath := filepath.Join(tmpDir, "job.sh")
		content := `#!/bin/bash
#PBS -N test-job
#PBS -l nodes=2:ppn=4
#PBS -l walltime=1:00:00
cd $PBS_O_WORKDIR
./my_app`

		err := os.WriteFile(scriptPath, []byte(content), 0644)
		require.NoError(t, err)

		result, err := parser.Parse(scriptPath)
		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.NotNil(t, result.Spec)
	})
}

// TestSchedulerType_String tests scheduler type string representation
func TestSchedulerType_String(t *testing.T) {
	tests := []struct {
		scheduler SchedulerType
		expected  string
	}{
		{SchedulerSlurm, "slurm"},
		{SchedulerLSF, "lsf"},
		{SchedulerPBS, "pbs"},
		{SchedulerGridEngine, "gridengine"},
		{SchedulerHTCondor, "htcondor"},
		{SchedulerUnknown, "unknown"},
		{SchedulerType("custom"), "custom"},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			assert.Equal(t, tt.expected, string(tt.scheduler))
		})
	}
}
