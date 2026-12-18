<script lang="ts">
  // A page of the guide in full (E-427): its body, beside it what it is
  // about as a picture, how it stands in this cell, the page that does it
  // and the agent to do it with; then the agent to ask with the page as
  // context, and the page before and after.
  import { measure, neighbours, type Guide, type Section } from "../../lib/guide";
  import { clients } from "../../lib/clients";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Body from "./Body.svelte";
  import Picture from "./Picture.svelte";
  import State from "./State.svelte";
  import TopicArt from "./TopicArt.svelte";

  let { guide, section, onsearch }: { guide: Guide; section: Section; onsearch: () => void } = $props();
  const size = $derived(measure(section));
  const near = $derived(neighbours(guide, section.slug));
  const page = $derived(section.page && section.page !== "/guide" ? section.page : "");

  // A concept that brings its own picture and has nothing to do needs no column beside it.
  const side = $derived(!section.picture || !!page || size.steps > 0);
  // An address with a part (#set-the-target) opens at it, Details opened.
  $effect(() => {
    void section.slug;
    const id = decodeURIComponent(location.hash.slice(1));
    if (!id) return;
    requestAnimationFrame(() => {
      const el = document.getElementById(id);
      if (el instanceof HTMLDetailsElement) el.open = true;
      el?.scrollIntoView({ block: "start" });
    });
  });
</script>

<Head title={section.title} sub={section.summary} />

<div class="dh">
  <span class="ct"><a class="bk" href="/guide" aria-label="Back to the guide" title="Back to the guide"><Icon name="back" size={14} /></a><a class="cs" href="/guide">Guide</a><i>/</i><span>{section.area}</span></span>
  <button type="button" class="lk" onclick={onsearch}>Search the guide ›</button>
</div>
<div class="dwrap">
  <div class="doc" class:alone={!side}>
    <article class="dsec">
      {#if section.slug === "assistant"}
        <ul class="clients" aria-label="Assistants that connect">
          {#each clients.filter((c) => c.id !== "other") as c (c.id)}<li><AppIcon title={c.name} mark={mark([c.logo])} size={28} /><span>{c.name}</span></li>{/each}
        </ul>
      {/if}
      {#if section.picture}<Picture name={section.picture} />{/if}
      <Body body={section.body} />
    </article>
    {#if side}<aside class="dsec side">
      {#if !section.picture}<TopicArt area={section.area} />{/if}
      <span class="cap2">{[size.steps ? `${size.steps} ${size.steps === 1 ? "step" : "steps"}` : "", `${size.minutes} min read`].filter(Boolean).join(", ")}</span>
      <State slug={section.slug} {page} live stacked />
      {#if ask.can && size.steps}
        <button type="button" class="with" onclick={() => ask.open(`Let us do this together: ${section.title}. First ask me what you need to know, such as which app or which person. Then do what you may do yourself, and tell me what stays with me.`, `the guide's page "${section.title}"`, true)}><Mascot mood="happy" size={28} /><span><b>Do it with me</b><small>I do what I may, you decide the rest</small></span></button>
      {/if}
    </aside>{/if}
  </div>
</div>

<div class="dgrid">
  <AskBand title="Still stuck?" sub="Ask me in your own words. I read this page and your cell, and answer with your values." placeholder="What is unclear?" about={`the guide's page "${section.title}"`} />
  {#if near.prev}
    <a class="dsec pn" href="/guide/{near.prev.slug}"><span class="cap2"><Icon name="back" size={12} />Previous</span><b>{near.prev.title}</b></a>
  {:else}<span></span>{/if}
  {#if near.next}
    <a class="dsec pn next" href="/guide/{near.next.slug}"><span class="cap2">Next<Icon name="go" size={12} /></span><b>{near.next.title}</b></a>
  {/if}
</div>

<style>
  .dh .ct {
    gap: 10px;
  }
  .bk {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
    display: grid;
    place-items: center;
    color: var(--ink);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .bk:hover,
  .bk:focus-visible {
    background: var(--ink);
    color: var(--bg-page);
  }
  .cs {
    color: var(--t2);
    font-weight: 500;
    text-decoration: none;
  }
  .cs:hover {
    color: var(--ink);
  }
  .ct i {
    font-style: normal;
    opacity: 0.4;
  }
  .dh .lk {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .doc {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 280px;
    gap: var(--s3);
    align-items: start;
  }
  .doc.alone {
    grid-template-columns: minmax(0, 1fr);
  }
  article {
    display: grid;
    gap: var(--s5);
    padding: var(--s6) var(--s8) var(--s8);
  }
  article > :global(*) {
    max-width: 760px;
  }
  /* What it is about and the way to do it stay in sight while you read. */
  .side {
    position: sticky;
    top: 84px;
    display: grid;
    gap: 14px;
  }
  .side .cap2 {
    font-size: var(--t-cap);
  }
  .with {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 12px 14px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    text-align: left;
    transition: transform var(--d1) var(--ease);
  }
  .with :global(.m) {
    color: inherit;
  }
  .with:hover {
    transform: translateY(-1px);
  }
  .with b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .with small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    opacity: 0.75;
  }
  .clients {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .clients li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  /* The page before and after, as two cards. */
  .pn {
    display: grid;
    gap: 6px;
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .pn:hover,
  .pn:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .pn .cap2 {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
  }
  .pn b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .next {
    text-align: right;
  }
  .next .cap2 {
    justify-content: flex-end;
  }
  @media (max-width: 1000px) {
    .doc {
      grid-template-columns: minmax(0, 1fr);
    }
    .side {
      position: static;
      order: -1;
    }
  }
  @media (max-width: 720px) {
    article {
      padding: var(--s5);
    }
  }
</style>
