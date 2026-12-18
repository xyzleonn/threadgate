<script lang="ts">
  import { formatBytes } from '../lib/format';
  import type { Range, TrafficPoint } from '../lib/types';

  // Mirrored bars on one scale: download above the axis, upload below.
  // Position carries the identity, colour only supports it.
  let { points, range }: { points: TrafficPoint[]; range: Range } = $props();

  let active = $state<number | null>(null);
  const max = $derived(Math.max(1, ...points.map((p) => Math.max(p.tx, p.rx))));
  const slot = $derived(600 / Math.max(1, points.length));
  // Same scale on both sides; the lower half is only as tall as it needs to be.
  const bottom = $derived(
    112 + Math.max(16, (Math.max(0, ...points.map((p) => p.rx)) / max) * 104),
  );
  const sum = (key: 'rx' | 'tx') => points.reduce((a, p) => a + p[key], 0);

  function when(iso: string): string {
    return new Date(iso).toLocaleString(
      'de-DE',
      range === '24h'
        ? { hour: '2-digit', minute: '2-digit' }
        : { day: '2-digit', month: '2-digit' },
    );
  }
  const shown = $derived(active === null ? null : points[active]);
  const down = $derived(shown ? shown.tx : sum('tx'));
  const up = $derived(shown ? shown.rx : sum('rx'));
</script>

<svg
  viewBox="0 0 600 {bottom}"
  preserveAspectRatio="none"
  role="img"
  aria-label="Traffic-Verlauf. Die Werte stehen in der Tabelle darunter."
  onpointerleave={() => (active = null)}
>
  <path class="gridline" d="M0 10h600 M0 58h600" />
  {#each points as p, i (p.t)}
    <g class:dim={active !== null && active !== i}>
      <rect
        class="down"
        x={i * slot + 1}
        width={Math.max(1, slot - 2)}
        rx={Math.min(3, slot / 2)}
        y={108 - (p.tx / max) * 104}
        height={(p.tx / max) * 104}
      />
      <rect
        class="up"
        x={i * slot + 1}
        width={Math.max(1, slot - 2)}
        rx={Math.min(3, slot / 2)}
        y="110"
        height={(p.rx / max) * 104}
      />
      <rect
        class="hit"
        role="presentation"
        x={i * slot}
        width={slot}
        y="0"
        height={bottom}
        onpointerenter={() => (active = i)}
      />
    </g>
  {/each}
  <path class="axis" d="M0 109H600" />
</svg>

<div class="axis-labels muted">
  {#each [0, 0.25, 0.5, 0.75, 1] as fraction (fraction)}
    {@const point = points[Math.round((points.length - 1) * fraction)]}
    {#if point && (points.length >= 5 || fraction === 0 || fraction === 1)}<span>
        {when(point.t)}
      </span>{/if}
  {/each}
</div>
<p class="readout">
  <span class="down"><span class="sr-only">Download</span>↓ {formatBytes(down)}</span>
  <span class="up"><span class="sr-only">Upload</span>↑ {formatBytes(up)}</span>
  <span class="muted">{shown ? when(shown.t) : 'Gesamt'}</span>
</p>

<details>
  <summary>Als Tabelle anzeigen</summary>
  <table>
    <thead><tr><th>Zeit</th><th>Download</th><th>Upload</th></tr></thead>
    <tbody>
      {#each points as p (p.t)}
        <tr><td>{when(p.t)}</td><td>{formatBytes(p.tx)}</td><td>{formatBytes(p.rx)}</td></tr>
      {/each}
    </tbody>
  </table>
</details>

<style>
  .readout {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1) var(--space-4);
    margin-top: 14px;
    font-size: var(--text-s);
  }
  span.down {
    color: var(--accent);
  }
  span.up {
    color: var(--upload);
  }
  .gridline {
    stroke: var(--line);
    stroke-dasharray: 4 4;
  }
  svg {
    display: block;
    width: 100%;
    height: clamp(86px, 14vw, 150px);
  }
  rect.down {
    fill: var(--accent);
  }
  g {
    transform-origin: 0 108px;
    animation: rise 260ms var(--spring) both;
  }
  @keyframes rise {
    from {
      transform: scaleY(0);
    }
  }
  rect.up {
    fill: var(--upload);
  }
  .hit {
    fill: transparent;
  }
  .dim rect:not(.hit) {
    opacity: 0.45;
  }
  .axis {
    stroke: var(--line);
    stroke-width: 1;
    vector-effect: non-scaling-stroke;
  }
  .axis-labels {
    display: flex;
    justify-content: space-between;
    font-size: var(--text-s);
  }
  summary {
    min-height: var(--touch);
    display: flex;
    align-items: center;
    cursor: pointer;
    color: var(--accent);
    font-size: var(--text-s);
  }
  table {
    width: 100%;
    font-size: var(--text-s);
    text-align: right;
  }
  th:first-child,
  td:first-child {
    text-align: left;
  }
  td,
  th {
    padding: var(--space-1) 0;
    border-top: 1px solid var(--line);
  }
  @media (max-width: 600px) {
    .axis-labels {
      font-size: 0.6875rem;
    }
  }
</style>
