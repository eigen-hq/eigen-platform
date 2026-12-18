<script lang="ts">
  // The guide's front page (E-427): a search, the start path with this
  // cell's progress, the ideas behind the cell and what people come back
  // for, then every page by its area. Each page one click away.
  import { startPath, type Guide } from "../../lib/guide";
  import { readState } from "../../lib/guidestate";
  import { Word } from "../../lib/soul";
  import Icon from "../../ds/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { AREA, icon } from "./icons";

  let { guide, admin, onsearch }: { guide: Guide; admin: boolean; onsearch: () => void } = $props();
  const path = $derived(startPath(guide));
  const concepts = $derived(guide.sections.filter((s) => s.area === "How it works"));
  const pick = (slugs: string[]) => slugs.flatMap((slug) => guide.sections.filter((s) => s.slug === slug));
  // What people come back for, for the admins; the rest of the cell's
  // people come for their assistant and their knowledge.
  const common = $derived(
    admin
      ? pick(["people", "apps", "restore", "app-problems", "account-help", "changes", "agents", "machines"])
      : pick(["assistant", "own-assistant", "knowledge", "sign-in", "roles", "phones"]),
  );
  const areas = $derived(guide.areas.map((a) => ({ area: a, list: guide.sections.filter((s) => s.area === a) })).filter((a) => a.list.length));

  let done = $state<Record<string, boolean | undefined>>({});
  $effect(() => {
    for (const p of path) readState(p.section.slug).then((s) => (done[p.section.slug] = s?.ok));
  });
  const count = $derived(path.filter((p) => done[p.section.slug]).length);
  const mac = /Mac|iPhone|iPad/.test(navigator.userAgent);
</script>

<Head title="One short page for each task." sub="With this cell's own addresses and values. I answer from the same guide when you ask me." />

<div class="dwrap srch-w">
  <button type="button" class="srch" onclick={onsearch} aria-label="Search the guide">
    <Icon name="search" size={18} /><span>What do you want to do? Restore, invite, phone …</span><kbd class="kbd">{mac ? "⌘K" : "Ctrl K"}</kbd>
  </button>
</div>

