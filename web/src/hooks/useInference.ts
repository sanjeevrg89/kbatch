import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import api from '../api/client';
import { InferenceFilters, InferenceService } from '../types';

export function useInferenceServices(filters?: InferenceFilters, limit = 50, offset = 0) {
  return useQuery({
    queryKey: ['inference', filters, limit, offset],
    queryFn: () => api.getInferenceServices(filters, limit, offset),
    refetchInterval: 5000,
  });
}

export function useInferenceService(name: string) {
  return useQuery({
    queryKey: ['inference', name],
    queryFn: () => api.getInferenceService(name),
    refetchInterval: 3000,
    enabled: !!name,
  });
}

export function useDeployInference() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (config: Partial<InferenceService>) => api.deployInference(config),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['inference'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });
}

export function useScaleInference() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ name, replicas }: { name: string; replicas: number }) =>
      api.scaleInference(name, replicas),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['inference'] });
    },
  });
}

export function useDeleteInference() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (name: string) => api.deleteInference(name),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['inference'] });
      queryClient.invalidateQueries({ queryKey: ['dashboard'] });
    },
  });
}
