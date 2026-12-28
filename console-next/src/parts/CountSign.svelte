<script lang="ts">
  // What a count shows, as in Eigen Office: its digit, over 9 a sign in its place, so the
  // badge stays a circle. A screen reader still hears the number.
  import ManyIcon from "phosphor-svelte/lib/InfinityIcon";
  let { count }: { count: number } = $props();
</script>

{#if count > 9}<ManyIcon weight="bold" class="size-3! text-current!" aria-hidden="true" /><span class="sr-only">{count}</span>{:else}{count}{/if}
