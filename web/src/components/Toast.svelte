<script lang="ts">
  import Icon from './Icon.svelte';

  let { message }: { message: string } = $props();
</script>

<div class="toast" role="status"><Icon name="check" />{message}</div>

<style>
  .toast {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-3) var(--space-4);
    border-radius: var(--pill);
    background: var(--text);
    color: var(--bg);
    font-weight: 600;
    box-shadow: var(--shadow);
    transition:
      translate var(--pop),
      opacity var(--quick);
    @starting-style {
      opacity: 0;
      translate: 0 20px;
    }
  }
</style>
