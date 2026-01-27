// Package sunk provides integration with CoreWeave SUNK (Slurm on Kubernetes)
package sunk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client interfaces with a SUNK cluster
type Client struct {
	// SSH connection details for SUNK login node
	LoginNode    string
	SSHUser      string
	SSHKeyPath   string
	SSHPort      int

	// REST API (if available)
	APIURL     string
	APIToken   string
	httpClient *http.Client

	// Connection pool
	sshPool    chan *sshConnection
	poolSize   int
	mu         sync.RWMutex
}

// sshConnection represents a pooled SSH connection
type sshConnection struct {
	id       int
	lastUsed time.Time
}

// ClientConfig configures the SUNK client
type ClientConfig struct {
	LoginNode   string
	SSHUser     string
	SSHKeyPath  string
	SSHPort     int
	APIURL      string
	APIToken    string
	PoolSize    int
	HTTPTimeout time.Duration
}

// NewClient creates a new SUNK client
func NewClient(config ClientConfig) (*Client, error) {
	if config.PoolSize == 0 {
		config.PoolSize = 10
	}
	if config.HTTPTimeout == 0 {
		config.HTTPTimeout = 30 * time.Second
	}
	if config.SSHPort == 0 {
		config.SSHPort = 22
	}

	client := &Client{
		LoginNode:  config.LoginNode,
		SSHUser:    config.SSHUser,
		SSHKeyPath: config.SSHKeyPath,
		SSHPort:    config.SSHPort,
		APIURL:     config.APIURL,
		APIToken:   config.APIToken,
		httpClient: &http.Client{Timeout: config.HTTPTimeout},
		sshPool:    make(chan *sshConnection, config.PoolSize),
		poolSize:   config.PoolSize,
	}

	// Initialize connection pool
	for i := 0; i < config.PoolSize; i++ {
		client.sshPool <- &sshConnection{id: i, lastUsed: time.Now()}
	}

	return client, nil
}

// ============================================
// Job Management
// ============================================

// JobInfo represents a SUNK/Slurm job
type JobInfo struct {
	JobID       string            `json:"job_id"`
	Name        string            `json:"name"`
	User        string            `json:"user"`
	Partition   string            `json:"partition"`
	State       JobState          `json:"state"`
	Nodes       int               `json:"nodes"`
	CPUs        int               `json:"cpus"`
	GPUs        int               `json:"gpus"`
	Memory      string            `json:"memory"`
	TimeLimit   time.Duration     `json:"time_limit"`
	TimeUsed    time.Duration     `json:"time_used"`
	SubmitTime  time.Time         `json:"submit_time"`
	StartTime   *time.Time        `json:"start_time,omitempty"`
	EndTime     *time.Time        `json:"end_time,omitempty"`
	NodeList    []string          `json:"node_list,omitempty"`
	ExitCode    int               `json:"exit_code,omitempty"`
	WorkDir     string            `json:"work_dir"`
	Command     string            `json:"command"`
	Environment map[string]string `json:"environment,omitempty"`

	// SUNK-specific
	KubernetesPod   string `json:"kubernetes_pod,omitempty"`
	KubernetesNode  string `json:"kubernetes_node,omitempty"`
	GPUType         string `json:"gpu_type,omitempty"`
	Priority        int    `json:"priority"`
	QOS             string `json:"qos,omitempty"`
	Account         string `json:"account,omitempty"`
	Reservation     string `json:"reservation,omitempty"`
}

// JobState and its constants are defined in sunk.go

// SubmitJob submits a job to SUNK
func (c *Client) SubmitJob(ctx context.Context, script string, options *SubmitOptions) (*JobInfo, error) {
	if options == nil {
		options = &SubmitOptions{}
	}

	// Build sbatch command
	cmd := c.buildSbatchCommand(script, options)

	output, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to submit job: %w", err)
	}

	// Parse job ID from output (format: "Submitted batch job 12345")
	jobID, err := parseJobID(output)
	if err != nil {
		return nil, fmt.Errorf("failed to parse job ID: %w", err)
	}

	// Get full job info
	return c.GetJob(ctx, jobID)
}

// SubmitOptions configures job submission
type SubmitOptions struct {
	Name        string
	Partition   string
	Nodes       int
	GPUs        int
	GPUType     string
	CPUsPerTask int
	Memory      string
	TimeLimit   time.Duration
	Account     string
	QOS         string
	Priority    int
	Reservation string
	Dependency  string
	Array       string
	Exclusive   bool
	Environment map[string]string
}

