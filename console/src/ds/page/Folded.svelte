<script lang="ts">
  // A part of a page that is a card at a computer and one line on a phone
  // (E-1612), which brings the same card up as a sheet.
  import { getContext, type Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../Sheet.svelte";
  import { INSIDE, phone } from "../phone.svelte";
  import Tap from "./Tap.svelte";

  let { icon, title, is = "", tone, wide = false, hash = "", open = $bindable(false), children }: { icon: IconName; title: string; is?: string; tone?: "bad" | "warn"; wide?: boolean; /** An address that names it opens it: /storage#clean. */ hash?: string; open?: boolean; children: Snippet } = $props();
  const inside = getContext<boolean | undefined>(INSIDE);
  const line = $derived(phone.current && !inside);
  const asked = () => hash && location.hash === `#${hash}` && (open = true);
  $effect(() => void asked());
  function close() {
    open = false;
    if (hash && location.hash === `#${hash}`) history.replaceState(history.state, "", location.pathname);
  }
</script>

<svelte:window onhashchange={asked} />

{#if line}
  <div class="taplist"><Tap {icon} name={title} {is} {tone} onpress={() => (open = true)} /></div>
  {#if open}<Sheet {title} {icon} {wide} onclose={close}><div class="bare">{@render children()}</div></Sheet>{/if}
{:else}{@render children()}{/if}
