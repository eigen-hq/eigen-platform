<script lang="ts">
  // A part of a page that is a card at a computer and one line on a phone
  // (E-1613), which brings the same card up as a sheet.
  import { getContext, type Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../Sheet.svelte";
  import { INSIDE, phone } from "../phone.svelte";
  import Tap from "./Tap.svelte";

  let { icon, title, is = "", tone, wide = false, hash = "", open = $bindable(false), children }: { icon: IconName; title: string; is?: string; tone?: "bad" | "wait" | "warn"; wide?: boolean; /** An address that names it opens it: /storage#clean. */ hash?: string; open?: boolean; children: Snippet } = $props();
  const inside = getContext<boolean | undefined>(INSIDE);
  const line = $derived(phone.current && !inside);
  function asked() {
    if (!hash || location.hash !== `#${hash}`) return;
    // As in More: closing the sheet steps back to this entry, which must not open it again.
    if (line) history.replaceState(history.state, "", location.pathname + location.search);
    open = true;
  }
  $effect(asked);
</script>

<svelte:window onhashchange={asked} />

{#if line}
  <div class="taplist"><Tap {icon} name={title} {is} {tone} onpress={() => (open = true)} /></div>
  {#if open}<Sheet {title} {icon} {wide} onclose={() => (open = false)}><div class="bare">{@render children()}</div></Sheet>{/if}
{:else}{@render children()}{/if}
