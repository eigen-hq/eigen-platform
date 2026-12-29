<script lang="ts">
  // The cell between its two walls (E-1790): on the left a door for each
  // kind of visitor with the apps right behind it, on the right the ways
  // out, each a beam as thick as what goes through. Only a door nobody has
  // to sign in at stands open, and its light falls on the app. Point at
  // anything and what it is connected to stays lit.
  import type { Mark } from "../../lib/logos";
  import { mark } from "../../lib/logos";
  import { timesOf, type Door, type Way } from "../../lib/walls";
  import type { BApp } from "../../lib/boundary";
  import { plural } from "../../lib/text";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { doors, inside, ways, picked = "", appMark, onapp, onopen }: { doors: Door[]; inside: BApp[]; ways: Way[]; picked?: string; appMark: (name: string) => Mark | undefined; onapp: (name: string) => void; onopen: (id: string) => void } = $props();

  let over = $state("");
  const at = $derived(over || (picked && `app:${picked}`));
  const goes = (w: Way, app: string) => w.spots.some((s) => s.by.includes(app));
  /** The apps what is pointed at belongs to; undefined with nothing pointed at. */
  const lit = $derived.by(() => {
    if (!at) return undefined;
    if (at.startsWith("app:")) return new Set([at.slice(4)]);
    const d = doors.find((x) => `door:${x.id}` === at), w = ways.find((x) => `way:${x.id}` === at);
    return new Set(d ? d.apps.map((a) => a.name) : w ? w.spots.flatMap((s) => s.by) : []);
  });
  const doorLit = (d: Door) => !at || at === `door:${d.id}` || (at.startsWith("app:") && d.apps.some((a) => a.name === at.slice(4)));
  const wayLit = (w: Way) => !at || at === `way:${w.id}` || (at.startsWith("app:") && goes(w, at.slice(4)));

  // A beam is as thick as its share; what goes unseen or rarely is a thread.
  const most = $derived(Math.max(...ways.map((w) => w.count), 1));
  const thick = (w: Way) => Math.max(2, Math.round((w.count / most) * 26) * 2);
  /** Each place once, by its name, new ones first. */
  const shown = (w: Way) => {
    const seen = new Set<string>();
    return w.spots.filter((s) => !seen.has(s.label) && seen.add(s.label));
  };
  const ROOM = 4;
  const under = (w: Way) => {
    const fresh = w.spots.filter((s) => s.fresh).length;
    if (w.count) return timesOf(w.count);
    return fresh ? `${fresh} new` : w.id === "linked" ? plural(w.spots.length, "service") : "";
  };
  const point = (id: string) => ({ onpointerenter: () => (over = id), onpointerleave: () => (over = ""), onfocus: () => (over = id), onblur: () => (over = "") });
</script>

