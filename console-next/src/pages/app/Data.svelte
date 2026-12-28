<script lang="ts">
  // What an app keeps: how much, how much room it has for it, whether a second
  // machine holds the same, and its database.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { carry, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import type { App } from "$lib/say";
  import { beside, size, stamp } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import There from "../../parts/There.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { patch } from "./deeds";

  type Database = components["schemas"]["Database"];
  type Volume = { name: string; size?: string };
  let { a, name }: { a: App; name: string } = $props();
  const me = read("/v0/whoami"), storage = read("/v0/storage"), databases = read("/v0/databases");
  const may = $derived(admin(me.value) && !a.owner && !a.paused);
  const t = $derived(storage.value?.apps.find((s) => s.app === a.name));
  const d = $derived(databases.value?.find((x) => x.app === a.name));
  const engines: Record<Database["engine"], string> = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  const grew = (d: Database) => (d.growth === null ? undefined : `${d.growth < 0 ? "-" : "+"}${size(Math.abs(d.growth))} since ${stamp(d.growthSince)}`);

  const spec = $derived(a.spec as { secondCopy?: boolean; needs?: { volumes?: Volume[]; database?: { size?: string } } });
  const volumes = $derived((spec.needs?.volumes ?? []).filter((v) => gigs(v.size)));
  /** The cell writes room as 10Gi. */
  const gigs = (s?: string) => { const m = /^(\d+(?:\.\d+)?)([MGT])i$/.exec(s ?? ""); return m ? Number(m[1]) * { M: 1 / 1024, G: 1, T: 1024 }[m[2] as "M" | "G" | "T"] : 0; };
  const says = (n: number) => (n >= 1024 ? `${n / 1024} TB` : n < 1 ? `${Math.round(n * 1024)} MB` : `${n} GB`);
  const steps = [1, 2, 5, 10, 20, 30, 50, 100, 200, 500, 1024, 2048];
  const rooms = (now: number) => [{ value: String(now), label: says(now) }, ...steps.filter((s) => s > now).slice(0, 5).map((s) => ({ value: String(s), label: says(s) }))];
  function grow(at: HTMLElement, what: string, to: number, needs: object) {
    ask(at, { title: `Give ${what} ${says(to)}?`, text: "Room only grows: it cannot be made smaller again.", yes: "Give it", does: () => carry(() => send("patch", "/v0/apps/{name}", { at: { name: a.name }, body: { patch: { needs }, reason: `more room for ${what}: ${says(to)}, from the console` } })) });
  }
  const copies = { Off: "One machine holds it", Copying: "Being copied to a second machine", On: "Two machines hold it", Waiting: "Waits for a second machine that has room" };
</script>

{#snippet roomy(label: string, what: string, now: number, needs: (to: string) => object)}
  {#if may}
    <Fact {label}>{#snippet control()}<Pick {label} value={String(now)} options={rooms(now)} onpick={(to, at) => grow(at, what, Number(to), needs(`${to}Gi`))} />{/snippet}</Fact>
  {:else}
    <Fact {label} text={says(now)} />
  {/if}
{/snippet}

<There of={[storage, databases]}>
  <Halves>
    {#if t && storage.value?.measured}
      <Fact label="All" text={size(t.files + t.database)} />
      <Fact label="Files" text={size(t.files)} />
      <Fact label="Database" text={t.database ? size(t.database) : d?.size ? size(d.size) : d ? "Not measured" : "None"} />
    {:else}
      <Fact label="All" text={a.data ? "Not measured yet" : "It keeps nothing"} />
    {/if}
    {#if a.data}
      <Fact label="Lies on" text={beside(a.data.machines?.join(" and "), copies[a.data.secondCopy])} />
      {#if may && a.data.volumes}
        <Fact label="On two machines">{#snippet control()}<Flip label="Keep it on two machines" on={spec.secondCopy === true} onflip={(on) => patch(a, { secondCopy: on }, on ? "second copy of the data turned on in the console" : "second copy of the data turned off in the console")} />{/snippet}</Fact>
      {/if}
    {/if}
    {#snippet more()}
      {#if volumes.length}
        <Part title="Room it has">
          {#each volumes as v (v.name)}
            {@render roomy(volumes.length > 1 ? v.name : "For files", `the files of ${name}`, gigs(v.size), (to) => ({ volumes: (spec.needs?.volumes ?? []).map((x) => (x.name === v.name ? { ...x, size: to } : x)) }))}
          {/each}
          {#if gigs(spec.needs?.database?.size)}{@render roomy("For its database", `the database of ${name}`, gigs(spec.needs!.database!.size), (to) => ({ database: { size: to } }))}{/if}
        </Part>
      {/if}
      {#if d}
        <Part title="Its database">
          <Fact label="Kind" text={engines[d.engine]} />
          <Fact label="Size" text={d.size === null ? "Not measured" : size(d.size)} />
          <Fact label="Growth" text={grew(d)} />
          {#each d.restore as r}
            <Fact label="Goes back to" text={`Any moment from ${stamp(r.from)} until ${r.now ? "now" : stamp(r.to)}`} />
          {:else}
            <Fact label="Goes back to" text="Its last backup" />
          {/each}
        </Part>
      {/if}
    {/snippet}
  </Halves>
</There>
