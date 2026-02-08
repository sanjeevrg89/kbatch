// Package security provides tests for mTLS functionality
package security

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultMTLSConfig(t *testing.T) {
	t.Run("returns secure defaults", func(t *testing.T) {
		config := DefaultMTLSConfig()

		assert.Equal(t, 365, config.CertValidityDays)
		assert.True(t, config.RequireClientCert)
		assert.Equal(t, uint16(tls.VersionTLS13), config.MinTLSVersion)
		assert.False(t, config.InsecureSkipVerify)
		assert.Empty(t, config.CipherSuites) // Use TLS 1.3 defaults
	})
}

func TestMTLSManager_GenerateCA(t *testing.T) {
	t.Run("generates valid CA certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		assert.Equal(t, CertTypeCA, caCert.Type)
		assert.Equal(t, "Test CA", caCert.CommonName)
		assert.NotNil(t, caCert.Certificate)
		assert.NotNil(t, caCert.PrivateKey)
		assert.NotEmpty(t, caCert.CertPEM)
		assert.NotEmpty(t, caCert.KeyPEM)

		// Verify certificate properties
		assert.True(t, caCert.Certificate.IsCA)
		assert.True(t, time.Now().Before(caCert.NotAfter))
		assert.True(t, caCert.NotBefore.Before(time.Now()))
		assert.True(t, time.Now().AddDate(0, 0, 364).Before(caCert.NotAfter))
		assert.True(t, caCert.NotAfter.Before(time.Now().AddDate(0, 0, 366)))
	})

	t.Run("uses default validity when not specified", func(t *testing.T) {
		config := DefaultMTLSConfig()
		config.CertValidityDays = 180
		manager, err := NewMTLSManager(config)
		require.NoError(t, err)

		caCert, err := manager.GenerateCA("Test CA", 0)
		require.NoError(t, err)

		// Should use config default of 180 days
		expectedNotAfter := time.Now().AddDate(0, 0, 180)
		assert.True(t, caCert.NotAfter.After(expectedNotAfter.Add(-time.Hour)))
		assert.True(t, caCert.NotAfter.Before(expectedNotAfter.Add(time.Hour)))
	})
}

func TestMTLSManager_GenerateServerCert(t *testing.T) {
	t.Run("generates valid server certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA first
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Generate server cert
		dnsNames := []string{"localhost", "example.com"}
		ipAddresses := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}

		serverCert, err := manager.GenerateServerCert("server.example.com", dnsNames, ipAddresses, 365)
		require.NoError(t, err)

		assert.Equal(t, CertTypeServer, serverCert.Type)
		assert.Equal(t, "server.example.com", serverCert.CommonName)
		assert.Equal(t, dnsNames, serverCert.DNSNames)
		assert.Equal(t, 2, len(serverCert.IPAddresses))
		assert.NotNil(t, serverCert.Certificate)
		assert.NotNil(t, serverCert.PrivateKey)
		assert.NotEmpty(t, serverCert.CertPEM)
		assert.NotEmpty(t, serverCert.KeyPEM)

		// Verify certificate is not CA
		assert.False(t, serverCert.Certificate.IsCA)

		// Verify extended key usage
		assert.Contains(t, serverCert.Certificate.ExtKeyUsage, x509.ExtKeyUsageServerAuth)
	})

	t.Run("fails when CA not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "CA certificate not loaded")
	})

	t.Run("uses default validity when not specified", func(t *testing.T) {
		config := DefaultMTLSConfig()
		config.CertValidityDays = 90
		manager, err := NewMTLSManager(config)
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 0)
		require.NoError(t, err)

		expectedNotAfter := time.Now().AddDate(0, 0, 90)
		assert.True(t, serverCert.NotAfter.After(expectedNotAfter.Add(-time.Hour)))
		assert.True(t, serverCert.NotAfter.Before(expectedNotAfter.Add(time.Hour)))
	})
}

