<script lang="ts">
  import { trafficLine } from '../lib/geometry';
  import type { TunnelState } from '../lib/types';

  // The "Schleuse": two panes of glass slide apart while the tunnel runs.
  let { tunnel, samples }: { tunnel: TunnelState; samples: number[] } = $props();

  const label = {
    running: 'Die Schleuse ist offen: Der Tunnel läuft.',
    down: 'Die Schleuse ist geschlossen: Der Tunnel ist gestört.',
    unknown: 'Der Zustand des Tunnels ist unbekannt.',
  };
  const WIDTH = 960;
  const STEP = $derived(WIDTH / Math.max(1, samples.length - 2));
  // One extra sample starts left of the view, so the line can glide in.
  const line = $derived(trafficLine(samples, WIDTH + STEP, 172, 128));
  const area = $derived(`${line}V200H0Z`);
  const id = $props.id();

  let flow: SVGGElement | undefined = $state();
  $effect(() => {
    if (!flow || samples.length === 0) return;
    if (matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    // Web Animations instead of inline styles, which the CSP forbids.
    flow.animate([{ translate: `${STEP}px 0` }, { translate: '0 0' }], {
      duration: 2000,
      easing: 'linear',
    });
  });
</script>

<div class="channel {tunnel}" role="img" aria-label={label[tunnel]}>
  <svg viewBox="0 0 960 200" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient id="{id}fill" x1="0" y1="0" x2="0" y2="1">
        <stop class="top-stop" offset="0" />
        <stop class="bottom-stop" offset="1" />
      </linearGradient>
    </defs>
    {#if tunnel === 'running'}
      <g transform="translate({-STEP} 0)">
        <g bind:this={flow}>
          <path fill="url(#{id}fill)" d={area} />
          <path class="flow" d={line} />
        </g>
      </g>
    {/if}
  </svg>
  <span class="pane left"></span>
  <span class="pane right"></span>
</div>

<style>
  .channel {
    position: relative;
    height: 150px;
    overflow: hidden;
  }
  @media (min-width: 768px) {
    .channel {
      height: 200px;
    }
  }
  svg {
    display: block;
    width: 100%;
    height: 100%;
  }
  .top-stop {
    stop-color: var(--accent);
    stop-opacity: 0.28;
  }
  .bottom-stop {
    stop-color: var(--accent);
    stop-opacity: 0;
  }
  .flow {
    fill: none;
    stroke: var(--accent);
    stroke-width: 1.75;
    stroke-linecap: round;
    vector-effect: non-scaling-stroke;
  }
  .pane {
    position: absolute;
    top: var(--space-3);
    bottom: var(--space-3);
    width: calc(50% - var(--space-3));
    border-radius: var(--radius-m);
    background: linear-gradient(160deg, var(--shine), var(--glass) 42%, var(--sunken));
    backdrop-filter: blur(14px) saturate(160%);
    box-shadow:
      inset 0 0 0 1px var(--rim),
      var(--shadow);
    transition:
      width 1100ms var(--spring),
      box-shadow var(--motion);
  }
  .left {
    left: var(--space-3);
  }
  .right {
    right: var(--space-3);
  }
  /* Open: each pane has drawn back to a slim bar at its wall. */
  .running .pane {
    width: 5px;
    border-radius: var(--pill);
  }
  .unknown .pane {
    width: 32%;
  }
  .down .pane {
    box-shadow:
      inset 0 0 0 1px var(--bad),
      var(--shadow);
  }
</style>
