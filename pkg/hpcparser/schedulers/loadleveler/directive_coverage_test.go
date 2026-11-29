package loadleveler

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadLevelerNetworkMPIDirectiveCoverage(t *testing.T) {
	script := `#!/bin/bash
#@ job_name = mpi_job
#@ job_type = parallel
#@ node = 4
#@ tasks_per_node = 8
#@ network.MPI = sn_all,not_shared,us
#@ queue

poe ./sim
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "mpi_job", spec.JobName)
	assert.Equal(t, "sn_all,not_shared,us", spec.Extensions["network"], "Network")
}
