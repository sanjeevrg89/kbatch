package queue

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDefaultSQSConfig(t *testing.T) {
	cfg := DefaultSQSConfig()
	if cfg.Region != "us-east-1" {
		t.Errorf("Expected default region us-east-1, got %s", cfg.Region)
	}
	if cfg.MaxReceiveCount != 3 {
		t.Errorf("Expected MaxReceiveCount=3, got %d", cfg.MaxReceiveCount)
	}
	if cfg.VisibilityTimeout != 5*time.Minute {
		t.Errorf("Expected VisibilityTimeout=5m, got %v", cfg.VisibilityTimeout)
	}
	if cfg.PollInterval != 15*time.Second {
		t.Errorf("Expected PollInterval=15s, got %v", cfg.PollInterval)
	}
	if cfg.MaxWorkers != 20 {
		t.Errorf("Expected MaxWorkers=20, got %d", cfg.MaxWorkers)
	}
}

func TestJobMessage_Serialization(t *testing.T) {
	msg := &JobMessage{
		JobID:         "job-123",
		ScriptPath:    "/path/to/train.sh",
		ScriptContent: "#!/bin/bash\ntorchrun train.py",
		User:          "testuser",
		Priority:      5,
		Namespace:     "default",
		ImageOverride: "pytorch/pytorch:latest",
		SubmittedAt:   time.Now(),
		Metadata: map[string]string{
			"team":    "ml",
			"project": "llm-training",
		},
	}

	data, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("Failed to marshal: %v", err)
	}

	var decoded JobMessage
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Failed to unmarshal: %v", err)
	}

	if decoded.JobID != msg.JobID {
		t.Errorf("JobID mismatch: got %s, want %s", decoded.JobID, msg.JobID)
	}
	if decoded.User != msg.User {
		t.Errorf("User mismatch: got %s, want %s", decoded.User, msg.User)
	}
	if decoded.Priority != msg.Priority {
		t.Errorf("Priority mismatch: got %d, want %d", decoded.Priority, msg.Priority)
	}
	if decoded.Metadata["team"] != "ml" {
		t.Errorf("Metadata team mismatch: got %s", decoded.Metadata["team"])
	}
}

func TestQueueReceipt_Serialization(t *testing.T) {
	receipt := &QueueReceipt{
		MessageID: "msg-abc123",
		QueueURL:  "https://sqs.us-east-1.amazonaws.com/123456/quantum-jobs",
		JobID:     "job-456",
		Timestamp: time.Now(),
	}

	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatalf("Failed to marshal receipt: %v", err)
	}

	var decoded QueueReceipt
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Failed to unmarshal receipt: %v", err)
	}

	if decoded.MessageID != receipt.MessageID {
		t.Errorf("MessageID mismatch: got %s, want %s", decoded.MessageID, receipt.MessageID)
	}
	if decoded.QueueURL != receipt.QueueURL {
		t.Errorf("QueueURL mismatch: got %s, want %s", decoded.QueueURL, receipt.QueueURL)
	}
}
