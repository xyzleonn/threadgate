import { describe, expect, it } from 'vitest';
import { formatBytes, formatRate } from './format';

describe('formatBytes', () => {
  it.each([
    [0, '0 B'],
    [999, '999 B'],
    [1000, '1,0 KB'],
    [1530, '1,5 KB'],
    [123_456_789, '123 MB'],
    [4.2e12, '4,2 TB'],
    [9e15, '9.000 TB'],
  ])('%d → %s', (input, expected) => {
    expect(formatBytes(input)).toBe(expected);
  });

  it('rejects nonsense', () => {
    expect(formatBytes(-1)).toBe('–');
    expect(formatBytes(Number.NaN)).toBe('–');
  });
});

describe('formatRate', () => {
  it('appends /s', () => expect(formatRate(2500)).toBe('2,5 KB/s'));
  it('keeps the dash', () => expect(formatRate(-1)).toBe('–'));
});
