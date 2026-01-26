// QuantumHPC - Storage Gateway
// Unified storage access across AWS S3, GCP GCS, and Azure Blob
package storage

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"cloud.google.com/go/storage"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
)

// CloudProvider represents a cloud storage provider
type CloudProvider string

const (
	ProviderAWS   CloudProvider = "aws"
	ProviderGCP   CloudProvider = "gcp"
	ProviderAzure CloudProvider = "azure"
)

// StorageGateway provides unified access to multi-cloud storage
type StorageGateway struct {
	awsClient   *s3.Client
	gcsClient   *storage.Client
	azureClient *azblob.Client

	// Bucket/container mappings
	bucketMap map[string]CloudBackend
}

// CloudBackend represents a backend storage location
type CloudBackend struct {
	Provider   CloudProvider
	Bucket     string
	Region     string
}

// ObjectMeta represents metadata about a storage object
type ObjectMeta struct {
	Key          string
	Size         int64
	LastModified string
	ETag         string
}

// NewStorageGateway creates a new storage gateway
func NewStorageGateway(ctx context.Context) (*StorageGateway, error) {
	gateway := &StorageGateway{
		bucketMap: make(map[string]CloudBackend),
	}

	// Initialize AWS S3 client
	awsCfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}
	gateway.awsClient = s3.NewFromConfig(awsCfg)

	// Initialize GCP GCS client
	gcsClient, err := storage.NewClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCS client: %w", err)
	}
	gateway.gcsClient = gcsClient

	// Initialize Azure Blob client (optional - only if AZURE_STORAGE_ACCOUNT is set)
	azureStorageAccount := os.Getenv("AZURE_STORAGE_ACCOUNT")
	if azureStorageAccount != "" {
		azureCred, err := azidentity.NewDefaultAzureCredential(nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create Azure credential: %w", err)
		}
		azureServiceURL := fmt.Sprintf("https://%s.blob.core.windows.net/", azureStorageAccount)
		azureClient, err := azblob.NewClient(azureServiceURL, azureCred, nil)
		if err != nil {
			return nil, fmt.Errorf("failed to create Azure client: %w", err)
		}
		gateway.azureClient = azureClient
	}
	// Azure client is nil if AZURE_STORAGE_ACCOUNT not set - Azure operations will return error

	// Initialize bucket mappings
	gateway.initBucketMap()

	return gateway, nil
}

// initBucketMap sets up the mapping from quantum:// URIs to cloud backends
func (g *StorageGateway) initBucketMap() {
	// Determine primary cloud from environment (default to AWS)
	primaryCloud := CloudProvider(os.Getenv("QUANTUM_PRIMARY_CLOUD"))
	if primaryCloud == "" {
		primaryCloud = ProviderAWS
	}

	// AWS bucket mappings
	awsBuckets := map[string]CloudBackend{
		"datasets": {Provider: ProviderAWS, Bucket: "quantum-prod-data", Region: "us-east-1"},
		"models":   {Provider: ProviderAWS, Bucket: "quantum-prod-models", Region: "us-east-1"},
		"checkpoints": {Provider: ProviderAWS, Bucket: "quantum-prod-checkpoints", Region: "us-east-1"},
		"logs":     {Provider: ProviderAWS, Bucket: "quantum-prod-logs", Region: "us-east-1"},
	}

	// GCP bucket mappings
	gcpBuckets := map[string]CloudBackend{
		"datasets": {Provider: ProviderGCP, Bucket: "quantum-prod-gcp-data", Region: "us-central1"},
		"models":   {Provider: ProviderGCP, Bucket: "quantum-prod-gcp-models", Region: "us-central1"},
		"checkpoints": {Provider: ProviderGCP, Bucket: "quantum-prod-gcp-checkpoints", Region: "us-central1"},
		"logs":     {Provider: ProviderGCP, Bucket: "quantum-prod-gcp-logs", Region: "us-central1"},
	}

	// Azure container mappings
	azureBuckets := map[string]CloudBackend{
		"datasets": {Provider: ProviderAzure, Bucket: "quantum-prod-azure-data", Region: "eastus"},
		"models":   {Provider: ProviderAzure, Bucket: "quantum-prod-azure-models", Region: "eastus"},
		"checkpoints": {Provider: ProviderAzure, Bucket: "quantum-prod-azure-checkpoints", Region: "eastus"},
		"logs":     {Provider: ProviderAzure, Bucket: "quantum-prod-azure-logs", Region: "eastus"},
	}

	// Select bucket mappings based on primary cloud
	switch primaryCloud {
	case ProviderGCP:
		g.bucketMap = gcpBuckets
	case ProviderAzure:
		g.bucketMap = azureBuckets
	default:
		g.bucketMap = awsBuckets
	}

	// Allow per-bucket overrides via environment variables
	// Format: QUANTUM_BUCKET_<NAME>_PROVIDER, QUANTUM_BUCKET_<NAME>_BUCKET, QUANTUM_BUCKET_<NAME>_REGION
	for _, name := range []string{"datasets", "models", "checkpoints", "logs"} {
		envPrefix := fmt.Sprintf("QUANTUM_BUCKET_%s", strings.ToUpper(name))
		if provider := os.Getenv(envPrefix + "_PROVIDER"); provider != "" {
			bucket := os.Getenv(envPrefix + "_BUCKET")
			region := os.Getenv(envPrefix + "_REGION")
			if bucket != "" {
				g.bucketMap[name] = CloudBackend{
					Provider: CloudProvider(provider),
					Bucket:   bucket,
					Region:   region,
				}
			}
		}
	}
}

