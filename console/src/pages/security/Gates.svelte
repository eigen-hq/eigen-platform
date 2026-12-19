<script lang="ts">
  // The protections as gates in the wall of the house (E-541, E-577): what
  // comes to each, and whether it gets through. A closed gate stops it, an
  // open one lets it walk in or out, a narrow one lets only so much through.
  // The switch sits in the gate; a number changes how wide it is.
  import type { Snippet } from "svelte";
  import { GUARDS, isOn, type Field, type Guard, type Settings } from "../../lib/protections";
  import Icon from "../../ds/Icon.svelte";
  import { critter } from "../../ds/viz/critter";
  import Switch from "../deploy/Switch.svelte";

  let {
    s,
    only,
    admin,
    caught = 0,
    busy = "",
    most,
    value,
    onflip,
    oninput,
    after,
  }: {
    s: Settings;
    /** Only these, such as the gates for mail. */
    only?: Guard["key"][];
    admin: boolean;
    /** How many attackers it caught today: they stand at the first gate. */
    caught?: number;
    busy?: string;
    /** What whoever hosts the cell allows at most; 0 for no ceiling. */
    most: (f: Field) => number;
    /** A number as it is typed now. */
    value: (f: Field) => string;
    onflip: (g: Guard) => void;
    oninput: (f: Field, v: string) => void;
    /** What stands under a gate: a question, a receipt, a failure. */
    after: Snippet<[Guard]>;
  } = $props();

  const guards = $derived(GUARDS.filter((g) => !only || only.includes(g.key)));
  const sides = $derived((["in", "out"] as const).map((side) => ({ side, list: guards.filter((g) => g.side === side) })).filter((x) => x.list.length));
  const held = (g: Guard) => g.fields.some((f) => most(f.key) > 0);
  // Who stands at a closed gate: as many as were caught where that is counted.
  const crowd = (g: Guard) => (g.key === "bans" ? Math.min(caught, 14) : 4);
  // How wide a narrow gate is: the usual limit a third, ten times more half of it.
  function wide(g: Guard): number {
    const f = g.fields.at(-1)!.key, usual = Number(g.on[f]) || 1;
    return Math.min(34, Math.max(3, 4 + 8 * Math.log10(1 + (9 * Number(value(f))) / usual)));
  }
  const thick = (a: number, b: number) => `M0 ${22 - a / 2}C30 ${22 - a / 2} 30 ${22 - b / 2} 60 ${22 - b / 2}H100V${22 + b / 2}H60C30 ${22 + b / 2} 30 ${22 + a / 2} 0 ${22 + a / 2}Z`;
  let told = $state("");
</script>

