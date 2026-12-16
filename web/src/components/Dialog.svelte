<script lang="ts">
  import type { Snippet } from 'svelte';

  let {
    open = $bindable(false),
    title,
    children,
    actions,
    onclose,
  }: {
    open?: boolean;
    title: string;
    children: Snippet;
    actions?: Snippet;
    onclose?: () => void;
  } = $props();
  const id = $props.id();
  let dialog: HTMLDialogElement;

  $effect(() => {
    if (open && !dialog.open) dialog.showModal();
    else if (!open && dialog.open) dialog.close();
  });
</script>

<dialog bind:this={dialog} aria-labelledby={id} onclose={() => ((open = false), onclose?.())}>
  <h2 {id}>{title}</h2>
  <div class="body">{@render children()}</div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</dialog>

<style>
  /* A sheet from the bottom on phones, a popover in the middle on desktops. */
  dialog {
    margin: auto auto 0;
    width: 100%;
    max-width: 100%;
    max-height: 92dvh;
    padding: var(--space-6) var(--space-6) max(var(--space-6), env(safe-area-inset-bottom));
    border: 0;
    border-radius: var(--radius-l) var(--radius-l) 0 0;
    background: var(--glass-strong);
    backdrop-filter: blur(48px) saturate(190%);
    color: var(--text);
    box-shadow:
      inset 0 1px 0 var(--shine),
      inset 0 0 0 1px var(--rim),
      0 24px 60px -16px rgb(10 5 40 / 0.45);
    opacity: 0;
    translate: 0 100%;
    transition:
      translate var(--motion),
      opacity var(--quick),
      scale var(--motion),
      display var(--motion) allow-discrete,
      overlay var(--motion) allow-discrete;
  }
  dialog[open] {
    opacity: 1;
    translate: 0 0;
    @starting-style {
      opacity: 0;
      translate: 0 100%;
    }
  }
  dialog::backdrop {
    background: rgb(12 6 35 / 0);
    transition:
      background var(--motion),
      display var(--motion) allow-discrete,
      overlay var(--motion) allow-discrete;
  }
  dialog[open]::backdrop {
    background: rgb(12 8 30 / 0.28);
    backdrop-filter: blur(3px);
    @starting-style {
      background: rgb(12 6 35 / 0);
    }
  }
  @media (min-width: 640px) {
    dialog {
      margin: auto;
      width: 28rem;
      border-radius: var(--radius-l);
      translate: 0 16px;
      scale: 0.94;
    }
    dialog[open] {
      scale: 1;
      @starting-style {
        translate: 0 16px;
        scale: 0.94;
      }
    }
  }
  .body {
    margin-top: var(--space-4);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-6);
  }
</style>
