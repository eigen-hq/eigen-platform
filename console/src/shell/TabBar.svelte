<script lang="ts">
  // The bar at the thumb of a phone (E-1612): the few places people open most,
  // and the agent in the middle of them, for it is the main way. It is always
  // there, so nobody has to know where something hides.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import { at, bar, type Role } from "./nav";

  let {
    role,
    path,
    waits = false,
    marked = false,
    mood = "logo",
    open = false,
    onask,
    face = $bindable(),
  }: {
    role: Role;
    path: string;
    /** Something on Start needs the person. */
    waits?: boolean;
    /** Something behind "All" does. */
    marked?: boolean;
    mood?: Mood;
    open?: boolean;
    /** Left out for whoever cannot ask here. */
    onask?: () => void;
    face?: HTMLElement;
  } = $props();
  const tabs = $derived(bar(role));
  // Whatever has no place of its own in the bar is behind "All".
  const on = $derived((tabs.find((t) => at(t, path) || (t.href === "/apps" && path === "/catalog")) ?? tabs.at(-1)!).href);
</script>

{#snippet tab(i: number)}
  {@const t = tabs[i]!}
  <a href={t.href} class:on={on === t.href} aria-current={on === t.href ? "page" : undefined}
    ><span class="ic"><Icon name={t.icon} size={22} />{#if (i === 0 && waits) || (i === 3 && marked)}<i></i>{/if}</span>{t.label}{#if (i === 0 && waits) || (i === 3 && marked)}<span class="vh">needs you</span>{/if}</a
  >
{/snippet}

<nav class="bar" class:four={!onask} aria-label="Main">
  {@render tab(0)}{@render tab(1)}
  {#if onask}<button type="button" bind:this={face} aria-label="Ask the agent" aria-expanded={open} onclick={onask}><span class="fc"><Mascot {mood} size={30} /></span></button>{/if}
  {@render tab(2)}{@render tab(3)}
</nav>

<style>
  .bar {
    pointer-events: auto;
    display: grid;
    grid-template-columns: 1fr 1fr 68px 1fr 1fr;
    align-items: center;
    height: 64px;
    padding: 0 6px;
    border-radius: var(--r-pill);
    background: color-mix(in oklch, var(--bg-page) 86%, transparent);
    -webkit-backdrop-filter: blur(20px) saturate(1.6);
    backdrop-filter: blur(20px) saturate(1.6);
    box-shadow: var(--shadow-lg), 0 0 0 1px var(--hl);
  }
  .bar.four {
    grid-template-columns: repeat(4, 1fr);
  }
  a {
    display: grid;
    justify-items: center;
    gap: 3px;
    min-width: 0;
    padding: 6px 0;
    border-radius: var(--r-pill);
    color: var(--mute);
    font-size: var(--t-micro);
    font-weight: 500;
    line-height: 1.2;
    text-decoration: none;
    white-space: nowrap;
    transition: color var(--d1) var(--ease);
  }
  a.on {
    color: var(--ink);
    font-weight: 600;
  }
  .ic {
    position: relative;
    display: grid;
    transition: transform var(--d1) var(--ease);
  }
  a:active .ic {
    transform: scale(0.88);
  }
  .ic i {
    position: absolute;
    top: -3px;
    right: -5px;
    width: 9px;
    height: 9px;
    border-radius: 50%;
    border: 2px solid var(--bg-page);
    background: var(--bad);
  }
  button {
    display: grid;
    place-items: center;
    height: 64px;
    padding: 0;
    border: 0;
    background: none;
  }
  .fc {
    width: 52px;
    height: 52px;
    box-sizing: border-box;
    display: grid;
    place-items: center;
    border: 2.5px solid var(--ink);
    border-radius: 50%;
    background: var(--bg-page);
    transition: transform var(--d2) var(--ease);
  }
  :global(:root[data-gring="1"]) .fc {
    border-color: transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  button:active .fc {
    transform: scale(0.92);
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
</style>
