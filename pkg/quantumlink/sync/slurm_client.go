// Package sync provides actual Slurm REST API client implementation
// This is the production client for communicating with slurmrestd
package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"crypto/tls"

	"go.uber.org/zap"
)

// SlurmRESTClientImpl is the actual implementation of SlurmClient using slurmrestd
type SlurmRESTClientImpl struct {
	mu            sync.RWMutex
	logger        *zap.Logger
	config        *SlurmClientConfig
	httpClient    *http.Client
	jwtToken      string

	// Connection pool
	connPool      map[string]*http.Client
}

// SlurmClientConfig holds Slurm REST client configuration
type SlurmClientConfig struct {
	// Server endpoints
	Endpoint      string `json:"endpoint" env:"SLURM_REST_ENDPOINT" default:"http://localhost:6820"`
	OpenAPIVersion string `json:"openapi_version" env:"SLURM_OPENAPI_VERSION" default:"v0.0.40"`

	// Authentication
	JWTKeyFile    string `json:"jwt_key_file" env:"SLURM_JWT_KEY_FILE"`
	JWTToken      string `json:"jwt_token" env:"SLURM_JWT_TOKEN"`
	User          string `json:"user" env:"SLURM_USER" default:"slurm"`

	// Timeouts
	DialTimeout   time.Duration `json:"dial_timeout" default:"10s"`
	RequestTimeout time.Duration `json:"request_timeout" default:"30s"`
	KeepAlive     time.Duration `json:"keep_alive" default:"30s"`

	// Retry
	MaxRetries    int           `json:"max_retries" default:"3"`
	RetryDelay    time.Duration `json:"retry_delay" default:"1s"`

	// TLS
	TLSCertFile   string `json:"tls_cert_file" env:"SLURM_TLS_CERT"`
	TLSKeyFile    string `json:"tls_key_file" env:"SLURM_TLS_KEY"`
	TLSCAFile     string `json:"tls_ca_file" env:"SLURM_TLS_CA"`
	InsecureSkip  bool          `json:"insecure_skip_verify" env:"SLURM_INSECURE"`
}

// NewSlurmRESTClientImpl creates a new Slurm REST client
func NewSlurmRESTClientImpl(config *SlurmClientConfig, logger *zap.Logger) (*SlurmRESTClientImpl, error) {
	if config == nil {
		config = &SlurmClientConfig{}
	}

	// Load JWT token
	jwtToken := config.JWTToken
	if jwtToken == "" && config.JWTKeyFile != "" {
		token, err := loadJWTToken(config.JWTKeyFile)
		if err != nil {
			return nil, fmt.Errorf("failed to load JWT token: %w", err)
		}
		jwtToken = token
	}

	// Create HTTP client with proper settings
	httpClient := &http.Client{
		Timeout: config.RequestTimeout,
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout:   config.DialTimeout,
				KeepAlive: config.KeepAlive,
			}).DialContext,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   10,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: config.InsecureSkip,
			},
		},
	}

	client := &SlurmRESTClientImpl{
		config:     config,
		httpClient: httpClient,
		jwtToken:   jwtToken,
		logger:     logger.Named("slurm_rest_client"),
		connPool:   make(map[string]*http.Client),
	}

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := client.ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to connect to slurmrestd: %w", err)
	}

	logger.Info("Slurm REST client initialized",
		zap.String("endpoint", config.Endpoint),
		zap.String("version", config.OpenAPIVersion),
	)

	return client, nil
}

// SubmitJob submits a job to Slurm
func (c *SlurmRESTClientImpl) SubmitJob(ctx context.Context, job *SlurmJobSpec) (uint32, error) {
	c.logger.Debug("Submitting job to Slurm",
		zap.String("name", job.Name),
		zap.Int("num_nodes", job.NumNodes),
	)

	// Build job submission request
	req := SlurmJobSubmitRequest{
		Script:       job.Script,
		Jobs: []SlurmJobSpec{
			{
				Partition:    job.Partition,
				Name:         job.Name,
				NumNodes:     job.NumNodes,
				NumCPUs:      job.NumCPUs,
				NumTasks:     job.NumTasks,
				MemoryPerCPU: job.MemoryPerCPU,
				MemoryPerGPU: job.MemoryPerGPU,
				MinCPUs:      job.NumCPUs,
			},
		},
	}

	// Add constraints
	if job.Constraints != nil {
		if job.Constraints.Contiguous {
			req.Jobs[0].Contiguous = true
		}
		if len(job.Constraints.Nodes) > 0 {
			req.Jobs[0].Nodes = job.Constraints.Nodes
		}
		if len(job.Constraints.Exclude) > 0 {
			req.Jobs[0].Exclude = job.Constraints.Exclude
		}
		if job.Constraints.NVLink {
			req.Jobs[0].GRES = "gpu:nvlink:1"
		}
	}

	// Marshal request
	data, err := json.Marshal(req)
	if err != nil {
		return 0, fmt.Errorf("failed to marshal job request: %w", err)
	}

	// Send request
	url := fmt.Sprintf("%s/slurm/%s/job/submit", c.config.Endpoint, c.config.OpenAPIVersion)
	resp, err := c.doRequest(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return 0, fmt.Errorf("failed to submit job: %w", err)
	}
	defer resp.Body.Close()

	// Parse response
	var result SlurmJobSubmitResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return 0, fmt.Errorf("failed to decode response: %w", err)
	}

	if result.ErrorCode != 0 {
		return 0, fmt.Errorf("job submission failed: %s", result.Error)
	}

	jobID := result.JobID
	if jobID > 0 {
		c.logger.Info("Job submitted to Slurm",
			zap.Uint32("job_id", jobID),
			zap.String("name", job.Name),
		)
		return jobID, nil
	}

	return 0, fmt.Errorf("no job ID returned")
}

