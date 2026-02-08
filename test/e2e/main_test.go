// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

package e2e_test

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/lifeiscrazy/quantumhpc/test/e2e"
	"github.com/lifeiscrazy/quantumhpc/test/e2e/cluster"
)

var (
	// Test configuration flags
	clusterType      = flag.String("cluster-type", "kind", "Type of cluster to use (kind, eks, aks, gke, local)")
	kubeconfig       = flag.String("kubeconfig", "", "Path to kubeconfig file")
	artifactDir      = flag.String("artifact-dir", "", "Directory to store test artifacts")
	skipCleanup      = flag.Bool("skip-cleanup", false, "Skip cleanup after tests")
	retainNamespace  = flag.Bool("retain-namespace", false, "Retain test namespace after tests")
	parallel         = flag.Bool("parallel", false, "Run tests in parallel")
	testTimeout      = flag.Duration("test-timeout", 30*time.Minute, "Default test timeout")
	clusterName      = flag.String("cluster-name", "", "Name of the cluster (for real clusters)")
	kindImage        = flag.String("kind-image", "kindest/node:v1.29.0", "kind node image")
	kindNodes        = flag.Int("kind-nodes", 3, "Number of kind nodes")

	// Test suite flags
	runJobTests         = flag.Bool("run-job-tests", true, "Run job submission tests")
	runSchedulerTests   = flag.Bool("run-scheduler-tests", true, "Run multi-scheduler tests")
	runParserTests      = flag.Bool("run-parser-tests", true, "Run parser tests")
	runTranslatorTests  = flag.Bool("run-translator-tests", true, "Run translator tests")
	runScalingTests     = flag.Bool("run-scaling-tests", true, "Run scaling tests")
	runFailoverTests    = flag.Bool("run-failover-tests", false, "Run failover tests")
	runPerformanceTests = flag.Bool("run-performance-tests", false, "Run performance tests")
)

// TestFramework is the global test framework instance
var framework *e2e.TestFramework

// TestMain is the main entry point for E2E tests
func TestMain(m *testing.M) {
	flag.Parse()

	rand.Seed(time.Now().UnixNano())

	fmt.Println("=================================================")
	fmt.Println("       QuantumHPC E2E Test Suite")
	fmt.Println("=================================================")
	fmt.Printf("Cluster Type: %s\n", *clusterType)
	fmt.Printf("Test Timeout: %s\n", *testTimeout)
	fmt.Printf("Parallel: %v\n", *parallel)
	fmt.Printf("Skip Cleanup: %v\n", *skipCleanup)
	fmt.Println("=================================================")

	// Setup test environment
	if err := setupTestEnvironment(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to setup test environment: %v\n", err)
		os.Exit(1)
	}

	// Run tests
	code := m.Run()

	// Cleanup
	if !*skipCleanup {
		if err := cleanupTestEnvironment(); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to cleanup test environment: %v\n", err)
		}
	}

	os.Exit(code)
}

func setupTestEnvironment() error {
	ctx := context.Background()

	// Create artifact directory
	if *artifactDir == "" {
		*artifactDir = fmt.Sprintf("/tmp/quantumhpc-e2e-%d", time.Now().Unix())
	}
	if err := os.MkdirAll(*artifactDir, 0755); err != nil {
		return fmt.Errorf("failed to create artifact directory: %w", err)
	}

	fmt.Printf("Artifact directory: %s\n", *artifactDir)

	// Setup cluster based on type
	switch *clusterType {
	case "kind":
		if err := setupKindCluster(ctx); err != nil {
			return fmt.Errorf("failed to setup kind cluster: %w", err)
		}
	case "local", "eks", "aks", "gke":
		// Use existing cluster
		if *kubeconfig == "" {
			*kubeconfig = os.Getenv("KUBECONFIG")
			if *kubeconfig == "" {
				*kubeconfig = os.Getenv("HOME") + "/.kube/config"
			}
		}
		fmt.Printf("Using existing cluster with kubeconfig: %s\n", *kubeconfig)
	default:
		return fmt.Errorf("unsupported cluster type: %s", *clusterType)
	}

	// Create test framework
	cfg := e2e.Config{
		ClusterName:     *clusterName,
		KubeconfigPath:  *kubeconfig,
		ArtifactDir:     *artifactDir,
		BaseNamespace:   "quantumhpc-e2e",
		Parallel:        *parallel,
		SkipCleanup:     *skipCleanup,
		RetainNamespace: *retainNamespace,
	}

	framework = e2e.NewFramework(&testing.T{}, cfg)
	framework.Setup()

	return nil
}

