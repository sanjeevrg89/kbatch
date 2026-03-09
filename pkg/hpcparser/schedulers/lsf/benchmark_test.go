package lsf

import (
	"strings"
	"testing"
)

var benchScript = `#!/bin/bash
#BSUB -J cfd-simulation
#BSUB -n 64
#BSUB -W 12:00
#BSUB -M 32000
#BSUB -q hpc
#BSUB -o cfd_%J.out
#BSUB -e cfd_%J.err
#BSUB -R "rusage[mem=4000]"
#BSUB -R "span[ptile=16]"
#BSUB -gpu "num=4"
#BSUB -P engineering

module load openfoam
mpirun simpleFoam -parallel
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
