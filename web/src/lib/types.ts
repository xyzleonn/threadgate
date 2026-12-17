// Mirrors docs/api.md.
export type DeviceKind = 'phone' | 'tablet' | 'laptop' | 'desktop' | 'other';
export type DeviceStatus = 'active' | 'idle' | 'never' | 'paused';
export type Mode = 'full' | 'vpn_only';

export type Device = {
  id: number | null;
  managed: boolean;
  name: string;
  kind: DeviceKind;
  mode: Mode | null;
  status: DeviceStatus;
  ipv4: string;
  lastHandshakeAt: string | null;
  rxBytesTotal: number;
  txBytesTotal: number;
  rxRate: number;
  txRate: number;
};

export type Status = {
  version: string;
  wireguard: { up: boolean; interface: string; listenPort: number; publicKey?: string };
  checks: { forwarding: Check; dns: Check };
  devices: { active: number; total: number };
  rxRate: number;
  txRate: number;
  endpointConfigured: boolean;
};
export type Check = 'ok' | 'fail' | 'unknown';
export type Setup = { config: string; filename: string; qrSvg: string };
export type Theme = 'system' | 'light' | 'dark';
export type Settings = {
  endpoint: string;
  dns: string[];
  mtu: number;
  theme: Theme;
  version: string;
  network: { ipv4: string; ipv6: string };
};

export type Blocker = {
  installed: boolean;
  count: number;
  updatedAt: string | null;
  pending: boolean;
  failed: boolean;
  pausedUntil: string | null;
  allow: string[];
  lists: { id: string; name: string; enabled: boolean }[];
};
export type BlockerCheck = {
  domain: string;
  blocked: boolean;
  rule?: string;
  lists: string[];
  allowed: boolean;
};
export type TunnelState = 'running' | 'down' | 'unknown';
export type Range = '24h' | '7d' | '30d';
/** rx is the devices' upload, tx their download (server point of view). */
export type TrafficPoint = { t: string; rx: number; tx: number };
