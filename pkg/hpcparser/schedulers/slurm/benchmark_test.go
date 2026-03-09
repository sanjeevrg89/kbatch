package slurm

import (
	"strings"
	"testing"
)

var benchScript = `#!/bin/bash
#SBATCH --job-name=ml-training
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --cpus-per-task=4
#SBATCH --mem=64G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu
#SBATCH --output=train_%j.out
#SBATCH --error=train_%j.err
#SBATCH --account=research-team
#SBATCH --gres=gpu:a100:4

module load cuda/12.0
srun python train.py --epochs 100
`

func BenchmarkParse(b *testing.B) {
	p := NewParser()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := p.Parse(strings.NewReader(benchScript))
		if err != nil {
			b.Fatal(err)
		}
	}
}
