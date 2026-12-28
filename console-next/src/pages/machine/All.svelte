<script lang="ts">
  // All machines together: whether there is room enough, also when one fails.
  import { read } from "$lib/api/read.svelte";
  import { appTitle } from "$lib/say";
  import { many, ram, size, upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Notice from "../../parts/Notice.svelte";
  import { running, type Machine } from "./machines";

  let { all }: { all: Machine[] } = $props();
  const apps = read("/v0/apps"), room = read("/v0/capacity");
  const places = $derived([...new Set(all.flatMap((n) => (n.site ? [upper(n.site)] : [])))].sort());
  const spare = $derived(room.value?.spare);
  const lacks = $derived(spare?.apps?.length ? { title: `If ${spare.machine} fails, not everything fits on the others`, text: `${spare.apps.map((a) => appTitle(apps.value, a)).join(" and ")} would stand still till it is back.` } : { title: "The machines get too full", text: "Apps become slow, and new ones may not start." });
  const add = $derived(room.value?.add);
  const least = $derived([add?.memory && `${ram(add.memory)} of memory`, add?.disk && `${size(add.disk)} of disk`, add?.cpu && many(add.cpu, "core")].filter(Boolean).join(" and "));
</script>

{#if room.value && !room.value.enough}<Notice title={lacks.title} text="{lacks.text}{least ? ` Another machine with at least ${least} solves it.` : ''}" />{/if}
<Fact label="Machines" text={`${all.length}`} />
<Fact label="Locations" text={places.join(", ")} />
<Fact label="Apps" text={`${running(all).length}`} />
{#if room.value?.enough}<Fact label="Room" text="Enough, also when one machine fails" />{/if}