{#if admin && path.length}
  <div class="dh"><span class="ct"><Icon name="todo" /><span>Set up your cell</span></span><span class="dh-n">{count} of {path.length} done</span></div>
  <div class="dwrap">
    <section class="dsec">
      <div class="ds-b first">
        <b>{count === path.length ? "Your cell is set up" : count ? `${Word(count)} of ${Word(path.length).toLowerCase()} steps done` : "Six steps, once, in this order"}</b>
        <span>Each step is ticked as soon as this cell has done it.</span>
      </div>
      <ol class="track">
        {#each path as p, i (p.section.slug)}
          {@const ok = done[p.section.slug]}
          <li class:ok class:next={!ok && path.slice(0, i).every((x) => done[x.section.slug])}>
            <a href="/guide/{p.section.slug}">
              <span class="n">{#if ok}<Icon name="check" size={14} />{:else}{i + 1}{/if}</span>
              <span class="nm">{p.section.title}<small>{ok ? "Done" : p.why}</small></span>
            </a>
          </li>
        {/each}
      </ol>
    </section>
  </div>
{/if}

<div class="dgrid">
  <Section icon="book" title="How it works" statement="The ideas behind the cell" caption="In plain words and pictures.">
    {#each concepts as s (s.slug)}<Row title={s.title} note={s.summary} href="/guide/{s.slug}">{#snippet lead()}<span class="mt neu"><Icon name={icon(s.icon)} /></span>{/snippet}</Row>{/each}
  </Section>
  <Section icon="spark" title={admin ? "Common tasks" : "For you"} statement="What people come back for" caption="Every other page is below.">
    {#each common as s (s.slug)}<Row title={s.title} note={s.summary} href="/guide/{s.slug}">{#snippet lead()}<span class="mt neu"><Icon name={icon(s.icon)} /></span>{/snippet}</Row>{/each}
  </Section>
</div>

<div class="dh"><span class="ct"><Icon name="book" /><span>Every page</span></span><span class="dh-n">{guide.sections.length} pages</span></div>
<div class="dwrap ask">
  <AskBand title="Not in here?" sub="Ask me in your own words. I read the guide and your cell, and answer with your values." placeholder="What do you want to do?" about="the guide" suggest={["How do I restore a file?", "How do I add a person?", "What happens at night?"]} />
  {#if !admin}<div class="dlast"><span>Your own assistant reads this guide too.</span><a class="lk" href="/assistant">Your assistant ›</a></div>{/if}
</div>
<div class="dwrap areas">
  {#each areas as a (a.area)}
    <Section icon={AREA[a.area] ?? "book"} title={a.area} statement={`${Word(a.list.length)} ${a.list.length === 1 ? "page" : "pages"}`}>
      <ul class="idx">
        {#each a.list as s (s.slug)}<li><a href="/guide/{s.slug}">{s.title}<Icon name="caret" size={12} /></a></li>{/each}
      </ul>
    </Section>
  {/each}
</div>

<style>
  .srch-w {
    margin-top: var(--s6);
  }
  /* The search: the console's search pill, made big. */
  .srch {
    width: 100%;
    display: flex;
    align-items: center;
    gap: 12px;
    height: 56px;
    padding: 0 14px 0 20px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
    font: inherit;
    font-size: var(--t-lead);
    text-align: left;
    cursor: text;
    transition: box-shadow var(--d1) var(--ease);
  }
  .srch:hover,
  .srch:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .srch span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  /* The start path: one track, a stop per step, the done ones filled. */
  .track {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .track li {
    position: relative;
  }
  .track li:not(:last-child)::after {
    content: "";
    position: absolute;
    top: 25px;
    left: 48px;
    right: 4px;
    border-top: 1.5px solid var(--line);
  }
  .track li.ok:not(:last-child)::after {
    border-top-color: var(--ink);
  }
  .track a {
    display: grid;
    gap: 10px;
    height: 100%;
    padding: 10px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  .track a:hover,
  .track a:focus-visible {
    background: var(--tint-ink);
  }
  .n {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .ok .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  .next .n {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .nm {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  .nm small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  .ok .nm small {
    color: var(--ink);
    font-weight: 500;
  }
  .dgrid {
    padding-bottom: 0;
  }
  .ask {
    margin-top: var(--s3);
  }
  /* Every page by its area: the areas flow in two columns, as long as each is. */
  .areas {
    columns: 2;
    column-gap: var(--s3);
    margin-top: var(--s3);
    padding-bottom: calc(var(--s8) + 72px);
  }
  .areas :global(.dsec) {
    break-inside: avoid;
    margin-bottom: var(--s3);
  }
  @media (max-width: 900px) {
    .areas {
      columns: 1;
    }
  }
  /* Every page of an area, one line each. */
  .idx {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .idx li + li {
    border-top: 1px solid var(--hl);
  }
  .idx a {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 8px 0;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--ink);
    text-decoration: none;
  }
  .idx a :global(svg) {
    flex: none;
    rotate: -90deg;
    color: var(--mute);
    transition: translate var(--d1) var(--ease);
  }
  .idx a:hover :global(svg) {
    translate: 3px 0;
  }
  .idx a:hover {
    color: var(--link);
  }
  @container sec (max-width: 900px) {
    .track {
      grid-template-columns: minmax(0, 1fr);
    }
    .track li:not(:last-child)::after {
      top: 44px;
      bottom: -8px;
      left: 25.25px;
      right: auto;
      border-top: 0;
      border-left: 1.5px solid var(--line);
    }
    .track li.ok:not(:last-child)::after {
      border-left-color: var(--ink);
    }
    .track a {
      grid-template-columns: 32px minmax(0, 1fr);
      align-items: center;
    }
  }
  @media (max-width: 720px) {
    .srch kbd {
      display: none;
    }
    .srch {
      font-size: var(--t-body);
    }
  }
</style>
