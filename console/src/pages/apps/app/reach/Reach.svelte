<script lang="ts">
  import type { AppPage } from "../page.svelte";
  let { s }: { s: AppPage } = $props();
</script>

<p>{s.title}</p>
