// Package marketplace provides a curated catalog of one-click deployable ML/HPC applications.
// Specialized for HPC/ML workloads with pre-configured best practices.
package marketplace

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// AppCategory represents the category of an application
type AppCategory string

const (
	CategoryTraining     AppCategory = "training"
	CategoryInference    AppCategory = "inference"
	CategoryNotebooks    AppCategory = "notebooks"
	CategoryDataPipeline AppCategory = "data-pipeline"
	CategoryMLOps        AppCategory = "mlops"
	CategoryStorage      AppCategory = "storage"
	CategoryMonitoring   AppCategory = "monitoring"
	CategoryDatabase     AppCategory = "database"
)

// App represents a marketplace application
type App struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	DisplayName string            `json:"display_name"`
	Description string            `json:"description"`
	Category    AppCategory       `json:"category"`
	Version     string            `json:"version"`
	Icon        string            `json:"icon"`
	Maintainer  string            `json:"maintainer"`
	License     string            `json:"license"`
	Tags        []string          `json:"tags"`

	// Resource requirements
	MinGPUs     int               `json:"min_gpus"`
	MinCPUs     int               `json:"min_cpus"`
	MinMemoryGB int               `json:"min_memory_gb"`
	GPUTypes    []string          `json:"gpu_types,omitempty"` // Supported GPU types

	// Deployment configuration
	DefaultConfig map[string]interface{} `json:"default_config"`
	ConfigSchema  *ConfigSchema          `json:"config_schema,omitempty"`

	// Templates for different backends
	Templates     map[string]string `json:"templates"` // backend -> template

	// Documentation
	DocsURL       string            `json:"docs_url,omitempty"`
	SourceURL     string            `json:"source_url,omitempty"`

	// Metrics
	Deployments   int64             `json:"deployments"`
	Rating        float64           `json:"rating"`

	// Timestamps
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// ConfigSchema defines the configuration schema for an app
type ConfigSchema struct {
	Properties map[string]ConfigProperty `json:"properties"`
	Required   []string                  `json:"required,omitempty"`
}

// ConfigProperty defines a single configuration property
type ConfigProperty struct {
	Type        string        `json:"type"` // string, integer, boolean, array
	Description string        `json:"description"`
	Default     interface{}   `json:"default,omitempty"`
	Enum        []interface{} `json:"enum,omitempty"`
	Minimum     *float64      `json:"minimum,omitempty"`
	Maximum     *float64      `json:"maximum,omitempty"`
}

// DeploymentRequest represents a request to deploy an app
type DeploymentRequest struct {
	AppID       string                 `json:"app_id"`
	Name        string                 `json:"name"`
	Namespace   string                 `json:"namespace"`
	Config      map[string]interface{} `json:"config"`
	Backend     string                 `json:"backend,omitempty"` // kueue, volcano, slurm, native-k8s
	ClusterID   string                 `json:"cluster_id,omitempty"`
	TeamID      string                 `json:"team_id,omitempty"`
	ProjectID   string                 `json:"project_id,omitempty"`
}

