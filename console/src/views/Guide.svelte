<script lang="ts">
  // The guide's home (E-409): every task of running the cell, by area, with
  // a search that answers as you type; a task opens with its steps, this
  // cell's values to copy and the page that does it. For everyone: a person
  // without a role finds how to connect their assistant here too.
  import { matches, readGuide, snippet, type Guide } from "../lib/guide";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";
  import GuideSection from "./GuideSection.svelte";

  let { open, admin, onnavigate }: { open?: string; admin: boolean; onnavigate: (href: string) => void } = $props();
  let guide = $state<Guide | null>(null);
  let failed = $state("");
  $effect(() => {
    readGuide()
      .then((g) => (guide = g))
      .catch((e: unknown) => (failed = e instanceof Error ? e.message : String(e)));
  });

  let q = $state("");
  const found = $derived(guide && q.trim() ? guide.sections.filter((s) => matches(s, q)) : []);
  const section = $derived(open ? guide?.sections.find((s) => s.slug === open) : undefined);
  const area = $derived(section ? guide!.sections.filter((s) => s.area === section.area && s.slug !== section.slug) : []);
  // The three to start with: connect, back up, invite.
  const first = $derived(guide ? ["assistant", "backups", "people"].flatMap((slug) => guide!.sections.filter((s) => s.slug === slug)) : []);
  let search = $state<HTMLInputElement>();
  // "/" puts the cursor in the search, as in most docs.
  function key(e: KeyboardEvent) {
    if (e.key === "/" && !open && document.activeElement?.tagName !== "INPUT" && document.activeElement?.tagName !== "TEXTAREA") {
      e.preventDefault();
      search?.focus();
    }
  }
</script>

<svelte:window onkeydown={key} />

