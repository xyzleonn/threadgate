<script lang="ts">
  import Button from '../components/Button.svelte';
  import TextField from '../components/TextField.svelte';
  import { messageOf } from '../lib/api';
  import { app } from '../lib/app.svelte';

  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await app.login(password);
    } catch (err) {
      error = messageOf(err);
    } finally {
      busy = false;
    }
  }
</script>

<main>
  <div class="panel card">
    <h1>Threadgate</h1>
    {#if app.auth === 'checking'}
      <p class="muted" role="status">Verbinde …</p>
    {:else if app.auth === 'offline'}
      <p class="muted">Keine Verbindung zum Server. Prüfe, ob dein VPN verbunden ist.</p>
      <Button variant="primary" onclick={() => app.check()}>Erneut versuchen</Button>
    {:else if app.auth === 'noAdmin'}
      <p class="muted">
        Es gibt noch kein Konto. Lege es auf dem Server an mit <code>schleuse admin init</code> und lade
        die Seite neu.
      </p>
      <Button variant="primary" onclick={() => app.check()}>Neu prüfen</Button>
    {:else}
      <p class="muted">Melde dich mit deinem Admin-Passwort an.</p>
      <form onsubmit={submit}>
        <TextField
          label="Passwort"
          type="password"
          autocomplete="current-password"
          required
          bind:value={password}
          error={error || undefined}
        />
        <Button variant="primary" type="submit" {busy}>Anmelden</Button>
      </form>
    {/if}
  </div>
</main>

<style>
  main {
    display: grid;
    place-items: center;
    min-height: 100dvh;
    padding: var(--space-4);
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    width: min(24rem, 100%);
    padding: var(--space-8);
    transition:
      translate var(--pop),
      opacity var(--motion);
    @starting-style {
      opacity: 0;
      translate: 0 24px;
    }
  }
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
  }
</style>
