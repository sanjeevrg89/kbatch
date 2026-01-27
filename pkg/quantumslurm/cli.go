// Package quantumslurm provides a Slurm-compatible interface for Kubernetes
package quantumslurm

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

// CLI provides Slurm-compatible command-line interface
type CLI struct {
	bridge *Bridge
	output io.Writer
}

// NewCLI creates a new Slurm-compatible CLI
func NewCLI(bridge *Bridge) *CLI {
	return &CLI{
		bridge: bridge,
		output: os.Stdout,
	}
}

// SetOutput sets the output writer for CLI commands
func (c *CLI) SetOutput(w io.Writer) {
	c.output = w
}

// Sbatch submits a batch job (Slurm sbatch compatible)
func (c *CLI) Sbatch(ctx context.Context, args SbatchArgs) (string, error) {
	// Parse script file if provided
	var script string
	if args.ScriptPath != "" {
		data, err := os.ReadFile(args.ScriptPath)
		if err != nil {
			return "", fmt.Errorf("failed to read script: %w", err)
		}
		script = string(data)
	}

	// Build job request
	req := SlurmJobRequest{
		Name:           args.JobName,
		Script:         script,
		Partition:      args.Partition,
		Account:        args.Account,
		NumNodes:       args.Nodes,
		NumTasks:       args.Ntasks,
		TasksPerNode:   args.NtasksPerNode,
		CPUsPerTask:    args.CpusPerTask,
		GPUs:           args.Gpus,
		GPUsPerNode:    args.GpusPerNode,
		GPUsPerTask:    args.GpusPerTask,
		Memory:         args.Memory,
		TimeLimit:      args.TimeLimit,
		Output:         args.Output,
		Error:          args.Error,
		WorkDir:        args.Chdir,
		Environment:    args.Environment,
		Constraint:     args.Constraint,
		QOS:            args.QOS,
		Priority:       args.Priority,
		ExclusiveNode:  args.Exclusive,
		ArraySpec:      args.Array,
		Dependency:     args.Dependency,
		MailUser:       args.MailUser,
		MailType:       args.MailType,
		Comment:        args.Comment,
	}

	// Submit via bridge
	jobID, err := c.bridge.Sbatch(ctx, req)
	if err != nil {
		return "", err
	}

	fmt.Fprintf(c.output, "Submitted batch job %s\n", jobID)
	return jobID, nil
}

// SbatchArgs contains arguments for sbatch command
type SbatchArgs struct {
	// Basic job parameters
	ScriptPath    string
	JobName       string   // -J, --job-name
	Partition     string   // -p, --partition
	Account       string   // -A, --account

	// Resource allocation
	Nodes         int      // -N, --nodes
	Ntasks        int      // -n, --ntasks
	NtasksPerNode int      // --ntasks-per-node
	CpusPerTask   int      // -c, --cpus-per-task
	Gpus          int      // -G, --gpus
	GpusPerNode   int      // --gpus-per-node
	GpusPerTask   int      // --gpus-per-task
	Memory        string   // --mem
	TimeLimit     string   // -t, --time

	// Output files
	Output        string   // -o, --output
	Error         string   // -e, --error
	Chdir         string   // -D, --chdir

	// Advanced options
	Constraint    string   // -C, --constraint
	QOS           string   // -q, --qos
	Priority      int      // --priority
	Exclusive     bool     // --exclusive
	Array         string   // -a, --array
	Dependency    string   // -d, --dependency
	MailUser      string   // --mail-user
	MailType      string   // --mail-type
	Comment       string   // --comment
	Environment   map[string]string
}

