<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import DeviceList from '../components/DeviceList.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import Toast from '../components/Toast.svelte';
  import { sampleDevices } from '../lib/sample';
  import type { LoadState } from '../lib/types';

  let { load = 'ready' }: { load?: LoadState } = $props();

  const now = new Date();
  const devices = sampleDevices(now);
  let notice = $state('');
  const later = () => {
    notice = 'Das folgt in Phase 4.';
    setTimeout(() => (notice = ''), 2500);
  };
</script>

<header>
  <h1>Geräte</h1>
  <Button variant="primary" icon="plus" onclick={later}>Gerät hinzufügen</Button>
</header>

{#if load === 'loading'}
  <div class="panel"><Skeleton rows={4} label="Geräte werden geladen" /></div>
{:else if load === 'error'}
  <Banner tone="bad" title="Die Geräteliste konnte nicht geladen werden">
    Prüfe deine VPN-Verbindung und versuch es noch einmal.
    {#snippet action()}<Button>Erneut versuchen</Button>{/snippet}
  </Banner>
{:else if load === 'empty'}
  <div class="panel">
    <EmptyState
      title="Noch keine Geräte"
      text="Füge dein erstes Gerät hinzu. Du bekommst einen QR-Code, den du mit der WireGuard-App scannst."
    >
      {#snippet action()}<Button variant="primary" icon="plus" onclick={later}>
          Gerät hinzufügen
        </Button>{/snippet}
    </EmptyState>
  </div>
{:else}
  <DeviceList {devices} {now} onmore={later} />
{/if}

<div class="toast">
  {#if notice}<Toast message={notice} />{/if}
</div>

<style>
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    margin-bottom: var(--space-6);
  }
  .toast {
    position: fixed;
    bottom: 88px;
    left: 50%;
    transform: translateX(-50%);
    white-space: nowrap;
  }
</style>