// ParseQuantumURI parses a quantum:// URI
// Format: quantum://bucket/path/to/object
func (g *StorageGateway) ParseQuantumURI(uri string) (string, string, error) {
	if !strings.HasPrefix(uri, "quantum://") {
		return "", "", fmt.Errorf("invalid quantum URI: %s", uri)
	}

	parsed, err := url.Parse(uri)
	if err != nil {
		return "", "", fmt.Errorf("failed to parse URI: %w", err)
	}

	bucket := parsed.Host
	key := strings.TrimPrefix(parsed.Path, "/")

	return bucket, key, nil
}

// GetCloudURI converts a quantum:// URI to a cloud-specific URI
// based on the target cloud
func (g *StorageGateway) GetCloudURI(quantumURI string, targetCloud CloudProvider) (string, error) {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return "", err
	}

	backend, ok := g.bucketMap[bucket]
	if !ok {
		return "", fmt.Errorf("unknown bucket: %s", bucket)
	}

	switch targetCloud {
	case ProviderAWS:
		return fmt.Sprintf("s3://%s/%s", backend.Bucket, key), nil
	case ProviderGCP:
		// Map to GCS equivalent
		gcsBucket := strings.Replace(backend.Bucket, "quantum-prod", "quantum-prod-gcp", 1)
		return fmt.Sprintf("gs://%s/%s", gcsBucket, key), nil
	case ProviderAzure:
		// Map to Azure Blob equivalent
		azureContainer := strings.Replace(backend.Bucket, "quantum-prod", "quantum-prod-azure", 1)
		return fmt.Sprintf("azure://%s/%s", azureContainer, key), nil
	default:
		return "", fmt.Errorf("unsupported cloud provider: %s", targetCloud)
	}
}

// Get retrieves an object from storage
func (g *StorageGateway) Get(ctx context.Context, quantumURI string) (io.ReadCloser, error) {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return nil, err
	}

	backend := g.bucketMap[bucket]

	switch backend.Provider {
	case ProviderAWS:
		return g.getFromS3(ctx, backend.Bucket, key)
	case ProviderGCP:
		return g.getFromGCS(ctx, backend.Bucket, key)
	case ProviderAzure:
		return g.getFromAzure(ctx, backend.Bucket, key)
	default:
		return nil, fmt.Errorf("unsupported provider: %s", backend.Provider)
	}
}

// Put stores an object to storage
func (g *StorageGateway) Put(ctx context.Context, quantumURI string, data io.Reader) error {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return err
	}

	backend := g.bucketMap[bucket]

	switch backend.Provider {
	case ProviderAWS:
		return g.putToS3(ctx, backend.Bucket, key, data)
	case ProviderGCP:
		return g.putToGCS(ctx, backend.Bucket, key, data)
	case ProviderAzure:
		return g.putToAzure(ctx, backend.Bucket, key, data)
	default:
		return fmt.Errorf("unsupported provider: %s", backend.Provider)
	}
}

// SyncToCloud copies data from source cloud to target cloud
func (g *StorageGateway) SyncToCloud(ctx context.Context, quantumURI string, targetCloud CloudProvider) error {
	// Get data from source
	reader, err := g.Get(ctx, quantumURI)
	if err != nil {
		return fmt.Errorf("failed to get source data: %w", err)
	}
	defer reader.Close()

	// Parse URI
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return err
	}

	// Put to target cloud
	targetBucket := g.getTargetBucket(bucket, targetCloud)

	switch targetCloud {
	case ProviderAWS:
		return g.putToS3(ctx, targetBucket, key, reader)
	case ProviderGCP:
		return g.putToGCS(ctx, targetBucket, key, reader)
	case ProviderAzure:
		return g.putToAzure(ctx, targetBucket, key, reader)
	default:
		return fmt.Errorf("unsupported target cloud: %s", targetCloud)
	}
}

