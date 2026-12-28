<script lang="ts">
  // The apps that run on these machines, the one that takes the most room first.
  import { read } from "$lib/api/read.svelte";
  import { appAt, appTitle } from "$lib/say";
  import { beside, size } from "$lib/words";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import { running, type Machine } from "./machines";

  let { of, where = false }: { of: Machine[]; /** Each says which machine it runs on. */ where?: boolean } = $props();
  const apps = read("/v0/apps"), storage = read("/v0/storage");
  const bytes = (app: string) => {
    const t = storage.value?.measured ? storage.value.apps.find((s) => s.app === app) : undefined;
    return t && t.files + t.database;
  };
  const on = (app: string) => of.filter((n) => n.apps.includes(app)).map((n) => n.name).join(", ");
</script>

{#each running(of).sort((a, b) => (bytes(b) ?? 0) - (bytes(a) ?? 0)) as a (a)}
  {@const b = bytes(a)}
  <Line text={appTitle(apps.value, a)} more={beside(where && on(a), b !== undefined && size(b))} href={appAt(apps.value, a)}>{#snippet mark()}<Logo names={[a]} title={appTitle(apps.value, a)} />{/snippet}</Line>
{:else}
  <p class="flex min-h-8 items-center px-1 text-muted-foreground">No app runs on it.</p>
{/each}
