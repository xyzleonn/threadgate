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
  import { api, messageOf } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { formatRate } from '../lib/format';
  import type { Range, TrafficPoint, TunnelState } from '../lib/types';

  const status = $derived(app.status);
  const tunnel = $derived.by<TunnelState>(() => {
    if (!status || !app.live) return 'unknown';
    return status.wireguard.up && status.checks.forwarding !== 'fail' ? 'running' : 'down';
  });
  const headline = { running: 'Tunnel läuft', down: 'Tunnel gestört', unknown: 'Wird geprüft …' };
  const active = $derived(app.devices.filter((d) => d.status === 'active'));

  let range = $state<Range>('24h');
  let points = $state<TrafficPoint[] | null>(null);
  let chartError = $state('');
  let attempt = $state(0);
  $effect(() => {
    const r = range;
    void attempt;
    let stale = false;
    const load = () =>
      api<{ points: TrafficPoint[] }>('GET', `/stats/traffic?range=${r}`).then(
        (res) => !stale && ((points = res.points), (chartError = '')),
        (e: unknown) => !stale && (chartError = messageOf(e)),
      );
    points = null;
    load();
    const timer = setInterval(load, 30_000);
    return () => ((stale = true), clearInterval(timer));
  });
  const hasTraffic = $derived(!!points?.some((p) => p.rx || p.tx));
</script>

<h1 aria-live="polite">{app.live ? headline[tunnel] : 'Keine Verbindung'}</h1>
<p class="muted sub">
  {#if !app.live}
    Stand unbekannt.
  {:else if !status}
    Verbinde mit dem Server.
  {:else if status.devices.total === 0}
    Noch kein Gerät eingerichtet.
  {:else}
    {status.devices.active} von {status.devices.total}
    {status.devices.total === 1 ? 'Gerät' : 'Geräten'} aktiv.
  {/if}
</p>

{#if !app.live}
  <div class="block">
    <Banner tone="bad" title="Keine Verbindung zu Schleuse">
      Die Werte sind nicht aktuell. Prüfe, ob dein VPN verbunden ist.
    </Banner>
  </div>
{/if}
{#if status && !status.wireguard.up}
  <div class="block">
    <Banner tone="bad" title="WireGuard antwortet nicht">
      Melde dich per SSH an und prüfe <code>systemctl status wg-quick@wg0</code>.
    </Banner>
  </div>
{/if}
{#if status?.checks.forwarding === 'fail'}
  <div class="block">
    <Banner tone="bad" title="Weiterleitung ist aus">
      Geräte erreichen das Internet nicht. Prüfe <code>sysctl net.ipv4.ip_forward</code>.
    </Banner>
  </div>
{/if}
{#if status?.checks.dns === 'fail'}
  <div class="block">
    <Banner tone="warn" title="DNS antwortet nicht">
      Geräte verbinden sich, können aber keine Seiten öffnen. Prüfe den Dienst <code>unbound</code>.
    </Banner>
  </div>
{/if}

<section class="panel lock" aria-label="Schleuse">
  <dl>
    <div>
      <dt><Icon name="down" size={14} />Download</dt>
      <dd>{status && app.live ? formatRate(status.txRate) : '–'}</dd>
    </div>
    <div>
      <dt><Icon name="up" size={14} />Upload</dt>
      <dd>{status && app.live ? formatRate(status.rxRate) : '–'}</dd>
    </div>
  </dl>
  <Lock {tunnel} samples={tunnel === 'running' ? app.samples : []} />
</section>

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
    {#if chartError}
      <Banner tone="bad" title="Der Verlauf konnte nicht geladen werden">
        {chartError}
        {#snippet action()}<Button onclick={() => attempt++}>Erneut versuchen</Button>{/snippet}
      </Banner>
    {:else if !points}
      <Skeleton rows={2} label="Verlauf wird geladen" />
    {:else if !hasTraffic}
      <EmptyState
        title="Noch kein Traffic"
        text="Sobald ein Gerät Daten überträgt, siehst du hier den Verlauf."
      />
    {:else}
      <TrafficChart {points} {range} />
    {/if}
  </div>
</section>

{#if active.length}
  <section class="block">
    <header>
      <h2>Gerade aktiv</h2>
      <a href="#/geraete">Alle Geräte</a>
    </header>
    <DeviceList devices={active} now={new Date()} />
  </section>
{/if}

<style>
  .sub {
    margin-top: var(--space-2);
  }
  .block {
    margin-top: var(--space-8);
  }
  .lock {
    margin-top: var(--space-6);
    overflow: hidden;
  }
  dl {
    display: grid;
    grid-template-columns: 1fr 1fr;
    padding: var(--space-6) var(--space-6) var(--space-2);
  }
  dt {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--muted);
    font-size: var(--text-s);
  }
  dd {
    font-size: 2rem;
    font-weight: 300;
    letter-spacing: -0.02em;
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
    font-weight: 600;
  }
  .pad {
    padding: var(--space-4);
  }
  code {
    font-size: 0.9em;
  }
</style>
