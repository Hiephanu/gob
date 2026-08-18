import type { Job, Run, Task } from './types';

const BASE_URL = ((import.meta.env.VITE_API_BASE_URL as string | undefined) ?? '').replace(/\/$/, '');

const DEFAULT_TIMEOUT_MS = 10_000;
const DEFAULT_RETRIES = 2;

export interface RequestExtra {
  signal?: AbortSignal;
  timeoutMs?: number;
  retries?: number;
}

export class ApiError extends Error {
  readonly status: number;
  readonly statusText: string;
  readonly body: string;

  constructor(status: number, statusText: string, body: string) {
    const detail = body.trim();
    super(`${status} ${statusText}${detail ? ` — ${detail.slice(0, 200)}` : ''}`);
    this.name = 'ApiError';
    this.status = status;
    this.statusText = statusText;
    this.body = body;
  }
}

const sleep = (ms: number) => new Promise<void>((r) => setTimeout(r, ms));
const backoff = (attempt: number) => Math.min(500 * 2 ** attempt, 3000);

function isAbort(e: unknown): boolean {
  return e instanceof DOMException && e.name === 'AbortError';
}

async function request<T>(path: string, init: RequestInit = {}, extra: RequestExtra = {}): Promise<T> {
  const { signal, timeoutMs = DEFAULT_TIMEOUT_MS, retries = DEFAULT_RETRIES } = extra;
  const retryable = (init.method ?? 'GET') === 'GET';

  let lastError: unknown;
  for (let attempt = 0; attempt <= retries; attempt++) {
    if (attempt > 0) await sleep(backoff(attempt));
    try {
      return await doFetch<T>(path, init, { signal, timeoutMs });
    } catch (e) {
      lastError = e;
      if (!retryable) break;
      if (e instanceof ApiError && e.status < 500) break;
      if (isAbort(e) && signal?.aborted) break;
      if (attempt === retries) break;
    }
  }
  throw lastError;
}

async function doFetch<T>(
  path: string,
  init: RequestInit,
  { signal, timeoutMs }: { signal?: AbortSignal; timeoutMs: number },
): Promise<T> {
  const ctrl = new AbortController();
  const timer = timeoutMs > 0 ? setTimeout(() => ctrl.abort(), timeoutMs) : undefined;
  const onAbort = () => ctrl.abort();
  signal?.addEventListener('abort', onAbort, { once: true });

  let res: Response;
  try {
    res = await fetch(`${BASE_URL}${path}`, { ...init, signal: ctrl.signal });
  } finally {
    if (timer !== undefined) clearTimeout(timer);
    signal?.removeEventListener('abort', onAbort);
  }

  if (!res.ok) {
    const body = await res.text().catch(() => '');
    throw new ApiError(res.status, res.statusText, body);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  tasks: (extra?: RequestExtra) => request<Task[]>('/api/tasks', {}, extra),
  createTask: (task: Task, extra?: RequestExtra) =>
    request<Task>(
      '/api/tasks',
      { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(task) },
      extra,
    ),
  runTask: (name: string, extra?: RequestExtra) =>
    request<{ jobId: string }>(`/api/tasks/${encodeURIComponent(name)}/run`, { method: 'POST' }, extra),
  toggleTask: (name: string, extra?: RequestExtra) =>
    request<void>(`/api/tasks/${encodeURIComponent(name)}/toggle`, { method: 'POST' }, extra),
  deleteTask: (name: string, extra?: RequestExtra) =>
    request<void>(`/api/tasks/${encodeURIComponent(name)}`, { method: 'DELETE' }, extra),
  jobs: (limit = 200, extra?: RequestExtra) => request<Job[]>(`/api/jobs?limit=${limit}`, {}, extra),
  runs: (limit = 200, extra?: RequestExtra) => request<Run[]>(`/api/runs?limit=${limit}`, {}, extra),
  runsByTask: (task: string, limit = 100, extra?: RequestExtra) =>
    request<Run[]>(`/api/runs/${encodeURIComponent(task)}?limit=${limit}`, {}, extra),
};
