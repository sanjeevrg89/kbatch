package flux

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFluxExtendedDirectivesCoverage(t *testing.T) {
	script := `#!/bin/bash
#flux: --job-name=flux-ext
#flux: --nodes=2
#flux: --ntasks=16
#flux: --cc=1-4
#flux: --urgency=20
#flux: --requires=host:gpu
#flux: --setattr=system.dw=true
#flux: --taskmap=cyclic

./run_sim
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "flux-ext", spec.JobName)
	assert.NotNil(t, spec.ArraySpec)
	assert.Equal(t, "1-4", spec.Extensions["CarbonCopy"])
	assert.Equal(t, 20, spec.Extensions["Urgency"])
	assert.Equal(t, "host:gpu", spec.Extensions["Requires"])
	assert.Equal(t, "system.dw=true", spec.Extensions["SetAttr"])
	assert.Equal(t, "cyclic", spec.Extensions["TaskMap"])
}
