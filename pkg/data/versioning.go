// Package data provides dataset versioning and lineage tracking for ML experiments.
// This addresses Fei-Fei Li's concern: understanding how datasets connect to experiments.
package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DatasetType represents the type of dataset
type DatasetType string

const (
	DatasetTypeTraining   DatasetType = "training"
	DatasetTypeValidation DatasetType = "validation"
	DatasetTypeTest       DatasetType = "test"
	DatasetTypeRaw        DatasetType = "raw"
	DatasetTypeProcessed  DatasetType = "processed"
	DatasetTypeAugmented  DatasetType = "augmented"
)

// StorageBackend represents where data is stored
type StorageBackend string

const (
	StorageS3    StorageBackend = "s3"
	StorageGCS   StorageBackend = "gcs"
	StorageAzure StorageBackend = "azure-blob"
	StorageNFS   StorageBackend = "nfs"
	StoragePVC   StorageBackend = "pvc"
	StorageFSx   StorageBackend = "fsx-lustre"
)

// Dataset represents a versioned dataset
type Dataset struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Type        DatasetType       `json:"type"`
	Version     string            `json:"version"`
	Hash        string            `json:"hash"` // Content-addressable hash
	Size        int64             `json:"size"` // Size in bytes
	NumFiles    int               `json:"num_files"`
	NumRecords  int64             `json:"num_records,omitempty"` // For structured data

	// Storage information
	StorageBackend StorageBackend `json:"storage_backend"`
	StoragePath    string         `json:"storage_path"`
	StorageRegion  string         `json:"storage_region,omitempty"`

	// Schema information (for structured data)
	Schema *DataSchema `json:"schema,omitempty"`

	// Metadata
	Tags        map[string]string `json:"tags"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`

	// Ownership
	Owner     string `json:"owner"`
	Team      string `json:"team"`
	Project   string `json:"project"`
	CreatedBy string `json:"created_by"`

	// Timestamps
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// Lineage
	ParentDatasets []string `json:"parent_datasets,omitempty"` // IDs of source datasets
	TransformID    string   `json:"transform_id,omitempty"`    // ID of transform that created this
}

// DataSchema represents the schema of structured data
type DataSchema struct {
	Format  string        `json:"format"` // parquet, csv, jsonl, tfrecord, etc.
	Columns []SchemaField `json:"columns,omitempty"`
}

// SchemaField represents a field in the schema
type SchemaField struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Nullable    bool   `json:"nullable"`
	Description string `json:"description,omitempty"`
}

// DatasetVersion represents a specific version of a dataset
type DatasetVersion struct {
	Version      string    `json:"version"`
	DatasetID    string    `json:"dataset_id"`
	Hash         string    `json:"hash"`
	Size         int64     `json:"size"`
	NumFiles     int       `json:"num_files"`
	StoragePath  string    `json:"storage_path"`
	CreatedAt    time.Time `json:"created_at"`
	CreatedBy    string    `json:"created_by"`
	ChangeLog    string    `json:"changelog,omitempty"`
	ParentHash   string    `json:"parent_hash,omitempty"` // Previous version's hash
	IsDeprecated bool      `json:"is_deprecated"`
}

// Transform represents a data transformation operation
type Transform struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Type        TransformType          `json:"type"`
	Config      map[string]interface{} `json:"config"`

	// Input/Output
	InputDatasets  []string `json:"input_datasets"`  // Dataset IDs
	OutputDatasets []string `json:"output_datasets"` // Dataset IDs

	// Code reference
	CodeRepo    string `json:"code_repo,omitempty"`
	CodeCommit  string `json:"code_commit,omitempty"`
	CodePath    string `json:"code_path,omitempty"`
	DockerImage string `json:"docker_image,omitempty"`

	// Execution
	JobID     string    `json:"job_id,omitempty"` // Quantum job that ran this
	Status    string    `json:"status"`
	StartedAt time.Time `json:"started_at,omitempty"`
	EndedAt   time.Time `json:"ended_at,omitempty"`
	Duration  string    `json:"duration,omitempty"`

	// Metadata
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// TransformType represents the type of data transformation
type TransformType string

