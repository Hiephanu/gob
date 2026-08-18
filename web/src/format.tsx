import type { JobStatus } from './types';

const COLORS: Record<JobStatus, string> = {
  PENDING: '#64748b',
  QUEUED: '#3b82f6',
  RUNNING: '#f59e0b',
  COMPLETED: '#22c55e',
  FAILED: '#ef4444',
  RETRYING: '#a855f7',
};

export function StatusBadge({ status }: { status: JobStatus }) {
  return (
    <span className="badge" style={{ backgroundColor: COLORS[status] ?? '#64748b' }}>
      {status}
    </span>
  );
}

export function fmtDuration(ns: number): string {
  if (!ns) return '—';
  const ms = ns / 1e6;
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const s = ms / 1000;
  if (s < 60) return `${s.toFixed(2)} s`;
  const m = Math.floor(s / 60);
  const sec = Math.round(s % 60);
  return `${m}m ${sec}s`;
}

export function fmtTime(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  return d.toLocaleString('vi-VN', { hour12: false });
}

export function shortId(id: string): string {
  return id.length > 8 ? id.slice(0, 8) : id;
}
