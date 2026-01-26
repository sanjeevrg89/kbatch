// Package secrets provides HashiCorp Vault integration for secure secrets management
// Supports dynamic credentials, encryption, and secret rotation
package secrets

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// SecretType categorizes secrets
type SecretType string

const (
	SecretTypeKV           SecretType = "kv"          // Key-value secrets
	SecretTypeDB           SecretType = "database"    // Database credentials
	SecretTypeAWS          SecretType = "aws"         // AWS credentials
	SecretTypeGCP          SecretType = "gcp"         // GCP credentials
	SecretTypeAzure        SecretType = "azure"       // Azure credentials
	SecretTypeKubernetes   SecretType = "kubernetes"  // Kubernetes tokens
	SecretTypePKI          SecretType = "pki"         // PKI certificates
	SecretTypeSSH          SecretType = "ssh"         // SSH keys
	SecretTypeTransit      SecretType = "transit"     // Encryption keys
)

// Secret represents a secret retrieved from Vault
type Secret struct {
	// Path where the secret is stored
	Path string `json:"path"`

	// Type of secret
	Type SecretType `json:"type"`

	// Data contains the secret data
	Data map[string]interface{} `json:"data"`

	// Metadata
	Metadata SecretMetadata `json:"metadata"`

	// Lease information (for dynamic secrets)
	LeaseID       string        `json:"lease_id,omitempty"`
	LeaseDuration time.Duration `json:"lease_duration,omitempty"`
	Renewable     bool          `json:"renewable,omitempty"`
}

// SecretMetadata contains metadata about a secret
type SecretMetadata struct {
	CreatedTime  time.Time `json:"created_time"`
	UpdatedTime  time.Time `json:"updated_time"`
	Version      int       `json:"version"`
	DeletedTime  time.Time `json:"deleted_time,omitempty"`
	Destroyed    bool      `json:"destroyed"`
}

// VaultConfig configures the Vault client
type VaultConfig struct {
	// Address of the Vault server
	Address string `json:"address"`

	// Authentication method
	AuthMethod string `json:"auth_method"` // token, kubernetes, aws, approle

	// Token for token auth
	Token string `json:"token,omitempty"`

	// Kubernetes auth config
	KubernetesRole string `json:"kubernetes_role,omitempty"`
	KubernetesPath string `json:"kubernetes_path,omitempty"`

	// AppRole auth config
	AppRoleID     string `json:"approle_id,omitempty"`
	AppRoleSecret string `json:"approle_secret,omitempty"`

	// AWS auth config
	AWSRole   string `json:"aws_role,omitempty"`
	AWSRegion string `json:"aws_region,omitempty"`

	// TLS config
	TLSCACert     string `json:"tls_ca_cert,omitempty"`
	TLSClientCert string `json:"tls_client_cert,omitempty"`
	TLSClientKey  string `json:"tls_client_key,omitempty"`
	TLSSkipVerify bool   `json:"tls_skip_verify,omitempty"`

	// Namespace (Vault Enterprise)
	Namespace string `json:"namespace,omitempty"`

	// Default mount paths
	KVMountPath string `json:"kv_mount_path,omitempty"`

	// Token renewal config
	TokenRenewalInterval time.Duration `json:"token_renewal_interval,omitempty"`
}

// DefaultVaultConfig returns sensible defaults
func DefaultVaultConfig() *VaultConfig {
	return &VaultConfig{
		Address:              os.Getenv("VAULT_ADDR"),
		Token:                os.Getenv("VAULT_TOKEN"),
		AuthMethod:           "token",
		KVMountPath:          "secret",
		KubernetesPath:       "auth/kubernetes",
		TokenRenewalInterval: 5 * time.Minute,
	}
}

// VaultClient provides access to HashiCorp Vault
type VaultClient struct {
	mu         sync.RWMutex
	config     *VaultConfig
	httpClient *http.Client
	token      string
	tokenTTL   time.Duration
	stopCh     chan struct{}

	// Cache for secrets
	cache      map[string]*cachedSecret
	cacheTTL   time.Duration
}

type cachedSecret struct {
	secret    *Secret
	expiresAt time.Time
}

