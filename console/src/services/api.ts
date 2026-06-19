import axios from 'axios'

const api = axios.create({
  baseURL: '/api/v1',
  timeout: 10000
})

export interface TaskStats {
  total_tasks: number
  pending_tasks: number
  running_tasks: number
  completed_tasks: number
  failed_tasks: number
}

export interface NodeStats {
  total_nodes: number
  online_nodes: number
  offline_nodes: number
  total_completed: number
  total_failed: number
  disabled_nodes: number
}

export interface OverviewStats {
  task_stats: TaskStats
  node_stats: NodeStats
  queue_length: number
  active_tasks: number
}

export interface TrendPoint {
  time: string
  completed: number
  failed: number
}

export interface PhaseStats {
  queuing: number
  downloading: number
  parsing: number
  writing: number
  completed: number
}

export interface Alert {
  id: number
  level: number
  alert_status: number
  node_id: string
  node_name: string
  title: string
  message: string
  threshold: number
  actual_value: number
  resolved_at: string | null
  created_at: string
  acked_by: string
  acked_at: string | null
}

export interface Task {
  id: string
  url: string
  priority: number
  max_retries: number
  retry_count: number
  status: number
  phase: number
  created_at: string
  scheduled_at: string | null
  completed_at: string | null
  assigned_worker_id: string
}

export interface TaskResult {
  id: number
  task_id: string
  url: string
  success: boolean
  http_status: number
  content: string
  error_message: string
  latency_ms: number
  completed_at: string
  worker_id: string
}

export interface Node {
  id: string
  hostname: string
  ip: string
  cpu_cores: number
  memory_total: number
  memory_used: number
  active_tasks: number
  max_concurrent_tasks: number
  status: number
  last_heartbeat: string
  started_at: string
  tasks_completed: number
  tasks_failed: number
  consecutive_failures: number
  disabled_at: string | null
  disabled_reason: string
}

export interface PaginatedResponse<T> {
  items: T[]
  total: number
  page: number
  size: number
}

export const statsApi = {
  getOverview: () => api.get<OverviewStats>('/stats/overview'),
  getTaskStats: () => api.get<TaskStats>('/stats/task'),
  getNodeStats: () => api.get<NodeStats>('/stats/node'),
  getTrend: (hours?: number) => api.get<{ trend: TrendPoint[] }>('/stats/trend', { params: { hours } }),
  getPhases: () => api.get<PhaseStats>('/stats/phases')
}

export const tasksApi = {
  list: (params?: { page?: number; page_size?: number; status?: number }) =>
    api.get<PaginatedResponse<Task>>('/tasks', { params }),
  get: (id: string) => api.get<Task>(`/tasks/${id}`),
  create: (data: { urls: string[]; priority?: number; max_retries?: number }) =>
    api.post('/tasks', data),
  getResults: (id: string, params?: { page?: number; page_size?: number }) =>
    api.get<PaginatedResponse<TaskResult>>(`/tasks/${id}/results`, { params })
}

export const nodesApi = {
  list: () => api.get<{ items: Node[] }>('/nodes'),
  get: (id: string) => api.get<Node>(`/nodes/${id}`),
  sendCommand: (id: string, command: string) =>
    api.post(`/nodes/${id}/command`, { command }),
  enable: (id: string) => api.post(`/nodes/${id}/enable`)
}

export const resultsApi = {
  list: (params?: { page?: number; page_size?: number; success?: boolean; worker_id?: string }) =>
    api.get<PaginatedResponse<TaskResult>>('/results', { params })
}

export const alertsApi = {
  list: (params?: { page?: number; page_size?: number }) =>
    api.get<PaginatedResponse<Alert>>('/alerts', { params }),
  getActive: () => api.get<{ items: Alert[] }>('/alerts/active'),
  acknowledge: (id: number, ackedBy?: string) =>
    api.put(`/alerts/${id}/ack`, { acked_by: ackedBy || 'admin' })
}

export default api
