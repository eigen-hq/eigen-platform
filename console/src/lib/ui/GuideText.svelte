<script lang="ts">
  // A body of the guide (E-412, E-427): its parts with anchors, steps drawn
  // as one connected path, callouts, the problems as answers to open, the
  // depth closed, and on the start path each step as a page with its tick.
  // A console label shows as the control it names, a value with a copy
  // button, a console address as the page it opens. Parsed to tokens and
  // drawn as nodes, never as HTML.
  import { consolePath, copyable, pageName, parts, problem, refs, type Callout, type GuideBlock, type Section } from "../guide";
  import { readGuide, readState } from "../guidestate";
  import type { Inline } from "../prose";
  import CopyValue from "./CopyValue.svelte";
  import Icon from "./Icon.svelte";
  import type { IconName } from "./icons";

  let { body, compact = false }: { body: string; compact?: boolean } = $props();
  const chunks = $derived(parts(body));
  // Other sections the text names open in the guide.
  let others = $state<Section[]>([]);
  $effect(() => {
    readGuide()
      .then((g) => (others = g.sections))
      .catch(() => (others = [])); // the names stay text
  });
  // A step whose only value is one to copy shows it as a box of its own.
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
    note: { icon: "help", label: "Note" },
    tip: { icon: "bolt", label: "Tip" },
    warning: { icon: "alert", label: "Warning" },
    before: { icon: "box", label: "Before you start" },
    result: { icon: "check", label: "Result" },
  };
</script>

