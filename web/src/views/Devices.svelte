<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import DeviceList from '../components/DeviceList.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import { app } from '../lib/app.svelte';

  const canAdd = $derived(app.status?.endpointConfigured ?? false);
</script>

<header class="page-head">
  <h1>Geräte</h1>
  <Button variant="primary" icon="plus" disabled={!canAdd} onclick={() => (app.adding = true)}>
    Gerät hinzufügen
  </Button>
</header>

{#if app.status && !app.status.endpointConfigured}
  <div class="gap">
    <Banner tone="warn" title="Die Server-Adresse fehlt">
      Trag sie in den Einstellungen ein, dann kannst du Geräte hinzufügen.
      {#snippet action()}<a href="#/einstellungen">Zu den Einstellungen</a>{/snippet}
    </Banner>
  </div>
{/if}
{#if !app.live}
  <div class="gap">
    <Banner tone="bad" title="Keine Verbindung zu Threadgate">
      Die Liste ist nicht aktuell. Prüfe, ob dein VPN verbunden ist.
    </Banner>
  </div>
{/if}

{#if !app.status}
  <div class="panel"><Skeleton rows={4} label="Geräte werden geladen" /></div>
{:else if app.devices.length === 0}
  <div class="panel">
    <EmptyState
      title="Noch keine Geräte"
      text="Füge dein erstes Gerät hinzu. Du bekommst einen QR-Code, den du mit der WireGuard-App scannst."
    />
  </div>
{:else}
  <DeviceList devices={app.devices} now={new Date()} onmore={(d) => (app.selected = d)} />
{/if}

<style>
  .gap {
    margin-bottom: var(--space-4);
  }
  a {
    color: var(--accent);
    font-weight: 600;
  }
</style>
