package loadleveler

import (
	"strings"
	"testing"
)

var benchScript = `#!/bin/bash
# @ job_name = mpi-simulation
# @ job_type = parallel
# @ node = 4
# @ tasks_per_node = 16
# @ wall_clock_limit = 24:00:00
# @ output = sim_$(jobid).out
# @ error = sim_$(jobid).err
# @ class = large
# @ account_no = physics-dept
# @ notification = complete
# @ queue

module load mpi
poe ./simulation.exe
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
