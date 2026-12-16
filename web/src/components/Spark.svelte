<script lang="ts">
  import { trafficLine } from '../lib/geometry';

  // A small live line of the total traffic.
  let { samples }: { samples: number[] } = $props();
</script>

<svg viewBox="0 0 200 32" preserveAspectRatio="none" aria-hidden="true">
  <path d={trafficLine(samples, 200, 30, 28)} />
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 32px;
    margin-top: var(--space-1);
  }
  path {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.75;
    stroke-linecap: round;
    vector-effect: non-scaling-stroke;
  }
</style>