// buildSbatchCommand constructs the sbatch command
func (c *Client) buildSbatchCommand(script string, opts *SubmitOptions) string {
	var args []string
	args = append(args, "sbatch")

	if opts.Name != "" {
		args = append(args, "--job-name="+opts.Name)
	}
	if opts.Partition != "" {
		args = append(args, "--partition="+opts.Partition)
	}
	if opts.Nodes > 0 {
		args = append(args, fmt.Sprintf("--nodes=%d", opts.Nodes))
	}
	if opts.GPUs > 0 {
		if opts.GPUType != "" {
			args = append(args, fmt.Sprintf("--gres=gpu:%s:%d", opts.GPUType, opts.GPUs))
		} else {
			args = append(args, fmt.Sprintf("--gres=gpu:%d", opts.GPUs))
		}
	}
	if opts.CPUsPerTask > 0 {
		args = append(args, fmt.Sprintf("--cpus-per-task=%d", opts.CPUsPerTask))
	}
	if opts.Memory != "" {
		args = append(args, "--mem="+opts.Memory)
	}
	if opts.TimeLimit > 0 {
		args = append(args, "--time="+formatDuration(opts.TimeLimit))
	}
	if opts.Account != "" {
		args = append(args, "--account="+opts.Account)
	}
	if opts.QOS != "" {
		args = append(args, "--qos="+opts.QOS)
	}
	if opts.Priority > 0 {
		args = append(args, fmt.Sprintf("--priority=%d", opts.Priority))
	}
	if opts.Reservation != "" {
		args = append(args, "--reservation="+opts.Reservation)
	}
	if opts.Dependency != "" {
		args = append(args, "--dependency="+opts.Dependency)
	}
	if opts.Array != "" {
		args = append(args, "--array="+opts.Array)
	}
	if opts.Exclusive {
		args = append(args, "--exclusive")
	}

	// Add environment variables
	for k, v := range opts.Environment {
		args = append(args, fmt.Sprintf("--export=%s=%s", k, v))
	}

	// Add script via heredoc
	cmd := strings.Join(args, " ") + " << 'QUANTUM_EOF'\n" + script + "\nQUANTUM_EOF"
	return cmd
}

// GetJob retrieves job information
func (c *Client) GetJob(ctx context.Context, jobID string) (*JobInfo, error) {
	cmd := fmt.Sprintf("scontrol show job %s --oneliner", jobID)
	output, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to get job: %w", err)
	}

	return parseScontrolOutput(output)
}

// ListJobs lists jobs matching the filter
func (c *Client) ListJobs(ctx context.Context, filter *ClientJobFilter) ([]*JobInfo, error) {
	if filter == nil {
		filter = &ClientJobFilter{}
	}

	cmd := c.buildSqueueCommand(filter)
	output, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to list jobs: %w", err)
	}

	return parseSqueueOutput(output)
}

// ClientJobFilter filters job listings for Client operations
type ClientJobFilter struct {
	User      string
	Partition string
	States    []JobState
	Account   string
	Name      string
}

// buildSqueueCommand constructs the squeue command
func (c *Client) buildSqueueCommand(filter *ClientJobFilter) string {
	args := []string{"squeue", "--format=%i|%j|%u|%P|%T|%D|%C|%b|%m|%l|%M|%V|%S|%e|%N|%r"}

	if filter.User != "" {
		args = append(args, "--user="+filter.User)
	}
	if filter.Partition != "" {
		args = append(args, "--partition="+filter.Partition)
	}
	if len(filter.States) > 0 {
		states := make([]string, len(filter.States))
		for i, s := range filter.States {
			states[i] = string(s)
		}
		args = append(args, "--states="+strings.Join(states, ","))
	}
	if filter.Account != "" {
		args = append(args, "--account="+filter.Account)
	}
	if filter.Name != "" {
		args = append(args, "--name="+filter.Name)
	}

	return strings.Join(args, " ")
}

// CancelJob cancels a job
func (c *Client) CancelJob(ctx context.Context, jobID string) error {
	cmd := fmt.Sprintf("scancel %s", jobID)
	_, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return fmt.Errorf("failed to cancel job: %w", err)
	}
	return nil
}

