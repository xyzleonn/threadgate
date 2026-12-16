import { describe, expect, it } from 'vitest';
import { formatAgo, statusText } from './format';

const now = new Date('2026-12-16T12:00:00Z');

describe('formatAgo', () => {
  it('picks a fitting unit', () => {
    expect(formatAgo('2026-12-16T11:59:30Z', now)).toBe('gerade eben');
    expect(formatAgo('2026-12-16T11:55:00Z', now)).toBe('vor 5 Minuten');
    expect(formatAgo('2026-12-16T09:00:00Z', now)).toBe('vor 3 Stunden');
    expect(formatAgo('2026-12-14T12:00:00Z', now)).toBe('vor 2 Tagen');
  });
});

describe('statusText', () => {
  it('does not claim more than the data says', () => {
    expect(statusText('active', '2026-12-16T11:59:00Z', now)).toBe('Aktiv');
    expect(statusText('idle', '2026-12-16T11:00:00Z', now)).toBe('Zuletzt aktiv vor 1 Stunde');
    expect(statusText('never', null, now)).toBe('Noch nie verbunden');
    expect(statusText('paused', '2026-12-16T11:59:00Z', now)).toBe('Pausiert');
  });
});
