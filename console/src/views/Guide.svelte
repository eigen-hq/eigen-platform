<script lang="ts">
  // The guide as a docs site inside the console (E-412, E-427): a menu of
  // every page by area on the left, the front page or a page in the middle,
  // and a search over all of it. For everyone: a person without a role
  // finds how to connect their assistant here too. On a narrow screen the
  // menu opens from a bar above the page.
  import type { Guide } from "../lib/guide";
  import { readGuide } from "../lib/guidestate";
  import Icon from "../lib/ui/Icon.svelte";
  import GuideHome from "./GuideHome.svelte";
  import GuidePage from "./GuidePage.svelte";
  import GuideSearch from "./GuideSearch.svelte";

  let { open, admin, onnavigate }: { open?: string; admin: boolean; onnavigate: (href: string) => void } = $props();
  let guide = $state<Guide | null>(null);
  let failed = $state("");
  $effect(() => {
    readGuide()
      .then((g) => (guide = g))
      .catch((e: unknown) => (failed = e instanceof Error ? e.message : String(e)));
  });

  const section = $derived(open ? guide?.sections.find((s) => s.slug === open) : undefined);
  let searching = $state(false);
  let menu = $state(false);
  $effect(() => {
    void open;
    menu = false;
  });
  // Cmd or Ctrl K, and "/" outside a field, open the search, as in most docs.
  function key(e: KeyboardEvent) {
    const typing = e.target instanceof HTMLElement && (e.target.closest("input, textarea, select, [contenteditable]") || e.target.isContentEditable);
    if ((e.key === "k" && (e.metaKey || e.ctrlKey)) || (e.key === "/" && !typing && !e.metaKey && !e.ctrlKey)) {
      e.preventDefault();
      searching = true;
    }
  }
  // A hit at a part of the page on screen scrolls there; another page
  // opens at it by itself.
  function pick(href: string) {
    searching = false;
    onnavigate(href);
    const id = decodeURIComponent(href.split("#")[1] ?? "");
    if (!id) return;
    requestAnimationFrame(() => {
      const el = document.getElementById(id);
      if (el instanceof HTMLDetailsElement) el.open = true;
      el?.scrollIntoView({ block: "start" });
    });
  }
</script>

<svelte:window onkeydown={key} />

{#if failed}
  <p class="fail" role="alert">The guide cannot be read: {failed}</p>
{:else if !guide}
  <p class="empty">Reading the guide</p>
{:else}
  <div class="docs">
    <div class="bar">
      <button type="button" onclick={() => (menu = !menu)} aria-expanded={menu} aria-controls="guide-menu"><Icon name={menu ? "x" : "more"} size={16} />{menu ? "Close" : "All pages"}</button>
      <span>{section?.area ?? "Guide"}</span>
      <button type="button" class="icon" onclick={() => (searching = true)} aria-label="Search the guide"><Icon name="search" size={16} /></button>
    </div>

    <nav id="guide-menu" class="menu" class:open={menu} aria-label="Guide">
      <button type="button" class="find" onclick={() => (searching = true)}>
        <Icon name="search" size={15} /><span>Search</span><kbd>/</kbd>
      </button>
      <a class="front" class:on={!open} href="/guide" aria-current={!open ? "page" : undefined}><Icon name="book" size={15} />Guide home</a>
      {#each guide.areas as a (a)}
        {@const list = guide.sections.filter((s) => s.area === a)}
        {#if list.length}
          <section>
            <h2>{a}</h2>
            <ul>
              {#each list as s (s.slug)}
                <li><a href="/guide/{s.slug}" class:on={s.slug === open} aria-current={s.slug === open ? "page" : undefined}>{s.title}</a></li>
              {/each}
            </ul>
          </section>
        {/if}
      {/each}
    </nav>

    <div class="main">
      {#if open && section}
        {#key section.slug}<GuidePage {guide} {section} {admin} {onnavigate} />{/key}
      {:else if open}
        <p class="fail" role="alert">The guide has no page {open}. <a href="/guide">Guide home</a></p>
      {:else}
        <GuideHome {guide} {admin} onsearch={() => (searching = true)} />
      {/if}
    </div>
  </div>
  {#if searching}<GuideSearch {guide} {admin} onclose={() => (searching = false)} onpick={pick} />{/if}
{/if}

<style>
  .docs {
    display: grid;
    grid-template-columns: 232px minmax(0, 1fr);
    gap: 48px;
    align-items: start;
  }
  .bar {
    display: none;
  }
  .menu {
    position: sticky;
    top: 88px;
    max-height: calc(100vh - 110px);
    overflow-y: auto;
    padding: 2px 8px 24px 2px;
    margin-left: -10px;
    scrollbar-width: thin;
  }
  .find {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    height: 36px;
    margin-bottom: 10px;
    padding: 0 8px 0 10px;
    border: 0;
    border-radius: var(--radius-control);
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
    color: var(--color-muted);
    font: inherit;
    font-size: 13.5px;
    cursor: pointer;
  }
  .find span {
    flex: 1;
    text-align: left;
  }
  .find:hover,
  .find:focus-visible {
    box-shadow: 0 0 0 1px var(--color-line-strong);
    color: var(--color-ink);
  }
  kbd {
    padding: 0 6px;
    border-radius: 5px;
    box-shadow: 0 0 0 1px var(--color-line);
    font: inherit;
    font-size: 11.5px;
  }
  section {
    margin-top: 18px;
  }
  h2 {
    margin: 0 0 4px;
    padding-left: 10px;
    font-size: 12.5px;
    font-weight: 650;
    color: var(--color-ink);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .menu a {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 10px;
    border-radius: 8px;
    font-size: 13.5px;
    line-height: 1.35;
    color: var(--color-muted);
    text-decoration: none;
  }
  .menu a:hover {
    color: var(--color-ink);
    background: var(--color-hover);
  }
  .menu a.on {
    color: var(--color-ink);
    background: var(--color-hover);
    font-weight: 600;
  }
  .front {
    color: var(--color-text) !important;
  }
  .main {
    min-width: 0;
  }
  .fail {
    color: var(--color-warn-text);
  }
  .empty {
    color: var(--color-muted);
  }
  @media (max-width: 980px) {
    .docs {
      grid-template-columns: minmax(0, 1fr);
      gap: 20px;
    }
    .bar {
      position: sticky;
      top: 64px;
      z-index: 5;
      display: flex;
      align-items: center;
      gap: 10px;
      margin: -12px 0 0;
      padding: 8px 0;
      background: var(--color-bg);
      border-bottom: 1px solid var(--color-hairline);
    }
    .bar span {
      flex: 1;
      min-width: 0;
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
      font-size: 13px;
      color: var(--color-muted);
    }
    .bar button {
      display: inline-flex;
      align-items: center;
      gap: 7px;
      height: 34px;
      padding: 0 12px;
      border: 0;
      border-radius: var(--radius-control);
      background: var(--color-surface);
      box-shadow: 0 0 0 1px var(--color-line);
      color: var(--color-ink);
      font: inherit;
      font-size: 13.5px;
      font-weight: 550;
      cursor: pointer;
    }
    .bar .icon {
      padding: 0 10px;
    }
    .menu {
      display: none;
      position: static;
      max-height: none;
      margin: 0;
      padding: 0 0 12px;
      border-bottom: 1px solid var(--color-hairline);
    }
    .menu.open {
      display: block;
    }
    .menu .find {
      display: none;
    }
  }
</style>
