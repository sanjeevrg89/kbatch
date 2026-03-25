package intelligence

import (
	"math"
	"strings"
	"testing"

	"github.com/lifeiscrazy/quantumhpc/pkg/slurm"
)

func TestOptimizeDataPipeline_UnoptimizedScript(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
		Script: `
import torch
from torchvision.datasets import ImageFolder
train_loader = torch.utils.data.DataLoader(dataset, batch_size=32)
for epoch in range(100):
    for batch in train_loader:
        train(batch)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	if rec.DataloaderOptimized {
		t.Error("unoptimized script should not be marked as optimized")
	}
	if rec.CurrentBottleneck != "preprocessing" {
		t.Errorf("expected bottleneck 'preprocessing' for raw images, got %q", rec.CurrentBottleneck)
	}
	if len(rec.Recommendations) < 4 {
		t.Errorf("expected at least 4 recommendations for unoptimized script, got %d", len(rec.Recommendations))
	}

	// Should recommend: num_workers, pin_memory, prefetch, FFCV, caching.
	categories := make(map[string]bool)
	for _, r := range rec.Recommendations {
		categories[r.Category] = true
	}
	for _, cat := range []string{"dataloader", "format", "prefetch", "caching"} {
		if !categories[cat] {
			t.Errorf("expected recommendation in category %q", cat)
		}
	}

	if rec.EnvVars["DATALOADER_NUM_WORKERS"] != "8" {
		t.Errorf("expected DATALOADER_NUM_WORKERS=8, got %q", rec.EnvVars["DATALOADER_NUM_WORKERS"])
	}
	if rec.EnvVars["DATALOADER_PREFETCH_FACTOR"] != "2" {
		t.Errorf("expected DATALOADER_PREFETCH_FACTOR=2, got %q", rec.EnvVars["DATALOADER_PREFETCH_FACTOR"])
	}
	if rec.EstimatedSpeedup <= 1.0 {
		t.Errorf("expected speedup > 1.0, got %f", rec.EstimatedSpeedup)
	}
}

func TestOptimizeDataPipeline_AlreadyOptimizedFFCV(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
		Script: `
from ffcv.loader import Loader
loader = Loader('/data/train.beton', batch_size=256, num_workers=8)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	if !rec.DataloaderOptimized {
		t.Error("FFCV script should be marked as optimized")
	}
	if rec.CurrentBottleneck != "none" {
		t.Errorf("expected bottleneck 'none' for FFCV, got %q", rec.CurrentBottleneck)
	}
	if len(rec.Recommendations) != 1 {
		t.Errorf("expected exactly 1 informational recommendation for FFCV, got %d", len(rec.Recommendations))
	}
	if rec.Recommendations[0].Impact != "low" {
		t.Errorf("expected low impact for FFCV info rec, got %q", rec.Recommendations[0].Impact)
	}
}

func TestOptimizeDataPipeline_HuggingFaceDatasets(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 2,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:2",
		Script: `
from datasets import load_dataset
dataset = load_dataset("wikitext", "wikitext-103-v1")
train_loader = torch.utils.data.DataLoader(dataset["train"], batch_size=16)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	foundHF := false
	for _, r := range rec.Recommendations {
		if strings.Contains(r.Setting, "streaming=True") {
			foundHF = true
			if r.Impact != "high" {
				t.Errorf("expected high impact for HuggingFace streaming rec, got %q", r.Impact)
			}
			break
		}
	}
	if !foundHF {
		t.Error("expected HuggingFace streaming recommendation")
	}
}

func TestOptimizeDataPipeline_NoGPUWorkload(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 0,
		CPUsPerTask: 16,
		Script: `
import pandas as pd
data = pd.read_csv("training_data.csv")
model.fit(data)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypeGenericBatch)

	// Should NOT recommend pin_memory for non-GPU workload.
	for _, r := range rec.Recommendations {
		if strings.Contains(r.Setting, "pin_memory") {
			t.Error("pin_memory should not be recommended for non-GPU workload")
		}
	}

	// Should recommend CSV to Parquet conversion.
	foundFormat := false
	for _, r := range rec.Recommendations {
		if r.Category == "format" && strings.Contains(r.Description, "Arrow/Parquet") {
			foundFormat = true
			break
		}
	}
	if !foundFormat {
		t.Error("expected CSV-to-Parquet format recommendation")
	}
}

