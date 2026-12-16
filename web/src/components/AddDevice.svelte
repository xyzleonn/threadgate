<script lang="ts">
  import { api, messageOf } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { kinds, modes } from '../lib/forms';
  import type { Device, DeviceKind, Mode, Setup } from '../lib/types';
  import Button from './Button.svelte';
  import ChoiceList from './ChoiceList.svelte';
  import Dialog from './Dialog.svelte';
  import SetupView from './SetupView.svelte';
  import TextField from './TextField.svelte';

  let step = $state(1);
  let name = $state('');
  let kind = $state<DeviceKind>('phone');
  let mode = $state<Mode>('full');
  let setup = $state<Setup | null>(null);
  let error = $state('');
  let busy = $state(false);
  let request = 0;

  function reset() {
    // Also drops the private key from memory.
    request++;
    step = 1;
    name = '';
    kind = 'phone';
    mode = 'full';
    setup = null;
    error = '';
    app.adding = false;
  }

  async function create() {
    if (busy) return;
    const current = ++request;
    busy = true;
    error = '';
    try {
      const res = await api<{ device: Device; setup: Setup }>('POST', '/devices', {
        name,
        kind,
        mode,
      });
      if (current !== request || !app.adding) return;
      setup = res.setup;
      step = 3;
    } catch (e) {
      if (current !== request) return;
      error = messageOf(e);
      step = 1;
      return;
    } finally {
      busy = false;
    }
    try {
      await app.refresh();
    } catch {
      if (current === request) {
        app.notify('Gerät angelegt. Die Liste konnte nicht aktualisiert werden.');
      }
    }
  }

  function next(e: SubmitEvent) {
    e.preventDefault();
    if (step === 1 && name.trim()) step = 2;
    else if (step === 2) create();
  }
</script>

<Dialog
  bind:open={app.adding}
  title={step === 3 ? `${name} einrichten` : 'Gerät hinzufügen'}
  onclose={reset}
>
  <p class="muted steps">Schritt {step} von 3</p>
  {#if step === 3 && setup}
    <SetupView {setup} />
    <div class="end"><Button variant="primary" onclick={reset}>Fertig</Button></div>
  {:else}
    <form onsubmit={next}>
      {#if step === 1}
        <TextField
          label="Name"
          maxlength={40}
          required
          bind:value={name}
          error={error || undefined}
          hint="Zum Beispiel „iPhone“"
        />
        <ChoiceList label="Art" compact options={kinds} bind:value={kind} />
      {:else}
        <ChoiceList label="Was soll durch den VPN?" options={modes} bind:value={mode} />
      {/if}
      <div class="end">
        {#if step === 2}
          <Button variant="quiet" disabled={busy} onclick={() => (step = 1)}>Zurück</Button>
          <Button variant="primary" type="submit" {busy}>Gerät anlegen</Button>
        {:else}
          <Button variant="quiet" onclick={reset}>Abbrechen</Button>
          <Button variant="primary" type="submit" disabled={!name.trim()}>Weiter</Button>
        {/if}
      </div>
    </form>
  {/if}
</Dialog>

<style>
  .steps {
    margin-bottom: var(--space-3);
    font-size: var(--text-s);
  }
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .end {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-4);
  }
</style>
