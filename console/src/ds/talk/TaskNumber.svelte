<script lang="ts">
  // The number of a task (E-790): quiet, beside what the conversation is
  // about, and one tap copies it. Search and the Agents page find the task by it.
  import Icon from "@cell/ui/Icon.svelte";

  let { value }: { value: string } = $props();
  let state = $state<"" | "copied" | "kept">("");
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      state = "copied";
    } catch {
      state = "kept"; // the number stays selectable
    }
    setTimeout(() => (state = ""), 1600);
  }
</script>

<button type="button" class="num" onclick={copy} aria-label="Copy the task's number, {value}" title={state === "kept" ? "It did not copy: select it instead" : "Copy the task's number"}>
  <span class="mono">{value}</span><Icon name={state === "copied" ? "check" : "copy"} size={12} /><span class="vh" role="status">{state === "copied" ? "Copied" : ""}</span>
</button>

<style>
  .num {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font-size: inherit;
    line-height: inherit;
    cursor: pointer;
    user-select: text;
  }
  .num > .mono {
    font-size: 0.94em;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .num :global(svg) {
    flex: none;
    opacity: 0.6;
  }
  .num:hover {
    color: var(--ink);
  }
  .num:hover :global(svg) {
    opacity: 1;
  }
</style>
