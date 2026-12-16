<script lang="ts">
  import { trafficLine } from '../lib/geometry';
  import type { TunnelState } from '../lib/types';

  // The "Schleuse", seen from above: two gate leaves in a channel.
  let { state, samples }: { state: TunnelState; samples: number[] } = $props();

  const label = {
    running: 'Die Schleuse ist offen: Der Tunnel läuft.',
    down: 'Die Schleuse ist geschlossen: Der Tunnel ist gestört.',
    unknown: 'Der Zustand des Tunnels wird geprüft.',
  };
  const line = $derived(trafficLine(samples, 960, 112, 56));
</script>

<svg
  class={state}
  viewBox="0 0 960 180"
  preserveAspectRatio="xMidYMid slice"
  role="img"
  aria-label={label[state]}
>
  <rect class="water" x="0" y="24" width="960" height="132" />
  <path class="wall" d="M0 24H960M0 156H960" />
  {#if state === 'running'}
    <path class="flow" d={line} />
  {:else}
    <path class="still" d="M0 90H436" />
  {/if}
  <rect class="leaf top" x="452" y="24" width="8" height="72" rx="4" />
  <rect class="leaf bottom" x="452" y="84" width="8" height="72" rx="4" />
  <circle class="hinge" cx="456" cy="24" r="7" />
  <circle class="hinge" cx="456" cy="156" r="7" />
</svg>

<style>
  svg {
    display: block;
    width: 100%;
    height: 148px;
  }
  @media (min-width: 768px) {
    svg {
      height: 180px;
    }
  }
  .water {
    fill: var(--accent-soft);
    transition: fill var(--motion);
  }
  .down .water,
  .unknown .water {
    fill: var(--sunken);
  }
  .wall {
    stroke: var(--line-strong);
    stroke-width: 3;
  }
  .flow {
    fill: none;
    stroke: var(--accent);
    stroke-width: 2;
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
  }
  .down .leaf,
  .down .hinge {
    fill: var(--bad);
  }
  .leaf {
    transform-box: view-box;
    transition: transform var(--motion);
  }
  /* Closed: the leaves meet as a flat V (mitre), like a real lock. */
  .top {
    transform-origin: 456px 24px;
    transform: rotate(-23deg);
  }
  .bottom {
    transform-origin: 456px 156px;
    transform: rotate(23deg);
  }
  /* Open: the leaves rest against the walls. */
  .running .top {
    transform: rotate(-90deg);
  }
  .running .bottom {
    transform: rotate(90deg);
  }
  .unknown .leaf,
  .unknown .hinge {
    fill: var(--muted);
  }
  .unknown .top {
    transform: rotate(-52deg);
  }
  .unknown .bottom {
    transform: rotate(52deg);
  }
</style>