// Scancel cancels jobs (Slurm scancel compatible)
func (c *CLI) Scancel(ctx context.Context, args ScancelArgs) error {
	var cancelled []string
	var failed []string

	for _, jobID := range args.JobIDs {
		err := c.bridge.Scancel(ctx, jobID, args.Signal)
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", jobID, err))
		} else {
			cancelled = append(cancelled, jobID)
		}
	}

	// Handle batch cancellation by state/user/partition
	if args.State != "" || args.User != "" || args.Partition != "" {
		jobs, err := c.bridge.Squeue(ctx, SqueueFilter{
			State:     args.State,
			User:      args.User,
			Partition: args.Partition,
		})
		if err != nil {
			return fmt.Errorf("failed to list jobs: %w", err)
		}

		for _, job := range jobs {
			err := c.bridge.Scancel(ctx, job.ID, args.Signal)
			if err != nil {
				failed = append(failed, fmt.Sprintf("%s: %v", job.ID, err))
			} else {
				cancelled = append(cancelled, job.ID)
			}
		}
	}

	if len(cancelled) > 0 && !args.Quiet {
		fmt.Fprintf(c.output, "Cancelled jobs: %s\n", strings.Join(cancelled, ", "))
	}

	if len(failed) > 0 {
		return fmt.Errorf("failed to cancel: %s", strings.Join(failed, "; "))
	}

	return nil
}

// ScancelArgs contains arguments for scancel command
type ScancelArgs struct {
	JobIDs    []string
	State     string   // -t, --state
	User      string   // -u, --user
	Partition string   // -p, --partition
	Signal    string   // -s, --signal
	Quiet     bool     // -Q, --quiet
}

// Squeue shows the queue (Slurm squeue compatible)
func (c *CLI) Squeue(ctx context.Context, args SqueueArgs) error {
	filter := SqueueFilter{
		JobIDs:    args.JobIDs,
		User:      args.User,
		Partition: args.Partition,
		State:     args.State,
		Account:   args.Account,
	}

	jobs, err := c.bridge.Squeue(ctx, filter)
	if err != nil {
		return fmt.Errorf("failed to get queue: %w", err)
	}

	// Apply sorting
	if args.Sort != "" {
		sortJobs(jobs, args.Sort)
	}

	// Format output
	if args.Format != "" {
		return c.formatCustom(jobs, args.Format)
	}

	return c.formatQueue(jobs, args.Long)
}

// SqueueArgs contains arguments for squeue command
type SqueueArgs struct {
	JobIDs    []string // -j, --job
	User      string   // -u, --user
	Partition string   // -p, --partition
	State     string   // -t, --state
	Account   string   // -A, --account
	Sort      string   // -S, --sort
	Format    string   // -o, --format
	Long      bool     // -l, --long
}

func (c *CLI) formatQueue(jobs []SqueueJob, long bool) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	if long {
		fmt.Fprintln(w, "JOBID\tPARTITION\tNAME\tUSER\tSTATE\tTIME\tTIME_LIMIT\tNODES\tNODELIST(REASON)")
		for _, job := range jobs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\n",
				job.ID,
				job.Partition,
				truncate(job.Name, 20),
				job.User,
				job.State,
				formatDurationHMS(job.RunTime),
				job.TimeLimit,
				job.Nodes,
				job.NodeList,
			)
		}
	} else {
		fmt.Fprintln(w, "JOBID\tPARTITION\tNAME\tUSER\tST\tTIME\tNODES\tNODELIST(REASON)")
		for _, job := range jobs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\n",
				job.ID,
				job.Partition,
				truncate(job.Name, 10),
				job.User,
				stateAbbrev(job.State),
				formatDurationHMS(job.RunTime),
				job.Nodes,
				job.NodeList,
			)
		}
	}

	return nil
}

func (c *CLI) formatCustom(jobs []SqueueJob, format string) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	// Parse format string (simplified)
	for _, job := range jobs {
		line := format
		line = strings.ReplaceAll(line, "%i", job.ID)
		line = strings.ReplaceAll(line, "%j", job.Name)
		line = strings.ReplaceAll(line, "%P", job.Partition)
		line = strings.ReplaceAll(line, "%u", job.User)
		line = strings.ReplaceAll(line, "%t", stateAbbrev(job.State))
		line = strings.ReplaceAll(line, "%T", job.State)
		line = strings.ReplaceAll(line, "%M", formatDurationHMS(job.RunTime))
		line = strings.ReplaceAll(line, "%D", fmt.Sprintf("%d", job.Nodes))
		line = strings.ReplaceAll(line, "%N", job.NodeList)
		line = strings.ReplaceAll(line, "%l", job.TimeLimit)
		fmt.Fprintln(w, line)
	}

	return nil
}

