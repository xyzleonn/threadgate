<script lang="ts">
  import AddDevice from './components/AddDevice.svelte';
  import DeviceSheet from './components/DeviceSheet.svelte';
  import Icon, { type IconName } from './components/Icon.svelte';
  import Palette from './components/Palette.svelte';
  import Toast from './components/Toast.svelte';
  import { app } from './lib/app.svelte';
  import Blocker from './views/Blocker.svelte';
  import Devices from './views/Devices.svelte';
  import Login from './views/Login.svelte';
  import Overview from './views/Overview.svelte';
  import Settings from './views/Settings.svelte';

  const nav: { href: string; label: string; icon: IconName }[] = [
    { href: '#/', label: 'Übersicht', icon: 'overview' },
    { href: '#/geraete', label: 'Geräte', icon: 'devices' },
    { href: '#/blocker', label: 'Blocker', icon: 'shield' },
    { href: '#/einstellungen', label: 'Einstellungen', icon: 'settings' },
  ];
  const current = () => location.hash || '#/';
  let route = $state(current());

  function navigate() {
    const change = () => {
      route = current();
      window.scrollTo(0, 0);
    };
    if (!document.startViewTransition || matchMedia('(prefers-reduced-motion: reduce)').matches)
      return change();
    const transition = document.startViewTransition(async () => {
      change();
      await Promise.resolve();
    });
    // A second click skips the running transition; that rejection is harmless.
    transition.ready.catch(() => {});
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
    <header class="chrome top">
      <p class="brand">Threadgate</p>
      <button type="button" class="search" onclick={() => (app.palette = true)}>
        <Icon name="search" />Befehle<kbd>⌘K</kbd>
      </button>
    </header>
    <nav class="chrome" aria-label="Hauptmenü">
      {#each nav as item (item.href)}
        <a href={item.href} aria-current={route === item.href ? 'page' : undefined}>
          <Icon name={item.icon} />{item.label}
        </a>
      {/each}
    </nav>
    <main id="main" tabindex="-1">
      {#if route === '#/geraete'}
        <Devices />
      {:else if route === '#/blocker'}
        <Blocker />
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

<!-- The live region stays in the page, so messages are announced. -->
<div class="toasts" role="status">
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
  .shell {
    max-width: 54rem;
    margin: 0 auto;
  }
  main {
    padding: var(--space-6) var(--space-4) calc(128px + env(safe-area-inset-bottom));
    outline: none;
    view-transition-name: page;
  }
  .top {
    display: none;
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
    border-radius: var(--radius-l);
    background: var(--glass-strong);
    backdrop-filter: var(--blur);
    box-shadow:
      inset 0 0 0 1px var(--rim),
      var(--shadow);
  }
  nav a {
    display: flex;
    flex: 1;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 2px;
    min-height: 52px;
    border-radius: var(--radius-m);
    color: var(--muted);
    font-size: 0.75rem;
    font-weight: 550;
    transition:
      background var(--motion),
      color var(--quick),
      scale var(--pop);
  }
  nav a:active {
    scale: 0.96;
  }
  nav a[aria-current] {
    background: var(--surface);
    box-shadow: var(--shadow);
    color: var(--accent);
    font-weight: 600;
  }
  .toasts {
    position: fixed;
    bottom: calc(104px + env(safe-area-inset-bottom));
    left: 50%;
    z-index: 3;
    translate: -50% 0;
    white-space: nowrap;
  }
  /* Larger screens: the tabs sit on top. */
  @media (min-width: 768px) {
    .top {
      display: flex;
      align-items: center;
      justify-content: space-between;
      padding: var(--space-6) var(--space-8) var(--space-3);
    }
    .brand {
      font-size: var(--text-l);
      font-weight: 650;
      letter-spacing: -0.012em;
    }
    .search {
      display: flex;
      align-items: center;
      gap: var(--space-3);
      min-height: var(--touch);
      padding: 0 var(--space-4);
      border-radius: var(--pill);
      background: var(--sunken);
      color: var(--muted);
      font-size: var(--text-s);
      cursor: pointer;
    }
    kbd {
      font-family: var(--font);
    }
    nav {
      position: static;
      margin: 0 var(--space-8);
      background: var(--glass);
    }
    nav a {
      min-height: 62px;
      font-size: var(--text-s);
    }
    main {
      padding: var(--space-6) var(--space-8) var(--space-12);
    }
    .toasts {
      bottom: var(--space-6);
    }
  }
</style>
