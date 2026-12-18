<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { AppState } from "../../ds/AppIcon.svelte";

  /** An assistant the person uses: where it stands, and whether it works right now. */
  export type Friend = { id: string; title: string; note: string; mark?: Mark; live: boolean };
  /** An app the person may open; own: they gave a key of their own for it. */
  export type Reach = { name: string; title: string; url: string; mark?: Mark; own: boolean };
</script>

<script lang="ts">
  // The person's assistants on one side, their apps on the other, and the
  // cell between, where every call carries their name and their rights
  // (E-140, E-502). A line glows only while an assistant works.
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  let {
    friends,
    ghosts,
    apps,
    own,
    face,
    onfriend,
    onconnect,
    onown,
  }: {
    friends: Friend[];
    /** The marks to dream of while none is connected. */
    ghosts: { title: string; mark?: Mark }[];
    /** Null while they load. */
    apps: Reach[] | null;
    /** Their own assistant, which lives in the cell. */
    own?: { title: string; mark?: Mark; state: AppState };
    /** The person's initials. */
    face: string;
    onfriend: () => void;
    onconnect: () => void;
    onown: () => void;
  } = $props();

  const id = $props.id();
  const MAX = 4;
  const shown = $derived(friends.slice(0, friends.length > MAX ? MAX - 1 : MAX));
  const COLS = 3;
  const FIT = 9;
  const grid = $derived((apps ?? []).slice(0, (apps?.length ?? 0) > FIT ? FIT - 1 : FIT));
  const over = $derived((apps?.length ?? 0) - grid.length);
  const left = $derived(shown.length + (friends.length > shown.length ? 1 : 0) || 1);
  const rows = $derived(Math.max(1, Math.ceil((grid.length + (over ? 1 : 0)) / COLS)));
  // Every row is as high as the next, so a wire leaves from its middle.
  const at = (i: number, n: number) => ((i + 0.5) / n) * 100;
  const inn = (y: number) => `M0 ${y}C60 ${y} 40 50 100 50`;
  const out = (y: number) => `M0 50C60 50 40 ${y} 100 ${y}`;
  const live = $derived(friends.some((f) => f.live));
</script>

