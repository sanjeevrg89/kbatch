package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func buildKbatchForModernTest(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "kbatch")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "build kbatch failed: %s", string(out))
	return bin
}

func TestCLI_ModernK8sTargetsAndExplain(t *testing.T) {
	bin := buildKbatchForModernTest(t)

	// 1. JobSet with --explain
	cmd := exec.Command(bin, "k8s", "../../examples/scripts/llama-finetune.sh", "--type", "jobset", "--namespace", "ai", "--explain")
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	require.NoError(t, cmd.Run(), "stderr: %s", stderr.String())
	assert.Contains(t, stdout.String(), "apiVersion: jobset.x-k8s.io/v1alpha2")
	assert.Contains(t, stdout.String(), "kind: JobSet")
	assert.Contains(t, stdout.String(), "namespace: ai")
	assert.Contains(t, stderr.String(), "Migration Diagnostics")

	// 2. LeaderWorkerSet (--type lws)
	out, err := exec.Command(bin, "k8s", "../../examples/scripts/vllm-serve.sh", "--type", "lws").Output()
	require.NoError(t, err)
	assert.Contains(t, string(out), "apiVersion: leaderworkerset.x-k8s.io/v1")
	assert.Contains(t, string(out), "kind: LeaderWorkerSet")

	// 3. Kubeflow Trainer v2 (--type trainjob)
	out, err = exec.Command(bin, "k8s", "../../examples/scripts/llama-finetune.sh", "--type", "trainjob").Output()
	require.NoError(t, err)
	assert.Contains(t, string(out), "apiVersion: trainer.kubeflow.org/v1alpha1")
	assert.Contains(t, string(out), "kind: TrainJob")

	// 4. --strict fails on lossy --dependency warning
	depScript := "#!/bin/bash\n#SBATCH --job-name=dep\n#SBATCH --dependency=afterok:1234\necho hi\n"
	strictCmd := exec.Command(bin, "k8s", "--type", "job", "--strict")
	strictCmd.Stdin = strings.NewReader(depScript)
	err = strictCmd.Run()
	assert.Error(t, err, "expected --strict to exit non-zero on dependency warning")
}

func TestCLI_IntelligenceJSON_SARIF_AndFailOn(t *testing.T) {
	bin := buildKbatchForModernTest(t)

	// 1. JSON format returns all 10 modules
	jsonOut, err := exec.Command(bin, "intelligence", "../../examples/scripts/llama-finetune.sh", "--format", "json").Output()
	require.NoError(t, err)
	var report map[string]interface{}
	require.NoError(t, json.Unmarshal(jsonOut, &report))
	assert.Equal(t, float64(10), report["modules_run"])
	assert.Equal(t, "PyTorch", report["workload"])

	// 2. SARIF 2.1.0 output
	sarifOut, err := exec.Command(bin, "intelligence", "../../examples/scripts/insecure-train.sh", "--format", "sarif").Output()
	require.NoError(t, err)
	var sarif map[string]interface{}
	require.NoError(t, json.Unmarshal(sarifOut, &sarif))
	assert.Equal(t, "2.1.0", sarif["version"])

	// 3. --fail-on high fails on insecure-train.sh
	failCmd := exec.Command(bin, "intelligence", "../../examples/scripts/insecure-train.sh", "--modules", "security", "--fail-on", "high")
	assert.Error(t, failCmd.Run(), "expected --fail-on high to fail on insecure-train.sh")

	// 4. --fail-on critical passes on clean CPU script
	cleanScript := "#!/bin/bash\n#SBATCH --job-name=clean\n#SBATCH --cpus-per-task=4\necho ok\n"
	passCmd := exec.Command(bin, "intelligence", "--modules", "security,memory", "--fail-on", "critical")
	passCmd.Stdin = strings.NewReader(cleanScript)
	assert.NoError(t, passCmd.Run(), "expected clean script to pass --fail-on critical")
}
