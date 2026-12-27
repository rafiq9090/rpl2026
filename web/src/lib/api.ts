import type { MatchLiveSnapshot } from '../types/rpl';

export class ApiError extends Error {
  status: number;
  snapshot?: MatchLiveSnapshot;
  constructor(message: string, status: number, snapshot?: MatchLiveSnapshot) {
    super(message);
    this.status = status;
    this.snapshot = snapshot;
  }
}

export async function apiFetch<T>(url: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method || 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  if (method !== 'GET' && method !== 'HEAD') {
    headers.set('X-RPL-Requested-With', '1');
    if (!headers.has('Content-Type') && init.body) {
      headers.set('Content-Type', 'application/json');
    }
  }

  const res = await fetch(url, {
    ...init,
    credentials: 'include',
    headers,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(data.error || `Request failed (${res.status})`, res.status, data.snapshot);
  }
  return data as T;
}