// Sinfo shows cluster information (Slurm sinfo compatible)
func (c *CLI) Sinfo(ctx context.Context, args SinfoArgs) error {
	info, err := c.bridge.Sinfo(ctx)
	if err != nil {
		return fmt.Errorf("failed to get cluster info: %w", err)
	}

	// Filter partitions
	partitions := info.Partitions
	if args.Partition != "" {
		partitions = filterPartitions(partitions, args.Partition)
	}

	// Format output
	if args.Format != "" {
		return c.formatSinfoCustom(partitions, info.Nodes, args.Format)
	}

	return c.formatSinfo(partitions, info.Nodes, args.Long, args.Summarize)
}

// SinfoArgs contains arguments for sinfo command
type SinfoArgs struct {
	Partition string // -p, --partition
	Node      string // -n, --node
	State     string // -t, --state
	Format    string // -o, --format
	Long      bool   // -l, --long
	Summarize bool   // -s, --summarize
}

func (c *CLI) formatSinfo(partitions []SinfoPartition, nodes []SinfoNode, long, summarize bool) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	if summarize {
		fmt.Fprintln(w, "PARTITION\tAVAIL\tNODES\tNODELIST")
		for _, p := range partitions {
			fmt.Fprintf(w, "%s\t%s\t%d\t%s\n",
				formatPartitionName(p.Name, p.IsDefault),
				availString(p.Available),
				p.TotalNodes,
				p.NodeList,
			)
		}
		return nil
	}

	if long {
		fmt.Fprintln(w, "PARTITION\tAVAIL\tTIMELIMIT\tNODES\tSTATE\tNODELIST\tGPUS\tGPU_TYPE")
		for _, p := range partitions {
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\t%d\t%s\n",
				formatPartitionName(p.Name, p.IsDefault),
				availString(p.Available),
				p.MaxTime,
				p.TotalNodes,
				p.State,
				p.NodeList,
				p.TotalGPUs,
				p.GPUType,
			)
		}
	} else {
		fmt.Fprintln(w, "PARTITION\tAVAIL\tTIMELIMIT\tNODES\tSTATE\tNODELIST")
		for _, p := range partitions {
			fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\n",
				formatPartitionName(p.Name, p.IsDefault),
				availString(p.Available),
				p.MaxTime,
				p.TotalNodes,
				p.State,
				p.NodeList,
			)
		}
	}

	return nil
}

func (c *CLI) formatSinfoCustom(partitions []SinfoPartition, nodes []SinfoNode, format string) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	for _, p := range partitions {
		line := format
		line = strings.ReplaceAll(line, "%P", formatPartitionName(p.Name, p.IsDefault))
		line = strings.ReplaceAll(line, "%a", availString(p.Available))
		line = strings.ReplaceAll(line, "%l", p.MaxTime)
		line = strings.ReplaceAll(line, "%D", fmt.Sprintf("%d", p.TotalNodes))
		line = strings.ReplaceAll(line, "%t", p.State)
		line = strings.ReplaceAll(line, "%N", p.NodeList)
		line = strings.ReplaceAll(line, "%G", fmt.Sprintf("%d", p.TotalGPUs))
		fmt.Fprintln(w, line)
	}

	return nil
}

// Scontrol shows and modifies job/node/partition info (Slurm scontrol compatible)
func (c *CLI) Scontrol(ctx context.Context, args ScontrolArgs) error {
	switch args.Command {
	case "show":
		return c.scontrolShow(ctx, args)
	case "update":
		return c.scontrolUpdate(ctx, args)
	case "hold":
		return c.bridge.Scontrol(ctx, "hold", args.JobID, nil)
	case "release":
		return c.bridge.Scontrol(ctx, "release", args.JobID, nil)
	case "requeue":
		return c.bridge.Scontrol(ctx, "requeue", args.JobID, nil)
	default:
		return fmt.Errorf("unknown scontrol command: %s", args.Command)
	}
}

// ScontrolArgs contains arguments for scontrol command
type ScontrolArgs struct {
	Command   string            // show, update, hold, release, requeue
	Entity    string            // job, node, partition
	JobID     string
	NodeName  string
	Partition string
	Updates   map[string]string
}