{#snippet who(g: Guard, i: number)}
  {#if g.side === "in"}<svg class="cr" class:hollow={g.key === "communityBlocklist"} viewBox="0 0 24 24" aria-hidden="true"><path d={critter(`${g.key}${i}`, 12, 12, 9)} /><path class="e" d="M9.5 10.5v3M14.5 10.5v3" /></svg>
  {:else}<span class="ob" aria-hidden="true"><Icon name={g.key === "mailHold" ? "mail" : "search"} size={13} /></span>{/if}
{/snippet}

{#snippet label(g: Guard, on: boolean)}
  <div class="lb">
    <button type="button" class="nm" aria-expanded={told === g.key} onclick={() => (told = told === g.key ? "" : g.key)}>{g.what}{#if g.key === "bans" && caught}<em>{caught}</em>{/if}</button>
    {#if on && g.fields.length}
      <div class="nums">
        {#each g.fields as f (f.key)}<label title={most(f.key) ? `at most ${most(f.key).toLocaleString("en")}` : undefined}>{#if admin}<input type="text" inputmode="numeric" size={Math.max(3, Number(value(f.key)).toLocaleString("en").length)} value={Number(value(f.key)).toLocaleString("en")} aria-label="{g.label}: {f.unit}" oninput={(e) => oninput(f.key, e.currentTarget.value.replace(/\D/g, ""))} />{:else}<b>{Number(value(f.key)).toLocaleString("en")}</b>{/if}<span>{f.unit}</span></label>{/each}
      </div>
    {/if}
  </div>
{/snippet}

<!-- What comes to the gate, up against the wall. -->
{#snippet near(g: Guard, on: boolean)}
  <div class="half near">
    {@render label(g, on)}
    <div class="lane">
      {#if g.way === "narrow"}<svg class="band" viewBox="0 0 100 44" preserveAspectRatio="none" aria-hidden="true"><path d={thick(on ? wide(g) : 34, 34)} /></svg>
      {:else}<div class="crowd">{#each Array.from({ length: crowd(g) }) as _, i (i)}<i style:--j={i}>{@render who(g, i)}</i>{/each}</div>{/if}
    </div>
  </div>
{/snippet}

<!-- What gets through it. -->
{#snippet far(g: Guard, on: boolean)}
  <div class="half far">
    <div class="lane">
      {#if g.way === "narrow"}<svg class="band" viewBox="0 0 100 44" preserveAspectRatio="none" aria-hidden="true"><path d={thick(on ? wide(g) : 34, on ? wide(g) : 34)} /></svg>
      {:else if !on}<div class="walk">{#each [0, 1, 2, 3] as i (i)}<i style:--j={i}>{@render who(g, i)}</i>{/each}</div>{/if}
    </div>
  </div>
{/snippet}

<div class="gates">
  {#each sides as { side, list } (side)}
    <div class="side {side}">
      <div class="ends"><span><Icon name="globe" size={16} />Outside</span><span><Icon name="home" size={16} />Your house</span></div>
      {#each list as g, i (g.key)}
        {@const on = isOn(s, g.key)}
        <div class="g {g.side} {g.way}" class:on class:gap={!on && !g.extra} class:extra={g.extra} style:--i={i} role="group" aria-label="{g.label}: {on ? 'on' : 'off'}">
          {#if g.side === "in"}{@render near(g, on)}{:else}{@render far(g, on)}{/if}
          <div class="wall">
            <span class="sw1">{#if admin}<Switch {on} label={g.label} disabled={busy === g.key || (on && held(g))} onflip={() => onflip(g)} />{:else}<i class="st"><Icon name={on ? "lock" : "out"} size={14} /></i>{/if}</span>
          </div>
          {#if g.side === "in"}{@render far(g, on)}{:else}{@render near(g, on)}{/if}
          <div class="af">
            {#if told === g.key}<p class="told">{on || g.extra ? g.does : g.risk}{#if held(g)} Whoever hosts your cell keeps it on.{/if}</p>{/if}
            {@render after(g)}
          </div>
        </div>
      {/each}
    </div>
  {/each}
</div>

<style>
  .gates {
    display: grid;
    gap: var(--s5);
    container: gates / inline-size;
  }
  .ends {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    margin-bottom: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ends span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .ends span:last-child {
    justify-self: end;
  }
  .g {
    --c: var(--ink);
    display: grid;
    grid-template-columns: minmax(0, 1fr) 64px minmax(0, 1fr);
    align-items: center;
    /* The inside of the house is lighter than what is outside. */
    background: linear-gradient(90deg, transparent 50%, var(--bg-page) 50%);
  }
  .g:first-of-type {
    border-radius: 0 var(--r-lg) 0 0;
  }
  .g:last-child {
    border-radius: 0 0 var(--r-lg) 0;
  }
  .gap {
    --c: var(--warn);
  }
  .wall {
    position: relative;
    display: grid;
    place-items: center;
    align-self: stretch;
    min-height: 64px;
  }
  /* The wall: whole where a gate is closed, with a hole where it is open. */
  .wall::before {
    content: "";
    position: absolute;
    inset: 0 calc(50% - 4px);
    background: var(--ink);
  }
  .g:not(.on) .wall::before {
    background: linear-gradient(var(--ink) 0 8px, transparent 8px calc(100% - 8px), var(--ink) calc(100% - 8px));
  }
  .g:not(.on).gap .wall::before {
    background: linear-gradient(var(--ink) 0 8px, transparent 8px calc(100% - 8px), var(--ink) calc(100% - 8px));
  }
  .sw1 {
    position: relative;
    display: grid;
    padding: 4px;
    border-radius: var(--r-pill);
    background: var(--surface);
    box-shadow: 0 0 0 2px var(--ink);
  }
  .gap .sw1 {
    box-shadow: 0 0 0 2px var(--warn);
  }
  .extra:not(.on) .sw1 {
    box-shadow: 0 0 0 2px var(--hl3);
  }
  .st {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
  }
  .half {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
  }
  .in .near {
    padding-left: 0;
  }
  .out .near {
    flex-direction: row-reverse;
    padding-right: 16px;
  }
  .lane {
    position: relative;
    flex: 1 1 0;
    min-width: 0;
    height: 48px;
    container-type: inline-size;
  }
  .lb {
    flex: 0 1 auto;
    display: grid;
    gap: 4px;
    min-width: 0;
  }
  .out .lb {
    justify-items: end;
  }
  .out .nm {
    text-align: right;
  }
  .nm {
    display: inline-flex;
    align-items: baseline;
    gap: 8px;
    padding: 2px 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 600;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  .nm:hover {
    text-decoration: underline dotted;
    text-underline-offset: 4px;
  }
  .nm em {
    font-style: normal;
    font-size: var(--t-title);
    font-variant-numeric: tabular-nums;
  }
  .nums {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 12px;
  }
  .out .nums {
    justify-content: flex-end;
  }
  .nums label {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nums input {
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--line);
    border-radius: var(--r-sm, 8px);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    text-align: right;
    field-sizing: content;
  }
  .nums b {
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .crowd {
    position: absolute;
    inset: 0 4px;
    display: flex;
    flex-wrap: wrap;
    align-content: center;
    gap: 2px;
  }
  .in .crowd {
    justify-content: flex-end;
    padding-left: 40%;
    right: -14px;
  }
  .out .crowd {
    justify-content: flex-start;
    padding-right: 40%;
    left: -14px;
  }
  .crowd i,
  .walk i {
    display: block;
    width: 22px;
    height: 22px;
  }
  .cr {
    display: block;
    width: 22px;
    height: 22px;
    stroke-linejoin: round;
  }
  .cr path {
    fill: var(--c);
    stroke: var(--c);
    stroke-width: 2.4;
  }
  .cr.hollow path:first-child {
    fill: none;
  }
  .cr .e {
    stroke: var(--surface);
    stroke-width: 2.2;
    stroke-linecap: round;
  }
  .cr.hollow .e {
    stroke: var(--c);
  }
  .ob {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 50%;
    background: var(--c);
    color: var(--bg-page);
  }
  .walk i {
    position: absolute;
    top: 13px;
    left: calc(6cqw + var(--j) * 24cqw);
  }
  .band {
    pointer-events: none;
    position: absolute;
    inset: 2px 0;
    width: 100%;
    height: 44px;
  }
  .out .near .band {
    left: -32px;
    width: calc(100% + 32px);
  }
  .out .far .band {
    right: -32px;
    width: calc(100% + 32px);
    transform: scaleX(-1);
  }
  .band path {
    fill: color-mix(in oklch, var(--viz) 26%, transparent);
    transition: d var(--d2) var(--ease);
  }
  .far .band path {
    fill: color-mix(in oklch, var(--viz) 60%, transparent);
  }
  .gap .far .band path,
  .gap .near .band path {
    fill: color-mix(in oklch, var(--warn) 70%, transparent);
  }
  .af {
    grid-column: 1 / -1;
    padding: 0 16px;
  }
  .af:not(:empty) {
    background: var(--surface);
  }
  .told {
    margin: 4px 0 10px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .in .crowd i {
      animation: queue 0.6s calc(0.2s + var(--i) * 80ms + var(--j) * 30ms) var(--ease) backwards;
    }
    .out .crowd i {
      animation: queue2 0.6s calc(0.2s + var(--i) * 80ms + var(--j) * 30ms) var(--ease) backwards;
    }
    @keyframes queue {
      from {
        opacity: 0;
        transform: translateX(-60px);
      }
      70% {
        transform: translateX(4px);
      }
    }
    @keyframes queue2 {
      from {
        opacity: 0;
        transform: translateX(60px);
      }
      70% {
        transform: translateX(-4px);
      }
    }
    /* An open gate really lets them through. */
    .in .walk i {
      animation: march 3.2s linear infinite;
    }
    .out .walk i {
      animation: march2 3.2s linear infinite;
    }
    @keyframes march {
      from {
        transform: translateX(-24cqw);
      }
    }
    @keyframes march2 {
      from {
        transform: translateX(24cqw);
      }
    }
    .walk {
      position: absolute;
      inset: 0;
      overflow: hidden;
    }
  }
  @container gates (max-width: 620px) {
    .g {
      grid-template-columns: minmax(0, 1fr) 56px minmax(0, 1fr);
    }
    .near {
      flex-direction: column;
      align-items: stretch;
      gap: 0;
      padding: 8px 0;
    }
    .out .near {
      flex-direction: column;
      padding: 8px 10px 8px 0;
    }
    .near .lane {
      flex: none;
    }
    .in .crowd,
    .out .crowd {
      padding: 0;
    }
    .near .lane:has(.crowd) {
      height: auto;
    }
    .crowd {
      position: relative;
    }
    .lb {
      grid-template-columns: minmax(0, 1fr);
    }
    .nums label {
      flex-wrap: wrap;
      justify-content: flex-end;
      gap: 0 6px;
    }
  }
</style>
