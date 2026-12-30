<script lang="ts">
  // The same over a page: what to do at another company's site (E-1870).
  import type { Step, StepName } from "../../lib/elsewhere";
  import Sheet from "../../ds/Sheet.svelte";
  import Elsewhere from "./Elsewhere.svelte";

  let { step, name, onclose }: { step: StepName; name?: string; onclose: () => void } = $props();
  let s = $state<Step>();
</script>

<Sheet title={s?.title ?? "At your provider"} icon="globe" mid asks={false} {onclose}><Elsewhere {step} {name} onstate={(x) => (s = x)} {onclose} /></Sheet>