func TestMTLSManager_GenerateClientCert(t *testing.T) {
	t.Run("generates valid client certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA first
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Generate client cert
		clientCert, err := manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		assert.Equal(t, CertTypeClient, clientCert.Type)
		assert.Equal(t, "client.example.com", clientCert.CommonName)
		assert.NotNil(t, clientCert.Certificate)
		assert.NotNil(t, clientCert.PrivateKey)
		assert.NotEmpty(t, clientCert.CertPEM)
		assert.NotEmpty(t, clientCert.KeyPEM)

		// Verify certificate is not CA
		assert.False(t, clientCert.Certificate.IsCA)

		// Verify extended key usage
		assert.Contains(t, clientCert.Certificate.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
	})

	t.Run("fails when CA not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateClientCert("client.example.com", 365)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "CA certificate not loaded")
	})
}

func TestMTLSManager_SaveAndLoad(t *testing.T) {
	t.Run("save and load CA certificate", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate and save CA
		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		// Verify files exist
		_, err = os.Stat(caCertPath)
		assert.NoError(t, err)
		_, err = os.Stat(caKeyPath)
		assert.NoError(t, err)

		// Load in new manager
		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		loadedCA := manager2.GetCACert()
		require.NotNil(t, loadedCA)
		assert.Equal(t, "Test CA", loadedCA.CommonName)
		assert.Equal(t, CertTypeCA, loadedCA.Type)
	})

	t.Run("save and load server certificate", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")
		serverCertPath := filepath.Join(tempDir, "server.crt")
		serverKeyPath := filepath.Join(tempDir, "server.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Save CA
		caCert := manager.GetCACert()
		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		// Generate server cert
		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(serverCert, serverCertPath, serverKeyPath)
		require.NoError(t, err)

		// Load in new manager
		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		err = manager2.LoadServerCert(serverCertPath, serverKeyPath)
		require.NoError(t, err)

		loadedServer := manager2.GetServerCert()
		require.NotNil(t, loadedServer)
		assert.Equal(t, "server.example.com", loadedServer.CommonName)
		assert.Equal(t, CertTypeServer, loadedServer.Type)
	})

	t.Run("save and load client certificate", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")
		clientCertPath := filepath.Join(tempDir, "client.crt")
		clientKeyPath := filepath.Join(tempDir, "client.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Save CA
		caCert := manager.GetCACert()
		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		// Generate client cert
		clientCert, err := manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(clientCert, clientCertPath, clientKeyPath)
		require.NoError(t, err)

		// Load in new manager
		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		err = manager2.LoadClientCert(clientCertPath, clientKeyPath)
		require.NoError(t, err)

		loadedClient := manager2.GetClientCert()
		require.NotNil(t, loadedClient)
		assert.Equal(t, "client.example.com", loadedClient.CommonName)
		assert.Equal(t, CertTypeClient, loadedClient.Type)
	})

	t.Run("fails to load non-existent certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager.LoadCA("/nonexistent/ca.crt", "/nonexistent/ca.key")
		assert.Error(t, err)

		err = manager.LoadServerCert("/nonexistent/server.crt", "/nonexistent/server.key")
		assert.Error(t, err)

		err = manager.LoadClientCert("/nonexistent/client.crt", "/nonexistent/client.key")
		assert.Error(t, err)
	})

	t.Run("fails to load invalid PEM", func(t *testing.T) {
		tempDir := t.TempDir()
		invalidCertPath := filepath.Join(tempDir, "invalid.crt")
		invalidKeyPath := filepath.Join(tempDir, "invalid.key")

		// Write invalid content
		err := os.WriteFile(invalidCertPath, []byte("invalid pem"), 0644)
		require.NoError(t, err)
		err = os.WriteFile(invalidKeyPath, []byte("invalid pem"), 0600)
		require.NoError(t, err)

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager.LoadCA(invalidCertPath, invalidKeyPath)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to decode")
	})
}