// HoldJob puts a job on hold
func (c *Client) HoldJob(ctx context.Context, jobID string) error {
	cmd := fmt.Sprintf("scontrol hold %s", jobID)
	_, err := c.executeSSH(ctx, cmd)
	return err
}

// ReleaseJob releases a held job
func (c *Client) ReleaseJob(ctx context.Context, jobID string) error {
	cmd := fmt.Sprintf("scontrol release %s", jobID)
	_, err := c.executeSSH(ctx, cmd)
	return err
}

// RequeueJob requeues a job
func (c *Client) RequeueJob(ctx context.Context, jobID string) error {
	cmd := fmt.Sprintf("scontrol requeue %s", jobID)
	_, err := c.executeSSH(ctx, cmd)
	return err
}

// ============================================
// Cluster Information
// ============================================

// ClusterInfo represents SUNK cluster status
type ClusterInfo struct {
	Name           string       `json:"name"`
	ControllerHost string       `json:"controller_host"`
	Nodes          []*NodeInfo  `json:"nodes"`
	Partitions     []*Partition `json:"partitions"`
	TotalGPUs      int          `json:"total_gpus"`
	AvailableGPUs  int          `json:"available_gpus"`
	TotalCPUs      int          `json:"total_cpus"`
	AvailableCPUs  int          `json:"available_cpus"`
	QueuedJobs     int          `json:"queued_jobs"`
	RunningJobs    int          `json:"running_jobs"`
}

// NodeInfo represents a SUNK node
type NodeInfo struct {
	Name          string   `json:"name"`
	State         string   `json:"state"`
	CPUs          int      `json:"cpus"`
	AllocCPUs     int      `json:"alloc_cpus"`
	FreeCPUs      int      `json:"free_cpus"`
	Memory        int      `json:"memory_mb"`
	AllocMemory   int      `json:"alloc_memory_mb"`
	FreeMemory    int      `json:"free_memory_mb"`
	GPUs          int      `json:"gpus"`
	AllocGPUs     int      `json:"alloc_gpus"`
	FreeGPUs      int      `json:"free_gpus"`
	GPUType       string   `json:"gpu_type"`
	Partitions    []string `json:"partitions"`
	Features      []string `json:"features"`
	KubernetesNode string  `json:"kubernetes_node"`
}

// Partition represents a Slurm partition
type Partition struct {
	Name       string   `json:"name"`
	State      string   `json:"state"`
	TotalNodes int      `json:"total_nodes"`
	TotalCPUs  int      `json:"total_cpus"`
	TotalGPUs  int      `json:"total_gpus"`
	MaxTime    string   `json:"max_time"`
	DefaultTime string  `json:"default_time"`
	Nodes      []string `json:"nodes"`
	Default    bool     `json:"default"`
	MaxNodes   int      `json:"max_nodes"`
}

// GetClusterInfo retrieves cluster information
func (c *Client) GetClusterInfo(ctx context.Context) (*ClusterInfo, error) {
	info := &ClusterInfo{}

	// Get nodes
	nodes, err := c.GetNodes(ctx)
	if err != nil {
		return nil, err
	}
	info.Nodes = nodes

	// Aggregate stats
	for _, node := range nodes {
		info.TotalCPUs += node.CPUs
		info.AvailableCPUs += node.FreeCPUs
		info.TotalGPUs += node.GPUs
		info.AvailableGPUs += node.FreeGPUs
	}

	// Get partitions
	partitions, err := c.GetPartitions(ctx)
	if err != nil {
		return nil, err
	}
	info.Partitions = partitions

	// Get queue stats
	cmd := "squeue --noheader | wc -l && squeue --noheader --states=RUNNING | wc -l"
	output, err := c.executeSSH(ctx, cmd)
	if err == nil {
		lines := strings.Split(strings.TrimSpace(output), "\n")
		if len(lines) >= 2 {
			info.QueuedJobs, _ = strconv.Atoi(strings.TrimSpace(lines[0]))
			info.RunningJobs, _ = strconv.Atoi(strings.TrimSpace(lines[1]))
		}
	}

	return info, nil
}

// GetNodes retrieves all nodes
func (c *Client) GetNodes(ctx context.Context) ([]*NodeInfo, error) {
	cmd := "sinfo --Node --noheader --format='%n|%T|%c|%C|%m|%e|%G|%P|%f'"
	output, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %w", err)
	}

	return parseSinfoOutput(output)
}