{#if failed}
  <p class="fail" role="alert">The guide cannot be read: {failed}</p>
{:else if !guide}
  <p class="empty plain">Reading the guide</p>
{:else if open && section}
  <div class="read">
    <nav class="crumbs" aria-label="Guide">
      <a href="/guide"><Icon name="book" size={14} />Guide</a><span aria-hidden="true">/</span><span>{section.area}</span>
    </nav>
    <div class="cols">
      <GuideSection {section} {admin} {onnavigate} />
      {#if area.length}
        <aside aria-label="More in {section.area}">
          <h3>More in {section.area}</h3>
          <ul>
            {#each area as s (s.slug)}
              <li><a href="/guide/{s.slug}"><Icon name={s.icon as IconName} size={15} /><span>{s.title}</span></a></li>
            {/each}
          </ul>
        </aside>
      {/if}
    </div>
  </div>
{:else if open}
  <p class="fail" role="alert">The guide has no section {open}. <a href="/guide">All of the guide</a></p>
{:else}
  <header class="hero">
    <div class="intro">
      <h1>Guide</h1>
      <p>How to run your cell, task by task, with this cell's own addresses. The agents answer from it too: ask them in the ask box, or ask your own assistant.</p>
    </div>
    <label class="search">
      <Icon name="search" size={18} />
      <input type="search" bind:this={search} bind:value={q} placeholder="What do you want to do? e.g. restore, invite, phone" aria-label="Search the guide" />
      <kbd aria-hidden="true">/</kbd>
    </label>
  </header>

  {#if q.trim()}
    <section class="results" aria-label="Matches">
      {#if found.length}
        <ul>
          {#each found as s (s.slug)}
            <li>
              <a href="/guide/{s.slug}">
                <Tile icon={s.icon as IconName} size={34} />
                <span><strong>{s.title}</strong><small>{snippet(s, q)}</small></span>
                <em>{s.area}</em>
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="empty plain">Nothing in the guide matches. {#if admin}Ask the agents in the ask box on <a href="/">Overview</a>: they also read the API's own description.{/if}</p>
      {/if}
    </section>
  {:else}
    <section class="first" aria-label="Start with">
      {#each first as s (s.slug)}
        <a href="/guide/{s.slug}">
          <Tile icon={s.icon as IconName} size={40} />
          <strong>{s.title}</strong>
          <small>{s.summary}</small>
        </a>
      {/each}
    </section>
    <div class="areas">
      {#each guide.areas as a (a)}
        {@const list = guide.sections.filter((s) => s.area === a)}
        {#if list.length}
          <section class="area" aria-label={a}>
            <h2>{a}</h2>
            <ul>
              {#each list as s (s.slug)}
                <li>
                  <a href="/guide/{s.slug}">
                    <Icon name={s.icon as IconName} size={16} />
                    <span><strong>{s.title}</strong><small>{s.summary}</small></span>
                  </a>
                </li>
              {/each}
            </ul>
          </section>
        {/if}
      {/each}
    </div>
  {/if}
{/if}

<style>
  .hero {
    display: grid;
    gap: 22px;
    margin-bottom: 30px;
  }
  h1 {
    margin: 0;
    font-size: 40px;
    letter-spacing: -0.03em;
  }
  .intro p {
    max-width: 62ch;
    margin: 8px 0 0;
    color: var(--color-muted);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 12px;
    max-width: 680px;
    padding: 0 16px;
    height: 54px;
    border-radius: 14px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line-strong), 0 8px 30px -18px var(--color-stack);
    color: var(--color-muted);
  }
  .search:focus-within {
    box-shadow: 0 0 0 2px var(--color-ink), 0 8px 30px -18px var(--color-stack);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: 16px;
    color: var(--color-ink);
    outline: none;
  }
  kbd {
    padding: 1px 7px;
    border-radius: 5px;
    box-shadow: 0 0 0 1px var(--color-line);
    font-size: 12px;
  }
  /* The three to start with: larger, side by side. */
  .first {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 12px;
    margin-bottom: 40px;
  }
  .first a {
    display: grid;
    gap: 8px;
    align-content: start;
    padding: 18px;
    border-radius: 16px;
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    color: inherit;
    text-decoration: none;
  }
  .first a:hover,
  .first a:focus-visible {
    box-shadow: 0 0 0 1px var(--color-line-strong);
    background: var(--color-hover);
  }
  .first strong {
    margin-top: 4px;
    font-size: 15.5px;
  }
  .first small {
    color: var(--color-muted);
    line-height: 1.5;
  }
  /* Every area as a column of the table of contents. */
  .areas {
    columns: 3 280px;
    column-gap: 36px;
  }
  .area {
    break-inside: avoid;
    margin-bottom: 30px;
  }
  .area h2 {
    margin: 0 0 8px;
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--color-muted);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .area a {
    display: flex;
    gap: 10px;
    padding: 7px 8px;
    margin: 0 -8px;
    border-radius: 9px;
    color: var(--color-ink);
    text-decoration: none;
  }
  .area a :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--color-muted);
  }
  .area a:hover,
  .area a:focus-visible {
    background: var(--color-hover);
  }
  .area span,
  .results span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .area strong {
    font-size: 14px;
    font-weight: 600;
  }
  .area small {
    font-size: 12.5px;
    line-height: 1.45;
    color: var(--color-muted);
  }
  .results li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .results a {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 6px;
    color: inherit;
    text-decoration: none;
  }
  .results a:hover {
    background: var(--color-hover);
  }
  .results span {
    flex: 1;
  }
  .results small {
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .results em {
    font-style: normal;
    font-size: 12px;
    color: var(--color-muted);
  }
  .crumbs {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 22px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .crumbs a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--color-ink);
    text-decoration: none;
  }
  .cols {
    display: grid;
    grid-template-columns: minmax(0, 72ch) minmax(200px, 260px);
    gap: 48px;
    align-items: start;
  }
  aside {
    position: sticky;
    top: 80px;
  }
  aside h3 {
    margin: 0 0 8px;
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 0.04em;
    text-transform: uppercase;
    color: var(--color-muted);
  }
  aside a {
    display: flex;
    gap: 8px;
    padding: 6px 0;
    font-size: 13.5px;
    color: var(--color-text);
    text-decoration: none;
  }
  aside a:hover {
    color: var(--color-ink);
  }
  aside a :global(svg) {
    flex: none;
    margin-top: 2px;
    color: var(--color-muted);
  }
  @media (max-width: 860px) {
    .cols {
      grid-template-columns: 1fr;
      gap: 32px;
    }
    aside {
      position: static;
    }
    h1 {
      font-size: 32px;
    }
  }
  .fail {
    color: var(--color-warn-text);
  }
  .empty {
    color: var(--color-muted);
  }
</style>
