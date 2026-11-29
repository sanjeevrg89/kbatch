package main

import (
	"testing"

	"github.com/sanjeevrg89/kbatch/pkg/slurm"
	"github.com/sanjeevrg89/kbatch/pkg/translate"
)

func TestWaitConditionForWorkload(t *testing.T) {
	cases := []struct {
		wt   slurm.WorkloadType
		want string
	}{
		{slurm.WorkloadTypeGenericBatch, "condition=complete"},
		{slurm.WorkloadTypeJobSet, "condition=Completed"},
		{slurm.WorkloadTypeLeaderWorkerSet, "condition=Available"},
		{slurm.WorkloadTypeTrainJob, "condition=Complete"},
		{slurm.WorkloadTypevLLM, "condition=available"},
		{slurm.WorkloadTypeKServe, "condition=Ready"},
		{slurm.WorkloadTypeRayServe, "condition=Ready"},
		{slurm.WorkloadTypePyTorch, "condition=Succeeded"},
		{slurm.WorkloadTypeMPI, "condition=Succeeded"},
	}

	for _, tc := range cases {
		if got := waitConditionForWorkload(tc.wt); got != tc.want {
			t.Errorf("waitConditionForWorkload(%v) = %q, want %q", tc.wt, got, tc.want)
		}
	}
}

func TestExtractResourceIdentity_ModernAI(t *testing.T) {
	spec := &slurm.JobSpec{Name: "dist-test", Nodes: 2, CPUsPerTask: 1, Memory: "256M", Script: "echo ok"}
	for _, tc := range []struct {
		wt       slurm.WorkloadType
		wantKind string
	}{
		{slurm.WorkloadTypeJobSet, "JobSet"},
		{slurm.WorkloadTypeLeaderWorkerSet, "LeaderWorkerSet"},
		{slurm.WorkloadTypeTrainJob, "TrainJob"},
	} {
		obj, err := translate.TranslateJob(spec, tc.wt)
		if err != nil {
			t.Fatalf("TranslateJob(%v) failed: %v", tc.wt, err)
		}
		kind, name := extractResourceIdentity(obj)
		if kind != tc.wantKind || name != "dist-test" {
			t.Errorf("extractResourceIdentity(%v) = (%q, %q), want (%q, %q)", tc.wt, kind, name, tc.wantKind, "dist-test")
		}
	}
}
