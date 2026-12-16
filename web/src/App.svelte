<script lang="ts">
  import AddDevice from './components/AddDevice.svelte';
  import DeviceSheet from './components/DeviceSheet.svelte';
  import Icon, { type IconName } from './components/Icon.svelte';
  import Palette from './components/Palette.svelte';
  import Toast from './components/Toast.svelte';
  import { app } from './lib/app.svelte';
  import Devices from './views/Devices.svelte';
  import Login from './views/Login.svelte';
  import Overview from './views/Overview.svelte';
  import Settings from './views/Settings.svelte';

  const nav: { href: string; label: string; icon: IconName }[] = [
    { href: '#/', label: 'Übersicht', icon: 'overview' },
    { href: '#/geraete', label: 'Geräte', icon: 'devices' },
    { href: '#/einstellungen', label: 'Einstellungen', icon: 'settings' },
  ];
  const current = () => location.hash || '#/';
  let route = $state(current());

  function navigate() {
    const change = () => {
      route = current();
      window.scrollTo(0, 0);
    };
    if (!document.startViewTransition) return change();
    document.startViewTransition(async () => {
      change();
      await Promise.resolve();
    });
  }

  function shortcuts(e: KeyboardEvent) {
    if (app.auth !== 'ready') return;
    if (e.key.toLowerCase() === 'k' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      app.palette = !app.palette;
      return;
    }
    const typing = (e.target as HTMLElement).closest('input, textarea, select, dialog');
    if (e.key.toLowerCase() === 'n' && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
      e.preventDefault();
      if (app.status?.endpointConfigured) app.adding = true;
    }
  }

  app.check();
</script>

<svelte:window onhashchange={navigate} onkeydown={shortcuts} />

{#if app.auth !== 'ready'}
  <Login />
{:else}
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
      <button type="button" class="search" onclick={() => (app.palette = true)}>
        <Icon name="search" />Befehle<kbd>⌘K</kbd>
      </button>
    </nav>
    <main id="main" tabindex="-1">
      {#if route === '#/geraete'}
        <Devices />
      {:else if route === '#/einstellungen'}
        <Settings />
      {:else}
        <Overview />
      {/if}
    </main>
  </div>
  <AddDevice />
  <DeviceSheet />
  <Palette />
{/if}

<div class="toasts">
  {#if app.toast}<Toast message={app.toast} />{/if}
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
    max-width: 54rem;
    margin: 0 auto;
    padding: var(--space-8) var(--space-4) 128px;
    outline: none;
    view-transition-name: page;
  }
  /* Phones: a floating glass tab bar. */
  nav {
    position: fixed;
    right: var(--space-4);
    bottom: max(var(--space-3), env(safe-area-inset-bottom));
    left: var(--space-4);
    z-index: 1;
    display: flex;
    gap: var(--space-1);
    padding: 6px;
    border-radius: var(--pill);
    background: var(--glass);
    backdrop-filter: blur(20px) saturate(1.6);
    box-shadow: var(--shadow);
  }
  .brand,
  .search {
    display: none;
  }
  nav a {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    min-height: 52px;
    border-radius: var(--pill);
    color: var(--muted);
    font-size: 0.75rem;
    font-weight: 550;
    transition:
      background var(--motion),
      color var(--quick),
      scale var(--pop);
  }
  nav a:active {
    scale: 0.94;
  }
  nav a[aria-current] {
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 700;
  }
  .toasts {
    position: fixed;
    bottom: 104px;
    left: 50%;
    z-index: 3;
    translate: -50% 0;
    white-space: nowrap;
  }
  @media (min-width: 768px) {
    .shell {
      display: grid;
      grid-template-columns: 240px minmax(0, 1fr);
    }
    nav {
      position: sticky;
      top: 0;
      right: auto;
      bottom: auto;
      left: auto;
      height: 100vh;
      flex-direction: column;
      padding: var(--space-6) var(--space-3);
      border-radius: 0;
      background: var(--surface);
      box-shadow: none;
    }
    .brand {
      display: block;
      padding: 0 var(--space-4) var(--space-6);
      font-family: var(--font-display);
      font-size: 1.5rem;
      font-weight: 800;
      letter-spacing: -0.02em;
    }
    nav a {
      flex: none;
      flex-direction: row;
      justify-content: flex-start;
      gap: var(--space-3);
      min-height: var(--touch);
      padding: 0 var(--space-4);
      font-size: var(--text-m);
    }
    .search {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      min-height: var(--touch);
      margin-top: auto;
      padding: 0 var(--space-4);
      border-radius: var(--pill);
      background: var(--sunken);
      color: var(--muted);
      cursor: pointer;
    }
    kbd {
      margin-left: auto;
      font-family: var(--font);
      font-size: var(--text-s);
    }
    main {
      width: 100%;
      padding: var(--space-12) var(--space-8);
    }
    .toasts {
      bottom: var(--space-6);
    }
  }
</style>
