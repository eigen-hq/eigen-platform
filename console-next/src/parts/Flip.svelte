<script lang="ts">
  // On or off, in a row of facts. Busy until it is true.
  import { Switch } from "$lib/components/ui/switch";
  import Busy from "./Busy.svelte";
  let { label, on, off = false, onflip }: { label: string; on: boolean; /** It is not theirs to set. */ off?: boolean; onflip: (on: boolean, at: HTMLElement) => Promise<unknown> | void } = $props();
  let next = $state<boolean>();
  let at = $state<HTMLElement>();
  async function flip(v: boolean) {
    next = v;
    await onflip(v, at!);
    next = undefined;
  }
</script>

<span bind:this={at} class="flex h-8 items-center gap-2 pointer-coarse:h-9">{#if next !== undefined}<Busy />{/if}<Switch aria-label={label} disabled={off || next !== undefined} bind:checked={() => next ?? on, flip} /></span>
