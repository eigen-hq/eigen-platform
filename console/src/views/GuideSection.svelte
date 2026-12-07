<script lang="ts">
  // One task of the guide (E-412): what it gets the person, how it stands
  // in this cell, the page that does it, the steps with this cell's values,
  // and the ask box with the task as context. On the Guide page, as help on
  // a page and as an agent's how-to answer.
  import type { Section } from "../lib/guide";
  import { clients } from "../lib/clients";
  import { pageName } from "../lib/guide";
  import Button from "../lib/ui/Button.svelte";
  import ClientMark from "../lib/ui/ClientMark.svelte";
  import GuideText from "../lib/ui/GuideText.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";
  import Composer from "./Composer.svelte";
  import GuideState from "./GuideState.svelte";

  let {
    section,
    compact = false,
    here = "",
    admin = false,
    head = true,
    onnavigate,
  }: { section: Section; compact?: boolean; here?: string; admin?: boolean; head?: boolean; onnavigate?: (href: string) => void } = $props();
  // The page that does the step, unless the person is on it.
  const page = $derived(section.page && section.page !== here ? section.page : "");
  // Without the page's own navigate, as the console's links do: the page
  // follows the address.
  function go(href: string) {
    if (onnavigate) return onnavigate(href);
    history.pushState(null, "", href);
    dispatchEvent(new PopStateEvent("popstate"));
  }
</script>

<article class="section" class:compact>
  {#if head}
    <header>
      <Tile icon={section.icon as IconName} size={compact ? 34 : 44} />
      <div>
        <h2>{section.title}</h2>
        <p>{section.summary}</p>
      </div>
    </header>
  {/if}
  {#if section.slug === "assistant"}
    <ul class="clients" aria-label="Assistants that connect">
      {#each clients as c (c.id)}<li><ClientMark client={c} size={24} />{c.name}</li>{/each}
    </ul>
  {/if}
  <GuideState slug={section.slug} live />
  {#if page || compact}
    <div class="acts">
      {#if page}<Button onclick={() => go(page)}><Icon name="arrow" size={14} stroke={2} />Open {pageName(page)}</Button>{/if}
      {#if compact}<Button kind="outline" onclick={() => go(`/guide/${section.slug}`)}><Icon name="book" size={14} />Open in the guide</Button>{/if}
    </div>
  {/if}
  <GuideText body={section.body} {compact} />
  {#if admin}
    <div class="ask">
      <Composer big={false} context={{ label: section.title, note: `Asked from the console about the guide's section "${section.title}".` }} />
    </div>
  {/if}
</article>

<style>
  .section {
    display: flex;
    flex-direction: column;
    gap: 20px;
    min-width: 0;
  }
  .compact {
    gap: 16px;
  }
  header {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  h2 {
    margin: 0;
    font-size: 24px;
    letter-spacing: -0.02em;
    line-height: 1.2;
  }
  .compact h2 {
    font-size: 18px;
  }
  header p {
    margin: 4px 0 0;
    color: var(--color-muted);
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
</style>
