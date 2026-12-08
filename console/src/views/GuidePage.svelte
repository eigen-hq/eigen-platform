<script lang="ts">
  // A page of the guide in full (E-427): where it sits, what it gets you and
  // how long it takes, how it stands in this cell and the page that does
  // it, its picture, its body, the ask box with the page as context, and
  // the page before and after. Its parts are listed beside it on a wide
  // screen, the one you read marked.
  import { kindOf, measure, neighbours, pageName, parts, type Guide, type Section } from "../lib/guide";
  import { clients } from "../lib/clients";
  import Button from "../lib/ui/Button.svelte";
  import ClientMark from "../lib/ui/ClientMark.svelte";
  import GuideText from "../lib/ui/GuideText.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";
  import Composer from "./Composer.svelte";
  import GuidePicture from "./GuidePicture.svelte";
  import GuideState from "./GuideState.svelte";

  let { guide, section, admin, onnavigate }: { guide: Guide; section: Section; admin: boolean; onnavigate: (href: string) => void } = $props();
  const size = $derived(measure(section));
  const near = $derived(neighbours(guide, section.slug));
  const toc = $derived(parts(section.body).filter((p) => p.heading && p.id) as { heading: string; id: string }[]);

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

<div class="page">
  <article>
    <nav class="crumbs" aria-label="Where this page is">
      <a href="/guide">Guide</a><Icon name="right" size={12} /><span>{section.area}</span>
    </nav>
    <header>
      <Tile icon={section.icon as IconName} size={46} />
      <div>
        <h1>{section.title}</h1>
        <p class="sum">{section.summary}</p>
        <p class="meta">
          <span class="kind">{kindOf(section.area)}</span>
          {#if size.steps}<span>{size.steps} {size.steps === 1 ? "step" : "steps"}</span>{/if}
          <span>{size.minutes} min read</span>
        </p>
      </div>
    </header>

    {#if section.slug === "assistant"}
      <ul class="clients" aria-label="Assistants that connect">
        {#each clients as c (c.id)}<li><ClientMark client={c} size={24} />{c.name}</li>{/each}
      </ul>
    {/if}
    <div class="now">
      <GuideState slug={section.slug} live />
      {#if section.page && section.page !== "/guide"}
        <Button onclick={() => onnavigate(section.page!)}><Icon name="arrow" size={14} stroke={2} />Open {pageName(section.page)}</Button>
      {/if}
    </div>

    {#if section.picture}<GuidePicture name={section.picture} />{/if}

    <GuideText body={section.body} />

    {#if admin}
      <section class="ask" aria-label="Ask about this page">
        <h2><Icon name="agents" size={16} />Still stuck?</h2>
        <p>Ask Ops in your own words. It reads this page and your cell, and answers with your values.</p>
        <Composer big={false} context={{ label: section.title, note: `Asked from the console about the guide's page "${section.title}".` }} />
      </section>
    {/if}

    <nav class="pn" aria-label="Previous and next page">
      {#if near.prev}
        <a class="prev" href="/guide/{near.prev.slug}"><small><Icon name="right" size={12} />Previous</small><strong>{near.prev.title}</strong></a>
      {:else}<span></span>{/if}
      {#if near.next}
        <a class="next" href="/guide/{near.next.slug}"><small>Next<Icon name="right" size={12} /></small><strong>{near.next.title}</strong></a>
      {/if}
    </nav>
  </article>

  {#if toc.length > 1}
    <aside class="toc" aria-label="On this page">
      <h2>On this page</h2>
      <ul>
        {#each toc as t (t.id)}
          <li><a href="#{t.id}" class:on={at === t.id} aria-current={at === t.id ? "location" : undefined}>{t.heading}</a></li>
        {/each}
      </ul>
    </aside>
  {/if}
</div>

<style>
  .page {
    display: grid;
    grid-template-columns: minmax(0, 700px) 200px;
    gap: 56px;
    align-items: start;
  }
  article {
    display: flex;
    flex-direction: column;
    gap: 26px;
    min-width: 0;
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-bottom: -8px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .crumbs a {
    color: var(--color-text);
    text-decoration: none;
  }
  .crumbs a:hover {
    color: var(--color-ink);
  }
  header {
    display: flex;
    align-items: flex-start;
    gap: 16px;
  }
  h1 {
    margin: 0;
    font-size: 32px;
    line-height: 1.15;
    letter-spacing: -0.03em;
  }
  .sum {
    margin: 8px 0 0;
    font-size: 16.5px;
    line-height: 1.5;
    color: var(--color-text);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 12px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .meta span + span::before {
    content: "\00b7";
    margin-right: 6px;
  }
  .kind {
    font-weight: 600;
    color: var(--color-ink);
  }
  .clients {
    display: flex;
    flex-wrap: wrap;
    gap: 8px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 13.5px;
    font-weight: 550;
    color: var(--color-ink);
  }
  .clients li {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .now {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .now:not(:has(*)) {
    display: none;
  }
  .ask {
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 18px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .ask h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 15px;
  }
  .ask p {
    margin: 0 0 6px;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .pn {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 12px;
    padding-top: 8px;
  }
  .pn a {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 14px 16px;
    border-radius: var(--radius-box);
    box-shadow: inset 0 0 0 1px var(--color-line);
    color: inherit;
    text-decoration: none;
  }
  .pn a:hover,
  .pn a:focus-visible {
    box-shadow: inset 0 0 0 1px var(--color-line-strong);
    background: var(--color-hover);
  }
  .pn small {
    display: flex;
    align-items: center;
    gap: 4px;
    font-size: 12px;
    color: var(--color-muted);
  }
  .prev small :global(svg) {
    transform: rotate(180deg);
  }
  .next {
    text-align: right;
    grid-column: 2;
  }
  .next small {
    justify-content: flex-end;
  }
  .pn strong {
    font-size: 14px;
    color: var(--color-ink);
  }
  .toc {
    position: sticky;
    top: 96px;
    font-size: 13px;
  }
  .toc h2 {
    margin: 0 0 10px;
    font-size: 12.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .toc ul {
    margin: 0;
    padding: 0;
    list-style: none;
    border-left: 1px solid var(--color-line);
  }
  .toc a {
    display: block;
    margin-left: -1px;
    padding: 5px 0 5px 12px;
    border-left: 1px solid transparent;
    color: var(--color-muted);
    text-decoration: none;
    line-height: 1.4;
  }
  .toc a:hover {
    color: var(--color-ink);
  }
  .toc a.on {
    border-left-color: var(--color-ink);
    color: var(--color-ink);
    font-weight: 550;
  }
  @media (max-width: 1180px) {
    .page {
      grid-template-columns: minmax(0, 1fr);
    }
    .toc {
      display: none;
    }
  }
  @media (max-width: 720px) {
    h1 {
      font-size: 26px;
    }
    header :global(.tile) {
      display: none;
    }
    .pn {
      grid-template-columns: 1fr;
    }
    .next {
      grid-column: 1;
    }
  }
</style>
