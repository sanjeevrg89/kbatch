import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import api from '../api/client';
import { JobFilters } from '../types';

export function useJobs(filters?: JobFilters, limit = 50, offset = 0) {
  return useQuery({
    queryKey: ['jobs', filters, limit, offset],
    queryFn: () => api.getJobs(filters, limit, offset),
    refetchInterval: 5000, // Refresh every 5 seconds
  });
}

export function useJob(id: string) {
  return useQuery({
    queryKey: ['job', id],
    queryFn: () => api.getJob(id),
    refetchInterval: 3000,
    enabled: !!id,
  });
}

export function useJobLogs(id: string, tail = 100) {
  return useQuery({
    queryKey: ['job-logs', id, tail],
    queryFn: () => api.getJobLogs(id, tail),
    refetchInterval: 2000,
    enabled: !!id,
  });
}

export function useSubmitJob() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ script, options }: { script: string; options?: Record<string, unknown> }) =>
      api.submitJob(script, options),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });
}

export function useCancelJob() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (id: string) => api.cancelJob(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['jobs'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });
}
