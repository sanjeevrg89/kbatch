// Package security provides mutual TLS (mTLS) for zero-trust communication
// All inter-service communication is authenticated and encrypted
package security

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// CertificateType identifies the type of certificate
type CertificateType string

const (
	CertTypeCA     CertificateType = "ca"
	CertTypeServer CertificateType = "server"
	CertTypeClient CertificateType = "client"
)

// Certificate represents a TLS certificate with its private key
type Certificate struct {
	Type        CertificateType `json:"type"`
	CommonName  string          `json:"common_name"`
	DNSNames    []string        `json:"dns_names,omitempty"`
	IPAddresses []net.IP        `json:"ip_addresses,omitempty"`
	NotBefore   time.Time       `json:"not_before"`
	NotAfter    time.Time       `json:"not_after"`
	CertPEM     []byte          `json:"cert_pem"`
	KeyPEM      []byte          `json:"key_pem,omitempty"`
	Certificate *x509.Certificate `json:"-"`
	PrivateKey  *rsa.PrivateKey   `json:"-"`
}

// MTLSConfig configures mutual TLS
type MTLSConfig struct {
	// CA certificate and key (for signing)
	CACertPath string `json:"ca_cert_path,omitempty"`
	CAKeyPath  string `json:"ca_key_path,omitempty"`

	// Server certificate and key
	ServerCertPath string `json:"server_cert_path,omitempty"`
	ServerKeyPath  string `json:"server_key_path,omitempty"`

	// Client certificate and key (for outbound connections)
	ClientCertPath string `json:"client_cert_path,omitempty"`
	ClientKeyPath  string `json:"client_key_path,omitempty"`

	// Certificate validity
	CertValidityDays int `json:"cert_validity_days,omitempty"`

	// Skip verification (ONLY for testing)
	InsecureSkipVerify bool `json:"insecure_skip_verify,omitempty"`

	// Require client certificates
	RequireClientCert bool `json:"require_client_cert,omitempty"`

	// Minimum TLS version
	MinTLSVersion uint16 `json:"min_tls_version,omitempty"`

	// Cipher suites (empty = use secure defaults)
	CipherSuites []uint16 `json:"cipher_suites,omitempty"`
}

// DefaultMTLSConfig returns secure production defaults
func DefaultMTLSConfig() *MTLSConfig {
	return &MTLSConfig{
		CertValidityDays:   365,
		RequireClientCert:  true,
		MinTLSVersion:      tls.VersionTLS13,
		InsecureSkipVerify: false,
		// TLS 1.3 cipher suites are automatically selected
	}
}

// MTLSManager manages certificates and TLS configuration
type MTLSManager struct {
	mu          sync.RWMutex
	config      *MTLSConfig
	caCert      *Certificate
	serverCert  *Certificate
	clientCert  *Certificate
	certPool    *x509.CertPool
	tlsConfig   *tls.Config
}

// NewMTLSManager creates a new mTLS manager
func NewMTLSManager(config *MTLSConfig) (*MTLSManager, error) {
	if config == nil {
		config = DefaultMTLSConfig()
	}

	m := &MTLSManager{
		config:   config,
		certPool: x509.NewCertPool(),
	}

	// Load or generate CA certificate
	if config.CACertPath != "" && config.CAKeyPath != "" {
		if err := m.LoadCA(config.CACertPath, config.CAKeyPath); err != nil {
			return nil, fmt.Errorf("failed to load CA: %w", err)
		}
	}

	// Load server certificate
	if config.ServerCertPath != "" && config.ServerKeyPath != "" {
		if err := m.LoadServerCert(config.ServerCertPath, config.ServerKeyPath); err != nil {
			return nil, fmt.Errorf("failed to load server cert: %w", err)
		}
	}

	// Load client certificate
	if config.ClientCertPath != "" && config.ClientKeyPath != "" {
		if err := m.LoadClientCert(config.ClientCertPath, config.ClientKeyPath); err != nil {
			return nil, fmt.Errorf("failed to load client cert: %w", err)
		}
	}

	return m, nil
}

