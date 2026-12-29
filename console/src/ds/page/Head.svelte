<script lang="ts">
  // The head of an area page (E-552): one sentence that answers the
  // question the person brings, a line under it, and while the agent acts
  // there, what it does with a way to ask it about that.
  import type { Snippet } from "svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { holds } from "@cell/ui/holds";
  import Gloss from "./Gloss.svelte";

  let {
    title,
    sub = "",
    acting = false,
    dot = "",
    about,
    hold = "",
    ready = true,
    children,
  }: {
    title: string;
    sub?: string;
    /** The agent acts here right now: the line says what it does. */
    acting?: boolean;
    /** The state dot before the line: calm, warn or bad; none where nothing is known yet. */
    dot?: "" | "warn" | "wait" | "bad" | "none";
    /** What "What exactly are you doing?" asks the agent about. */
    about?: string;
    /** Where its words change once more is read: its place under this name until ready (holds.ts). */
    hold?: string;
    ready?: boolean;
    children?: Snippet;
  } = $props();
</script>

<div class="head" {@attach hold ? holds(hold, ready) : undefined}>
  <h1 class="h1" class:long={title.length > 48}>{title}</h1>
  {#if sub}
    <div class="sub">
      {#if acting}
        <Mascot mood="think" size={28} ring />
        <span class="hst"
          ><span class="agentv">{sub}</span>{#if about && ask.can}<button class="lk" onclick={() => ask.open("What exactly are you doing?", about, true)}>What exactly are you doing?</button>{/if}</span
        >
      {:else}
        {#if dot !== "none"}<span class="sdot {dot}"></span>{/if}<span class="hst"><Gloss text={sub} /></span>
      {/if}
    </div>
  {/if}
  {@render children?.()}
</div>

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
    position: relative;
  }
  .h1 {
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
    text-wrap: balance;
    overflow-wrap: break-word;
    margin: 0;
  }
  .sub {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    margin-top: var(--s3);
    font-size: var(--t-lead);
    color: var(--mute);
    min-height: 28px;
    line-height: var(--lh);
  }
  .hst {
    flex: 1 1 0;
    min-width: 0;
    padding-top: calc((28px - 1.45em) / 2);
    text-wrap: pretty;
  }
  .hst .lk {
    margin-left: 8px;
    white-space: nowrap;
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .sdot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
    position: relative;
    margin: 12px 2px 0;
  }
  .sdot::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: 50%;
    background: inherit;
  }
  :global(:root[data-lv]) .sdot::after {
    animation: ping 2.8s var(--ease, ease) infinite;
  }
  .sdot.warn {
    background: var(--warn);
  }
  .sdot.wait {
    background: var(--ink);
  }
  .sdot.bad {
    background: var(--bad);
  }
  @media (max-width: 720px) {
    .head {
      padding: var(--s3) var(--s4) 0;
    }
    .h1 {
      font-size: 30px;
      line-height: 1.12;
      letter-spacing: var(--tr-t);
    }
    .sub {
      margin-top: 6px;
      gap: 8px;
      font-size: var(--t-body);
      min-height: 0;
    }
    .sdot {
      margin: 7px 1px 0;
    }
    .hst {
      padding-top: 0;
    }
    /* A person's own sentence as the title: it still leaves room for the page. */
    .h1.long {
      font-size: 24px;
    }
    .hst .lk {
      display: block;
      margin: 4px 0 0;
      white-space: normal;
      text-align: left;
    }
  }
</style>
