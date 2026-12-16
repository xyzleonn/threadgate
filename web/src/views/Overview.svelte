<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import DeviceList from '../components/DeviceList.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Icon from '../components/Icon.svelte';
  import Lock from '../components/Lock.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import TrafficChart from '../components/TrafficChart.svelte';
  import { formatRate } from '../lib/format';
  import { sampleDevices, sampleRate, sampleTraffic } from '../lib/sample';
  import type { LoadState, Range, TunnelState } from '../lib/types';

  let { load = 'ready', tunnel = 'running' }: { load?: LoadState; tunnel?: TunnelState } = $props();

  const now = new Date();
  const devices = sampleDevices(now);
  const active = devices.filter((d) => d.status === 'active');

  let range = $state<Range>('24h');
  const points = $derived(sampleTraffic(range, now));

  let tick = $state(60);
  const samples = $derived(Array.from({ length: 48 }, (_, i) => sampleRate(tick - 47 + i)));
  $effect(() => {
    const timer = setInterval(() => tick++, 2000);
    return () => clearInterval(timer);
  });
  const down = $derived(samples.at(-1) ?? 0);

  const shown = $derived<TunnelState>(
    load === 'loading' ? 'unknown' : load === 'error' ? 'down' : tunnel,
  );
  const headline = { running: 'Tunnel läuft', down: 'Tunnel gestört', unknown: 'Wird geprüft …' };
</script>

<h1 aria-live="polite">{headline[shown]}</h1>
<p class="muted sub">
  {#if load === 'loading'}
    Verbinde mit dem Server.
  {:else if shown === 'running'}
    {load === 'empty'
      ? 'Noch kein Gerät eingerichtet.'
      : `${active.length} von ${devices.length} Geräten aktiv.`}
  {:else}
    Bestehende Verbindungen können betroffen sein.
  {/if}
</p>

{#if load === 'error'}
  <div class="block">
    <Banner tone="bad" title="Keine Verbindung zu Schleuse">
      Prüfe, ob dein VPN verbunden ist, und lade die Seite neu.
      {#snippet action()}<Button>Neu laden</Button>{/snippet}
    </Banner>
  </div>
{:else if shown === 'down'}
  <div class="block">
    <Banner tone="bad" title="WireGuard antwortet nicht">
      Melde dich per SSH an und prüfe <code>systemctl status wg-quick@wg0</code>.
    </Banner>
  </div>
{/if}

<section class="panel lock" aria-label="Schleuse">
  <Lock state={shown} samples={load === 'empty' ? [] : samples} />
  <dl>
    <div>
      <dt><Icon name="down" size={16} />Download</dt>
      <dd>{shown === 'running' ? formatRate(load === 'empty' ? 0 : down) : '–'}</dd>
    </div>
    <div>
      <dt><Icon name="up" size={16} />Upload</dt>
      <dd>{shown === 'running' ? formatRate(load === 'empty' ? 0 : down / 14) : '–'}</dd>
    </div>
  </dl>
</section>

{#if load !== 'error'}
  <section class="block">
    <header>
      <h2>Verlauf</h2>
      <Segmented
        label="Zeitraum"
        bind:value={range}
        options={[
          { value: '24h', label: '24 Std.' },
          { value: '7d', label: '7 Tage' },
          { value: '30d', label: '30 Tage' },
        ]}
      />
    </header>
    <div class="panel pad">
      {#if load === 'loading'}
        <Skeleton rows={2} label="Verlauf wird geladen" />
      {:else if load === 'empty'}
        <EmptyState
          title="Noch kein Traffic"
          text="Sobald ein Gerät verbunden ist, siehst du hier den Verlauf."
        />
      {:else}
        <TrafficChart {points} {range} />
      {/if}
    </div>
  </section>

  {#if load === 'ready' && active.length}
    <section class="block">
      <header>
        <h2>Gerade aktiv</h2>
        <a href="#/geraete">Alle Geräte</a>
      </header>
      <DeviceList devices={active} {now} />
    </section>
  {/if}
{/if}

<style>
  .sub {
    margin-top: var(--space-1);
  }
  .block {
    margin-top: var(--space-8);
  }
  .lock {
    margin-top: var(--space-6);
    overflow: hidden;
  }
  .lock :global(svg[role='img']) {
    border-bottom: 1px solid var(--line);
  }
  dl {
    display: grid;
    grid-template-columns: 1fr 1fr;
    padding: var(--space-3) var(--space-4);
  }
  dt {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--muted);
    font-size: var(--text-s);
  }
  dd {
    font-size: var(--text-l);
    font-weight: 600;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    min-height: var(--touch);
    margin-bottom: var(--space-3);
  }
  a {
    display: inline-flex;
    align-items: center;
    min-height: var(--touch);
    color: var(--accent);
  }
  .pad {
    padding: var(--space-4);
  }
  code {
    font-size: 0.9em;
  }
</style>