// getTargetBucket maps a logical bucket to a cloud-specific bucket
func (g *StorageGateway) getTargetBucket(bucket string, cloud CloudProvider) string {
	switch cloud {
	case ProviderAWS:
		return fmt.Sprintf("quantum-prod-%s", bucket)
	case ProviderGCP:
		return fmt.Sprintf("quantum-prod-gcp-%s", bucket)
	case ProviderAzure:
		return fmt.Sprintf("quantum-prod-azure-%s", bucket)
	default:
		return bucket
	}
}

// AWS S3 operations
func (g *StorageGateway) getFromS3(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	result, err := g.awsClient.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get from S3: %w", err)
	}
	return result.Body, nil
}

func (g *StorageGateway) putToS3(ctx context.Context, bucket, key string, data io.Reader) error {
	_, err := g.awsClient.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   data,
	})
	if err != nil {
		return fmt.Errorf("failed to put to S3: %w", err)
	}
	return nil
}

// GCP GCS operations
func (g *StorageGateway) getFromGCS(ctx context.Context, bucket, key string) (io.ReadCloser, error) {
	obj := g.gcsClient.Bucket(bucket).Object(key)
	reader, err := obj.NewReader(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get from GCS: %w", err)
	}
	return reader, nil
}

func (g *StorageGateway) putToGCS(ctx context.Context, bucket, key string, data io.Reader) error {
	obj := g.gcsClient.Bucket(bucket).Object(key)
	writer := obj.NewWriter(ctx)

	if _, err := io.Copy(writer, data); err != nil {
		return fmt.Errorf("failed to copy to GCS: %w", err)
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("failed to close GCS writer: %w", err)
	}

	return nil
}

// Azure Blob operations
func (g *StorageGateway) getFromAzure(ctx context.Context, container, blob string) (io.ReadCloser, error) {
	if g.azureClient == nil {
		return nil, fmt.Errorf("Azure client not initialized")
	}

	// Download the blob
	response, err := g.azureClient.DownloadStream(ctx, container, blob, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to download from Azure Blob: %w", err)
	}

	return response.Body, nil
}

func (g *StorageGateway) putToAzure(ctx context.Context, container, blob string, data io.Reader) error {
	if g.azureClient == nil {
		return fmt.Errorf("Azure client not initialized")
	}

	// Read all data into memory for upload
	// Note: For large files, consider using BlockBlob with staged uploads
	dataBytes, err := io.ReadAll(data)
	if err != nil {
		return fmt.Errorf("failed to read data: %w", err)
	}

	// Upload the blob
	_, err = g.azureClient.UploadBuffer(ctx, container, blob, dataBytes, nil)
	if err != nil {
		return fmt.Errorf("failed to upload to Azure Blob: %w", err)
	}

	return nil
}

// existsInAzure checks if a blob exists in Azure storage
func (g *StorageGateway) existsInAzure(ctx context.Context, container, blob string) (bool, error) {
	if g.azureClient == nil {
		return false, fmt.Errorf("Azure client not initialized")
	}

	// Get blob properties to check existence
	_, err := g.azureClient.DownloadStream(ctx, container, blob, &azblob.DownloadStreamOptions{
		Range: azblob.HTTPRange{Offset: 0, Count: 1}, // Only fetch first byte to check existence
	})
	if err != nil {
		// Check if it's a "not found" error
		if strings.Contains(err.Error(), "BlobNotFound") || strings.Contains(err.Error(), "404") {
			return false, nil
		}
		return false, fmt.Errorf("failed to check Azure blob existence: %w", err)
	}

	return true, nil
}

// Close closes all cloud clients
func (g *StorageGateway) Close() error {
	if g.gcsClient != nil {
		return g.gcsClient.Close()
	}
	return nil
}

// Exists checks if an object exists at the given quantum:// URI
func (g *StorageGateway) Exists(ctx context.Context, quantumURI string) (bool, error) {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return false, err
	}

	backend, ok := g.bucketMap[bucket]
	if !ok {
		return false, fmt.Errorf("unknown bucket: %s", bucket)
	}

	return g.existsInProvider(ctx, backend.Provider, backend.Bucket, key)
}

