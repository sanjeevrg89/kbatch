package skypilot

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTranslateHPCCommands_Srun(t *testing.T) {
	script := `#!/bin/bash
echo "Starting job"
srun --ntasks=4 python train.py --epochs 100
echo "Done"`

	result := TranslateHPCCommands(script, 2)

	assert.True(t, result.Changed)
	assert.Contains(t, result.Script, "# [hpcparser] Translated from: srun --ntasks=4 python train.py --epochs 100")
	assert.Contains(t, result.Script, "torchrun --nnodes=$SKYPILOT_NUM_NODES --nproc_per_node=$SKYPILOT_NUM_GPUS_PER_NODE")
	assert.Contains(t, result.Script, "python train.py --epochs 100")
	// Original srun line should not appear uncommented.
	for _, line := range strings.Split(result.Script, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "srun") {
			t.Errorf("srun should have been translated, but found: %s", line)
		}
	}
	assert.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "Translated srun to torchrun on line 3")
}

func TestTranslateHPCCommands_Mpirun(t *testing.T) {
	script := `#!/bin/bash
mpirun -np 4 ./my_program`

	result := TranslateHPCCommands(script, 2)

	assert.True(t, result.Changed)
	assert.Contains(t, result.Script, "# [hpcparser] Translated from: mpirun -np 4 ./my_program")
	assert.Contains(t, result.Script, "# [hpcparser] WARNING: mpirun translation is approximate; verify torchrun compatibility")
	assert.Contains(t, result.Script, "torchrun")
	assert.Contains(t, result.Script, "./my_program")
	assert.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "approximate")
}

func TestTranslateHPCCommands_Ibrun(t *testing.T) {
	script := `#!/bin/bash
ibrun -np 8 ./simulation`

	result := TranslateHPCCommands(script, 4)

	assert.True(t, result.Changed)
	assert.Contains(t, result.Script, "# [hpcparser] Translated from: ibrun -np 8 ./simulation")
	assert.Contains(t, result.Script, "# [hpcparser] WARNING: ibrun translation is approximate")
	assert.Contains(t, result.Script, "./simulation")
}

func TestTranslateHPCCommands_ModuleLoad(t *testing.T) {
	script := `#!/bin/bash
module load cuda/11.8
module purge
echo "training"`

	result := TranslateHPCCommands(script, 1)

	assert.True(t, result.Changed)
	assert.Contains(t, result.Script, "# [hpcparser] Removed: module load cuda/11.8 (no module system in cloud; use pip/conda in setup section)")
	assert.Contains(t, result.Script, "# [hpcparser] Removed: module purge (no module system in cloud; use pip/conda in setup section)")
	assert.Contains(t, result.Script, `echo "training"`)
	assert.Len(t, result.Warnings, 2)
	assert.Contains(t, result.Warnings[0], "Removed module load cuda/11.8 on line 2")
	assert.Contains(t, result.Warnings[1], "Removed module purge on line 3")
}

func TestTranslateHPCCommands_Mixed(t *testing.T) {
	script := `#!/bin/bash
module load cuda/11.8
export DATA_DIR=/scratch/data
srun --ntasks=4 --nodes=2 python train.py
echo "completed"`

	result := TranslateHPCCommands(script, 2)

	assert.True(t, result.Changed)
	// Module load should be stripped.
	assert.Contains(t, result.Script, "# [hpcparser] Removed: module load cuda/11.8")
	// srun should be translated.
	assert.Contains(t, result.Script, "torchrun")
	assert.Contains(t, result.Script, "python train.py")
	// Regular lines should be unchanged.
	assert.Contains(t, result.Script, "export DATA_DIR=/scratch/data")
	assert.Contains(t, result.Script, `echo "completed"`)
	// Shebang should be unchanged.
	assert.True(t, strings.HasPrefix(result.Script, "#!/bin/bash"))
	assert.Len(t, result.Warnings, 2)
}

func TestTranslateHPCCommands_NoHPCCommands(t *testing.T) {
	script := `#!/bin/bash
echo "Hello world"
python train.py --lr 0.001
exit 0`

	result := TranslateHPCCommands(script, 1)

	assert.False(t, result.Changed)
	assert.Equal(t, script, result.Script)
	assert.Empty(t, result.Warnings)
}

func TestTranslateHPCCommands_SingleNode(t *testing.T) {
	// Even with numNodes=1, srun should still be translated (it's a distributed command).
	script := `#!/bin/bash
srun --ntasks=1 python train.py`

	result := TranslateHPCCommands(script, 1)

	assert.True(t, result.Changed)
	assert.Contains(t, result.Script, "torchrun")
	assert.Contains(t, result.Script, "python train.py")
	assert.Len(t, result.Warnings, 1)
}