// NewVaultClient creates a new Vault client
func NewVaultClient(config *VaultConfig) (*VaultClient, error) {
	if config == nil {
		config = DefaultVaultConfig()
	}

	if config.Address == "" {
		return nil, fmt.Errorf("vault address is required")
	}

	client := &VaultClient{
		config:     config,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		token:      config.Token,
		cache:      make(map[string]*cachedSecret),
		cacheTTL:   5 * time.Minute,
		stopCh:     make(chan struct{}),
	}

	// Configure TLS if needed
	if config.TLSCACert != "" || config.TLSClientCert != "" {
		// In production, configure TLS transport
	}

	return client, nil
}

// Initialize authenticates with Vault using configured auth method
func (c *VaultClient) Initialize(ctx context.Context) error {
	switch c.config.AuthMethod {
	case "token":
		// Token is already set
		if c.config.Token == "" {
			return fmt.Errorf("vault token is required for token auth")
		}
		c.token = c.config.Token

	case "kubernetes":
		return c.authenticateKubernetes(ctx)

	case "approle":
		return c.authenticateAppRole(ctx)

	case "aws":
		return c.authenticateAWS(ctx)

	default:
		return fmt.Errorf("unsupported auth method: %s", c.config.AuthMethod)
	}

	// Start token renewal if needed
	if c.config.TokenRenewalInterval > 0 {
		go c.renewTokenLoop()
	}

	return nil
}

// GetSecret retrieves a secret from Vault
func (c *VaultClient) GetSecret(ctx context.Context, path string) (*Secret, error) {
	// Check cache
	if cached := c.getFromCache(path); cached != nil {
		return cached, nil
	}

	// Build request URL
	url := fmt.Sprintf("%s/v1/%s/%s", c.config.Address, c.config.KVMountPath, path)

	// For KV v2, use data path
	if !strings.Contains(path, "/data/") {
		url = fmt.Sprintf("%s/v1/%s/data/%s", c.config.Address, c.config.KVMountPath, path)
	}

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get secret: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("secret not found: %s", path)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Data     map[string]interface{} `json:"data"`
			Metadata struct {
				CreatedTime string `json:"created_time"`
				Version     int    `json:"version"`
			} `json:"metadata"`
		} `json:"data"`
		LeaseID       string `json:"lease_id"`
		LeaseDuration int    `json:"lease_duration"`
		Renewable     bool   `json:"renewable"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	createdTime, _ := time.Parse(time.RFC3339, result.Data.Metadata.CreatedTime)

	secret := &Secret{
		Path: path,
		Type: SecretTypeKV,
		Data: result.Data.Data,
		Metadata: SecretMetadata{
			CreatedTime: createdTime,
			Version:     result.Data.Metadata.Version,
		},
		LeaseID:       result.LeaseID,
		LeaseDuration: time.Duration(result.LeaseDuration) * time.Second,
		Renewable:     result.Renewable,
	}

	// Cache the secret
	c.addToCache(path, secret)

	return secret, nil
}

// PutSecret stores a secret in Vault
func (c *VaultClient) PutSecret(ctx context.Context, path string, data map[string]interface{}) error {
	url := fmt.Sprintf("%s/v1/%s/data/%s", c.config.Address, c.config.KVMountPath, path)

	body, err := json.Marshal(map[string]interface{}{
		"data": data,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal data: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()
	req.Header.Set("Content-Type", "application/json")

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to put secret: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Invalidate cache
	c.removeFromCache(path)

	return nil
}

// DeleteSecret deletes a secret from Vault
func (c *VaultClient) DeleteSecret(ctx context.Context, path string) error {
	url := fmt.Sprintf("%s/v1/%s/data/%s", c.config.Address, c.config.KVMountPath, path)

	req, err := http.NewRequestWithContext(ctx, "DELETE", url, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to delete secret: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	// Invalidate cache
	c.removeFromCache(path)

	return nil
}

// GetDatabaseCredentials retrieves dynamic database credentials
func (c *VaultClient) GetDatabaseCredentials(ctx context.Context, role string) (*DatabaseCredentials, error) {
	url := fmt.Sprintf("%s/v1/database/creds/%s", c.config.Address, role)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get database credentials: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			Username string `json:"username"`
			Password string `json:"password"`
		} `json:"data"`
		LeaseID       string `json:"lease_id"`
		LeaseDuration int    `json:"lease_duration"`
		Renewable     bool   `json:"renewable"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &DatabaseCredentials{
		Username:      result.Data.Username,
		Password:      result.Data.Password,
		LeaseID:       result.LeaseID,
		LeaseDuration: time.Duration(result.LeaseDuration) * time.Second,
		Renewable:     result.Renewable,
	}, nil
}