{#snippet wires(ys: { y: number; live?: boolean }[], to: (y: number) => string, on: boolean)}
  <svg class="w" class:on viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    {#each ys as w, i (i)}<path d={to(w.y)} />{#if w.live}<path class="lv" d={to(w.y)} style:stroke="url(#{id})" />{/if}{/each}
  </svg>
{/snippet}

<div class="br">
  <svg class="defs" aria-hidden="true"><defs><linearGradient {id} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="100" y2="0">{#each [0, 0.34, 0.67, 1] as o, i (i)}<stop offset={o} style:stop-color="var(--g{i + 1})" />{/each}</linearGradient></defs></svg>

  <div class="half">
    <div class="fr">
      {#each shown as f (f.id)}
        <button type="button" class="f" onclick={onfriend}><AppIcon title={f.title} mark={f.mark} size={44} /><span><b>{f.title}</b><small class:agentv={f.live}>{f.note}</small></span></button>
      {:else}
        <button type="button" class="f none" onclick={onconnect}><span class="gs">{#each ghosts as g (g.title)}<AppIcon title={g.title} mark={g.mark} size={36} />{/each}</span><span><b>Connect yours</b><small>A few steps, about a minute</small></span></button>
      {/each}
      {#if friends.length > shown.length}<button type="button" class="f rest" onclick={onfriend}><span><b>{friends.length - shown.length} more ›</b></span></button>{/if}
    </div>
    {@render wires(friends.length ? Array.from({ length: left }, (_, i) => ({ y: at(i, left), live: shown[i]?.live })) : [{ y: 50 }], inn, friends.length > 0)}
  </div>

  <div class="cell">
    <span class="cap2">The cell</span>
    <span class="me">{face}</span>
    <b>In your name</b>
    <small>Your rights, never more</small>
    {#if own}<button type="button" class="own" onclick={onown}><AppIcon title={own.title} mark={own.mark} state={own.state} size={32} /><span>{own.title}<small>lives in here</small></span></button>{/if}
  </div>

  <div class="half r">
    {@render wires(Array.from({ length: rows }, (_, i) => ({ y: at(i, rows), live })), out, friends.length > 0 || !!own)}
    {#if apps?.length}
      <div class="ap">
        {#each grid as a, i (a.name)}
          <a style:--i={i} href={a.url} target="_blank" rel="noopener" title={a.own ? `${a.title}, with your own key` : a.title}><span class="ic"><AppIcon title={a.title} mark={a.mark} size={48} />{#if a.own}<i><Icon name="key" size={10} /></i>{/if}</span><span class="t">{a.title}</span></a>
        {/each}
        {#if over}<span class="ov" style:--i={FIT}><b>+{over}</b><span class="t">more</span></span>{/if}
      </div>
    {:else}
      <p class="no">{apps ? "No app is open to you yet. An admin gives you one, or you ask for it." : "Looking at your apps …"}</p>
    {/if}
  </div>
</div>

<style>
  .br {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    align-items: center;
    padding: var(--s3) 0;
  }
  .defs {
    position: absolute;
    width: 0;
    height: 0;
  }
  .half {
    display: grid;
    grid-template-columns: minmax(0, 1fr) clamp(40px, 9cqw, 96px);
    min-width: 0;
  }
  .half.r {
    grid-template-columns: clamp(40px, 9cqw, 96px) minmax(0, 1fr);
  }
  .w {
    width: 100%;
    height: 100%;
    display: block;
    overflow: visible;
  }
  .w path {
    fill: none;
    stroke: var(--line);
    stroke-width: 1.5;
    stroke-dasharray: 3 5;
    vector-effect: non-scaling-stroke;
  }
  .w.on path {
    stroke: var(--ink);
    stroke-dasharray: none;
  }
  .w .lv {
    stroke-width: 3.5;
  }
  .fr {
    display: grid;
    grid-auto-rows: 1fr;
    gap: 8px;
  }
  .f {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: 14px;
    min-height: 68px;
    padding: 10px 14px 10px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .f:is(:hover, :focus-visible) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .f b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .f small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .none {
    grid-template-columns: minmax(0, 1fr);
    gap: 10px;
    padding: 18px;
    background: none;
    border: 1.5px dashed var(--line);
  }
  .gs {
    display: flex;
    gap: 8px;
  }
  .gs :global(.tile) {
    opacity: 0.5;
    transition: opacity var(--d2) var(--ease);
  }
  .none:is(:hover, :focus-visible) .gs :global(.tile) {
    opacity: 1;
  }
  .rest {
    grid-template-columns: minmax(0, 1fr);
  }
  .cell {
    display: grid;
    justify-items: center;
    gap: 2px;
    width: 188px;
    padding: 16px 14px 14px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    text-align: center;
  }
  .cell > .cap2 {
    margin-bottom: 8px;
  }
  .me {
    width: 60px;
    height: 60px;
    margin-bottom: 8px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .cell > b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .cell > small,
  .own small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .own {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    margin-top: 12px;
    padding: 8px 10px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .own:is(:hover, :focus-visible) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .own small {
    display: block;
    font-weight: 400;
  }
  .ap {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    grid-auto-rows: 1fr;
    gap: 8px 4px;
  }
  .ap > * {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    min-height: 80px;
    padding: 6px 2px 2px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
  }
  .ap a:hover :global(.tile) {
    transform: translateY(-3px);
  }
  .ap a:focus-visible {
    outline: 2px solid var(--focus);
  }
  .t {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .ic {
    position: relative;
  }
  .ic i {
    position: absolute;
    right: -5px;
    bottom: -5px;
    width: 20px;
    height: 20px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .ov b {
    width: 48px;
    height: 48px;
    display: grid;
    place-items: center;
    border-radius: 11px;
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .no {
    align-self: center;
    margin: 0;
    padding-left: 12px;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .w {
      animation: wipe 0.6s var(--ease) 0.2s backwards;
    }
    :global(:root[data-lv]) .r .w {
      animation-delay: 0.65s;
    }
    :global(:root[data-lv]) .ap > * {
      animation: pop 0.4s var(--ease) calc(0.8s + var(--i, 0) * 40ms) backwards;
    }
    :global(:root[data-lv]) .lv {
      animation: pulse var(--pulse) ease-in-out infinite;
    }
  }
  /* A phone shows it from top to bottom. */
  @container sec (max-width: 700px) {
    .br,
    .half,
    .half.r {
      grid-template-columns: minmax(0, 1fr);
    }
    .w {
      display: none;
    }
    .cell {
      position: relative;
      width: 100%;
      margin: 32px 0;
    }
    .cell::before,
    .cell::after {
      content: "";
      position: absolute;
      left: 50%;
      height: 32px;
      border-left: 1.5px solid var(--ink);
    }
    .cell::before {
      bottom: 100%;
    }
    .cell::after {
      top: 100%;
    }
    .no {
      padding: 0;
      text-align: center;
    }
  }
</style>
