<script lang="ts">
  import Icon, { type IconName } from './components/Icon.svelte';
  import Devices from './views/Devices.svelte';
  import Overview from './views/Overview.svelte';
  import Preview from './views/Preview.svelte';

  const nav: { href: string; label: string; icon: IconName }[] = [
    { href: '#/', label: 'Übersicht', icon: 'overview' },
    { href: '#/geraete', label: 'Geräte', icon: 'devices' },
  ];
  const current = () => location.hash || '#/';
  let route = $state(current());
</script>

<svelte:window onhashchange={() => (route = current())} />

<a
  class="skip sr-only-focusable"
  href="#main"
  onclick={(e) => (e.preventDefault(), document.getElementById('main')?.focus())}
>
  Zum Inhalt springen
</a>

<div class="shell">
  <nav aria-label="Hauptmenü">
    <p class="brand">Schleuse</p>
    {#each nav as item (item.href)}
      <a href={item.href} aria-current={route === item.href ? 'page' : undefined}>
        <Icon name={item.icon} />{item.label}
      </a>
    {/each}
  </nav>
  <main id="main" tabindex="-1">
    {#if route === '#/geraete'}
      <Devices />
    {:else if route === '#/vorschau'}
      <Preview />
    {:else}
      <Overview />
    {/if}
    <p class="note muted">Beispieldaten. Echte Werte folgen in Phase 4.</p>
  </main>
</div>

<style>
  .skip {
    position: fixed;
    top: var(--space-2);
    left: var(--space-2);
    z-index: 2;
    padding: var(--space-3);
    background: var(--surface);
  }
  main {
    max-width: 52rem;
    margin: 0 auto;
    padding: var(--space-6) var(--space-4) 112px;
    outline: none;
  }
  nav {
    position: fixed;
    inset: auto 0 0 0;
    z-index: 1;
    display: flex;
    justify-content: space-around;
    padding: var(--space-1) var(--space-2) max(var(--space-1), env(safe-area-inset-bottom));
    background: var(--surface);
    border-top: 1px solid var(--line);
  }
  .brand {
    display: none;
  }
  nav a {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 52px;
    border-radius: var(--radius-m);
    color: var(--muted);
    font-size: var(--text-s);
  }
  nav a[aria-current] {
    color: var(--accent);
    font-weight: 600;
  }
  .note {
    margin-top: var(--space-8);
    font-size: var(--text-s);
  }
  @media (min-width: 768px) {
    .shell {
      display: grid;
      grid-template-columns: 224px minmax(0, 1fr);
    }
    nav {
      position: sticky;
      top: 0;
      height: 100vh;
      flex-direction: column;
      justify-content: flex-start;
      gap: var(--space-1);
      padding: var(--space-6) var(--space-3);
      background: transparent;
      border: 0;
      border-right: 1px solid var(--line);
    }
    .brand {
      display: block;
      padding: 0 var(--space-3) var(--space-4);
      font-weight: 650;
    }
    nav a {
      flex: none;
      flex-direction: row;
      justify-content: flex-start;
      gap: var(--space-3);
      min-height: var(--touch);
      padding: 0 var(--space-3);
      font-size: var(--text-m);
    }
    nav a[aria-current] {
      background: var(--sunken);
      color: var(--text);
    }
    main {
      width: 100%;
      padding: var(--space-12) var(--space-8);
    }
  }
</style>