const (
	TransformPreprocess  TransformType = "preprocess"
	TransformAugment     TransformType = "augment"
	TransformFilter      TransformType = "filter"
	TransformSplit       TransformType = "split"
	TransformMerge       TransformType = "merge"
	TransformFeaturize   TransformType = "featurize"
	TransformNormalize   TransformType = "normalize"
	TransformTokenize    TransformType = "tokenize"
	TransformEmbedding   TransformType = "embedding"
	TransformCustom      TransformType = "custom"
)

// LineageEdge represents a connection in the lineage graph
type LineageEdge struct {
	SourceID     string    `json:"source_id"`
	SourceType   string    `json:"source_type"` // "dataset", "transform", "experiment", "model"
	TargetID     string    `json:"target_id"`
	TargetType   string    `json:"target_type"`
	Relationship string    `json:"relationship"` // "input_to", "output_of", "trained_on", "produced"
	CreatedAt    time.Time `json:"created_at"`
}

// LineageGraph represents the full lineage of a dataset or model
type LineageGraph struct {
	RootID   string         `json:"root_id"`
	RootType string         `json:"root_type"`
	Nodes    []LineageNode  `json:"nodes"`
	Edges    []LineageEdge  `json:"edges"`
	Depth    int            `json:"depth"` // How many generations back
}

