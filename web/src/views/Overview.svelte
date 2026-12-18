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

<section class="hero {tunnel}" aria-label="Server">
  <svg class="waves" viewBox="0 0 750 220" preserveAspectRatio="none" aria-hidden="true">
    <defs>
      <linearGradient id="thread">
        <stop stop-color="#6acfff" stop-opacity="0" /><stop offset=".6" stop-color="#90d5ff" /><stop
          offset="1"
          stop-color="#8fffe7"
        />
      </linearGradient>
    </defs>
    {#each Array(35).keys() as i (i)}
      <path
        d={`M0 ${100 + i * 4} C240 ${260 - i * 5} 300 ${-80 + i * 11} 485 ${110 + i * 0.55} S670 ${-30 + i * 5} 770 ${40 + i * 4}`}
        stroke="url(#thread)"
        opacity={0.28 + (0.5 * i) / 35}
        stroke-width="1.25"
        fill="none"
      />
    {/each}
    <rect
      x="440"
      y="34"
      width="116"
      height="152"
      rx="33"
      stroke="#a9ddff"
      fill="#ffffff0b"
      stroke-width="2"
    />
  </svg>
  <p class="endpoint">
    <i></i>
    <span>
      WireGuard · {endpoint || (status ? `UDP-Port ${status.wireguard.listenPort}` : 'Server')}
    </span>
  </p>
  <h1 aria-live="polite">{app.live ? headline[tunnel] : 'Keine Verbindung'}</h1>
  <div class="checks">
    {#if status && app.live}
      {#each ['forwarding', 'dns'] as key (key)}
        {@const result = key === 'dns' ? status.checks.dns : status.checks.forwarding}
        <span class:ok={result === 'ok'}>
          {#if result !== 'unknown'}<Icon
              name={result === 'ok' ? 'check' : 'warning'}
              size={16}
            />{/if}
          {key === 'dns' ? 'DNS' : 'Weiterleitung'}
          {key === 'forwarding' && result === 'ok' ? 'aktiv' : check[result]}
        </span>
      {/each}
    {:else}{app.live ? 'Verbinde mit dem Server.' : 'Stand unbekannt.'}{/if}
  </div>
</section>
{#if !app.live}
  <div class="block">
    <Banner tone="bad" title="Keine Verbindung zu Threadgate">
      Die Werte sind nicht aktuell. Prüfe, ob dein VPN verbunden ist.
    </Banner>
  </div>
{/if}
{#if app.live && status && !status.wireguard.up}
  <div class="block">
    <Banner tone="bad" title="WireGuard antwortet nicht">
      Melde dich per SSH an und prüfe <code>systemctl status wg-quick@wg0</code>.
    </Banner>
  </div>
{/if}
{#if app.live && status?.checks.forwarding === 'fail'}
  <div class="block">
    <Banner tone="bad" title="Weiterleitung ist aus">
      Geräte erreichen das Internet nicht. Prüfe <code>sysctl net.ipv4.ip_forward</code>.
    </Banner>
  </div>
{/if}
{#if app.live && status?.checks.dns === 'fail'}
  <div class="block">
    <Banner tone="warn" title="DNS antwortet nicht">
      Geräte verbinden sich, können aber keine Seiten öffnen. Prüfe den Dienst <code>unbound</code>.
    </Banner>
  </div>
{/if}

<div class="columns">
  <section class="panel">
    <header>
      <h2>Datenverkehr</h2>
      {#if status && app.live}<span class="live muted"><i></i>Live</span>{/if}
    </header>
    <dl>
      {#each ['Download', 'Upload'] as label, i (label)}
        {@const rate =
          status && app.live ? formatRate(i ? status.rxRate : status.txRate).split(' ') : ['–']}
        <div>
          <dt class:upload={i === 1}><Icon name={i ? 'up' : 'down'} size={16} />{label}</dt>
          <dd>{rate[0]} <small>{rate[1] ?? ''}</small></dd>
        </div>
      {/each}
      {#if tunnel === 'running'}<div class="spark" title="Download und Upload zusammen">
          <Spark samples={app.samples} />
        </div>{/if}
    </dl>

    <header class="history">
      <h3>Verlauf</h3>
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
    <div class="chart">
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

  <section class="panel">
    <header>
      <h2>Deine Geräte</h2>
      <a href="#/geraete">Verwalten ›</a>
    </header>
    {#if !app.live}<p class="muted">Gerätestatus unbekannt.</p>
    {:else if !status}<Skeleton rows={2} label="Geräte werden geladen" />
    {:else if !app.devices.length}<EmptyState
        title="Noch keine Geräte"
        text="Unter „Verwalten“ kannst du dein erstes Gerät hinzufügen."
      />
    {:else}
      <p class="muted">{status.devices.active} von {status.devices.total} aktiv</p>
      <DeviceList devices={app.devices} now={new Date()} />
    {/if}
  </section>
</div>

<style>
  .hero {
    position: relative;
    overflow: hidden;
    border-radius: var(--radius-l);
    padding: 36px 40px;
    color: white;
    background: linear-gradient(112deg, #0d213f, #103571 62%, #1856ac);
  }
  .hero.down {
    background: linear-gradient(112deg, #381321, #832941);
  }
  .hero.unknown {
    background: #324259;
  }
  .waves {
    position: absolute;
    right: 0;
    top: 0;
    width: 67%;
    height: 100%;
    pointer-events: none;
  }
  .running .waves {
    animation: enter 260ms ease-out;
  }
  @keyframes enter {
    from {
      opacity: 0;
      transform: translateX(12px);
    }
  }
  .hero:not(.running) .waves {
    opacity: 0.18;
  }
  .endpoint,
  .checks,
  .checks span,
  dt,
  .live,
  header,
  dl,
  a {
    display: flex;
    align-items: center;
  }
  .endpoint,
  h1,
  .checks {
    position: relative;
  }
  .endpoint {
    color: #c3dafb;
    gap: 12px;
    overflow-wrap: anywhere;
    max-width: 60%;
    font-size: 0.875rem;
  }
  i {
    display: inline-block;
    width: 8px;
    height: 8px;
    flex: none;
    border-radius: 50%;
    background: #24c891;
  }
  .endpoint i {
    background: #60e9bb;
    box-shadow: 0 0 0 5px #5feabe22;
    margin-left: 4px;
  }
  .hero:not(.running) i {
    background: white;
    box-shadow: none;
  }
  h1 {
    font-size: clamp(1.8125rem, 4vw, 2.875rem);
    letter-spacing: -0.035em;
    margin: 12px 0 23px;
    font-weight: 700;
  }
  .checks {
    flex-wrap: wrap;
    gap: 8px 24px;
    font-size: 0.875rem;
    font-weight: 550;
  }
  .checks span {
    gap: 6px;
  }
  .ok :global(svg) {
    color: #68efc1;
  }
  .block {
    margin-top: 16px;
  }
  .columns {
    display: grid;
    grid-template-columns: minmax(0, 1.55fr) minmax(355px, 1fr);
    align-items: stretch;
    gap: 22px;
    margin-top: 22px;
  }
  .panel {
    padding: 24px 28px 16px;
    min-width: 0;
  }
  header {
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 6px;
    min-height: 44px;
  }
  h2 {
    font-size: 1.25rem;
    font-weight: 700;
    letter-spacing: -0.03em;
  }
  a {
    min-height: 44px;
    color: var(--accent);
    font-size: 0.875rem;
    font-weight: 550;
  }
  a:hover {
    text-decoration: underline;
  }
  .live {
    gap: 7px;
    font-size: var(--text-s);
  }
  dl {
    gap: clamp(24px, 4vw, 55px);
    margin: 16px 0 24px;
    flex-wrap: wrap;
  }
  dt {
    color: var(--accent);
    font-size: 0.875rem;
    font-weight: 550;
  }
  .upload {
    color: var(--upload);
  }
  dd {
    font-size: 2rem;
    font-weight: 700;
    letter-spacing: -0.03em;
    line-height: 1.25;
  }
  small {
    font-size: 1rem;
    font-weight: 500;
    letter-spacing: 0;
    color: var(--muted);
  }
  .spark {
    flex: 1;
    min-width: 0;
  }
  .history {
    border-top: 1px solid var(--line);
    padding-top: 14px;
    font-size: var(--text-s);
  }
  h3 {
    font-size: 0.9375rem;
    font-weight: 600;
  }
  .chart {
    margin-top: 10px;
  }
  @media (max-width: 939px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
      gap: 14px;
      margin-top: 14px;
    }
  }
  @media (max-width: 600px) {
    .hero {
      padding: 24px 20px 20px;
    }
    .waves {
      width: 340px;
      height: 100px;
      right: -65px;
      top: 28px;
      mask-image: linear-gradient(to right, transparent 48%, black 85%);
      opacity: 0.32;
    }
    .endpoint {
      max-width: none;
      font-size: 0.8125rem;
    }
    .checks {
      flex-direction: column;
      align-items: flex-start;
      gap: 8px;
      padding-top: 12px;
      border-top: 1px solid rgb(255 255 255 / 0.2);
      font-size: 0.8125rem;
    }
    h1 {
      margin: 12px 0 16px;
      font-size: clamp(1.75rem, 8vw, 2.25rem);
      overflow-wrap: anywhere;
    }
    .panel {
      padding: 10px 18px 8px;
    }
    h2 {
      font-size: 1.0625rem;
    }
    dl {
      margin: 8px 0 16px;
      gap: 8px 0;
    }
    dl div:not(.spark) {
      min-width: 50%;
    }
    .spark {
      display: none;
    }
    dd {
      font-size: 1.5625rem;
    }
    small {
      font-size: 0.875rem;
    }
    .history {
      padding-top: 8px;
      font-size: 0.75rem;
    }
    .chart {
      margin-top: 6px;
    }
  }
</style>