func (c *CLI) scontrolShow(ctx context.Context, args ScontrolArgs) error {
	switch args.Entity {
	case "job":
		job, err := c.bridge.ScontrolShowJob(ctx, args.JobID)
		if err != nil {
			return err
		}
		return c.formatJobDetail(job)

	case "node":
		node, err := c.bridge.ScontrolShowNode(ctx, args.NodeName)
		if err != nil {
			return err
		}
		return c.formatNodeDetail(node)

	case "partition":
		partition, err := c.bridge.ScontrolShowPartition(ctx, args.Partition)
		if err != nil {
			return err
		}
		return c.formatPartitionDetail(partition)

	default:
		return fmt.Errorf("unknown entity type: %s", args.Entity)
	}
}

func (c *CLI) scontrolUpdate(ctx context.Context, args ScontrolArgs) error {
	return c.bridge.Scontrol(ctx, "update", args.JobID, args.Updates)
}

func (c *CLI) formatJobDetail(job *ScontrolJob) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	fmt.Fprintf(w, "JobId=%s JobName=%s\n", job.JobID, job.Name)
	fmt.Fprintf(w, "   UserId=%s GroupId=%s\n", job.User, job.Group)
	fmt.Fprintf(w, "   Priority=%d Nice=%d Account=%s QOS=%s\n", job.Priority, job.Nice, job.Account, job.QOS)
	fmt.Fprintf(w, "   JobState=%s Reason=%s\n", job.State, job.Reason)
	fmt.Fprintf(w, "   Requeue=%d Restarts=%d BatchFlag=%d\n", boolToInt(job.Requeue), job.Restarts, boolToInt(job.BatchFlag))
	fmt.Fprintf(w, "   SubmitTime=%s StartTime=%s EndTime=%s\n",
		formatTime(job.SubmitTime), formatTime(job.StartTime), formatTime(job.EndTime))
	fmt.Fprintf(w, "   TimeLimit=%s TimeUsed=%s\n", job.TimeLimit, formatDurationHMS(job.RunTime))
	fmt.Fprintf(w, "   NodeList=%s BatchHost=%s\n", job.NodeList, job.BatchHost)
	fmt.Fprintf(w, "   NumNodes=%d NumCPUs=%d NumTasks=%d CPUs/Task=%d\n",
		job.NumNodes, job.NumCPUs, job.NumTasks, job.CPUsPerTask)
	fmt.Fprintf(w, "   TRES=%s\n", job.TRES)
	fmt.Fprintf(w, "   MinMemoryNode=%s Partition=%s\n", job.MinMemory, job.Partition)
	fmt.Fprintf(w, "   Command=%s\n", job.Command)
	fmt.Fprintf(w, "   WorkDir=%s\n", job.WorkDir)
	fmt.Fprintf(w, "   StdOut=%s StdErr=%s\n", job.StdOut, job.StdErr)

	return nil
}

func (c *CLI) formatNodeDetail(node *ScontrolNode) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	fmt.Fprintf(w, "NodeName=%s State=%s\n", node.NodeName, node.State)
	fmt.Fprintf(w, "   CPUs=%d AllocCPUs=%d TotalMem=%dMB FreeMem=%dMB\n",
		node.CPUs, node.AllocCPUs, node.TotalMem, node.FreeMem)
	fmt.Fprintf(w, "   Gres=%s\n", node.Gres)
	fmt.Fprintf(w, "   AllocGres=%s\n", node.AllocGres)
	fmt.Fprintf(w, "   OS=%s Arch=%s\n", node.OS, node.Arch)
	fmt.Fprintf(w, "   Partitions=%s\n", strings.Join(node.Partitions, ","))
	fmt.Fprintf(w, "   BootTime=%s SlurmdStartTime=%s\n",
		formatTime(node.BootTime), formatTime(node.SlurmdStartTime))

	return nil
}

