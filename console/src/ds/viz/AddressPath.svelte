<script lang="ts">
  // One address from the browser to its app (E-577, E-587): the name, the
  // certificate and the door on the way. Light runs through what is in place;
  // from where something is missing the thread is still, and red where it broke.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Chain from "./Chain.svelte";
  import { phone } from "../phone.svelte";

  export type Stop = { key: string; icon?: IconName; title: string; note: string; state: "ok" | "wait" | "bad" | "later" };
  let { stops, lead, label, small = false }: { stops: Stop[]; /** The app at the end: the stop without an icon. */ lead: Snippet; label: string; small?: boolean } = $props();
  let w = $state(0);
  // On a narrow card it runs down instead.
  const down = $derived(!small && (w ? w <= 520 : phone.current));
</script>

<div class="way" class:small class:down bind:clientWidth={w} style:--n={stops.length}>
  {#if w}<span class="th"><Chain {down} gap={(small ? 22 : down ? 24 : 32) + (w < 400 ? 3 : 7)} links={stops.slice(1).map((s) => (s.state === "ok" ? "works" : s.state === "bad" ? "cut" : "rest"))} /></span>{/if}
  <ol aria-label={label}>
    {#each stops as s, i (s.key)}
      <li class={s.state} style:--j={i}>
        <span class="o">{#if s.icon}<Icon name={s.icon} size={small ? 18 : 24} />{:else}{@render lead()}{/if}{#if s.state === "wait" || s.state === "bad"}<em aria-hidden="true">!</em>{/if}</span>
        <span class="tx"><b>{s.title}</b><small>{s.note}</small></span>
      </li>
    {/each}
  </ol>
</div>

<style>
  .way {
    --o: 64px;
    position: relative;
  }
  .small {
    --o: 44px;
  }
  .th {
    position: absolute;
    inset: -16px calc(50% / var(--n)) auto;
    height: calc(var(--o) + 32px);
  }
  ol {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 12px;
    padding: 0 6px;
    text-align: center;
  }
  .o {
    position: relative;
    width: var(--o);
    height: var(--o);
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
  }
  .wait .o {
    background: color-mix(in oklab, var(--warn) 16%, var(--bg-page));
    box-shadow: 0 0 26px color-mix(in oklch, var(--warn) 34%, transparent);
  }
  .bad .o {
    background: color-mix(in oklab, var(--bad) 16%, var(--bg-page));
    box-shadow: 0 0 26px color-mix(in oklch, var(--bad) 34%, transparent);
  }
  .later {
    color: var(--mute);
  }
  .later .o {
    background: var(--tint-ink);
    color: var(--mute);
  }
  em {
    position: absolute;
    top: -2px;
    right: -2px;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--warn);
    color: #000;
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 700;
  }
  .bad em {
    background: var(--bad);
  }
  .tx {
    display: grid;
    gap: 2px;
    min-width: 0;
    max-width: 100%;
  }
  b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .down {
    --o: 48px;
  }
  .down .th {
    inset: calc(var(--o) / 2) auto calc(var(--o) / 2) -16px;
    width: calc(var(--o) + 32px);
    height: auto;
  }
  .down ol {
    grid-template-columns: minmax(0, 1fr);
    gap: 32px;
  }
  .down li {
    grid-template-columns: var(--o) minmax(0, 1fr);
    height: var(--o);
    align-items: center;
    align-content: center;
    justify-items: start;
    padding: 0;
    text-align: left;
  }
  @media (prefers-reduced-motion: no-preference) {
    .o {
      animation: pop 0.45s calc(var(--j) * 140ms) var(--ease) both;
    }
  }
  @container sec (max-width: 560px) {
    .small b {
      font-size: var(--t-cap);
    }
    .small small {
      font-size: var(--t-micro);
    }
  }
  /* The small one on a phone: words only where something is missing. */
  @container sec (max-width: 400px) {
    .small li {
      padding: 0 1px;
    }
    .small b {
      font-size: var(--t-micro);
      overflow-wrap: normal;
    }
    .small li:not(.wait, .bad) small {
      display: none;
    }
  }
</style>