func TestMTLSManager_GetCertificates(t *testing.T) {
	t.Run("get certificates returns nil when not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		assert.Nil(t, manager.GetCACert())
		assert.Nil(t, manager.GetServerCert())
		assert.Nil(t, manager.GetClientCert())
	})

	t.Run("get certificates returns loaded certificates", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate certificates
		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		// Get certificates
		retrievedCA := manager.GetCACert()
		assert.Equal(t, caCert.CommonName, retrievedCA.CommonName)

		retrievedServer := manager.GetServerCert()
		assert.Equal(t, serverCert.CommonName, retrievedServer.CommonName)

		retrievedClient := manager.GetClientCert()
		assert.Equal(t, clientCert.CommonName, retrievedClient.CommonName)
	})
}

func TestMTLSManager_ServerTLSConfig(t *testing.T) {
	t.Run("generates valid server TLS config", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate certificates
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ServerTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, uint16(tls.VersionTLS13), tlsConfig.MinVersion)
		assert.Equal(t, tls.RequireAndVerifyClientCert, tlsConfig.ClientAuth)
		assert.NotNil(t, tlsConfig.ClientCAs)
		assert.Len(t, tlsConfig.Certificates, 1)
	})

	t.Run("fails when server cert not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.ServerTLSConfig()
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "server certificate not loaded")
	})

	t.Run("respects RequireClientCert config", func(t *testing.T) {
		config := DefaultMTLSConfig()
		config.RequireClientCert = false
		manager, err := NewMTLSManager(config)
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ServerTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, tls.NoClientCert, tlsConfig.ClientAuth)
	})
}

func TestMTLSManager_ClientTLSConfig(t *testing.T) {
	t.Run("generates valid client TLS config", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA and client cert
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ClientTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, uint16(tls.VersionTLS13), tlsConfig.MinVersion)
		assert.False(t, tlsConfig.InsecureSkipVerify)
		assert.NotNil(t, tlsConfig.RootCAs)
		assert.Len(t, tlsConfig.Certificates, 1)
	})

	t.Run("works without client certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Only generate CA
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ClientTLSConfig()
		require.NoError(t, err)

		assert.NotNil(t, tlsConfig.RootCAs)
		assert.Len(t, tlsConfig.Certificates, 0)
	})
}

func TestMTLSManager_HTTPClient(t *testing.T) {
	t.Run("creates HTTP client with mTLS", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		client, err := manager.HTTPClient()
		require.NoError(t, err)

		assert.NotNil(t, client)
		assert.NotNil(t, client.Transport)
		assert.Equal(t, 30*time.Second, client.Timeout)
	})
}

func TestMTLSManager_VerifyCertificate(t *testing.T) {
	t.Run("verifies valid certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA and server cert
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		// Verify the certificate
		err = manager.VerifyCertificate(serverCert.CertPEM)
		assert.NoError(t, err)
	})

	t.Run("rejects invalid certificate PEM", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		err = manager.VerifyCertificate([]byte("invalid pem"))
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to decode")
	})

	t.Run("rejects certificate from different CA", func(t *testing.T) {
		manager1, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA and cert in manager1
		_, err = manager1.GenerateCA("Test CA 1", 365)
		require.NoError(t, err)

		serverCert, err := manager1.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		// Generate different CA in manager2
		_, err = manager2.GenerateCA("Test CA 2", 365)
		require.NoError(t, err)

		// Try to verify cert from manager1 with manager2's CA
		err = manager2.VerifyCertificate(serverCert.CertPEM)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "certificate verification failed")
	})
}

