<script lang="ts">
  // The guide's front page (E-427): a search, the start path with this
  // cell's progress, the concepts with their pictures in words, and the
  // tasks people come for most. Everything else is in the menu beside it.
  import { startPath, type Guide, type Section } from "../lib/guide";
  import { readState } from "../lib/guidestate";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";

  let { guide, admin, onsearch }: { guide: Guide; admin: boolean; onsearch: () => void } = $props();
  const path = $derived(startPath(guide));
  const concepts = $derived(guide.sections.filter((s) => s.area === "How it works"));
  const pick = (slugs: string[]) => slugs.flatMap((slug) => guide.sections.filter((s) => s.slug === slug));
  // What people come back for, for the admins; the rest of the cell's
  // people come for their assistant and their knowledge.
  const common = $derived(
    admin
      ? pick(["people", "apps", "restore", "app-problems", "account-help", "changes", "agents", "machines"])
      : pick(["assistant", "knowledge", "sign-in", "roles", "phones"]),
  );

  let done = $state<Record<string, boolean | undefined>>({});
  $effect(() => {
    for (const p of path) readState(p.section.slug).then((s) => (done[p.section.slug] = s?.ok));
  });
  const count = $derived(path.filter((p) => done[p.section.slug]).length);
  const mac = /Mac|iPhone|iPad/.test(navigator.userAgent);
</script>

