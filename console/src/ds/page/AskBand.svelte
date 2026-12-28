<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  /** One way people take often: a page, or something this page opens. */
  export type Deed = { icon: IconName; label: string; href?: string; go?: () => void };
</script>

<script lang="ts">
  // The agent at the end of an area page (E-552, E-561): asked here, it
  // answers here, in the same band, with what it needs from you right under
  // its words. The first question becomes a task about this place; the next
  // ones go on in it. With deeds it is what a page is opened for (E-1610): it
  // stands under what waits, one says it in a sentence, and beside that are
  // the ways taken most, each one press.
  import Icon from "@cell/ui/Icon.svelte";
  import type { Followed } from "../talk/follow.svelte";
  import Where from "../talk/Where.svelte";
  import Talk from "../talk/Talk.svelte";
  import { boundTo } from "../../lib/item";
  import { ask } from "../../shell/ask.svelte";
  import { placeOf } from "../../shell/nav";
  import Fence from "./Fence.svelte";
  import { phone } from "../phone.svelte";
  import { more } from "../more";

  let {
    title,
    sub = "",
    placeholder,
    about,
    suggest = [],
    deeds,
  }: {
    title: string;
    /** Only what the title and the placeholder do not say. */
    sub?: string;
    placeholder: string;
    /** What the questions here are about, for the agent. */
    about: string;
    /** Questions people often ask here, one tap each. */
    suggest?: string[];
    /** What people come to this page for, the most frequent first; what is false is left out. */
    deeds?: (Deed | false | null | undefined)[];
  } = $props();
  const ways = $derived((deeds ?? []).filter((x): x is Deed => !!x));

  let task = $state("");
  let followed = $state.raw<Followed | null>(null);
  // The page's item, or the area under the name the console gives it.
  const item = $derived(boundTo(ask.path, about) ?? boundTo(ask.path, placeOf(ask.path)?.label ?? about, true));
  $effect(() => {
    ask.here = about;
    return () => (ask.here = "");
  });
  $effect(() => {
    ask.says(placeholder, suggest);
    return () => ask.says("", []);
  });
  // On a phone one line asks, the shell's at the thumb; here stay the ways.
  const here = $derived(!phone.current || !!task);
</script>

{#snippet row()}
  {#each ways as w, i (i)}
    {#if w.href}<a class="way" href={w.href}><Icon name={w.icon} size={15} />{w.label}</a>
    {:else}<button type="button" class="way" onclick={w.go}><Icon name={w.icon} size={15} />{w.label}</button>{/if}
  {/each}
{/snippet}

{#if ask.can && here && (ask.brain || !ways.length)}
  <section class="dsec dask" class:open={!!task} class:lead={!!deeds}><Fence>
    <div class="da-h" class:vh={!!deeds && !task}><h2>{title}</h2>{#if sub}<small>{sub}</small>{/if}</div>
    {#if task && followed?.t}
      <div class="da-w"><Where f={followed} small /><button type="button" class="lk" onclick={() => (task = "")}>Ask something else</button><a class="lk" href="/agents/{encodeURIComponent(task)}">Open as a page ›</a></div>
    {/if}
    <Talk bind:task bind:followed at="band" face {placeholder} {suggest} lead={ways.length ? row : undefined} about={`the console page ${about}`} {item} />
  </Fence></section>
{:else if ways.length}
  <div class="ways" role="group" aria-label={title} use:more>{@render row()}</div>
{/if}

<style>
  /* What the page is opened for: the box over the whole width, the ways under it. */
  .dsec.dask.lead:not(.open) {
    display: block;
    padding: var(--s4);
  }
  .dsec.dask.lead :global(.tk-box) {
    order: 1;
  }
  .dsec.dask.lead :global(.tk-sug) {
    order: 2;
  }
  .way {
    min-height: 36px;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 5px 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
    text-align: left;
    text-decoration: none;
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .way:hover {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ways .way {
    background: var(--surface);
  }
  .ways .way:hover {
    background: var(--ink);
  }
  /* The box says it already; whoever listens still hears what the part is for. */
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .ways {
    grid-column: 1 / -1;
    display: flex;
    flex-wrap: wrap;
    gap: var(--s2);
  }
  /* One row under the thumb, moved sideways. */
  @media (max-width: 720px) {
    .ways {
      flex-wrap: nowrap;
      margin: 0 calc(-1 * var(--s4));
      padding: 0 var(--s4);
      overflow-x: auto;
      scrollbar-width: none;
    }
    .way {
      flex: none;
      white-space: nowrap;
    }
  }
  @media (pointer: coarse) {
    .way {
      min-height: 44px;
    }
  }
  .da-w {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 16px;
    margin-bottom: var(--s3);
    font-size: var(--t-cap);
  }
  .da-w > :global(.wh) {
    flex: 1;
    min-width: 200px;
  }
</style>
