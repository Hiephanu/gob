import { useCallback, useState } from 'react';
import { api } from './api';
import PageStatus from './PageStatus';
import TaskForm from './TaskForm';
import { fmtTime } from './format';
import type { Task } from './types';
import { usePolling } from './usePolling';

export default function Tasks() {
  const fetchTasks = useCallback((signal?: AbortSignal, timeoutMs?: number) => api.tasks({ signal, timeoutMs }), []);
  const { data: tasks, status, error, updatedAt, isPolling, reload } = usePolling<Task[]>(fetchTasks, {
    intervalMs: 5000,
    shareKey: 'tasks',
  });
  const [editing, setEditing] = useState<Task | null>(null);
  const [creating, setCreating] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

  const act = async (fn: () => Promise<unknown>) => {
    setActionError(null);
    try {
      await fn();
      await reload();
    } catch (e) {
      setActionError(e instanceof Error ? e.message : String(e));
    }
  };

  const enabled = tasks?.filter((t) => t.enabled).length ?? 0;

  return (
    <section>
      <div className="page-head">
        <div>
          <h1>Tasks</h1>
          <p className="muted">
            {tasks ? `${tasks.length} task · ${enabled} đang bật` : 'Đang tải…'}
          </p>
        </div>
        <div className="row gap">
          <button className="btn" onClick={() => void reload()}>
            Làm mới
          </button>
          <button className="btn primary" onClick={() => setCreating(true)}>
            + Thêm task
          </button>
        </div>
      </div>

      <PageStatus
        status={status}
        error={error}
        updatedAt={updatedAt}
        isPolling={isPolling}
        actionError={actionError}
      />

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Task</th>
              <th>Lịch</th>
              <th>Priority</th>
              <th>Next run</th>
              <th>Last run</th>
              <th>Trạng thái</th>
              <th className="right">Thao tác</th>
            </tr>
          </thead>
          <tbody>
            {tasks?.map((t) => (
              <tr key={t.name}>
                <td>
                  <strong>{t.name}</strong>
                  <div className="muted small">{t.url || '—'}</div>
                </td>
                <td className="mono">{t.schedule}</td>
                <td>{t.priority ?? 'normal'}</td>
                <td>{fmtTime(t.nextRun)}</td>
                <td>{fmtTime(t.lastRun)}</td>
                <td>
                  <span className={`badge ${t.enabled ? 'ok' : 'off'}`}>
                    {t.enabled ? 'ENABLED' : 'DISABLED'}
                  </span>
                </td>
                <td className="right">
                  <div className="row gap actions">
                    <button className="btn small" onClick={() => void act(() => api.runTask(t.name))}>
                      Chạy
                    </button>
                    <button className="btn small" onClick={() => void act(() => api.toggleTask(t.name))}>
                      {t.enabled ? 'Tắt' : 'Bật'}
                    </button>
                    <button className="btn small" onClick={() => setEditing(t)}>
                      Sửa
                    </button>
                    <button
                      className="btn small danger"
                      onClick={() => {
                        if (confirm(`Xóa task "${t.name}"?`)) {
                          void act(() => api.deleteTask(t.name));
                        }
                      }}
                    >
                      Xóa
                    </button>
                  </div>
                </td>
              </tr>
            ))}
            {tasks && tasks.length === 0 && (
              <tr>
                <td colSpan={7} className="empty">
                  Chưa có task nào. Bấm "+ Thêm task" để tạo.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {creating && (
        <TaskForm
          onClose={() => setCreating(false)}
          onSave={(t) => act(() => api.createTask(t))}
        />
      )}
      {editing && (
        <TaskForm
          initial={editing}
          onClose={() => setEditing(null)}
          onSave={(t) => act(() => api.createTask(t))}
        />
      )}
    </section>
  );
}

