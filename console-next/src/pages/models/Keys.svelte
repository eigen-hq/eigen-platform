<script lang="ts">
  // The keys programs elsewhere have, read only where one may see them.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  let { onread }: { onread: (keys: components["schemas"]["ModelKey"][]) => void } = $props();
  const keys = read("/v0/models/keys");
  $effect(() => onread(keys.value ?? []));
</script>
