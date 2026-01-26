import { useState } from 'react';
import {
  useInferenceServices,
  useScaleInference,
  useDeleteInference,
} from '../hooks/useInference';
import { InferenceStatus, InferenceFramework, InferenceFilters } from '../types';
import clsx from 'clsx';

const statusColors: Record<InferenceStatus, string> = {
  deploying: 'bg-yellow-100 text-yellow-800',
  ready: 'bg-green-100 text-green-800',
  scaling: 'bg-blue-100 text-blue-800',
  degraded: 'bg-orange-100 text-orange-800',
  failed: 'bg-red-100 text-red-800',
};

const frameworkColors: Record<InferenceFramework, string> = {
  vllm: 'bg-purple-100 text-purple-800',
  tgi: 'bg-blue-100 text-blue-800',
  triton: 'bg-green-100 text-green-800',
  kserve: 'bg-orange-100 text-orange-800',
  'ray-serve': 'bg-cyan-100 text-cyan-800',
};

export default function Inference() {
  const [filters, setFilters] = useState<InferenceFilters>({});
  const { data, isLoading, error } = useInferenceServices(filters);
  const scaleInference = useScaleInference();
  const deleteInference = useDeleteInference();

  const handleScale = async (name: string, currentReplicas: number) => {
    const newReplicas = prompt('Enter new replica count:', String(currentReplicas));
    if (newReplicas && !isNaN(parseInt(newReplicas))) {
      await scaleInference.mutateAsync({ name, replicas: parseInt(newReplicas) });
    }
  };

  const handleDelete = async (name: string) => {
    if (confirm(`Are you sure you want to delete "${name}"?`)) {
      await deleteInference.mutateAsync(name);
    }
  };

  if (error) {
    return (
      <div className="rounded-md bg-red-50 p-4">
        <p className="text-sm text-red-700">
          Error loading inference services: {(error as Error).message}
        </p>
      </div>
    );
  }

  return (
    <div>
      <div className="sm:flex sm:items-center sm:justify-between">
        <h1 className="text-2xl font-semibold text-gray-900">Inference Services</h1>
        <div className="mt-4 sm:ml-16 sm:mt-0 sm:flex-none">
          <button
            type="button"
            className="block rounded-md bg-quantum-600 px-3 py-2 text-center text-sm font-semibold text-white shadow-sm hover:bg-quantum-500"
          >
            Deploy Model
          </button>
        </div>
      </div>

      {/* Filters */}
      <div className="mt-4 flex flex-wrap gap-4">
        <select
          className="rounded-md border-gray-300 text-sm"
          value={filters.status ?? ''}
          onChange={(e) =>
            setFilters({ ...filters, status: e.target.value as InferenceStatus || undefined })
          }
        >
          <option value="">All Statuses</option>
          <option value="deploying">Deploying</option>
          <option value="ready">Ready</option>
          <option value="scaling">Scaling</option>
          <option value="degraded">Degraded</option>
          <option value="failed">Failed</option>
        </select>

        <select
          className="rounded-md border-gray-300 text-sm"
          value={filters.framework ?? ''}
          onChange={(e) =>
            setFilters({
              ...filters,
              framework: e.target.value as InferenceFramework || undefined,
            })
          }
        >
          <option value="">All Frameworks</option>
          <option value="vllm">vLLM</option>
          <option value="tgi">TGI</option>
          <option value="triton">Triton</option>
          <option value="kserve">KServe</option>
          <option value="ray-serve">Ray Serve</option>
        </select>
      </div>

      {/* Inference Cards */}
      <div className="mt-8">
        {isLoading ? (
          <div className="flex items-center justify-center h-64">
            <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-quantum-600"></div>
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-2">
            {data?.items.map((service) => (
              <div
                key={service.name}
                className="overflow-hidden rounded-lg bg-white shadow hover:shadow-lg transition-shadow"
              >
                <div className="px-4 py-5 sm:px-6">
                  <div className="flex items-center justify-between">
                    <div>
                      <h3 className="text-lg font-medium leading-6 text-gray-900">
                        {service.name}
                      </h3>
                      <p className="mt-1 max-w-2xl text-sm text-gray-500">{service.model}</p>
                    </div>
                    <div className="flex items-center gap-2">
                      <span
                        className={clsx(
                          'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                          frameworkColors[service.framework]
                        )}
                      >
                        {service.framework}
                      </span>
                      <span
                        className={clsx(
                          'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                          statusColors[service.status]
                        )}
                      >
                        {service.status}
                      </span>
                    </div>
                  </div>
                </div>

                <div className="border-t border-gray-200 px-4 py-5 sm:px-6">
                  <dl className="grid grid-cols-2 gap-4">
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Replicas</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {service.replicas.ready}/{service.replicas.desired}
                        {service.autoscale.enabled && (
                          <span className="ml-2 text-xs text-gray-500">
                            (auto: {service.autoscale.minReplicas}-{service.autoscale.maxReplicas})
                          </span>
                        )}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Resources</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {service.gpus} × {service.gpuType}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Requests/s</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {service.metrics.requestsPerSecond.toFixed(1)}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Tokens/s</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {service.metrics.tokensPerSecond.toFixed(0)}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Latency (P50/P99)</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {service.metrics.p50LatencyMs}ms / {service.metrics.p99LatencyMs}ms
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">GPU Utilization</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        {Math.round(service.metrics.gpuUtilization * 100)}%
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">KV Cache</dt>
                      <dd className="mt-1">
                        <div className="w-full bg-gray-200 rounded-full h-2">
                          <div
                            className="bg-quantum-600 h-2 rounded-full"
                            style={{ width: `${service.metrics.kvCacheUsage * 100}%` }}
                          ></div>
                        </div>
                        <span className="text-xs text-gray-500">
                          {Math.round(service.metrics.kvCacheUsage * 100)}%
                        </span>
                      </dd>
                    </div>
                    <div>
                      <dt className="text-sm font-medium text-gray-500">Cost</dt>
                      <dd className="mt-1 text-sm text-gray-900">
                        ${service.cost.hourly.toFixed(2)}/hr
                        <span className="ml-2 text-xs text-gray-500">
                          (${service.cost.monthlyProjected.toLocaleString()}/mo)
                        </span>
                      </dd>
                    </div>
                  </dl>

                  <div className="mt-4 flex items-center justify-between">
                    <a
                      href={service.url}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="text-sm text-quantum-600 hover:text-quantum-500"
                    >
                      {service.url}
                    </a>
                    <div className="flex gap-2">
                      <button
                        onClick={() => handleScale(service.name, service.replicas.desired)}
                        className="rounded-md bg-white px-2.5 py-1.5 text-sm font-semibold text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 hover:bg-gray-50"
                      >
                        Scale
                      </button>
                      <button
                        onClick={() => handleDelete(service.name)}
                        className="rounded-md bg-red-50 px-2.5 py-1.5 text-sm font-semibold text-red-700 shadow-sm ring-1 ring-inset ring-red-200 hover:bg-red-100"
                      >
                        Delete
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            ))}
            {data?.items.length === 0 && (
              <div className="col-span-2 py-12 text-center">
                <p className="text-sm text-gray-500">No inference services deployed</p>
                <button
                  type="button"
                  className="mt-4 rounded-md bg-quantum-600 px-3 py-2 text-sm font-semibold text-white shadow-sm hover:bg-quantum-500"
                >
                  Deploy your first model
                </button>
              </div>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
