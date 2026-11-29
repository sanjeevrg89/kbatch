package htcondor

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTCondorExtendedDirectivesCoverage(t *testing.T) {
	script := `
universe = container
container_image = docker://pytorch/pytorch:2.5.0
executable = train.py
arguments = --epochs 10
accounting_group = ml.research
request_cpus = 4
request_memory = 16GB
request_disk = 50GB
log = job.log
output = job.out
error = job.err
rank = Memory
should_transfer_files = YES
when_to_transfer_output = ON_EXIT
transfer_input_files = data.tar.gz
transfer_output_files = model.pt
transfer_output_remaps = "model.pt=results/model.pt"
periodic_hold = (JobStatus == 2) && (CurrentTime - EnteredCurrentStatus > 3600)
periodic_release = (HoldReasonCode == 3)
periodic_remove = (NumJobStarts > 5)
max_retries = 3
queue
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "ml.research", spec.Account)
	assert.Equal(t, "50GB", spec.Extensions["requestDisk"], "RequestDisk")
	assert.Equal(t, "job.log", spec.Extensions["logFile"], "LogFile")
	assert.Equal(t, "Memory", spec.Extensions["rank"], "Rank")
	assert.Equal(t, "YES", spec.Extensions["shouldTransferFiles"], "ShouldTransferFiles")
	assert.Equal(t, "ON_EXIT", spec.Extensions["whenToTransferOutput"], "WhenToTransferOutput")
	assert.Equal(t, "data.tar.gz", spec.Extensions["transferInputFiles"], "TransferInputFiles")
	assert.Equal(t, "model.pt", spec.Extensions["transferOutputFiles"], "TransferOutputFiles")
	assert.Equal(t, "model.pt=results/model.pt", spec.Extensions["transferOutputRemaps"], "TransferOutputRemaps")
	assert.NotEmpty(t, spec.Extensions["periodicHold"], "PeriodicHold")
	assert.NotEmpty(t, spec.Extensions["periodicRelease"], "PeriodicRelease")
	assert.NotEmpty(t, spec.Extensions["periodicRemove"], "PeriodicRemove")
	assert.Equal(t, 3, spec.Extensions["maxRetries"], "MaxRetries")
	assert.Equal(t, "docker://pytorch/pytorch:2.5.0", spec.Extensions["containerImage"], "ContainerImage")
}
