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
  <span
    class="thumb n{options.length} at{options.findIndex((o) => o.value === value)}"
    aria-hidden="true"
  ></span>
  {#each options as o (o.value)}
    <label class:on={value === o.value}>
      <input type="radio" {name} value={o.value} bind:group={value} />
      {o.label}
    </label>
  {/each}
</fieldset>

<style>
  fieldset {
    position: relative;
    display: inline-grid;
    grid-auto-flow: column;
    grid-auto-columns: 1fr;
    padding: 3px;
    background: var(--sunken);
    border-radius: var(--pill);
  }
  .thumb {
    position: absolute;
    top: 3px;
    bottom: 3px;
    left: 3px;
    border-radius: var(--pill);
    background: var(--glass-strong);
    box-shadow:
      inset 0 1px 0 var(--shine),
      0 2px 8px rgb(20 10 60 / 0.16);
    transition: translate var(--pop);
  }
  .n2 {
    width: calc((100% - 6px) / 2);
  }
  .n3 {
    width: calc((100% - 6px) / 3);
  }
  .at1 {
    translate: 100%;
  }
  .at2 {
    translate: 200%;
  }
  label {
    position: relative;
    display: flex;
    justify-content: center;
    align-items: center;
    min-height: var(--touch);
    padding: 0 var(--space-3);
    border-radius: var(--pill);
    color: var(--muted);
    white-space: nowrap;
    cursor: pointer;
    transition: color var(--quick);
  }
  label.on {
    color: var(--text);
    font-weight: 600;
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
