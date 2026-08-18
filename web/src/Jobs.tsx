import { useCallback, useMemo, useState } from 'react';
import { api } from './api';
import PageStatus from './PageStatus';
import { StatusBadge, fmtTime, shortId } from './format';
import type { Job } from './types';
import { usePolling } from './usePolling';

export default function Jobs() {
  const fetchJobs = useCallback((signal?: AbortSignal, timeoutMs?: number) => api.jobs(200, { signal, timeoutMs }), []);
  const { data: jobs, status, error, updatedAt, isPolling, reload } = usePolling<Job[]>(fetchJobs, {
    intervalMs: 3000,
    shareKey: 'jobs',
  });
  const [filter, setFilter] = useState<string>('all');
  const [selected, setSelected] = useState<Job | null>(null);

  const taskNames = useMemo(() => {
    const s = new Set<string>();
    jobs?.forEach((j) => s.add(j.name));
    return ['all', ...s];
  }, [jobs]);

  const filtered = useMemo(
    () => (filter === 'all' ? jobs : jobs?.filter((j) => j.name === filter)) ?? [],
    [jobs, filter],
  );

  const counts = useMemo(() => {
    const c: Record<string, number> = {};
    jobs?.forEach((j) => {
      c[j.status] = (c[j.status] ?? 0) + 1;
    });
    return c;
  }, [jobs]);

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Jobs</h1>
          <p className="muted">
            {jobs ? `${jobs.length} job` : 'Đang tải…'}
            {Object.entries(counts).map(([s, n]) => (
              <span key={s} className="count-pill">
                {s}: {n}
              </span>
            ))}
          </p>
        </div>
        <div className="row gap">
          <select value={filter} onChange={(e) => setFilter(e.target.value)}>
            {taskNames.map((t) => (
              <option key={t} value={t}>
                {t === 'all' ? 'Tất cả task' : t}
              </option>
            ))}
          </select>
          <button className="btn" onClick={() => void reload()}>
            Làm mới
          </button>
        </div>
      </div>

      <PageStatus status={status} error={error} updatedAt={updatedAt} isPolling={isPolling} />

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Job</th>
              <th>Task</th>
              <th>Status</th>
              <th>Retry</th>
              <th>Run at</th>
              <th>Bắt đầu</th>
              <th>Kết thúc</th>
              <th>Cập nhật</th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((j) => (
              <tr key={j.id} className={j.status === 'RUNNING' ? 'row-running' : ''} onClick={() => setSelected(j)}>
                <td className="mono" title={j.id}>
                  {shortId(j.id)}
                </td>
                <td>{j.name}</td>
                <td>
                  <StatusBadge status={j.status} />
                </td>
                <td>
                  {j.retryCount}/{j.maxRetries}
                </td>
                <td>{fmtTime(j.runAt)}</td>
                <td>{fmtTime(j.startedAt)}</td>
                <td>{fmtTime(j.completedAt)}</td>
                <td>{fmtTime(j.updatedAt)}</td>
              </tr>
            ))}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={8} className="empty">
                  Không có job nào.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {selected && (
        <div className="modal-backdrop" onMouseDown={() => setSelected(null)}>
          <div className="modal wide" onMouseDown={(e) => e.stopPropagation()}>
            <h2>
              Job <span className="mono">{selected.id}</span>
            </h2>
            <div className="kv">
              <span>Task</span>
              <strong>{selected.name}</strong>
              <span>Status</span>
              <StatusBadge status={selected.status} />
              <span>Priority</span>
              <span>{selected.priority}</span>
              <span>Retry</span>
              <span>
                {selected.retryCount}/{selected.maxRetries}
              </span>
              <span>Run at</span>
              <span>{fmtTime(selected.runAt)}</span>
              <span>Bắt đầu</span>
              <span>{fmtTime(selected.startedAt)}</span>
              <span>Kết thúc</span>
              <span>{fmtTime(selected.completedAt)}</span>
            </div>
            <div className="kv">
              <span>Payload</span>
              <pre className="code">{selected.payload || '—'}</pre>
            </div>
            <div className="modal-actions">
              <button className="btn" onClick={() => setSelected(null)}>
                Đóng
              </button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
