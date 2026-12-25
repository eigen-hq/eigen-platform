<script lang="ts">
  // The last line of an area page (E-552, E-577): what the agent did here
  // this week by itself, the latest change, and the way to all of them.
  import { word } from "../../lib/soul";
  import { byAgent, thisWeek } from "../../lib/weeklog";
  import Mascot from "@cell/ui/Mascot.svelte";

  let { text, href = "/changes", label, did = [] }: { text: string; href?: string; label: string; /** The changes of this place; the agent's own of the last week are counted. */ did?: { createdAt: string; requester: { kind: string } }[] } = $props();
  const n = $derived(thisWeek(did as Parameters<typeof thisWeek>[0]).filter(byAgent).length);
</script>

<div class="dlast">
  <span class="l">{#if n}<Mascot mood="neutral" size={20} /><span><b>I did {word(n)} {n === 1 ? "thing" : "things"} here this week.</b> {text}</span>{:else}{text}{/if}</span>
  <a class="lk" {href}>Changes to {label} ›</a>
</div>

<style>
  .l {
    display: flex;
    align-items: center;
    gap: 10px;
    /* A long text turns in its own column: the link keeps the end of the line. On a phone it goes below. */
    flex: 1 1 280px;
    min-width: 0;
  }
  b {
    font-weight: 600;
    color: var(--t2);
  }
</style>