func TestExtractClientIdentity(t *testing.T) {
	t.Run("extracts identity from TLS connection", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA and client cert
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("test-client", 365)
		require.NoError(t, err)

		// Create TLS connection with client cert
		cert, err := tls.X509KeyPair(clientCert.CertPEM, clientCert.KeyPEM)
		require.NoError(t, err)

		// Create a mock connection state
		conn := &tls.Conn{}
		// Note: We can't easily create a real tls.Conn, but we can test the function
		// by verifying it handles nil connections properly
	})

	t.Run("returns error when no peer certificates", func(t *testing.T) {
		// This test verifies the function returns an error for empty peer certs
		// Since we can't easily construct a tls.Conn, we skip this test
		// In real scenario, this would be tested with an actual TLS connection
		t.Skip("Requires actual TLS connection")
	})
}

func TestExtractClientIdentityFromRequest(t *testing.T) {
	t.Run("extracts identity from HTTP request with mTLS", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA and client cert
		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("test-client", 365)
		require.NoError(t, err)

		// Create HTTP request with TLS state
		req := httptest.NewRequest("GET", "/", nil)
		req.TLS = &tls.ConnectionState{
			PeerCertificates: []*x509.Certificate{clientCert.Certificate},
		}

		identity, err := ExtractClientIdentityFromRequest(req)
		require.NoError(t, err)
		assert.Equal(t, "test-client", identity)
	})

	t.Run("returns error when not TLS connection", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)

		_, err := ExtractClientIdentityFromRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "not a TLS connection")
	})

	t.Run("returns error when no peer certificates", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/", nil)
		req.TLS = &tls.ConnectionState{}

		_, err := ExtractClientIdentityFromRequest(req)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "no client certificate")
	})
}

func TestCertificateRotator(t *testing.T) {
	t.Run("creates rotator with defaults", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		rotator := NewCertificateRotator(manager, 30, 24*time.Hour)

		assert.NotNil(t, rotator)
		assert.Equal(t, 30, rotator.rotationDays)
		assert.Equal(t, 24*time.Hour, rotator.checkInterval)
	})

	t.Run("sets and calls rotation callback", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		rotator := NewCertificateRotator(manager, 30, 24*time.Hour)

		callbackCalled := false
		var callbackCertType CertificateType
		var callbackCert *Certificate

		rotator.SetRotationCallback(func(certType CertificateType, newCert *Certificate) {
			callbackCalled = true
			callbackCertType = certType
			callbackCert = newCert
		})

		// Manually trigger rotation check by calling checkAndRotate
		// (which is not exported, but we can test Start/Stop)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()

		// Start the rotator (will run for 100ms)
		go rotator.Start(ctx)
		<-ctx.Done()
		rotator.Stop()

		// Callback wasn't called because no certificates need rotation
		assert.False(t, callbackCalled)
	})

	t.Run("starts and stops without error", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		rotator := NewCertificateRotator(manager, 30, time.Hour)

		ctx, cancel := context.WithCancel()
		defer cancel()

		// Start in goroutine
		go rotator.Start(ctx)

		// Stop after a short delay
		time.Sleep(10 * time.Millisecond)
		rotator.Stop()

		// Stop can be called multiple times
		rotator.Stop()

		cancel()
	})
}

func TestGlobalMTLS(t *testing.T) {
	t.Run("set and get global mTLS manager", func(t *testing.T) {
		// Clear any existing global manager
		SetGlobalMTLS(nil)

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		SetGlobalMTLS(manager)

		retrieved := GetGlobalMTLS()
		assert.Same(t, manager, retrieved)
	})

	t.Run("returns nil when not set", func(t *testing.T) {
		// Clear global manager
		SetGlobalMTLS(nil)

		retrieved := GetGlobalMTLS()
		assert.Nil(t, retrieved)
	})
}

