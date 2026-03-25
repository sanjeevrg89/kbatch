package main

import (
	"strings"
	"testing"
)

// pytorchTrainScript is a realistic multi-node PyTorch training script.
const pytorchTrainScript = `#!/bin/bash
#SBATCH --job-name=llama-finetune
#SBATCH --nodes=4
#SBATCH --ntasks-per-node=8
#SBATCH --gres=gpu:a100:8
#SBATCH --mem=512G
#SBATCH --time=24:00:00
#SBATCH --partition=gpu

module load cuda/12.1

torchrun --nproc_per_node=8 --nnodes=4 \
    train.py \
    --model_name_or_path meta-llama/Llama-2-70b \
    --batch_size 16 \
    --gradient_checkpointing \
    --bf16
`

func TestIntelligence_AllModules(t *testing.T) {
	f := writeTestScript(t, pytorchTrainScript)

	stdout, stderr, code := runBinary(t, "", "intelligence", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Verify all 9 sections appear in output
	sections := []string{
		"1. FRAMEWORK OPTIMIZATION",
		"2. GPU MEMORY PREDICTION",
		"3. SECURITY SCAN",
		"4. MULTI-CLOUD COST ESTIMATE",
		"5. CHECKPOINT STRATEGY",
		"6. ELASTIC TRAINING",
		"7. DATA PIPELINE",
		"8. PROFILING CONFIG",
		"9. CARBON FOOTPRINT",
	}
	for _, section := range sections {
		if !strings.Contains(stdout, section) {
			t.Errorf("missing section %q in output", section)
		}
	}

	// Verify header appears in stderr
	if !strings.Contains(stderr, "TAKSHA INTELLIGENCE REPORT") {
		t.Error("missing report header in stderr")
	}

	// Verify footer
	if !strings.Contains(stdout, "ANALYSIS COMPLETE") {
		t.Error("missing analysis complete footer")
	}
}

func TestIntelligence_SelectModules(t *testing.T) {
	f := writeTestScript(t, pytorchTrainScript)

	stdout, _, code := runBinary(t, "", "intelligence", "--modules=security,cost", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	// Selected modules should appear
	if !strings.Contains(stdout, "SECURITY SCAN") {
		t.Error("expected security module in output")
	}
	if !strings.Contains(stdout, "MULTI-CLOUD COST ESTIMATE") {
		t.Error("expected cost module in output")
	}

	// Non-selected modules should NOT appear
	if strings.Contains(stdout, "FRAMEWORK OPTIMIZATION") {
		t.Error("framework optimization should not appear with --modules=security,cost")
	}
	if strings.Contains(stdout, "CARBON FOOTPRINT") {
		t.Error("carbon module should not appear with --modules=security,cost")
	}
}

func TestIntelligence_SecurityFindings(t *testing.T) {
	// Script with a hardcoded AWS key
	insecureScript := `#!/bin/bash
#SBATCH --job-name=insecure
#SBATCH --nodes=1
#SBATCH --time=01:00:00

export AWS_SECRET_ACCESS_KEY=AKIAIOSFODNN7EXAMPLE
python train.py
`
	f := writeTestScript(t, insecureScript)

	stdout, _, code := runBinary(t, "", "intelligence", "--modules=security", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	if !strings.Contains(stdout, "CRITICAL") {
		t.Error("expected CRITICAL finding for hardcoded AWS key")
	}
}

func TestIntelligence_StdinPipe(t *testing.T) {
	stdout, stderr, code := runBinary(t, pytorchTrainScript, "intelligence", "--modules=cost")
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	if !strings.Contains(stdout, "MULTI-CLOUD COST ESTIMATE") {
		t.Error("expected cost module output from stdin pipe")
	}
}

func TestIntelligence_InvalidType(t *testing.T) {
	f := writeTestScript(t, pytorchTrainScript)

	_, stderr, code := runBinary(t, "", "intelligence", "--type=nonexistent", f)
	if code == 0 {
		t.Fatal("expected non-zero exit for invalid type")
	}

	if !strings.Contains(stderr, "unknown workload type") {
		t.Errorf("expected 'unknown workload type' error, got: %s", stderr)
	}
}

func TestIntelligence_TypeOverride(t *testing.T) {
	f := writeTestScript(t, pytorchTrainScript)

	_, stderr, code := runBinary(t, "", "intelligence", "--type=mpijob", "--modules=optimize", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d; stderr: %s", code, stderr)
	}

	// Should detect as MPI due to override
	if !strings.Contains(stderr, "Workload") {
		t.Error("expected workload type in header")
	}
}

func TestIntelligence_MinimalScript(t *testing.T) {
	// Bare-minimum script with no GPUs
	minimal := `#!/bin/bash
#SBATCH --job-name=hello
#SBATCH --time=00:10:00

echo "hello world"
`
	f := writeTestScript(t, minimal)

	stdout, _, code := runBinary(t, "", "intelligence", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	// Should still produce all sections without crashing
	if !strings.Contains(stdout, "ANALYSIS COMPLETE") {
		t.Error("expected analysis to complete for minimal script")
	}
}

func TestIntelligence_ModuleCount(t *testing.T) {
	f := writeTestScript(t, pytorchTrainScript)

	stdout, _, code := runBinary(t, "", "intelligence", "--modules=security", f)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d", code)
	}

	if !strings.Contains(stdout, "1 modules") {
		t.Error("expected '1 modules' in footer for single module run")
	}
}
