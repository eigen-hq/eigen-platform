<script lang="ts">
  // The same over a page: what to do at another company's site (E-1880).
  import type { Step, StepName } from "../../lib/elsewhere";
  import Sheet from "../../ds/Sheet.svelte";
  import Elsewhere from "./Elsewhere.svelte";

  let { step, name, server, onclose }: { step: StepName; name?: string; server?: string; onclose: () => void } = $props();
  let s = $state<Step>();
  let inside = $state<Elsewhere>();
  let zone = $state("");
</script>

<Sheet title={s?.title ?? "At your provider"} icon="globe" mid asks={false} {onclose}><Elsewhere bind:this={inside} onkey={(z) => (zone = z)} {step} {name} {server} onstate={(x) => (s = x)} {onclose} /></Sheet>
{#if zone}{#await import("../addresses/names/Key.svelte") then { default: Key }}<Key cell={zone} ondone={() => ((zone = ""), void inside?.setAll())} onclose={() => (zone = "")} />{/await}{/if}
