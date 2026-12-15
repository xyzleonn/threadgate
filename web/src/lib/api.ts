export type Health = {
  status: 'ok' | 'degraded';
  version: string;
  wireguard: 'up' | 'down';
};

export async function getHealth(signal?: AbortSignal): Promise<Health> {
  const res = await fetch('/api/health', { signal, headers: { Accept: 'application/json' } });
  if (!res.ok) throw new Error(`Backend antwortet mit ${res.status}`);
  return (await res.json()) as Health;
}
