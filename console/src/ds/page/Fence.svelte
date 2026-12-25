<script lang="ts">
  // Around one part of a page (E-1246): when it breaks while it is drawn, it says so
  // in its own place and the rest of the page stays. Section, Sheet and the
  // blocks of an answer bring it along; a <section class="dsec"> of its own
  // wraps what it holds.
  import type { Snippet } from "svelte";
  import { ApiError } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";

  let { children }: { children?: Snippet } = $props();
</script>

<svelte:boundary onerror={(e) => console.error(e)}>
  {@render children?.()}
  {#snippet failed(e, reset)}
    <Failure
      error={new ApiError({ error: "I could not draw this part.", code: "", detail: "The mistake is in the console. The rest of the page works, and your data is fine.", raw: e instanceof Error ? e.message : String(e) })}
      doing="showing a part of this page"
      onretry={reset}
    />
  {/snippet}
</svelte:boundary>
