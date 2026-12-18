<script lang="ts">
  // One address from the browser to its app (E-577): the name, the
  // certificate and the door on the way. The line runs through what is in
  // place and breaks off where something is missing; a spark travels it once.
  import type { Snippet } from "svelte";
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  export type Stop = { key: string; icon?: IconName; title: string; note: string; state: "ok" | "wait" | "bad" | "later" };
  let { stops, lead, label, small = false }: { stops: Stop[]; /** The app at the end: the stop without an icon. */ lead: Snippet; label: string; small?: boolean } = $props();
  const reached = $derived.by(() => {
    const i = stops.findIndex((s) => s.state !== "ok");
    return i < 0 ? stops.length - 1 : i;
  });
</script>

<ol class="pth" class:small aria-label={label} style:--n={stops.length} style:--to={reached}>
  {#each stops as s, i (s.key)}
    <li class={s.state} style:--j={i}>
      <span class="o">{#if s.icon}<Icon name={s.icon} size={small ? 18 : 24} />{:else}{@render lead()}{/if}{#if s.state === "wait" || s.state === "bad"}<em aria-hidden="true">!</em>{/if}</span>
      <span class="tx"><b>{s.title}</b><small>{s.note}</small></span>
    </li>
  {/each}
</ol>

<style>
  .pth {
    --o: 64px;
    position: relative;
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .small {
    --o: 44px;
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
  /* The way from the stop before. */
  li:not(:first-child)::before {
    content: "";
    position: absolute;
    top: calc(var(--o) / 2 - 1.5px);
    right: calc(50% + var(--o) / 2 + 6px);
    width: calc(100% - var(--o) - 12px);
    height: 3px;
    border-radius: 2px;
    background: var(--viz);
    transform-origin: left;
  }
  li:is(.wait, .bad, .later):not(:first-child)::before {
    background: repeating-linear-gradient(90deg, var(--hl3) 0 6px, transparent 6px 12px);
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
    box-shadow: inset 0 0 0 2px var(--warn);
  }
  .bad .o {
    box-shadow: inset 0 0 0 2px var(--bad);
  }
  .later {
    color: var(--mute);
  }
  .later .o {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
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
  @media (prefers-reduced-motion: no-preference) {
    .o {
      animation: pop 0.45s calc(var(--j) * 140ms) var(--ease) both;
    }
    li:not(:first-child)::before {
      animation: growx 0.35s calc(var(--j) * 140ms - 60ms) var(--ease) both;
    }
    .pth::after {
      content: "";
      position: absolute;
      top: calc(var(--o) / 2 - 5px);
      left: calc(50% / var(--n));
      width: 10px;
      height: 10px;
      margin-left: -5px;
      border-radius: 50%;
      background: var(--viz);
      box-shadow: 0 0 0 5px color-mix(in oklch, var(--viz) 18%, transparent);
      opacity: 0;
      animation: spark 1.5s 0.9s var(--ease) 1;
      pointer-events: none;
    }
  }
  @keyframes spark {
    0% {
      opacity: 0;
      left: calc(50% / var(--n));
    }
    12%,
    80% {
      opacity: 1;
    }
    100% {
      opacity: 0;
      left: calc((var(--to) + 0.5) * 100% / var(--n));
    }
  }
  /* On a narrow card it runs down instead. */
  @container sec (max-width: 560px) {
    .pth:not(.small) {
      --o: 48px;
      grid-template-columns: minmax(0, 1fr);
      gap: 20px;
    }
    .pth:not(.small) li {
      grid-template-columns: var(--o) minmax(0, 1fr);
      align-items: center;
      justify-items: start;
      padding: 0;
      text-align: left;
    }
    .pth:not(.small) li:not(:first-child)::before {
      top: -17px;
      right: auto;
      left: calc(var(--o) / 2 - 1.5px);
      width: 3px;
      height: 14px;
      transform-origin: top;
      animation-name: growy;
    }
    .pth:not(.small) li:is(.wait, .bad, .later):not(:first-child)::before {
      background: repeating-linear-gradient(180deg, var(--hl3) 0 4px, transparent 4px 7px);
    }
    .pth:not(.small)::after {
      display: none;
    }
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
