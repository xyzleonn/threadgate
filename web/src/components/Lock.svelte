<script lang="ts">
  import { trafficLine } from '../lib/geometry';
  import type { TunnelState } from '../lib/types';

  // The "Schleuse", seen from above: two gate leaves in a channel.
  let { tunnel, samples }: { tunnel: TunnelState; samples: number[] } = $props();

  const label = {
    running: 'Die Schleuse ist offen: Der Tunnel läuft.',
    down: 'Die Schleuse ist geschlossen: Der Tunnel ist gestört.',
    unknown: 'Der Zustand des Tunnels ist unbekannt.',
  };
  const WIDTH = 960;
  const STEP = $derived(WIDTH / Math.max(1, samples.length - 2));
  // One extra sample starts left of the view, so the line can glide in.
  const line = $derived(trafficLine(samples, WIDTH + STEP, 124, 66));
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

<svg
  class={tunnel}
  viewBox="0 0 960 180"
  preserveAspectRatio="xMidYMid slice"
  role="img"
  aria-label={label[tunnel]}
>
  <defs>
    <linearGradient id="{id}water" x1="0" y1="0" x2="0" y2="1">
      <stop class="top-stop" offset="0" />
      <stop class="bottom-stop" offset="1" />
    </linearGradient>
  </defs>
  <rect class="bed" x="0" y="20" width="960" height="140" />
  <rect class="water" x="0" y="20" width="960" height="140" fill="url(#{id}water)" />
  <path class="wall" d="M0 20H960M0 160H960" />
  {#if tunnel === 'running'}
    <g transform="translate({-STEP} 0)"><g bind:this={flow}><path class="flow" d={line} /></g></g>
  {:else}
    <path class="still" d="M0 90H430" />
  {/if}
  <rect class="leaf upper" x="450" y="20" width="12" height="76" rx="6" />
  <rect class="leaf lower" x="450" y="84" width="12" height="76" rx="6" />
  <circle class="hinge" cx="456" cy="20" r="10" />
  <circle class="hinge" cx="456" cy="160" r="10" />
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 180px;
  }
  @media (min-width: 768px) {
    svg {
      height: 232px;
    }
  }
  .bed {
    fill: var(--sunken);
  }
  .top-stop {
    stop-color: var(--accent);
    stop-opacity: 0.1;
  }
  .bottom-stop {
    stop-color: var(--accent);
    stop-opacity: 0.38;
  }
  /* The water runs in from the left when the gates open. */
  .water {
    transform-box: view-box;
    transform-origin: 0 90px;
    transform: scaleX(0);
    transition: transform 900ms var(--spring);
  }
  .running .water {
    transform: scaleX(1);
    transition-delay: 150ms;
  }
  .wall {
    stroke: var(--line-strong);
    stroke-width: 3;
  }
  .flow {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2.5;
    stroke-linecap: round;
    vector-effect: non-scaling-stroke;
  }
  .still {
    stroke: var(--muted);
    stroke-width: 2;
    stroke-dasharray: 2 6;
  }
  .leaf,
  .hinge {
    fill: var(--text);
    transition:
      fill var(--motion),
      transform 700ms var(--bounce);
  }
  .down .leaf,
  .down .hinge {
    fill: var(--bad);
  }
  .unknown .leaf,
  .unknown .hinge {
    fill: var(--muted);
  }
  .leaf {
    transform-box: view-box;
  }
  /* Closed: the leaves meet as a flat V (mitre), like a real lock. */
  .upper {
    transform-origin: 456px 20px;
    transform: rotate(-23deg);
  }
  .lower {
    transform-origin: 456px 160px;
    transform: rotate(23deg);
  }
  /* Open: the leaves rest against the walls. */
  .running .upper {
    transform: rotate(-90deg);
  }
  .running .lower {
    transform: rotate(90deg);
  }
  .unknown .upper {
    transform: rotate(-52deg);
  }
  .unknown .lower {
    transform: rotate(52deg);
  }
</style>
