<script lang="ts">
  import Banner from '../components/Banner.svelte';
  import Button from '../components/Button.svelte';
  import Skeleton from '../components/Skeleton.svelte';
  import TextField from '../components/TextField.svelte';
  import { api, messageOf } from '../lib/api';
  import type { Blocker, BlockerCheck } from '../lib/types';

  let blocker = $state<Blocker | null>(null);
  let loadError = $state('');
  let question = $state('');
  let answer = $state<BlockerCheck | null>(null);
  let checkError = $state('');
  let domain = $state('');
  let error = $state('');
  let busy = $state(false);

  async function load() {
    try {
      blocker = await api<Blocker>('GET', '/blocker');
      loadError = '';
    } catch (e) {
      loadError = messageOf(e);
    }
  }
  $effect(() => {
    load();
    // The server's job takes a few seconds to apply a change.
    const timer = setInterval(load, 3000);
    return () => clearInterval(timer);
  });

  async function change(method: string, path: string, body?: unknown) {
    busy = true;
    error = '';
    // An earlier answer may no longer be true afterwards.
    answer = null;
    try {
      blocker = await api<Blocker>(method, path, body);
      return true;
    } catch (e) {
      error = messageOf(e);
      return false;
    } finally {
      busy = false;
    }
  }

  const off = () => blocker!.lists.filter((l) => !l.enabled).map((l) => l.id);
  const save = (allow: string[], disabled: string[]) =>
    change('PUT', '/blocker', { allow, disabled });

  async function add(e: SubmitEvent) {
    e.preventDefault();
    if (domain.trim() && (await save([...blocker!.allow, domain], off()))) domain = '';
  }

  function toggle(id: string, on: boolean) {
    const disabled = off().filter((other) => other !== id);
    save(blocker!.allow, on ? disabled : [...disabled, id]);
  }

  async function ask(e: SubmitEvent) {
    e.preventDefault();
    checkError = '';
    answer = null;
    if (!question.trim()) return;
    try {
      answer = await api<BlockerCheck>(
        'GET',
        `/blocker/check?domain=${encodeURIComponent(question.trim())}`,
      );
    } catch (err) {
      checkError = messageOf(err);
    }
  }

  async function allowAnswer() {
    if (await save([...blocker!.allow, answer!.rule!], off())) answer = null;
  }

  function explanation(a: BlockerCheck) {
    if (a.blocked) {
      const source = a.lists.length ? ` Aus: ${a.lists.join(', ')}.` : '';
      return `Regel: ${a.rule}.${source}`;
    }
    if (blocker?.pausedUntil) return 'Der Blocker ist gerade pausiert.';
    if (a.allowed) return 'Durch deine Ausnahme erlaubt.';
    return 'Keine aktive Liste sperrt sie.';
  }

  const time = (iso: string) =>
    new Date(iso).toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' });

  function detail(s: Blocker) {
    if (s.pending) return 'Der Server übernimmt deine Änderung …';
    if (s.failed) return 'Die letzte Änderung ist gescheitert. Der Stand davor gilt weiter.';
    if (s.pausedUntil) return `Pausiert bis ${time(s.pausedUntil)} Uhr. Nichts wird gesperrt.`;
    if (!s.updatedAt) return 'Aktualisiert sich täglich.';
    const day = new Date(s.updatedAt).toLocaleDateString('de-DE');
    return `Listen vom ${day}, ${time(s.updatedAt)} Uhr.`;
  }
</script>

<header class="page-head"><h1>Blocker</h1></header>

{#if loadError && !blocker}
  <Banner tone="bad" title="Der Blocker konnte nicht geladen werden">
    {loadError}
    {#snippet action()}<Button onclick={load}>Erneut versuchen</Button>{/snippet}
  </Banner>
{:else if !blocker}
  <section class="panel"><Skeleton rows={3} label="Blocker wird geladen" /></section>
{:else if !blocker.installed}
  <section class="panel">
    <h2>Nicht eingerichtet</h2>
    <p class="muted">Führe auf dem Mac ./deploy/blocklist.sh aus.</p>
  </section>
{:else}
  <section class="panel">
    <h2>{blocker.count.toLocaleString('de-DE')} Domains gesperrt</h2>
    <p class="muted">{detail(blocker)}</p>
    <div class="row">
      <Button
        {busy}
        onclick={() => change('POST', '/blocker/pause', { minutes: blocker!.pausedUntil ? 0 : 10 })}
      >
        {blocker.pausedUntil ? 'Fortsetzen' : '10 Minuten pausieren'}
      </Button>
      <Button variant="quiet" {busy} onclick={() => change('POST', '/blocker/refresh')}>
        Listen aktualisieren
      </Button>
    </div>
  </section>

  <section class="panel">
    <h2>Domain prüfen</h2>
    <form onsubmit={ask}>
      <TextField
        label="Adresse oder Domain"
        bind:value={question}
        error={checkError || undefined}
        autocapitalize="off"
        autocorrect="off"
        inputmode="url"
      />
      <div><Button type="submit">Prüfen</Button></div>
    </form>
    {#if answer}
      <div class="answer" role="status">
        <p><strong>{answer.domain} ist {answer.blocked ? 'gesperrt' : 'nicht gesperrt'}</strong></p>
        <p class="muted small">{explanation(answer)}</p>
        {#if answer.blocked}
          <div><Button {busy} onclick={allowAnswer}>Erlauben</Button></div>
        {/if}
      </div>
    {/if}
  </section>

  <section class="panel">
    <h2>Ausnahmen</h2>
    <p class="muted small">
      Diese Domains und ihre Unterdomains werden nie gesperrt, auf allen Geräten.
    </p>
    <form onsubmit={add}>
      <TextField
        label="Domain erlauben"
        bind:value={domain}
        error={error || undefined}
        autocapitalize="off"
        autocorrect="off"
        inputmode="url"
      />
      <div><Button variant="primary" type="submit" {busy}>Erlauben</Button></div>
    </form>
    <ul>
      {#each blocker.allow as allowed (allowed)}
        <li>
          <span>{allowed}</span>
          <Button
            variant="quiet"
            aria-label="{allowed} entfernen"
            {busy}
            onclick={() =>
              save(
                blocker!.allow.filter((d) => d !== allowed),
                off(),
              )}
          >
            Entfernen
          </Button>
        </li>
      {/each}
    </ul>
  </section>

  <section class="panel">
    <h2>Listen</h2>
    <ul>
      {#each blocker.lists as list (list.id)}
        <li>
          <label>
            {list.name}
            <input
              type="checkbox"
              checked={list.enabled}
              disabled={busy}
              onchange={(e) => toggle(list.id, e.currentTarget.checked)}
            />
          </label>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  section {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    padding: var(--space-6);
    margin-bottom: var(--space-4);
  }
  form,
  .answer {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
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
  ul {
    list-style: none;
    padding: 0;
    margin: 0;
  }
  li,
  label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
    min-height: var(--touch);
    overflow-wrap: anywhere;
  }
  label {
    width: 100%;
  }
  input[type='checkbox'] {
    width: 1.25rem;
    height: 1.25rem;
    accent-color: var(--accent);
    flex: none;
  }
</style>
