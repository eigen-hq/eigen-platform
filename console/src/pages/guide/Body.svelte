<script lang="ts">
  // A page of the guide in the design (E-412, E-427): its parts with
  // anchors, steps as one connected path, callouts, the problems as answers
  // to open, the depth closed, and on the start path each step as a page
  // with its tick. A console label shows as the control it names, a value
  // with a copy button, a console address as the page it opens. Parsed to
  // tokens and drawn as nodes, never as HTML.
  import { consolePath, copyable, pageName, parts, problem, refs, type Callout, type GuideBlock, type Section } from "../../lib/guide";
  import { readGuide, readState } from "../../lib/guidestate";
  import type { Inline } from "../../lib/prose";
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Copy from "./Copy.svelte";

  let { body, compact = false }: { body: string; compact?: boolean } = $props();
  const chunks = $derived(parts(body));
  // A long page opens with its first part; the others wait under their
  // heading, so one sees what there is and opens the one that fits.
  const chapters = $derived(compact ? [] : chunks.filter((c) => c.kind === "part"));
  const folded = $derived(chapters.length > 2);
  const stepsOf = (list: GuideBlock[]) => list.reduce((n, b) => n + (b.t === "ol" ? b.items.length : 0), 0);
  // Other pages the text names open in the guide.
  let others = $state<Section[]>([]);
  $effect(() => {
    readGuide()
      .then((g) => (others = g.sections))
      .catch((e: unknown) => {
        console.warn("the guide's other pages did not load; their names stay text", e);
        others = [];
      });
  });
  // A step whose only value is a long one to copy shows it as a box of its own.
  const only = (it: Inline[]) => {
    const code = it.filter((x) => x.t === "code");
    return code.length === 1 && copyable(code[0]!.v) && !consolePath(code[0]!.v) && code[0]!.v.length > 24 ? code[0]!.v : null;
  };

  // A numbered list whose every step opens another page is a path: each
  // step shows that page, ticked when this cell has done it.
  type Stop = { slug: string; title: string; rest: Inline[] };
  function stops(items: Inline[][]): Stop[] | null {
    if (!others.length) return null;
    const out: Stop[] = [];
    for (const it of items) {
      const first = it[0];
      if (first?.t !== "text" || !first.v.startsWith("Guide: ")) return null;
      const [ref, ...after] = refs(first.v, others);
      if (!ref?.slug) return null;
      const tail = after.map((x) => x.v).join("").replace(/^[.,;]\s*/, "");
      out.push({ slug: ref.slug, title: ref.v, rest: [...(tail ? [{ t: "text" as const, v: tail }] : []), ...it.slice(1)] });
    }
    return out;
  }
  let ticks = $state<Record<string, boolean | undefined>>({});
  $effect(() => {
    const slugs = chunks.flatMap((c) => c.blocks).flatMap((b) => (b.t === "ol" ? (stops(b.items) ?? []) : [])).map((s) => s.slug);
    for (const slug of slugs) readState(slug).then((s) => (ticks[slug] = s?.ok));
  });

  const calls: Record<Callout, { icon: IconName; label: string }> = {
    note: { icon: "info", label: "Note" },
    tip: { icon: "spark", label: "Tip" },
    warning: { icon: "warn", label: "Warning" },
    before: { icon: "todo", label: "Before you start" },
    result: { icon: "check", label: "Result" },
  };
</script>

