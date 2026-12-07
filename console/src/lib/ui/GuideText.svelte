<script lang="ts">
  // A body of the guide (E-412): subheadings, paragraphs, lists and steps
  // drawn as one connected path. A console label shows as the control it
  // names, a value with a copy button, a console address as the page it
  // opens. Parsed to tokens and drawn as nodes, never as HTML.
  import { consolePath, copyable, pageName, parts, readGuide, refs, type Section } from "../guide";
  import type { Inline } from "../prose";
  import CopyValue from "./CopyValue.svelte";
  import Icon from "./Icon.svelte";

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
</script>

{#snippet line(parts: Inline[], boxed: string | null = null)}
  <!-- one line on purpose: whitespace between the tags would show in the text -->
  {#each parts as x, i (i)}{#if x.t === "text"}{#each refs(x.v, others) as r, k (k)}{#if r.slug}<a class="ref" href="/guide/{r.slug}"><Icon name="book" size={12} />{r.v}</a>{:else}{r.v}{/if}{/each}{:else if x.t === "bold"}<span class="label">{@render line(x.parts)}</span>{:else if x.t === "code" && consolePath(x.v)}{@const p = consolePath(x.v)!}<a class="page" href={p}><Icon name="arrow" size={12} stroke={2} />{pageName(p)}</a>{:else if x.t === "code" && x.v === boxed}{""}{:else if x.t === "code" && copyable(x.v)}<CopyValue value={x.v} />{:else if x.t === "code"}<code class="mono">{x.v}</code>{:else}{x.v}{/if}{/each}{#if boxed}<span class="boxed"><CopyValue value={boxed} box /></span>{/if}
{/snippet}

<div class="guide" class:compact>
  {#each chunks as c, i (i)}
    <div class="part">
      {#if c.heading}<h3>{c.heading}</h3>{/if}
      {#each c.blocks as b, j (j)}
        {#if b.t === "p"}
          <p>{@render line(b.parts)}</p>
        {:else if b.t === "ul"}
          <ul>{#each b.items as it, k (k)}<li>{@render line(it)}</li>{/each}</ul>
        {:else}
          <ol class="steps" start={b.start}>
            {#each b.items as it, k (k)}<li><span class="n" aria-hidden="true">{(b.start ?? 1) + k}</span><span class="step">{@render line(it, only(it))}</span></li>{/each}
          </ol>
        {/if}
      {/each}
    </div>
  {/each}
</div>

<style>
  .guide {
    display: flex;
    flex-direction: column;
    gap: 26px;
    line-height: 1.65;
    color: var(--color-text);
  }
  .compact {
    gap: 18px;
    font-size: 14px;
  }
  .part {
    display: flex;
    flex-direction: column;
    gap: 0.75em;
  }
  h3 {
    margin: 0 0 2px;
    font-size: 15.5px;
    letter-spacing: -0.01em;
    color: var(--color-ink);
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
  .steps li:not(:last-child)::before {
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