// GetAWSCredentials retrieves dynamic AWS credentials
func (c *VaultClient) GetAWSCredentials(ctx context.Context, role string) (*AWSCredentials, error) {
	url := fmt.Sprintf("%s/v1/aws/creds/%s", c.config.Address, role)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get AWS credentials: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Data struct {
			AccessKey     string `json:"access_key"`
			SecretKey     string `json:"secret_key"`
			SecurityToken string `json:"security_token"`
		} `json:"data"`
		LeaseID       string `json:"lease_id"`
		LeaseDuration int    `json:"lease_duration"`
		Renewable     bool   `json:"renewable"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return &AWSCredentials{
		AccessKeyID:     result.Data.AccessKey,
		SecretAccessKey: result.Data.SecretKey,
		SessionToken:    result.Data.SecurityToken,
		LeaseID:         result.LeaseID,
		LeaseDuration:   time.Duration(result.LeaseDuration) * time.Second,
		Renewable:       result.Renewable,
	}, nil
}

// Encrypt encrypts data using Vault's transit engine
func (c *VaultClient) Encrypt(ctx context.Context, keyName string, plaintext []byte) (string, error) {
	url := fmt.Sprintf("%s/v1/transit/encrypt/%s", c.config.Address, keyName)

	body, err := json.Marshal(map[string]interface{}{
		"plaintext": plaintext,
	})
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()
	req.Header.Set("Content-Type", "application/json")

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to encrypt: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			Ciphertext string `json:"ciphertext"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Data.Ciphertext, nil
}

