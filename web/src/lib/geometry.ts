/** SVG path of the live traffic line. Newest sample is at the right edge. */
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
