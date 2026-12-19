<script lang="ts" module>
  import type { Mark as M } from "../../lib/logos";
  import type { IconName } from "../icons";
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
  import Icon from "../Icon.svelte";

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
  <div class="side">
    <span class="fs">{#each people.slice(0, 5) as u, i (i)}<span class="fa" style:--j={i}>{initials(u)}</span>{/each}{#if people.length > 5}<em>+{people.length - 5}</em>{/if}</span>
    <b>{who}</b>
  </div>
  <span class="ln"><i class:open><Icon name={open ? "globe" : "lock"} size={14} /></i></span>
  <div class="mid">
    <AppIcon {title} mark={logo} size={76} />
    <b class="ad">{address}</b>
    {#if devices.length}<span class="dv">{#if devices.includes("desktop")}<Icon name="desktop" size={15} />{/if}{#if devices.some((d) => d !== "desktop")}<Icon name="phone" size={15} />{/if}</span>{/if}
  </div>
  {#if things.length}
    <span class="ln"></span>
    <div class="keep" class:two={things.length > 4}>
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
    gap: 0;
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
    margin-left: 6px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln {
    position: relative;
    flex: 1 0 52px;
    max-width: 110px;
    height: 1.5px;
    margin: 0 10px 34px;
    background: var(--ink);
    transform-origin: 0 50%;
  }
  .ln i {
    position: absolute;
    left: 50%;
    top: 50%;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    transform: translate(-50%, -50%);
  }
  .ln i.open {
    background: var(--warn);
    color: var(--ink);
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
    .ln {
      animation: growx 0.5s 0.25s var(--ease) backwards;
    }
  }
  @container sheet (max-width: 560px) {
    .keep.two {
      grid-template-columns: auto;
    }
    .kit {
      flex-direction: column;
      gap: 10px;
    }
    .ln {
      flex: none;
      width: 1.5px;
      height: 34px;
      margin: 0;
    }
  }
  @media (max-width: 560px) {
    .keep.two {
      grid-template-columns: auto;
    }
    .kit {
      flex-direction: column;
      gap: 10px;
    }
    .ln {
      flex: none;
      width: 1.5px;
      height: 34px;
      margin: 0;
    }
  }
</style>
