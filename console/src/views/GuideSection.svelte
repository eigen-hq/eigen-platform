<script lang="ts">
  // One page of the guide, small (E-412, E-427): as help in a sheet and as
  // an agent's how-to answer. Its state in this cell with the page that
  // does it, its picture, the steps with this cell's values, the depth
  // closed, and the other pages of its area.
  import type { Section } from "../lib/guide";
  import { kindOf, measure } from "../lib/guide";
  import Icon from "../ds/Icon.svelte";
  import Body from "../pages/guide/Body.svelte";
  import { icon } from "../pages/guide/icons";
  import Picture from "../pages/guide/Picture.svelte";
  import State from "../pages/guide/State.svelte";

  let { section, here = "", head = true, more = [] }: { section: Section; here?: string; admin?: boolean; head?: boolean; more?: Section[] } = $props();
  // The page that does the step, unless the person is on it.
  const page = $derived(section.page && section.page !== here && section.page !== "/guide" ? section.page : "");
  const size = $derived(measure(section));
</script>

<article class="gs">
  {#if head}
    <header>
      <span class="mt neu"><Icon name={icon(section.icon)} /></span>
      <span class="nm">{section.title}<small>{section.summary}</small></span>
    </header>
  {/if}
  <p class="meta">
    <span>{[kindOf(section.area), size.steps ? `${size.steps} ${size.steps === 1 ? "step" : "steps"}` : "", `${size.minutes} min read`].filter(Boolean).join(" · ")}</span>
    <a class="lk" href="/guide/{section.slug}">Open in the guide ›</a>
  </p>
  <State slug={section.slug} {page} live />
  {#if section.picture}<Picture name={section.picture} />{/if}
  <Body body={section.body} compact />
  {#if more.length}
    <nav class="more" aria-label="More in {section.area}">
      <span class="cap2">More in {section.area}</span>
      {#each more as s (s.slug)}<a href="/guide/{s.slug}"><Icon name={icon(s.icon)} size={14} />{s.title}</a>{/each}
    </nav>
  {/if}
</article>

<style>
  .gs {
    display: grid;
    gap: var(--s4);
    min-width: 0;
    color: var(--ink);
  }
  header {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
  }
  header .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  header .mt :global(svg) {
    width: 16px;
    height: 16px;
  }
  .nm {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.25;
  }
  .nm small {
    display: block;
    margin-top: 4px;
    font-size: var(--t-sm);
    font-weight: 400;
    color: var(--mute);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 6px 12px;
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .meta .lk {
    margin-left: auto;
    text-decoration: none;
  }
  .more {
    display: grid;
    gap: 2px;
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
  }
  .more .cap2 {
    margin-bottom: 4px;
  }
  .more a {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 8px;
    margin: 0 -8px;
    border-radius: var(--r-sm);
    font-size: var(--t-sm);
    color: var(--ink);
    text-decoration: none;
  }
  .more a :global(svg) {
    color: var(--mute);
  }
  .more a:hover {
    background: var(--tint);
  }
</style>