func (c *CLI) formatPartitionDetail(partition *ScontrolPartition) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	fmt.Fprintf(w, "PartitionName=%s\n", partition.Name)
	fmt.Fprintf(w, "   State=%s Default=%s\n", partition.State, yesNo(partition.Default))
	fmt.Fprintf(w, "   TotalNodes=%d TotalCPUs=%d TotalGPUs=%d\n",
		partition.TotalNodes, partition.TotalCPUs, partition.TotalGPUs)
	fmt.Fprintf(w, "   AvailableNodes=%d AllocNodes=%d IdleNodes=%d\n",
		partition.AvailableNodes, partition.AllocNodes, partition.IdleNodes)
	fmt.Fprintf(w, "   MaxTime=%s DefaultTime=%s\n", partition.MaxTime, partition.DefaultTime)
	fmt.Fprintf(w, "   MaxNodes=%d MinNodes=%d\n", partition.MaxNodes, partition.MinNodes)
	fmt.Fprintf(w, "   MaxCPUsPerNode=%d MaxMemPerNode=%dMB\n", partition.MaxCPUsPerNode, partition.MaxMemPerNode)
	fmt.Fprintf(w, "   Priority=%d PreemptMode=%s\n", partition.Priority, partition.PreemptMode)
	fmt.Fprintf(w, "   Nodes=%s\n", partition.Nodes)

	return nil
}

// Sacct shows accounting info (Slurm sacct compatible)
func (c *CLI) Sacct(ctx context.Context, args SacctArgs) error {
	filter := SacctFilter{
		JobIDs:    args.JobIDs,
		User:      args.User,
		Account:   args.Account,
		State:     args.State,
		StartTime: args.StartTime,
		EndTime:   args.EndTime,
	}

	jobs, err := c.bridge.Sacct(ctx, filter)
	if err != nil {
		return fmt.Errorf("failed to get accounting data: %w", err)
	}

	return c.formatAccounting(jobs, args.Format, args.Long)
}

// SacctArgs contains arguments for sacct command
type SacctArgs struct {
	JobIDs    []string  // -j, --job
	User      string    // -u, --user
	Account   string    // -A, --account
	State     string    // -s, --state
	StartTime time.Time // -S, --starttime
	EndTime   time.Time // -E, --endtime
	Format    string    // -o, --format
	Long      bool      // -l, --long
}

func (c *CLI) formatAccounting(jobs []SacctJob, format string, long bool) error {
	w := tabwriter.NewWriter(c.output, 0, 0, 2, ' ', 0)
	defer w.Flush()

	if format != "" {
		// Custom format
		fields := strings.Split(format, ",")
		var header []string
		for _, f := range fields {
			header = append(header, strings.ToUpper(strings.TrimSpace(f)))
		}
		fmt.Fprintln(w, strings.Join(header, "\t"))

		for _, job := range jobs {
			var values []string
			for _, f := range fields {
				values = append(values, getAccountingField(job, strings.TrimSpace(f)))
			}
			fmt.Fprintln(w, strings.Join(values, "\t"))
		}
	} else if long {
		fmt.Fprintln(w, "JOBID\tJOBNAME\tPARTITION\tACCOUNT\tUSER\tSTATE\tEXITCODE\tELAPSED\tREQCPUS\tREQMEM\tMAXRSS\tMAXVMEM")
		for _, job := range jobs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
				job.JobID, job.JobName, job.Partition, job.Account, job.User,
				job.State, job.ExitCode, formatDurationHMS(job.Elapsed),
				job.ReqCPUs, job.ReqMem, job.MaxRSS, job.MaxVMEM)
		}
	} else {
		fmt.Fprintln(w, "JOBID\tJOBNAME\tPARTITION\tSTATE\tEXITCODE\tELAPSED")
		for _, job := range jobs {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
				job.JobID, truncate(job.JobName, 15), job.Partition,
				job.State, job.ExitCode, formatDurationHMS(job.Elapsed))
		}
	}

	return nil
}

func getAccountingField(job SacctJob, field string) string {
	switch strings.ToLower(field) {
	case "jobid":
		return job.JobID
	case "jobname":
		return job.JobName
	case "partition":
		return job.Partition
	case "account":
		return job.Account
	case "user":
		return job.User
	case "state":
		return job.State
	case "exitcode":
		return job.ExitCode
	case "elapsed":
		return formatDurationHMS(job.Elapsed)
	case "submit":
		return formatTime(job.Submit)
	case "start":
		return formatTime(job.Start)
	case "end":
		return formatTime(job.End)
	case "reqcpus":
		return fmt.Sprintf("%d", job.ReqCPUs)
	case "reqmem":
		return job.ReqMem
	case "maxrss":
		return job.MaxRSS
	case "maxvmem":
		return job.MaxVMEM
	case "nodelist":
		return job.NodeList
	default:
		return ""
	}
}

