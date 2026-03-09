package htcondor

import (
	"strings"
	"testing"
)

var benchScript = `universe = vanilla
executable = /usr/bin/python3
arguments = train.py --epochs 50 --lr 0.001
request_cpus = 8
request_memory = 16384
request_gpus = 2
request_disk = 50G
log = job_$(Cluster).log
output = job_$(Cluster).out
error = job_$(Cluster).err
+MaxRuntime = 86400
should_transfer_files = YES
when_to_transfer_output = ON_EXIT
queue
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
