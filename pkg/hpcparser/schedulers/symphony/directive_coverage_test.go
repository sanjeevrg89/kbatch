package symphony

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSymphonyExtendedDirectivesCoverage(t *testing.T) {
	script := `#!/bin/bash
#SYM app_name = risk_pricing
#SYM consumer = /Quant/Risk
#SYM service_name = PricingService
#SYM slots = 16
#SYM hosts = 2
#SYM preemptable = true
#SYM app_profile = /opt/symphony/profiles/risk.xml

./run_pricing
`
	p := NewParser()
	spec, err := p.Parse(strings.NewReader(script))
	require.NoError(t, err)

	assert.Equal(t, "risk_pricing", spec.JobName)
	assert.Equal(t, "PricingService", spec.Account)
	assert.Equal(t, true, spec.Extensions["Preemptable"])
	assert.Equal(t, "/opt/symphony/profiles/risk.xml", spec.Extensions["AppProfile"])
}