{#snippet line(parts: Inline[], boxed: string | null = null)}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "text"}{#each refs(x.v, others) as r, k (k)}{#if r.slug}<a class="ref" href="/guide/{r.slug}"><Icon name="book" size={12} />{r.v}</a>{:else}{r.v}{/if}{/each}{:else if x.t === "bold"}<span class="label">{@render line(x.parts)}</span>{:else if x.t === "code" && consolePath(x.v)}{@const p = consolePath(x.v)!}<a class="page" href={p}><Icon name="arrow" size={12} stroke={2} />{pageName(p)}</a>{:else if x.t === "code" && x.v === boxed}{""}{:else if x.t === "code" && copyable(x.v)}<CopyValue value={x.v} />{:else if x.t === "code"}<code class="mono">{x.v}</code>{:else}{x.v}{/if}{/each}{#if boxed}<span class="boxed"><CopyValue value={boxed} box /></span>{/if}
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
        <Icon name={c.icon} size={16} stroke={b.kind === "result" ? 2.2 : 1.8} />
        <div>
          <p><strong class="ctitle">{c.label}</strong> {@render line(b.parts)}</p>
          {#if b.list}<ul>{#each b.list as it, k (k)}<li>{@render line(it)}</li>{/each}</ul>{/if}
        </div>
      </aside>
    {:else}
      {@const path = stops(b.items)}
      {#if path}
        <ol class="path">
          {#each path as s, k (k)}
            <li class:done={ticks[s.slug]}>
              <span class="n" aria-hidden="true">{#if ticks[s.slug]}<Icon name="check" size={14} stroke={2.4} />{:else}{(b.start ?? 1) + k}{/if}</span>
              <a href="/guide/{s.slug}">
                <strong>{s.title}</strong>{#if ticks[s.slug]}<em>Done in this cell</em>{/if}
                {#if s.rest.length}<span class="why">{@render line(s.rest)}</span>{/if}
              </a>
              <Icon name="right" size={16} />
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

<div class="guide" class:compact>
  {#each chunks as c, i (i)}
    {#if c.kind === "details"}
      <details class="depth" id={compact ? undefined : c.id}>
        <summary><Icon name="right" size={14} stroke={2} /><span>Details</span><small>For technical readers, scripts and agents</small></summary>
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
                      <summary><Icon name="alert" size={15} /><span>{@render line(p.symptom)}</span><Icon name="down" size={14} stroke={2} /></summary>
                      <p>{@render line(p.fix)}</p>
                    </details>
                  {:else}
                    <p class="plain"><Icon name="alert" size={15} /><span>{@render line(it)}</span></p>
                  {/if}
                </li>
              {/each}
            </ul>
          {:else}
            {@render blocks([b])}
          {/if}
        {/each}
      </section>
    {:else}
      <section class="part">
        {#if c.heading}<svelte:element this={compact ? "h3" : "h2"} id={compact ? undefined : c.id}>{c.heading}</svelte:element>{/if}
        {@render blocks(c.blocks)}
      </section>
    {/if}
  {/each}
</div>

<style>
  .guide {
    display: flex;
    flex-direction: column;
    gap: 30px;
    line-height: 1.65;
    color: var(--color-text);
  }
  .compact {
    gap: 20px;
    font-size: 14px;
  }
  .part {
    display: flex;
    flex-direction: column;
    gap: 0.8em;
  }
  h2,
  h3,
  .depth {
    scroll-margin-top: 90px;
  }
  h2,
  h3 {
    margin: 0 0 2px;
    color: var(--color-ink);
  }
  @media (max-width: 980px) {
    h2,
    h3,
    .depth {
      scroll-margin-top: 140px;
    }
  }
  h2 {
    font-size: 19px;
    letter-spacing: -0.015em;
  }
  h3 {
    font-size: 15.5px;
    letter-spacing: -0.01em;
  }
  p,
  ul,
  ol {
    margin: 0;
  }
  p,
  li {
    white-space: pre-line;
  }
  ul {
    display: flex;
    flex-direction: column;
    gap: 0.35em;
    padding-left: 1.2em;
  }
  ul li::marker {
    color: var(--color-muted);
  }

  /* Steps as one path: a numbered dot per step, joined by a line. */
  .steps {
    display: flex;
    flex-direction: column;
    padding: 0;
    list-style: none;
  }
  .steps li {
    position: relative;
    display: grid;
    grid-template-columns: 26px 1fr;
    gap: 12px;
    padding-bottom: 16px;
  }
  .steps li:last-child {
    padding-bottom: 0;
  }
  .steps li:not(:last-child)::before,
  .path li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 12.5px;
    top: 28px;
    bottom: 2px;
    width: 1px;
    background: var(--color-line);
  }
  .n {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: 50%;
    background: var(--color-tile);
    box-shadow: 0 0 0 1px var(--color-line);
    font-size: 12.5px;
    font-weight: 600;
    color: var(--color-ink);
    font-variant-numeric: tabular-nums;
  }
  .step {
    min-width: 0;
    padding-top: 1px;
  }
  .boxed {
    display: block;
    margin-top: 8px;
  }

  /* The start path: each step a page to open, ticked when done. */
  .path {
    display: flex;
    flex-direction: column;
    padding: 0;
    list-style: none;
  }
  .path li {
    position: relative;
    display: grid;
    grid-template-columns: 26px 1fr auto;
    align-items: start;
    gap: 14px;
    padding: 0 0 10px;
  }
  .path li:not(:last-child)::before {
    top: 30px;
    bottom: -2px;
  }
  .path .n {
    margin-top: 12px;
  }
  .path li.done .n {
    background: var(--color-ok-tile);
    box-shadow: none;
    color: var(--color-ok);
  }
  .path li > :global(svg) {
    margin-top: 16px;
    color: var(--color-muted);
  }
  .path a {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    padding: 10px 12px;
    margin: 0 -12px;
    border-radius: var(--radius-box);
    color: inherit;
    text-decoration: none;
  }
  .path a:hover,
  .path a:focus-visible {
    background: var(--color-hover);
  }
  .path strong {
    color: var(--color-ink);
    font-size: 15px;
  }
  .path em {
    font-style: normal;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-ok);
  }
  .why {
    flex-basis: 100%;
    font-size: 0.94em;
    color: var(--color-muted);
  }

  /* Callouts: quiet boxes; only a warning and a result carry a color. */
  .callout {
    display: grid;
    grid-template-columns: 18px 1fr;
    gap: 10px;
    padding: 12px 14px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: inset 0 0 0 1px var(--color-line);
  }
  .callout > :global(svg) {
    margin-top: 0.22em;
    color: var(--color-muted);
  }
  .callout div {
    display: flex;
    flex-direction: column;
    gap: 0.5em;
    min-width: 0;
  }
  .ctitle {
    color: var(--color-ink);
  }
  .warning {
    background: var(--color-warn-bg);
    box-shadow: inset 0 0 0 1px var(--color-warn-edge);
  }
  .warning > :global(svg),
  .warning .ctitle {
    color: var(--color-warn-text);
  }
  .result {
    background: var(--color-ok-tile);
    box-shadow: none;
  }
  .result > :global(svg),
  .result .ctitle {
    color: var(--color-ok);
  }

  /* The problems: a symptom to recognize, opened for what to do. */
  .trouble {
    display: flex;
    flex-direction: column;
    gap: 0.8em;
  }
  .problems {
    gap: 0;
    padding: 0;
    list-style: none;
    border-radius: var(--radius-box);
    box-shadow: inset 0 0 0 1px var(--color-line);
  }
  .problems li + li {
    border-top: 1px solid var(--color-hairline);
  }
  .problems summary,
  .problems .plain {
    display: grid;
    grid-template-columns: 16px 1fr 14px;
    gap: 10px;
    align-items: start;
    padding: 11px 14px;
    color: var(--color-ink);
    font-weight: 550;
    cursor: pointer;
    list-style: none;
  }
  .problems .plain {
    grid-template-columns: 16px 1fr;
    font-weight: 400;
    color: var(--color-text);
    cursor: default;
  }
  .problems summary::-webkit-details-marker {
    display: none;
  }
  .problems summary :global(svg),
  .problems .plain :global(svg) {
    margin-top: 0.25em;
    color: var(--color-muted);
  }
  .problems summary:hover {
    background: var(--color-hover);
  }
  .problems details[open] summary > :global(svg:last-child) {
    transform: rotate(180deg);
  }
  .problems details p {
    padding: 0 14px 12px 40px;
  }

  /* The depth: closed, one click away. */
  .depth {
    border-top: 1px solid var(--color-hairline);
    padding-top: 14px;
  }
  .depth summary {
    display: flex;
    align-items: baseline;
    gap: 8px;
    cursor: pointer;
    list-style: none;
    color: var(--color-ink);
    font-weight: 600;
  }
  .depth summary::-webkit-details-marker {
    display: none;
  }
  .depth summary :global(svg) {
    align-self: center;
    color: var(--color-muted);
  }
  .depth[open] summary :global(svg) {
    transform: rotate(90deg);
  }
  .depth summary small {
    font-weight: 400;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .depth .part {
    padding-top: 12px;
    font-size: 0.94em;
  }

  /* A console label: the control it names, quietly. */
  .label {
    padding: 0.05em 0.45em;
    border-radius: 6px;
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line), 0 1px 0 var(--color-line);
    font-weight: 600;
    font-size: 0.94em;
    color: var(--color-ink);
    white-space: nowrap;
  }
  code {
    padding: 0.05em 0.35em;
    border-radius: 5px;
    background: var(--color-tile);
    font-size: 0.86em;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .page {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    padding: 0.05em 0.55em 0.05em 0.45em;
    border-radius: 999px;
    box-shadow: inset 0 0 0 1px var(--color-line-strong);
    color: var(--color-ink);
    font-weight: 600;
    font-size: 0.92em;
    text-decoration: none;
    white-space: nowrap;
  }
  .ref {
    color: var(--color-ink);
    font-weight: 550;
    text-decoration: underline;
    text-decoration-color: var(--color-line-strong);
    text-underline-offset: 3px;
  }
  .ref :global(svg) {
    display: inline;
    margin-right: 4px;
    vertical-align: -1px;
    color: var(--color-muted);
  }
  .ref:hover {
    text-decoration-color: currentColor;
  }
  .page:hover,
  .page:focus-visible {
    text-decoration: underline;
  }
</style>
