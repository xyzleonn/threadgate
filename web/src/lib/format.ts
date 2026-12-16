import type { DeviceStatus } from './types';

const units = ['B', 'KB', 'MB', 'GB', 'TB'] as const;

/** Formats a byte count for the UI, German locale, base 1000 like macOS. */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '–';
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit++;
  }
  const digits = unit === 0 || value >= 100 ? 0 : 1;
  return `${value.toLocaleString('de-DE', { minimumFractionDigits: digits, maximumFractionDigits: digits })} ${units[unit]}`;
}

/** Formats a transfer rate in bytes per second. */
export function formatRate(bytesPerSecond: number): string {
  const b = formatBytes(bytesPerSecond);
  return b === '–' ? b : `${b}/s`;
}

/** "vor 5 Minuten" style age of a timestamp. */
export function formatAgo(iso: string, now: Date): string {
  const seconds = Math.max(0, Math.floor((now.getTime() - new Date(iso).getTime()) / 1000));
  if (seconds < 60) return 'gerade eben';
  const rtf = new Intl.RelativeTimeFormat('de-DE', { numeric: 'always' });
  if (seconds < 3600) return rtf.format(-Math.floor(seconds / 60), 'minute');
  if (seconds < 86400) return rtf.format(-Math.floor(seconds / 3600), 'hour');
  return rtf.format(-Math.floor(seconds / 86400), 'day');
}

/** Says no more than the handshake data supports. */
export function statusText(
  status: DeviceStatus,
  lastHandshakeAt: string | null,
  now: Date,
): string {
  if (status === 'paused') return 'Pausiert';
  if (status === 'never' || !lastHandshakeAt) return 'Noch nie verbunden';
  if (status === 'active') return 'Aktiv';
  return `Zuletzt aktiv ${formatAgo(lastHandshakeAt, now)}`;
}
