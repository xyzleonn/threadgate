<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import DeviceList from '../components/DeviceList.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Icon from '../components/Icon.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import Spark from '../components/Spark.svelte';
  import TrafficChart from '../components/TrafficChart.svelte';
  import { api, messageOf } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { formatRate } from '../lib/format';
  import type { Range, Settings, TrafficPoint, TunnelState } from '../lib/types';

  const status = $derived(app.status);
  const tunnel = $derived.by<TunnelState>(() => {
    if (!status || !app.live) return 'unknown';
    return status.wireguard.up && status.checks.forwarding !== 'fail' ? 'running' : 'down';
  });
  const headline = { running: 'Tunnel läuft', down: 'Tunnel gestört', unknown: 'Wird geprüft …' };
  const pill = { running: 'Online', down: 'Gestört', unknown: 'Unbekannt' };
  const check = { ok: 'in Ordnung', fail: 'gestört', unknown: 'unbekannt' };

  let endpoint = $state('');
  api<Settings>('GET', '/settings').then(
    (s) => (endpoint = s.endpoint),
    () => {}, // the card then shows the port only
  );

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

<div class="head">
  <div>
    <h1 aria-live="polite">{app.live ? headline[tunnel] : 'Keine Verbindung'}</h1>
    <p class="muted">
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
  </div>
  <p class="pill panel {app.live ? tunnel : 'unknown'}">
    <i aria-hidden="true"></i>{pill[app.live ? tunnel : 'unknown']}
  </p>
</div>

{#if !app.live}
  <div class="block">
    <Banner tone="bad" title="Keine Verbindung zu Threadgate">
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

<section class="panel server block" aria-label="Server">
  <div>
    <p class="title">Dein Server</p>
    <p class="muted small">
      {endpoint || (status ? `UDP-Port ${status.wireguard.listenPort}` : '–')}
    </p>
  </div>
  {#if status && app.live}
    <dl>
      <div>
        <dt>Weiterleitung</dt>
        <dd>{check[status.checks.forwarding]}</dd>
      </div>
      <div>
        <dt>DNS</dt>
        <dd>{check[status.checks.dns]}</dd>
      </div>
    </dl>
  {/if}
</section>

<div class="stats">
  <dl class="panel stat">
    <dt><Icon name="down" size={14} />Download</dt>
    <dd>{status && app.live ? formatRate(status.txRate) : '–'}</dd>
  </dl>
  <dl class="panel stat">
    <dt><Icon name="up" size={14} />Upload</dt>
    <dd>{status && app.live ? formatRate(status.rxRate) : '–'}</dd>
  </dl>
  <div class="panel stat wide">
    <p class="muted small">Zusammen, live</p>
    <Spark samples={tunnel === 'running' ? app.samples : []} />
  </div>
</div>

{#if app.devices.length}
  <section class="block">
    <header>
      <h2>Deine Geräte</h2>
      <a href="#/geraete">Verwalten</a>
    </header>
    <DeviceList devices={app.devices} now={new Date()} />
  </section>
{/if}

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

<style>
  .head {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .pill {
    display: flex;
    flex: none;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2) var(--space-4);
    border-radius: var(--pill);
    font-size: var(--text-s);
    font-weight: 600;
  }
  i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--line-strong);
  }
  .running i {
    background: var(--ok);
    box-shadow: 0 0 10px var(--ok);
  }
  .down i {
    background: var(--bad);
  }
  .block {
    margin-top: var(--space-6);
  }
  .server {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    padding: var(--space-4) var(--space-6);
  }
  .title {
    font-weight: 600;
  }
  .small {
    font-size: var(--text-s);
  }
  .server dl {
    display: flex;
    gap: var(--space-6);
  }
  .stats {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: var(--space-3);
    margin-top: var(--space-3);
  }
  .stat {
    padding: var(--space-4);
  }
  .wide {
    grid-column: 1 / -1;
  }
  @media (min-width: 768px) {
    .stats {
      grid-template-columns: 1fr 1fr 1.4fr;
    }
    .wide {
      grid-column: auto;
    }
  }
  dt {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    color: var(--muted);
    font-size: var(--text-s);
  }
  .stat dd {
    font-size: 1.5rem;
    font-weight: 600;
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