// LineageNode represents a node in the lineage graph
type LineageNode struct {
	ID       string                 `json:"id"`
	Type     string                 `json:"type"`
	Name     string                 `json:"name"`
	Version  string                 `json:"version,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// DataUsage tracks which experiments/jobs used which datasets
type DataUsage struct {
	DatasetID    string    `json:"dataset_id"`
	DatasetHash  string    `json:"dataset_hash"`
	ExperimentID string    `json:"experiment_id,omitempty"`
	RunID        string    `json:"run_id,omitempty"`
	JobID        string    `json:"job_id"`
	UsageType    string    `json:"usage_type"` // "training", "validation", "test", "inference"
	AccessedAt   time.Time `json:"accessed_at"`
	BytesRead    int64     `json:"bytes_read,omitempty"`
}

// DataVersionManager manages dataset versioning and lineage
type DataVersionManager struct {
	mu sync.RWMutex

	// In-memory storage (replace with database in production)
	datasets        map[string]*Dataset
	versions        map[string][]*DatasetVersion // datasetID -> versions
	transforms      map[string]*Transform
	lineageEdges    []LineageEdge
	dataUsage       []DataUsage

	// Configuration
	storageBackend  StorageBackend
	storagePath     string
	hashAlgorithm   string
}

// NewDataVersionManager creates a new data version manager
func NewDataVersionManager(backend StorageBackend, basePath string) *DataVersionManager {
	return &DataVersionManager{
		datasets:       make(map[string]*Dataset),
		versions:       make(map[string][]*DatasetVersion),
		transforms:     make(map[string]*Transform),
		lineageEdges:   make([]LineageEdge, 0),
		dataUsage:      make([]DataUsage, 0),
		storageBackend: backend,
		storagePath:    basePath,
		hashAlgorithm:  "sha256",
	}
}

// RegisterDataset registers a new dataset
func (m *DataVersionManager) RegisterDataset(ctx context.Context, dataset *Dataset) (*Dataset, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Generate ID if not provided
	if dataset.ID == "" {
		dataset.ID = fmt.Sprintf("ds-%s-%d", dataset.Name, time.Now().UnixNano())
	}

	// Set timestamps
	now := time.Now()
	dataset.CreatedAt = now
	dataset.UpdatedAt = now

	// Initialize version if not set
	if dataset.Version == "" {
		dataset.Version = "v1"
	}

	// Calculate hash if not provided
	if dataset.Hash == "" && dataset.StoragePath != "" {
		hash, err := m.calculateHash(ctx, dataset.StoragePath)
		if err != nil {
			// Log warning but don't fail
			fmt.Printf("Warning: could not calculate hash: %v\n", err)
		} else {
			dataset.Hash = hash
		}
	}

	// Store dataset
	m.datasets[dataset.ID] = dataset

	// Create initial version
	version := &DatasetVersion{
		Version:     dataset.Version,
		DatasetID:   dataset.ID,
		Hash:        dataset.Hash,
		Size:        dataset.Size,
		NumFiles:    dataset.NumFiles,
		StoragePath: dataset.StoragePath,
		CreatedAt:   now,
		CreatedBy:   dataset.CreatedBy,
		ChangeLog:   "Initial version",
	}
	m.versions[dataset.ID] = []*DatasetVersion{version}

	// Track lineage from parent datasets
	for _, parentID := range dataset.ParentDatasets {
		edge := LineageEdge{
			SourceID:     parentID,
			SourceType:   "dataset",
			TargetID:     dataset.ID,
			TargetType:   "dataset",
			Relationship: "derived_from",
			CreatedAt:    now,
		}
		m.lineageEdges = append(m.lineageEdges, edge)
	}

	return dataset, nil
}

// CreateVersion creates a new version of a dataset
func (m *DataVersionManager) CreateVersion(ctx context.Context, datasetID string, newPath string, changelog string, createdBy string) (*DatasetVersion, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	dataset, exists := m.datasets[datasetID]
	if !exists {
		return nil, fmt.Errorf("dataset not found: %s", datasetID)
	}

	// Get previous versions
	versions := m.versions[datasetID]
	var parentHash string
	var lastVersion int
	if len(versions) > 0 {
		lastVer := versions[len(versions)-1]
		parentHash = lastVer.Hash
		fmt.Sscanf(lastVer.Version, "v%d", &lastVersion)
	}

	// Calculate new hash
	hash, err := m.calculateHash(ctx, newPath)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate hash: %w", err)
	}

	// Check if content actually changed
	if hash == parentHash {
		return nil, fmt.Errorf("content unchanged, no new version created")
	}

	// Get file stats
	size, numFiles, err := m.getPathStats(ctx, newPath)
	if err != nil {
		return nil, fmt.Errorf("failed to get path stats: %w", err)
	}

	// Create new version
	now := time.Now()
	version := &DatasetVersion{
		Version:     fmt.Sprintf("v%d", lastVersion+1),
		DatasetID:   datasetID,
		Hash:        hash,
		Size:        size,
		NumFiles:    numFiles,
		StoragePath: newPath,
		CreatedAt:   now,
		CreatedBy:   createdBy,
		ChangeLog:   changelog,
		ParentHash:  parentHash,
	}

	// Update dataset
	dataset.Version = version.Version
	dataset.Hash = hash
	dataset.Size = size
	dataset.NumFiles = numFiles
	dataset.StoragePath = newPath
	dataset.UpdatedAt = now

	// Store version
	m.versions[datasetID] = append(m.versions[datasetID], version)

	return version, nil
}

// GetDataset retrieves a dataset by ID
func (m *DataVersionManager) GetDataset(datasetID string) (*Dataset, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	dataset, exists := m.datasets[datasetID]
	if !exists {
		return nil, fmt.Errorf("dataset not found: %s", datasetID)
	}

	return dataset, nil
}

// GetVersion retrieves a specific version of a dataset
func (m *DataVersionManager) GetVersion(datasetID, version string) (*DatasetVersion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	versions, exists := m.versions[datasetID]
	if !exists {
		return nil, fmt.Errorf("dataset not found: %s", datasetID)
	}

	for _, v := range versions {
		if v.Version == version || v.Hash == version {
			return v, nil
		}
	}

	return nil, fmt.Errorf("version not found: %s", version)
}

// ListVersions lists all versions of a dataset
func (m *DataVersionManager) ListVersions(datasetID string) ([]*DatasetVersion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	versions, exists := m.versions[datasetID]
	if !exists {
		return nil, fmt.Errorf("dataset not found: %s", datasetID)
	}

	return versions, nil
}

// RecordTransform records a data transformation
func (m *DataVersionManager) RecordTransform(ctx context.Context, transform *Transform) (*Transform, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Generate ID if not provided
	if transform.ID == "" {
		transform.ID = fmt.Sprintf("tx-%s-%d", transform.Name, time.Now().UnixNano())
	}

	transform.CreatedAt = time.Now()
	transform.Status = "completed"

	// Store transform
	m.transforms[transform.ID] = transform

	// Create lineage edges for inputs
	for _, inputID := range transform.InputDatasets {
		edge := LineageEdge{
			SourceID:     inputID,
			SourceType:   "dataset",
			TargetID:     transform.ID,
			TargetType:   "transform",
			Relationship: "input_to",
			CreatedAt:    transform.CreatedAt,
		}
		m.lineageEdges = append(m.lineageEdges, edge)
	}

	// Create lineage edges for outputs
	for _, outputID := range transform.OutputDatasets {
		edge := LineageEdge{
			SourceID:     transform.ID,
			SourceType:   "transform",
			TargetID:     outputID,
			TargetType:   "dataset",
			Relationship: "produced",
			CreatedAt:    transform.CreatedAt,
		}
		m.lineageEdges = append(m.lineageEdges, edge)
	}

	return transform, nil
}

// RecordDataUsage records that a dataset was used by a job/experiment
func (m *DataVersionManager) RecordDataUsage(ctx context.Context, usage *DataUsage) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	usage.AccessedAt = time.Now()

	// Verify dataset exists
	dataset, exists := m.datasets[usage.DatasetID]
	if !exists {
		return fmt.Errorf("dataset not found: %s", usage.DatasetID)
	}

	// Set hash if not provided
	if usage.DatasetHash == "" {
		usage.DatasetHash = dataset.Hash
	}

	m.dataUsage = append(m.dataUsage, *usage)

	// Create lineage edge
	targetType := "job"
	if usage.ExperimentID != "" {
		targetType = "experiment"
	}

	edge := LineageEdge{
		SourceID:     usage.DatasetID,
		SourceType:   "dataset",
		TargetID:     usage.JobID,
		TargetType:   targetType,
		Relationship: "trained_on",
		CreatedAt:    usage.AccessedAt,
	}
	m.lineageEdges = append(m.lineageEdges, edge)

	return nil
}

// GetLineage retrieves the full lineage graph for a dataset or model
func (m *DataVersionManager) GetLineage(ctx context.Context, rootID string, rootType string, depth int) (*LineageGraph, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	graph := &LineageGraph{
		RootID:   rootID,
		RootType: rootType,
		Nodes:    make([]LineageNode, 0),
		Edges:    make([]LineageEdge, 0),
		Depth:    depth,
	}

	// BFS to build lineage graph
	visited := make(map[string]bool)
	queue := []struct {
		id      string
		nodeType string
		level   int
	}{{rootID, rootType, 0}}

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		if visited[current.id] || current.level > depth {
			continue
		}
		visited[current.id] = true

		// Add node
		node := LineageNode{
			ID:   current.id,
			Type: current.nodeType,
		}

		// Enrich node with metadata
		switch current.nodeType {
		case "dataset":
			if ds, exists := m.datasets[current.id]; exists {
				node.Name = ds.Name
				node.Version = ds.Version
				node.Metadata = map[string]interface{}{
					"size":     ds.Size,
					"type":     ds.Type,
					"hash":     ds.Hash,
				}
			}
		case "transform":
			if tx, exists := m.transforms[current.id]; exists {
				node.Name = tx.Name
				node.Metadata = map[string]interface{}{
					"type":   tx.Type,
					"status": tx.Status,
				}
			}
		}

		graph.Nodes = append(graph.Nodes, node)

		// Find connected edges (both upstream and downstream)
		for _, edge := range m.lineageEdges {
			if edge.SourceID == current.id {
				graph.Edges = append(graph.Edges, edge)
				if !visited[edge.TargetID] {
					queue = append(queue, struct {
						id       string
						nodeType string
						level    int
					}{edge.TargetID, edge.TargetType, current.level + 1})
				}
			}
			if edge.TargetID == current.id {
				graph.Edges = append(graph.Edges, edge)
				if !visited[edge.SourceID] {
					queue = append(queue, struct {
						id       string
						nodeType string
						level    int
					}{edge.SourceID, edge.SourceType, current.level + 1})
				}
			}
		}
	}

	return graph, nil
}

// GetDatasetUsage returns all experiments/jobs that used a dataset
func (m *DataVersionManager) GetDatasetUsage(datasetID string) ([]DataUsage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var usages []DataUsage
	for _, usage := range m.dataUsage {
		if usage.DatasetID == datasetID {
			usages = append(usages, usage)
		}
	}

	return usages, nil
}

// GetJobDatasets returns all datasets used by a job
func (m *DataVersionManager) GetJobDatasets(jobID string) ([]DataUsage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var usages []DataUsage
	for _, usage := range m.dataUsage {
		if usage.JobID == jobID {
			usages = append(usages, usage)
		}
	}

	return usages, nil
}

// DiffVersions compares two versions of a dataset
func (m *DataVersionManager) DiffVersions(datasetID, version1, version2 string) (*VersionDiff, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	v1, err := m.GetVersion(datasetID, version1)
	if err != nil {
		return nil, err
	}

	v2, err := m.GetVersion(datasetID, version2)
	if err != nil {
		return nil, err
	}

	diff := &VersionDiff{
		DatasetID:    datasetID,
		Version1:     v1.Version,
		Version2:     v2.Version,
		Hash1:        v1.Hash,
		Hash2:        v2.Hash,
		SizeDiff:     v2.Size - v1.Size,
		FilesDiff:    v2.NumFiles - v1.NumFiles,
		ContentMatch: v1.Hash == v2.Hash,
	}

	return diff, nil
}

// VersionDiff represents the difference between two versions
type VersionDiff struct {
	DatasetID    string `json:"dataset_id"`
	Version1     string `json:"version1"`
	Version2     string `json:"version2"`
	Hash1        string `json:"hash1"`
	Hash2        string `json:"hash2"`
	SizeDiff     int64  `json:"size_diff"`
	FilesDiff    int    `json:"files_diff"`
	ContentMatch bool   `json:"content_match"`
}

// SearchDatasets searches for datasets matching criteria
func (m *DataVersionManager) SearchDatasets(query DatasetQuery) ([]*Dataset, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var results []*Dataset
	for _, dataset := range m.datasets {
		if m.matchesQuery(dataset, query) {
			results = append(results, dataset)
		}
	}

	return results, nil
}

// DatasetQuery represents search criteria for datasets
type DatasetQuery struct {
	Name    string            `json:"name,omitempty"`
	Type    DatasetType       `json:"type,omitempty"`
	Owner   string            `json:"owner,omitempty"`
	Team    string            `json:"team,omitempty"`
	Project string            `json:"project,omitempty"`
	Tags    map[string]string `json:"tags,omitempty"`
}

func (m *DataVersionManager) matchesQuery(dataset *Dataset, query DatasetQuery) bool {
	if query.Name != "" && dataset.Name != query.Name {
		return false
	}
	if query.Type != "" && dataset.Type != query.Type {
		return false
	}
	if query.Owner != "" && dataset.Owner != query.Owner {
		return false
	}
	if query.Team != "" && dataset.Team != query.Team {
		return false
	}
	if query.Project != "" && dataset.Project != query.Project {
		return false
	}
	for key, value := range query.Tags {
		if dataset.Tags[key] != value {
			return false
		}
	}
	return true
}

// calculateHash calculates a content hash for a path
func (m *DataVersionManager) calculateHash(ctx context.Context, path string) (string, error) {
	// For local paths, calculate hash of files
	// For cloud paths, this would need cloud-specific implementation

	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	h := sha256.New()

	if info.IsDir() {
		// Hash directory contents
		err = filepath.Walk(path, func(filePath string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}

			// Add relative path to hash
			relPath, _ := filepath.Rel(path, filePath)
			h.Write([]byte(relPath))

			// Add file content hash
			f, err := os.Open(filePath)
			if err != nil {
				return err
			}
			defer f.Close()

			if _, err := io.Copy(h, f); err != nil {
				return err
			}

			return nil
		})
		if err != nil {
			return "", err
		}
	} else {
		// Hash single file
		f, err := os.Open(path)
		if err != nil {
			return "", err
		}
		defer f.Close()

		if _, err := io.Copy(h, f); err != nil {
			return "", err
		}
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// getPathStats gets size and file count for a path
func (m *DataVersionManager) getPathStats(ctx context.Context, path string) (int64, int, error) {
	var totalSize int64
	var fileCount int

	info, err := os.Stat(path)
	if err != nil {
		return 0, 0, err
	}

	if info.IsDir() {
		err = filepath.Walk(path, func(filePath string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if !info.IsDir() {
				totalSize += info.Size()
				fileCount++
			}
			return nil
		})
		if err != nil {
			return 0, 0, err
		}
	} else {
		totalSize = info.Size()
		fileCount = 1
	}

	return totalSize, fileCount, nil
}

// DeprecateVersion marks a version as deprecated
func (m *DataVersionManager) DeprecateVersion(datasetID, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	versions, exists := m.versions[datasetID]
	if !exists {
		return fmt.Errorf("dataset not found: %s", datasetID)
	}

	for _, v := range versions {
		if v.Version == version {
			v.IsDeprecated = true
			return nil
		}
	}

	return fmt.Errorf("version not found: %s", version)
}

// ValidateDatasetForJob checks if a dataset is appropriate for a job
func (m *DataVersionManager) ValidateDatasetForJob(ctx context.Context, datasetID string, requirements DatasetRequirements) (*ValidationResult, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	dataset, exists := m.datasets[datasetID]
	if !exists {
		return nil, fmt.Errorf("dataset not found: %s", datasetID)
	}

	result := &ValidationResult{
		DatasetID: datasetID,
		Valid:     true,
		Warnings:  make([]string, 0),
		Errors:    make([]string, 0),
	}

	// Check type
	if requirements.Type != "" && dataset.Type != requirements.Type {
		result.Errors = append(result.Errors, fmt.Sprintf("expected type %s, got %s", requirements.Type, dataset.Type))
		result.Valid = false
	}

	// Check minimum size
	if requirements.MinSize > 0 && dataset.Size < requirements.MinSize {
		result.Errors = append(result.Errors, fmt.Sprintf("dataset too small: %d < %d bytes", dataset.Size, requirements.MinSize))
		result.Valid = false
	}

	// Check maximum size
	if requirements.MaxSize > 0 && dataset.Size > requirements.MaxSize {
		result.Errors = append(result.Errors, fmt.Sprintf("dataset too large: %d > %d bytes", dataset.Size, requirements.MaxSize))
		result.Valid = false
	}

	// Check required tags
	for key, value := range requirements.RequiredTags {
		if dataset.Tags[key] != value {
			result.Errors = append(result.Errors, fmt.Sprintf("missing or mismatched tag: %s=%s", key, value))
			result.Valid = false
		}
	}

	// Check for deprecated version
	versions := m.versions[datasetID]
	for _, v := range versions {
		if v.Version == dataset.Version && v.IsDeprecated {
			result.Warnings = append(result.Warnings, "using deprecated version")
		}
	}

	return result, nil
}

// DatasetRequirements specifies requirements for a dataset
type DatasetRequirements struct {
	Type         DatasetType       `json:"type,omitempty"`
	MinSize      int64             `json:"min_size,omitempty"`
	MaxSize      int64             `json:"max_size,omitempty"`
	RequiredTags map[string]string `json:"required_tags,omitempty"`
}

// ValidationResult represents the result of dataset validation
type ValidationResult struct {
	DatasetID string   `json:"dataset_id"`
	Valid     bool     `json:"valid"`
	Warnings  []string `json:"warnings"`
	Errors    []string `json:"errors"`
}
