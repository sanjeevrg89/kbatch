import { useDashboard, useClusters, useQueues } from '../hooks/useDashboard';
import { useJobs } from '../hooks/useJobs';
import {
  CpuChipIcon,
  ServerStackIcon,
  CurrencyDollarIcon,
  ClockIcon,
  CheckCircleIcon,
  XCircleIcon,
  ArrowTrendingUpIcon,
} from '@heroicons/react/24/outline';
import clsx from 'clsx';

export default function Dashboard() {
  const { data: summary, isLoading: summaryLoading } = useDashboard();
  const { data: clusters } = useClusters();
  const { data: queues } = useQueues();
  const { data: recentJobs } = useJobs({ status: 'running' }, 5);

  if (summaryLoading) {
    return (
      <div className="flex items-center justify-center h-64">
        <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-quantum-600"></div>
      </div>
    );
  }

  const stats = [
    {
      name: 'Running Jobs',
      value: summary?.jobs.running ?? 0,
      icon: CpuChipIcon,
      color: 'bg-blue-500',
    },
    {
      name: 'Pending Jobs',
      value: summary?.jobs.pending ?? 0,
      icon: ClockIcon,
      color: 'bg-yellow-500',
    },
    {
      name: 'Completed (24h)',
      value: summary?.jobs.completed24h ?? 0,
      icon: CheckCircleIcon,
      color: 'bg-green-500',
    },
    {
      name: 'Failed (24h)',
      value: summary?.jobs.failed24h ?? 0,
      icon: XCircleIcon,
      color: 'bg-red-500',
    },
  ];

  const resourceStats = [
    {
      name: 'Active Inference',
      value: summary?.inference.active ?? 0,
      subtext: `${summary?.inference.requestsPerSecond ?? 0} req/s`,
      icon: ServerStackIcon,
    },
    {
      name: 'GPU Utilization',
      value: `${Math.round((summary?.resources.utilization ?? 0) * 100)}%`,
      subtext: `${summary?.resources.usedGPUs ?? 0}/${summary?.resources.totalGPUs ?? 0} GPUs`,
      icon: CpuChipIcon,
    },
    {
      name: 'Cost Today',
      value: `$${(summary?.cost.today ?? 0).toLocaleString()}`,
      subtext: `Saved $${(summary?.cost.savingsToday ?? 0).toLocaleString()}`,
      icon: CurrencyDollarIcon,
    },
    {
      name: 'Cost MTD',
      value: `$${(summary?.cost.month ?? 0).toLocaleString()}`,
      subtext: `Saved $${(summary?.cost.savingsMonth ?? 0).toLocaleString()}`,
      icon: ArrowTrendingUpIcon,
    },
  ];

  return (
    <div>
      <h1 className="text-2xl font-semibold text-gray-900">Dashboard</h1>

      {/* Job Stats */}
      <dl className="mt-5 grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
        {stats.map((stat) => (
          <div
            key={stat.name}
            className="relative overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:px-6 sm:py-6"
          >
            <dt>
              <div className={clsx(stat.color, 'absolute rounded-md p-3')}>
                <stat.icon className="h-6 w-6 text-white" aria-hidden="true" />
              </div>
              <p className="ml-16 truncate text-sm font-medium text-gray-500">{stat.name}</p>
            </dt>
            <dd className="ml-16 flex items-baseline">
              <p className="text-2xl font-semibold text-gray-900">{stat.value}</p>
            </dd>
          </div>
        ))}
      </dl>

      {/* Resource & Cost Stats */}
      <dl className="mt-5 grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
        {resourceStats.map((stat) => (
          <div
            key={stat.name}
            className="overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:px-6 sm:py-6"
          >
            <dt className="flex items-center gap-2">
              <stat.icon className="h-5 w-5 text-gray-400" aria-hidden="true" />
              <span className="truncate text-sm font-medium text-gray-500">{stat.name}</span>
            </dt>
            <dd className="mt-1">
              <p className="text-2xl font-semibold text-gray-900">{stat.value}</p>
              <p className="text-sm text-gray-500">{stat.subtext}</p>
            </dd>
          </div>
        ))}
      </dl>

      <div className="mt-8 grid grid-cols-1 gap-6 lg:grid-cols-2">
        {/* Running Jobs */}
        <div className="overflow-hidden rounded-lg bg-white shadow">
          <div className="px-4 py-5 sm:px-6">
            <h3 className="text-lg font-medium leading-6 text-gray-900">Running Jobs</h3>
          </div>
          <div className="border-t border-gray-200">
            <ul role="list" className="divide-y divide-gray-200">
              {recentJobs?.items.slice(0, 5).map((job) => (
                <li key={job.id} className="px-4 py-4 sm:px-6">
                  <div className="flex items-center justify-between">
                    <div className="truncate">
                      <p className="truncate text-sm font-medium text-quantum-600">{job.name}</p>
                      <p className="text-sm text-gray-500">
                        {job.framework} • {job.gpus} GPUs • {job.runtime}
                      </p>
                    </div>
                    <div className="ml-2 flex shrink-0">
                      <span
                        className={clsx(
                          'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                          job.status === 'running'
                            ? 'bg-green-100 text-green-800'
                            : 'bg-yellow-100 text-yellow-800'
                        )}
                      >
                        {job.status}
                      </span>
                    </div>
                  </div>
                </li>
              )) ?? (
                <li className="px-4 py-4 text-sm text-gray-500 sm:px-6">No running jobs</li>
              )}
            </ul>
          </div>
        </div>

        {/* Clusters Status */}
        <div className="overflow-hidden rounded-lg bg-white shadow">
          <div className="px-4 py-5 sm:px-6">
            <h3 className="text-lg font-medium leading-6 text-gray-900">Clusters</h3>
          </div>
          <div className="border-t border-gray-200">
            <ul role="list" className="divide-y divide-gray-200">
              {clusters?.map((cluster) => (
                <li key={cluster.name} className="px-4 py-4 sm:px-6">
                  <div className="flex items-center justify-between">
                    <div className="truncate">
                      <p className="truncate text-sm font-medium text-gray-900">{cluster.name}</p>
                      <p className="text-sm text-gray-500">
                        {cluster.cloud.toUpperCase()} • {cluster.region}
                      </p>
                    </div>
                    <div className="flex items-center gap-4">
                      <span className="text-sm text-gray-500">
                        {cluster.resources.availableGPUs}/{cluster.resources.totalGPUs} GPUs
                      </span>
                      <span
                        className={clsx(
                          'inline-flex rounded-full px-2 text-xs font-semibold leading-5',
                          cluster.status === 'healthy'
                            ? 'bg-green-100 text-green-800'
                            : cluster.status === 'degraded'
                            ? 'bg-yellow-100 text-yellow-800'
                            : 'bg-red-100 text-red-800'
                        )}
                      >
                        {cluster.status}
                      </span>
                    </div>
                  </div>
                </li>
              )) ?? (
                <li className="px-4 py-4 text-sm text-gray-500 sm:px-6">No clusters configured</li>
              )}
            </ul>
          </div>
        </div>

        {/* Queues */}
        <div className="overflow-hidden rounded-lg bg-white shadow lg:col-span-2">
          <div className="px-4 py-5 sm:px-6">
            <h3 className="text-lg font-medium leading-6 text-gray-900">Queues</h3>
          </div>
          <div className="border-t border-gray-200 overflow-x-auto">
            <table className="min-w-full divide-y divide-gray-200">
              <thead className="bg-gray-50">
                <tr>
                  <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                    Queue
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                    Pending
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                    Running
                  </th>
                  <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                    Quota
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-gray-200 bg-white">
                {queues?.map((queue) => (
                  <tr key={queue.name}>
                    <td className="whitespace-nowrap px-6 py-4 text-sm font-medium text-gray-900">
                      {queue.name}
                    </td>
                    <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                      {queue.pendingWorkloads}
                    </td>
                    <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                      {queue.runningWorkloads}
                    </td>
                    <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                      {queue.quota.gpus} GPUs
                    </td>
                  </tr>
                )) ?? (
                  <tr>
                    <td colSpan={4} className="px-6 py-4 text-sm text-gray-500">
                      No queues configured
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </div>
  );
}
