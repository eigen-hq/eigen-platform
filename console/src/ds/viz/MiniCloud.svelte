<script lang="ts">
  // The knowledge in small, on Start (E-584): the same living cloud as on
  // its page. It leans towards the pointer, and what is under it thinks.
  import type { components } from "../../lib/api/schema";
  import { graphOf, layout } from "../../lib/kg3";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import KnowledgeSpace from "./KnowledgeSpace.svelte";

  let { graph, markOf }: { graph: components["schemas"]["ContextGraph"]; markOf: (app: string) => Mark | undefined } = $props();
  let box = $state<HTMLElement>();
  const area = $derived(box?.closest<HTMLElement>(".cw") ?? undefined);
  const model = $derived(graphOf(graph, (g) => g, 160));
  const pos = $derived(layout(model.nodes, model.edges));
  const of = (g: string) => (g.startsWith("/") ? undefined : markOf(g));
</script>

<div class="mc" bind:this={box} role="img" aria-label="{plural(model.nodes.length, "piece")} of knowledge and how they hang together">
  {#if area}
    <KnowledgeSpace mini {area} nodes={model.nodes} edges={model.edges} {pos} colorOf={(g) => { const m = of(g); return m && "hex" in m ? `#${m.hex}` : undefined; }} pathOf={(g) => { const m = of(g); return m && "path" in m ? m.path : undefined; }} imageOf={(g) => { const m = of(g); return m && "url" in m ? m.url : undefined; }} />
  {/if}
</div>

<style>
  .mc {
    position: relative;
    width: 100%;
    height: 100%;
    min-height: 64px;
  }
</style>
