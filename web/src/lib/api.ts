export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

let csrf = '';
export const setCsrf = (token: string) => (csrf = token);

let onExpired = () => {};
/** Called when a request shows that the session is gone. */
export const onSessionExpired = (fn: () => void) => (onExpired = fn);

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (method !== 'GET') headers['X-CSRF-Token'] = csrf;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let res: Response;
  try {
    res = await fetch(`/api${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, 'offline', 'Keine Verbindung zum Server. Ist dein VPN verbunden?');
  }
  if (res.ok) return (res.status === 204 ? undefined : await res.json()) as T;
  const err = await readError(res);
  if (err.status === 401 && path !== '/auth/login' && path !== '/auth/session') onExpired();
  throw err;
}

async function readError(res: Response): Promise<ApiError> {
  try {
    const { error } = (await res.json()) as { error: { code: string; message: string } };
    return new ApiError(res.status, error.code, error.message);
  } catch {
    return new ApiError(res.status, 'server', `Der Server antwortet mit Fehler ${res.status}.`);
  }
}

export const messageOf = (e: unknown) => (e instanceof Error ? e.message : String(e));
