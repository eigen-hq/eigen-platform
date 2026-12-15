<script lang="ts">
  // A page of the guide in full (E-427): what it gets you and how long it
  // takes, how it stands in this cell with the page that does it, its
  // picture, its body, the agent to ask with the page as context, and the
  // page before and after. Its parts are listed beside it on a wide screen,
  // the one you read marked.
  import { kindOf, measure, neighbours, parts, type Guide, type Section } from "../../lib/guide";
  import { clients } from "../../lib/clients";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Body from "./Body.svelte";
  import Picture from "./Picture.svelte";
  import State from "./State.svelte";

  let { guide, section }: { guide: Guide; section: Section } = $props();
  const size = $derived(measure(section));
  const near = $derived(neighbours(guide, section.slug));
  const toc = $derived(parts(section.body).filter((p) => p.heading && p.id) as { heading: string; id: string }[]);
  const page = $derived(section.page && section.page !== "/guide" ? section.page : "");

  // The part on screen: the last heading above the top third.
  let at = $state("");
  $effect(() => {
    void section.slug;
    const spy = () => {
      let cur = "";
      for (const t of toc) {
        const el = document.getElementById(t.id);
        if (el && el.getBoundingClientRect().top < innerHeight / 3) cur = t.id;
      }
      at = cur;
    };
    addEventListener("scroll", spy, { passive: true });
    spy();
    return () => removeEventListener("scroll", spy);
  });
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
  <span class="dh-n">{[kindOf(section.area), size.steps ? `${size.steps} ${size.steps === 1 ? "step" : "steps"}` : "", `${size.minutes} min read`].filter(Boolean).join(" · ")}</span>
</div>
<div class="dwrap">
  <div class="doc" class:wide={toc.length > 1}>
    <article class="dsec">
      {#if section.slug === "assistant"}
        <ul class="clients" aria-label="Assistants that connect">
          {#each clients.filter((c) => c.id !== "other") as c (c.id)}<li><AppIcon title={c.name} mark={mark([c.logo])} size={28} /><span>{c.name}</span></li>{/each}
        </ul>
      {/if}
      <State slug={section.slug} {page} live />
      {#if section.picture}<Picture name={section.picture} />{/if}
      <Body body={section.body} />
    </article>
    {#if toc.length > 1}
      <aside class="toc" aria-label="On this page">
        <span class="cap2">On this page</span>
        <ul>
          {#each toc as t (t.id)}<li><a href="#{t.id}" class:on={at === t.id} aria-current={at === t.id ? "location" : undefined}>{t.heading}</a></li>{/each}
        </ul>
      </aside>
    {/if}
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
  .doc {
    display: grid;
    gap: var(--s5);
    align-items: start;
  }
  .doc.wide {
    grid-template-columns: minmax(0, 1fr) 220px;
  }
  article {
    display: grid;
    gap: var(--s5);
    padding: var(--s6) var(--s8) var(--s8);
  }
  article > :global(*) {
    max-width: 760px;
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
  .toc {
    position: sticky;
    top: 96px;
    display: grid;
    gap: 8px;
    padding: var(--s4) 0 0;
  }
  .toc ul {
    margin: 0;
    padding: 0;
    list-style: none;
    border-left: 1.5px solid var(--hl);
  }
  .toc a {
    display: block;
    margin-left: -1.5px;
    padding: 5px 0 5px 12px;
    border-left: 1.5px solid transparent;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    text-decoration: none;
  }
  .toc a:hover {
    color: var(--ink);
  }
  .toc a.on {
    border-left-color: var(--ink);
    color: var(--ink);
    font-weight: 500;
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
  @media (max-width: 1100px) {
    .doc.wide {
      grid-template-columns: minmax(0, 1fr);
    }
    .toc {
      display: none;
    }
  }
  @media (max-width: 720px) {
    article {
      padding: var(--s5);
    }
  }
</style>
