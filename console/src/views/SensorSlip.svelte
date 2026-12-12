<script lang="ts">
  // An alert of the sensor Ops could not judge (E-517), as one row of what
  // waits for the admin: the app still runs, and they decide whether it may.
  import type { components } from "../lib/api/schema";
  import { MALWARE } from "../lib/malware";
  import { itemPath } from "../lib/route";
  import { headline, type Alert } from "../lib/sensor";
  import Logo from "../lib/ui/Logo.svelte";
  import LinkSlip from "./LinkSlip.svelte";

  let { alert: a, app }: { alert: Alert; app?: components["schemas"]["App"] } = $props();
</script>

<LinkSlip href={itemPath(MALWARE, a.name)} title={headline(a)} text="Ops could not tell whether that is part of its work. It still runs: cut it off, or say it is harmless." go="Decide">
  {#snippet pic()}<Logo app={app ?? { name: a.app }} title={a.title} size={36} />{/snippet}
</LinkSlip>
