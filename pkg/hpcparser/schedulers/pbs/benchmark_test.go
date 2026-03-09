package pbs

import (
	"strings"
	"testing"
)

var benchScript = `#!/bin/bash
#PBS -N molecular-dynamics
#PBS -l nodes=2:ppn=16:gpus=2
#PBS -l walltime=48:00:00
#PBS -l mem=128gb
#PBS -q gpu
#PBS -o md_sim.out
#PBS -e md_sim.err
#PBS -A comp-chem
#PBS -M user@example.com
#PBS -m abe

cd $PBS_O_WORKDIR
module load gromacs
mpirun -np 32 gmx mdrun -s topol.tpr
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
