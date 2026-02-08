package meta

import (
	"fmt"
	"strings"
)

// CRD definitions for the meta-scheduler

// CRD headers
const (
	crdHeader = `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: %s
  annotations:
    controller-gen.kubebuilder.io/version: v0.11.0
spec:
  group: quantumhpc.io
  names:
    kind: %s
    plural: %s
    shortNames:
    - %s
  scope: Namespaced
  versions:
  - name: v1
    served: true
    storage: true
    schema:
      openAPIV3Schema:`
)

// GetSchedulerConfigCRD returns the SchedulerConfig CRD YAML.
func GetSchedulerConfigCRD() string {
	return fmt.Sprintf("%s\n        type: object\n        properties:\n%s",
		getCRDHeader("SchedulerConfig", "schedulerconfigs", "sc"),
		getSchedulerConfigSpec())
}

// GetWorkloadCRD returns the Workload CRD YAML.
func GetWorkloadCRD() string {
	return fmt.Sprintf("%s\n        type: object\n        properties:\n%s",
		getCRDHeader("Workload", "workloads", "wl"),
		getWorkloadSpec())
}

// getCRDHeader generates the CRD header.
func getCRDHeader(kind, plural, shortName string) string {
	return fmt.Sprintf(crdHeader,
		plural+"."+getAPIGroup(),
		kind,
		plural,
		shortName)
}

// getAPIGroup returns the API group for QuantumHPC CRDs.
func getAPIGroup() string {
	return "quantumhpc.io"
}

// getSchedulerConfigSpec returns the SchedulerConfig spec schema.
func getSchedulerConfigSpec() string {
	return `          spec:
            type: object
            required:
            - schedulers
            properties:
              schedulers:
                type: array
                items:
                  type: object
                  required:
                  - name
                  properties:
                    name:
                      type: string
                      enum: [volcano, kueue, yunikorn, native]
                    enabled:
                      type: boolean
                    weight:
                      type: integer
                      minimum: 0
                      maximum: 100
                    minPriority:
                      type: integer
                      minimum: -100
                      maximum: 100
                    maxPriority:
                      type: integer
                      minimum: -100
                      maximum: 100
                    supportedWorkloadTypes:
                      type: array
                      items:
                        type: string
                        enum: [mpi, spark, tensorflow, pytorch, batch, service]
                    features:
                      type: object
                      additionalProperties:
                        type: boolean
              defaultScheduler:
                type: string
                enum: [volcano, kueue, yunikorn, native]
              failoverEnabled:
                type: boolean
              healthCheckInterval:
                type: string
                pattern: "^[0-9]+(s|m|h)$"
              selectionPolicy:
                type: object
                properties:
                  mode:
                    type: string
                    enum: [score, priority, round-robin, least-loaded]
                  weights:
                    type: object
                    properties:
                      workloadTypeMatch:
                        type: number
                        minimum: 0
                        maximum: 100
                      resourceAvailability:
                        type: number
                        minimum: 0
                        maximum: 100
                      schedulerHealth:
                        type: number
                        minimum: 0
                        maximum: 100
                      userPreference:
                        type: number
                        minimum: 0
                        maximum: 100
                  thresholds:
                    type: object
                    properties:
                      minHealthScore:
                        type: number
                        minimum: 0
                        maximum: 100
                      minResourceAvailability:
                        type: number
                        minimum: 0
                        maximum: 100
                      maxScoreDifference:
                        type: number
                        minimum: 0
                        maximum: 100
              metricsEnabled:
                type: boolean
        status:
          type: object
          properties:
            phase:
              type: string
              enum: [pending, active, failed]
            schedulers:
              type: object
              additionalProperties:
                type: object
                properties:
                  healthy:
                    type: boolean
                  workloadCount:
                    type: integer
                  lastHealthCheck:
                    type: string
                    format: date-time`
}

// getWorkloadSpec returns the Workload spec schema.
func getWorkloadSpec() string {
	return `          spec:
            type: object
            required:
            - type
            - tasks
            properties:
              type:
                type: string
                enum: [mpi, spark, tensorflow, pytorch, batch, service]
              tasks:
                type: array
                items:
                  type: object
                  required:
                  - name
                  - replicas
                  properties:
                    name:
                      type: string
                    replicas:
                      type: integer
                      minimum: 1
                    image:
                      type: string
                    command:
                      type: array
                      items:
                        type: string
                    args:
                      type: array
                      items:
                        type: string
                    cpu:
                      type: string
                      pattern: "^[0-9]+m?$"
                    memory:
                      type: string
                      pattern: "^[0-9]+(Ei|Pi|Ti|Gi|Mi|Ki|E|P|T|G|M|K)?$"
                    gpu:
                      type: integer
                      minimum: 0
                    gpuModel:
                      type: string
                    env:
                      type: object
                      additionalProperties:
                        type: string
                    workingDir:
                      type: string
              schedulingPolicy:
                type: object
                properties:
                  scheduler:
                    type: string
                    enum: [volcano, kueue, yunikorn, native, auto]
                  gangScheduling:
                    type: boolean
                  fairSharing:
                    type: boolean
                  preemptive:
                    type: boolean
                  queueName:
                    type: string
                  priorityClass:
                    type: string
                  minAvailable:
                    type: integer
                    minimum: 1
                  retryPolicy:
                    type: object
                    properties:
                      maxRetries:
                        type: integer
                        minimum: 0
                      retryDelay:
                        type: string
                        pattern: "^[0-9]+(s|m|h)$"
              constraints:
                type: array
                items:
                  type: object
                  required:
                  - type
                  - key
                  properties:
                    type:
                      type: string
                      enum: [node_label, pod_label, topology, resource, scheduler, workload_type]
                    key:
                      type: string
                    operator:
                      type: string
                      enum: [in, notin, exists, doesnotexist, gt, lt]
                    values:
                      type: array
                      items:
                        type: string
                    weight:
                      type: integer
                      minimum: 1
                      maximum: 100
              labels:
                type: object
                additionalProperties:
                  type: string
              annotations:
                type: object
                additionalProperties:
                  type: string
              priority:
                type: integer
                minimum: -100
                maximum: 100
              timeout:
                type: string
                pattern: "^[0-9]+(s|m|h)$"
        status:
          type: object
          properties:
            phase:
              type: string
              enum: [pending, scheduled, running, succeeded, failed, retrying, failing-over]
            scheduler:
              type: string
            startTime:
              type: string
              format: date-time
            completionTime:
              type: string
              format: date-time
            tasksStatus:
              type: array
              items:
                type: object
                properties:
                  name:
                    type: string
                  phase:
                    type: string
                  replicas:
                    type: integer
                  ready:
                    type: integer
                  available:
                    type: integer
                  failed:
                    type: integer
            conditions:
              type: array
              items:
                type: object
                required:
                - type
                - status
                properties:
                  type:
                    type: string
                    enum: [scheduled, gang-scheduled, resources-available, retry-exhausted, failover]
                  status:
                    type: string
                    enum: [True, False, Unknown]
                  reason:
                    type: string
                  message:
                    type: string
                  lastTransitionTime:
                    type: string
                    format: date-time
            retryCount:
              type: integer
            message:
              type: string`
}

