<script lang="ts">
  // The guide's front page (E-427): ask first, then what people come back
  // for, the start path while the cell is not set up yet, and every page by
  // its topic, each topic with its picture.
  import { type Guide, startPath, WRITTEN } from "../../lib/guide";
  import { readState } from "../../lib/guidestate";
  import { LANG } from "../../lib/languages";
  import { Word } from "../../lib/soul";
  import { ask } from "../../shell/ask.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Wires from "../../ds/viz/Wires.svelte";
  import { AREA, icon } from "./icons";
  import TopicArt from "./TopicArt.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { guide, admin, onsearch }: { guide: Guide; admin: boolean; onsearch: () => void } = $props();
  const path = $derived(startPath(guide));
  const pick = (slugs: string[]) => slugs.flatMap((slug) => guide.sections.filter((s) => s.slug === slug));
  // What people come back for, for the admins; the rest of the cell's
  // people come for their assistant and their knowledge.
  const common = $derived(
    admin
      ? pick(["people", "apps", "restore", "app-problems", "account-help", "changes", "agents", "machines"])
      : pick(["assistant", "own-assistant", "knowledge", "sign-in", "roles", "phones"]),
  );
  const topics = $derived(guide.areas.map((a) => ({ area: a, list: guide.sections.filter((s) => s.area === a) })).filter((a) => a.list.length));
  // The topic whose pages are all on screen.
  let open = $state("");
  const topic = $derived(topics.find((t) => t.area === open));
  const FEW = 3;

  let done = $state<Record<string, boolean | undefined>>({});
  $effect(() => {
    if (admin) for (const p of path) readState(p.section.slug).then((s) => (done[p.section.slug] = !!s?.ok));
  });
  const count = $derived(path.filter((p) => done[p.section.slug]).length);
  // Shown once every step is known, so a cell that is set up does not flash it.
  const todo = $derived(admin && path.length > 0 && count < path.length && path.every((p) => done[p.section.slug] !== undefined));
  const mac = /Mac|iPhone|iPad/.test(navigator.userAgent);
  // The pages themselves are written in English. A console in another language says so, and offers the agent only where one can answer.
  const foreign = $derived(LANG === "en" ? "" : ask.can && ask.brain ? "The pages are in English for now, but ask me in your language and I answer in it." : "The pages are in English for now.");
</script>

<Head title="What do you want to do?" sub={foreign} dot="none" />

