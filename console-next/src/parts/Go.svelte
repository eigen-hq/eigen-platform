<script lang="ts">
  // A button that does something on the spot, busy until it is done.
  import type { Snippet } from "svelte";
  import { Button, type ButtonVariant } from "$lib/components/ui/button";
  import Busy from "./Busy.svelte";
  let { does, variant = "default", disabled = false, children }: { does: (at: HTMLElement) => Promise<unknown> | unknown; variant?: ButtonVariant; disabled?: boolean; children: Snippet } = $props();
  let busy = $state(false);
  async function go(e: MouseEvent & { currentTarget: HTMLElement }) {
    busy = true;
    await does(e.currentTarget);
    busy = false;
  }
</script>

<Button {variant} disabled={busy || disabled} onclick={go as never} class="pointer-coarse:h-9">{#if busy}<Busy />{/if}{@render children()}</Button>
