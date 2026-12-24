<script lang="ts" module>
  import type { Mark as M } from "../../lib/logos";
  import type { IconName } from "@cell/ui/icons";
  /** A thing an app comes with: what it keeps, uses or leaves out. */
  export type Thing = { icon: IconName; mark?: M; name: string; size?: string; /** Against what was found: added or taken away. */ change?: "+" | "-" };
</script>

<script lang="ts">
  // What an app comes with, as one picture (E-577): the people on the left,
  // through the door they sign in at, to the app under its own address; on
  // the right what it keeps and uses, each thing with its size, and the
  // copy of it every night.
  import { initials } from "../../lib/team";
  import Mark from "../../lib/ui/Mark.svelte";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Wires from "./Wires.svelte";

  let {
    title,
    logo,
    address,
    people,
    who,
    open = false,
    things,
    copied = true,
    devices = [],
  }: {
    title: string;
    logo?: M;
    address: string;
    /** The names of those who may open it. */
    people: string[];
    /** Who that is, in a word or two: Everyone, Sales, You. */
    who: string;
    /** No sign-in: the gate stands open. */
    open?: boolean;
    things: Thing[];
    copied?: boolean;
    devices?: string[];
  } = $props();
</script>

<div class="kit" role="img" aria-label="{who} may open {title}, {open ? 'without signing in' : 'with their account'}, at {address}.{things.length ? ` It gets: ${things.filter((k) => k.change !== '-').map((k) => [k.name, k.size].filter(Boolean).join(' ')).join(', ')}${copied ? ', copied every night' : ''}.` : ''}">
  <Wires wires={[{ from: "who", to: "door" }, { from: "door", to: "app" }, { from: "app", to: "things" }]} />
  <div class="side">
    <span class="fs" data-at="who">{#each people.slice(0, 5) as u, i (i)}<span class="fa" style:--j={i} data-i={initials(u)}></span>{/each}{#if people.length > 5}<em>+{people.length - 5}</em>{/if}</span>
    <b>{who}</b>
  </div>
  <i class="door" class:open data-at="door"><Icon name={open ? "globe" : "lock"} size={14} /></i>
  <div class="mid">
    <span data-at="app"><AppIcon {title} mark={logo} size={76} /></span>
    <b class="ad">{address}</b>
    {#if devices.length}<span class="dv">{#if devices.includes("desktop")}<Icon name="desktop" size={15} />{/if}{#if devices.some((d) => d !== "desktop")}<Icon name="phone" size={15} />{/if}</span>{/if}
  </div>
  {#if things.length}
    <div class="keep" class:two={things.length > 4} data-at="things">
      {#each things as k, i (k.name + (k.size ?? "") + i)}<span class="k" class:add={k.change === "+"} class:gone={k.change === "-"} style:--j={i}>{#if k.mark}<Mark mark={k.mark} size={16} />{:else}<Icon name={k.icon} size={16} />{/if}<b>{k.name}</b>{#if k.size}<small>{k.size}</small>{/if}</span>{/each}
      {#if copied}<span class="nt"><Icon name="moon" size={13} />Copied every night</span>{/if}
    </div>
  {/if}
</div>

<style>
  .kit {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: clamp(24px, 6%, 52px);
    position: relative;
    padding: var(--s8) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .side,
  .mid {
    display: grid;
    justify-items: center;
    gap: 10px;
    text-align: center;
  }
  /* Above the line where it runs down the picture. */
  .side b,
  .ad,
  .dv {
    position: relative;
    background: var(--bg-page);
  }
  .side b,
  .k b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .side .fa {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    margin: 0 0 0 -5px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 14%, var(--bg-page));
    box-shadow: 0 0 0 2px var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .side .fa:first-child {
    margin-left: 0;
  }
  .fs {
    display: flex;
    align-items: center;
  }
  .fs em {
    margin: 0 8px 0 6px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* At the height of the faces and the app, above their names. */
  .door {
    position: relative;
    display: grid;
    place-items: center;
    flex: none;
    width: 30px;
    height: 30px;
    margin-bottom: 28px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .door.open {
    background: var(--warn);
    color: #111;
  }
  .ad {
    max-width: 100%;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .dv {
    display: flex;
    gap: 8px;
    color: var(--mute);
  }
  .keep {
    position: relative;
    display: grid;
    gap: 6px;
  }
  .k {
    display: grid;
    grid-template-columns: 18px auto 1fr;
    align-items: center;
    gap: 8px;
    padding: 7px 12px;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .keep.two {
    grid-template-columns: auto auto;
  }
  .k b {
    overflow-wrap: anywhere;
  }
  .k.add {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .k.gone {
    opacity: 0.45;
    background: none;
    box-shadow: inset 0 0 0 1px var(--line);
  }
  .k.gone b {
    text-decoration: line-through;
  }
  .k small {
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: right;
  }
  .nt {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 12px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .side .fa,
    .k {
      animation: pop 0.4s calc(0.1s + var(--j) * 60ms) var(--ease) backwards;
    }
  }
  @container sheet (max-width: 560px) {
    .keep.two {
      grid-template-columns: auto;
    }
    .kit {
      flex-direction: column;
      gap: 26px;
    }
    .door {
      margin: 0;
    }
  }
  @media (max-width: 560px) {
    .keep.two {
      grid-template-columns: auto;
    }
    .kit {
      flex-direction: column;
      gap: 26px;
    }
    .door {
      margin: 0;
    }
  }
</style>