// Deployment represents a deployed application
type Deployment struct {
	ID          string                 `json:"id"`
	AppID       string                 `json:"app_id"`
	AppName     string                 `json:"app_name"`
	Name        string                 `json:"name"`
	Namespace   string                 `json:"namespace"`
	Status      DeploymentStatus       `json:"status"`
	Config      map[string]interface{} `json:"config"`
	Backend     string                 `json:"backend"`
	ClusterID   string                 `json:"cluster_id"`
	JobID       string                 `json:"job_id,omitempty"`
	Endpoint    string                 `json:"endpoint,omitempty"`
	TeamID      string                 `json:"team_id"`
	ProjectID   string                 `json:"project_id"`
	CreatedBy   string                 `json:"created_by"`
	CreatedAt   time.Time              `json:"created_at"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

// DeploymentStatus represents the status of a deployment
type DeploymentStatus string

const (
	DeploymentPending   DeploymentStatus = "pending"
	DeploymentRunning   DeploymentStatus = "running"
	DeploymentReady     DeploymentStatus = "ready"
	DeploymentFailed    DeploymentStatus = "failed"
	DeploymentStopped   DeploymentStatus = "stopped"
)

// Catalog manages the marketplace catalog
type Catalog struct {
	mu sync.RWMutex

	apps        map[string]*App
	deployments map[string]*Deployment
}

// NewCatalog creates a new catalog with built-in apps
func NewCatalog() *Catalog {
	c := &Catalog{
		apps:        make(map[string]*App),
		deployments: make(map[string]*Deployment),
	}

	// Register built-in apps
	c.registerBuiltInApps()

	return c
}

// registerBuiltInApps registers the built-in marketplace apps
func (c *Catalog) registerBuiltInApps() {
	builtInApps := []*App{
		// Training Frameworks
		{
			ID:          "pytorch-distributed",
			Name:        "pytorch-distributed",
			DisplayName: "PyTorch Distributed Training",
			Description: "Distributed PyTorch training with DDP, FSDP, or DeepSpeed. Supports multi-node, multi-GPU configurations with automatic topology detection.",
			Category:    CategoryTraining,
			Version:     "2.2.0",
			Icon:        "🔥",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"pytorch", "distributed", "ddp", "fsdp", "deepspeed", "training"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 16,
			GPUTypes:    []string{"A100", "H100", "A10G", "L4"},
			DefaultConfig: map[string]interface{}{
				"workers":      4,
				"gpus_per_worker": 1,
				"strategy":     "ddp",
				"image":        "pytorch/pytorch:2.2.0-cuda12.1-cudnn8-runtime",
			},
			ConfigSchema: &ConfigSchema{
				Properties: map[string]ConfigProperty{
					"workers": {Type: "integer", Description: "Number of worker nodes", Default: 4},
					"gpus_per_worker": {Type: "integer", Description: "GPUs per worker", Default: 1},
					"strategy": {Type: "string", Description: "Distributed strategy", Default: "ddp", Enum: []interface{}{"ddp", "fsdp", "deepspeed"}},
					"image": {Type: "string", Description: "Container image"},
				},
				Required: []string{"workers"},
			},
			DocsURL: "https://pytorch.org/docs/stable/distributed.html",
		},
		{
			ID:          "tensorflow-distributed",
			Name:        "tensorflow-distributed",
			DisplayName: "TensorFlow Distributed Training",
			Description: "Multi-worker TensorFlow training with MirroredStrategy or MultiWorkerMirroredStrategy.",
			Category:    CategoryTraining,
			Version:     "2.15.0",
			Icon:        "🧠",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"tensorflow", "distributed", "training"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 16,
			GPUTypes:    []string{"A100", "H100", "A10G", "L4"},
			DefaultConfig: map[string]interface{}{
				"workers": 2,
				"gpus_per_worker": 1,
				"strategy": "multi_worker_mirrored",
			},
		},
		{
			ID:          "jax-distributed",
			Name:        "jax-distributed",
			DisplayName: "JAX/Flax Distributed Training",
			Description: "Distributed JAX training with pjit and mesh parallelism for large-scale models.",
			Category:    CategoryTraining,
			Version:     "0.4.25",
			Icon:        "⚡",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"jax", "flax", "distributed", "tpu", "training"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 32,
		},

		// Inference Servers
		{
			ID:          "vllm-inference",
			Name:        "vllm-inference",
			DisplayName: "vLLM Inference Server",
			Description: "High-throughput LLM inference with PagedAttention. Supports continuous batching and tensor parallelism.",
			Category:    CategoryInference,
			Version:     "0.4.0",
			Icon:        "🚀",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"vllm", "inference", "llm", "serving"},
			MinGPUs:     1,
			MinCPUs:     8,
			MinMemoryGB: 32,
			GPUTypes:    []string{"A100", "H100", "A10G"},
			DefaultConfig: map[string]interface{}{
				"model":              "meta-llama/Llama-2-7b-hf",
				"tensor_parallel":    1,
				"max_model_len":      4096,
				"gpu_memory_utilization": 0.9,
			},
			ConfigSchema: &ConfigSchema{
				Properties: map[string]ConfigProperty{
					"model": {Type: "string", Description: "HuggingFace model ID or path"},
					"tensor_parallel": {Type: "integer", Description: "Tensor parallelism degree", Default: 1},
					"max_model_len": {Type: "integer", Description: "Maximum sequence length", Default: 4096},
					"gpu_memory_utilization": {Type: "number", Description: "GPU memory fraction", Default: 0.9},
				},
				Required: []string{"model"},
			},
		},
		{
			ID:          "sglang-inference",
			Name:        "sglang-inference",
			DisplayName: "SGLang Inference Engine",
			Description: "SGLang with RadixAttention for 5x faster inference, structured generation, and multi-turn optimization.",
			Category:    CategoryInference,
			Version:     "0.4.0",
			Icon:        "⚡",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"sglang", "inference", "llm", "radix-attention"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 16,
		},
		{
			ID:          "triton-inference",
			Name:        "triton-inference",
			DisplayName: "NVIDIA Triton Inference Server",
			Description: "Multi-framework model serving with dynamic batching, model ensemble, and GPU sharing.",
			Category:    CategoryInference,
			Version:     "24.01",
			Icon:        "🔷",
			Maintainer:  "NVIDIA",
			License:     "BSD-3-Clause",
			Tags:        []string{"triton", "nvidia", "inference", "multi-framework"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 8,
		},
		{
			ID:          "ollama",
			Name:        "ollama",
			DisplayName: "Ollama",
			Description: "Run LLMs locally with a simple API. Supports Llama, Mistral, and other open models.",
			Category:    CategoryInference,
			Version:     "0.1.29",
			Icon:        "🦙",
			Maintainer:  "Ollama",
			License:     "MIT",
			Tags:        []string{"ollama", "local", "llm", "easy"},
			MinGPUs:     0,
			MinCPUs:     4,
			MinMemoryGB: 8,
		},

		// Notebooks
		{
			ID:          "jupyter-gpu",
			Name:        "jupyter-gpu",
			DisplayName: "JupyterLab with GPU",
			Description: "GPU-enabled JupyterLab with PyTorch, TensorFlow, and common ML libraries pre-installed.",
			Category:    CategoryNotebooks,
			Version:     "4.1.0",
			Icon:        "📓",
			Maintainer:  "Quantum Team",
			License:     "BSD-3-Clause",
			Tags:        []string{"jupyter", "notebook", "gpu", "interactive"},
			MinGPUs:     1,
			MinCPUs:     4,
			MinMemoryGB: 16,
			DefaultConfig: map[string]interface{}{
				"password": "",
				"git_repo": "",
			},
		},
		{
			ID:          "code-server",
			Name:        "code-server",
			DisplayName: "VS Code Server",
			Description: "VS Code in the browser with GPU access for ML development.",
			Category:    CategoryNotebooks,
			Version:     "4.21.0",
			Icon:        "💻",
			Maintainer:  "Coder",
			License:     "MIT",
			Tags:        []string{"vscode", "ide", "development"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},

		// Data Pipelines
		{
			ID:          "ray-cluster",
			Name:        "ray-cluster",
			DisplayName: "Ray Cluster",
			Description: "Distributed computing framework for ML pipelines, hyperparameter tuning, and reinforcement learning.",
			Category:    CategoryDataPipeline,
			Version:     "2.9.0",
			Icon:        "☀️",
			Maintainer:  "Anyscale",
			License:     "Apache-2.0",
			Tags:        []string{"ray", "distributed", "tune", "serve", "rllib"},
			MinGPUs:     0,
			MinCPUs:     4,
			MinMemoryGB: 8,
			DefaultConfig: map[string]interface{}{
				"head_cpus":    2,
				"worker_cpus":  4,
				"num_workers":  3,
				"enable_dashboard": true,
			},
		},
		{
			ID:          "spark-cluster",
			Name:        "spark-cluster",
			DisplayName: "Apache Spark Cluster",
			Description: "Distributed data processing with Spark. Includes PySpark and Spark ML.",
			Category:    CategoryDataPipeline,
			Version:     "3.5.0",
			Icon:        "✨",
			Maintainer:  "Apache",
			License:     "Apache-2.0",
			Tags:        []string{"spark", "big-data", "etl", "ml"},
			MinGPUs:     0,
			MinCPUs:     4,
			MinMemoryGB: 8,
		},
		{
			ID:          "dask-cluster",
			Name:        "dask-cluster",
			DisplayName: "Dask Cluster",
			Description: "Parallel computing in Python. Scale pandas, scikit-learn, and NumPy workflows.",
			Category:    CategoryDataPipeline,
			Version:     "2024.1.0",
			Icon:        "🔶",
			Maintainer:  "Dask",
			License:     "BSD-3-Clause",
			Tags:        []string{"dask", "python", "parallel", "pandas"},
			MinGPUs:     0,
			MinCPUs:     4,
			MinMemoryGB: 8,
		},

		// MLOps
		{
			ID:          "mlflow",
			Name:        "mlflow",
			DisplayName: "MLflow Tracking Server",
			Description: "ML lifecycle management including experiment tracking, model registry, and deployment.",
			Category:    CategoryMLOps,
			Version:     "2.10.0",
			Icon:        "📊",
			Maintainer:  "Databricks",
			License:     "Apache-2.0",
			Tags:        []string{"mlflow", "tracking", "experiments", "registry"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "wandb",
			Name:        "wandb",
			DisplayName: "Weights & Biases",
			Description: "ML experiment tracking and visualization. Self-hosted server option.",
			Category:    CategoryMLOps,
			Version:     "0.16.0",
			Icon:        "📈",
			Maintainer:  "Weights & Biases",
			License:     "MIT",
			Tags:        []string{"wandb", "tracking", "visualization"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "label-studio",
			Name:        "label-studio",
			DisplayName: "Label Studio",
			Description: "Data labeling platform for images, text, audio, and video.",
			Category:    CategoryMLOps,
			Version:     "1.11.0",
			Icon:        "🏷️",
			Maintainer:  "HumanSignal",
			License:     "Apache-2.0",
			Tags:        []string{"labeling", "annotation", "data"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},

		// Monitoring
		{
			ID:          "prometheus-gpu",
			Name:        "prometheus-gpu",
			DisplayName: "Prometheus + GPU Metrics",
			Description: "Prometheus with DCGM exporter for GPU metrics. Includes Grafana dashboards.",
			Category:    CategoryMonitoring,
			Version:     "2.49.0",
			Icon:        "📡",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"prometheus", "grafana", "monitoring", "gpu", "dcgm"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "tensorboard",
			Name:        "tensorboard",
			DisplayName: "TensorBoard",
			Description: "Visualization toolkit for ML experiments. View metrics, graphs, and embeddings.",
			Category:    CategoryMonitoring,
			Version:     "2.15.0",
			Icon:        "📉",
			Maintainer:  "TensorFlow",
			License:     "Apache-2.0",
			Tags:        []string{"tensorboard", "visualization", "metrics"},
			MinGPUs:     0,
			MinCPUs:     1,
			MinMemoryGB: 2,
		},

		// Storage
		{
			ID:          "minio",
			Name:        "minio",
			DisplayName: "MinIO Object Storage",
			Description: "S3-compatible object storage for datasets and model artifacts.",
			Category:    CategoryStorage,
			Version:     "2024.01.01",
			Icon:        "🗄️",
			Maintainer:  "MinIO",
			License:     "AGPL-3.0",
			Tags:        []string{"minio", "s3", "storage", "object"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "nfs-server",
			Name:        "nfs-server",
			DisplayName: "NFS Server",
			Description: "Network file system for shared storage across training jobs.",
			Category:    CategoryStorage,
			Version:     "4.2",
			Icon:        "📁",
			Maintainer:  "Quantum Team",
			License:     "Apache-2.0",
			Tags:        []string{"nfs", "storage", "shared"},
			MinGPUs:     0,
			MinCPUs:     1,
			MinMemoryGB: 2,
		},

		// Databases
		{
			ID:          "postgresql",
			Name:        "postgresql",
			DisplayName: "PostgreSQL",
			Description: "Production-ready PostgreSQL with pgvector for embeddings.",
			Category:    CategoryDatabase,
			Version:     "16.1",
			Icon:        "🐘",
			Maintainer:  "PostgreSQL",
			License:     "PostgreSQL",
			Tags:        []string{"postgresql", "database", "pgvector", "embeddings"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "redis",
			Name:        "redis",
			DisplayName: "Redis",
			Description: "In-memory data store for caching and real-time ML features.",
			Category:    CategoryDatabase,
			Version:     "7.2",
			Icon:        "🔴",
			Maintainer:  "Redis",
			License:     "BSD-3-Clause",
			Tags:        []string{"redis", "cache", "features"},
			MinGPUs:     0,
			MinCPUs:     1,
			MinMemoryGB: 2,
		},
		{
			ID:          "qdrant",
			Name:        "qdrant",
			DisplayName: "Qdrant Vector Database",
			Description: "Vector similarity search for embeddings, RAG, and semantic search.",
			Category:    CategoryDatabase,
			Version:     "1.7.0",
			Icon:        "🔍",
			Maintainer:  "Qdrant",
			License:     "Apache-2.0",
			Tags:        []string{"qdrant", "vector", "embeddings", "rag"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
		{
			ID:          "chromadb",
			Name:        "chromadb",
			DisplayName: "ChromaDB",
			Description: "Embedding database for LLM applications and RAG pipelines.",
			Category:    CategoryDatabase,
			Version:     "0.4.22",
			Icon:        "🎨",
			Maintainer:  "Chroma",
			License:     "Apache-2.0",
			Tags:        []string{"chroma", "vector", "embeddings", "rag"},
			MinGPUs:     0,
			MinCPUs:     2,
			MinMemoryGB: 4,
		},
	}

	for _, app := range builtInApps {
		app.CreatedAt = time.Now()
		app.UpdatedAt = time.Now()
		c.apps[app.ID] = app
	}
}

// ListApps returns all apps, optionally filtered by category
func (c *Catalog) ListApps(ctx context.Context, category AppCategory) []*App {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var apps []*App
	for _, app := range c.apps {
		if category == "" || app.Category == category {
			apps = append(apps, app)
		}
	}
	return apps
}

// GetApp retrieves an app by ID
func (c *Catalog) GetApp(appID string) (*App, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	app, exists := c.apps[appID]
	if !exists {
		return nil, fmt.Errorf("app not found: %s", appID)
	}
	return app, nil
}

// SearchApps searches apps by query string
func (c *Catalog) SearchApps(ctx context.Context, query string) []*App {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var results []*App
	for _, app := range c.apps {
		// Simple search in name, description, and tags
		if contains(app.Name, query) || contains(app.Description, query) {
			results = append(results, app)
			continue
		}
		for _, tag := range app.Tags {
			if contains(tag, query) {
				results = append(results, app)
				break
			}
		}
	}
	return results
}

// Deploy deploys an app
func (c *Catalog) Deploy(ctx context.Context, req *DeploymentRequest) (*Deployment, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	app, exists := c.apps[req.AppID]
	if !exists {
		return nil, fmt.Errorf("app not found: %s", req.AppID)
	}

	// Merge config with defaults
	config := make(map[string]interface{})
	for k, v := range app.DefaultConfig {
		config[k] = v
	}
	for k, v := range req.Config {
		config[k] = v
	}

	deployment := &Deployment{
		ID:        fmt.Sprintf("deploy-%s-%d", req.AppID, time.Now().UnixNano()),
		AppID:     req.AppID,
		AppName:   app.DisplayName,
		Name:      req.Name,
		Namespace: req.Namespace,
		Status:    DeploymentPending,
		Config:    config,
		Backend:   req.Backend,
		ClusterID: req.ClusterID,
		TeamID:    req.TeamID,
		ProjectID: req.ProjectID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	c.deployments[deployment.ID] = deployment

	// Increment app deployment count
	app.Deployments++

	return deployment, nil
}

// GetDeployment retrieves a deployment by ID
func (c *Catalog) GetDeployment(deploymentID string) (*Deployment, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	deployment, exists := c.deployments[deploymentID]
	if !exists {
		return nil, fmt.Errorf("deployment not found: %s", deploymentID)
	}
	return deployment, nil
}

// ListDeployments lists all deployments
func (c *Catalog) ListDeployments(ctx context.Context, teamID, projectID string) []*Deployment {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var deployments []*Deployment
	for _, d := range c.deployments {
		if (teamID == "" || d.TeamID == teamID) && (projectID == "" || d.ProjectID == projectID) {
			deployments = append(deployments, d)
		}
	}
	return deployments
}

// UpdateDeploymentStatus updates the status of a deployment
func (c *Catalog) UpdateDeploymentStatus(deploymentID string, status DeploymentStatus, jobID, endpoint string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	deployment, exists := c.deployments[deploymentID]
	if !exists {
		return fmt.Errorf("deployment not found: %s", deploymentID)
	}

	deployment.Status = status
	deployment.JobID = jobID
	deployment.Endpoint = endpoint
	deployment.UpdatedAt = time.Now()

	return nil
}

// DeleteDeployment deletes a deployment
func (c *Catalog) DeleteDeployment(deploymentID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.deployments[deploymentID]; !exists {
		return fmt.Errorf("deployment not found: %s", deploymentID)
	}

	delete(c.deployments, deploymentID)
	return nil
}

// GetCategories returns all available categories with counts
func (c *Catalog) GetCategories(ctx context.Context) map[AppCategory]int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	counts := make(map[AppCategory]int)
	for _, app := range c.apps {
		counts[app.Category]++
	}
	return counts
}

// contains checks if s contains substr (case-insensitive)
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && containsLower(s, substr)))
}

func containsLower(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if equalFold(s[i:i+len(substr)], substr) {
			return true
		}
	}
	return false
}

func equalFold(s, t string) bool {
	if len(s) != len(t) {
		return false
	}
	for i := 0; i < len(s); i++ {
		sr := s[i]
		tr := t[i]
		if sr >= 'A' && sr <= 'Z' {
			sr += 'a' - 'A'
		}
		if tr >= 'A' && tr <= 'Z' {
			tr += 'a' - 'A'
		}
		if sr != tr {
			return false
		}
	}
	return true
}