{#snippet line(parts: Inline[], boxed: string | null = null)}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "text"}{#each refs(x.v, others) as r, k (k)}{#if r.slug}<a class="ref" href="/guide/{r.slug}">{r.v}</a>{:else}{r.v}{/if}{/each}{:else if x.t === "bold"}<span class="label">{@render line(x.parts)}</span>{:else if x.t === "code" && consolePath(x.v)}{@const p = consolePath(x.v)!}<a class="page" href={p}>{pageName(p)} ›</a>{:else if x.t === "code" && x.v === boxed}{""}{:else if x.t === "code" && copyable(x.v)}<Copy value={x.v} />{:else if x.t === "code"}<code>{x.v}</code>{:else}{x.v}{/if}{/each}{#if boxed}<span class="boxed"><Copy value={boxed} box /></span>{/if}
{/snippet}

{#snippet blocks(list: GuideBlock[])}
  {#each list as b, j (j)}
    {#if b.t === "p"}
      <p>{@render line(b.parts)}</p>
    {:else if b.t === "ul"}
      <ul>{#each b.items as it, k (k)}<li>{@render line(it)}</li>{/each}</ul>
    {:else if b.t === "callout"}
      {@const c = calls[b.kind]}
      <aside class="callout {b.kind}" aria-label={c.label}>
        <span class="ci"><Icon name={c.icon} size={14} /></span>
        <div>
          <p><b>{c.label}.</b> {@render line(b.parts)}</p>
          {#if b.list}<ul>{#each b.list as it, k (k)}<li>{@render line(it)}</li>{/each}</ul>{/if}
        </div>
      </aside>
    {:else}
      {@const path = stops(b.items)}
      {#if path}
        <ol class="path">
          {#each path as s, k (k)}
            <li class:done={ticks[s.slug]}>
              <a href="/guide/{s.slug}">
                <span class="n" aria-hidden="true">{#if ticks[s.slug]}<Icon name="check" size={14} />{:else}{(b.start ?? 1) + k}{/if}</span>
                <span class="pt"><b>{s.title}</b>{#if ticks[s.slug]}<em>Done in this cell</em>{/if}{#if s.rest.length}<small>{@render line(s.rest)}</small>{/if}</span>
                <Icon name="caret" size={14} />
              </a>
            </li>
          {/each}
        </ol>
      {:else}
        <ol class="steps" start={b.start}>
          {#each b.items as it, k (k)}<li><span class="n" aria-hidden="true">{(b.start ?? 1) + k}</span><span class="step">{@render line(it, only(it))}</span></li>{/each}
        </ol>
      {/if}
    {/if}
  {/each}
{/snippet}

<div class="body" class:compact>
  {#each chunks as c, i (i)}
    {#if c.kind === "details"}
      <details class="depth" id={compact ? undefined : c.id}>
        <summary><Icon name="caret" size={14} /><span>Details</span><small>For technical readers, scripts and agents</small></summary>
        <div class="part">{@render blocks(c.blocks)}</div>
      </details>
    {:else if c.kind === "trouble"}
      <section class="trouble">
        <svelte:element this={compact ? "h3" : "h2"} id={compact ? undefined : c.id}>If it does not work</svelte:element>
        {#each c.blocks as b, j (j)}
          {#if b.t === "ul"}
            <ul class="problems">
              {#each b.items as it, k (k)}
                {@const p = problem(it)}
                <li>
                  {#if p}
                    <details>
                      <summary><span>{@render line(p.symptom)}</span><Icon name="caret" size={14} /></summary>
                      <p>{@render line(p.fix)}</p>
                    </details>
                  {:else}
                    <p class="plain">{@render line(it)}</p>
                  {/if}
                </li>
              {/each}
            </ul>
          {:else}
            {@render blocks([b])}
          {/if}
        {/each}
      </section>
    {:else if folded && c.kind === "part"}
      {@const n = stepsOf(c.blocks)}
      <details class="chap" id={c.id} open={c === chapters[0]}>
        <summary><h2>{c.heading}</h2>{#if n}<small>{n} {n === 1 ? "step" : "steps"}</small>{/if}<Icon name="caret" size={16} /></summary>
        <div class="part">{@render blocks(c.blocks)}</div>
      </details>
    {:else}
      <section class="part">
        {#if c.heading}<svelte:element this={compact ? "h3" : "h2"} id={compact ? undefined : c.id}>{c.heading}</svelte:element>{/if}
        {@render blocks(c.blocks)}
      </section>
    {/if}
  {/each}
</div>

<style>
  .body {
    display: grid;
    gap: var(--s6, 28px);
    font-size: var(--t-body);
    line-height: 1.6;
    color: var(--t2);
    min-width: 0;
  }
  .compact {
    gap: var(--s4);
    font-size: var(--t-sm);
  }
  .part,
  .trouble {
    display: grid;
    gap: 0.75em;
    min-width: 0;
  }
  h2,
  h3,
  .chap,
  .depth {
    scroll-margin-top: 96px;
  }
  /* A long page's parts, one open. */
  .chap {
    border-top: 1px solid var(--hl);
  }
  .chap + .chap {
    margin-top: calc(-1 * var(--s6, 28px));
  }
  .chap summary {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 18px 0;
    cursor: pointer;
    list-style: none;
  }
  .chap summary::-webkit-details-marker {
    display: none;
  }
  .chap summary h2 {
    flex: 1;
  }
  .chap summary small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .chap summary > :global(svg) {
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  .chap[open] summary > :global(svg) {
    rotate: 180deg;
  }
  .chap .part {
    padding-bottom: var(--s6, 28px);
  }
  h2,
  h3 {
    margin: 0;
    color: var(--ink);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.25;
  }
  h2 {
    font-size: var(--t-title);
    letter-spacing: var(--tr-t);
  }
  h3 {
    font-size: var(--t-body);
  }
  p,
  ul,
  ol {
    margin: 0;
  }
  p,
  li {
    white-space: pre-line;
    text-wrap: pretty;
  }
  ul {
    display: grid;
    gap: 0.35em;
    padding-left: 1.2em;
  }
  ul li::marker {
    color: var(--hl3);
  }
  /* Steps as one path: a numbered stop per step, joined by a line. */
  .steps,
  .path {
    display: grid;
    padding: 0;
    list-style: none;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 16px;
    padding-bottom: 20px;
  }
  .compact .steps li {
    gap: 12px;
    padding-bottom: 14px;
  }
  .steps li:last-child {
    padding-bottom: 0;
  }
  .steps li:not(:last-child)::before,
  .path li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 15.25px;
    top: 36px;
    bottom: 4px;
    border-left: 1.5px solid var(--line);
  }
  .n {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .step {
    min-width: 0;
    padding-top: 4px;
    color: var(--ink);
  }
  /* A page a step works on: the button that goes there. */
  .steps .page {
    display: inline-flex;
    align-items: center;
    height: 28px;
    margin: -2px 2px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    vertical-align: baseline;
  }
  .steps .page:is(:hover, :focus-visible) {
    text-decoration: none;
    opacity: 0.85;
  }
  .boxed {
    display: block;
    margin-top: 8px;
  }
  /* The start path: each step a page to open, ticked when done. */
  .path li {
    position: relative;
  }
  .path li:not(:last-child)::before {
    top: 44px;
    bottom: -6px;
    left: 27.25px;
  }
  .path a {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) 14px;
    gap: 12px;
    align-items: start;
    padding: 6px 12px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  .path a:hover,
  .path a:focus-visible {
    background: var(--tint-ink);
  }
  .path .done .n {
    background: var(--ink);
    color: var(--bg-page);
  }
  .path a > :global(svg) {
    margin-top: 7px;
    rotate: -90deg;
    color: var(--mute);
  }
  .pt {
    display: grid;
    padding-top: 3px;
    min-width: 0;
  }
  .pt b {
    color: var(--ink);
    font-weight: 600;
  }
  .pt em {
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--ink);
  }
  .pt small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* Callouts: quiet boxes; only a warning carries a color. */
  .callout {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: 12px;
    padding: 12px 16px 12px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .ci {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--surface);
    color: var(--mute);
  }
  .callout div {
    display: grid;
    gap: 0.5em;
    min-width: 0;
    padding-top: 1px;
  }
  .callout b {
    color: var(--ink);
    font-weight: 600;
  }
  /* A note or a tip stays beside the text; what to have, to mind and to get is a box. */
  .note,
  .tip {
    padding: 2px 0 2px 4px;
    background: none;
  }
  .note .ci,
  .tip .ci {
    background: var(--bg-page);
  }
  .warning {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .warning .ci {
    background: var(--bad);
    color: var(--white);
  }
  .result .ci {
    background: var(--ink);
    color: var(--bg-page);
  }
  /* The problems: a symptom to recognize, opened for what to do. */
  .problems {
    display: grid;
    gap: 6px;
    padding: 0;
    list-style: none;
  }
  .problems li {
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .problems summary {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 14px;
    gap: 12px;
    align-items: start;
    padding: 10px 14px;
    color: var(--ink);
    font-weight: 500;
    cursor: pointer;
    list-style: none;
  }
  .problems summary::-webkit-details-marker {
    display: none;
  }
  .problems summary > :global(svg) {
    margin-top: 5px;
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  .problems details[open] summary > :global(svg) {
    rotate: 180deg;
  }
  .problems details p {
    padding: 0 14px 12px;
  }
  .problems .plain {
    padding: 10px 14px;
  }
  /* The depth: closed, one click away. */
  .depth {
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .depth summary {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
    list-style: none;
    color: var(--ink);
    font-weight: 600;
  }
  .depth summary::-webkit-details-marker {
    display: none;
  }
  .depth summary > :global(svg) {
    rotate: -90deg;
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  .depth[open] summary > :global(svg) {
    rotate: 0deg;
  }
  .depth summary small {
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .depth .part {
    padding-top: var(--s3);
    font-size: var(--t-sm);
  }
  /* A console label: the control it names, quietly. */
  .label {
    padding: 0.05em 0.5em;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-weight: 500;
    font-size: 0.92em;
    color: var(--ink);
    white-space: nowrap;
  }
  code {
    padding: 0.05em 0.35em;
    border-radius: var(--r-xs);
    background: var(--tint2);
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: 0.86em;
    color: var(--ink);
    overflow-wrap: anywhere;
  }
  .page,
  .ref {
    color: var(--link);
    font-weight: 500;
    text-decoration: none;
  }
  .page {
    white-space: nowrap;
  }
  .page:hover,
  .ref:hover,
  .page:focus-visible,
  .ref:focus-visible {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
</style>
