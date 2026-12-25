<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  /** A person (initials), an app (its logo) or an agent (its face), with a word under the name. */
  export type Who = { key: string; name: string; note?: string; kind?: "person" | "app" | "agent"; mark?: Mark; tone?: "warn" | "bad"; dim?: boolean; href?: string };
</script>

<script lang="ts">
  // People, apps and agents side by side, as faces one recognizes. A face
  // leads to its page, or picks itself where the page gives onpick.
  import { initials } from "../../lib/mailview";
  import AppIcon from "../AppIcon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { who, picked, onpick }: { who: Who[]; picked?: string; onpick?: (key: string) => void } = $props();
</script>

{#snippet face(w: Who)}
  <span class="fc {w.tone ?? ''}" class:dim={w.dim} class:sq={w.kind === "app"}>
    {#if w.kind === "app"}<AppIcon title={w.name} mark={w.mark} size={40} />{:else if w.kind === "agent"}<Mascot size={40} ring />{:else}<i data-i={initials(w.name)}></i>{/if}
  </span>
  <b>{w.kind ? w.name : w.name.split(/\s+/)[0]}</b>
  {#if w.note}<small>{w.note}</small>{/if}
{/snippet}

<div class="folk">
  {#each who as w, i (w.key)}
    {#if onpick}<button type="button" class="p" class:on={picked === w.key} aria-pressed={picked === w.key} title={w.name} style:--j={i} onclick={() => onpick(w.key)}>{@render face(w)}</button>
    {:else if w.href}<a class="p" href={w.href} title={w.name} style:--j={i}>{@render face(w)}</a>
    {:else}<span class="p" title={w.name} style:--j={i}>{@render face(w)}</span>{/if}
  {/each}
</div>

<style>
  .folk {
    display: flex;
    flex-wrap: wrap;
    gap: 12px 4px;
    margin: 0 -8px;
  }
  .p {
    width: 84px;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 2px;
    padding: 8px 4px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    text-align: center;
    animation: pop 0.4s calc(0.15s + min(var(--j), 12) * 40ms) var(--ease) both;
    transition: background var(--d1) var(--ease);
  }
  :is(a, button).p:hover {
    background: var(--tint-ink);
  }
  .p.on {
    background: var(--tint2);
  }
  .fc {
    display: grid;
    place-items: center;
    margin-bottom: 4px;
    border-radius: 50%;
  }
  .fc.sq {
    border-radius: 9px;
  }
  .fc i {
    width: 40px;
    height: 40px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-style: normal;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .fc.warn :is(i, :global(.tile)) {
    box-shadow: 0 0 0 1.5px color-mix(in oklch, var(--warn) 70%, transparent), 0 0 16px color-mix(in oklch, var(--warn) 40%, transparent);
  }
  .fc.bad :is(i, :global(.tile)) {
    box-shadow: 0 0 0 1.5px color-mix(in oklch, var(--bad) 70%, transparent), 0 0 16px color-mix(in oklch, var(--bad) 40%, transparent);
  }
  .fc.dim {
    opacity: 0.6;
  }
  b {
    max-width: 100%;
    font-size: var(--t-cap);
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-micro);
    line-height: 1.25;
    color: var(--mute);
    text-wrap: balance;
  }
</style>
