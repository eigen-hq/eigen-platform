<script lang="ts">
  // What came of a choice saved at once, in the card it was made in.
  import Failure from "../../lib/ui/Failure.svelte";
  import Ok from "../../ds/page/Ok.svelte";

  let { result, doing }: { result: { saved?: boolean; failed?: unknown; again: () => void } | null; doing: string } = $props();
</script>

{#if result}<div>{#if result.failed}<Failure error={result.failed} {doing} onretry={result.again} />{:else if result.saved}<Ok text="Saved" />{/if}</div>{/if}

<style>
  div {
    margin-top: var(--s3);
  }
</style>
