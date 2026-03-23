//go:build ignore

package orchestration

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/gpu"
	"github.com/lifeiscrazy/quantumhpc/pkg/scheduler/meta"
	"github.com/stretchr/testify/assert"
)

// TestOrchestrationDecisionPrintSummary tests the PrintSummary method
func TestOrchestrationDecisionPrintSummary(t *testing.T) {
	t.Run("print basic decision", func(t *testing.T) {
		decision := &OrchestrationDecision{
			WorkloadType:      "training",
			WorkloadClass:     meta.ClassMediumTraining,
			Backend:           meta.BackendVolcano,
			BackendReason:     "High GPU requirement",
			Accelerator:       cloud.AccelNVIDIA_A100,
			AcceleratorCount:  8,
			K8sResourceName:   "nvidia.com/gpu",
			AcceleratorReason: "Best performance",
		}

		// Capture stdout
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		decision.PrintSummary()

		w.Close()
		os.Stdout = old

		var buf bytes.Buffer
		io.Copy(&buf, r)
		output := buf.String()

		assert.Contains(t, output, "Orchestration Decision")
		assert.Contains(t, output, "training")
	})

	t.Run("print decision with GPU sharing", func(t *testing.T) {
		decision := &OrchestrationDecision{
			WorkloadType:      "inference",
			WorkloadClass:     meta.ClassBatchInference,
			Backend:           meta.BackendNativeK8s,
			BackendReason:     "Single GPU inference",
			Accelerator:       cloud.AccelNVIDIA_L4,
			AcceleratorCount:  1,
			K8sResourceName:   "nvidia.com/gpu",
			GPUSharingMode:    gpu.SharingMIG,
			MIGProfile:        "mig-1g.5gb",
			GPUSharingReason:  "Cost optimization for inference",
		}

		// Capture stdout
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		decision.PrintSummary()

		w.Close()
		os.Stdout = old

		var buf bytes.Buffer
		io.Copy(&buf, r)
		output := buf.String()

		assert.Contains(t, output, "GPU Sharing")
		assert.Contains(t, output, "MIG")
	})

	t.Run("print decision with topology", func(t *testing.T) {
		decision := &OrchestrationDecision{
			WorkloadType:      "training",
			WorkloadClass:     meta.ClassLargeTraining,
			Backend:           meta.BackendVolcano,
			BackendReason:     "Multi-node training",
			Accelerator:       cloud.AccelNVIDIA_H100,
			AcceleratorCount:  32,
			K8sResourceName:   "nvidia.com/gpu",
			TopologyScore:     0.9,
			TopologyReason:    "Excellent NVLink connectivity",
			PlacementHints:    []string{"same-rack", "nvlink-connected"},
		}

		// Capture stdout
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		decision.PrintSummary()

		w.Close()
		os.Stdout = old

		var buf bytes.Buffer
		io.Copy(&buf, r)
		output := buf.String()

		assert.Contains(t, output, "Topology")
		assert.Contains(t, output, "0.9")
	})

	t.Run("print decision with elastic training", func(t *testing.T) {
		decision := &OrchestrationDecision{
			WorkloadType:       "elastic-training",
			WorkloadClass:      meta.ClassMediumTraining,
			Backend:            meta.BackendVolcano,
			BackendReason:      "Elastic training enabled",
			Accelerator:        cloud.AccelNVIDIA_A100,
			AcceleratorCount:   16,
			K8sResourceName:     "nvidia.com/gpu",
			ElasticEnabled:      true,
			ElasticMinWorkers:  4,
			ElasticMaxWorkers:  16,
			ElasticReason:      "Dynamic scaling for cost optimization",
		}

		// Capture stdout
		old := os.Stdout
		r, w, _ := os.Pipe()
		os.Stdout = w

		decision.PrintSummary()

		w.Close()
		os.Stdout = old

		var buf bytes.Buffer
		io.Copy(&buf, r)
		output := buf.String()

		assert.Contains(t, output, "Elastic Training")
	})
}
