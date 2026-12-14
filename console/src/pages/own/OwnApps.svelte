<script lang="ts">
  // Placeholder while the page is rebuilt.
  import Old from "../../views/MyOwnApps.svelte";
  import type { PageProps } from "../page";
  let { onnavigate }: PageProps = $props();
  void onnavigate;
</script>

<Old />
