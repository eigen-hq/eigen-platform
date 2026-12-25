<script lang="ts">
  // A value to hand on, as a pill that copies it on a click; a secret one
  // shows dots until asked.
  import Icon from "@cell/ui/Icon.svelte";
  import { toClipboard } from "../../../lib/clipboard";

  let { value, secret = false, label = "" }: { value: string; secret?: boolean; label?: string } = $props();
  let copied = $state(false);
  let shown = $state(false);
  async function copy() {
    try {
      await toClipboard(value);
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch {
      shown = true; // the value stays selectable
    }
  }
</script>

<span class="cp">
  <button type="button" class="cv" onclick={copy} aria-label="Copy {label || 'it'}">
    <span>{secret && !shown ? "••••••••••••" : value}</span><Icon name={copied ? "check" : "copy"} size={11} />
  </button>
  {#if secret}<button type="button" class="lk" aria-pressed={shown} onclick={() => (shown = !shown)}>{shown ? "Hide" : "Show"}</button>{/if}
</span>

<style>
  .cp {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    max-width: 100%;
  }
  .cv {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    max-width: 100%;
    padding: 4px 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: 500 var(--t-cap) / 1.3 ui-monospace, SFMono-Regular, Menlo, monospace;
    text-align: left;
    cursor: pointer;
  }
  .cv span {
    overflow-wrap: anywhere;
    min-width: 0;
  }
  .cv:hover {
    background: var(--tint2);
  }
  .lk {
    font-size: var(--t-cap);
  }
</style>
