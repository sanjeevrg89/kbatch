// Package security provides tests for mTLS functionality
package security

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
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
		assert.Empty(t, config.CipherSuites)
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

		assert.True(t, caCert.Certificate.IsCA)
		assert.True(t, time.Now().Before(caCert.NotAfter))
		assert.True(t, caCert.NotBefore.Before(time.Now()))
	})
}

func TestMTLSManager_GenerateServerCert(t *testing.T) {
	t.Run("generates valid server certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		dnsNames := []string{"localhost", "example.com"}
		ipAddresses := []net.IP{net.ParseIP("127.0.0.1")}

		serverCert, err := manager.GenerateServerCert("server.example.com", dnsNames, ipAddresses, 365)
		require.NoError(t, err)

		assert.Equal(t, CertTypeServer, serverCert.Type)
		assert.Equal(t, "server.example.com", serverCert.CommonName)
		assert.False(t, serverCert.Certificate.IsCA)
	})

	t.Run("fails when CA not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "CA certificate not loaded")
	})
}

func TestMTLSManager_GenerateClientCert(t *testing.T) {
	t.Run("generates valid client certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		assert.Equal(t, CertTypeClient, clientCert.Type)
		assert.Equal(t, "client.example.com", clientCert.CommonName)
		assert.False(t, clientCert.Certificate.IsCA)
	})
}

func TestMTLSManager_SaveAndLoad(t *testing.T) {
	t.Run("save and load CA certificate", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		caCert, err := manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		_, err = os.Stat(caCertPath)
		assert.NoError(t, err)

		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		loadedCA := manager2.GetCACert()
		require.NotNil(t, loadedCA)
		assert.Equal(t, "Test CA", loadedCA.CommonName)
	})

	t.Run("fails to load non-existent certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager.LoadCA("/nonexistent/ca.crt", "/nonexistent/ca.key")
		assert.Error(t, err)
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
}

func TestMTLSManager_ServerTLSConfig(t *testing.T) {
	t.Run("generates valid server TLS config", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ServerTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, uint16(tls.VersionTLS13), tlsConfig.MinVersion)
		assert.Equal(t, tls.RequireAndVerifyClientCert, tlsConfig.ClientAuth)
	})

	t.Run("fails when server cert not loaded", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.ServerTLSConfig()
		assert.Error(t, err)
	})
}

func TestMTLSManager_ClientTLSConfig(t *testing.T) {
	t.Run("generates valid client TLS config", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		_, err = manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		tlsConfig, err := manager.ClientTLSConfig()
		require.NoError(t, err)

		assert.Equal(t, uint16(tls.VersionTLS13), tlsConfig.MinVersion)
		assert.False(t, tlsConfig.InsecureSkipVerify)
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
		assert.Equal(t, 30*time.Second, client.Timeout)
	})
}

func TestMTLSManager_VerifyCertificate(t *testing.T) {
	t.Run("verifies valid certificate", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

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
	})
}

func TestExtractClientIdentityFromRequest(t *testing.T) {
	t.Run("extracts identity from HTTP request with mTLS", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("test-client", 365)
		require.NoError(t, err)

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
}

func TestCertificateRotator(t *testing.T) {
	t.Run("creates rotator with defaults", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		rotator := NewCertificateRotator(manager, 30, 24*time.Hour)

		assert.NotNil(t, rotator)
		assert.Equal(t, 30, rotator.rotationDays)
	})

	t.Run("starts and stops without error", func(t *testing.T) {
		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		rotator := NewCertificateRotator(manager, 30, time.Hour)

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
		defer cancel()

		go rotator.Start(ctx)
		<-ctx.Done()
		time.Sleep(10 * time.Millisecond)

		rotator.Stop()
	})
}

func TestGlobalMTLS(t *testing.T) {
	t.Run("set and get global mTLS manager", func(t *testing.T) {
		SetGlobalMTLS(nil)

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		SetGlobalMTLS(manager)

		retrieved := GetGlobalMTLS()
		assert.Same(t, manager, retrieved)
	})
}

func TestMTLSManager_NewMTLSManager(t *testing.T) {
	t.Run("creates manager with nil config", func(t *testing.T) {
		manager, err := NewMTLSManager(nil)
		require.NoError(t, err)

		assert.NotNil(t, manager)
		assert.NotNil(t, manager.config)
	})
}

func TestMTLSManager_LoadServerCert(t *testing.T) {
	t.Run("loads server certificate from files", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")
		serverCertPath := filepath.Join(tempDir, "server.crt")
		serverKeyPath := filepath.Join(tempDir, "server.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		caCert := manager.GetCACert()
		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		serverCert, err := manager.GenerateServerCert("server.example.com", nil, nil, 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(serverCert, serverCertPath, serverKeyPath)
		require.NoError(t, err)

		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		err = manager2.LoadServerCert(serverCertPath, serverKeyPath)
		require.NoError(t, err)

		loadedServer := manager2.GetServerCert()
		require.NotNil(t, loadedServer)
		assert.Equal(t, "server.example.com", loadedServer.CommonName)
	})
}

func TestMTLSManager_LoadClientCert(t *testing.T) {
	t.Run("loads client certificate from files", func(t *testing.T) {
		tempDir := t.TempDir()
		caCertPath := filepath.Join(tempDir, "ca.crt")
		caKeyPath := filepath.Join(tempDir, "ca.key")
		clientCertPath := filepath.Join(tempDir, "client.crt")
		clientKeyPath := filepath.Join(tempDir, "client.key")

		manager, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		_, err = manager.GenerateCA("Test CA", 365)
		require.NoError(t, err)

		caCert := manager.GetCACert()
		err = manager.SaveCertificate(caCert, caCertPath, caKeyPath)
		require.NoError(t, err)

		clientCert, err := manager.GenerateClientCert("client.example.com", 365)
		require.NoError(t, err)

		err = manager.SaveCertificate(clientCert, clientCertPath, clientKeyPath)
		require.NoError(t, err)

		manager2, err := NewMTLSManager(DefaultMTLSConfig())
		require.NoError(t, err)

		err = manager2.LoadCA(caCertPath, caKeyPath)
		require.NoError(t, err)

		err = manager2.LoadClientCert(clientCertPath, clientKeyPath)
		require.NoError(t, err)

		loadedClient := manager2.GetClientCert()
		require.NotNil(t, loadedClient)
		assert.Equal(t, "client.example.com", loadedClient.CommonName)
	})
}
