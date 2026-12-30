<script lang="ts">
  // A value to copy (an address, a command): inline as a chip in the text,
  // or as a box of its own with what it is. The text stays selectable when
  // the browser refuses the clipboard.
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let { value, box = false, prose = false, brief = false, label = "" }: { value: string; box?: boolean; /** Its button is a sign alone. */ brief?: boolean; /** Words to say to someone, not a command: read like text, the button below. */ prose?: boolean; label?: string } = $props();
  let copied = $state(false);
  let refused = $state(false);
  async function copy() {
    try {
      await toClipboard(value);
      copied = true;
      refused = false;
      setTimeout(() => (copied = false), 1600);
    } catch {
      refused = true; // the value stays selectable
    }
  }
</script>

{#if box}
  <span class="box" class:prose>
    {#if label}<span class="cap2">{label}</span>{/if}
    <code>{value}</code>
    <button type="button" class="b" class:brief onclick={copy} aria-label="Copy {label || value}"><Icon name={copied ? "check" : "copy"} size={14} />{#if !brief}{copied ? "Copied" : refused ? "Select it" : "Copy"}{/if}</button>
  </span>
{:else}<button type="button" class="chip" class:done={copied} onclick={copy} title={refused ? "Select it to copy" : "Copy"} aria-label="Copy {value}"><code>{value}</code><Icon name={copied ? "check" : "copy"} size={12} /></button>{/if}

<style>
  code {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
    font-size: 0.92em;
    overflow-wrap: anywhere;
    user-select: all;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    max-width: 100%;
    padding: 1px 8px;
    margin: 0 1px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--tint2);
    color: var(--ink);
    font: inherit;
    line-height: 1.5;
    text-align: left;
    vertical-align: baseline;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .chip :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .chip:hover {
    background: var(--hl3);
  }
  .chip.done :global(svg) {
    color: var(--ok);
  }
  .box {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 12px;
    padding: 12px 10px 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .box .cap2 {
    flex: 1 0 100%;
  }
  .box code {
    flex: 1 1 180px;
    min-width: 0;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .prose {
    padding: 14px 16px;
    gap: 12px;
  }
  .prose code {
    flex-basis: 100%;
    white-space: pre-line;
    font-family: inherit;
    line-height: 1.5;
    text-wrap: pretty;
  }
  .box .brief {
    width: var(--h-b);
    padding: 0;
    justify-content: center;
  }
  .box .b {
    height: var(--h-s);
    padding: 0 12px;
    font-size: var(--t-cap);
    background: var(--surface);
  }
</style>