// GetPartitions retrieves all partitions
func (c *Client) GetPartitions(ctx context.Context) ([]*Partition, error) {
	cmd := "scontrol show partition --oneliner"
	output, err := c.executeSSH(ctx, cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to get partitions: %w", err)
	}

	return parsePartitionsOutput(output)
}

// ============================================
// Job Logs & Output
// ============================================

// GetJobOutput retrieves job stdout/stderr
func (c *Client) GetJobOutput(ctx context.Context, jobID string) (stdout, stderr string, err error) {
	// Get job info to find output files
	job, err := c.GetJob(ctx, jobID)
	if err != nil {
		return "", "", err
	}

	// Default output file pattern
	stdoutFile := fmt.Sprintf("slurm-%s.out", jobID)
	stderrFile := fmt.Sprintf("slurm-%s.err", jobID)

	// Try to read stdout
	cmd := fmt.Sprintf("cat %s/%s 2>/dev/null || echo ''", job.WorkDir, stdoutFile)
	stdout, _ = c.executeSSH(ctx, cmd)

	// Try to read stderr
	cmd = fmt.Sprintf("cat %s/%s 2>/dev/null || echo ''", job.WorkDir, stderrFile)
	stderr, _ = c.executeSSH(ctx, cmd)

	return stdout, stderr, nil
}

// StreamJobOutput streams job output in real-time
func (c *Client) StreamJobOutput(ctx context.Context, jobID string, output chan<- string) error {
	job, err := c.GetJob(ctx, jobID)
	if err != nil {
		return err
	}

	stdoutFile := fmt.Sprintf("%s/slurm-%s.out", job.WorkDir, jobID)
	cmd := fmt.Sprintf("tail -f %s", stdoutFile)

	return c.streamSSH(ctx, cmd, output)
}

// ============================================
// SSH Execution
// ============================================

// executeSSH executes a command on the SUNK login node
func (c *Client) executeSSH(ctx context.Context, command string) (string, error) {
	// Get connection from pool
	conn := <-c.sshPool
	defer func() {
		conn.lastUsed = time.Now()
		c.sshPool <- conn
	}()

	args := []string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=10",
	}

	if c.SSHKeyPath != "" {
		args = append(args, "-i", c.SSHKeyPath)
	}
	if c.SSHPort != 22 {
		args = append(args, "-p", strconv.Itoa(c.SSHPort))
	}

	target := c.SSHUser + "@" + c.LoginNode
	args = append(args, target, command)

	cmd := exec.CommandContext(ctx, "ssh", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("ssh command failed: %w, stderr: %s", err, stderr.String())
	}

	return stdout.String(), nil
}

// streamSSH streams command output
func (c *Client) streamSSH(ctx context.Context, command string, output chan<- string) error {
	args := []string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
		"-o", "BatchMode=yes",
	}

	if c.SSHKeyPath != "" {
		args = append(args, "-i", c.SSHKeyPath)
	}
	if c.SSHPort != 22 {
		args = append(args, "-p", strconv.Itoa(c.SSHPort))
	}

	target := c.SSHUser + "@" + c.LoginNode
	args = append(args, target, command)

	cmd := exec.CommandContext(ctx, "ssh", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	go func() {
		defer close(output)
		buf := make([]byte, 4096)
		for {
			n, err := stdout.Read(buf)
			if n > 0 {
				output <- string(buf[:n])
			}
			if err != nil {
				break
			}
		}
	}()

	return cmd.Wait()
}

// ============================================
// REST API (if available)
// ============================================

// apiRequest makes a REST API request to SUNK
func (c *Client) apiRequest(ctx context.Context, method, path string, body interface{}) ([]byte, error) {
	if c.APIURL == "" {
		return nil, fmt.Errorf("SUNK API URL not configured")
	}

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.APIURL+path, bodyReader)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	if c.APIToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("API error: %s - %s", resp.Status, string(data))
	}

	return data, nil
}

// ============================================
// Parsing Helpers
// ============================================