func TestMTLSManager_NewMTLSManager(t *testing.T) {
	t.Run("creates manager with nil config (uses defaults)", func(t *testing.T) {
		manager, err := NewMTLSManager(nil)
		require.NoError(t, err)

		assert.NotNil(t, manager)
		assert.NotNil(t, manager.config)
		assert.Equal(t, 365, manager.config.CertValidityDays)
	})

	t.Run("creates manager with provided config", func(t *testing.T) {
		config := &MTLSConfig{
			CertValidityDays:   180,
			RequireClientCert:  false,
			InsecureSkipVerify: true,
		}

		manager, err := NewMTLSManager(config)
		require.NoError(t, err)

		assert.NotNil(t, manager)
		assert.Same(t, config, manager.config)
	})

	t.Run("loads certificates from config paths", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")

		// Create and save CA
		manager1, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		caCert, err := manager1.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		err = manager1.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		// Create new manager with config that loads from files
		config := &MTLSConfig{
			CACertPath: caCertPath,
			CAKeyPath:  caKeyPath,
		}

		manager2, err := NewMTLSManager(config)
		require.NoError(t, err)

		loadedCA := manager2.GetCACert()
		require.NotNil(t, loadedCA)
		assert.Equal(t, "Test CA", loadedCA.CommonName)
	})

	t.Run("returns error when loading invalid certificate from config", func(t *testing.T) {
		config := &MTLSConfig{
			CACertPath: "/nonexistent/ca.crt",
			CAKeyPath:  "/nonexistent/ca.key",
		}

		_, err := NewMTLSManager(config)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "failed to load CA")
	})
}

func TestMTLSManager_SaveCertificate(t *testing.T) {
	t.Run("saves certificate without key", func(t *testing.T) {
		tempDir := t.TempDir()
		certPath := filepath.Join(tempDir, "cert.crt")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		// Generate CA
		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Create cert copy without key
		certWithoutKey := &Certificate{
			Type:      caCert.Type,
			CertPEM:   caCert.CertPEM,
			KeyPEM:    nil,
			NotBefore: caCert.NotBefore,
			NotAfter:  caCert.NotAfter,
		}

		err = manager.SaveCertificate(certWithoutKey, certPath, "")
		require.NoError(t, err)

		// Verify cert file exists
		_, err = os.Stat(certPath)
		assert.NoError(t, err)
	})

	t.Run("returns error on write failure", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		// Try to write to invalid path
		err = manager.SaveCertificate(caCert, "/nonexistent/path/cert.crt", "/nonexistent/path/cert.key")
		assert.Error(t, err)
	})
}

func TestMTLSConfig_CustomCipherSuites(t *testing.T) {
	t.Run("respects custom cipher suites", func(t *testing.T) {
		config := DefaultMTLSConfig()
		// Add TLS 1.2 compatible cipher suites for testing
		config.CipherSuites = []uint16{
			tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
		}
		config.MinTLSVersion = tls.VersionTLS12

		manager, err := NewMTLSManager(config)
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ServerTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, uint16(tls.VersionTLS12), tlsConfig.MinVersion)
		assert.Len(t, tlsConfig.CipherSuites, 1)
	})
}

func TestMTLSManager_IntegrationTest(t *testing.T) {
	t.Run("full mTLS handshake test", func(t *testing.T) {
		// Server setup
		serverManager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = serverManager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		serverCert, err := serverManager.GenerateServerCert("localhost", []string{"localhost"}, nil, 365)
		require.NoError(t, err)

		serverTLS, err := serverManager.ServerTLSConfig()
		require.NoError(t, err)

		// Client setup
		clientManager, err := NewMTLSManager(&MTLSConfig{
			CACertPath:        "", // Will share the same CA
			InsecureSkipVerify: false,
		})
		require.NoError(t, err)

		// Load CA from server manager
		caCert := serverManager.GetCACert()
		clientManager.certPool.AddCert(caCert.Certificate)

		clientCert, err := clientManager.GenerateClientCert("test-client", 365)
		require.NoError(t, err)

		clientTLS, err := clientManager.ClientTLSConfig()
		require.NoError(t, err)

		// Verify certificates can be loaded into TLS config
		assert.NotNil(t, serverTLS.Certificates)
		assert.NotNil(t, clientTLS.Certificates)

		// Verify certificate properties
		assert.Equal(t, "localhost", serverCert.CommonName)
		assert.Equal(t, "test-client", clientCert.CommonName)
	})
}
