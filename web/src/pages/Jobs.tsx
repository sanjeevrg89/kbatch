import { useState } from 'react';
import { useJobs, useCancelJob } from '../hooks/useJobs';
import { JobStatus, Framework, CloudProvider, JobFilters } from '../types';
import clsx from 'clsx';
import { formatDistanceToNow } from 'date-fns';

const statusColors: Record<JobStatus, string> = {
  pending: 'bg-yellow-100 text-yellow-800',
  queued: 'bg-blue-100 text-blue-800',
  running: 'bg-green-100 text-green-800',
  completed: 'bg-gray-100 text-gray-800',
  failed: 'bg-red-100 text-red-800',
  cancelled: 'bg-gray-100 text-gray-500',
};

const frameworkColors: Record<Framework, string> = {
  pytorch: 'bg-orange-100 text-orange-800',
  tensorflow: 'bg-yellow-100 text-yellow-800',
  jax: 'bg-purple-100 text-purple-800',
  mpi: 'bg-blue-100 text-blue-800',
  ray: 'bg-green-100 text-green-800',
  spark: 'bg-red-100 text-red-800',
  dask: 'bg-cyan-100 text-cyan-800',
  horovod: 'bg-indigo-100 text-indigo-800',
  deepspeed: 'bg-pink-100 text-pink-800',
  xgboost: 'bg-teal-100 text-teal-800',
};

