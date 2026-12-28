<script lang="ts">
  // On or off, in a row of facts. Busy until it is true.
  import { Switch } from "$lib/components/ui/switch";
  import Busy from "./Busy.svelte";
  let { label, on, onflip }: { label: string; on: boolean; onflip: (on: boolean) => Promise<unknown> } = $props();
  let next = $state<boolean>();
  async function flip(v: boolean) {
    next = v;
    await onflip(v);
    next = undefined;
  }
</script>

<span class="flex h-8 items-center gap-2"><Switch aria-label={label} disabled={next !== undefined} bind:checked={() => next ?? on, flip} />{#if next !== undefined}<Busy />{/if}</span>
