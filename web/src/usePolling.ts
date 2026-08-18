import { useCallback, useEffect, useRef, useState } from 'react';

export interface PollOptions {
  intervalMs?: number;
  timeoutMs?: number;
  enabled?: boolean;
  /** Tên key để các tab browser dùng chung MỘT bộ polling (chỉ 1 tab fetch, broadcast cho các tab còn lại). */
  shareKey?: string;
  onError?: (error: Error) => void;
}

export type PollStatus = 'loading' | 'ok' | 'error';

export interface PollResult<T> {
  data: T | null;
  status: PollStatus;
  error: string | null;
  updatedAt: Date | null;
  isPolling: boolean;
  reload: () => Promise<void>;
}

const MAX_BACKOFF = 8;

interface LeaderState {
  tabId: string;
  at: number;
}

interface BroadcastMsg {
  type: 'data' | 'claim' | 'refresh' | 'error';
  tabId?: string;
  data?: unknown;
  updatedAt?: number;
  message?: string;
}

function makeTabId(): string {
  try {
    if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) return crypto.randomUUID();
  } catch {
    /* ignore */
  }
  return `tab-${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`;
}

function readLeader(key: string): LeaderState | null {
  try {
    const raw = window.localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as LeaderState) : null;
  } catch {
    return null;
  }
}

function writeLeader(key: string, tabId: string): void {
  try {
    window.localStorage.setItem(key, JSON.stringify({ tabId, at: Date.now() }));
  } catch {
    /* ignore */
  }
}

function clearLeader(key: string): void {
  try {
    window.localStorage.removeItem(key);
  } catch {
    /* ignore */
  }
}

export function usePolling<T>(
  fetcher: (signal?: AbortSignal, timeoutMs?: number) => Promise<T>,
  options: PollOptions = {},
): PollResult<T> {
  const { intervalMs = 5000, timeoutMs = 10000, enabled = true, shareKey, onError } = options;

  const fetcherRef = useRef(fetcher);
  const onErrorRef = useRef(onError);
  fetcherRef.current = fetcher;
  onErrorRef.current = onError;

  const [data, setData] = useState<T | null>(null);
  const [status, setStatus] = useState<PollStatus>('loading');
  const [error, setError] = useState<string | null>(null);
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const [isPolling, setIsPolling] = useState(enabled);

  const inFlight = useRef<AbortController | null>(null);
  const errorStreak = useRef(0);
  const timerRef = useRef<number | null>(null);
  const isLeader = useRef(!shareKey);
  const tabIdRef = useRef<string>('');
  const channelRef = useRef<BroadcastChannel | null>(null);

  if (!tabIdRef.current) tabIdRef.current = makeTabId();
  const tabId = tabIdRef.current;

  const leaderKey = shareKey ? `gob-poll:${shareKey}:leader` : null;
  const channelName = shareKey ? `gob-poll:${shareKey}` : null;
  const staleMs = Math.max(intervalMs * 2, 3000) + 1000;

  const clearTimer = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  const broadcast = useCallback((msg: BroadcastMsg) => {
    channelRef.current?.postMessage(msg);
  }, []);

  const applyData = useCallback((d: T, at: Date) => {
    setData(d);
    setError(null);
    setStatus('ok');
    setUpdatedAt(at);
    errorStreak.current = 0;
  }, []);

  const fetchOnce = useCallback(async () => {
    inFlight.current?.abort();
    const ctrl = new AbortController();
    inFlight.current = ctrl;
    try {
      const d = await fetcherRef.current(ctrl.signal, timeoutMs);
      const at = new Date();
      applyData(d, at);
      broadcast({ type: 'data', tabId, data: d, updatedAt: at.getTime() });
    } catch (e) {
      if (ctrl.signal.aborted) return;
      const msg = e instanceof Error ? e.message : String(e);
      setError(msg);
      setStatus('error');
      errorStreak.current += 1;
      onErrorRef.current?.(e instanceof Error ? e : new Error(msg));
      broadcast({ type: 'error', tabId, message: msg });
    }
  }, [applyData, broadcast, tabId, timeoutMs]);

  const claimLeadership = useCallback((): boolean => {
    if (!leaderKey) return true;
    const leader = readLeader(leaderKey);
    if (leader && (leader.tabId === tabId || Date.now() - leader.at < staleMs)) {
      isLeader.current = leader.tabId === tabId;
      return isLeader.current;
    }
    writeLeader(leaderKey, tabId);
    isLeader.current = true;
    broadcast({ type: 'claim', tabId });
    return true;
  }, [leaderKey, tabId, staleMs, broadcast]);

  const heartbeat = useCallback(() => {
    if (isLeader.current && leaderKey) writeLeader(leaderKey, tabId);
  }, [leaderKey, tabId]);

  const reload = useCallback(async () => {
    if (!leaderKey || isLeader.current) {
      await fetchOnce();
      return;
    }
    broadcast({ type: 'refresh' });
  }, [leaderKey, isLeader, fetchOnce, broadcast]);

  useEffect(() => {
    if (!enabled) {
      clearTimer();
      setIsPolling(false);
      return;
    }

    let ch: BroadcastChannel | null = null;
    if (channelName && typeof BroadcastChannel !== 'undefined') {
      ch = new BroadcastChannel(channelName);
      channelRef.current = ch;
      const onMsg = (ev: MessageEvent<BroadcastMsg>) => {
        const m = ev.data;
        if (!m || m.tabId === tabId) return;
        if (m.type === 'data') {
          applyData(m.data as T, new Date(m.updatedAt ?? Date.now()));
          isLeader.current = false;
        } else if (m.type === 'error') {
          setError(m.message ?? 'API lỗi');
          setStatus('error');
        } else if (m.type === 'claim' || m.type === 'refresh') {
          if (m.type === 'claim') isLeader.current = false;
          if (m.type === 'refresh' && isLeader.current) void fetchOnce();
        }
      };
      ch.addEventListener('message', onMsg);
    }

    const tick = () => {
      clearTimer();
      if (document.visibilityState === 'hidden') {
        setIsPolling(false);
        return;
      }
      if (leaderKey && !claimLeadership()) {
        timerRef.current = window.setTimeout(tick, Math.max(intervalMs, 1500));
        return;
      }
      const effective = intervalMs * Math.min(2 ** errorStreak.current, MAX_BACKOFF);
      timerRef.current = window.setTimeout(() => {
        void fetchOnce();
        heartbeat();
        tick();
      }, effective);
    };

    const onVisibility = () => {
      if (document.visibilityState === 'hidden') {
        clearTimer();
        setIsPolling(false);
      } else {
        setIsPolling(true);
        tick();
      }
    };

    setIsPolling(document.visibilityState !== 'hidden');
    tick();
    if (isLeader.current) {
      void fetchOnce();
      heartbeat();
    } else {
      broadcast({ type: 'refresh' });
    }
    document.addEventListener('visibilitychange', onVisibility);

    return () => {
      clearTimer();
      inFlight.current?.abort();
      if (isLeader.current && leaderKey) clearLeader(leaderKey);
      isLeader.current = false;
      document.removeEventListener('visibilitychange', onVisibility);
      ch?.close();
      if (channelRef.current === ch) channelRef.current = null;
    };
  }, [enabled, intervalMs, leaderKey, channelName, tabId, staleMs, clearTimer, broadcast, applyData, fetchOnce, claimLeadership, heartbeat]);

  return { data, status, error, updatedAt, isPolling, reload };
}
