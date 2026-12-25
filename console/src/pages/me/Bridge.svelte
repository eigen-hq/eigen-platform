<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { AppState } from "../../ds/AppIcon.svelte";

  /** An assistant the person uses: where it stands, and whether it was active in the last minutes. */
  export type Friend = { id: string; title: string; note: string; mark?: Mark; live: boolean };
  /** An app the person may open; own: they gave a key of their own for it. */
  export type Reach = { name: string; title: string; url: string; mark?: Mark; own: boolean };
</script>

<script lang="ts">
  // The person's assistants on one side, their apps on the other, and the
  // cell between, where every call carries their name and their rights
  // (E-140, E-502). Light runs through a thread while an assistant is
  // connected right now.
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Wires, { type Wire } from "../../ds/viz/Wires.svelte";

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

  const MAX = 4;
  const shown = $derived(friends.slice(0, friends.length > MAX ? MAX - 1 : MAX));
  const COLS = 3;
  const FIT = 9;
  const grid = $derived((apps ?? []).slice(0, (apps?.length ?? 0) > FIT ? FIT - 1 : FIT));
  const over = $derived((apps?.length ?? 0) - grid.length);
  const rows = $derived(Math.max(1, Math.ceil((grid.length + (over ? 1 : 0)) / COLS)));
  const live = $derived(friends.some((f) => f.live));
  // One thread from each assistant, and one to each row of apps; on a phone one down to all of them.
  const wires = $derived<Wire[]>([
    ...(friends.length ? shown.map((f): Wire => ({ from: f.id, to: "cell", state: f.live ? "works" : "rest", both: true })) : [{ from: "none", to: "cell", state: "rest", dashed: true } as Wire]),
    ...(friends.length > shown.length ? [{ from: "rest", to: "cell", state: "rest" } as Wire] : []),
    ...["apps", ...Array.from({ length: rows }, (_, i) => `row${i}`)].map((to): Wire => ({ from: "cell", to, state: live || own?.state === "" ? "works" : "rest", both: true, dashed: !friends.length && !own })),
  ]);
</script>

<div class="br">
  <Wires {wires} />
  <div class="fr">
      {#each shown as f (f.id)}
        <button type="button" class="f" data-at={f.id} onclick={onfriend}><AppIcon title={f.title} mark={f.mark} size={44} /><span><b>{f.title}</b><small>{f.note}</small></span></button>
      {:else}
        <button type="button" class="f none" data-at="none" onclick={onconnect}><span class="gs">{#each ghosts as g (g.title)}<AppIcon title={g.title} mark={g.mark} size={36} />{/each}</span><span><b>Connect yours ›</b></span></button>
      {/each}
      {#if friends.length > shown.length}<button type="button" class="f rest" data-at="rest" onclick={onfriend}><span><b>{friends.length - shown.length} more ›</b></span></button>{/if}
    </div>

  <div class="cell" data-at="cell">
    <span class="cap2">The cell</span>
    <span class="me" data-i={face}></span>
    <b>In your name</b>
    <small>Your rights, never more</small>
    {#if own}<button type="button" class="own" onclick={onown}><AppIcon title={own.title} mark={own.mark} state={own.state} size={32} /><span>{own.title}</span></button>{/if}
  </div>

  <div class="half r">
    <i class="at down" data-at="apps"></i>
    {#each { length: rows } as _, i (i)}<i class="at" data-at="row{i}" style:top="{((i + 0.5) / rows) * 100}%"></i>{/each}
    {#if apps?.length}
      <div class="ap">
        {#each grid as a, i (a.name)}
          <a style:--i={i} href={a.url} target="_blank" rel="noopener" title={a.own ? `${a.title}, with your own key` : a.title}><span class="ic"><AppIcon title={a.title} mark={a.mark} size={48} />{#if a.own}<i><Icon name="key" size={10} /></i>{/if}</span><span class="t">{a.title}</span></a>
        {/each}
        {#if over}<span class="ov" style:--i={FIT}><b>+{over}</b><span class="t">more</span></span>{/if}
      </div>
    {:else}
      <p class="no">{apps ? "No app is open to you yet." : "Looking at your apps …"}</p>
    {/if}
  </div>
</div>

<style>
  .br {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    gap: clamp(40px, 9cqw, 110px);
    align-items: center;
    padding: var(--s3) 0;
  }
  .br > :not(:global(.wi)) {
    position: relative;
    min-width: 0;
  }
  /* Where the threads end before a row of apps. */
  .at {
    position: absolute;
    left: 4px;
    width: 1px;
    height: 1px;
  }
  .at.down {
    display: none;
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
    background: var(--bg-page);
    text-align: center;
  }
  :global(:root[data-lv]) .cell {
    box-shadow: 0 0 56px -18px color-mix(in oklch, var(--g2) 60%, transparent);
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
  .cell > small {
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
    background: var(--surface);
    font-size: var(--t-sm);
    font-weight: 600;
    text-align: left;
    transition: box-shadow var(--d1) var(--ease);
  }
  .own:is(:hover, :focus-visible) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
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
    :global(:root[data-lv]) .ap > * {
      animation: pop 0.4s var(--ease) calc(0.3s + var(--i, 0) * 40ms) backwards;
    }
  }
  /* A phone shows it from top to bottom. */
  @container sec (max-width: 700px) {
    .br {
      grid-template-columns: minmax(0, 1fr);
      gap: 44px;
    }
    .cell {
      width: 100%;
    }
    .at {
      display: none;
    }
    .at.down {
      display: block;
      left: 50%;
      top: 0;
    }
    .no {
      padding: 0;
      text-align: center;
    }
  }
</style>
