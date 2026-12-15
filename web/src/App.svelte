<script lang="ts">
  import { getHealth, type Health } from './lib/api';

  let health = $state<Health | null>(null);
  let error = $state<string | null>(null);

  $effect(() => {
    const ctrl = new AbortController();
    getHealth(ctrl.signal)
      .then((h) => (health = h))
      .catch((e: unknown) => {
        if (!ctrl.signal.aborted) error = e instanceof Error ? e.message : String(e);
      });
    return () => ctrl.abort();
  });
</script>

<main class="mx-auto max-w-md px-4 py-16">
  <h1 class="text-2xl font-semibold">Schleuse</h1>
  <p class="mt-2 text-sm opacity-70">Grundgerüst – das Panel entsteht ab Phase 3.</p>

  <p class="mt-8" role="status" aria-live="polite">
    {#if error}
      Backend nicht erreichbar: {error}. Läuft <code>make dev</code>?
    {:else if health}
      Backend {health.version}: {health.status === 'ok' ? 'läuft' : 'eingeschränkt'}, WireGuard
      {health.wireguard === 'up' ? 'aktiv' : 'nicht erreichbar'}.
    {:else}
      Verbinde mit dem Backend …
    {/if}
  </p>
</main>
