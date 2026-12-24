<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  import type { Mark } from "../../lib/logos";
  /** What goes over: rest, nothing moves yet; runs, light runs along it; waits, it stays for now. */
  export type Load = { key: string; icon: IconName; title: string; note: string; state: "rest" | "runs" | "waits" };
</script>

<script lang="ts">
  // A company on its way from one place to another (E-960): the old place on
  // the left, what comes along in the middle, and the cell on the right,
  // whose ring fills with what is here. Light runs along what moves right
  // now. On a phone it is read downward.
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Wires from "./Wires.svelte";

  let { from, to, loads, percent, done = false, label }: { from: { title: string; note: string; marks: { title: string; mark?: Mark }[] }; to: { title: string; note: string }; loads: Load[]; /** How much of it is here; none before anything moves. */ percent?: number; done?: boolean; label: string } = $props();
  const id = $props.id();
  const R = 66, LEN = 2 * Math.PI * R;
  const state = (l: Load) => (l.state === "runs" ? "works" : "rest");
</script>

<div class="pw"><div class="pass" role={label ? "img" : undefined} aria-label={label || undefined}>
  <Wires mid wires={loads.flatMap((l) => [{ from: "old", to: l.key, state: state(l), dashed: l.state === "waits" }, ...(l.state === "waits" ? [] : [{ from: l.key, to: "here", state: state(l) } as const])])} />
  <div class="end old">
    <span class="o" class:pile={from.marks.length > 1} data-at="old">{#each from.marks as m, j (m.title)}<span class="t" style:--j={j}><AppIcon title={m.title} mark={m.mark} size={52} /></span>{/each}</span>
    <span class="w"><b>{from.title}</b><small>{from.note}</small></span>
  </div>
  <div class="loads">
    {#each loads as l, i (l.key)}
      <div class="load {l.state}" data-at={l.key} style:--i={i}>
        <span class="ic"><Icon name={l.icon} size={18} /></span>
        <span class="w"><b>{l.title}</b><small>{l.note}</small></span>
      </div>
    {/each}
  </div>
  <div class="end new">
    <span class="ring" class:done data-at="here">
      <svg viewBox="0 0 160 160" aria-hidden="true">
        <defs><linearGradient id="{id}g" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="var(--g1, var(--ok))" /><stop offset="1" stop-color="var(--g2, var(--accent))" /></linearGradient></defs>
        <circle cx="80" cy="80" r={R} class="bed" />
        {#if percent}<circle cx="80" cy="80" r={R} class="full" stroke="url(#{id}g)" stroke-dasharray="{(LEN * percent) / 100} {LEN}" transform="rotate(-90 80 80)" />{/if}
      </svg>
      <span class="in">{#if done}<Icon name="check" size={40} />{:else if percent === undefined}<Icon name="home" size={40} />{:else}<b>{percent}<i>%</i></b>{/if}</span>
    </span>
    <span class="w"><b>{to.title}</b><small>{to.note}</small></span>
  </div>
</div></div>

<style>
  .pw {
    container: pass / inline-size;
    border-radius: calc(var(--r-lg) - 8px);
    background: var(--bg-page);
  }
  .pass {
    position: relative;
    display: grid;
    grid-template-columns: 140px minmax(200px, 260px) 180px;
    justify-content: space-between;
    align-items: center;
    padding: var(--s6) clamp(16px, 5cqi, 56px);
  }
  .end {
    display: grid;
    justify-items: center;
    gap: 14px;
    text-align: center;
  }
  .o {
    position: relative;
    display: grid;
    place-items: center;
    width: 96px;
    height: 96px;
    border-radius: 28px;
    background: var(--surface);
  }
  .o .t {
    display: inline-flex;
  }
  .pile .t {
    grid-area: 1 / 1;
    border-radius: 12px;
    box-shadow: 0 0 0 2px var(--surface);
    transform: translate(calc((var(--j) - 0.5) * 24px), calc((var(--j) - 0.5) * 8px)) rotate(calc((var(--j) - 0.5) * 12deg));
  }
  .loads {
    display: grid;
    gap: 10px;
  }
  .load {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 14px 10px 10px;
    border-radius: var(--r-md);
    background: var(--surface);
    transition: background var(--d2) var(--ease);
  }
  .load.waits {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .ic {
    flex: none;
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .w {
    min-width: 0;
  }
  .w b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    font-variant-numeric: tabular-nums;
  }
  .w small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
    text-wrap: balance;
  }
  .ring {
    position: relative;
    display: grid;
    place-items: center;
    width: 160px;
    height: 160px;
  }
  .ring svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
    fill: none;
  }
  .ring circle {
    stroke-width: 10;
  }
  .bed {
    stroke: color-mix(in oklch, var(--ink) 10%, transparent);
  }
  .full {
    stroke-linecap: round;
    transition: stroke-dasharray 1.2s var(--ease);
  }
  :global(:root[data-lv]) .full {
    filter: drop-shadow(0 0 10px color-mix(in oklch, var(--g2) 55%, transparent));
  }
  .in {
    display: grid;
    place-items: center;
  }
  .in > b {
    font-size: var(--t-num);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1;
    font-variant-numeric: tabular-nums;
  }
  .in i {
    margin-left: 2px;
    font-size: 0.5em;
    font-style: normal;
    font-weight: 600;
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .load {
      animation: rise 0.5s calc(var(--i) * 80ms) var(--ease) backwards;
    }
  }
  @container pass (max-width: 640px) {
    .pass {
      grid-template-columns: 104px minmax(150px, 190px) 124px;
      padding: var(--s5);
    }
    .old .o {
      width: 84px;
      height: 84px;
    }
    .ring {
      width: 124px;
      height: 124px;
    }
  }
  /* Downward where three columns do not fit: the old place, what comes along two by two, the cell. */
  @container pass (max-width: 500px) {
    .pass {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s6);
    }
    .loads {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .load {
      flex-direction: column;
      align-items: flex-start;
      gap: 8px;
      padding: 10px;
    }
    /* Its name above it, out of the way of what leaves it. */
    .old .w {
      order: -1;
    }
    .ring {
      width: 160px;
      height: 160px;
    }
  }
</style>