// SacctJob and SacctFilter are defined in bridge.go

// Srun runs an interactive job (Slurm srun compatible)
func (c *CLI) Srun(ctx context.Context, args SrunArgs) error {
	req := SlurmJobRequest{
		Name:         args.JobName,
		Script:       strings.Join(args.Command, " "),
		Partition:    args.Partition,
		NumNodes:     args.Nodes,
		NumTasks:     args.Ntasks,
		TasksPerNode: args.NtasksPerNode,
		CPUsPerTask:  args.CpusPerTask,
		GPUs:         args.Gpus,
		Memory:       args.Memory,
		TimeLimit:    args.TimeLimit,
	}

	// Mark as interactive
	req.Comment = "interactive=true"

	jobID, err := c.bridge.Sbatch(ctx, req)
	if err != nil {
		return fmt.Errorf("failed to submit job: %w", err)
	}

	fmt.Fprintf(c.output, "srun: job %s queued and waiting for resources\n", jobID)

	// Wait for job to start
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}

		jobs, err := c.bridge.Squeue(ctx, SqueueFilter{JobIDs: []string{jobID}})
		if err != nil {
			continue
		}
		if len(jobs) == 0 {
			return fmt.Errorf("job %s not found", jobID)
		}

		job := jobs[0]
		if job.State == "RUNNING" {
			fmt.Fprintf(c.output, "srun: job %s has been allocated resources\n", jobID)
			break
		}
		if job.State == "FAILED" || job.State == "CANCELLED" {
			return fmt.Errorf("job %s ended with state %s", jobID, job.State)
		}
	}

	// Stream output (simplified - would need proper exec in real impl)
	return c.bridge.StreamJobOutput(ctx, jobID, c.output)
}

// SrunArgs contains arguments for srun command
type SrunArgs struct {
	Command       []string
	JobName       string
	Partition     string
	Nodes         int
	Ntasks        int
	NtasksPerNode int
	CpusPerTask   int
	Gpus          int
	Memory        string
	TimeLimit     string
}

// Helper functions

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-1] + "+"
}

func formatDurationHMS(d time.Duration) string {
	if d == 0 {
		return "0:00"
	}

	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60

	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%d:%02d", minutes, seconds)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return "N/A"
	}
	return t.Format("2006-01-02T15:04:05")
}

func stateAbbrev(state string) string {
	abbrevs := map[string]string{
		"PENDING":    "PD",
		"RUNNING":    "R",
		"COMPLETED":  "CD",
		"COMPLETING": "CG",
		"FAILED":     "F",
		"CANCELLED":  "CA",
		"TIMEOUT":    "TO",
		"NODE_FAIL":  "NF",
		"SUSPENDED":  "S",
	}
	if abbr, ok := abbrevs[strings.ToUpper(state)]; ok {
		return abbr
	}
	return state[:2]
}

func sortJobs(jobs []SqueueJob, sortSpec string) {
	ascending := true
	field := sortSpec
	if strings.HasPrefix(sortSpec, "-") {
		ascending = false
		field = sortSpec[1:]
	}

	sort.Slice(jobs, func(i, j int) bool {
		var less bool
		switch field {
		case "i", "jobid":
			less = jobs[i].ID < jobs[j].ID
		case "j", "name":
			less = jobs[i].Name < jobs[j].Name
		case "u", "user":
			less = jobs[i].User < jobs[j].User
		case "P", "partition":
			less = jobs[i].Partition < jobs[j].Partition
		case "t", "state":
			less = jobs[i].State < jobs[j].State
		case "M", "time":
			less = jobs[i].RunTime < jobs[j].RunTime
		case "p", "priority":
			less = jobs[i].Priority < jobs[j].Priority
		default:
			less = jobs[i].ID < jobs[j].ID
		}
		if ascending {
			return less
		}
		return !less
	})
}

