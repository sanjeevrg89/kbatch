import { useState } from 'react';
import { useCost } from '../hooks/useDashboard';
import {
  BarChart,
  Bar,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
  PieChart,
  Pie,
  Cell,
  Legend,
} from 'recharts';

const COLORS = ['#0ea5e9', '#f97316', '#22c55e', '#8b5cf6', '#ec4899', '#14b8a6'];

type Period = '24h' | '7d' | '30d' | '90d';
type GroupBy = 'user' | 'team' | 'queue' | 'cloud' | 'framework';

export default function Cost() {
  const [period, setPeriod] = useState<Period>('7d');
  const [groupBy, setGroupBy] = useState<GroupBy>('user');

  const { data, isLoading, error } = useCost(period, groupBy);

  if (error) {
    return (
      <div className="rounded-md bg-red-50 p-4">
        <p className="text-sm text-red-700">Error loading cost data: {(error as Error).message}</p>
      </div>
    );
  }

  const chartData = data?.breakdown.map((item) => ({
    name: item.category,
    cost: item.cost,
    savings: item.savings,
    gpuHours: item.gpuHours,
  })) ?? [];

  const pieData = data?.breakdown.map((item) => ({
    name: item.category,
    value: item.cost,
  })) ?? [];

  return (
    <div>
      <div className="sm:flex sm:items-center sm:justify-between">
        <h1 className="text-2xl font-semibold text-gray-900">Cost Analysis</h1>
        <div className="mt-4 flex gap-4 sm:mt-0">
          <select
            className="rounded-md border-gray-300 text-sm"
            value={period}
            onChange={(e) => setPeriod(e.target.value as Period)}
          >
            <option value="24h">Last 24 Hours</option>
            <option value="7d">Last 7 Days</option>
            <option value="30d">Last 30 Days</option>
            <option value="90d">Last 90 Days</option>
          </select>
          <select
            className="rounded-md border-gray-300 text-sm"
            value={groupBy}
            onChange={(e) => setGroupBy(e.target.value as GroupBy)}
          >
            <option value="user">By User</option>
            <option value="team">By Team</option>
            <option value="queue">By Queue</option>
            <option value="cloud">By Cloud</option>
            <option value="framework">By Framework</option>
          </select>
        </div>
      </div>

      {isLoading ? (
        <div className="flex items-center justify-center h-64">
          <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-quantum-600"></div>
        </div>
      ) : (
        <>
          {/* Summary Cards */}
          <div className="mt-6 grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-4">
            <div className="overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:p-6">
              <dt className="truncate text-sm font-medium text-gray-500">Total Cost</dt>
              <dd className="mt-1 text-3xl font-semibold tracking-tight text-gray-900">
                ${data?.totalCost.toLocaleString() ?? 0}
              </dd>
            </div>
            <div className="overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:p-6">
              <dt className="truncate text-sm font-medium text-gray-500">Total Savings</dt>
              <dd className="mt-1 text-3xl font-semibold tracking-tight text-green-600">
                ${data?.totalSavings.toLocaleString() ?? 0}
              </dd>
            </div>
            <div className="overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:p-6">
              <dt className="truncate text-sm font-medium text-gray-500">Savings Rate</dt>
              <dd className="mt-1 text-3xl font-semibold tracking-tight text-green-600">
                {data?.savingsPercentage.toFixed(1) ?? 0}%
              </dd>
            </div>
            <div className="overflow-hidden rounded-lg bg-white px-4 py-5 shadow sm:p-6">
              <dt className="truncate text-sm font-medium text-gray-500">
                Without Optimization
              </dt>
              <dd className="mt-1 text-3xl font-semibold tracking-tight text-gray-400">
                ${((data?.totalCost ?? 0) + (data?.totalSavings ?? 0)).toLocaleString()}
              </dd>
            </div>
          </div>

          {/* Charts */}
          <div className="mt-8 grid grid-cols-1 gap-6 lg:grid-cols-2">
            {/* Bar Chart */}
            <div className="overflow-hidden rounded-lg bg-white p-6 shadow">
              <h3 className="text-lg font-medium text-gray-900">Cost & Savings by {groupBy}</h3>
              <div className="mt-4 h-80">
                <ResponsiveContainer width="100%" height="100%">
                  <BarChart data={chartData}>
                    <CartesianGrid strokeDasharray="3 3" />
                    <XAxis dataKey="name" />
                    <YAxis />
                    <Tooltip
                      formatter={(value: number) => `$${value.toLocaleString()}`}
                    />
                    <Legend />
                    <Bar dataKey="cost" fill="#0ea5e9" name="Cost" />
                    <Bar dataKey="savings" fill="#22c55e" name="Savings" />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            </div>

            {/* Pie Chart */}
            <div className="overflow-hidden rounded-lg bg-white p-6 shadow">
              <h3 className="text-lg font-medium text-gray-900">Cost Distribution</h3>
              <div className="mt-4 h-80">
                <ResponsiveContainer width="100%" height="100%">
                  <PieChart>
                    <Pie
                      data={pieData}
                      cx="50%"
                      cy="50%"
                      labelLine={false}
                      label={({ name, percent }) =>
                        `${name}: ${(percent * 100).toFixed(0)}%`
                      }
                      outerRadius={100}
                      fill="#8884d8"
                      dataKey="value"
                    >
                      {pieData.map((_, index) => (
                        <Cell
                          key={`cell-${index}`}
                          fill={COLORS[index % COLORS.length]}
                        />
                      ))}
                    </Pie>
                    <Tooltip
                      formatter={(value: number) => `$${value.toLocaleString()}`}
                    />
                    <Legend />
                  </PieChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>

          {/* Detailed Table */}
          <div className="mt-8 overflow-hidden rounded-lg bg-white shadow">
            <div className="px-4 py-5 sm:px-6">
              <h3 className="text-lg font-medium leading-6 text-gray-900">
                Detailed Breakdown
              </h3>
            </div>
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-gray-200">
                <thead className="bg-gray-50">
                  <tr>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      {groupBy.charAt(0).toUpperCase() + groupBy.slice(1)}
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      Cost
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      Savings
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      GPU Hours
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      Spot Usage
                    </th>
                    <th className="px-6 py-3 text-left text-xs font-medium uppercase tracking-wider text-gray-500">
                      $/GPU-hr
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-200 bg-white">
                  {data?.breakdown.map((item) => (
                    <tr key={item.category}>
                      <td className="whitespace-nowrap px-6 py-4 text-sm font-medium text-gray-900">
                        {item.category}
                      </td>
                      <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                        ${item.cost.toLocaleString()}
                      </td>
                      <td className="whitespace-nowrap px-6 py-4 text-sm text-green-600">
                        ${item.savings.toLocaleString()}
                      </td>
                      <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                        {item.gpuHours.toLocaleString()}
                      </td>
                      <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                        {Math.round(item.spotUsage * 100)}%
                      </td>
                      <td className="whitespace-nowrap px-6 py-4 text-sm text-gray-500">
                        ${(item.cost / Math.max(item.gpuHours, 1)).toFixed(2)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}
    </div>
  );
}
