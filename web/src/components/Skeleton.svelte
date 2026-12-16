<script lang="ts">
  let { rows = 3, label = 'Wird geladen' }: { rows?: number; label?: string } = $props();
</script>

<div role="status" aria-label={label}>
  {#each { length: rows }, i (i)}
    <div class="row"><span></span><span></span></div>
  {/each}
</div>

<style>
  .row {
    display: flex;
    justify-content: space-between;
    padding: var(--space-4);
    min-height: 68px;
    align-items: center;
  }
  .row + .row {
    border-top: 1px solid var(--line);
  }
  span {
    height: 12px;
    border-radius: var(--radius-s);
    background: var(--sunken);
    animation: pulse 1.4s ease-in-out infinite;
  }
  span:first-child {
    width: 40%;
  }
  span:last-child {
    width: 18%;
  }
  @keyframes pulse {
    50% {
      opacity: 0.45;
    }
  }
</style>