// GenerateAllCRDs generates all CRD YAML files.
func GenerateAllCRDs() string {
	var crds []string

	crds = append(crds, GetSchedulerConfigCRD())
	crds = append(crds, "---\n")
	crds = append(crds, GetWorkloadCRD())

	return strings.Join(crds, "\n")
}

// ExampleSchedulerConfig returns an example SchedulerConfig resource.
func ExampleSchedulerConfig() string {
	return `apiVersion: quantumhpc.io/v1
kind: SchedulerConfig
metadata:
  name: meta-scheduler
  namespace: quantumhpc-system
spec:
  schedulers:
  - name: volcano
    enabled: true
    weight: 100
    minPriority: 0
    maxPriority: 100
    supportedWorkloadTypes: [mpi, tensorflow, pytorch]
    features:
      gang-scheduling: true
      fair-sharing: true
      task-scheduling: true
  - name: kueue
    enabled: true
    weight: 75
    minPriority: -50
    maxPriority: 50
    supportedWorkloadTypes: [batch, service]
    features:
      cluster-admission: true
      quota-management: true
  - name: yunikorn
    enabled: true
    weight: 75
    minPriority: 0
    maxPriority: 100
    supportedWorkloadTypes: [spark, bigdata]
    features:
      multi-tenant: true
      resource-fairness: true
  defaultScheduler: volcano
  failoverEnabled: true
  healthCheckInterval: 30s
  selectionPolicy:
    mode: score
    weights:
      workloadTypeMatch: 40
      resourceAvailability: 30
      schedulerHealth: 20
      userPreference: 10
    thresholds:
      minHealthScore: 50
      minResourceAvailability: 10
  metricsEnabled: true
status:
  phase: active
  schedulers:
    volcano:
      healthy: true
      workloadCount: 15
      lastHealthCheck: "2024-01-15T10:30:00Z"
    kueue:
      healthy: true
      workloadCount: 8
      lastHealthCheck: "2024-01-15T10:30:00Z"
    yunikorn:
      healthy: true
      workloadCount: 3
      lastHealthCheck: "2024-01-15T10:30:00Z"`
}

// ExampleWorkload returns an example Workload resource.
func ExampleWorkload() string {
	return `apiVersion: quantumhpc.io/v1
kind: Workload
metadata:
  name: mpi-training-job
  namespace: research
  labels:
    app: ml-training
    team: data-science
spec:
  type: mpi
  priority: 100
  tasks:
  - name: launcher
    replicas: 1
    image: nvidia/cuda:11.8.0-runtime-ubuntu22.04
    command: ["/usr/bin/mpirun"]
    args: ["-np", "4", "python", "train.py"]
    cpu: "4"
    memory: "8Gi"
    gpu: 1
    gpuModel: A100
    env:
      NCCL_DEBUG: INFO
      MASTER_ADDR: launcher
    workingDir: /workspace
  - name: worker
    replicas: 4
    image: nvidia/cuda:11.8.0-runtime-ubuntu22.04
    cpu: "8"
    memory: "32Gi"
    gpu: 4
    gpuModel: A100
    env:
      NCCL_DEBUG: INFO
    workingDir: /workspace
  schedulingPolicy:
    scheduler: volcano
    gangScheduling: true
    minAvailable: 5
    queueName: high-priority
    priorityClass: high-priority
    retryPolicy:
      maxRetries: 3
      retryDelay: 30s
  constraints:
  - type: node_label
    key: nvidia.com/gpu.product
    operator: in
    values: [NVIDIA-A100-80GB]
    weight: 100
  - type: topology
    key: topology.kubernetes.io/zone
    operator: in
    values: [us-east-1a, us-east-1b]
  timeout: 2h
status:
  phase: running
  scheduler: volcano
  startTime: "2024-01-15T10:00:00Z"
  tasksStatus:
  - name: launcher
    phase: running
    replicas: 1
    ready: 1
    available: 1
    failed: 0
  - name: worker
    phase: running
    replicas: 4
    ready: 4
    available: 4
    failed: 0
  conditions:
  - type: scheduled
    status: "True"
    reason: scheduled
    message: Successfully scheduled
  - type: gang-scheduled
    status: "True"
    reason: gang-scheduled
    message: All tasks scheduled together
  message: "Workload is running successfully"`
}