// Decrypt decrypts data using Vault's transit engine
func (c *VaultClient) Decrypt(ctx context.Context, keyName string, ciphertext string) ([]byte, error) {
	url := fmt.Sprintf("%s/v1/transit/decrypt/%s", c.config.Address, keyName)

	body, err := json.Marshal(map[string]interface{}{
		"ciphertext": ciphertext,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()
	req.Header.Set("Content-Type", "application/json")

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Data struct {
			Plaintext []byte `json:"plaintext"`
		} `json:"data"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	return result.Data.Plaintext, nil
}

// RenewLease renews a secret lease
func (c *VaultClient) RenewLease(ctx context.Context, leaseID string, increment time.Duration) error {
	url := fmt.Sprintf("%s/v1/sys/leases/renew", c.config.Address)

	body, err := json.Marshal(map[string]interface{}{
		"lease_id":  leaseID,
		"increment": int(increment.Seconds()),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "PUT", url, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()
	req.Header.Set("Content-Type", "application/json")

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to renew lease: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// Close closes the Vault client
func (c *VaultClient) Close() error {
	close(c.stopCh)
	return nil
}

// ============================================================================
// CREDENTIAL TYPES
// ============================================================================

// DatabaseCredentials represents database credentials from Vault
type DatabaseCredentials struct {
	Username      string        `json:"username"`
	Password      string        `json:"password"`
	LeaseID       string        `json:"lease_id"`
	LeaseDuration time.Duration `json:"lease_duration"`
	Renewable     bool          `json:"renewable"`
}

// AWSCredentials represents AWS credentials from Vault
type AWSCredentials struct {
	AccessKeyID     string        `json:"access_key_id"`
	SecretAccessKey string        `json:"secret_access_key"`
	SessionToken    string        `json:"session_token,omitempty"`
	LeaseID         string        `json:"lease_id"`
	LeaseDuration   time.Duration `json:"lease_duration"`
	Renewable       bool          `json:"renewable"`
}

// ============================================================================
// AUTHENTICATION METHODS
// ============================================================================

func (c *VaultClient) authenticateKubernetes(ctx context.Context) error {
	// Read service account token
	tokenPath := "/var/run/secrets/kubernetes.io/serviceaccount/token"
	jwt, err := os.ReadFile(tokenPath)
	if err != nil {
		return fmt.Errorf("failed to read service account token: %w", err)
	}

	url := fmt.Sprintf("%s/v1/%s/login", c.config.Address, c.config.KubernetesPath)

	body, err := json.Marshal(map[string]interface{}{
		"role": c.config.KubernetesRole,
		"jwt":  string(jwt),
	})
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to authenticate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Auth struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int    `json:"lease_duration"`
		} `json:"auth"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	c.mu.Lock()
	c.token = result.Auth.ClientToken
	c.tokenTTL = time.Duration(result.Auth.LeaseDuration) * time.Second
	c.mu.Unlock()

	return nil
}

func (c *VaultClient) authenticateAppRole(ctx context.Context) error {
	url := fmt.Sprintf("%s/v1/auth/approle/login", c.config.Address)

	body, err := json.Marshal(map[string]interface{}{
		"role_id":   c.config.AppRoleID,
		"secret_id": c.config.AppRoleSecret,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to authenticate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("vault returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Auth struct {
			ClientToken   string `json:"client_token"`
			LeaseDuration int    `json:"lease_duration"`
		} `json:"auth"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	c.mu.Lock()
	c.token = result.Auth.ClientToken
	c.tokenTTL = time.Duration(result.Auth.LeaseDuration) * time.Second
	c.mu.Unlock()

	return nil
}

func (c *VaultClient) authenticateAWS(ctx context.Context) error {
	// AWS IAM auth would use AWS STS to sign a request
	// This is a simplified placeholder
	return fmt.Errorf("AWS auth not yet implemented")
}

func (c *VaultClient) renewTokenLoop() {
	ticker := time.NewTicker(c.config.TokenRenewalInterval)
	defer ticker.Stop()

	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.renewToken()
		}
	}
}

func (c *VaultClient) renewToken() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	url := fmt.Sprintf("%s/v1/auth/token/renew-self", c.config.Address)

	req, err := http.NewRequestWithContext(ctx, "POST", url, nil)
	if err != nil {
		return
	}

	c.mu.RLock()
	req.Header.Set("X-Vault-Token", c.token)
	c.mu.RUnlock()

	if c.config.Namespace != "" {
		req.Header.Set("X-Vault-Namespace", c.config.Namespace)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Token renewal failed - re-authenticate
		c.Initialize(ctx)
	}
}

// ============================================================================
// CACHE METHODS
// ============================================================================

func (c *VaultClient) getFromCache(path string) *Secret {
	c.mu.RLock()
	defer c.mu.RUnlock()

	cached, ok := c.cache[path]
	if !ok {
		return nil
	}

	if time.Now().After(cached.expiresAt) {
		return nil
	}

	return cached.secret
}

func (c *VaultClient) addToCache(path string, secret *Secret) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.cache[path] = &cachedSecret{
		secret:    secret,
		expiresAt: time.Now().Add(c.cacheTTL),
	}
}

func (c *VaultClient) removeFromCache(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.cache, path)
}

// ============================================================================
// GLOBAL VAULT CLIENT
// ============================================================================

var (
	globalVault   *VaultClient
	globalVaultMu sync.RWMutex
)

// SetGlobalVault sets the global Vault client
func SetGlobalVault(client *VaultClient) {
	globalVaultMu.Lock()
	defer globalVaultMu.Unlock()
	globalVault = client
}

// GetGlobalVault returns the global Vault client
func GetGlobalVault() *VaultClient {
	globalVaultMu.RLock()
	defer globalVaultMu.RUnlock()
	return globalVault
}

// GetSecret retrieves a secret using the global Vault client
func GetSecret(ctx context.Context, path string) (*Secret, error) {
	client := GetGlobalVault()
	if client == nil {
		return nil, fmt.Errorf("vault client not initialized")
	}
	return client.GetSecret(ctx, path)
}
