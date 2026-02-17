// Package agent provides cluster agent functionality
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ControlPlaneClient handles communication with the Quantum control plane
type ControlPlaneClient struct {
	baseURL    string
	token      string
	clusterID  string
	httpClient *http.Client
}

// NewControlPlaneClient creates a new control plane client
func NewControlPlaneClient(baseURL, token, clusterID string) *ControlPlaneClient {
	return &ControlPlaneClient{
		baseURL:   baseURL,
		token:     token,
		clusterID: clusterID,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Register registers this cluster with the control plane
func (c *ControlPlaneClient) Register(ctx context.Context, status *ClusterStatus) error {
	return c.doRequest(ctx, "POST", "/v1/clusters/register", status, nil)
}

// Heartbeat sends a heartbeat to the control plane
func (c *ControlPlaneClient) Heartbeat(ctx context.Context, status *ClusterStatus) error {
	return c.doRequest(ctx, "POST", "/v1/clusters/heartbeat", status, nil)
}

// GetJobAssignments retrieves new job assignments for this cluster
func (c *ControlPlaneClient) GetJobAssignments(ctx context.Context) ([]*JobAssignment, error) {
	var assignments []*JobAssignment
	err := c.doRequest(ctx, "GET", fmt.Sprintf("/v1/clusters/%s/jobs/pending", c.clusterID), nil, &assignments)
	if err != nil {
		return nil, err
	}
	return assignments, nil
}

// UpdateJobStatus updates the status of a job
func (c *ControlPlaneClient) UpdateJobStatus(ctx context.Context, status *JobStatusUpdate) error {
	return c.doRequest(ctx, "POST", "/v1/jobs/status", status, nil)
}

// ReportMetrics reports cluster metrics to the control plane
func (c *ControlPlaneClient) ReportMetrics(ctx context.Context, report *MetricsReport) error {
	return c.doRequest(ctx, "POST", "/v1/clusters/metrics", report, nil)
}

// StreamLogs streams job logs to the control plane
func (c *ControlPlaneClient) StreamLogs(ctx context.Context, entries []LogEntry) error {
	return c.doRequest(ctx, "POST", "/v1/jobs/logs", entries, nil)
}

// AcknowledgeJob acknowledges that a job assignment has been received
func (c *ControlPlaneClient) AcknowledgeJob(ctx context.Context, jobID string) error {
	return c.doRequest(ctx, "POST", fmt.Sprintf("/v1/jobs/%s/ack", jobID), map[string]string{
		"cluster_id": c.clusterID,
	}, nil)
}

// doRequest performs an HTTP request to the control plane
func (c *ControlPlaneClient) doRequest(ctx context.Context, method, path string, body interface{}, result interface{}) error {
	url := c.baseURL + path

	var bodyReader io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("failed to marshal request body: %w", err)
		}
		bodyReader = bytes.NewReader(jsonBody)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-Cluster-ID", c.clusterID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("control plane returned error %d: %s", resp.StatusCode, string(body))
	}

	if result != nil && resp.StatusCode == http.StatusOK {
		if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
			return fmt.Errorf("failed to decode response: %w", err)
		}
	}

	return nil
}
