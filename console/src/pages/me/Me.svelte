<script lang="ts">
  // Placeholder until the page is built from the design (E-552).
  import Head from "../../ds/page/Head.svelte";
  import type { PageProps } from "../page";

  let props: PageProps & { onsignout: () => void } = $props();
  void props;
</script>

<Head title="Me" sub="Being rebuilt." />
