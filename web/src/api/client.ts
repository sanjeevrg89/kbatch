import axios, { AxiosInstance } from 'axios';
import {
  Job,
  InferenceService,
  Cluster,
  Queue,
  CostSummary,
  DashboardSummary,
  JobFilters,
  InferenceFilters,
  PaginatedResponse,
} from '../types';

const BASE_URL = '/api/v1';

class QuantumAPI {
  private client: AxiosInstance;

  constructor() {
    this.client = axios.create({
      baseURL: BASE_URL,
      headers: {
        'Content-Type': 'application/json',
      },
    });

    // Add auth interceptor
    this.client.interceptors.request.use((config) => {
      const token = localStorage.getItem('quantum_api_key');
      if (token) {
        config.headers.Authorization = `Bearer ${token}`;
      }
      return config;
    });

    // Add error interceptor
    this.client.interceptors.response.use(
      (response) => response,
      (error) => {
        if (error.response?.status === 401) {
          localStorage.removeItem('quantum_api_key');
          window.location.href = '/login';
        }
        return Promise.reject(error);
      }
    );
  }

  // Dashboard
  async getDashboardSummary(): Promise<DashboardSummary> {
    const { data } = await this.client.get('/dashboard');
    return data;
  }

  // Jobs
  async getJobs(
    filters?: JobFilters,
    limit = 50,
    offset = 0
  ): Promise<PaginatedResponse<Job>> {
    const params = { ...filters, limit, offset };
    const { data } = await this.client.get('/jobs', { params });
    return data;
  }

  async getJob(id: string): Promise<Job> {
    const { data } = await this.client.get(`/jobs/${id}`);
    return data;
  }

  async submitJob(script: string, options?: Record<string, unknown>): Promise<Job> {
    const { data } = await this.client.post('/jobs', { script, ...options });
    return data;
  }

  async cancelJob(id: string): Promise<void> {
    await this.client.delete(`/jobs/${id}`);
  }

  async getJobLogs(id: string, tail = 100): Promise<string> {
    const { data } = await this.client.get(`/jobs/${id}/logs`, {
      params: { tail },
    });
    return data;
  }

  // Inference
  async getInferenceServices(
    filters?: InferenceFilters,
    limit = 50,
    offset = 0
  ): Promise<PaginatedResponse<InferenceService>> {
    const params = { ...filters, limit, offset };
    const { data } = await this.client.get('/inference', { params });
    return data;
  }

  async getInferenceService(name: string): Promise<InferenceService> {
    const { data } = await this.client.get(`/inference/${name}`);
    return data;
  }

  async deployInference(config: Partial<InferenceService>): Promise<InferenceService> {
    const { data } = await this.client.post('/inference', config);
    return data;
  }

  async scaleInference(name: string, replicas: number): Promise<void> {
    await this.client.patch(`/inference/${name}`, { replicas });
  }

  async deleteInference(name: string): Promise<void> {
    await this.client.delete(`/inference/${name}`);
  }

  // Clusters
  async getClusters(): Promise<Cluster[]> {
    const { data } = await this.client.get('/clusters');
    return data.clusters;
  }

  async getCluster(name: string): Promise<Cluster> {
    const { data } = await this.client.get(`/clusters/${name}`);
    return data;
  }

  // Queues
  async getQueues(): Promise<Queue[]> {
    const { data } = await this.client.get('/queues');
    return data.queues;
  }

  // Cost
  async getCostSummary(
    period = '7d',
    groupBy = 'user'
  ): Promise<CostSummary> {
    const { data } = await this.client.get('/cost', {
      params: { period, group_by: groupBy },
    });
    return data;
  }

  // Health
  async getHealth(): Promise<{ status: string; version: string }> {
    const { data } = await this.client.get('/health');
    return data;
  }
}

export const api = new QuantumAPI();
export default api;
