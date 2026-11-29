package slurm

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Regex patterns for parsing #SBATCH directives
var sbatchRegex = map[string]*regexp.Regexp{
	"nodes":          regexp.MustCompile(`#SBATCH\s+(?:--nodes?|-N)=?(\d+)`),
	"gres":           regexp.MustCompile(`#SBATCH\s+--gres=gpu:?(\d+)`),
	"partition":      regexp.MustCompile(`#SBATCH\s+(?:--partition|-p)=?(\S+)`),
	"account":        regexp.MustCompile(`#SBATCH\s+(?:--account|-A)=?([\w-]+)`),
	"time":           regexp.MustCompile(`#SBATCH\s+(?:--time|-t)=?(\S+)`),
	"chdir":          regexp.MustCompile(`#SBATCH\s+(?:--chdir|-D)=?(.+)`),
	"job-name":       regexp.MustCompile(`#SBATCH\s+(?:--job-name|-J)=?(.+)`),
	"output":         regexp.MustCompile(`#SBATCH\s+(?:--output|-o)=?(.+)`),
	"error":          regexp.MustCompile(`#SBATCH\s+(?:--error|-e)=?(.+)`),
	"cpus-per-task":  regexp.MustCompile(`#SBATCH\s+(?:--cpus-per-task|-c)=?(\d+)`),
	"tasks-per-node": regexp.MustCompile(`#SBATCH\s+--ntasks-per-node=?(\d+)`),
	"mem":            regexp.MustCompile(`#SBATCH\s+--mem=?(\S+)`),
	"mail-user":      regexp.MustCompile(`#SBATCH\s+--mail-user=?(\S+)`),
	"mail-type":      regexp.MustCompile(`#SBATCH\s+--mail-type=?(\S+)`),
	"qos":            regexp.MustCompile(`#SBATCH\s+--qos=?(\S+)`),
	"dependency":     regexp.MustCompile(`#SBATCH\s+(?:--dependency|-d)=?(\S+)`),
	"exclusive":      regexp.MustCompile(`#SBATCH\s+--exclusive`),
	"requeue":        regexp.MustCompile(`#SBATCH\s+--requeue`),
	"constraint":     regexp.MustCompile(`#SBATCH\s+(?:--constraint|-C)=?(\S+)`),
	"begin":          regexp.MustCompile(`#SBATCH\s+--begin=?(\S+)`),
	"array":          regexp.MustCompile(`#SBATCH\s+(?:--array|-a)=?(\S+)`),
	"container":      regexp.MustCompile(`#SBATCH\s+--(?:container|image)=?(\S+)`),
}

// moduleLoadRegex detects 'module load' commands in scripts
var moduleLoadRegex = regexp.MustCompile(`(?m)^\s*module\s+load\s+(.+)$`)