{#snippet row(s: Section)}
  <li>
    <a href="/guide/{s.slug}">
      <Tile icon={s.icon as IconName} size={32} />
      <span><strong>{s.title}</strong><small>{s.summary}</small></span>
    </a>
  </li>
{/snippet}

<div class="home">
  <header>
    <h1>How to run your cell</h1>
    <p>Short pages, one task each, with this cell's own addresses. The agents answer from the same guide when you ask them.</p>
    <button type="button" class="find" onclick={onsearch} aria-label="Search the guide">
      <Icon name="search" size={18} />
      <span>What do you want to do? For example: restore, invite, phone</span>
      <kbd>{mac ? "Cmd" : "Ctrl"} K</kbd>
    </button>
  </header>

  {#if admin && path.length}
    <section class="start" aria-labelledby="start-h">
      <div class="head">
        <div>
          <h2 id="start-h">Set up your cell</h2>
          <p>Once, in this order. Each step is ticked when this cell has done it.</p>
        </div>
        <p class="count" aria-live="polite"><strong>{count}</strong> of {path.length} done</p>
      </div>
      <ol class="track" style:--n={path.length}>
        {#each path as p, i (p.section.slug)}
          {@const ok = done[p.section.slug]}
          <li class:ok>
            <a href="/guide/{p.section.slug}">
              <span class="dot" aria-hidden="true">{#if ok}<Icon name="check" size={14} stroke={2.4} />{:else}{i + 1}{/if}</span>
              <strong>{p.section.title}</strong>
              <small>{ok ? "Done" : p.why}</small>
            </a>
          </li>
        {/each}
      </ol>
    </section>
  {/if}

  <div class="cols">
    <section aria-labelledby="how-h">
      <h2 id="how-h">How it works</h2>
      <p class="lead">The ideas behind the cell, in plain words and pictures.</p>
      <ul class="links">{#each concepts as s (s.slug)}{@render row(s)}{/each}</ul>
    </section>
    <section aria-labelledby="common-h">
      <h2 id="common-h">{admin ? "Common tasks" : "For you"}</h2>
      <p class="lead">What people come back for. Every page is in the menu.</p>
      <ul class="links">{#each common as s (s.slug)}{@render row(s)}{/each}</ul>
    </section>
  </div>

  <p class="foot">
    <Icon name="agents" size={16} />
    {#if admin}Not here? Ask the agents in the ask box on <a href="/">Overview</a>. They read the guide, the API's own description and your cell.{:else}Not here? Ask your own assistant: it reads this guide too (<a href="/guide/assistant">Connect your own assistant</a>).{/if}
  </p>
</div>

<style>
  .home {
    display: flex;
    flex-direction: column;
    gap: 40px;
    min-width: 0;
    max-width: 920px;
  }
  header {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  h1 {
    margin: 0;
    font-size: 38px;
    line-height: 1.1;
    letter-spacing: -0.035em;
  }
  header p {
    max-width: 60ch;
    margin: 0 0 12px;
    font-size: 16px;
    color: var(--color-text);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 54px;
    padding: 0 14px 0 16px;
    border: 0;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line-strong), 0 10px 30px -20px var(--color-stack);
    color: var(--color-muted);
    font: inherit;
    font-size: 15px;
    text-align: left;
    cursor: text;
  }
  .find span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .find:hover,
  .find:focus-visible {
    box-shadow: 0 0 0 2px var(--color-ink), 0 10px 30px -20px var(--color-stack);
    outline: none;
  }
  kbd {
    padding: 2px 7px;
    border-radius: 6px;
    box-shadow: 0 0 0 1px var(--color-line);
    font: inherit;
    font-size: 12px;
    white-space: nowrap;
  }
  h2 {
    margin: 0;
    font-size: 19px;
    letter-spacing: -0.02em;
  }

  /* The start path: one track, a stop per step, the done ones green. */
  .start {
    display: flex;
    flex-direction: column;
    gap: 22px;
    padding: 24px;
    border-radius: var(--radius-hero);
    background: var(--color-surface);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 16px;
  }
  .head p {
    margin: 4px 0 0;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .count {
    flex: none;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .count strong {
    font-size: 22px;
    letter-spacing: -0.02em;
    color: var(--color-ink);
  }
  .track {
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(0, 1fr));
    gap: 0;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .track li {
    position: relative;
  }
  /* The line between stops, green as far as the steps are done. */
  .track li:not(:last-child)::after {
    content: "";
    position: absolute;
    top: 25px;
    left: 44px;
    right: 4px;
    height: 2px;
    border-radius: 1px;
    background: var(--color-line);
  }
  .track li.ok:not(:last-child)::after {
    background: var(--color-ok);
    opacity: 0.5;
  }
  .track a {
    display: flex;
    flex-direction: column;
    gap: 4px;
    height: 100%;
    padding: 12px 12px 14px;
    border-radius: var(--radius-box);
    color: inherit;
    text-decoration: none;
  }
  .track a:hover,
  .track a:focus-visible {
    background: var(--color-hover);
  }
  .dot {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    margin-bottom: 8px;
    border-radius: 50%;
    background: var(--color-tile);
    box-shadow: 0 0 0 1px var(--color-line-strong);
    font-size: 12.5px;
    font-weight: 650;
    color: var(--color-ink);
  }
  .ok .dot {
    background: var(--color-ok-tile);
    box-shadow: none;
    color: var(--color-ok);
  }
  .track strong {
    font-size: 13.5px;
    line-height: 1.3;
    color: var(--color-ink);
  }
  .track small {
    font-size: 12px;
    line-height: 1.45;
    color: var(--color-muted);
  }
  .ok small {
    color: var(--color-ok);
    font-weight: 600;
  }

  .cols {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 40px;
  }
  .lead {
    margin: 4px 0 12px;
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .links {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .links a {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    padding: 10px;
    margin: 0 -10px;
    border-radius: var(--radius-box);
    color: inherit;
    text-decoration: none;
  }
  .links a:hover,
  .links a:focus-visible {
    background: var(--color-hover);
  }
  .links span {
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .links strong {
    font-size: 14.5px;
    color: var(--color-ink);
  }
  .links small {
    font-size: 13px;
    line-height: 1.45;
    color: var(--color-muted);
  }
  .foot {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 0;
    padding-top: 20px;
    border-top: 1px solid var(--color-hairline);
    font-size: 13.5px;
    color: var(--color-muted);
  }
  .foot a {
    color: var(--color-ink);
  }
  @media (max-width: 980px) {
    .track {
      grid-template-columns: 1fr;
    }
    .track li:not(:last-child)::after {
      top: 44px;
      bottom: -10px;
      left: 25px;
      right: auto;
      width: 2px;
      height: auto;
    }
    .track a {
      display: grid;
      grid-template-columns: 28px 1fr;
      column-gap: 14px;
      row-gap: 2px;
    }
    .dot {
      grid-row: span 2;
      margin: 0;
    }
    .cols {
      grid-template-columns: 1fr;
    }
  }
  @media (max-width: 720px) {
    h1 {
      font-size: 30px;
    }
    .start {
      padding: 18px;
    }
    .head {
      flex-direction: column;
      gap: 6px;
    }
    .find span {
      font-size: 14px;
    }
    /* A phone has no keyboard to press it on. */
    kbd {
      display: none;
    }
  }
</style>
