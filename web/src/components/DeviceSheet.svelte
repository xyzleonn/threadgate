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

  type Screen = 'edit' | 'delete' | 'reissue' | 'setup';
  let open = $state(false);
  let screen = $state<Screen>('edit');
  let device = $state<Device | null>(null);
  let name = $state('');
  let kind = $state<DeviceKind>('phone');
  let mode = $state<Mode>('full');
  let setup = $state<Setup | null>(null);
  let error = $state('');
  let busy = $state(false);

  // A copy, so live updates do not overwrite what is being typed.
  $effect(() => {
    const d = app.selected;
    if (!d || d.id === null) return;
    device = d;
    name = d.name;
    kind = d.kind;
    mode = d.mode ?? 'full';
    screen = 'edit';
    setup = null;
    error = '';
    open = true;
  });

  function close() {
    open = false;
    setup = null;
    app.selected = null;
  }

  async function run(action: () => Promise<void>) {
    busy = true;
    error = '';
    try {
      await action();
      await app.refresh();
    } catch (e) {
      error = messageOf(e);
    } finally {
      busy = false;
    }
  }

  const path = () => `/devices/${device!.id}`;
  const save = (e: SubmitEvent) => {
    e.preventDefault();
    run(async () => {
      await api('PATCH', path(), { name, kind });
      app.notify('Gerät gespeichert');
      close();
    });
  };
  const togglePause = () =>
    run(async () => {
      const paused = device!.status !== 'paused';
      await api('PATCH', path(), { paused });
      app.notify(paused ? 'Gerät pausiert' : 'Gerät läuft wieder');
      close();
    });
  const remove = () =>
    run(async () => {
      await api('DELETE', path());
      app.notify('Gerät gelöscht');
      close();
    });
  const reissue = () =>
    run(async () => {
      const res = await api<{ setup: Setup }>('POST', `${path()}/reissue`, { mode });
      setup = res.setup;
      screen = 'setup';
    });

  const title = $derived(
    {
      edit: device?.name ?? '',
      delete: `${device?.name} löschen?`,
      reissue: `${device?.name} neu einrichten`,
      setup: `${device?.name} einrichten`,
    }[screen],
  );
</script>

<Dialog bind:open {title} onclose={close}>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if screen === 'edit'}
    <form onsubmit={save}>
      <TextField label="Name" maxlength={40} required bind:value={name} />
      <ChoiceList label="Art" compact options={kinds} bind:value={kind} />
      <Button variant="primary" type="submit" {busy}>Änderungen speichern</Button>
    </form>
    <div class="more">
      <Button onclick={togglePause} {busy}>
        {device?.status === 'paused' ? 'Fortsetzen' : 'Pausieren'}
      </Button>
      <Button onclick={() => (screen = 'reissue')}>Neu einrichten</Button>
      <Button variant="danger" onclick={() => (screen = 'delete')}>Löschen</Button>
    </div>
  {:else if screen === 'delete'}
    <p>
      Die Konfiguration auf dem Gerät funktioniert danach nicht mehr. Das lässt sich nicht
      rückgängig machen.
    </p>
    <div class="end">
      <Button variant="quiet" onclick={() => (screen = 'edit')}>Abbrechen</Button>
      <Button variant="danger" onclick={remove} {busy}>Gerät löschen</Button>
    </div>
  {:else if screen === 'reissue'}
    <p class="note">
      Es entstehen neue Schlüssel. Die alte Konfiguration ist danach sofort ungültig, die IP bleibt.
    </p>
    <ChoiceList label="Was soll durch den VPN?" options={modes} bind:value={mode} />
    <div class="end">
      <Button variant="quiet" onclick={() => (screen = 'edit')}>Abbrechen</Button>
      <Button variant="primary" onclick={reissue} {busy}>Neue Schlüssel erzeugen</Button>
    </div>
  {:else if setup}
    <SetupView {setup} />
    <div class="end"><Button variant="primary" onclick={close}>Fertig</Button></div>
  {/if}
</Dialog>

<style>
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
  .more {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--space-2);
    margin-top: var(--space-6);
  }
  .end {
    display: flex;
    justify-content: flex-end;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin-top: var(--space-6);
  }
  .note {
    margin-bottom: var(--space-4);
  }
  .error {
    margin-bottom: var(--space-3);
    color: var(--bad);
  }
</style>
