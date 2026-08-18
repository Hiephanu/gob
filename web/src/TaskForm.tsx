import { useEffect, useState } from 'react';
import type { Task } from './types';

interface Props {
  initial?: Task;
  onSave: (task: Task) => Promise<void>;
  onClose: () => void;
}

export default function TaskForm({ initial, onSave, onClose }: Props) {
  const [form, setForm] = useState<Task>(() =>
    initial ?? {
      name: '',
      schedule: '* * * * *',
      method: 'POST',
      url: '',
      payload: '',
      priority: 'normal',
      maxRetries: 0,
      enabled: true,
    },
  );
  const [headersText, setHeadersText] = useState(() =>
    initial?.headers ? JSON.stringify(initial.headers, null, 2) : '',
  );
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const set = <K extends keyof Task,>(key: K, value: Task[K]) =>
    setForm((f) => ({ ...f, [key]: value }));

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [onClose]);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      let headers: Record<string, string> | undefined;
      if (headersText.trim()) {
        try {
          headers = JSON.parse(headersText) as Record<string, string>;
        } catch {
          throw new Error('Headers không phải JSON hợp lệ');
        }
      }
      await onSave({ ...form, headers, maxRetries: Number(form.maxRetries) || 0 });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="modal-backdrop" onMouseDown={onClose}>
      <form className="modal" onSubmit={submit} onMouseDown={(e) => e.stopPropagation()}>
        <h2>{initial ? `Sửa task ${initial.name}` : 'Thêm task mới'}</h2>

        <div className="grid2">
          <label>
            Tên *
            <input
              value={form.name}
              onChange={(e) => set('name', e.target.value)}
              disabled={!!initial}
              placeholder="daily-report"
              required
            />
          </label>
          <label>
            Lịch (cron) *
            <input
              value={form.schedule}
              onChange={(e) => set('schedule', e.target.value)}
              placeholder="0 9 * * *"
              required
            />
          </label>
          <label>
            Method
            <select value={form.method} onChange={(e) => set('method', e.target.value)}>
              <option>POST</option>
              <option>GET</option>
              <option>PUT</option>
              <option>DELETE</option>
            </select>
          </label>
          <label>
            Priority
            <select value={form.priority} onChange={(e) => set('priority', e.target.value)}>
              <option>low</option>
              <option>normal</option>
              <option>high</option>
            </select>
          </label>
          <label className="span2">
            URL (webhook)
            <input
              value={form.url}
              onChange={(e) => set('url', e.target.value)}
              placeholder="https://example.com/api/hook"
            />
          </label>
          <label>
            Max retries
            <input
              type="number"
              min={0}
              value={form.maxRetries}
              onChange={(e) => set('maxRetries', Number(e.target.value))}
            />
          </label>
          <label className="span2">
            Payload (body)
            <textarea
              value={form.payload}
              onChange={(e) => set('payload', e.target.value)}
              rows={3}
              placeholder='{"type":"report"}'
            />
          </label>
          <label className="span2">
            Headers (JSON)
            <textarea
              value={headersText}
              onChange={(e) => setHeadersText(e.target.value)}
              rows={3}
              placeholder='{"Content-Type": "application/json"}'
            />
          </label>
        </div>

        {error && <div className="alert">{error}</div>}

        <div className="modal-actions">
          <button type="button" className="btn ghost" onClick={onClose}>
            Hủy
          </button>
          <button type="submit" className="btn primary" disabled={saving}>
            {saving ? 'Đang lưu…' : 'Lưu'}
          </button>
        </div>
      </form>
    </div>
  );
}
