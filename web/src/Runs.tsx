import { useCallback, useMemo, useState } from 'react';
import { api } from './api';
import PageStatus from './PageStatus';
import { StatusBadge, fmtDuration, fmtTime } from './format';
import type { Run } from './types';
import { usePolling } from './usePolling';

export default function Runs() {
  const fetchRuns = useCallback((signal?: AbortSignal, timeoutMs?: number) => api.runs(200, { signal, timeoutMs }), []);
  const { data: runs, status, error, updatedAt, isPolling, reload } = usePolling<Run[]>(fetchRuns, {
    intervalMs: 5000,
    shareKey: 'runs',
  });
  const [filter, setFilter] = useState<string>('all');
  const [expanded, setExpanded] = useState<string | null>(null);

  const taskNames = useMemo(() => {
    const s = new Set<string>();
    runs?.forEach((r) => s.add(r.taskName));
    return ['all', ...s];
  }, [runs]);

  const filtered = useMemo(
    () => (filter === 'all' ? runs : runs?.filter((r) => r.taskName === filter)) ?? [],
    [runs, filter],
  );

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Lịch sử chạy (Runs)</h1>
          <p className="muted">{runs ? `${runs.length} lần chạy` : 'Đang tải…'}</p>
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
              <th>Task</th>
              <th>Status</th>
              <th>Worker</th>
              <th>Thời lượng</th>
              <th>Bắt đầu</th>
              <th>Kết thúc</th>
              <th>HTTP / Lỗi</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {filtered.map((r) => (
              <RunRow key={r.jobId + r.finishedAt} run={r} expanded={expanded === r.jobId} onToggle={() => setExpanded(expanded === r.jobId ? null : r.jobId)} />
            ))}
            {filtered.length === 0 && (
              <tr>
                <td colSpan={8} className="empty">
                  Chưa có lần chạy nào.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function RunRow({ run, expanded, onToggle }: { run: Run; expanded: boolean; onToggle: () => void }) {
  const detail = run.response?.statusCode
    ? `${run.response.statusCode}`
    : run.error
      ? 'lỗi'
      : run.status === 'COMPLETED'
        ? 'ok'
        : '—';

  return (
    <>
      <tr>
        <td>
          <strong>{run.taskName}</strong>
          <div className="muted small mono">{run.jobId.slice(0, 8)}</div>
        </td>
        <td>
          <StatusBadge status={run.status} />
        </td>
        <td className="mono">{run.workerId || '—'}</td>
        <td>{fmtDuration(run.duration)}</td>
        <td>{fmtTime(run.startedAt)}</td>
        <td>{fmtTime(run.finishedAt)}</td>
        <td>
          <span className={`badge ${run.error ? 'err' : 'ok'}`}>{detail}</span>
        </td>
        <td>
          <button className="btn small" onClick={onToggle}>
            {expanded ? 'Thu gọn' : 'Chi tiết'}
          </button>
        </td>
      </tr>
      {expanded && (
        <tr className="detail-row">
          <td colSpan={8}>
            <div className="kv">
              <span>Job ID</span>
              <span className="mono">{run.jobId}</span>
              <span>Worker</span>
              <span className="mono">{run.workerId || '—'}</span>
              <span>Status</span>
              <StatusBadge status={run.status} />
            </div>
            {run.response && (
              <div className="kv">
                <span>HTTP status</span>
                <span>{run.response.statusCode ?? '—'}</span>
                <span>Headers</span>
                <pre className="code">{run.response.headers ? JSON.stringify(run.response.headers, null, 2) : '—'}</pre>
                <span>Body</span>
                <pre className="code">{run.response.body || '—'}</pre>
              </div>
            )}
            {run.error && (
              <div className="kv">
                <span>Lỗi</span>
                <pre className="code error-text">{run.error}</pre>
              </div>
            )}
          </td>
        </tr>
      )}
    </>
  );
}
