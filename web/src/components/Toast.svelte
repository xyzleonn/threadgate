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
    border-radius: var(--radius-m);
    background: var(--text);
    color: var(--bg);
    font-weight: 550;
  }
</style>
