<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Lock from '../components/Lock.svelte';
  import Segmented from '../components/Segmented.svelte';
  import TextField from '../components/TextField.svelte';
  import Toast from '../components/Toast.svelte';
  import type { LoadState, TunnelState } from '../lib/types';
  import Devices from './Devices.svelte';
  import Overview from './Overview.svelte';

  // Abstract wave that only demonstrates the line, not real traffic.
  const samples = Array.from({ length: 48 }, (_, i) => 1e6 + Math.sin(i / 3) * 6e5);
  const locks: [TunnelState, string][] = [
    ['running', 'Offen: Tunnel läuft'],
    ['down', 'Geschlossen: gestört'],
    ['unknown', 'Wird geprüft'],
  ];

  let theme = $state<'system' | 'light' | 'dark'>('system');
  $effect(() => {
    if (theme === 'system') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = theme;
  });

  let view = $state<'loading' | 'empty' | 'error'>('loading');
  const load = $derived<LoadState>(view);
  let dialog = $state(false);
</script>

<h1>Vorschau</h1>
<p class="muted">Alle Bausteine und Zustände an einem Ort.</p>

<section>
  <h2>Darstellung</h2>
  <Segmented
    label="Darstellung"
    bind:value={theme}
    options={[
      { value: 'system', label: 'System' },
      { value: 'light', label: 'Hell' },
      { value: 'dark', label: 'Dunkel' },
    ]}
  />
</section>

<section>
  <h2>Schleuse</h2>
  {#each locks as [state, text] (state)}
    <figure>
      <div class="panel clip"><Lock {state} {samples} /></div>
      <figcaption class="muted">{text}</figcaption>
    </figure>
  {/each}
</section>

<section>
  <h2>Buttons</h2>
  <div class="row">
    <Button variant="primary" icon="plus">Gerät hinzufügen</Button>
    <Button>Pausieren</Button>
    <Button variant="quiet">Abbrechen</Button>
    <Button variant="danger" onclick={() => (dialog = true)}>Gerät löschen</Button>
    <Button variant="primary" busy>Wird gespeichert</Button>
    <Button disabled>Nicht möglich</Button>
  </div>
</section>

<section>
  <h2>Eingaben</h2>
  <div class="fields">
    <TextField label="Gerätename" value="iPhone" hint="1 bis 40 Zeichen" />
    <TextField
      label="Gerätename"
      value="iPhone"
      error="Es gibt schon ein Gerät mit diesem Namen."
    />
  </div>
</section>

<section>
  <h2>Meldungen</h2>
  <Banner tone="warn" title="DNS antwortet nicht">
    Geräte verbinden sich, können aber keine Seiten öffnen. Prüfe den Dienst <code>unbound</code>.
  </Banner>
  <Banner tone="bad" title="Weiterleitung ist aus">
    Geräte erreichen das Internet nicht. Prüfe <code>sysctl net.ipv4.ip_forward</code>.
  </Banner>
  <div><Toast message="Gerät gelöscht" /></div>
</section>

<section>
  <h2>Ansichten: Laden, Leer, Fehler</h2>
  <Segmented
    label="Zustand"
    bind:value={view}
    options={[
      { value: 'loading', label: 'Laden' },
      { value: 'empty', label: 'Leer' },
      { value: 'error', label: 'Fehler' },
    ]}
  />
  <div class="frame"><Overview {load} /></div>
  <div class="frame"><Devices {load} /></div>
</section>

<Dialog bind:open={dialog} title="iPhone löschen?">
  Die Konfiguration auf dem iPhone funktioniert danach nicht mehr. Das lässt sich nicht rückgängig
  machen.
  {#snippet actions()}
    <Button variant="quiet" onclick={() => (dialog = false)}>Abbrechen</Button>
    <Button variant="danger" onclick={() => (dialog = false)}>Gerät löschen</Button>
  {/snippet}
</Dialog>

<style>
  section {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: var(--space-4);
    margin-top: var(--space-12);
  }
  section > :global(fieldset) {
    align-self: flex-start;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-3);
  }
  .fields {
    display: grid;
    gap: var(--space-4);
    max-width: 24rem;
  }
  .clip {
    overflow: hidden;
  }
  figcaption {
    margin-top: var(--space-2);
    font-size: var(--text-s);
  }
  .frame {
    border-top: 1px dashed var(--line-strong);
    padding-top: var(--space-6);
  }
</style>
