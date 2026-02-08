// Copyright 2025 QuantumHPC
// Licensed under the Apache License, Version 2.0

// Package validation provides end-to-end validation tests for QuantumHPC.
//
// # Overview
//
// These tests verify production-grade behavior across multiple scenarios:
//   - Cluster scale (1000+ nodes, 1000+ concurrent jobs)
//   - Multi-scheduler routing (Volcano, Kueue, QuantumSlurm, Kubernetes Native)
//   - Topology-aware scheduling (NVLink, NVSwitch, NUMA)
//   - Multi-cloud failover (AWS, Azure, GCP, CoreWeave, Crusoe)
//   - SLA compliance (latency, availability, throughput)
//
// # Testing Philosophy
//
// These tests use real implementations only - no mocks or stubs. This ensures
// that what we test is what runs in production.
//
// # Running Tests
//
// Local (short mode):
//   go test ./test/e2e/validation/... -short
//
// Full scale:
//   go test ./test/e2e/validation/... -v -timeout 30m
//
// Real cluster:
//   export USE_EXISTING_CLUSTER=true
//   go test ./test/e2e/validation/... -v
package validation
