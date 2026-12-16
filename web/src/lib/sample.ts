// Sample data for phase 3. Phase 4 replaces this with the API.
import type { Device, Range, TrafficPoint } from './types';

export function sampleDevices(now: Date): Device[] {
  const ago = (s: number) => new Date(now.getTime() - s * 1000).toISOString();
  const base = { managed: true, mode: 'full' as const, rxRate: 0, txRate: 0 };
  return [
    {
      ...base,
      id: null,
      managed: false,
      mode: null,
      name: 'Notfall-Gerät',
      kind: 'laptop',
      status: 'active',
      ipv4: '10.66.0.2',
      lastHandshakeAt: ago(40),
      rxBytesTotal: 412e6,
      txBytesTotal: 3.1e9,
      rxRate: 18_000,
      txRate: 240_000,
    },
    {
      ...base,
      id: 1,
      name: 'iPhone',
      kind: 'phone',
      status: 'active',
      ipv4: '10.66.0.10',
      lastHandshakeAt: ago(75),
      rxBytesTotal: 1.2e9,
      txBytesTotal: 14.8e9,
      rxRate: 92_000,
      txRate: 1_900_000,
    },
    {
      ...base,
      id: 2,
      name: 'Arbeitsrechner',
      kind: 'desktop',
      status: 'idle',
      ipv4: '10.66.0.11',
      lastHandshakeAt: ago(3 * 3600),
      rxBytesTotal: 6.4e9,
      txBytesTotal: 41e9,
    },
    {
      ...base,
      id: 3,
      mode: 'vpn_only',
      name: 'Tablet im Wohnzimmer mit einem langen Namen',
      kind: 'tablet',
      status: 'paused',
      ipv4: '10.66.0.12',
      lastHandshakeAt: ago(5 * 86400),
      rxBytesTotal: 88e6,
      txBytesTotal: 920e6,
    },
    {
      ...base,
      id: 4,
      name: 'Neuer Laptop',
      kind: 'laptop',
      status: 'never',
      ipv4: '10.66.0.13',
      lastHandshakeAt: null,
      rxBytesTotal: 0,
      txBytesTotal: 0,
    },
  ];
}

export function sampleTraffic(range: Range, now: Date): TrafficPoint[] {
  const count = range === '24h' ? 24 : range === '7d' ? 7 : 30;
  const step = range === '24h' ? 3600_000 : 86400_000;
  const scale = range === '24h' ? 1 : 14;
  return Array.from({ length: count }, (_, i) => {
    const wave = Math.abs(Math.sin(i * 0.9) + Math.sin(i * 0.37));
    return {
      t: new Date(now.getTime() - (count - 1 - i) * step).toISOString(),
      tx: Math.round((120e6 + wave * 480e6) * scale),
      rx: Math.round((20e6 + Math.abs(Math.cos(i * 0.7)) * 90e6) * scale),
    };
  });
}

/** Deterministic fake rate for tick n, in bytes per second. */
export function sampleRate(n: number): number {
  return Math.max(0, 1_600_000 + Math.sin(n / 3) * 900_000 + Math.sin(n * 1.7) * 450_000);
}