// GenerateCA generates a new CA certificate
func (m *MTLSManager) GenerateCA(commonName string, validityDays int) (*Certificate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if validityDays == 0 {
		validityDays = m.config.CertValidityDays
	}

	// Generate private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create certificate template
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"Quantum HPC"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().AddDate(0, 0, validityDays),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}

	// Self-sign the certificate
	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate: %w", err)
	}

	// Encode to PEM
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})

	m.caCert = &Certificate{
		Type:        CertTypeCA,
		CommonName:  commonName,
		NotBefore:   template.NotBefore,
		NotAfter:    template.NotAfter,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Certificate: cert,
		PrivateKey:  privateKey,
	}

	m.certPool.AddCert(cert)
	return m.caCert, nil
}

// GenerateServerCert generates a server certificate signed by the CA
func (m *MTLSManager) GenerateServerCert(commonName string, dnsNames []string, ipAddresses []net.IP, validityDays int) (*Certificate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.caCert == nil {
		return nil, fmt.Errorf("CA certificate not loaded")
	}

	if validityDays == 0 {
		validityDays = m.config.CertValidityDays
	}

	// Generate private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create certificate template
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"Quantum HPC"},
		},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().AddDate(0, 0, validityDays),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:    dnsNames,
		IPAddresses: ipAddresses,
	}

	// Sign with CA
	certDER, err := x509.CreateCertificate(rand.Reader, template, m.caCert.Certificate, &privateKey.PublicKey, m.caCert.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate: %w", err)
	}

	// Encode to PEM
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})

	m.serverCert = &Certificate{
		Type:        CertTypeServer,
		CommonName:  commonName,
		DNSNames:    dnsNames,
		IPAddresses: ipAddresses,
		NotBefore:   template.NotBefore,
		NotAfter:    template.NotAfter,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Certificate: cert,
		PrivateKey:  privateKey,
	}

	return m.serverCert, nil
}

// GenerateClientCert generates a client certificate signed by the CA
func (m *MTLSManager) GenerateClientCert(commonName string, validityDays int) (*Certificate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.caCert == nil {
		return nil, fmt.Errorf("CA certificate not loaded")
	}

	if validityDays == 0 {
		validityDays = m.config.CertValidityDays
	}

	// Generate private key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("failed to generate private key: %w", err)
	}

	// Create certificate template
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   commonName,
			Organization: []string{"Quantum HPC"},
		},
		NotBefore:   time.Now(),
		NotAfter:    time.Now().AddDate(0, 0, validityDays),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	// Sign with CA
	certDER, err := x509.CreateCertificate(rand.Reader, template, m.caCert.Certificate, &privateKey.PublicKey, m.caCert.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("failed to parse certificate: %w", err)
	}

	// Encode to PEM
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})

	m.clientCert = &Certificate{
		Type:        CertTypeClient,
		CommonName:  commonName,
		NotBefore:   template.NotBefore,
		NotAfter:    template.NotAfter,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Certificate: cert,
		PrivateKey:  privateKey,
	}

	return m.clientCert, nil
}

// LoadCA loads a CA certificate from files
func (m *MTLSManager) LoadCA(certPath, keyPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("failed to read CA cert: %w", err)
	}

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return fmt.Errorf("failed to read CA key: %w", err)
	}

	// Parse certificate
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("failed to decode CA cert PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse CA cert: %w", err)
	}

	// Parse private key
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return fmt.Errorf("failed to decode CA key PEM")
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	if err != nil {
		// Try PKCS8
		key, err2 := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
		if err2 != nil {
			return fmt.Errorf("failed to parse CA key: %w", err)
		}
		var ok bool
		privateKey, ok = key.(*rsa.PrivateKey)
		if !ok {
			return fmt.Errorf("CA key is not RSA")
		}
	}

	m.caCert = &Certificate{
		Type:        CertTypeCA,
		CommonName:  cert.Subject.CommonName,
		NotBefore:   cert.NotBefore,
		NotAfter:    cert.NotAfter,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Certificate: cert,
		PrivateKey:  privateKey,
	}

	m.certPool.AddCert(cert)
	return nil
}

// LoadServerCert loads a server certificate from files
func (m *MTLSManager) LoadServerCert(certPath, keyPath string) error {
	cert, err := loadCertFromFiles(certPath, keyPath, CertTypeServer)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.serverCert = cert
	return nil
}

// LoadClientCert loads a client certificate from files
func (m *MTLSManager) LoadClientCert(certPath, keyPath string) error {
	cert, err := loadCertFromFiles(certPath, keyPath, CertTypeClient)
	if err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.clientCert = cert
	return nil
}

