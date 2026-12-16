// Mirrors docs/api.md.
export type DeviceKind = 'phone' | 'tablet' | 'laptop' | 'desktop' | 'other';
export type DeviceStatus = 'active' | 'idle' | 'never' | 'paused';

export type Device = {
  id: number | null;
  managed: boolean;
  name: string;
  kind: DeviceKind;
  mode: 'full' | 'vpn_only' | null;
  status: DeviceStatus;
  ipv4: string;
  lastHandshakeAt: string | null;
  rxBytesTotal: number;
  txBytesTotal: number;
  rxRate: number;
  txRate: number;
};

export type TunnelState = 'running' | 'down' | 'unknown';
export type Range = '24h' | '7d' | '30d';
/** rx is the devices' upload, tx their download (server point of view). */
export type TrafficPoint = { t: string; rx: number; tx: number };
/** 'unlinked': the panel is not connected to the API yet (until phase 4). */
export type LoadState = 'unlinked' | 'loading' | 'empty' | 'error';
