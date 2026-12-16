<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import Dialog from '../components/Dialog.svelte';
  import Segmented from '../components/Segmented.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import TextField from '../components/TextField.svelte';
  import { api, messageOf } from '../lib/api';
  import { app } from '../lib/app.svelte';
  import { splitList } from '../lib/forms';
  import type { Settings, Theme } from '../lib/types';

  let settings = $state<Settings | null>(null);
  let loadError = $state('');
  let endpoint = $state('');
  let dns = $state('');
  let mtu = $state('');
  let netError = $state('');
  let current = $state('');
  let next = $state('');
  let repeat = $state('');
  let pwError = $state('');
  let confirmAll = $state(false);

  function use(s: Settings) {
    settings = s;
    endpoint = s.endpoint;
    dns = s.dns.join(', ');
    mtu = s.mtu ? String(s.mtu) : '';
  }
  async function load() {
    loadError = '';
    try {
      use(await api<Settings>('GET', '/settings'));
    } catch (e) {
      loadError = messageOf(e);
    }
  }
  load();

  async function setTheme(theme: Theme) {
    if (app.embedded || theme === app.theme) return;
    app.applyTheme(theme);
    try {
      await api('PATCH', '/settings', { theme });
    } catch (e) {
      app.notify(messageOf(e));
    }
  }
  let theme = $state<Theme>(app.theme);
  $effect(() => void setTheme(theme));

  async function saveNetwork(e: SubmitEvent) {
    e.preventDefault();
    netError = '';
    try {
      use(
        await api<Settings>('PATCH', '/settings', {
          endpoint,
          dns: splitList(dns),
          mtu: Number(mtu) || 0,
        }),
      );
      app.notify('Gespeichert');
    } catch (err) {
      netError = messageOf(err);
    }
  }

  async function savePassword(e: SubmitEvent) {
    e.preventDefault();
    pwError = '';
    if (next !== repeat) {
      pwError = 'Die neuen Passwörter sind nicht gleich.';
      return;
    }
    try {
      await api('PUT', '/auth/password', { current, new: next });
      current = next = repeat = '';
      app.notify('Passwort geändert');
    } catch (err) {
      pwError = messageOf(err);
    }
  }

  async function signOut(path: '/auth/logout' | '/auth/logout-all') {
    try {
      await api('POST', path);
      app.signedOut();
    } catch (e) {
      app.notify(messageOf(e));
    }
  }
</script>

<header class="page-head"><h1>{app.embedded ? 'Server' : 'Einstellungen'}</h1></header>

{#if !app.embedded}
  <section class="panel">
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
{/if}

{#if loadError}
  <Banner tone="bad" title="Die Einstellungen konnten nicht geladen werden">
    {loadError}
    {#snippet action()}<Button onclick={load}>Erneut versuchen</Button>{/snippet}
  </Banner>
{:else if !settings}
  <section class="panel"><Skeleton rows={3} label="Einstellungen werden geladen" /></section>
{:else}
  <section class="panel">
    <h2>Netz</h2>
    <form onsubmit={saveNetwork}>
      <TextField
        label="Server-Adresse"
        bind:value={endpoint}
        hint="IP oder Name mit Port, z. B. vpn.example.com:51820"
      />
      <TextField label="DNS-Server" bind:value={dns} hint="Mehrere mit Komma trennen" />
      <TextField
        label="MTU"
        inputmode="numeric"
        bind:value={mtu}
        error={netError || undefined}
        hint="Leer lassen, dann entscheidet das Gerät"
      />
      <p class="muted small">Änderungen gelten für neu erzeugte Konfigurationen.</p>
      <div><Button variant="primary" type="submit">Netz speichern</Button></div>
    </form>
  </section>
{/if}

<section class="panel">
  <h2>Passwort</h2>
  <form onsubmit={savePassword}>
    <TextField
      label="Aktuelles Passwort"
      type="password"
      autocomplete="current-password"
      required
      bind:value={current}
    />
    <TextField
      label="Neues Passwort"
      type="password"
      autocomplete="new-password"
      required
      minlength={12}
      bind:value={next}
      hint="Mindestens 12 Zeichen"
    />
    <TextField
      label="Neues Passwort wiederholen"
      type="password"
      autocomplete="new-password"
      required
      bind:value={repeat}
      error={pwError || undefined}
    />
    <div><Button variant="primary" type="submit">Passwort ändern</Button></div>
  </form>
</section>

<section class="panel">
  <h2>Sitzung</h2>
  <div class="row">
    <Button onclick={() => signOut('/auth/logout')}>Abmelden</Button>
    <Button variant="danger" onclick={() => (confirmAll = true)}>Alle Sitzungen beenden</Button>
  </div>
</section>

<section class="panel">
  <h2>Backup und Version</h2>
  <p class="muted small">
    Das Backup enthält deine Geräte und Einstellungen, aber keine privaten Schlüssel der Geräte.
    Bewahre es trotzdem sicher auf.
  </p>
  <div><a class="download" href="/api/backup" download>Backup herunterladen</a></div>
  {#if settings}
    <p class="muted small">
      Threadgate {settings.version}, Netz {settings.network.ipv4} und {settings.network.ipv6}
    </p>
  {/if}
</section>

<Dialog bind:open={confirmAll} title="Alle Sitzungen beenden?">
  Du wirst überall abgemeldet, auch hier.
  {#snippet actions()}
    <Button variant="quiet" onclick={() => (confirmAll = false)}>Abbrechen</Button>
    <Button variant="danger" onclick={() => signOut('/auth/logout-all')}>Überall abmelden</Button>
  {/snippet}
</Dialog>

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    padding: var(--space-6);
    margin-bottom: var(--space-4);
  }
  section :global(fieldset) {
    align-self: flex-start;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    max-width: 26rem;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }
  .small {
    font-size: var(--text-s);
  }
  .download {
    display: inline-flex;
    align-items: center;
    min-height: var(--touch);
    padding: 0 var(--space-4);
    border-radius: var(--pill);
    background: var(--sunken);
    font-weight: 550;
  }
</style>