export default function Jobs() {
  const [filters, setFilters] = useState<JobFilters>({});
  const [page, setPage] = useState(0);
  const limit = 20;

  const { data, isLoading, error } = useJobs(filters, limit, page * limit);
  const cancelJob = useCancelJob();

  const handleCancel = async (jobId: string) => {
    if (confirm('Are you sure you want to cancel this job?')) {
      await cancelJob.mutateAsync(jobId);
    }
  };

  if (error) {
    return (
      <div className="rounded-md bg-red-50 p-4">
        <p className="text-sm text-red-700">Error loading jobs: {(error as Error).message}</p>
      </div>
    );
  }

  return (
    <div>
      <div className="sm:flex sm:items-center sm:justify-between">
        <h1 className="text-2xl font-semibold text-gray-900">Jobs</h1>
        <div className="mt-4 sm:ml-16 sm:mt-0 sm:flex-none">
          <button
            type="button"
            className="block rounded-md bg-quantum-600 px-3 py-2 text-center text-sm font-semibold text-white shadow-sm hover:bg-quantum-500"
          >
            Submit Job
          </button>
        </div>
      </div>

      {/* Filters */}
      <div className="mt-4 flex flex-wrap gap-4">
        <select
          className="rounded-md border-gray-300 text-sm"
          value={filters.status ?? ''}
          onChange={(e) =>
            setFilters({ ...filters, status: e.target.value as JobStatus || undefined })
          }
        >
          <option value="">All Statuses</option>
          <option value="pending">Pending</option>
          <option value="queued">Queued</option>
          <option value="running">Running</option>
          <option value="completed">Completed</option>
          <option value="failed">Failed</option>
          <option value="cancelled">Cancelled</option>
        </select>

        <select
          className="rounded-md border-gray-300 text-sm"
          value={filters.framework ?? ''}
          onChange={(e) =>
            setFilters({ ...filters, framework: e.target.value as Framework || undefined })
          }
        >
          <option value="">All Frameworks</option>
          <option value="pytorch">PyTorch</option>
          <option value="tensorflow">TensorFlow</option>
          <option value="jax">JAX</option>
          <option value="ray">Ray</option>
          <option value="mpi">MPI</option>
          <option value="spark">Spark</option>
          <option value="dask">Dask</option>
          <option value="horovod">Horovod</option>
          <option value="deepspeed">DeepSpeed</option>
        </select>

        <select
          className="rounded-md border-gray-300 text-sm"
          value={filters.cloud ?? ''}
          onChange={(e) =>
            setFilters({ ...filters, cloud: e.target.value as CloudProvider || undefined })
          }
        >
          <option value="">All Clouds</option>
          <option value="aws">AWS</option>
          <option value="gcp">GCP</option>
          <option value="azure">Azure</option>
          <option value="coreweave">CoreWeave</option>
        </select>
      </div>

      {/* Jobs Table */}
      <div className="mt-8 flow-root">
        <div className="-mx-4 -my-2 overflow-x-auto sm:-mx-6 lg:-mx-8">
          <div className="inline-block min-w-full py-2 align-middle sm:px-6 lg:px-8">
            <div className="overflow-hidden shadow ring-1 ring-black ring-opacity-5 sm:rounded-lg">
              {isLoading ? (
                <div className="flex items-center justify-center h-64 bg-white">
                  <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-quantum-600"></div>
                </div>
              ) : (
                <table className="min-w-full divide-y divide-gray-300">
                  <thead className="bg-gray-50">
                    <tr>
                      <th className="py-3.5 pl-4 pr-3 text-left text-sm font-semibold text-gray-900 sm:pl-6">
                        Job
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Status
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Framework
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Resources
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Cloud
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Runtime
                      </th>
                      <th className="px-3 py-3.5 text-left text-sm font-semibold text-gray-900">
                        Cost
                      </th>
                      <th className="relative py-3.5 pl-3 pr-4 sm:pr-6">
                        <span className="sr-only">Actions</span>
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-200 bg-white">
                    {data?.items.map((job) => (
                      <tr key={job.id} className="hover:bg-gray-50">
                        <td className="whitespace-nowrap py-4 pl-4 pr-3 sm:pl-6">
                          <div className="flex flex-col">
                            <span className="font-medium text-gray-900">{job.name}</span>
                            <span className="text-xs text-gray-500">{job.id}</span>
                          </div>
                        </td>
                        <td className="whitespace-nowrap px-3 py-4">
                          <span
                            className={clsx(
                              'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                              statusColors[job.status]
                            )}
                          >
                            {job.status}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-3 py-4">
                          <span
                            className={clsx(
                              'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                              frameworkColors[job.framework]
                            )}
                          >
                            {job.framework}
                          </span>
                        </td>
                        <td className="whitespace-nowrap px-3 py-4 text-sm text-gray-500">
                          <div className="flex flex-col">
                            <span>{job.gpus} × {job.gpuType}</span>
                            <span className="text-xs">{job.nodes} node(s)</span>
                          </div>
                        </td>
                        <td className="whitespace-nowrap px-3 py-4 text-sm text-gray-500">
                          <div className="flex flex-col">
                            <span className="uppercase">{job.cloud}</span>
                            <span className="text-xs">{job.region}</span>
                          </div>
                        </td>
                        <td className="whitespace-nowrap px-3 py-4 text-sm text-gray-500">
                          {job.runtime}
                        </td>
                        <td className="whitespace-nowrap px-3 py-4 text-sm text-gray-500">
                          ${job.cost.toFixed(2)}
                        </td>
                        <td className="relative whitespace-nowrap py-4 pl-3 pr-4 text-right text-sm font-medium sm:pr-6">
                          {(job.status === 'running' || job.status === 'pending') && (
                            <button
                              onClick={() => handleCancel(job.id)}
                              className="text-red-600 hover:text-red-900"
                            >
                              Cancel
                            </button>
                          )}
                          <a
                            href={`/jobs/${job.id}`}
                            className="ml-4 text-quantum-600 hover:text-quantum-900"
                          >
                            View
                          </a>
                        </td>
                      </tr>
                    ))}
                    {data?.items.length === 0 && (
                      <tr>
                        <td colSpan={8} className="py-8 text-center text-sm text-gray-500">
                          No jobs found
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </div>
      </div>

      {/* Pagination */}
      {data && data.total > limit && (
        <div className="mt-4 flex items-center justify-between">
          <p className="text-sm text-gray-700">
            Showing <span className="font-medium">{page * limit + 1}</span> to{' '}
            <span className="font-medium">{Math.min((page + 1) * limit, data.total)}</span> of{' '}
            <span className="font-medium">{data.total}</span> results
          </p>
          <div className="flex gap-2">
            <button
              onClick={() => setPage((p) => Math.max(0, p - 1))}
              disabled={page === 0}
              className="rounded-md bg-white px-3 py-2 text-sm font-semibold text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 hover:bg-gray-50 disabled:opacity-50"
            >
              Previous
            </button>
            <button
              onClick={() => setPage((p) => p + 1)}
              disabled={(page + 1) * limit >= data.total}
              className="rounded-md bg-white px-3 py-2 text-sm font-semibold text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 hover:bg-gray-50 disabled:opacity-50"
            >
              Next
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
