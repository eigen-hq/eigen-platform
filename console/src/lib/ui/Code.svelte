<script lang="ts">
  // A source file as an editor shows it: line numbers beside it and syntax
  // colors (highlight.ts, loaded the first time a file shows).
  import { languageOf } from "../files";
  let { text, path }: { text: string; path: string } = $props();
  let html = $state("");
  let failed = $state("");
  $effect(() => {
    const [t, language] = [text, languageOf(path)];
    let gone = false;
    html = "";
    failed = "";
    import("../highlight")
      .then((m) => !gone && (html = m.highlight(t, language)))
      .catch((e: unknown) => !gone && (failed = e instanceof Error ? e.message : String(e)));
    return () => {
      gone = true;
    };
  });
  const lines = $derived(text.split("\n").length - (text.endsWith("\n") ? 1 : 0));
</script>

{#if failed}<p class="note">Shown without colors: {failed}</p>{/if}
<!-- svelte-ignore a11y_no_noninteractive_tabindex: a long line scrolls with the keyboard -->
<div class="code" role="region" aria-label="Contents of {path}" tabindex="0">
  <pre class="gutter" aria-hidden="true">{Array.from({ length: Math.max(1, lines) }, (_, i) => i + 1).join("\n")}</pre>
  <pre class="text"><code>{#if html}{@html html}{:else}{text}{/if}</code></pre>
</div>

<style>
  .note {
    margin: 0 0 8px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .code {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    min-height: 100%;
    font: 12.5px/1.7 var(--font-mono);
    font-variant-ligatures: none;
    outline: none;
  }
  .code:focus-visible {
    box-shadow: inset 0 0 0 2px var(--color-line-strong);
  }
  pre {
    margin: 0;
    padding: 14px 0;
  }
  .gutter {
    position: sticky;
    left: 0;
    padding: 14px 12px 14px 16px;
    text-align: right;
    color: var(--color-muted);
    opacity: 0.6;
    background: var(--color-surface);
    user-select: none;
  }
  .text {
    padding-right: 20px;
    color: var(--color-ink);
    tab-size: 4;
  }
  /* highlight.js's classes, in the console's code tokens. */
  .text :global(.hljs-keyword),
  .text :global(.hljs-built_in),
  .text :global(.hljs-selector-tag),
  .text :global(.hljs-section) {
    color: var(--color-code-keyword);
  }
  .text :global(.hljs-attr),
  .text :global(.hljs-attribute),
  .text :global(.hljs-property),
  .text :global(.hljs-tag),
  .text :global(.hljs-name) {
    color: var(--color-code-attr);
  }
  .text :global(.hljs-string),
  .text :global(.hljs-regexp),
  .text :global(.hljs-link) {
    color: var(--color-code-string);
  }
  .text :global(.hljs-number),
  .text :global(.hljs-literal),
  .text :global(.hljs-symbol),
  .text :global(.hljs-bullet) {
    color: var(--color-code-number);
  }
  .text :global(.hljs-comment),
  .text :global(.hljs-quote),
  .text :global(.hljs-meta) {
    color: var(--color-code-comment);
  }
  .text :global(.hljs-comment) {
    font-style: italic;
  }
  .text :global(.hljs-title),
  .text :global(.hljs-type),
  .text :global(.hljs-class) {
    color: var(--color-code-title);
  }
  .text :global(.hljs-variable),
  .text :global(.hljs-template-variable),
  .text :global(.hljs-subst),
  .text :global(.hljs-params) {
    color: var(--color-code-variable);
  }
  .text :global(.hljs-emphasis) {
    font-style: italic;
  }
  .text :global(.hljs-strong) {
    font-weight: 600;
  }
  .text :global(.hljs-addition) {
    color: var(--color-code-string);
  }
  .text :global(.hljs-deletion) {
    color: var(--color-code-keyword);
  }
</style>
