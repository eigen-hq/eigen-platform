<script lang="ts">
  // One address that several people share: the address, the living thread to
  // everyone who reads it, and who answers as it. Where nobody reads it,
  // nothing runs.
  import { initials } from "../../lib/mailview";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "./Thread.svelte";

  let { address, note, people, onopen }: { address: string; note: string; people: { name: string; on: boolean; sends: boolean }[]; onopen: () => void } = $props();
</script>

<button type="button" class="fan" aria-label="{address}, {note}: open" onclick={onopen}>
  <span class="a"><span class="mt neu"><Icon name="mail" /></span><span><b>{address}</b>{" "}<small>{note}</small></span></span>
  <span class="ln"><Thread state={people.some((p) => p.on) ? "works" : "rest"} both={people.some((p) => p.on && p.sends)} /></span>
  <span class="ps">{#each people.slice(0, 6) as p, i (i)}<span class="f" class:off={!p.on} class:sends={p.sends} style:--j={i} title="{p.name}{p.sends ? ', answers as it' : ', reads it'}" data-i={initials(p.name)}></span>{:else}<span class="f none">?</span>{/each}{#if people.length > 6}<small>+{people.length - 6}</small>{/if}</span>
</button>

<style>
  .fan {
    display: grid;
    grid-template-columns: auto minmax(24px, 1fr) auto;
    align-items: center;
    gap: 12px;
    width: calc(100% + 16px);
    margin: 0 -8px;
    padding: 10px 8px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    text-align: left;
    transition: background var(--d1) var(--ease);
  }
  .fan:hover {
    background: var(--tint-ink);
  }
  .a {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .a .mt {
    width: 32px;
    height: 32px;
  }
  .a b {
    display: block;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln {
    display: flex;
  }
  .ps {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .f {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
    animation: pop 0.4s calc(0.5s + var(--j, 0) * 60ms) var(--ease) both;
  }
  .f.sends {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .f.off {
    opacity: 0.6;
  }
  .f.none {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: 0 0 16px color-mix(in oklch, var(--warn) 30%, transparent);
  }
  @container sec (max-width: 400px) {
    .fan {
      grid-template-columns: minmax(0, 1fr);
      gap: 6px;
    }
    .ln {
      display: none;
    }
    .ps {
      padding-left: 44px;
    }
  }
</style>