// CancelJob cancels a job
func (c *SlurmRESTClientImpl) CancelJob(ctx context.Context, jobID uint32) error {
	c.logger.Debug("Cancelling job", zap.Uint32("job_id", jobID))

	url := fmt.Sprintf("%s/slurm/%s/job/%d", c.config.Endpoint, c.config.OpenAPIVersion, jobID)
	resp, err := c.doRequest(ctx, "DELETE", url, nil)
	if err != nil {
		return fmt.Errorf("failed to cancel job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("cancel failed with status %d", resp.StatusCode)
	}

	c.logger.Info("Job cancelled", zap.Uint32("job_id", jobID))
	return nil
}

// GetJob retrieves job information
func (c *SlurmRESTClientImpl) GetJob(ctx context.Context, jobID uint32) (*SlurmJobInfo, error) {
	url := fmt.Sprintf("%s/slurm/%s/job/%d", c.config.Endpoint, c.config.OpenAPIVersion, jobID)
	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get job failed with status %d", resp.StatusCode)
	}

	var result struct {
		Jobs []SlurmJobInfo `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(result.Jobs) == 0 {
		return nil, ErrNotFound
	}

	return &result.Jobs[0], nil
}

// ListJobs lists all jobs
func (c *SlurmRESTClientImpl) ListJobs(ctx context.Context) ([]*SlurmJobInfo, error) {
	url := fmt.Sprintf("%s/slurm/%s/jobs", c.config.Endpoint, c.config.OpenAPIVersion)
	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list jobs failed with status %d", resp.StatusCode)
	}

	var result struct {
		Jobs []SlurmJobInfo `json:"jobs"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	jobs := make([]*SlurmJobInfo, len(result.Jobs))
	for i := range result.Jobs {
		jobs[i] = &result.Jobs[i]
	}

	return jobs, nil
}

// UpdateJob updates a job
func (c *SlurmRESTClientImpl) UpdateJob(ctx context.Context, jobID uint32, update *SlurmJobUpdate) error {
	// Build update request
	req := make(map[string]interface{})

	if update.Priority != nil {
		req["priority"] = *update.Priority
	}

	if update.TimeLimit != nil {
		req["time_limit"] = update.TimeLimit.String()
	}

	if update.NumNodes != nil {
		req["num_nodes"] = *update.NumNodes
	}

	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal update: %w", err)
	}

	url := fmt.Sprintf("%s/slurm/%s/job/%d", c.config.Endpoint, c.config.OpenAPIVersion, jobID)
	resp, err := c.doRequest(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to update job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("update failed with status %d", resp.StatusCode)
	}

	c.logger.Info("Job updated", zap.Uint32("job_id", jobID))
	return nil
}

