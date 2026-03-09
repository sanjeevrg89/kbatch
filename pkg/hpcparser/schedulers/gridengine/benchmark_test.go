package gridengine

import (
	"strings"
	"testing"
)

var benchScript = `#!/bin/bash
#$ -N weather-sim
#$ -pe mpi 64
#$ -l h_rt=12:00:00
#$ -l h_vmem=8G
#$ -q batch.q
#$ -o weather_$JOB_ID.out
#$ -e weather_$JOB_ID.err
#$ -cwd
#$ -l gpu=2
#$ -A climate-research
#$ -m bea

module load wrf
mpirun wrf.exe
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
