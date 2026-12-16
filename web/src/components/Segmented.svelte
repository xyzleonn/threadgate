<script lang="ts" generics="T extends string">
  let {
    label,
    options,
    value = $bindable(),
  }: { label: string; options: { value: T; label: string }[]; value: T } = $props();
  const name = $props.id();
</script>

<fieldset>
  <legend class="sr-only">{label}</legend>
  {#each options as o (o.value)}
    <label class:on={value === o.value}>
      <input type="radio" {name} value={o.value} bind:group={value} />
      {o.label}
    </label>
  {/each}
</fieldset>

<style>
  fieldset {
    display: inline-flex;
    padding: 2px;
    background: var(--sunken);
    border-radius: var(--radius-m);
  }
  label {
    display: flex;
    align-items: center;
    min-height: var(--touch);
    padding: 0 var(--space-3);
    border-radius: calc(var(--radius-m) - 2px);
    color: var(--muted);
    cursor: pointer;
    transition: background var(--motion);
  }
  label.on {
    background: var(--surface);
    color: var(--text);
    font-weight: 550;
    box-shadow: 0 1px 2px rgb(0 0 0 / 0.14);
  }
  label:has(:focus-visible) {
    outline: 2px solid var(--accent);
  }
  input {
    position: absolute;
    opacity: 0;
    pointer-events: none;
  }
</style>
