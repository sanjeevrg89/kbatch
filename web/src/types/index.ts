// Job Types
export interface Job {
  id: string;
  name: string;
  status: JobStatus;
  framework: Framework;
  gpus: number;
  gpuType: string;
  cpus: number;
  memory: string;
  nodes: number;
  queue: string;
  cloud: CloudProvider;
  region: string;
  createdAt: string;
  startedAt?: string;
  completedAt?: string;
  runtime: string;
  cost: number;
  estimatedCost: number;
  progress: number;
  user: string;
  team: string;
}

export type JobStatus =
  | 'pending'
  | 'queued'
  | 'running'
  | 'completed'
  | 'failed'
  | 'cancelled';

export type Framework =
  | 'pytorch'
  | 'tensorflow'
  | 'jax'
  | 'mpi'
  | 'ray'
  | 'spark'
  | 'dask'
  | 'horovod'
  | 'deepspeed'
  | 'xgboost';

export type CloudProvider = 'aws' | 'gcp' | 'azure' | 'oracle' | 'coreweave';

// Inference Types
export interface InferenceService {
  name: string;
  model: string;
  framework: InferenceFramework;
  status: InferenceStatus;
  url: string;
  gpus: number;
  gpuType: string;
  replicas: {
    desired: number;
    ready: number;
  };
  autoscale: {
    enabled: boolean;
    minReplicas: number;
    maxReplicas: number;
    targetUtilization: number;
  };
  cloud: CloudProvider;
  region: string;
  createdAt: string;
  metrics: InferenceMetrics;
  cost: {
    hourly: number;
    monthlyProjected: number;
  };
}

export type InferenceFramework = 'vllm' | 'tgi' | 'triton' | 'kserve' | 'ray-serve';

export type InferenceStatus = 'deploying' | 'ready' | 'scaling' | 'degraded' | 'failed';

export interface InferenceMetrics {
  requestsPerSecond: number;
  tokensPerSecond: number;
  p50LatencyMs: number;
  p99LatencyMs: number;
  timeToFirstTokenMs: number;
  gpuUtilization: number;
  kvCacheUsage: number;
  activeRequests: number;
}

// Cluster Types
export interface Cluster {
  name: string;
  cloud: CloudProvider;
  region: string;
  status: ClusterStatus;
  resources: ClusterResources;
  kueueInstalled: boolean;
  operatorsInstalled: string[];
}

export type ClusterStatus = 'healthy' | 'degraded' | 'unreachable' | 'unknown';

export interface ClusterResources {
  totalGPUs: number;
  availableGPUs: number;
  totalCPUs: number;
  availableCPUs: number;
  totalMemoryGB: number;
  availableMemoryGB: number;
  gpuTypes: GPUInfo[];
}

export interface GPUInfo {
  type: string;
  count: number;
  available: number;
  memoryGB: number;
}

// Queue Types
export interface Queue {
  name: string;
  pendingWorkloads: number;
  admittedWorkloads: number;
  runningWorkloads: number;
  quota: {
    gpus: number;
    cpus: number;
    memory: string;
  };
  borrowingLimit?: {
    gpus: number;
    cpus: number;
    memory: string;
  };
}

// Cost Types
export interface CostSummary {
  period: string;
  totalCost: number;
  totalSavings: number;
  savingsPercentage: number;
  breakdown: CostBreakdown[];
}

export interface CostBreakdown {
  category: string;
  cost: number;
  savings: number;
  gpuHours: number;
  spotUsage: number;
}

// Dashboard Summary
export interface DashboardSummary {
  jobs: {
    running: number;
    pending: number;
    completed24h: number;
    failed24h: number;
  };
  inference: {
    active: number;
    scaling: number;
    requestsPerSecond: number;
  };
  resources: {
    totalGPUs: number;
    usedGPUs: number;
    utilization: number;
  };
  cost: {
    today: number;
    month: number;
    savingsToday: number;
    savingsMonth: number;
  };
}

// API Response Types
export interface ApiResponse<T> {
  data: T;
  error?: string;
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  limit: number;
  offset: number;
}

// Filter Types
export interface JobFilters {
  status?: JobStatus;
  framework?: Framework;
  cloud?: CloudProvider;
  user?: string;
  team?: string;
  queue?: string;
}

export interface InferenceFilters {
  status?: InferenceStatus;
  framework?: InferenceFramework;
  cloud?: CloudProvider;
}
