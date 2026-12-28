<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { IconName } from "@cell/ui/icons";
  import Fence from "./Fence.svelte";
  export type Stop = {
    key: string;
    title: string;
    note?: string;
    icon?: IconName;
    /** Known things instead of an icon: a stack of logos. */
    marks?: { title: string; mark?: Mark }[];
    /** It is not there yet: an empty place that waits. */
    empty?: boolean;
    /** The agent itself. */
    agent?: boolean;
  };
</script>

<script lang="ts">
  // What a place looks like before anything is in it: what will happen here
  // as one picture, told from left to right, and beside it the one step that
  // starts it. An empty page is most people's first look at a feature, so it
  // shows what the feature does for them instead of saying that nothing is
  // there.
  import type { Snippet } from "svelte";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Wires from "../viz/Wires.svelte";

  let {
    stops,
    title,
    why = "",
    label,
    picture,
    children,
  }: {
    /** The picture: what leads to what. */
    stops?: Stop[];
    title: string;
    /** Only what somebody learns by it; the title and the button often say it all. */
    why?: string;
    /** The picture in words, for a screen reader. */
    label: string;
    /** A picture of its own instead of the stops. */
    picture?: Snippet;
    /** The step that starts it. */
    children?: Snippet;
  } = $props();
</script>

<section class="dsec wide fi" class:tall={!!picture}><Fence>
  <div class="stage" role="img" aria-label={label}>
    {#if picture}{@render picture()}
    {:else if stops}
      <div class="way">
        <Wires mid wires={stops.slice(1).map((s, i) => ({ from: stops[i]!.key, to: s.key, dashed: s.empty || stops[i]!.empty }))} />
        {#each stops as s, i (s.key)}
          <div class="stop" class:empty={s.empty} style:--i={i}>
            <span class="o" data-at={s.key} class:pile={(s.marks?.length ?? 0) > 1}>
              {#if s.agent}<Mascot mood="happy" size={44} />
              {:else if s.marks}{#each s.marks as m, j}<span class="t" style:--j={j}><AppIcon title={m.title} mark={m.mark} size={44} /></span>{/each}
              {:else if s.icon}<Icon name={s.icon} size={30} />{/if}
            </span>
            <span class="w"><b>{s.title}</b>{#if s.note}<small>{s.note}</small>{/if}</span>
          </div>
        {/each}
      </div>
    {/if}
  </div>
  <div class="say">
    <b class="h">{title}</b>
    {#if why}<p>{why}</p>{/if}
    {@render children?.()}
  </div>
</Fence></section>

<style>
  .fi {
    display: grid;
    grid-template-columns: minmax(0, 1.55fr) minmax(280px, 1fr);
    gap: var(--s6);
    align-items: center;
    padding: 12px;
  }
  .stage {
    align-self: stretch;
    display: grid;
    align-items: center;
    min-height: 300px;
    border-radius: calc(var(--r-lg) - 8px);
    background: var(--bg-page);
    overflow: hidden;
  }
  .tall .stage {
    min-height: 420px;
  }
  .way {
    position: relative;
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    padding: var(--s6) clamp(16px, 4%, 40px);
  }
  .stop {
    display: grid;
    justify-items: center;
    gap: 14px;
    width: 128px;
    text-align: center;
  }
  .o {
    position: relative;
    display: grid;
    place-items: center;
    width: 84px;
    height: 84px;
    border-radius: 26px;
    background: var(--surface);
    box-shadow: 0 10px 30px color-mix(in oklch, var(--ink) 7%, transparent);
  }
  .empty .o {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    color: var(--t2);
  }
  .o .t {
    display: inline-flex;
  }
  /* Two or three known things, laid over each other like cards. */
  .pile .t {
    grid-area: 1 / 1;
    border-radius: 12px;
    box-shadow: 0 0 0 2px var(--surface);
    transform: translate(calc((var(--j) - 1) * 15px), calc((var(--j) - 1) * 5px)) rotate(calc((var(--j) - 1) * 7deg));
  }
  .w b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  .w small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
    text-wrap: balance;
  }
  .say {
    padding: var(--s5) var(--s5) var(--s5) 0;
    min-width: 0;
  }
  .h {
    display: block;
    font-size: var(--t-title);
    font-weight: 600;
    line-height: 1.25;
    text-wrap: balance;
  }
  .h:not(:has(+ p)) {
    margin-bottom: var(--s4);
  }
  .say p {
    margin: 8px 0 var(--s5);
    font-size: var(--t-body);
    line-height: 1.5;
    color: var(--t2);
    text-wrap: pretty;
  }
  @media (prefers-reduced-motion: no-preference) {
    .stop {
      animation: rise 0.5s calc(var(--i) * 90ms) var(--ease) backwards;
    }
  }
  @container sec (max-width: 860px) {
    .stage {
      min-height: 0;
    }
  }
  @media (max-width: 1080px) {
    .fi {
      grid-template-columns: minmax(0, 1fr);
      gap: 0;
    }
    .say {
      padding: var(--s5) var(--s2) var(--s2);
    }
  }
  /* On a phone the picture is read downward, like the text below it. */
  @media (max-width: 720px) {
    .tall .stage {
      min-height: 340px;
    }
    .way {
      flex-direction: column;
      gap: var(--s6);
      padding: var(--s5);
    }
    .stop {
      grid-template-columns: 56px minmax(0, 1fr);
      justify-items: start;
      align-items: center;
      width: 100%;
      text-align: left;
    }
    .o {
      width: 56px;
      height: 56px;
      border-radius: 18px;
    }
    .o > :global(*) {
      zoom: 0.72;
    }
    .w small {
      font-size: var(--t-sm);
    }
  }
</style>
