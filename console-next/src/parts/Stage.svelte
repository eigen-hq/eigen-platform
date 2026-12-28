<script lang="ts">
  // What a tab shows, scrolling in the room there is: from one tab to the next it
  // slides as a page's lists do; another thing starts at its top.
  import { grid } from "$lib/grid";
  import { tick, type Snippet } from "svelte";
  import { copy, swap } from "../shell/slide";
  let { of, at, class: more = "", children }: { /** The thing shown. */ of: string; /** The tab's place in its row. */ at: number; class?: string; children: Snippet } = $props();

  let box: HTMLElement, stage: HTMLElement | undefined;
  let was: { of: string; at: number } | undefined;
  $effect.pre(() => {
    const now = { of, at }, before = was;
    was = now;
    if (!stage || !before || (before.of === now.of && before.at === now.at)) return;
    const list = stage, top = box.scrollTop;
    const picture = before.of === now.of ? copy(list) : undefined;
    void tick().then(() => {
      box.scrollTop = 0;
      if (picture) swap(list, picture, Math.sign(now.at - before.at), -top);
    });
  });
</script>

<div bind:this={box} class="no-scrollbar min-h-0 flex-1 overflow-x-hidden overflow-y-auto text-sm {more}">
  <!-- What goes and what comes lie over each other in here, both inside its edge. -->
  <div class="relative">
    <div bind:this={stage} {@attach grid} class="@container flex flex-col gap-1">{@render children()}</div>
  </div>
</div>
