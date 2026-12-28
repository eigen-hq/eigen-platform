<script lang="ts">
  // Where the machines stand, on a map the console draws itself (earth.ts): a point
  // for each place, which says what stands there. Of one machine it shows its place,
  // and there one says where that is.
  import { onMount } from "svelte";
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import { make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { upper } from "$lib/words";
  import { opened } from "../../shell/router.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Part from "../../parts/Part.svelte";
  import Word from "../../parts/Word.svelte";
  import Points from "./Points.svelte";
  import { find, type Earth, type Spot } from "./earth";
  import { stands, type Machine } from "./machines";

  let { all, n }: { all: Machine[]; /** The one it is about; without it, all of them. */ n?: Machine } = $props();
  const me = read("/v0/whoami");
  let earth = $state.raw<Earth>();
  let failed = $state(false);
  // It is big and only this side needs it.
  const load = () => {
    failed = false;
    import("./earth.json").then((e) => (earth = e.default), () => (failed = true));
  };
  onMount(load);

  const spot = (m: Machine) => (earth && m.site ? find(earth, m.site) : undefined);
  const points = $derived.by(() => {
    const at = new Map<string, { spot: Spot; name: string; machines: Machine[] }>();
    for (const m of all) {
      const s = spot(m);
      if (!s) continue;
      const there = at.get(s.join());
      if (there) there.machines.push(m);
      else at.set(s.join(), { spot: s, name: upper(m.site!), machines: [m] });
    }
    return [...at.values()];
  });
  const lost = $derived(all.filter((m) => !spot(m)));
  const describe = (site: string) => make(() => send("patch", "/v0/nodes/{name}", { at: { name: n!.name }, body: { site } }));
</script>

{#if n}
  {#if admin(me.value)}
    <Fact label="Location">{#snippet control()}<Word label="Location" value={n.site ? upper(n.site) : ""} placeholder="Such as Office Berlin" most={63} onkeep={describe} />{/snippet}</Fact>
  {:else}
    <Fact label="Location" text={n.site ? upper(n.site) : "Not set"} />
  {/if}
{/if}
{#if failed}
  <p class="flex min-h-8 items-center gap-2 px-1 text-muted-foreground">The map did not load. <button type="button" class="keyed cursor-pointer rounded text-foreground underline underline-offset-4" onclick={load}>Try again</button></p>
{:else}
  {#if n && earth && !spot(n)}
    <p class="px-1 py-1.5 text-muted-foreground">{n.site ? "The map does not know this place. Name the nearest bigger town too, such as Office Berlin." : "Say where it stands, and it is on the map."}</p>
  {/if}
  <Points {earth} {points} {n} />
{/if}
{#if !n && earth && lost.length}
  <Part title="Not on the map">
    {#each lost as m (m.name)}
      <Line text={m.name} stands={stands(m)} more={m.site ? upper(m.site) : "No location set"} href={opened(m.name, "place")}>{#snippet mark()}<MachineIcon class="size-5" />{/snippet}</Line>
    {/each}
  </Part>
{/if}
