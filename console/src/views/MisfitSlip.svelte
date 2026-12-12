<script lang="ts">
  // Own changes to an app that do not fit its project's new version (E-497),
  // as one row of what waits: its page has what collides and the task.
  import type { components } from "../lib/api/schema";
  import { itemPath } from "../lib/route";
  import Logo from "../lib/ui/Logo.svelte";
  import LinkSlip from "./LinkSlip.svelte";

  let { app, title }: { app: components["schemas"]["App"]; title: string } = $props();
</script>

<LinkSlip
  href="{itemPath('/apps', app.name)}#changes"
  title="Your changes to {title} need a look"
  text="{app.adapted?.line}{app.adapted?.keeper ? ` ${app.adapted.keeper} looks after them.` : ''}"
  go={app.adapted?.state === "unrelated" ? "Name the version" : "See the task"}
>
  {#snippet pic()}<Logo {app} {title} size={36} />{/snippet}
</LinkSlip>
