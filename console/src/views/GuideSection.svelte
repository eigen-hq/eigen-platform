<script lang="ts">
  // One page of the guide, small (E-412, E-427): as help in a drawer and as
  // an agent's how-to answer. Its state in this cell, the page that does
  // it, its picture, the steps with this cell's values, the depth closed,
  // the other pages of its area (in a drawer) and the ask box with the
  // page as context.
  import type { Section } from "../lib/guide";
  import { clients } from "../lib/clients";
  import { kindOf, measure, pageName } from "../lib/guide";
  import Button from "../lib/ui/Button.svelte";
  import ClientMark from "../lib/ui/ClientMark.svelte";
  import GuideText from "../lib/ui/GuideText.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";
  import Composer from "./Composer.svelte";
  import GuidePicture from "./GuidePicture.svelte";
  import GuideState from "./GuideState.svelte";

  let {
    section,
    here = "",
    admin = false,
    head = true,
    more = [],
    onnavigate,
  }: { section: Section; here?: string; admin?: boolean; head?: boolean; more?: Section[]; onnavigate?: (href: string) => void } = $props();
  // The page that does the step, unless the person is on it.
  const page = $derived(section.page && section.page !== here ? section.page : "");
  const size = $derived(measure(section));
  // Without the page's own navigate, as the console's links do: the page
  // follows the address.
  function go(href: string) {
    if (onnavigate) return onnavigate(href);
    history.pushState(null, "", href);
    dispatchEvent(new PopStateEvent("popstate"));
  }
</script>

<article class="section">
  {#if head}
    <header>
      <Tile icon={section.icon as IconName} size={34} />
      <div>
        <h2>{section.title}</h2>
        <p>{section.summary}</p>
      </div>
    </header>
  {/if}
  <p class="meta">
    <span>{kindOf(section.area)}</span>
    {#if size.steps}<span>{size.steps} {size.steps === 1 ? "step" : "steps"}</span>{/if}
    <span>{size.minutes} min read</span>
  </p>
  {#if section.slug === "assistant"}
    <ul class="clients" aria-label="Assistants that connect">
      {#each clients as c (c.id)}<li><ClientMark client={c} size={24} />{c.name}</li>{/each}
    </ul>
  {/if}
  <GuideState slug={section.slug} live />
  <div class="acts">
    {#if page}<Button onclick={() => go(page)}><Icon name="arrow" size={14} stroke={2} />Open {pageName(page)}</Button>{/if}
    <Button kind="outline" onclick={() => go(`/guide/${section.slug}`)}><Icon name="book" size={14} />Open in the guide</Button>
  </div>
  {#if section.picture}<GuidePicture name={section.picture} compact />{/if}
  <GuideText body={section.body} compact />
  {#if more.length}
    <nav class="more" aria-label="More in {section.area}">
      <h3>More in {section.area}</h3>
      <ul>
        {#each more as s (s.slug)}<li><a href="/guide/{s.slug}"><Icon name={s.icon as IconName} size={15} /><span>{s.title}</span></a></li>{/each}
      </ul>
    </nav>
  {/if}
  {#if admin}
    <div class="ask">
      <Composer big={false} context={{ label: section.title, note: `Asked from the console about the guide's page "${section.title}".` }} />
    </div>
  {/if}
</article>

<style>
  .section {
    display: flex;
    flex-direction: column;
    gap: 16px;
    min-width: 0;
  }
  header {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  h2 {
    margin: 0;
    font-size: 18px;
    letter-spacing: -0.02em;
    line-height: 1.2;
  }
  header p {
    margin: 4px 0 0;
    color: var(--color-muted);
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    font-size: 12px;
    color: var(--color-muted);
  }
  .meta span + span::before {
    content: "\00b7";
    margin-right: 6px;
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
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .ask {
    padding-top: 6px;
  }
  .more {
    padding-top: 14px;
    border-top: 1px solid var(--color-hairline);
  }
  .more h3 {
    margin: 0 0 6px;
    font-size: 13px;
    color: var(--color-ink);
  }
  .more ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .more a {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 6px 8px;
    margin: 0 -8px;
    border-radius: 8px;
    font-size: 13.5px;
    color: var(--color-text);
    text-decoration: none;
  }
  .more a :global(svg) {
    color: var(--color-muted);
  }
  .more a:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
</style>
