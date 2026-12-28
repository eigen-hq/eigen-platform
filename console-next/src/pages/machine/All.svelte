<script lang="ts">
  // All machines together: whether there is room enough, also when one fails, how full
  // they are, and what takes the room.
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import { appAt, appTitle } from "$lib/say";
  import { many, ram, size, upper } from "$lib/words";
  import { opened } from "../../shell/router.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import Meter from "../../parts/Meter.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Sheet from "../../parts/Sheet.svelte";
  import { stands, type Machine } from "./machines";

  const nodes = read("/v0/nodes"), apps = read("/v0/apps"), storage = read("/v0/storage"), room = read("/v0/capacity");
  const all = $derived(nodes.value ?? []);
  const places = $derived([...new Set(all.flatMap((n) => (n.site ? [upper(n.site)] : [])))].sort());
  const sum = (of: (n: Machine) => number | undefined, from: Machine[]) => from.reduce((s, n) => s + (of(n) ?? 0), 0);
  /** Those that say how full they are; one that is away holds nothing now. */
  const on = $derived(all.filter((n) => n.cpuUsed !== undefined || n.memoryUsed !== undefined));
  const full = $derived(
    on.length
      ? [
          { label: "Processor", of: sum((n) => n.cpuUsed, on) / sum((n) => n.cpu, on), says: many(sum((n) => n.cpu, on), "core") },
          { label: "Memory", of: sum((n) => n.memoryUsed, on) / sum((n) => n.memory, on), says: `${ram(sum((n) => n.memoryUsed, on))} of ${ram(sum((n) => n.memory, on))}` },
          { label: "Disk", of: sum((n) => n.diskUsed, on) / sum((n) => n.disk, on), says: `${size(sum((n) => n.diskUsed, on))} of ${size(sum((n) => n.disk, on))}` },
        ]
      : [],
  );
  const spare = $derived(room.value?.spare);
  const lacks = $derived(spare?.apps?.length ? { title: `If ${spare.machine} fails, not everything fits on the others`, text: `${spare.apps.map((a) => appTitle(apps.value, a)).join(" and ")} would stand still till it is back.` } : { title: "The machines get too full", text: "Apps become slow, and new ones may not start." });
  const add = $derived(room.value?.add);
  const least = $derived([add?.memory && `${ram(add.memory)} of memory`, add?.disk && `${size(add.disk)} of disk`, add?.cpu && many(add.cpu, "core")].filter(Boolean).join(" and "));
  const biggest = $derived(storage.value?.measured ? storage.value.apps.map((a) => ({ app: a.app, bytes: a.files + a.database })).sort((a, b) => b.bytes - a.bytes).slice(0, 8) : []);
</script>

<Sheet of="overview" title="Machines" here="Overview">
  {#snippet mark()}<MachineIcon />{/snippet}
  {#snippet children()}
    <Halves>
      {#if room.value && !room.value.enough}<Notice title={lacks.title} text="{lacks.text}{least ? ` Another machine with at least ${least} solves it.` : ''}" />{/if}
      <Fact label="Machines" text={`${all.length}`} />
      <Fact label="Places" text={places.join(", ")} />
      <Fact label="Apps" text={`${new Set(all.flatMap((n) => n.apps)).size}`} />
      {#if room.value?.enough}<Fact label="Room" text="Enough, also when one machine fails" />{/if}
      <Part title="Each machine">
        {#each all as n (n.name)}
          <Line text={n.name} stands={stands(n)} more={n.site && upper(n.site)} href={opened(n.name)}>{#snippet mark()}<MachineIcon class="size-5" />{/snippet}</Line>
        {/each}
      </Part>
      {#snippet more()}
        <Part title="How full they are together">
          {#each full as f (f.label)}
            <Fact label={f.label}>
              <span class="flex h-5 items-center"><Meter of={f.of} label={f.label} /></span>
              <span class="text-muted-foreground">{f.says}</span>
            </Fact>
          {:else}<p class="px-1 py-1.5 text-muted-foreground">Not measured yet.</p>{/each}
        </Part>
        {#if biggest.length}
          <Part title="What takes the most room">
            {#each biggest as b (b.app)}<Line text={appTitle(apps.value, b.app)} more={size(b.bytes)} href={appAt(apps.value, b.app)}>{#snippet mark()}<Logo names={[b.app]} title={appTitle(apps.value, b.app)} />{/snippet}</Line>{/each}
          </Part>
        {/if}
      {/snippet}
    </Halves>
  {/snippet}
</Sheet>
