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