// ExistsInCloud checks if data exists in a specific cloud for a quantum URI
func (g *StorageGateway) ExistsInCloud(ctx context.Context, quantumURI string, targetCloud CloudProvider) (bool, error) {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return false, err
	}

	// Get the cloud-specific bucket name
	targetBucket := g.getTargetBucket(bucket, targetCloud)

	return g.existsInProvider(ctx, targetCloud, targetBucket, key)
}

// ExistsCloudURI checks if an object exists at a cloud-specific URI (s3://, gs://, azure://)
func (g *StorageGateway) ExistsCloudURI(ctx context.Context, cloudURI string) (bool, error) {
	provider, bucket, key, err := g.ParseCloudURI(cloudURI)
	if err != nil {
		return false, err
	}

	return g.existsInProvider(ctx, provider, bucket, key)
}

// ParseCloudURI parses a cloud-specific URI (s3://, gs://, azure://)
func (g *StorageGateway) ParseCloudURI(cloudURI string) (CloudProvider, string, string, error) {
	parsed, err := url.Parse(cloudURI)
	if err != nil {
		return "", "", "", fmt.Errorf("failed to parse cloud URI: %w", err)
	}

	bucket := parsed.Host
	key := strings.TrimPrefix(parsed.Path, "/")

	switch parsed.Scheme {
	case "s3":
		return ProviderAWS, bucket, key, nil
	case "gs":
		return ProviderGCP, bucket, key, nil
	case "azure":
		return ProviderAzure, bucket, key, nil
	default:
		return "", "", "", fmt.Errorf("unsupported cloud URI scheme: %s", parsed.Scheme)
	}
}

// existsInProvider checks existence in a specific provider
func (g *StorageGateway) existsInProvider(ctx context.Context, provider CloudProvider, bucket, key string) (bool, error) {
	switch provider {
	case ProviderAWS:
		_, err := g.awsClient.HeadObject(ctx, &s3.HeadObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		})
		if err != nil {
			// Check for "not found" error specifically
			if strings.Contains(err.Error(), "NotFound") || strings.Contains(err.Error(), "404") {
				return false, nil
			}
			return false, err
		}
		return true, nil
	case ProviderGCP:
		obj := g.gcsClient.Bucket(bucket).Object(key)
		_, err := obj.Attrs(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "object doesn't exist") {
				return false, nil
			}
			return false, err
		}
		return true, nil
	case ProviderAzure:
		return g.existsInAzure(ctx, bucket, key)
	default:
		return false, fmt.Errorf("unsupported provider: %s", provider)
	}
}

// GetPrimaryURI returns the primary cloud URI for a quantum URI
func (g *StorageGateway) GetPrimaryURI(quantumURI string) (string, error) {
	bucket, key, err := g.ParseQuantumURI(quantumURI)
	if err != nil {
		return "", err
	}

	backend, ok := g.bucketMap[bucket]
	if !ok {
		return "", fmt.Errorf("unknown bucket: %s", bucket)
	}

	switch backend.Provider {
	case ProviderAWS:
		return fmt.Sprintf("s3://%s/%s", backend.Bucket, key), nil
	case ProviderGCP:
		return fmt.Sprintf("gs://%s/%s", backend.Bucket, key), nil
	case ProviderAzure:
		return fmt.Sprintf("azure://%s/%s", backend.Bucket, key), nil
	default:
		return "", fmt.Errorf("unsupported provider: %s", backend.Provider)
	}
}

// SyncJob represents an ongoing sync operation
type SyncJob struct {
	JobID             string
	EstimatedDuration time.Duration
}

// SyncStatus represents the status of a sync operation
type SyncStatus struct {
	State            string
	PercentComplete  float64
	Duration         time.Duration
	BytesTransferred int64
	ErrorMessage     string
}

// SyncData synchronizes data from source to target cloud
func (g *StorageGateway) SyncData(ctx context.Context, sourceURI string, targetURI string) (*SyncJob, error) {
	// TODO: Implement async data sync
	// For now, return a placeholder job
	return &SyncJob{
		JobID:             fmt.Sprintf("sync-%d", time.Now().Unix()),
		EstimatedDuration: 5 * time.Minute,
	}, nil
}

// GetSyncStatus returns the status of a sync operation
func (g *StorageGateway) GetSyncStatus(ctx context.Context, jobID string) (*SyncStatus, error) {
	// TODO: Implement actual sync status tracking
	// For now, return completed status
	return &SyncStatus{
		State:            "completed",
		PercentComplete:  100.0,
		Duration:         1 * time.Minute,
		BytesTransferred: 1024 * 1024 * 100, // 100MB
	}, nil
}
