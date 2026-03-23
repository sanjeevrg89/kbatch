//go:build ignore

// QuantumHPC - Webhook Server Entry Point
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	kueuev1beta1 "sigs.k8s.io/kueue/apis/kueue/v1beta1"

	"github.com/lifeiscrazy/quantumhpc/pkg/cloud"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/aws"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/azure"
	"github.com/lifeiscrazy/quantumhpc/pkg/cloud/gcp"
	"github.com/lifeiscrazy/quantumhpc/pkg/controllers"
	"github.com/lifeiscrazy/quantumhpc/pkg/storage"
	"github.com/lifeiscrazy/quantumhpc/pkg/webhook"
)

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(kueuev1beta1.AddToScheme(scheme))
}

func main() {
	var (
		certFile string
		keyFile  string
		port     int
	)

	flag.StringVar(&certFile, "tls-cert-file", "/etc/webhook/certs/tls.crt", "TLS certificate file")
	flag.StringVar(&keyFile, "tls-key-file", "/etc/webhook/certs/tls.key", "TLS key file")
	flag.IntVar(&port, "port", 8443, "Webhook server port")
	flag.Parse()

	// Setup logger
	ctrl.SetLogger(zap.New(zap.UseDevMode(true)))

	setupLog.Info("Starting QuantumHPC Admission Webhook",
		"port", port,
		"certFile", certFile,
		"keyFile", keyFile)

	// Create Kubernetes client
	config := ctrl.GetConfigOrDie()
	k8sClient, err := client.New(config, client.Options{Scheme: scheme})
	if err != nil {
		setupLog.Error(err, "Failed to create Kubernetes client")
		os.Exit(1)
	}

	// Initialize cloud providers (read from environment or use defaults)
	setupLog.Info("Initializing cloud providers")

	awsRegion := getEnv("AWS_REGION", "us-east-1")
	awsProvider, err := aws.NewAWSProvider(awsRegion)
	if err != nil {
		setupLog.Error(err, "Failed to initialize AWS provider", "region", awsRegion)
		os.Exit(1)
	}

	gcpProject := getEnv("GCP_PROJECT", "")
	gcpRegion := getEnv("GCP_REGION", "us-central1")
	gcpZone := getEnv("GCP_ZONE", "us-central1-a")
	gcpProvider, err := gcp.NewGCPProvider(gcpProject, gcpRegion, gcpZone)
	if err != nil {
		setupLog.Error(err, "Failed to initialize GCP provider", "project", gcpProject)
		os.Exit(1)
	}

	azureSubscription := getEnv("AZURE_SUBSCRIPTION_ID", "")
	azureLocation := getEnv("AZURE_LOCATION", "eastus")
	azureProvider, err := azure.NewAzureProvider(azureSubscription, azureLocation)
	if err != nil {
		setupLog.Error(err, "Failed to initialize Azure provider", "subscription", azureSubscription)
		os.Exit(1)
	}

	// Build cloud providers map
	cloudProviders := map[cloud.CloudProvider]cloud.ClusterProvider{
		cloud.ProviderAWS:   awsProvider,
		cloud.ProviderGCP:   gcpProvider,
		cloud.ProviderAzure: azureProvider,
	}
	_ = cloudProviders // Use in controllers that need it

	// Initialize storage gateway
	setupLog.Info("Initializing storage gateway")
	storageGateway, err := storage.NewStorageGateway(context.Background())
	if err != nil {
		setupLog.Error(err, "Failed to initialize storage gateway")
		os.Exit(1)
	}

	// Initialize controllers
	setupLog.Info("Initializing controllers")

	routerController := &controllers.MultiKueueRouterController{
		Client: k8sClient,
		Scheme: scheme,
	}

	storageController := &controllers.StorageProvisionerController{
		Client:         k8sClient,
		Scheme:         scheme,
		StorageGateway: storageGateway,
	}

	acceleratorController := &controllers.AcceleratorMatcherController{
		Client: k8sClient,
		Scheme: scheme,
	}

	// Create webhook
	setupLog.Info("Creating admission webhook")
	admissionWebhook := webhook.NewAdmissionWebhook(k8sClient)
	admissionWebhook.Router = routerController
	admissionWebhook.StorageProvisioner = storageController
	admissionWebhook.AcceleratorMatcher = acceleratorController

	// Setup HTTP server
	mux := http.NewServeMux()
	mux.Handle("/mutate", admissionWebhook)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	// Load TLS certificates
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		setupLog.Error(err, "Failed to load TLS certificates")
		os.Exit(1)
	}

	server := &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      mux,
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{cert},
			MinVersion:   tls.VersionTLS12,
		},
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	setupLog.Info("Starting webhook server", "address", server.Addr)

	if err := server.ListenAndServeTLS("", ""); err != nil {
		setupLog.Error(err, "Failed to start webhook server")
		os.Exit(1)
	}
}

// getEnv returns environment variable value or default
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
