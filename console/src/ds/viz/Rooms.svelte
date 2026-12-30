<script lang="ts" module>
  export type Inside = { id: string; title: string; to: string[] };
  export type Outside = { id: string; title: string; note: string; group: string };
</script>

<script lang="ts">
  // Where people's data lies and who outside gets some of it (E-1794): the
  // company's own room with everything in it, and outside each firm by the
  // place it is in, with a beam as thick as the number of things that send
  // it something. Point at a firm and what it gets data from stays lit;
  // point at an app and its firms do.
  import type { Snippet } from "svelte";

  let { inside, outside, lead, onopen }: { inside: Inside[]; outside: Outside[]; /** The picture of a thing, at the size of its tile. */ lead: Snippet<[string, string, number]>; onopen: (id: string) => void } = $props();

  let at = $state("");
  const point = (id: string) => ({ onpointerenter: () => (at = id), onpointerleave: () => (at = ""), onfocus: () => (at = id), onblur: () => (at = "") });
  const to = $derived(inside.find((a) => a.id === at)?.to);
  const off = (a: Inside) => !!at && a.id !== at && !a.to.includes(at);
  const outOff = (o: Outside) => !!at && o.id !== at && !to?.includes(o.id);

  const goes = $derived(inside.filter((a) => a.to.length));
  const stays = $derived(inside.filter((a) => !a.to.length));
  const groups = $derived([...new Set(outside.map((o) => o.group))].map((g) => ({ name: g, all: outside.filter((o) => o.group === g) })));
  const gets = (id: string) => inside.filter((a) => a.to.includes(id)).length;
  const most = $derived(Math.max(1, ...outside.map((o) => gets(o.id))));
  const thick = (id: string) => Math.max(2, Math.round((gets(id) / most) * 18) * 2);
</script>

{#snippet part(name: string, all: Inside[])}
  {#if all.length}
    <div class="part">
      <h3>{name}</h3>
      <div class="things">
        {#each all as a (a.id)}
          <button type="button" class="th" class:dim={off(a)} title={a.title} onclick={() => onopen(a.id)} {...point(a.id)}>
            <span class="ic">{@render lead(a.id, a.title, 40)}</span><span class="nm">{a.title}</span>
          </button>
        {/each}
      </div>
    </div>
  {/if}
{/snippet}

<div class="rooms" class:alone={!outside.length}>
  <div class="room">
    {@render part("A part of it goes out", goes)}
    {@render part("Stays here", stays)}
  </div>
  {#if outside.length}
    <div class="out">
      {#each groups as g, i (g.name)}
        <div class="group">
          <h3>{g.name}</h3>
          {#each g.all as o (o.id)}
            <div class="way" class:dim={outOff(o)} style:--th="{thick(o.id)}px" style:--k={i / Math.max(1, groups.length - 1)}>
              <span class="beam" aria-hidden="true"><i></i></span>
              <button type="button" class="firm" onclick={() => onopen(o.id)} {...point(o.id)}>
                <span class="ic">{@render lead(o.id, o.title, 36)}</span>
                <span class="tx"><b>{o.title}</b>{#if o.note}<small>{#each o.note.split(/(?<=\.)/) as bit}{bit}<wbr />{/each}</small>{/if}</span>
              </button>
            </div>
          {/each}
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .rooms {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(250px, 34%);
    margin-top: var(--s5);
  }
  .rooms.alone {
    grid-template-columns: minmax(0, 1fr);
  }
  .room {
    display: grid;
    align-content: start;
    gap: var(--s5);
    padding: 20px 14px 18px;
    border-radius: 24px;
    background:
      radial-gradient(120% 90% at 50% 0, color-mix(in oklch, var(--ink) 5%, transparent), transparent 70%),
      var(--bg-page);
    box-shadow:
      inset 0 1px 0 color-mix(in oklch, var(--ink) 10%, transparent),
      inset 0 0 0 1px var(--hl);
  }
  h3 {
    margin: 0;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--mute);
  }
  .part h3 {
    padding: 0 8px 8px;
  }
  .things {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.9rem, 1fr));
    gap: 4px 2px;
  }
  .th,
  .firm {
    border: 0;
    background: none;
    color: var(--ink);
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .th {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    min-width: 0;
    padding: 8px 2px 6px;
    transition:
      opacity var(--d2) var(--ease),
      background var(--d1) var(--ease);
  }
  :is(.th, .firm):is(:hover, :focus-visible) {
    background: var(--tint2);
  }
  .nm {
    max-width: 100%;
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    font-size: var(--t-cap);
    line-height: 1.3;
    text-align: center;
    overflow-wrap: anywhere;
  }
  .dim {
    opacity: 0.22;
  }
  .out {
    display: grid;
    align-content: center;
    gap: var(--s4);
    padding: 12px 0;
  }
  .group {
    display: grid;
    gap: 2px;
  }
  .group h3 {
    padding: 0 0 4px 64px;
  }
  .way {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr);
    gap: 8px;
    align-items: center;
    transition: opacity var(--d2) var(--ease);
  }
  .firm {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    min-height: 52px;
    padding: 6px 8px;
    text-align: left;
  }
  .tx {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  .tx b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .tx small {
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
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
  /* On a large screen the things have the room, not the empty floor. */
  @container sec (min-width: 1000px) {
    .rooms {
      grid-template-columns: minmax(0, 1fr) minmax(250px, 30%);
    }
    .room {
      align-content: center;
      gap: 40px;
      padding: 32px 28px;
    }
    .things {
      grid-template-columns: repeat(auto-fill, minmax(8rem, 1fr));
      gap: 20px 8px;
    }
    .th .ic {
      zoom: 1.35;
    }
    .nm {
      font-size: var(--t-sm);
    }
  }
  @container sec (max-width: 680px) {
    .rooms {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s4);
    }
    .way {
      grid-template-columns: 28px minmax(0, 1fr);
    }
    .group h3 {
      padding-left: 44px;
    }
  }
</style>