func filterPartitions(partitions []SinfoPartition, filter string) []SinfoPartition {
	names := strings.Split(filter, ",")
	nameSet := make(map[string]bool)
	for _, n := range names {
		nameSet[strings.TrimSpace(n)] = true
	}

	var filtered []SinfoPartition
	for _, p := range partitions {
		if nameSet[p.Name] {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

func formatPartitionName(name string, isDefault bool) string {
	if isDefault {
		return name + "*"
	}
	return name
}

func availString(available bool) string {
	if available {
		return "up"
	}
	return "down"
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func yesNo(b bool) string {
	if b {
		return "YES"
	}
	return "NO"
}

// ScontrolJob, ScontrolNode, and ScontrolPartition are defined in bridge.go

// ParseSbatchArgs parses command line arguments into SbatchArgs
func ParseSbatchArgs(args []string) (*SbatchArgs, error) {
	result := &SbatchArgs{
		Nodes:         1,
		Ntasks:        1,
		CpusPerTask:   1,
		NtasksPerNode: 1,
		Environment:   make(map[string]string),
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]

		// Handle script path (last non-flag argument)
		if !strings.HasPrefix(arg, "-") {
			result.ScriptPath = arg
			continue
		}

		// Parse flags
		switch {
		case arg == "-J" || arg == "--job-name":
			if i+1 < len(args) {
				result.JobName = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--job-name="):
			result.JobName = strings.TrimPrefix(arg, "--job-name=")

		case arg == "-p" || arg == "--partition":
			if i+1 < len(args) {
				result.Partition = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--partition="):
			result.Partition = strings.TrimPrefix(arg, "--partition=")

		case arg == "-N" || arg == "--nodes":
			if i+1 < len(args) {
				result.Nodes, _ = strconv.Atoi(args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--nodes="):
			result.Nodes, _ = strconv.Atoi(strings.TrimPrefix(arg, "--nodes="))

		case arg == "-n" || arg == "--ntasks":
			if i+1 < len(args) {
				result.Ntasks, _ = strconv.Atoi(args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--ntasks="):
			result.Ntasks, _ = strconv.Atoi(strings.TrimPrefix(arg, "--ntasks="))

		case arg == "-c" || arg == "--cpus-per-task":
			if i+1 < len(args) {
				result.CpusPerTask, _ = strconv.Atoi(args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--cpus-per-task="):
			result.CpusPerTask, _ = strconv.Atoi(strings.TrimPrefix(arg, "--cpus-per-task="))

		case arg == "-G" || arg == "--gpus":
			if i+1 < len(args) {
				result.Gpus, _ = strconv.Atoi(args[i+1])
				i++
			}
		case strings.HasPrefix(arg, "--gpus="):
			result.Gpus, _ = strconv.Atoi(strings.TrimPrefix(arg, "--gpus="))

		case strings.HasPrefix(arg, "--gpus-per-node="):
			result.GpusPerNode, _ = strconv.Atoi(strings.TrimPrefix(arg, "--gpus-per-node="))

		case arg == "--mem":
			if i+1 < len(args) {
				result.Memory = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--mem="):
			result.Memory = strings.TrimPrefix(arg, "--mem=")

		case arg == "-t" || arg == "--time":
			if i+1 < len(args) {
				result.TimeLimit = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--time="):
			result.TimeLimit = strings.TrimPrefix(arg, "--time=")

		case arg == "-o" || arg == "--output":
			if i+1 < len(args) {
				result.Output = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--output="):
			result.Output = strings.TrimPrefix(arg, "--output=")

		case arg == "-e" || arg == "--error":
			if i+1 < len(args) {
				result.Error = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--error="):
			result.Error = strings.TrimPrefix(arg, "--error=")

		case arg == "-A" || arg == "--account":
			if i+1 < len(args) {
				result.Account = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--account="):
			result.Account = strings.TrimPrefix(arg, "--account=")

		case arg == "-q" || arg == "--qos":
			if i+1 < len(args) {
				result.QOS = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--qos="):
			result.QOS = strings.TrimPrefix(arg, "--qos=")

		case arg == "--exclusive":
			result.Exclusive = true

		case arg == "-a" || arg == "--array":
			if i+1 < len(args) {
				result.Array = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--array="):
			result.Array = strings.TrimPrefix(arg, "--array=")

		case arg == "-d" || arg == "--dependency":
			if i+1 < len(args) {
				result.Dependency = args[i+1]
				i++
			}
		case strings.HasPrefix(arg, "--dependency="):
			result.Dependency = strings.TrimPrefix(arg, "--dependency=")
		}
	}

	return result, nil
}
