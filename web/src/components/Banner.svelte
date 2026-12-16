<script lang="ts">
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';

  let {
    tone,
    title,
    children,
    action,
  }: { tone: 'warn' | 'bad'; title: string; children: Snippet; action?: Snippet } = $props();
</script>

<div class="banner {tone}" role={tone === 'bad' ? 'alert' : 'status'}>
  <span class="icon"><Icon name="warning" /></span>
  <div class="body">
    <p class="title">{title}</p>
    <p>{@render children()}</p>
  </div>
  {#if action}{@render action()}{/if}
</div>

<style>
  .banner {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-3) var(--space-4);
    border-radius: var(--radius-m);
  }
  .warn {
    background: var(--warn-soft);
  }
  .bad {
    background: var(--bad-soft);
  }
  .warn .icon {
    color: var(--warn);
  }
  .bad .icon {
    color: var(--bad);
  }
  .body {
    flex: 1 1 14rem;
  }
  .title {
    font-weight: 600;
  }
</style>
