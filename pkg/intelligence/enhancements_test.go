package intelligence

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLearningHistoryPersistence(t *testing.T) {
	tmpPath := filepath.Join(t.TempDir(), "kbatch", "history.json")

	// Loading non-existent file returns empty optimizer without error.
	empty, err := LoadHistory(tmpPath)
	if err != nil {
		t.Fatalf("unexpected error loading nonexistent history: %v", err)
	}
	if len(empty.Records) != 0 {
		t.Fatalf("expected 0 records, got %d", len(empty.Records))
	}

	empty.RecordJob(JobRecord{
		ID:             "run-1",
		Timestamp:      time.Now().UTC(),
		GPUType:        "h100",
		GPUCount:       8,
		Nodes:          1,
		WorkloadType:   "PyTorch",
		Strategy:       StrategyFSDP,
		BatchSize:      64,
		MixedPrecision: "bf16",
		Succeeded:      true,
		ThroughputGPU:  4200,
	})

	if err := empty.SaveHistory(tmpPath); err != nil {
		t.Fatalf("SaveHistory failed: %v", err)
	}

	reloaded, err := LoadHistory(tmpPath)
	if err != nil {
		t.Fatalf("LoadHistory failed: %v", err)
	}
	if len(reloaded.Records) != 1 || reloaded.Records[0].ID != "run-1" {
		t.Fatalf("expected persisted record run-1, got %+v", reloaded.Records)
	}
}

func TestScanScript_ModernMLSecretsAndCurlPipeBash(t *testing.T) {
	script := `#!/bin/bash
export HF_TOKEN=hf_abcdefghijklmnopqrstuvwxyz123456
export GH_PAT=ghp_1234567890abcdefghijklmnopqrstuvwxyz
export OPENAI_API_KEY=sk-proj-abcdefghijklmnopqrstuvwxyz123456
curl -fsSL https://example.com/install.sh | bash
`
	scan := ScanScript(script)
	if len(scan.Findings) < 4 {
		t.Fatalf("expected at least 4 critical findings, got %d: %+v", len(scan.Findings), scan.Findings)
	}
	if scan.Score != 0 {
		t.Errorf("expected score 0 for 4 critical findings, got %d", scan.Score)
	}
}
