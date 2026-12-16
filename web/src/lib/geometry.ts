export const SAMPLE_COUNT = 48;

/** Appends a live sample; a new series starts flat instead of growing from the left. */
export function pushSample(samples: number[], value: number): number[] {
  if (samples.length === 0) return Array<number>(SAMPLE_COUNT).fill(value);
  return [...samples.slice(1 - SAMPLE_COUNT), value];
}

/** SVG path of the live traffic line. The newest sample is at the right edge. */
export function trafficLine(
  samples: number[],
  width: number,
  base: number,
  height: number,
): string {
  if (samples.length < 2) return `M0 ${base}H${width}`;
  // A floor keeps idle noise from looking like heavy traffic.
  const max = Math.max(...samples, 50_000);
  const step = width / (samples.length - 1);
  const ys = samples.map((s) => base - (Math.max(0, s) / max) * height);
  return ys
    .map((y, i) => {
      if (i === 0) return `M0 ${y.toFixed(1)}`;
      const mid = ((i - 0.5) * step).toFixed(1);
      return `C${mid} ${ys[i - 1]!.toFixed(1)} ${mid} ${y.toFixed(1)} ${(i * step).toFixed(1)} ${y.toFixed(1)}`;
    })
    .join('');
}
