<script lang="ts">
  // A whole row that does something, its mark at the right.
  import type { Component } from "svelte";
  import Busy from "../parts/Busy.svelte";
  let { label, end, icon: Icon, off = false, does }: { label: string; /** What it says before its mark. */ end?: string; icon: Component<{ class?: string }>; off?: boolean; does: (at: HTMLElement) => unknown } = $props();
  let busy = $state(false);
  async function go(e: MouseEvent & { currentTarget: HTMLElement }) {
    busy = true;
    await does(e.currentTarget);
    busy = false;
  }
</script>

<button type="button" onclick={go} disabled={off || busy} class="flex h-8 w-full items-center justify-between gap-4 rounded-lg px-1 keyed text-sm enabled:cursor-pointer enabled:hover:bg-foreground/8 disabled:opacity-50 pointer-coarse:h-9">
  <span class="truncate">{label}</span><span class="flex shrink-0 items-center gap-2 text-muted-foreground">{end}{#if busy}<Busy />{:else}<Icon class="size-4" />{/if}</span>
</button>