// ParseSbatch parses a Slurm batch script and returns a JobSpec
func ParseSbatch(scriptPath string) (*ParseResult, error) {
	file, err := os.Open(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open script: %w", err)
	}
	defer file.Close()

	spec := &JobSpec{
		Env:        make(map[string]string),
		SourceFile: scriptPath,
	}

	scriptLines := []string{}
	scanner := bufio.NewScanner(file)

	// First line should be shebang (optional)
	if scanner.Scan() {
		firstLine := scanner.Text()
		if strings.HasPrefix(firstLine, "#!") {
			// Skip shebang, we'll use our own container entrypoint
		} else {
			// Not a shebang, could be a directive
			parseLine(spec, firstLine)
		}
	}

	// Parse remaining lines
	for scanner.Scan() {
		line := scanner.Text()

		// Parse SBATCH directives
		if strings.HasPrefix(strings.TrimSpace(line), "#SBATCH") {
			parseLine(spec, line)
		} else if strings.HasPrefix(line, "#") {
			// Regular comment, skip
			continue
		} else {
			// Actual script content
			scriptLines = append(scriptLines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading script: %w", err)
	}

	spec.Script = strings.Join(scriptLines, "\n")

	// Detect and strip 'module load' commands from script.
	// Containers already ship with framework deps; module load would fail.
	// We record them so translators can map to env vars / image selection.
	spec.ModuleLoads = extractModuleLoads(spec.Script)
	if len(spec.ModuleLoads) > 0 {
		spec.Script = stripModuleLoads(spec.Script)
	}

	// Set defaults
	if spec.Name == "" {
		spec.Name = generateJobName(scriptPath)
	}
	if spec.JobName == "" {
		spec.JobName = spec.Name
	}
	if spec.Nodes == 0 {
		spec.Nodes = 1
	}
	if spec.Partition == "" {
		spec.Partition = "default-queue" // Default Kueue queue
	}
	if spec.CPUsPerTask == 0 {
		spec.CPUsPerTask = 1
	}

	// Detect workload type
	workloadType := DetectWorkloadType(spec.Script)

	return &ParseResult{
		Spec:         spec,
		WorkloadType: workloadType,
	}, nil
}

// ParseSbatchString parses script content directly (without file path)
func ParseSbatchString(content string) (*ParseResult, error) {
	spec := &JobSpec{
		Env:        make(map[string]string),
		SourceFile: "api-submission",
	}

	scriptLines := []string{}
	lines := strings.Split(content, "\n")

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip shebang
		if strings.HasPrefix(trimmed, "#!") {
			continue
		}

		// Parse SBATCH directives
		if strings.HasPrefix(trimmed, "#SBATCH") {
			parseLine(spec, line)
		} else if strings.HasPrefix(trimmed, "#") {
			// Regular comment, skip
			continue
		} else {
			// Actual script content
			scriptLines = append(scriptLines, line)
		}
	}

	spec.Script = strings.Join(scriptLines, "\n")

	// Detect and strip module load commands
	spec.ModuleLoads = extractModuleLoads(spec.Script)
	if len(spec.ModuleLoads) > 0 {
		spec.Script = stripModuleLoads(spec.Script)
	}

	// Set defaults
	if spec.Name == "" {
		spec.Name = generateJobName("api-job")
	}
	if spec.JobName == "" {
		spec.JobName = spec.Name
	}
	if spec.Nodes == 0 {
		spec.Nodes = 1
	}
	if spec.Partition == "" {
		spec.Partition = "default-queue"
	}
	if spec.CPUsPerTask == 0 {
		spec.CPUsPerTask = 1
	}

	// Detect workload type
	workloadType := DetectWorkloadType(spec.Script)

	return &ParseResult{
		Spec:         spec,
		WorkloadType: workloadType,
	}, nil
}

// parseLine extracts SBATCH directive values from a single line
func parseLine(spec *JobSpec, line string) {
	if m := sbatchRegex["nodes"].FindStringSubmatch(line); m != nil {
		spec.Nodes, _ = strconv.Atoi(m[1])
	}
	if m := sbatchRegex["gres"].FindStringSubmatch(line); m != nil {
		spec.GPUsPerNode, _ = strconv.Atoi(m[1])
	}
	if m := sbatchRegex["partition"].FindStringSubmatch(line); m != nil {
		spec.Partition = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["account"].FindStringSubmatch(line); m != nil {
		spec.Account = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["time"].FindStringSubmatch(line); m != nil {
		spec.TimeLimit = parseTimeLimit(m[1])
	}
	if m := sbatchRegex["chdir"].FindStringSubmatch(line); m != nil {
		spec.WorkDir = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["job-name"].FindStringSubmatch(line); m != nil {
		spec.JobName = strings.TrimSpace(m[1])
		if spec.Name == "" {
			spec.Name = SanitizeJobName(spec.JobName)
		}
	}
	if m := sbatchRegex["output"].FindStringSubmatch(line); m != nil {
		spec.Output = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["error"].FindStringSubmatch(line); m != nil {
		spec.Error = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["cpus-per-task"].FindStringSubmatch(line); m != nil {
		spec.CPUsPerTask, _ = strconv.Atoi(m[1])
	}
	if m := sbatchRegex["tasks-per-node"].FindStringSubmatch(line); m != nil {
		spec.TasksPerNode, _ = strconv.Atoi(m[1])
	}
	if m := sbatchRegex["mem"].FindStringSubmatch(line); m != nil {
		spec.Memory = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["mail-user"].FindStringSubmatch(line); m != nil {
		spec.Email = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["mail-type"].FindStringSubmatch(line); m != nil {
		spec.MailType = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["qos"].FindStringSubmatch(line); m != nil {
		spec.QOS = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["dependency"].FindStringSubmatch(line); m != nil {
		spec.Dependency = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["constraint"].FindStringSubmatch(line); m != nil {
		spec.Constraint = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["begin"].FindStringSubmatch(line); m != nil {
		spec.BeginTime = parseBeginTime(m[1])
	}
	if m := sbatchRegex["array"].FindStringSubmatch(line); m != nil {
		spec.ArraySpec = strings.TrimSpace(m[1])
	}
	if m := sbatchRegex["container"].FindStringSubmatch(line); m != nil {
		spec.Image = strings.TrimSpace(m[1])
	}
	if sbatchRegex["exclusive"].MatchString(line) {
		spec.Exclusive = true
	}
	if sbatchRegex["requeue"].MatchString(line) {
		spec.Requeue = true
	}
}

// parseTimeLimit converts Slurm time format to duration
// Formats: MM, MM:SS, HH:MM:SS, DD-HH:MM:SS
func parseTimeLimit(s string) time.Duration {
	s = strings.TrimSpace(s)

	// DD-HH:MM:SS format
	if strings.Contains(s, "-") {
		parts := strings.Split(s, "-")
		days, _ := strconv.Atoi(parts[0])
		timePart := parts[1]
		dur := parseTimePart(timePart)
		return time.Duration(days)*24*time.Hour + dur
	}

	return parseTimePart(s)
}

func parseTimePart(s string) time.Duration {
	parts := strings.Split(s, ":")

	switch len(parts) {
	case 1: // MM (minutes)
		m, _ := strconv.Atoi(parts[0])
		return time.Duration(m) * time.Minute
	case 2: // MM:SS
		m, _ := strconv.Atoi(parts[0])
		s, _ := strconv.Atoi(parts[1])
		return time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	case 3: // HH:MM:SS
		h, _ := strconv.Atoi(parts[0])
		m, _ := strconv.Atoi(parts[1])
		s, _ := strconv.Atoi(parts[2])
		return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
	default:
		return 0
	}
}

func parseBeginTime(s string) time.Time {
	// Supports formats like: now+1hour, 16:00, 2024-12-25T10:00:00
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "now") {
		// Parse relative time: now+1hour, now+30min
		if strings.Contains(s, "+") {
			// TODO: Parse relative offset
			return time.Now()
		}
		return time.Now()
	}

	// Try ISO format
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t
	}

	// Try HH:MM format (today)
	if strings.Contains(s, ":") && !strings.Contains(s, "-") {
		parts := strings.Split(s, ":")
		if len(parts) == 2 {
			h, _ := strconv.Atoi(parts[0])
			m, _ := strconv.Atoi(parts[1])
			now := time.Now()
			return time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		}
	}

	return time.Time{}
}

// generateJobName creates a job name from script filename
func generateJobName(scriptPath string) string {
	base := filepath.Base(scriptPath)
	// Remove extension
	name := strings.TrimSuffix(base, filepath.Ext(base))
	// Sanitize
	return SanitizeJobName(name)
}

// SanitizeJobName ensures job name is K8s-compliant (DNS-1123 subdomain)
func SanitizeJobName(name string) string {
	// Convert to lowercase
	name = strings.ToLower(name)
	// Replace invalid characters with dash
	reg := regexp.MustCompile(`[^a-z0-9-]`)
	name = reg.ReplaceAllString(name, "-")
	// Remove leading/trailing dashes
	name = strings.Trim(name, "-")
	// Limit length to 63 chars (K8s limit)
	if len(name) > 63 {
		name = name[:63]
	}
	// Add timestamp suffix to ensure uniqueness
	timestamp := time.Now().Unix()
	name = fmt.Sprintf("%s-%d", name, timestamp)
	// Final length check
	if len(name) > 63 {
		name = name[:63]
	}
	return name
}

// extractModuleLoads finds all 'module load X Y ...' commands in the script
// and returns the module names (e.g., ["cuda/12.2", "cudnn/8.9", "openmpi/4.1.5"]).
func extractModuleLoads(script string) []string {
	var modules []string
	for _, match := range moduleLoadRegex.FindAllStringSubmatch(script, -1) {
		if len(match) > 1 {
			// Split multi-module loads: 'module load cuda/12.2 cudnn/8.9'
			for _, mod := range strings.Fields(match[1]) {
				modules = append(modules, mod)
			}
		}
	}
	return modules
}

// stripModuleLoads removes 'module load ...' lines from the script.
// Container images already provide the required software; module commands would
// fail because Lmod/Environment Modules is not installed in the container.
// We replace them with a comment so line numbers stay stable for debugging.
func stripModuleLoads(script string) string {
	return moduleLoadRegex.ReplaceAllString(script, "# [quantum] module load handled by container image")
}

// DetectWorkloadType analyzes the script to determine workload type
func DetectWorkloadType(script string) WorkloadType {
	scriptLower := strings.ToLower(script)

	// ML Training Frameworks (check most specific first)

	// JAX detection (check before TensorFlow since JAX often uses TF backend)
	if strings.Contains(scriptLower, "import jax") ||
		strings.Contains(scriptLower, "from jax") ||
		strings.Contains(scriptLower, "jax.distributed") {
		return WorkloadTypeJAX
	}

	// PyTorch detection
	if strings.Contains(scriptLower, "torch.distributed") ||
		strings.Contains(scriptLower, "torchrun") ||
		strings.Contains(scriptLower, "pytorch") ||
		strings.Contains(scriptLower, "import torch") {
		return WorkloadTypePyTorch
	}

	// TensorFlow detection
	if strings.Contains(scriptLower, "tensorflow") ||
		strings.Contains(scriptLower, "tf.distribute") ||
		strings.Contains(scriptLower, "import tensorflow") {
		return WorkloadTypeTensorFlow
	}

	// XGBoost detection
	if strings.Contains(scriptLower, "xgboost") ||
		strings.Contains(scriptLower, "import xgb") ||
		strings.Contains(scriptLower, "xgb.dask") {
		return WorkloadTypeXGBoost
	}

	// PaddlePaddle detection
	if strings.Contains(scriptLower, "paddle") ||
		strings.Contains(scriptLower, "import paddle") {
		return WorkloadTypePaddlePaddle
	}

	// Distributed Compute Frameworks

	// Ray Train (specific Ray training)
	if strings.Contains(scriptLower, "ray.train") ||
		strings.Contains(scriptLower, "from ray.train") ||
		strings.Contains(scriptLower, "train.torch.torchtrainer") {
		return WorkloadTypeRayTrain
	}

	// Ray Serve (inference)
	if strings.Contains(scriptLower, "ray.serve") ||
		strings.Contains(scriptLower, "from ray.serve") ||
		strings.Contains(scriptLower, "@serve.deployment") {
		return WorkloadTypeRayServe
	}

	// Ray (general - after specific Ray types)
	if strings.Contains(scriptLower, "ray start") ||
		strings.Contains(scriptLower, "ray.init") ||
		strings.Contains(scriptLower, "import ray") {
		return WorkloadTypeRay
	}

	// Dask detection
	if strings.Contains(scriptLower, "dask") ||
		strings.Contains(scriptLower, "import dask") ||
		strings.Contains(scriptLower, "from dask") {
		return WorkloadTypeDask
	}

	// Spark detection
	if strings.Contains(scriptLower, "spark-submit") ||
		strings.Contains(scriptLower, "pyspark") ||
		strings.Contains(scriptLower, "from pyspark") {
		return WorkloadTypeSpark
	}

	// Inference/Serving

	// vLLM detection
	if strings.Contains(scriptLower, "vllm") ||
		strings.Contains(scriptLower, "vllm.entrypoints") {
		return WorkloadTypevLLM
	}

	// KServe detection
	if strings.Contains(scriptLower, "kserve") ||
		strings.Contains(scriptLower, "inferenceservice") {
		return WorkloadTypeKServe
	}

	// Triton detection
	if strings.Contains(scriptLower, "tritonserver") ||
		strings.Contains(scriptLower, "triton") && strings.Contains(scriptLower, "inference") {
		return WorkloadTypeTriton
	}

	// HPC Simulations

	// OpenFOAM detection
	if strings.Contains(scriptLower, "openfoam") ||
		strings.Contains(scriptLower, "simplefoam") ||
		strings.Contains(scriptLower, "pisofoam") {
		return WorkloadTypeOpenFOAM
	}

	// GROMACS detection
	if strings.Contains(scriptLower, "gromacs") ||
		strings.Contains(scriptLower, "gmx") ||
		strings.Contains(scriptLower, "mdrun") {
		return WorkloadTypeGROMACS
	}

	// LAMMPS detection
	if strings.Contains(scriptLower, "lammps") ||
		strings.Contains(scriptLower, "lmp_") {
		return WorkloadTypeLAMMPS
	}

	// MPI detection (generic HPC)
	if strings.Contains(scriptLower, "mpirun") ||
		strings.Contains(scriptLower, "mpiexec") ||
		(strings.Contains(scriptLower, "srun") && strings.Contains(scriptLower, "mpi")) {
		return WorkloadTypeMPI
	}

	// Default to generic batch
	return WorkloadTypeGenericBatch
}
