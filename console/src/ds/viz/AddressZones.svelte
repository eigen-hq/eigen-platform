<script lang="ts">
  // The cell's addresses as nested zones (E-552): open to anyone outside,
  // with a sign-in inside it, only the company's network at the core. An
  // address is a card that opens its detail; a card that waits says so.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";

  type Card = { key: string; host: string; what: string; note: string; warn?: boolean };
  let {
    zones,
    lead,
    onopen,
    add,
  }: {
    /** Outermost first. */
    zones: { icon: IconName; title: string; note: string; cards: Card[] }[];
    lead: Snippet<[string]>;
    onopen: (key: string) => void;
    /** The card that adds an address, in the second zone. */
    add?: { title: string; note: string; onclick: () => void };
  } = $props();
</script>

{#snippet zone(i: number)}
  {@const z = zones[i]!}
  <div class="zn-z z{i}">
    <div class="zn-l"><Icon name={z.icon} size={15} /><b>{z.title}</b><span>{z.note}</span></div>
    <div class="zn-p">
      {#each z.cards as c (c.key)}
        <button type="button" class="zn-a" onclick={() => onopen(c.key)} aria-label="{c.host}: open the details">
          {@render lead(c.key)}
          <span class="nm"><b>{c.host}</b><small>{c.what}</small></span>
          {#if c.note}<span class="pz" class:warn={c.warn} title={c.warn ? undefined : `certificate valid until ${c.note}`}>{#if c.warn}<i></i>{:else}<Icon name="lock" size={13} />{/if}{c.note}</span>{/if}
        </button>
      {:else}
        {#if !(i === 1 && add)}<span class="zn-0">No address</span>{/if}
      {/each}
      {#if i === 1 && add}
        <button type="button" class="zn-a gh" onclick={add.onclick}><span class="mt neu"><Icon name="plus" /></span><span class="nm"><b>{add.title}</b><small>{add.note}</small></span></button>
      {/if}
    </div>
    {#if i + 1 < zones.length}{@render zone(i + 1)}{/if}
  </div>
{/snippet}

<div class="dsec zn" role="group" aria-label="Addresses by how open they are">{#if zones.length}{@render zone(0)}{/if}</div>

<style>
  .zn-z {
    display: grid;
    gap: var(--s3);
    padding: var(--s4);
    border-radius: calc(var(--r-lg) - 4px);
    min-width: 0;
  }
  /* The further in, the better lit: what only the company reaches lies in its own light. */
  .z0 {
    background: var(--tint-ink);
  }
  .z1 {
    background: var(--bg-page);
  }
  .z2 {
    background: var(--surface);
  }
  :global(:root[data-lv]) .z2 {
    box-shadow: 0 0 34px color-mix(in oklch, var(--g2) 26%, transparent);
  }
  .zn-l {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 8px;
    font-size: var(--t-sm);
  }
  .zn-l b {
    font-weight: 600;
  }
  .zn-l span {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .zn-p {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  .zn-a {
    display: flex;
    align-items: center;
    gap: 12px;
    flex: 1 1 230px;
    max-width: 360px;
    min-width: 0;
    padding: 12px 16px 12px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    transition: box-shadow var(--d1) var(--ease);
  }
  .z1 > .zn-p > .zn-a {
    background: var(--surface);
  }
  .zn-a:hover,
  .zn-a:focus-visible {
    outline: 0;
    box-shadow: 0 0 0 4px var(--tint2);
  }
  .zn-a :global(.tile) {
    --ts: 36px;
    position: relative;
    transform: none;
    flex: none;
  }
  .zn-a .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    flex: none;
  }
  .z0 > .zn-p > .zn-a :global(.mt.neu) {
    background: var(--surface);
  }
  .nm {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 1px;
  }
  .nm b {
    font-size: var(--t-body);
    font-weight: 600;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .pz {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
    color: var(--mute);
    white-space: nowrap;
  }
  .pz.warn {
    color: var(--ink);
  }
  .pz i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }
  .zn-a.gh,
  .z1 > .zn-p > .zn-a.gh {
    background: var(--tint-ink);
  }
  .gh .mt.neu {
    background: var(--surface);
  }
  .zn-0 {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  @container sheet (max-width: 750px) {
    .zn-z {
      padding: var(--s3);
    }
    .zn-a {
      flex-basis: 100%;
      max-width: none;
    }
  }
  /* On a phone three frames in each other take little: the names need the width. */
  @media (max-width: 720px) {
    .zn.dsec {
      padding: 0;
    }
    .zn-z {
      padding: var(--s3) 6px 6px;
    }
    .zn-l,
    .zn-0 {
      padding-inline: 8px;
    }
    .zn-a {
      flex-basis: 100%;
      max-width: none;
      padding-right: 12px;
    }
    .nm b {
      white-space: normal;
      overflow-wrap: anywhere;
    }
  }
</style>
