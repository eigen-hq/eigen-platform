<script lang="ts">
  // An app cut off from the network for a malicious package (E-463), or for
  // what the sensor saw it do (E-516), as one row of what waits for the
  // admin: its page says what to change and how it comes back.
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import { verdictLine, type Alert } from "../lib/sensor";
  import Logo from "../lib/ui/Logo.svelte";
  import LinkSlip from "./LinkSlip.svelte";

  let { app, title, alert }: { app: components["schemas"]["App"]; title: string; alert?: Alert } = $props();
  const text = $derived(
    alert
      ? `It ${alert.text.short}. ${verdictLine(alert)}. See what it did, and decide how it comes back.`
      : "It brought a package known as malicious. See which passwords and keys to change, and how it comes back.",
  );
</script>

<LinkSlip href={itemPath("/apps", app.name)} title="{title} is cut off from the network" {text} go="See what to do">
  {#snippet pic()}<Logo {app} {title} size={36} />{/snippet}
</LinkSlip>
