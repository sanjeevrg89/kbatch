import { useQuery } from '@tanstack/react-query';
import api from '../api/client';

export function useDashboard() {
  return useQuery({
    queryKey: ['dashboard'],
    queryFn: () => api.getDashboardSummary(),
    refetchInterval: 5000,
  });
}

export function useClusters() {
  return useQuery({
    queryKey: ['clusters'],
    queryFn: () => api.getClusters(),
    refetchInterval: 30000, // Less frequent updates for clusters
  });
}

export function useCluster(name: string) {
  return useQuery({
    queryKey: ['cluster', name],
    queryFn: () => api.getCluster(name),
    refetchInterval: 10000,
    enabled: !!name,
  });
}

export function useQueues() {
  return useQuery({
    queryKey: ['queues'],
    queryFn: () => api.getQueues(),
    refetchInterval: 10000,
  });
}

export function useCost(period = '7d', groupBy = 'user') {
  return useQuery({
    queryKey: ['cost', period, groupBy],
    queryFn: () => api.getCostSummary(period, groupBy),
    refetchInterval: 60000, // Update cost every minute
  });
}

export function useHealth() {
  return useQuery({
    queryKey: ['health'],
    queryFn: () => api.getHealth(),
    refetchInterval: 30000,
  });
}