// GetNode gets node information
func (c *SlurmRESTClientImpl) GetNode(ctx context.Context, nodeName string) (*SlurmNode, error) {
	url := fmt.Sprintf("%s/slurm/%s/node/%s", c.config.Endpoint, c.config.OpenAPIVersion, nodeName)
	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get node failed with status %d", resp.StatusCode)
	}

	var result struct {
		Nodes []SlurmNode `json:"nodes"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(result.Nodes) == 0 {
		return nil, ErrNotFound
	}

	return &result.Nodes[0], nil
}

// UpdateNodeStatus updates node status
func (c *SlurmRESTClientImpl) UpdateNodeStatus(ctx context.Context, nodeName string, status string) error {
	// This would require Slurm admin operations
	// For now, return not implemented
	return fmt.Errorf("node status update not implemented via REST API")
}

// doRequest performs an HTTP request with retry logic
func (c *SlurmRESTClientImpl) doRequest(ctx context.Context, method, url string, body io.Reader) (*http.Response, error) {
	var lastErr error

	for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
		if attempt > 0 {
			c.logger.Debug("Retrying request",
				zap.Int("attempt", attempt),
				zap.Error(lastErr),
			)
			time.Sleep(c.config.RetryDelay)
		}

		// Create request
		req, err := http.NewRequestWithContext(ctx, method, url, body)
		if err != nil {
			return nil, fmt.Errorf("failed to create request: %w", err)
		}

		// Add authentication headers
		c.addAuthHeaders(req)

		// Add user header
		if c.config.User != "" {
			req.Header.Set("X-SLURM-USER-NAME", c.config.User)
		}

		// Set content type for POST/PUT
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		// Send request
		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		// Check for retryable status codes
		if resp.StatusCode == http.StatusTooManyRequests ||
			resp.StatusCode >= 500 {
			resp.Body.Close()
			lastErr = fmt.Errorf("server returned %d", resp.StatusCode)
			continue
		}

		return resp, nil
	}

	return nil, fmt.Errorf("request failed after %d attempts: %w", c.config.MaxRetries, lastErr)
}

// addAuthHeaders adds authentication headers to the request
func (c *SlurmRESTClientImpl) addAuthHeaders(req *http.Request) {
	if c.jwtToken != "" {
		// Use JWT token
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.jwtToken))
		req.Header.Set("X-SLURM-USER-TOKEN", c.jwtToken)
	}
}

// ping tests the connection to slurmrestd
func (c *SlurmRESTClientImpl) ping(ctx context.Context) error {
	url := fmt.Sprintf("%s/slurm/%s/ping", c.config.Endpoint, c.config.OpenAPIVersion)
	resp, err := c.doRequest(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ping failed with status %d", resp.StatusCode)
	}

	return nil
}

// loadJWTToken loads JWT token from file
func loadJWTToken(keyFile string) (string, error) {
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return "", fmt.Errorf("failed to read key file: %w", err)
	}

	// Remove any whitespace
	token := strings.TrimSpace(string(data))

	// Validate JWT format (basic check)
	if !strings.HasPrefix(token, "eyJ") {
		return "", fmt.Errorf("invalid JWT token format")
	}

	return token, nil
}

// SlurmJobSpec defines a Slurm job specification for REST API submission
type SlurmJobSpec struct {
	Name            string            `json:"name"`
	Script          string            `json:"script"`
	Partition       string            `json:"partition"`
	NumNodes        int               `json:"num_nodes"`
	NumCPUs         int               `json:"num_cpus"`
	NumGPUs         int               `json:"num_gpus"`
	NumTasks        int               `json:"num_tasks"`
	MinCPUs         int               `json:"min_cpus,omitempty"`
	MemoryPerCPU    int               `json:"memory_per_cpu"`
	MemoryPerGPU    int               `json:"memory_per_gpu"`
	TimeLimit       time.Duration     `json:"time_limit"`
	WorkingDir      string            `json:"working_dir"`
	Environment     map[string]string `json:"environment"`
	StdOut          string            `json:"std_out"`
	StdErr          string            `json:"std_err"`
	Constraints     *SlurmConstraints `json:"constraints,omitempty"`
	Contiguous      bool              `json:"contiguous,omitempty"`
	Nodes           []string          `json:"nodes,omitempty"`
	Exclude         []string          `json:"exclude,omitempty"`
	GRES            string            `json:"gres,omitempty"`
}

// SlurmConstraints defines Slurm job constraints
type SlurmConstraints struct {
	Contiguous bool     `json:"contiguous,omitempty"`
	Nodes      []string `json:"nodes,omitempty"`
	Exclude    []string `json:"exclude,omitempty"`
	NVLink     bool     `json:"nvlink,omitempty"`
}

// SlurmJobUpdate defines a Slurm job update request
type SlurmJobUpdate struct {
	Priority        *int32         `json:"priority,omitempty"`
	TimeLimit       *time.Duration `json:"time_limit,omitempty"`
	NumNodes        *int           `json:"num_nodes,omitempty"`
	Comment         *string        `json:"comment,omitempty"`
}

// SlurmJobSubmitRequest represents a job submission request
type SlurmJobSubmitRequest struct {
	Script string        `json:"script"`
	Jobs   []SlurmJobSpec `json:"jobs"`
}

// SlurmJobSubmitResponse represents a job submission response
type SlurmJobSubmitResponse struct {
	JobID     uint32 `json:"job_id"`
	ErrorCode int    `json:"error_code"`
	Error     string `json:"error"`
}

// SlurmJobInfo represents detailed job information from Slurm
type SlurmJobInfo struct {
	JobID             uint32              `json:"job_id"`
	User              string              `json:"user"`
	Name              string              `json:"job_name"`
	State             string              `json:"job_state"`
	Partition         string              `json:"partition"`
	NumCPUs           int                 `json:"cpus"`
	NumNodes          int                 `json:"nodes"`
	NumTasks          int                 `json:"ntasks"`
	StartTime         int64               `json:"start_time"`
	EndTime           int64               `json:"end_time"`
	SubmitTime        int64               `json:"submit_time"`
	RunningTime       int64               `json:"run_time"`
	TimeLimit         int64               `json:"time_limit"`
	ExitCode          int32               `json:"exit_code"`
	ExitStatus        string              `json:"exit_status"`
	WorkDir           string              `json:"work_dir"`
	AllocatedNodes    []string            `json:"allocated_nodes"`
	AllocatedCPUs     []string            `json:"allocated_cpus"`
	Priority          int32               `json:"priority"`
}
