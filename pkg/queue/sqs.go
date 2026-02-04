// Package queue provides async job ingestion via cloud message queues.
// SQS-based submission decouples the CLI from the K8s API, enabling
// burst submissions, rate limiting, retry logic, and cross-region routing.
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

// JobMessage represents a job submitted to the queue.
type JobMessage struct {
	JobID        string            `json:"job_id"`
	ScriptPath   string            `json:"script_path"`
	ScriptContent string           `json:"script_content"`
	User         string            `json:"user"`
	Priority     int               `json:"priority"`
	Namespace    string            `json:"namespace"`
	ImageOverride string           `json:"image_override,omitempty"`
	SubmittedAt  time.Time         `json:"submitted_at"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

// QueueReceipt is returned to the caller after an async submission.
type QueueReceipt struct {
	MessageID string    `json:"message_id"`
	QueueURL  string    `json:"queue_url"`
	JobID     string    `json:"job_id"`
	Timestamp time.Time `json:"timestamp"`
}

// SQSConfig holds configuration for the SQS queue.
type SQSConfig struct {
	QueueURL          string        `yaml:"queue_url"`
	Region            string        `yaml:"region"`
	DeadLetterQueue   string        `yaml:"dead_letter_queue"`
	MaxReceiveCount   int           `yaml:"max_receive_count"`   // DLQ threshold
	VisibilityTimeout time.Duration `yaml:"visibility_timeout"`
	PollInterval      time.Duration `yaml:"poll_interval"`
	MaxWorkers        int           `yaml:"max_workers"`
}

// DefaultSQSConfig returns sensible defaults.
func DefaultSQSConfig() *SQSConfig {
	return &SQSConfig{
		Region:            "us-east-1",
		MaxReceiveCount:   3,
		VisibilityTimeout: 5 * time.Minute,
		PollInterval:      15 * time.Second,
		MaxWorkers:        20,
	}
}

// SQSClient wraps the AWS SQS client for job queue operations.
type SQSClient struct {
	client *sqs.Client
	config *SQSConfig
}

// NewSQSClient creates a new SQS client with the given config.
func NewSQSClient(ctx context.Context, sqsCfg *SQSConfig) (*SQSClient, error) {
	if sqsCfg == nil {
		sqsCfg = DefaultSQSConfig()
	}

	awsCfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(sqsCfg.Region))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	return &SQSClient{
		client: sqs.NewFromConfig(awsCfg),
		config: sqsCfg,
	}, nil
}

// Submit sends a job message to the SQS queue and returns a receipt.
func (c *SQSClient) Submit(ctx context.Context, msg *JobMessage) (*QueueReceipt, error) {
	if msg.SubmittedAt.IsZero() {
		msg.SubmittedAt = time.Now()
	}

	body, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal job message: %w", err)
	}

	// Use priority as a message attribute for SQS priority routing
	attrs := map[string]types.MessageAttributeValue{
		"Priority": {
			DataType:    aws.String("Number"),
			StringValue: aws.String(fmt.Sprintf("%d", msg.Priority)),
		},
		"User": {
			DataType:    aws.String("String"),
			StringValue: aws.String(msg.User),
		},
		"JobID": {
			DataType:    aws.String("String"),
			StringValue: aws.String(msg.JobID),
		},
	}

	result, err := c.client.SendMessage(ctx, &sqs.SendMessageInput{
		QueueUrl:          &c.config.QueueURL,
		MessageBody:       aws.String(string(body)),
		MessageAttributes: attrs,
	})
	if err != nil {
		return nil, fmt.Errorf("SQS send failed: %w", err)
	}

	return &QueueReceipt{
		MessageID: *result.MessageId,
		QueueURL:  c.config.QueueURL,
		JobID:     msg.JobID,
		Timestamp: msg.SubmittedAt,
	}, nil
}

// Receive polls the queue for pending job messages.
func (c *SQSClient) Receive(ctx context.Context, maxMessages int) ([]*JobMessage, error) {
	if maxMessages <= 0 || maxMessages > 10 {
		maxMessages = 10 // SQS max per request
	}

	result, err := c.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:              &c.config.QueueURL,
		MaxNumberOfMessages:   int32(maxMessages),
		WaitTimeSeconds:       20, // Long polling
		VisibilityTimeout:     int32(c.config.VisibilityTimeout.Seconds()),
		MessageAttributeNames: []string{"All"},
	})
	if err != nil {
		return nil, fmt.Errorf("SQS receive failed: %w", err)
	}

	var messages []*JobMessage
	for _, sqsMsg := range result.Messages {
		var msg JobMessage
		if err := json.Unmarshal([]byte(*sqsMsg.Body), &msg); err != nil {
			// Log and skip malformed messages
			continue
		}
		messages = append(messages, &msg)
	}

	return messages, nil
}

// Delete removes a processed message from the queue.
func (c *SQSClient) Delete(ctx context.Context, receiptHandle string) error {
	_, err := c.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      &c.config.QueueURL,
		ReceiptHandle: &receiptHandle,
	})
	if err != nil {
		return fmt.Errorf("SQS delete failed: %w", err)
	}
	return nil
}

// GetQueueDepth returns the approximate number of messages in the queue.
func (c *SQSClient) GetQueueDepth(ctx context.Context) (int, error) {
	result, err := c.client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl: &c.config.QueueURL,
		AttributeNames: []types.QueueAttributeName{
			types.QueueAttributeNameApproximateNumberOfMessages,
		},
	})
	if err != nil {
		return 0, fmt.Errorf("failed to get queue attributes: %w", err)
	}

	countStr, ok := result.Attributes[string(types.QueueAttributeNameApproximateNumberOfMessages)]
	if !ok {
		return 0, nil
	}

	var count int
	fmt.Sscanf(countStr, "%d", &count)
	return count, nil
}
