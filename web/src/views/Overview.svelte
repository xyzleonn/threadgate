<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Icon from '../components/Icon.svelte';
  import Lock from '../components/Lock.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import type { LoadState, TunnelState } from '../lib/types';

  // No sample data: without the API the panel claims nothing about the server.
  let { load = 'unlinked' }: { load?: LoadState } = $props();

  const shown = $derived<TunnelState>(
    load === 'error' ? 'down' : load === 'empty' ? 'running' : 'unknown',
  );
  const headline = $derived(
    {
      unlinked: 'Noch keine Live-Daten',
      loading: 'Wird geprüft …',
      empty: 'Tunnel läuft',
      error: 'Tunnel gestört',
    }[load],
  );
</script>

<h1 aria-live="polite">{headline}</h1>
<p class="muted sub">
  {#if load === 'unlinked'}
    Das Panel ist noch nicht mit deinem Server verbunden.
  {:else if load === 'loading'}
    Verbinde mit dem Server.
  {:else if load === 'empty'}
    Noch kein Gerät eingerichtet.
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
{/if}

<section class="panel lock" aria-label="Schleuse">
  <Lock state={shown} samples={[]} />
  <dl>
    <div>
      <dt><Icon name="down" size={16} />Download</dt>
      <dd>{load === 'empty' ? '0 B/s' : '–'}</dd>
    </div>
    <div>
      <dt><Icon name="up" size={16} />Upload</dt>
      <dd>{load === 'empty' ? '0 B/s' : '–'}</dd>
    </div>
  </dl>
</section>

{#if load !== 'error'}
  <section class="block">
    <header><h2>Verlauf</h2></header>
    <div class="panel pad">
      {#if load === 'loading'}
        <Skeleton rows={2} label="Verlauf wird geladen" />
      {:else}
        <EmptyState
          title="Noch kein Traffic"
          text="Sobald Werte vorliegen, siehst du hier den Verlauf."
        />
      {/if}
    </div>
  </section>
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
  .pad {
    padding: var(--space-4);
  }
</style>
