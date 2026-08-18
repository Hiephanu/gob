export type JobStatus = 'PENDING' | 'QUEUED' | 'RUNNING' | 'COMPLETED' | 'FAILED' | 'RETRYING';

export interface Task {
  name: string;
  schedule: string;
  url?: string;
  method?: string;
  headers?: Record<string, string>;
  payload?: string;
  priority?: string;
  maxRetries?: number;
  enabled: boolean;
  lastRun?: string;
  nextRun?: string;
}

export interface Job {
  id: string;
  name: string;
  payload: string;
  status: JobStatus;
  priority: string;
  runAt: string;
  retryCount: number;
  maxRetries: number;
  createdAt: string;
  updatedAt: string;
  startedAt?: string;
  completedAt?: string;
}

export interface RunResponse {
  statusCode?: number;
  body?: string;
  headers?: Record<string, string>;
}

export interface Run {
  jobId: string;
  taskName: string;
  status: JobStatus;
  workerId?: string;
  startedAt?: string;
  finishedAt?: string;
  duration: number;
  response?: RunResponse;
  error?: string;
}

export interface RunJobResult {
  jobId: string;
  status: JobStatus;
}
