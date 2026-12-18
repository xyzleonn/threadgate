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
      <p class="brand"><img alt="" width="34" height="34" src="/icon-192.png" />Threadgate</p>
      <nav class="chrome" aria-label="Hauptmenü">
        {#each nav as item (item.href)}
          <a href={item.href} aria-current={route === item.href ? 'page' : undefined}>
            <Icon name={item.icon} />{item.label}
          </a>
        {/each}
      </nav>
      <button
        type="button"
        class="search"
        aria-label="Befehle"
        onclick={() => (app.palette = true)}
      >
        <Icon name="search" /><span>Befehle</span><kbd>⌘K</kbd>
      </button>
    </header>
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
    max-width: 1224px;
    margin: auto;
    padding: 0 16px;
  }
  main {
    padding-bottom: calc(112px + env(safe-area-inset-bottom));
    outline: none;
    view-transition-name: page;
  }
  main:has(:global(.page-head)) {
    max-width: 820px;
    margin: auto;
  }
  .top,
  .brand,
  .search,
  nav,
  nav a {
    display: flex;
    align-items: center;
  }
  .top {
    height: 70px;
    justify-content: space-between;
  }
  .brand {
    font-size: 19px;
    font-weight: 700;
    letter-spacing: -0.03em;
    gap: 10px;
  }
  img {
    border-radius: 10px;
  }
  .search {
    width: 44px;
    height: 44px;
    justify-content: center;
    gap: 10px;
    color: var(--muted);
    border-radius: 12px;
    cursor: pointer;
  }
  .search span,
  kbd {
    display: none;
  }
  nav {
    position: fixed;
    z-index: 2;
    bottom: 0;
    left: 0;
    right: 0;
    justify-content: space-around;
    background: color-mix(in srgb, var(--glass-strong) 35%, var(--surface));
    -webkit-backdrop-filter: var(--blur);
    backdrop-filter: var(--blur);
    border-top: 1px solid var(--line);
    padding: 8px max(4px, env(safe-area-inset-right)) max(12px, env(safe-area-inset-bottom))
      max(4px, env(safe-area-inset-left));
  }
  nav a {
    min-height: 52px;
    min-width: 44px;
    flex-direction: column;
    justify-content: center;
    gap: 5px;
    font-size: 0.6875rem;
    font-weight: 550;
    color: var(--muted);
    border-radius: 12px;
    padding: 4px;
    overflow-wrap: anywhere;
  }
  nav a,
  .search {
    transition: transform var(--quick);
  }
  nav a:active,
  .search:active {
    transform: scale(0.96);
  }
  nav a[aria-current] {
    color: var(--accent);
    font-weight: 600;
  }
  @media (hover: hover) {
    nav a:hover,
    .search:hover {
      background: var(--sunken);
    }
  }
  .toasts {
    position: fixed;
    bottom: calc(104px + env(safe-area-inset-bottom));
    left: 50%;
    z-index: 3;
    translate: -50% 0;
    white-space: nowrap;
  }
  @media (min-width: 800px) {
    .shell {
      padding: 0 32px;
    }
    .top {
      height: 82px;
      margin-bottom: 28px;
      border-bottom: 1px solid var(--line);
    }
    .brand {
      font-size: 21px;
    }
    nav {
      position: static;
      background: none;
      -webkit-backdrop-filter: none;
      backdrop-filter: none;
      padding: 0;
      gap: 4px;
      border: 0;
    }
    nav a {
      flex-direction: row;
      padding: 0 10px;
      gap: 7px;
      min-height: 44px;
      font-size: 0.875rem;
    }
    nav a[aria-current] {
      background: var(--accent-soft);
    }
    main {
      padding-bottom: 48px;
    }
    .toasts {
      bottom: 24px;
    }
  }
  @media (min-width: 980px) {
    nav a {
      padding: 0 16px;
    }
    .search {
      width: auto;
      padding: 0 12px;
      border: 1px solid var(--line);
      background: var(--surface);
      font-size: 0.875rem;
    }
    .search span,
    kbd {
      display: block;
    }
    kbd {
      margin-left: 10px;
    }
  }
</style>
