<script lang="ts" generics="T extends string">
  let {
    label,
    options,
    value = $bindable(),
    compact = false,
  }: {
    label: string;
    options: { value: T; label: string; text?: string }[];
    value: T;
    compact?: boolean;
  } = $props();
  const name = $props.id();
</script>

<fieldset class:compact>
  <legend>{label}</legend>
  <div class="options">
    {#each options as o (o.value)}
      <label class:on={value === o.value}>
        <input type="radio" {name} value={o.value} bind:group={value} />
        <span class="title">{o.label}</span>
        {#if o.text}<span class="muted text">{o.text}</span>{/if}
      </label>
    {/each}
  </div>
</fieldset>

<style>
  legend {
    margin-bottom: var(--space-2);
    font-weight: 600;
  }
  .options {
    display: grid;
    gap: var(--space-2);
  }
  .compact .options {
    display: flex;
    flex-wrap: wrap;
  }
  label {
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-height: var(--touch);
    padding: var(--space-2) var(--space-4);
    border: 2px solid transparent;
    border-radius: var(--radius-m);
    background: var(--sunken);
    cursor: pointer;
    transition:
      border-color var(--quick),
      background var(--quick),
      scale var(--pop);
  }
  label:active {
    scale: 0.97;
  }
  label.on {
    border-color: var(--accent);
    background: var(--accent-soft);
  }
  label:has(:focus-visible) {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
  .title {
    font-weight: 600;
  }
  .text {
    font-size: var(--text-s);
  }
</style>
