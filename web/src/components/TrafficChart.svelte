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

<p class="readout">
  <span class="when">{shown ? when(shown.t) : 'Gesamt'}</span>
  <span><i class="key down"></i>Download {formatBytes(down)}</span>
  <span><i class="key up"></i>Upload {formatBytes(up)}</span>
</p>

<svg
  viewBox="0 0 600 {bottom}"
  preserveAspectRatio="none"
  role="img"
  aria-label="Traffic-Verlauf. Die Werte stehen in der Tabelle darunter."
  onpointerleave={() => (active = null)}
>
  {#each points as p, i (p.t)}
    <g class:dim={active !== null && active !== i}>
      <rect
        class="down"
        x={i * slot + 1}
        width={Math.max(1, slot - 2)}
        y={108 - (p.tx / max) * 104}
        height={(p.tx / max) * 104}
      />
      <rect
        class="up"
        x={i * slot + 1}
        width={Math.max(1, slot - 2)}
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

<p class="axis-labels muted">
  <span>{points[0] ? when(points[0].t) : ''}</span>
  <span>{range === '24h' ? 'jetzt' : 'heute'}</span>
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
    margin-bottom: var(--space-3);
    font-size: var(--text-s);
  }
  .when {
    min-width: 3.5rem;
    font-weight: 600;
  }
  .key {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-right: var(--space-1);
    border-radius: 2px;
  }
  i.down {
    background: var(--accent);
  }
  i.up {
    background: var(--line-strong);
  }
  svg {
    display: block;
    width: 100%;
    height: 160px;
  }
  rect.down {
    fill: var(--accent);
  }
  g {
    transform-origin: 0 108px;
    animation: rise 600ms var(--spring) both;
  }
  @keyframes rise {
    from {
      transform: scaleY(0);
    }
  }
  rect.up {
    fill: var(--line-strong);
  }
  .hit {
    fill: transparent;
  }
  .dim rect:not(.hit) {
    opacity: 0.45;
  }
  .axis {
    stroke: var(--line-strong);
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
</style>