func TestOptimizeDataPipeline_WorkerOversubscription(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:4",
		Script: `
train_loader = DataLoader(dataset, num_workers=16, batch_size=64)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	foundWarning := false
	for _, r := range rec.Recommendations {
		if strings.Contains(r.Description, "WARNING") && strings.Contains(r.Description, "oversubscription") {
			foundWarning = true
			if r.Impact != "high" {
				t.Errorf("expected high impact for oversubscription warning, got %q", r.Impact)
			}
			break
		}
	}
	if !foundWarning {
		t.Error("expected CPU oversubscription warning when num_workers=16 > CPUsPerTask=4")
	}

	if rec.EnvVars["DATALOADER_NUM_WORKERS"] != "4" {
		t.Errorf("expected corrected DATALOADER_NUM_WORKERS=4, got %q", rec.EnvVars["DATALOADER_NUM_WORKERS"])
	}
}

func TestOptimizeDataPipeline_PinMemoryMissing(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 1,
		CPUsPerTask: 4,
		GRES:        "gpu:a100:1",
		Script: `
train_loader = DataLoader(dataset, num_workers=4, pin_memory=False, prefetch_factor=2)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	foundPinMemory := false
	for _, r := range rec.Recommendations {
		if strings.Contains(r.Setting, "pin_memory=True") {
			foundPinMemory = true
			if r.Impact != "medium" {
				t.Errorf("expected medium impact for pin_memory rec, got %q", r.Impact)
			}
			break
		}
	}
	if !foundPinMemory {
		t.Error("expected pin_memory=True recommendation when pin_memory=False with GPU workload")
	}

	// Workers are already set correctly, so no worker recommendation expected.
	for _, r := range rec.Recommendations {
		if r.Category == "dataloader" && strings.Contains(r.Description, "num_workers") {
			t.Error("should not recommend changing num_workers when already set optimally")
		}
	}

	// Prefetch factor already set, so no prefetch recommendation.
	if _, ok := rec.EnvVars["DATALOADER_PREFETCH_FACTOR"]; ok {
		t.Error("should not set DATALOADER_PREFETCH_FACTOR when prefetch_factor already configured")
	}
}

func TestOptimizeDataPipeline_S3DataSource(t *testing.T) {
	spec := &slurm.JobSpec{
		Nodes:       2,
		GPUsPerNode: 8,
		CPUsPerTask: 16,
		GRES:        "gpu:h100:8",
		Script: `
import boto3
dataset_path = "s3://my-bucket/training-data/"
train_loader = DataLoader(dataset, num_workers=8, pin_memory=True, prefetch_factor=4)
for epoch in range(50):
    train(train_loader)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	if rec.CurrentBottleneck != "io" {
		t.Errorf("expected bottleneck 'io' for S3 data source, got %q", rec.CurrentBottleneck)
	}

	foundWebDataset := false
	for _, r := range rec.Recommendations {
		if strings.Contains(r.Setting, "WebDataset") {
			foundWebDataset = true
			if r.Impact != "high" {
				t.Errorf("expected high impact for WebDataset rec, got %q", r.Impact)
			}
			break
		}
	}
	if !foundWebDataset {
		t.Error("expected WebDataset recommendation for S3 data source")
	}

	// Multi-node: should recommend shared filesystem.
	foundShared := false
	for _, r := range rec.Recommendations {
		if r.Category == "caching" && strings.Contains(r.Description, "shared filesystem") {
			foundShared = true
			break
		}
	}
	if !foundShared {
		t.Error("expected shared filesystem recommendation for multi-node setup")
	}
}

func TestOptimizeDataPipeline_CombinedSpeedupCalculation(t *testing.T) {
	// Script with multiple optimization opportunities: no workers, no pin_memory,
	// no prefetch, raw images, epoch loop -> many multipliers stack up.
	spec := &slurm.JobSpec{
		Nodes:       1,
		GPUsPerNode: 4,
		CPUsPerTask: 8,
		GRES:        "gpu:a100:4",
		Script: `
from torchvision.datasets import ImageFolder
from torch.utils.data import DataLoader
dataset = ImageFolder('/data/imagenet')
train_loader = DataLoader(dataset, batch_size=32)
for epoch in range(100):
    for batch in train_loader:
        model(batch)
`,
	}

	rec := OptimizeDataPipeline(spec, slurm.WorkloadTypePyTorch)

	// Expected multipliers: workers(1.3) * pin_memory(1.07) * prefetch(1.1)
	// * FFCV(3.0) * caching(1.2) = ~5.9
	expectedMin := 1.3 * 1.07 * 1.1 * 3.0 * 1.2
	if rec.EstimatedSpeedup < expectedMin*0.95 || rec.EstimatedSpeedup > expectedMin*1.05 {
		t.Errorf("expected combined speedup ~%.2f, got %.2f", expectedMin, rec.EstimatedSpeedup)
	}

	// Verify it's multiplicative (not additive).
	if rec.EstimatedSpeedup < 4.0 {
		t.Errorf("combined speedup should be > 4x for fully unoptimized pipeline, got %.2f", rec.EstimatedSpeedup)
	}

	// Sanity: must not be unreasonably high.
	if rec.EstimatedSpeedup > 20.0 {
		t.Errorf("combined speedup %.2f seems unreasonably high", rec.EstimatedSpeedup)
	}

	_ = math.Abs(0) // ensure math import is used
}
