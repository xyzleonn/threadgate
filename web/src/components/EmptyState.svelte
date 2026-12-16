<script lang="ts">
  import type { Snippet } from 'svelte';

  let { title, text, action }: { title: string; text: string; action?: Snippet } = $props();
</script>

<div class="empty">
  <h2>{title}</h2>
  <p class="muted">{text}</p>
  {#if action}{@render action()}{/if}
</div>

<style>
  .empty {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-12) var(--space-6);
    text-align: center;
  }
  h2 {
    font-size: var(--text-l);
  }
  p {
    max-width: 24rem;
  }
</style>
