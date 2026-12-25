<script lang="ts">
  // A file to paste, as an editor shows it: its name, syntax colors in the
  // console's ink and accent, and one button that copies it whole.
  import { languageOf } from "../../lib/files";
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let { text, path }: { text: string; path: string } = $props();
  let html = $state("");
  $effect(() => {
    const [t, language] = [text, languageOf(path)];
    let gone = false;
    html = "";
    import("../../lib/highlight")
      .then((m) => !gone && (html = m.highlight(t, language)))
      .catch((e: unknown) => console.warn("the file shows without colors", e));
    return () => {
      gone = true;
    };
  });
  let copied = $state(false);
  async function copy() {
    try {
      await toClipboard(text);
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch (e) {
      console.warn("the browser refused the clipboard; the file stays selectable", e);
    }
  }
</script>

<div class="file">
  <div class="fh"><Icon name="files" size={14} /><span>{path}</span><button type="button" class="b" onclick={copy} aria-label="Copy {path}"><Icon name={copied ? "check" : "copy"} size={14} />{copied ? "Copied" : "Copy"}</button></div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex: a long line scrolls with the keyboard -->
  <pre tabindex="0" aria-label="Contents of {path}"><code>{#if html}{@html html}{:else}{text}{/if}</code></pre>
</div>

<style>
  .file {
    border-radius: var(--r-md);
    background: var(--bg-page);
    overflow: hidden;
  }
  .fh {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 6px 6px 14px;
    border-bottom: 1px solid var(--hl);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fh span {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .fh .b {
    height: var(--h-s);
    padding: 0 12px;
    font-size: var(--t-cap);
    background: var(--surface);
  }
  pre {
    margin: 0;
    padding: 12px 14px;
    overflow-x: auto;
    font: 12.5px/1.65 "Geist Mono Variable", ui-monospace, monospace;
    font-variant-ligatures: none;
    color: var(--ink);
    tab-size: 2;
  }
  pre :global(:is(.hljs-attr, .hljs-attribute, .hljs-property, .hljs-name, .hljs-tag, .hljs-keyword, .hljs-built_in, .hljs-section)) {
    color: var(--accent-ink);
  }
  pre :global(:is(.hljs-punctuation, .hljs-comment, .hljs-meta)) {
    color: var(--mute);
  }
  pre :global(:is(.hljs-number, .hljs-literal)) {
    color: var(--t2);
  }
</style>
