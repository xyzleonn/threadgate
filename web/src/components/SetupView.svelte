<script lang="ts">
  import { tick } from 'svelte';
  import { app } from '../lib/app.svelte';
  import { svgSource } from '../lib/forms';
  import type { Setup } from '../lib/types';
  import Button from './Button.svelte';

  // Shown exactly once: the private key is not stored anywhere.
  let { setup }: { setup: Setup } = $props();
  let text: HTMLTextAreaElement | undefined = $state();
  let showText = $state(false);

  function download() {
    const url = URL.createObjectURL(new Blob([setup.config], { type: 'text/plain' }));
    const a = document.createElement('a');
    a.href = url;
    a.download = setup.filename;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  async function copy() {
    // The clipboard API needs HTTPS; inside the tunnel the panel uses HTTP.
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(setup.config);
      app.notify('Konfiguration kopiert');
    } else {
      // Only a visible field can be selected.
      showText = true;
      await tick();
      text?.select();
      app.notify(
        document.execCommand('copy') ? 'Konfiguration kopiert' : 'Bitte von Hand kopieren',
      );
    }
  }
</script>

<p>
  Scanne den Code mit der WireGuard-App. <strong>Er wird nur dieses eine Mal angezeigt.</strong>
</p>
<img src={svgSource(setup.qrSvg)} alt="QR-Code mit der Konfiguration für das neue Gerät" />
<div class="row">
  <Button onclick={download}>Datei herunterladen</Button>
  <Button variant="quiet" onclick={copy}>Text kopieren</Button>
</div>
<details bind:open={showText}>
  <summary>Konfiguration als Text</summary>
  <textarea bind:this={text} readonly rows="9">{setup.config}</textarea>
</details>

<style>
  img {
    display: block;
    width: min(100%, 17rem);
    margin: var(--space-4) auto;
    border-radius: var(--radius-m);
    background: #fff;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--space-2);
  }
  summary {
    display: flex;
    align-items: center;
    min-height: var(--touch);
    color: var(--accent);
    cursor: pointer;
  }
  textarea {
    width: 100%;
    padding: var(--space-3);
    border-radius: var(--radius-s);
    background: var(--sunken);
    font-family: ui-monospace, monospace;
    font-size: 0.75rem;
  }
</style>
