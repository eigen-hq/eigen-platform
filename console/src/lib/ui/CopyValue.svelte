<script lang="ts">
  // A value to copy: an address, a command, a name. Inline in a sentence,
  // or as a box of its own for the one value a step is about.
  import Icon from "./Icon.svelte";

  let { value, box = false, label = "value" }: { value: string; box?: boolean; label?: string } = $props();
  let copied = $state(false);
  let failed = $state(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      copied = true;
      failed = false;
      setTimeout(() => (copied = false), 1600);
    } catch {
      failed = true; // the value stays selectable
    }
  }
</script>

<span class="val" class:box>
  <code class="mono">{value}</code>
  <button type="button" class:done={copied} onclick={copy} aria-label={`Copy ${label}`} title={failed ? "Copy failed: select the text instead" : copied ? "Copied" : "Copy"}>
    <Icon name={copied ? "check" : "copy"} size={box ? 14 : 12} stroke={2} />{#if box}<span>{copied ? "Copied" : "Copy"}</span>{/if}
  </button>
</span>

<style>
  .val {
    display: inline-flex;
    align-items: baseline;
    gap: 2px;
    max-width: 100%;
    padding: 0.02em 0.1em 0.02em 0.4em;
    border-radius: 6px;
    background: var(--color-tile);
    box-shadow: 0 0 0 1px var(--color-line);
    vertical-align: baseline;
  }
  code {
    font-size: 0.86em;
    color: var(--color-ink);
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  button {
    align-self: center;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px;
    border: 0;
    border-radius: 5px;
    background: none;
    color: var(--color-muted);
    cursor: pointer;
  }
  button:hover,
  button:focus-visible {
    color: var(--color-ink);
    background: var(--color-surface-2);
  }
  .done {
    color: var(--color-ok);
  }
  .box {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 8px 10px 14px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    box-shadow: 0 0 0 1px var(--color-line);
  }
  .box code {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    line-height: 1.5;
  }
  .box button {
    padding: 6px 10px;
    border: 1px solid var(--color-line);
    background: var(--color-bg);
    color: var(--color-ink);
    font-size: 12.5px;
    font-weight: 550;
  }
</style>
