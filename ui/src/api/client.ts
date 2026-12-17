export interface User {
  id: number;
  email: string;
  name: string;
  role: string;
  is_active: boolean;
}

export interface SessionRecord {
  accessToken: string;
  refreshToken: string;
  user: User;
  remember: boolean;
}

export interface PagingMeta {
  page: number;
  limit: number;
  count: number;
  pageCount: number;
}

export class APIError extends Error {
  status: number;
  fieldErrors?: Record<string, string[] | string>;
  constructor(status: number, message: string, fieldErrors?: Record<string, string[] | string>) {
    super(message);
    this.status = status;
    this.fieldErrors = fieldErrors;
  }
}

const SESSION_KEY = 'gophercrm_v2_session';

export function readSession(): SessionRecord | null {
  for (const store of [sessionStorage, localStorage]) {
    const raw = store.getItem(SESSION_KEY);
    if (!raw) continue;
    try {
      const parsed = JSON.parse(raw) as SessionRecord;
      if (parsed && parsed.accessToken) return parsed;
    } catch {
      store.removeItem(SESSION_KEY);
    }
  }
  return null;
}

export function writeSession(rec: SessionRecord): void {
  sessionStorage.removeItem(SESSION_KEY);
  localStorage.removeItem(SESSION_KEY);
  const store = rec.remember ? localStorage : sessionStorage;
  store.setItem(SESSION_KEY, JSON.stringify(rec));
}

export function clearSession(): void {
  sessionStorage.removeItem(SESSION_KEY);
  localStorage.removeItem(SESSION_KEY);
}

let inFlightRefresh: Promise<SessionRecord | null> | null = null;

async function refreshSession(): Promise<SessionRecord | null> {
  if (inFlightRefresh) return inFlightRefresh;
  const current = readSession();
  if (!current?.refreshToken) return null;
  inFlightRefresh = (async () => {
    try {
      const res = await fetch('/api/v1/auth/refresh', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify({ refresh_token: current.refreshToken }),
      });
      if (!res.ok) {
        clearSession();
        return null;
      }
      const data = await res.json();
      const next: SessionRecord = {
        accessToken: data.access_token,
        refreshToken: data.refresh_token,
        user: data.user,
        remember: current.remember,
      };
      writeSession(next);
      return next;
    } catch {
      return null;
    } finally {
      inFlightRefresh = null;
    }
  })();
  return inFlightRefresh;
}

function extractErrorMessage(status: number, body: unknown): { msg: string; fields?: Record<string, string[] | string> } {
  if (body && typeof body === 'object') {
    const b = body as Record<string, unknown>;
    const fields = (b.errors && typeof b.errors === 'object' ? b.errors : undefined) as Record<string, unknown> | undefined;
    if (fields) {
      const firstKey = Object.keys(fields)[0];
      const val = fields[firstKey];
      let detail: string | undefined;
      if (Array.isArray(val) && typeof val[0] === 'string') {
        detail = val[0];
      } else if (typeof val === 'string') {
        detail = val;
      } else if (val && typeof val === 'object') {
        const firstMsg = Object.values(val as Record<string, unknown>)[0];
        if (typeof firstMsg === 'string') detail = firstMsg;
      }
      if (detail) return { msg: `${firstKey}: ${detail}` };
    }
    if (typeof b.message === 'string' && b.message) return { msg: b.message };
    if (typeof b.error === 'string' && b.error) return { msg: b.error };
  }
  return { msg: `Request failed with status ${status}` };
}

export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  opts?: { auth?: boolean; retry?: boolean },
): Promise<T> {
  const useAuth = opts?.auth !== false;
  const canRetry = opts?.retry !== false;
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  const session = useAuth ? readSession() : null;
  if (session?.accessToken) headers.Authorization = `Bearer ${session.accessToken}`;

  const res = await fetch(`/api/v1${path}`, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });

  if (res.status === 401 && useAuth && canRetry && session?.refreshToken && !path.startsWith('/auth/')) {
    const refreshed = await refreshSession();
    if (refreshed) {
      return request<T>(method, path, body, { auth: true, retry: false });
    }
  }

  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = text;
    }
  }
  if (!res.ok) {
    const { msg, fields } = extractErrorMessage(res.status, parsed);
    throw new APIError(res.status, msg, fields);
  }
  return parsed as T;
}

export function buildQuery(params?: Record<string, string | number | boolean | undefined>): string {
  if (!params) return '';
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== '') sp.set(k, String(v));
  }
  const qs = sp.toString();
  return qs ? `?${qs}` : '';
}

export const api = {
  get: <T>(path: string, opts?: { auth?: boolean }) => request<T>('GET', path, undefined, opts),
  post: <T>(path: string, body?: unknown, opts?: { auth?: boolean }) => request<T>('POST', path, body, opts),
  put: <T>(path: string, body?: unknown, opts?: { auth?: boolean }) => request<T>('PUT', path, body, opts),
  patch: <T>(path: string, body?: unknown, opts?: { auth?: boolean }) => request<T>('PATCH', path, body, opts),
  delete: <T>(path: string, opts?: { auth?: boolean }) => request<T>('DELETE', path, undefined, opts),
};
