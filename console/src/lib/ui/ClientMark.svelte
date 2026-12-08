<script lang="ts">
  // An assistant's mark (E-412, E-423): its logo on the console's light
  // tile, else the spark.
  import type { Client, Unsupported } from "../clients";
  import Logo from "./Logo.svelte";

  let { client, size = 30 }: { client: Pick<Client | Unsupported, "logo">; size?: number } = $props();
</script>

<Logo keys={client.logo ? [client.logo] : []} icon="spark" {size} />
