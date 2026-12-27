<script lang="ts">
  // An answer's blocks (E-126, E-560), as the design draws them: the same
  // parts as in the console's tiles and sheets. The agent names a block and
  // its subject; each block reads numbers and state itself with the rights
  // of the person who looks, and its buttons make the calls the area pages
  // make. Blocks of one area share a card whose head opens the area; on
  // that area's page (here) the head goes, and so do the blocks the page
  // shows anyway. A block the person may not read leaves no trace.
  import type { Component } from "svelte";
  import { cards, isEvidence, type Block } from "../../lib/answerblocks";
  import { signedIn } from "../../lib/api/client";
  import { route } from "../../lib/route";
  import { AREAS, opens, START_TABS, visible, type Place } from "../../shell/nav";
  import Icon from "@cell/ui/Icon.svelte";
  import Access from "./blocks/Access.svelte";
  import Address from "./blocks/Address.svelte";
  import App from "./blocks/App.svelte";
  import Budget from "./blocks/Budget.svelte";
  import Change from "./blocks/Change.svelte";
  import Copies from "./blocks/Copies.svelte";
  import Changes from "./blocks/Changes.svelte";
  import Database from "./blocks/Database.svelte";
  import Databases from "./blocks/Databases.svelte";
  import Evidence from "./blocks/Evidence.svelte";
  import Password from "./blocks/Password.svelte";
  import People from "./blocks/People.svelte";
  import Person from "./blocks/Person.svelte";
  import Proof from "./blocks/Proof.svelte";
  import Restore from "./blocks/Restore.svelte";
  import Storage from "./blocks/Storage.svelte";
  import Update from "./blocks/Update.svelte";
  import type { Props } from "./blocks/read.svelte";
  import Fence from "../page/Fence.svelte";

  let {
    task,
    blocks,
    here = "",
    onstep,
    onabout,
  }: {
    task: string;
    blocks: Block[];
    /** The path of the page the person is on. */
    here?: string;
    /** Opens the step the evidence was read in. */
    onstep?: (n: number) => void;
    /** Starts the reply box with these words; absent where nobody replies. */
    onabout?: (text: string) => void;
  } = $props();

  // The things of the cell; evidence goes to the components of its step.
  const parts: Partial<Record<Block["component"], Component<Props>>> = { App, Person, Password, People, Access, Restore, Database, Databases, Address, Update, Storage, Copies, Budget, Changes, Change, Proof };
  const partOf = (b: Block) => (isEvidence(b) ? Evidence : (parts[b.component] ?? Evidence));

  const role = signedIn()?.role ?? "none";
  const places: Place[] = [...AREAS.flatMap((a) => (typeof a === "string" ? [] : [a, ...a.tabs])), ...START_TABS];
  const placeOf = (href: string) => places.find((p) => p.href === href);
  const at = $derived(here ? route(here).section : "");
  // A card of an area the person does not see would only be refused.
  const shown = $derived(
    cards(blocks, at).filter((c) => {
      const p = placeOf(c.page);
      return !c.page || !p || opens(c.page, role);
    }),
  );
  let hidden = $state<Record<string, true>>({});
  const live = (c: { blocks: Block[] }) => c.blocks.some((b) => !hidden[b.id]);
</script>

{#if shown.some(live)}
  <div class="blks">
    {#each shown as c, i (i)}
      {#if live(c)}
        {@const p = placeOf(c.page)}
        <div class="blk" class:wide={c.blocks.some(isEvidence)}>
          <div class="bw">
          {#if p && c.page !== at}
            <a class="bh" href={c.page} aria-label="Open {p.label}">
              <span class="ct"><Icon name={p.icon} /><h2>{p.label}</h2></span>
              <span class="go"><Icon name="go" size={14} /></span>
            </a>
          {/if}
          {#each c.blocks as b, j (`${j}/${b.id}`)}
            {#if !hidden[b.id]}
              {@const Part = partOf(b)}
              <Fence><Part {task} {b} {onstep} {onabout} onhide={() => (hidden[b.id] = true)} /></Fence>
            {/if}
          {/each}
          </div>
        </div>
      {/if}
    {/each}
  </div>
{/if}

<style>
  /* From the design: in the dock the card lies on the surface; in an area
     page's band and in a sheet on the page color, and what lies inside
     swaps the two (talk.css has the same rule for its cards). Buttons and
     rows are the area pages' own. */
  .blks {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: 12px;
    align-items: flex-start;
  }
  .blk {
    flex: 1 1 300px;
    max-width: 440px;
    min-width: 0;
    border-radius: var(--r-md);
    background: var(--surface);
    padding: 12px 16px;
    animation: rise var(--d3, 0.32s) var(--ease, ease) both;
    --sf0: var(--surface);
    --pg0: var(--bg-page);
  }
  :global(:is(.tk-band, .tk-page)) .blk {
    background: var(--bg-page);
  }
  :global(:is(.tk-band, .tk-page)) .bw {
    --surface: var(--pg0);
    --bg-page: var(--sf0);
  }
  .blk.wide {
    flex-basis: 100%;
    max-width: none;
  }
  .bh {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    height: 20px;
    margin-bottom: 8px;
    color: inherit;
    text-decoration: none;
    border-radius: var(--r-sm);
    outline: 0;
  }
  .bh:focus-visible {
    box-shadow: 0 0 0 2px var(--focus, var(--accent));
  }
  .go {
    opacity: 0.45;
    transition:
      opacity var(--d2) var(--ease),
      transform var(--d2) var(--ease);
  }
  .bh:hover .go,
  .bh:focus-visible .go {
    opacity: 1;
    transform: translateX(2px);
  }
  .blk :global(.fa) {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    flex: none;
  }
  .blk :global(.pchips) {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .blk :global(.pchips > a) {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 12px 0 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-sm);
    font-weight: 500;
    text-decoration: none;
  }
  .blk :global(.pchips .fa) {
    width: 24px;
    height: 24px;
    background: var(--surface);
  }
  .blk :global(.pline0 .cap2) {
    font-size: var(--t-cap);
    margin: 0 auto 0 0;
  }
  .blk :global(.pline0 .cap2 + .cap2) {
    margin: 0;
  }
  .blk :global(.pline0 .b) {
    margin-left: 0;
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(4px);
    }
  }
  @media (max-width: 520px) {
    .blk {
      flex-basis: 100%;
      max-width: none;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .blk {
      animation: none;
    }
  }
</style>