{#snippet tile(a: BApp, j: number)}
  <button type="button" class="ap" class:on={picked === a.name} class:dim={lit && !lit.has(a.name)} aria-pressed={picked === a.name} title={a.title} style:--j={j} onclick={() => onapp(picked === a.name ? "" : a.name)} {...point(`app:${a.name}`)}>
    <AppIcon title={a.title} mark={appMark(a.name)} size={40} /><span>{a.title}</span>
  </button>
{/snippet}

<div class="wl">
  <div class="cell">
    <div class="room" aria-hidden="true"></div>
    {#each doors as d (d.id)}
      <div class="row" class:off={!doorLit(d)} class:open={d.open} class:shut={d.shut}>
        <button type="button" class="who" class:dim={!doorLit(d)} disabled={d.shut} onclick={() => onopen(`door:${d.id}`)} {...point(`door:${d.id}`)}>
          <span class="nm"><b>{d.label}</b><small>{d.sub}</small></span>
          <span class="door" aria-hidden="true"><i class="leaf">{#if !d.open}<Icon name={d.icon} size={16} />{/if}</i></span>
        </button>
        <div class="apps">{#each d.here as a, i (a.name)}{@render tile(a, i)}{/each}</div>
      </div>
    {/each}
    {#if inside.length}
      <div class="row wall">
        <span class="who" class:dim={lit && !inside.some((a) => lit.has(a.name))}><span class="nm"><b>No door</b><small>Only other apps get to it</small></span></span>
        <div class="apps">{#each inside as a, i (a.name)}{@render tile(a, i)}{/each}</div>
      </div>
    {/if}
  </div>
  <div class="ways" role="group" aria-label="Goes out">
    {#each ways as w, i (w.id)}
      {@const list = shown(w)}
      <div class="way" class:dim={!wayLit(w)} style:--th="{thick(w)}px" style:--k={i / Math.max(1, ways.length - 1)}>
        <span class="beam" aria-hidden="true"><i></i></span>
        <div class="to">
          <button type="button" class="nm" onclick={() => onopen(`way:${w.id}`)} {...point(`way:${w.id}`)}><b>{w.label}</b>{#if under(w)}<small>{under(w)}</small>{/if}</button>
          <div class="spots">
            {#each list.slice(0, list.length > ROOM + 1 ? ROOM : ROOM + 1) as s, j (j)}
              {@const m = mark(s.logo ?? [])}
              <button type="button" class="sp" class:new={s.fresh} class:dim={at.startsWith("app:") && wayLit(w) && !w.spots.some((x) => x.label === s.label && x.by.includes(at.slice(4)))} title={s.label} aria-label={s.fresh ? `${s.label}, new` : s.label} onclick={() => onopen(s.id)} {...point(`way:${w.id}`)}>{#if m}<AppIcon title={s.label} mark={m} size={28} />{:else}<Icon name={s.icon} size={15} />{/if}</button>
            {/each}
            {#if list.length > ROOM + 1}<button type="button" class="sp more" aria-label="{w.label}: {list.length - ROOM} more" onclick={() => onopen(`way:${w.id}`)} {...point(`way:${w.id}`)}>+{list.length - ROOM}</button>{/if}
          </div>
        </div>
      </div>
    {:else}<p class="none">Nothing leaves</p>{/each}
  </div>
</div>

<style>
  .wl {
    --name: 142px;
    --door: 46px;
    --edge: calc(var(--name) + 14px + var(--door) / 2);
    display: grid;
    grid-template-columns: minmax(0, 1fr) 214px;
    margin-top: var(--s5);
  }
  .cell {
    position: relative;
    display: grid;
    gap: 4px;
    padding: 20px 0;
  }
  /* The room: a floor with light on its walls. */
  .room {
    position: absolute;
    inset: 0 0 0 var(--edge);
    border-radius: 24px;
    background:
      radial-gradient(120% 90% at 50% 0, color-mix(in oklch, var(--ink) 5%, transparent), transparent 70%),
      var(--bg-page);
    box-shadow:
      inset 0 1px 0 color-mix(in oklch, var(--ink) 10%, transparent),
      inset 0 0 0 1px var(--hl);
  }
  .row {
    position: relative;
    display: grid;
    grid-template-columns: calc(var(--edge) + var(--door) / 2) minmax(0, 1fr);
    align-items: start;
    min-height: 92px;
  }
  .who {
    display: grid;
    grid-template-columns: var(--name) var(--door);
    gap: 14px;
    align-items: center;
    min-height: 88px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    text-align: left;
    transition: opacity var(--d2) var(--ease);
  }
  .nm {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  .nm b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .nm small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .shut .nm b {
    color: var(--mute);
  }
  /* A door in its frame. Closed, the leaf fills it; open, it swings into the room. */
  .door {
    position: relative;
    width: var(--door);
    height: 72px;
    padding: 3px 3px 0;
    border-radius: 23px 23px 4px 4px;
    background: linear-gradient(180deg, color-mix(in oklch, var(--g1) 80%, var(--ink)), var(--g2));
    box-shadow: 0 0 0 5px var(--card, var(--bg-page)), 0 10px 18px -8px rgb(0 0 0 / 0.5);
    overflow: clip;
    perspective: 190px;
    transition: translate var(--d1) var(--ease);
  }
  .leaf {
    display: grid;
    place-items: center;
    height: 100%;
    border-radius: 20px 20px 2px 2px;
    background: linear-gradient(100deg, color-mix(in oklch, var(--g2) 26%, #0b0c0f), color-mix(in oklch, var(--g1) 12%, #0b0c0f));
    box-shadow: inset 0 1px 0 rgb(255 255 255 / 0.16), inset -1px 0 0 rgb(255 255 255 / 0.05);
    color: #fff;
    transform-origin: 0 50%;
    transition: transform var(--d3, 0.4s) var(--ease);
  }
  .who:hover:not(:disabled) .door,
  .who:focus-visible .door {
    translate: 0 -2px;
  }
  .shut .door {
    background: var(--hl);
    box-shadow: 0 0 0 5px var(--card, var(--bg-page));
  }
  .shut .leaf {
    background: var(--bg-page);
    box-shadow: none;
    color: var(--mute);
  }
  .open .door {
    background: linear-gradient(180deg, color-mix(in oklch, var(--warn) 55%, white), var(--warn));
    box-shadow: 0 0 0 5px var(--card, var(--bg-page)), 0 0 34px color-mix(in oklch, var(--warn) 55%, transparent);
  }
  .open .leaf {
    background: linear-gradient(90deg, color-mix(in oklch, var(--warn) 45%, #1a0f00), color-mix(in oklch, var(--warn) 22%, #1a0f00));
    transform: rotateY(-58deg);
  }
  .open .who:hover .leaf {
    transform: rotateY(-70deg);
  }
  .open::before {
    content: "";
    position: absolute;
    left: var(--edge);
    top: 0;
    bottom: 0;
    right: 1px;
    transition: opacity var(--d2) var(--ease);
    background: linear-gradient(90deg, color-mix(in oklch, var(--warn) 48%, transparent), color-mix(in oklch, var(--warn) 10%, transparent) 55%, transparent 92%);
    clip-path: polygon(0 16%, 100% 0, 100% 100%, 0 88%);
  }
  .off::before {
    opacity: 0.22;
  }
  .apps {
    position: relative;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.4rem, 1fr));
    gap: 4px 2px;
    padding: 6px 10px 6px 8px;
  }
  .ap {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    min-width: 0;
    padding: 8px 2px 6px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    transition:
      opacity var(--d2) var(--ease),
      background var(--d1) var(--ease);
  }
  .ap:hover,
  .ap:focus-visible {
    background: var(--tint2);
  }
  .ap.on {
    background: var(--tint2);
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .ap span:last-child {
    max-width: 100%;
    overflow: hidden;
    font-size: var(--t-cap);
    line-height: 1.3;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow-wrap: anywhere;
    text-align: center;
  }
  .dim {
    opacity: 0.22;
  }
  .ways {
    display: grid;
    grid-auto-rows: minmax(0, 1fr);
    padding: 20px 0;
  }
  .way {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    transition: opacity var(--d2) var(--ease);
  }
  /* The beam starts in the wall: a bright slit, then light that thins out. */
  .beam {
    position: relative;
    height: var(--th);
    margin-left: -1px;
    border-radius: 0 var(--r-sm) var(--r-sm) 0;
    --c: color-mix(in oklch, var(--g1), var(--g2) calc(var(--k) * 100%));
    background: linear-gradient(90deg, var(--c), color-mix(in oklch, var(--c) 18%, transparent));
    box-shadow: 0 0 22px color-mix(in oklch, var(--c) 26%, transparent);
    overflow: hidden;
  }
  .beam::before {
    content: "";
    position: absolute;
    inset: 0 auto 0 0;
    width: 3px;
    background: color-mix(in oklch, var(--c) 40%, white);
  }
  .beam i {
    position: absolute;
    inset: 0;
    background: linear-gradient(90deg, transparent, rgb(255 255 255 / 0.4), transparent) 0 0 / 60% 100% no-repeat;
    opacity: 0;
  }
  .to {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .to .nm {
    justify-self: start;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    text-align: left;
  }
  .to .nm:hover b {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .spots {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin-left: -2px;
  }
  .sp {
    position: relative;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    padding: 0;
    border: 0;
    border-radius: 7px;
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-cap);
    font-variant-numeric: tabular-nums;
    transition:
      opacity var(--d2) var(--ease),
      translate var(--d1) var(--ease);
  }
  .sp:hover {
    translate: 0 -2px;
  }
  .new {
    box-shadow: 0 0 0 1.5px var(--warn);
  }
  .none {
    align-self: center;
    padding-left: var(--s5);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .beam i {
      opacity: 1;
      animation: out 3.2s calc(var(--k) * 0.9s) var(--ease) infinite;
    }
  }
  @keyframes out {
    from {
      background-position: -160% 0;
    }
    to {
      background-position: 260% 0;
    }
  }
  /* Narrow: the name goes into the room, over its apps, and the ways stand below. */
  @container sec (max-width: 680px) {
    .wl {
      --name: 0px;
      --edge: calc(var(--door) / 2);
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s5);
    }
    .row {
      display: block;
    }
    .who {
      grid-template-columns: var(--door) minmax(0, 1fr);
      width: 100%;
      padding-right: var(--s3);
    }
    .who .nm {
      order: 2;
      align-self: start;
      padding-top: 10px;
    }
    .apps {
      margin-top: -36px;
      padding-left: calc(var(--door) + 6px);
    }
    /* In the light of the open door. */
    .open .who small {
      color: var(--ink);
    }
    .wall .who {
      min-height: 48px;
    }
    .wall .nm {
      grid-column: 2;
    }
    .ways {
      grid-auto-rows: auto;
      gap: var(--s4);
      padding: 0;
    }
  }
</style>