func loadCertFromFiles(certPath, keyPath string, certType CertificateType) (*Certificate, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read cert: %w", err)
	}

	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read key: %w", err)
	}

	// Parse certificate
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, fmt.Errorf("failed to decode cert PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("failed to parse cert: %w", err)
	}

	// Parse private key
	keyBlock, _ := pem.Decode(keyPEM)
	if keyBlock == nil {
		return nil, fmt.Errorf("failed to decode key PEM")
	}

	privateKey, err := x509.ParsePKCS1PrivateKey(keyBlock.Bytes)
	if err != nil {
		// Try PKCS8
		key, err2 := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
		if err2 != nil {
			return nil, fmt.Errorf("failed to parse key: %w", err)
		}
		var ok bool
		privateKey, ok = key.(*rsa.PrivateKey)
		if !ok {
			return nil, fmt.Errorf("key is not RSA")
		}
	}

	return &Certificate{
		Type:        certType,
		CommonName:  cert.Subject.CommonName,
		DNSNames:    cert.DNSNames,
		IPAddresses: cert.IPAddresses,
		NotBefore:   cert.NotBefore,
		NotAfter:    cert.NotAfter,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Certificate: cert,
		PrivateKey:  privateKey,
	}, nil
}

// SaveCertificate saves a certificate to files
func (m *MTLSManager) SaveCertificate(cert *Certificate, certPath, keyPath string) error {
	if err := os.WriteFile(certPath, cert.CertPEM, 0644); err != nil {
		return fmt.Errorf("failed to write cert: %w", err)
	}

	if cert.KeyPEM != nil {
		if err := os.WriteFile(keyPath, cert.KeyPEM, 0600); err != nil {
			return fmt.Errorf("failed to write key: %w", err)
		}
	}

	return nil
}

// ServerTLSConfig returns TLS config for servers
func (m *MTLSManager) ServerTLSConfig() (*tls.Config, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.serverCert == nil {
		return nil, fmt.Errorf("server certificate not loaded")
	}

	tlsCert, err := tls.X509KeyPair(m.serverCert.CertPEM, m.serverCert.KeyPEM)
	if err != nil {
		return nil, fmt.Errorf("failed to create TLS certificate: %w", err)
	}

	config := &tls.Config{
		Certificates: []tls.Certificate{tlsCert},
		MinVersion:   m.config.MinTLSVersion,
	}

	// Require client certificates if configured
	if m.config.RequireClientCert {
		config.ClientAuth = tls.RequireAndVerifyClientCert
		config.ClientCAs = m.certPool
	}

	// Set cipher suites if specified
	if len(m.config.CipherSuites) > 0 {
		config.CipherSuites = m.config.CipherSuites
	}

	return config, nil
}

// ClientTLSConfig returns TLS config for clients
func (m *MTLSManager) ClientTLSConfig() (*tls.Config, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	config := &tls.Config{
		RootCAs:            m.certPool,
		MinVersion:         m.config.MinTLSVersion,
		InsecureSkipVerify: m.config.InsecureSkipVerify,
	}

	// Add client certificate if available
	if m.clientCert != nil {
		tlsCert, err := tls.X509KeyPair(m.clientCert.CertPEM, m.clientCert.KeyPEM)
		if err != nil {
			return nil, fmt.Errorf("failed to create TLS certificate: %w", err)
		}
		config.Certificates = []tls.Certificate{tlsCert}
	}

	// Set cipher suites if specified
	if len(m.config.CipherSuites) > 0 {
		config.CipherSuites = m.config.CipherSuites
	}

	return config, nil
}

// HTTPClient returns an HTTP client configured with mTLS
func (m *MTLSManager) HTTPClient() (*http.Client, error) {
	tlsConfig, err := m.ClientTLSConfig()
	if err != nil {
		return nil, err
	}

	return &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
		Timeout: 30 * time.Second,
	}, nil
}

// GetCACert returns the CA certificate
func (m *MTLSManager) GetCACert() *Certificate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.caCert
}

// GetServerCert returns the server certificate
func (m *MTLSManager) GetServerCert() *Certificate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.serverCert
}

// GetClientCert returns the client certificate
func (m *MTLSManager) GetClientCert() *Certificate {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.clientCert
}

// ============================================================================
// CERTIFICATE VERIFICATION
// ============================================================================

