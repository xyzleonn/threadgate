import { describe, expect, it } from 'vitest';
import { trafficLine } from './geometry';

describe('trafficLine', () => {
  it('draws a flat line without data', () => {
    expect(trafficLine([], 960, 100, 50)).toBe('M0 100H960');
  });
  it('spans the width and stays inside the height', () => {
    const d = trafficLine([0, 1_000_000], 960, 100, 50);
    expect(d.startsWith('M0 100.0')).toBe(true);
    expect(d.endsWith('960.0 50.0')).toBe(true);
  });
  it('keeps idle noise low', () => {
    expect(trafficLine([0, 500], 100, 100, 50).endsWith('100.0 99.5')).toBe(true);
  });
});
