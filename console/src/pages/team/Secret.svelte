<script lang="ts">
  // A credential shown once (a one-time password, an app password, a
  // client secret): the value to copy, and what it is for.
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../lib/clipboard";

  let { label, value, note = "" }: { label: string; value: string; note?: string } = $props();
  let copied = $state<boolean>();
  async function copy() {
    try {
      await toClipboard(value);
      copied = true;
    } catch {
      copied = false; // the value stays selectable
    }
  }
</script>

<div class="shown">
  <span class="l">{label}</span>
  <code>{value}</code>
  <button type="button" class="b sm" onclick={copy}><Icon name={copied ? "check" : "copy"} size={14} />{copied ? "Copied" : copied === false ? "Select it instead" : "Copy"}</button>
  {#if note}<small>{note}</small>{/if}
</div>

<style>
  .shown {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 4px 12px;
    align-items: center;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    margin: 6px 0;
  }
  .l {
    grid-column: 1 / -1;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  code {
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: var(--t-sm);
    overflow-wrap: anywhere;
    user-select: all;
  }
  small {
    grid-column: 1 / -1;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
</style>