// VerifyCertificate verifies a certificate against the CA
func (m *MTLSManager) VerifyCertificate(certPEM []byte) error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	block, _ := pem.Decode(certPEM)
	if block == nil {
		return fmt.Errorf("failed to decode certificate PEM")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("failed to parse certificate: %w", err)
	}

	opts := x509.VerifyOptions{
		Roots: m.certPool,
	}

	if _, err := cert.Verify(opts); err != nil {
		return fmt.Errorf("certificate verification failed: %w", err)
	}

	return nil
}

// ExtractClientIdentity extracts the client identity from a TLS connection
func ExtractClientIdentity(conn *tls.Conn) (string, error) {
	state := conn.ConnectionState()
	if len(state.PeerCertificates) == 0 {
		return "", fmt.Errorf("no client certificate provided")
	}

	return state.PeerCertificates[0].Subject.CommonName, nil
}

// ExtractClientIdentityFromRequest extracts the client identity from an HTTP request
func ExtractClientIdentityFromRequest(r *http.Request) (string, error) {
	if r.TLS == nil {
		return "", fmt.Errorf("not a TLS connection")
	}

	if len(r.TLS.PeerCertificates) == 0 {
		return "", fmt.Errorf("no client certificate provided")
	}

	return r.TLS.PeerCertificates[0].Subject.CommonName, nil
}

// ============================================================================
// CERTIFICATE ROTATION
// ============================================================================

// CertificateRotator handles automatic certificate rotation
type CertificateRotator struct {
	mu            sync.RWMutex
	manager       *MTLSManager
	rotationDays  int
	checkInterval time.Duration
	stopCh        chan struct{}
	onRotate      func(certType CertificateType, newCert *Certificate)
}

// NewCertificateRotator creates a new certificate rotator
func NewCertificateRotator(manager *MTLSManager, rotationDays int, checkInterval time.Duration) *CertificateRotator {
	return &CertificateRotator{
		manager:       manager,
		rotationDays:  rotationDays,
		checkInterval: checkInterval,
		stopCh:        make(chan struct{}),
	}
}

// SetRotationCallback sets a callback for when certificates are rotated
func (r *CertificateRotator) SetRotationCallback(callback func(certType CertificateType, newCert *Certificate)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onRotate = callback
}

// Start starts the rotation checker
func (r *CertificateRotator) Start(ctx context.Context) {
	ticker := time.NewTicker(r.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-r.stopCh:
			return
		case <-ticker.C:
			r.checkAndRotate()
		}
	}
}

// Stop stops the rotation checker
func (r *CertificateRotator) Stop() {
	close(r.stopCh)
}

func (r *CertificateRotator) checkAndRotate() {
	now := time.Now()
	rotationThreshold := now.AddDate(0, 0, r.rotationDays)

	// Check server certificate
	if serverCert := r.manager.GetServerCert(); serverCert != nil {
		if serverCert.NotAfter.Before(rotationThreshold) {
			// Rotate server certificate
			newCert, err := r.manager.GenerateServerCert(
				serverCert.CommonName,
				serverCert.DNSNames,
				serverCert.IPAddresses,
				r.manager.config.CertValidityDays,
			)
			if err == nil {
				r.notifyRotation(CertTypeServer, newCert)
			}
		}
	}

	// Check client certificate
	if clientCert := r.manager.GetClientCert(); clientCert != nil {
		if clientCert.NotAfter.Before(rotationThreshold) {
			// Rotate client certificate
			newCert, err := r.manager.GenerateClientCert(
				clientCert.CommonName,
				r.manager.config.CertValidityDays,
			)
			if err == nil {
				r.notifyRotation(CertTypeClient, newCert)
			}
		}
	}
}

func (r *CertificateRotator) notifyRotation(certType CertificateType, newCert *Certificate) {
	r.mu.RLock()
	callback := r.onRotate
	r.mu.RUnlock()

	if callback != nil {
		callback(certType, newCert)
	}
}

// ============================================================================
// GLOBAL MTLS MANAGER
// ============================================================================

var (
	globalMTLS   *MTLSManager
	globalMTLSMu sync.RWMutex
)

// SetGlobalMTLS sets the global mTLS manager
func SetGlobalMTLS(m *MTLSManager) {
	globalMTLSMu.Lock()
	defer globalMTLSMu.Unlock()
	globalMTLS = m
}

// GetGlobalMTLS returns the global mTLS manager
func GetGlobalMTLS() *MTLSManager {
	globalMTLSMu.RLock()
	defer globalMTLSMu.RUnlock()
	return globalMTLS
}
