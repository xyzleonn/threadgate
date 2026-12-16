<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements';

  let {
    label,
    value = $bindable(''),
    error,
    hint,
    type = 'text',
    ...rest
  }: {
    label: string;
    value?: string;
    error?: string;
    hint?: string;
    type?: 'text' | 'password';
  } & Omit<HTMLInputAttributes, 'value' | 'type'> = $props();
  const id = $props.id();
</script>

<div class="field">
  <label for={id}>{label}</label>
  <input
    {id}
    {type}
    bind:value
    {...rest}
    aria-invalid={error ? 'true' : undefined}
    aria-describedby={error || hint ? `${id}-note` : undefined}
  />
  {#if error}
    <p id="{id}-note" class="error">{error}</p>
  {:else if hint}
    <p id="{id}-note" class="muted">{hint}</p>
  {/if}
</div>

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  label {
    font-weight: 550;
  }
  input {
    min-height: var(--touch);
    padding: 0 var(--space-3);
    border: 1px solid var(--line-strong);
    color: var(--text);
    border-radius: var(--radius-m);
    background: var(--sunken);
    font-size: 1rem; /* stops iOS from zooming */
  }
  input[aria-invalid] {
    border-color: var(--bad);
  }
  p {
    font-size: var(--text-s);
  }
  .error {
    color: var(--bad);
  }
</style>
