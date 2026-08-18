import type { PollStatus } from './usePolling';

interface Props {
  status: PollStatus;
  error: string | null;
  updatedAt: Date | null;
  isPolling: boolean;
  actionError?: string | null;
}

export default function PageStatus({ status, error, updatedAt, isPolling, actionError }: Props) {
  const pollingText = !isPolling
    ? ' · tạm dừng polling (tab ẩn)'
    : status === 'error'
      ? ' · đang thử lại với backoff…'
      : '';

  return (
    <div className="conn">
      {actionError && <span className="badge err">Lỗi thao tác: {actionError}</span>}
      {status === 'error' ? (
        <>
          <span className="badge err">API lỗi</span>
          <span className="muted small">{error}</span>
          <span className="muted small">{pollingText}</span>
        </>
      ) : (
        <>
          <span className="badge ok">API OK</span>
          <span className="muted small">
            {updatedAt
              ? `Cập nhật lúc ${updatedAt.toLocaleTimeString('vi-VN')}`
              : 'Đang tải lần đầu…'}
          </span>
          <span className="muted small">{pollingText}</span>
        </>
      )}
    </div>
  );
}
