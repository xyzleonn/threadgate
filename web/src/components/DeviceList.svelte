<script lang="ts">
  import { formatBytes, formatRate, statusText } from '../lib/format';
  import type { Device } from '../lib/types';
  import Icon from './Icon.svelte';

  let { devices, now, onmore }: { devices: Device[]; now: Date; onmore?: (d: Device) => void } =
    $props();
</script>

<ul class:panel={!!onmore} class:compact={!onmore}>
  {#each devices as d (d.ipv4)}
    <li class:paused={d.status === 'paused'}>
      <span class="kind"><Icon name={d.kind} /></span>
      <div class="name">
        <p class="title">
          <span class="truncate">{d.name}</span>
          {#if !d.managed}<span class="locked" title="Fest in wg0.conf, nicht änderbar">
              <Icon name="lock" size={14} /><span class="sr-only">nicht änderbar</span>
            </span>{/if}
        </p>
        <p class="status muted">
          <i class={d.status} aria-hidden="true"></i>{statusText(d.status, d.lastHandshakeAt, now)}
        </p>
      </div>
      <p class="ip muted">{d.ipv4}</p>
      <p class="traffic">
        {#if d.status === 'active'}
          <span><Icon name="down" size={14} />{formatRate(d.txRate)}</span>
          <span class="muted"><Icon name="up" size={14} />{formatRate(d.rxRate)}</span>
        {:else}
          <span class="muted">{formatBytes(d.txBytesTotal + d.rxBytesTotal)} gesamt</span>
        {/if}
      </p>
      {#if d.managed && onmore}
        <button type="button" onclick={() => onmore(d)} aria-label="Aktionen für {d.name}">
          <Icon name="more" />
        </button>
      {/if}
    </li>
  {/each}
</ul>

<style>
  li {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr) auto var(--touch);
    align-items: center;
    gap: var(--space-1) var(--space-3);
    padding: var(--space-3) var(--space-2) var(--space-3) var(--space-4);
    min-height: 68px;
  }
  li {
    transition:
      opacity var(--motion),
      translate var(--motion);
    @starting-style {
      opacity: 0;
      translate: 0 10px;
    }
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .kind {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--sunken);
    box-shadow: inset 0 1px 0 var(--rim);
  }
  .paused .kind,
  .paused .title {
    opacity: 0.6;
  }
  .title {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-weight: 550;
  }
  .truncate {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .locked {
    display: inline-flex;
    color: var(--muted);
  }
  .status {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    font-size: var(--text-s);
  }
  i {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    border: 1.5px solid var(--line-strong);
  }
  i.active {
    background: var(--ok);
    border-color: var(--ok);
  }
  i.paused {
    border-color: var(--warn);
    background: var(--warn);
    border-radius: 2px;
  }
  .ip {
    display: none;
    font-size: var(--text-s);
  }
  .traffic {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    font-size: var(--text-s);
    white-space: nowrap;
  }
  .traffic span {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }
  button {
    display: grid;
    place-items: center;
    width: var(--touch);
    height: var(--touch);
    border-radius: var(--pill);
    color: var(--muted);
    cursor: pointer;
  }
  button:hover {
    background: var(--sunken);
  }
  @media (min-width: 900px) {
    li {
      grid-template-columns: 36px minmax(0, 1fr) 8rem 9rem var(--touch);
    }
    .ip {
      display: block;
    }
  }

  .compact li {
    grid-template-columns: 42px minmax(0, 1fr) auto;
    padding: 18px 0;
    gap: 12px;
  }
  .compact .ip {
    display: none;
  }
  .compact .kind {
    width: 42px;
    height: 42px;
    border-radius: 13px;
    background: var(--bg);
    box-shadow: none;
  }
  .compact .title {
    font-weight: 650;
  }
  .compact .status {
    margin-top: 3px;
  }
  .compact i.active {
    background: #24c891;
    border: 0;
  }
  @media (max-width: 600px) {
    .compact li {
      padding: 12px 0;
      gap: 9px;
      grid-template-columns: 36px minmax(0, 1fr) auto;
    }
    .compact .kind {
      width: 36px;
      height: 36px;
    }
    .compact .title {
      font-size: 0.875rem;
    }
  }
</style>