{#if admin}
  <div class="dwrap top">
    <AskBand title="Just ask me" sub="" placeholder="What do you want to do?" about="the guide" suggest={["How do I restore a file?", "How do I add a person?", "What happens at night?"]} />
  </div>
{:else}
  <div class="dwrap top">
    <button type="button" class="srch" onclick={onsearch} aria-label="Search the guide">
      <Icon name="search" size={18} /><span>Restore, invite, phone …</span><kbd class="kbd">{mac ? "⌘K" : "Ctrl K"}</kbd>
    </button>
  </div>
{/if}

{#if todo}
  <div class="dh"><span class="ct"><Icon name="todo" /><h2>Set up your cell</h2></span><a class="lk" href="/setup">{count ? "Continue with it" : "Start it"} ›</a></div>
  <div class="dwrap">
    <section class="dsec"><Fence>
      <div class="ds-b first">
        <b>{count ? `${Word(count)} of ${Word(path.length).toLowerCase()} steps done` : `${Word(path.length)} steps, once, in this order`}</b>
      </div>
      <div class="way">
      <Wires wires={path.slice(1).map((p, i) => ({ from: path[i]!.section.slug, to: p.section.slug, state: done[path[i]!.section.slug] ? "works" : "rest" }))} />
      <ol class="track">
        {#each path as p, i (p.section.slug)}
          {@const ok = done[p.section.slug]}
          {@const next = !ok && path.slice(0, i).every((x) => done[x.section.slug])}
          <li class:ok class:next>
            <a href="/guide/{p.section.slug}">
              <span class="n" data-at={p.section.slug}>{#if ok}<Icon name="check" size={14} />{:else}{i + 1}{/if}</span>
              <span class="nm">{p.section.title}{#if next}<small>{p.why}</small>{/if}</span>
            </a>
          </li>
        {/each}
      </ol>
      </div>
    </Fence></section>
  </div>
{/if}

<div class="dh"><span class="ct"><Icon name="spark" /><h2>{admin ? "What people come back for" : "For you"}</h2></span></div>
<div class="dwrap">
  <nav class="often" aria-label={admin ? "What people come back for" : "For you"}>
    {#each common as s (s.slug)}<a href="/guide/{s.slug}"><span class="o"><Icon name={icon(s.icon)} size={18} /></span><b lang={WRITTEN}>{s.title}</b></a>{/each}
  </nav>
</div>

<div class="dh"><span class="ct"><Icon name="book" /><h2>Every topic</h2></span>{#if admin}<button type="button" class="lk" onclick={onsearch}>Search {guide.sections.length} pages ›</button>{:else}<span class="dh-n">{guide.sections.length} pages</span>{/if}</div>
<div class="dwrap topics">
  {#each topics as t (t.area)}
    <section class="dsec topic"><Fence>
      <TopicArt area={t.area} done={admin ? path.map((p) => !!done[p.section.slug]) : undefined} />
      <h2 lang={WRITTEN}>{t.area}</h2>
      <ul lang={WRITTEN}>
        {#each t.list.slice(0, t.list.length > FEW + 1 ? FEW : FEW + 1) as s (s.slug)}<li><a href="/guide/{s.slug}">{s.title}<Icon name="caret" size={12} /></a></li>{/each}
      </ul>
      {#if t.list.length > FEW + 1}<button type="button" class="lk" aria-label="{t.list.length - FEW} more: {t.area}" onclick={() => (open = t.area)}>{t.list.length - FEW} more ›</button>{/if}
    </Fence></section>
  {/each}
</div>
<div class="dwrap end">
  <div class="dlast"><span>Your own assistant reads this guide too.</span><a class="lk" href="/assistant">Your assistant ›</a></div>
</div>

{#if topic}
  <Sheet title={topic.area} icon={AREA[topic.area] ?? "book"} wide onclose={() => (open = "")}>
    {#each topic.list as s (s.slug)}<Row title={s.title} note={s.summary} href="/guide/{s.slug}">{#snippet lead()}<span class="mt neu"><Icon name={icon(s.icon)} /></span>{/snippet}</Row>{/each}
  </Sheet>
{/if}

<style>
  .top {
    margin-top: var(--s5);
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
  .way {
    position: relative;
  }
  .track {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .track a {
    display: grid;
    align-content: start;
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
  .dh .lk {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  /* The tasks people come back for, each a tile to tap. */
  .often {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 210px), 1fr));
    gap: var(--s3);
  }
  .often a {
    display: grid;
    grid-template-columns: 40px minmax(0, 1fr);
    align-items: center;
    gap: 14px;
    min-height: 72px;
    padding: 14px 16px;
    border-radius: var(--r-lg);
    background: var(--surface);
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .often a:is(:hover, :focus-visible) {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .often .o {
    width: 40px;
    height: 40px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--bg-page);
    transition: background var(--d2) var(--ease), color var(--d2) var(--ease);
  }
  .often a:is(:hover, :focus-visible) .o {
    background: var(--ink);
    color: var(--bg-page);
  }
  .often b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    text-wrap: balance;
  }
  .topics {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 280px), 1fr));
    gap: var(--s3);
  }
  .topic {
    display: grid;
    grid-template-rows: auto auto 1fr;
    align-content: start;
  }
  .topic h2 {
    margin: var(--s4) 0 6px;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .topic .lk {
    justify-self: start;
    margin-top: 10px;
    padding: 0;
    font-size: var(--t-sm);
  }
  /* A last topic alone in its row takes all of it. */
  @media (min-width: 1150px) {
    .topic:last-child:nth-child(3n + 1) {
      grid-column: 1 / -1;
      grid-template-columns: 300px minmax(0, 1fr);
      grid-template-rows: auto 1fr;
      column-gap: var(--s6);
    }
    .topic:last-child:nth-child(3n + 1) > :global(.art) {
      grid-row: 1 / span 3;
    }
    .topic:last-child:nth-child(3n + 1) h2 {
      margin-top: 4px;
    }
  }
  .end {
    padding-bottom: calc(var(--s8) + 72px);
  }
  /* Every page of an area, one line each. */
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .topic li + li {
    border-top: 1px solid var(--hl);
  }
  .topic li a {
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
  .topic li a :global(svg) {
    flex: none;
    rotate: -90deg;
    color: var(--mute);
    transition: translate var(--d1) var(--ease);
  }
  .topic li a:hover :global(svg) {
    translate: 3px 0;
  }
  .topic li a:hover {
    color: var(--link);
  }
  @container sec (max-width: 900px) {
    .track {
      grid-template-columns: minmax(0, 1fr);
    }
    .track a {
      grid-template-columns: 32px minmax(0, 1fr);
      align-items: center;
    }
  }
  @media (max-width: 720px) {
    .often {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .often a {
      grid-template-columns: minmax(0, 1fr);
      align-content: start;
      gap: 12px;
    }
    .srch kbd {
      display: none;
    }
    .srch {
      font-size: var(--t-body);
    }
  }
</style>
