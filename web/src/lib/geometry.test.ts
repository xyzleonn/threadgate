import { describe, expect, it } from 'vitest';
import { pushSample, SAMPLE_COUNT, trafficLine } from './geometry';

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

describe('pushSample', () => {
  it('starts at zero and then keeps a fixed window', () => {
    const first = pushSample([], 5);
    expect(first).toHaveLength(SAMPLE_COUNT);
    expect(first.at(0)).toBe(0);
    expect(first.at(-1)).toBe(5);
    const next = pushSample(first, 9);
    expect(next).toHaveLength(SAMPLE_COUNT);
    expect(next.at(-1)).toBe(9);
  });
});