func setupKindCluster(ctx context.Context) error {
	fmt.Println("Setting up kind cluster...")

	kindConfig := cluster.KindConfig{
		Name:       fmt.Sprintf("quantumhpc-e2e-%d", time.Now().Unix()),
		Kubeconfig: fmt.Sprintf("/tmp/kubeconfig-e2e-%d", time.Now().Unix()),
		Image:      *kindImage,
		Nodes:      *kindNodes,
	}

	kindCluster := cluster.NewKindCluster(&testing.T{}, kindConfig)

	if err := kindCluster.Create(ctx); err != nil {
		return err
	}

	if err := kindCluster.WaitForReady(ctx, 10*time.Minute); err != nil {
		return err
	}

	*kubeconfig = kindCluster.KubeconfigPath()
	*clusterName = kindCluster.Name()

	fmt.Printf("Kind cluster '%s' is ready\n", *clusterName)
	return nil
}

func cleanupTestEnvironment() error {
	fmt.Println("Cleaning up test environment...")

	if framework != nil {
		framework.Teardown()
	}

	if *clusterType == "kind" && *kubeconfig != "" {
		// Delete kind cluster
		kindConfig := cluster.KindConfig{
			Name:       *clusterName,
			Kubeconfig: *kubeconfig,
		}

		kindCluster := cluster.NewKindCluster(&testing.T{}, kindConfig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()

		if err := kindCluster.Destroy(ctx); err != nil {
			fmt.Printf("Warning: Failed to delete kind cluster: %v\n", err)
		}
	}

	return nil
}

// TestE2ESanity is a simple sanity test
func TestE2ESanity(t *testing.T) {
	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Log("Running E2E sanity test")

	// Test basic connectivity
	nodes, err := framework.GetNodeInfo()
	if err != nil {
		t.Fatalf("Failed to get node info: %v", err)
	}

	t.Logf("Cluster has %d nodes", len(nodes))
	assert(len(nodes) > 0, "Cluster should have at least one node")
}

// TestJobSubmissionSuite runs job submission tests
// Disabled - run tests in tests subdirectory directly
/*
func TestJobSubmissionSuite(t *testing.T) {
func TestJobSubmissionSuite(t *testing.T) {
	if !*runJobTests {
		t.Skip("Job submission tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("SimpleJobSubmission", func(t *testing.T) {
		suite := tests.NewJobSubmissionTestSuite(framework)
		suite.TestSimpleJobSubmission(t)
	})

	t.Run("JobWithResources", func(t *testing.T) {
		suite := tests.NewJobSubmissionTestSuite(framework)
		suite.TestJobWithResources(t)
	})

	t.Run("JobCancellation", func(t *testing.T) {
		suite := tests.NewJobSubmissionTestSuite(framework)
		suite.TestJobCancellation(t)
	})

	t.Run("ParallelJobs", func(t *testing.T) {
		suite := tests.NewJobSubmissionTestSuite(framework)
		suite.TestParallelJobs(t)
	})
}

// TestMultiSchedulerSuite runs multi-scheduler tests
func TestMultiSchedulerSuite(t *testing.T) {
	if !*runSchedulerTests {
		t.Skip("Multi-scheduler tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("KubernetesNativeScheduler", func(t *testing.T) {
		suite := tests.NewMultiSchedulerTestSuite(framework)
		suite.TestKubernetesNativeScheduler(t)
	})

	t.Run("SchedulerRouting", func(t *testing.T) {
		suite := tests.NewMultiSchedulerTestSuite(framework)
		suite.TestSchedulerRouting(t)
	})
}

// TestParsersSuite runs parser tests
func TestParsersSuite(t *testing.T) {
	if !*runParserTests {
		t.Skip("Parser tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("SlurmParser", func(t *testing.T) {
		suite := tests.NewParsersTestSuite(framework, *artifactDir+"/fixtures")
		suite.TestSlurmParser(t)
	})

	t.Run("LSFParser", func(t *testing.T) {
		suite := tests.NewParsersTestSuite(framework, *artifactDir+"/fixtures")
		suite.TestLSFParser(t)
	})

	t.Run("PBSParser", func(t *testing.T) {
		suite := tests.NewParsersTestSuite(framework, *artifactDir+"/fixtures")
		suite.TestPBSParser(t)
	})

	t.Run("GridEngineParser", func(t *testing.T) {
		suite := tests.NewParsersTestSuite(framework, *artifactDir+"/fixtures")
		suite.TestGridEngineParser(t)
	})
}

// TestTranslatorsSuite runs translator tests
func TestTranslatorsSuite(t *testing.T) {
	if !*runTranslatorTests {
		t.Skip("Translator tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("PyTorchTranslator", func(t *testing.T) {
		suite := tests.NewTranslatorsTestSuite(framework)
		suite.TestPyTorchTranslator(t)
	})

	t.Run("TensorFlowTranslator", func(t *testing.T) {
		suite := tests.NewTranslatorsTestSuite(framework)
		suite.TestTensorFlowTranslator(t)
	})

	t.Run("RayTranslator", func(t *testing.T) {
		suite := tests.NewTranslatorsTestSuite(framework)
		suite.TestRayTranslator(t)
	})
}

// TestScalingSuite runs scaling tests
func TestScalingSuite(t *testing.T) {
	if !*runScalingTests {
		t.Skip("Scaling tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("HorizontalPodAutoscaler", func(t *testing.T) {
		suite := tests.NewScalingTestSuite(framework)
		suite.TestHorizontalPodAutoscaler(t)
	})

	t.Run("ElasticScaling", func(t *testing.T) {
		suite := tests.NewScalingTestSuite(framework)
		suite.TestElasticScaling(t)
	})
}

// TestFailoverSuite runs failover tests
func TestFailoverSuite(t *testing.T) {
	if !*runFailoverTests {
		t.Skip("Failover tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("PodFailure", func(t *testing.T) {
		suite := tests.NewFailoverTestSuite(framework)
		suite.TestPodFailureTests(t)
	})

	t.Run("ResourceExhaustion", func(t *testing.T) {
		suite := tests.NewFailoverTestSuite(framework)
		suite.TestResourceExhaustionTests(t)
	})
}

// TestPerformanceSuite runs performance tests
func TestPerformanceSuite(t *testing.T) {
	if !*runPerformanceTests {
		t.Skip("Performance tests disabled")
	}

	if framework == nil {
		t.Fatal("Framework not initialized")
	}

	t.Run("JobSubmissionLatency", func(t *testing.T) {
		if testing.Short() {
			t.Skip("Skipping performance test in short mode")
		}
		suite := tests.NewPerformanceTestSuite(framework)
		suite.TestJobSubmissionLatency(t)
	})

	t.Run("Throughput", func(t *testing.T) {
		if testing.Short() {
			t.Skip("Skipping performance test in short mode")
		}
		suite := tests.NewPerformanceTestSuite(framework)
		suite.TestThroughput(t)
	})
}
*/ // End of disabled test suite functions

// Helper functions

func assert(condition bool, msg string) {
	if !condition {
		panic(msg)
	}
}
