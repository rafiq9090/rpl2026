import type { MatchLiveSnapshot } from '../types/rpl';

export const API_BASE = (import.meta.env.VITE_API_BASE || '').replace(/\/+$/, '');

export function mediaUrl(path?: string): string {
  if (!path) return '';
  if (path.startsWith('http://') || path.startsWith('https://') || path.startsWith('data:')) {
    return path;
  }
  if (API_BASE && path.startsWith('/')) {
    return `${API_BASE}${path}`;
  }
  return path;
}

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

  const target = API_BASE && url.startsWith('/') ? `${API_BASE}${url}` : url;
  const res = await fetch(target, {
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
