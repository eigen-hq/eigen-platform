<script lang="ts">
  // "Waits for you" at the top of a view (E-552): what only the person
  // can decide here, before anything else.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { title = "Waits for you", children }: { title?: string; children: Snippet } = $props();
</script>

<div class="dwrap dtop">
  <section class="dsec need">
    <div class="ch"><span class="ct"><Icon name="todo" /><span>{title}</span></span></div>
    <div class="dn-b">{@render children()}</div>
  </section>
</div>
