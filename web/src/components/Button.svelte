<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';
  import Icon, { type IconName } from './Icon.svelte';

  let {
    variant = 'secondary',
    icon,
    busy = false,
    children,
    disabled,
    ...rest
  }: HTMLButtonAttributes & {
    variant?: 'primary' | 'secondary' | 'quiet' | 'danger';
    icon?: IconName;
    busy?: boolean;
    children: Snippet;
  } = $props();
</script>

<button type="button" class={variant} disabled={disabled || busy} aria-busy={busy} {...rest}>
  {#if busy}<span class="spinner" aria-hidden="true"></span>{:else if icon}<Icon name={icon} />{/if}
  {@render children()}
</button>

<style>
  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-2);
    min-height: var(--touch);
    padding: 0 var(--space-4);
    border: 1px solid transparent;
    border-radius: var(--pill);
    font-weight: 500;
    white-space: nowrap;
    transition:
      background var(--quick),
      scale var(--pop);
    cursor: pointer;
  }
  button:active:enabled {
    scale: 0.97;
    transition-duration: 90ms;
  }
  button:disabled {
    opacity: 0.5;
    cursor: default;
  }
  .primary {
    background: var(--accent);
    color: var(--accent-contrast);
    box-shadow:
      inset 0 1px 0 rgb(255 255 255 / 0.28),
      0 8px 20px -10px var(--accent);
  }
  .secondary {
    background: var(--sunken);
    box-shadow: inset 0 1px 0 var(--rim);
  }
  .quiet:hover:enabled {
    background: var(--sunken);
  }
  .secondary:hover:enabled {
    background: var(--accent-soft);
  }
  .primary:hover:enabled {
    background: var(--accent-deep);
  }
  .danger {
    background: var(--bad-soft);
    color: var(--bad);
  }
  .danger:hover:enabled {
    border-color: var(--bad);
  }
  .spinner {
    width: 14px;
    height: 14px;
    border: 2px solid currentColor;
    border-right-color: transparent;
    border-radius: 50%;
    animation: spin 700ms linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
