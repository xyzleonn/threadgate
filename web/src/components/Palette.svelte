<script lang="ts">
  import { app } from '../lib/app.svelte';
  import { matches } from '../lib/forms';
  import type { Theme } from '../lib/types';
  import Dialog from './Dialog.svelte';

  type Command = { label: string; run: () => void };

  let query = $state('');
  let index = $state(0);

  const go = (hash: string) => () => (location.hash = hash);
  const theme = (t: Theme) => () => app.applyTheme(t);
  const commands = $derived<Command[]>([
    { label: 'Übersicht öffnen', run: go('#/') },
    { label: 'Geräte öffnen', run: go('#/geraete') },
    { label: 'Einstellungen öffnen', run: go('#/einstellungen') },
    ...(app.status?.endpointConfigured
      ? [{ label: 'Gerät hinzufügen', run: () => (app.adding = true) }]
      : []),
    ...app.devices
      .filter((d) => d.managed)
      .map((d) => ({ label: `Gerät bearbeiten: ${d.name}`, run: () => (app.selected = d) })),
    { label: 'Darstellung: Hell', run: theme('light') },
    { label: 'Darstellung: Dunkel', run: theme('dark') },
    { label: 'Darstellung: System', run: theme('system') },
  ]);
  const found = $derived(commands.filter((c) => matches(c.label, query)));
  const active = $derived(Math.min(index, Math.max(0, found.length - 1)));

  function choose(c: Command | undefined) {
    if (!c) return;
    app.palette = false;
    // Let this dialog close before the next one opens.
    setTimeout(c.run, 0);
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') index = (active + 1) % Math.max(1, found.length);
    else if (e.key === 'ArrowUp') index = (active - 1 + found.length) % Math.max(1, found.length);
    else if (e.key === 'Enter') choose(found[active]);
    else return;
    e.preventDefault();
  }
</script>

<Dialog bind:open={app.palette} title="Befehle" onclose={() => ((query = ''), (index = 0))}>
  <!-- svelte-ignore a11y_autofocus -->
  <input
    autofocus
    role="combobox"
    aria-label="Befehl suchen"
    aria-expanded="true"
    aria-controls="commands"
    aria-activedescendant={found[active] ? `command-${active}` : undefined}
    placeholder="Befehl oder Gerät suchen"
    bind:value={query}
    oninput={() => (index = 0)}
    onkeydown={keys}
  />
  <ul id="commands" role="listbox" aria-label="Befehle">
    {#each found as c, i (c.label)}
      <li id="command-{i}" role="option" aria-selected={i === active}>
        <button type="button" tabindex="-1" onclick={() => choose(c)}>{c.label}</button>
      </li>
    {:else}
      <li class="muted none">Nichts gefunden.</li>
    {/each}
  </ul>
</Dialog>

<style>
  input {
    width: 100%;
    min-height: var(--touch);
    padding: 0 var(--space-4);
    border-radius: var(--pill);
    background: var(--sunken);
    font-size: 1rem;
  }
  ul {
    max-height: 18rem;
    overflow: auto;
    margin-top: var(--space-3);
  }
  button {
    width: 100%;
    min-height: var(--touch);
    padding: 0 var(--space-4);
    border-radius: var(--radius-m);
    text-align: left;
    cursor: pointer;
  }
  [aria-selected='true'] button {
    background: var(--accent-soft);
    font-weight: 600;
  }
  .none {
    padding: var(--space-4);
  }
</style>