func parseJobID(output string) (string, error) {
	re := regexp.MustCompile(`Submitted batch job (\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 2 {
		return "", fmt.Errorf("could not parse job ID from: %s", output)
	}
	return matches[1], nil
}

func parseScontrolOutput(output string) (*JobInfo, error) {
	job := &JobInfo{}
	fields := strings.Fields(output)

	for _, field := range fields {
		parts := strings.SplitN(field, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := parts[0], parts[1]

		switch key {
		case "JobId":
			job.JobID = value
		case "JobName":
			job.Name = value
		case "UserId":
			// Format: user(uid)
			if idx := strings.Index(value, "("); idx > 0 {
				job.User = value[:idx]
			} else {
				job.User = value
			}
		case "Partition":
			job.Partition = value
		case "JobState":
			job.State = JobState(value)
		case "NumNodes":
			job.Nodes, _ = strconv.Atoi(value)
		case "NumCPUs":
			job.CPUs, _ = strconv.Atoi(value)
		case "TimeLimit":
			job.TimeLimit = parseSlurmTime(value)
		case "RunTime":
			job.TimeUsed = parseSlurmTime(value)
		case "SubmitTime":
			job.SubmitTime = parseSlurmTimestamp(value)
		case "StartTime":
			if value != "Unknown" && value != "N/A" {
				t := parseSlurmTimestamp(value)
				job.StartTime = &t
			}
		case "EndTime":
			if value != "Unknown" && value != "N/A" {
				t := parseSlurmTimestamp(value)
				job.EndTime = &t
			}
		case "NodeList":
			if value != "(null)" {
				job.NodeList = expandNodeList(value)
			}
		case "ExitCode":
			// Format: 0:0
			if idx := strings.Index(value, ":"); idx > 0 {
				job.ExitCode, _ = strconv.Atoi(value[:idx])
			}
		case "WorkDir":
			job.WorkDir = value
		case "Command":
			job.Command = value
		case "Account":
			job.Account = value
		case "QOS":
			job.QOS = value
		case "Priority":
			job.Priority, _ = strconv.Atoi(value)
		case "Reservation":
			job.Reservation = value
		case "Gres":
			// Parse GPU info from gres (e.g., "gpu:a100:8")
			if strings.Contains(value, "gpu") {
				parts := strings.Split(value, ":")
				if len(parts) >= 2 {
					job.GPUs, _ = strconv.Atoi(parts[len(parts)-1])
					if len(parts) >= 3 {
						job.GPUType = parts[1]
					}
				}
			}
		}
	}

	return job, nil
}

func parseSqueueOutput(output string) ([]*JobInfo, error) {
	var jobs []*JobInfo
	lines := strings.Split(strings.TrimSpace(output), "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) < 10 {
			continue
		}

		job := &JobInfo{
			JobID:     fields[0],
			Name:      fields[1],
			User:      fields[2],
			Partition: fields[3],
			State:     JobState(fields[4]),
		}
		job.Nodes, _ = strconv.Atoi(fields[5])
		job.CPUs, _ = strconv.Atoi(fields[6])
		// fields[7] = tres-per-node (GPUs)
		job.Memory = fields[8]
		job.TimeLimit = parseSlurmTime(fields[9])
		job.TimeUsed = parseSlurmTime(fields[10])
		job.SubmitTime = parseSlurmTimestamp(fields[11])

		jobs = append(jobs, job)
	}

	return jobs, nil
}

func parseSinfoOutput(output string) ([]*NodeInfo, error) {
	var nodes []*NodeInfo
	lines := strings.Split(strings.TrimSpace(output), "\n")

	for _, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) < 8 {
			continue
		}

		node := &NodeInfo{
			Name:  strings.TrimSpace(fields[0]),
			State: strings.TrimSpace(fields[1]),
		}
		node.CPUs, _ = strconv.Atoi(strings.TrimSpace(fields[2]))

		// Parse CPU allocation (format: A/I/O/T)
		cpuAlloc := strings.Split(fields[3], "/")
		if len(cpuAlloc) >= 4 {
			node.AllocCPUs, _ = strconv.Atoi(cpuAlloc[0])
			node.FreeCPUs = node.CPUs - node.AllocCPUs
		}

		node.Memory, _ = strconv.Atoi(strings.TrimSpace(fields[4]))
		node.FreeMemory, _ = strconv.Atoi(strings.TrimSpace(fields[5]))
		node.AllocMemory = node.Memory - node.FreeMemory

		// Parse GRES (format: gpu:a100:8)
		gres := strings.TrimSpace(fields[6])
		if strings.Contains(gres, "gpu") {
			parts := strings.Split(gres, ":")
			if len(parts) >= 3 {
				node.GPUType = parts[1]
				node.GPUs, _ = strconv.Atoi(parts[2])
			} else if len(parts) >= 2 {
				node.GPUs, _ = strconv.Atoi(parts[1])
			}
		}

		// Partitions
		if fields[7] != "" {
			node.Partitions = strings.Split(fields[7], ",")
		}

		// Features
		if len(fields) > 8 && fields[8] != "" {
			node.Features = strings.Split(fields[8], ",")
		}

		nodes = append(nodes, node)
	}

	return nodes, nil
}

func parsePartitionsOutput(output string) ([]*Partition, error) {
	var partitions []*Partition
	entries := strings.Split(output, "\n\n")

	for _, entry := range entries {
		if strings.TrimSpace(entry) == "" {
			continue
		}

		partition := &Partition{}
		fields := strings.Fields(entry)

		for _, field := range fields {
			parts := strings.SplitN(field, "=", 2)
			if len(parts) != 2 {
				continue
			}
			key, value := parts[0], parts[1]

			switch key {
			case "PartitionName":
				partition.Name = value
			case "State":
				partition.State = value
			case "TotalNodes":
				partition.TotalNodes, _ = strconv.Atoi(value)
			case "TotalCPUs":
				partition.TotalCPUs, _ = strconv.Atoi(value)
			case "MaxTime":
				partition.MaxTime = value
			case "DefaultTime":
				partition.DefaultTime = value
			case "Nodes":
				partition.Nodes = expandNodeList(value)
			case "Default":
				partition.Default = value == "YES"
			case "MaxNodes":
				if value != "UNLIMITED" {
					partition.MaxNodes, _ = strconv.Atoi(value)
				}
			}
		}

		if partition.Name != "" {
			partitions = append(partitions, partition)
		}
	}

	return partitions, nil
}

// parseSlurmTime parses Slurm time format (D-HH:MM:SS or HH:MM:SS)
func parseSlurmTime(s string) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" || s == "UNLIMITED" || s == "INVALID" {
		return 0
	}

	var days, hours, minutes, seconds int

	if strings.Contains(s, "-") {
		parts := strings.SplitN(s, "-", 2)
		days, _ = strconv.Atoi(parts[0])
		s = parts[1]
	}

	timeParts := strings.Split(s, ":")
	switch len(timeParts) {
	case 3:
		hours, _ = strconv.Atoi(timeParts[0])
		minutes, _ = strconv.Atoi(timeParts[1])
		seconds, _ = strconv.Atoi(timeParts[2])
	case 2:
		minutes, _ = strconv.Atoi(timeParts[0])
		seconds, _ = strconv.Atoi(timeParts[1])
	case 1:
		seconds, _ = strconv.Atoi(timeParts[0])
	}

	return time.Duration(days)*24*time.Hour +
		time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second
}

// parseSlurmTimestamp parses Slurm timestamp format
func parseSlurmTimestamp(s string) time.Time {
	s = strings.TrimSpace(s)
	formats := []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		time.RFC3339,
	}

	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t
		}
	}

	return time.Time{}
}

// formatDuration formats duration for Slurm (D-HH:MM:SS)
func formatDuration(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if days > 0 {
		return fmt.Sprintf("%d-%02d:%02d:%02d", days, hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

// expandNodeList expands Slurm node list notation (node[1-3] -> [node1, node2, node3])
func expandNodeList(nodeList string) []string {
	// Simple implementation - handles basic patterns
	var nodes []string

	re := regexp.MustCompile(`([a-zA-Z0-9-]+)\[(\d+)-(\d+)\]`)
	matches := re.FindStringSubmatch(nodeList)

	if len(matches) == 4 {
		prefix := matches[1]
		start, _ := strconv.Atoi(matches[2])
		end, _ := strconv.Atoi(matches[3])

		for i := start; i <= end; i++ {
			nodes = append(nodes, fmt.Sprintf("%s%d", prefix, i))
		}
	} else {
		// Not a range, split by comma
		nodes = strings.Split(nodeList, ",")
	}

	return nodes
}

// Close closes the client
func (c *Client) Close() error {
	close(c.sshPool)
	return nil
}
