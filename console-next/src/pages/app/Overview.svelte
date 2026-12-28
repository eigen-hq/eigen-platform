<script lang="ts">
  // All apps together, the company's and the personal ones: it stands over the list,
  // and leads to what is not among them, on its way or removed.
  import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
  import { read } from "$lib/api/read.svelte";
  import { appTitle, type App } from "$lib/say";
  import Sheet from "../../parts/Sheet.svelte";
  import Activity, { activity } from "./Activity.svelte";
  import All from "./All.svelte";
  import { sides } from "./sides";

  const apps = read("/v0/apps"), users = read("/v0/users"), backups = read("/v0/backups"), changes = read("/v0/changes"), tasks = read("/v0/tasks");
  const name = (a: App) => appTitle(apps.value, a.name);
  const all = $derived([...(apps.value ?? [])].sort((a, b) => name(a).localeCompare(name(b))));
  const done = $derived(activity(all, name, changes.value, tasks.value, users.value));
</script>

<Sheet of="overview" title="My apps" here="Overview" views={sides(all, backups.value, done.length)}>
  {#snippet mark()}<AppsIcon />{/snippet}
  {#snippet children(view)}
    {#if view === "activity"}<Activity {done} />{:else}<All {all} {name} {view} />{/if}
  {/snippet}
</Sheet>
