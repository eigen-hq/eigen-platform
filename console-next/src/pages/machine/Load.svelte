<script lang="ts">
  // How full these machines are: together, and where there are several, each by what
  // it has least left of.
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { many, ram, size } from "$lib/words";
  import { opened } from "../../shell/router.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Line from "../../parts/Line.svelte";
  import Meter from "../../parts/Meter.svelte";
  import Part from "../../parts/Part.svelte";
  import { stands, type Machine } from "./machines";

  let { of }: { of: Machine[] } = $props();
  const USED = { cpu: "cpuUsed", memory: "memoryUsed", disk: "diskUsed" } as const;
  type What = keyof typeof USED;
  const LABELS = { cpu: "Processor", memory: "Memory", disk: "Disk" };
  /** One that is away does not say how full it is, and counts for nothing. */
  const full = (what: What) => {
    const on = of.filter((n) => n[USED[what]] !== undefined), sum = (from: Machine[], key: What | (typeof USED)[What]) => from.reduce((s, n) => s + (n[key] ?? 0), 0);
    const all = sum(on.length ? on : of, what), used = on.length ? sum(on, USED[what]) : undefined;
    const say = what === "memory" ? ram : size;
    return { what, of: used === undefined ? undefined : used / all, says: what === "cpu" ? many(all, "core") : used === undefined ? say(all) : `${say(used)} of ${say(all)}` };
  };
  const together = $derived((["cpu", "memory", "disk"] as const).map(full));
  const each = $derived(
    of
      .map((n) => {
        const most = (["cpu", "memory", "disk"] as const).map((what) => ({ what, share: (n[USED[what]] ?? -1) / n[what] })).sort((a, b) => b.share - a.share)[0]!;
        return { n, share: most.share, says: most.share < 0 ? "Not measured" : `${Math.round(most.share * 100)} % ${{ cpu: "processor", memory: "memory", disk: "disk" }[most.what]}` };
      })
      .sort((a, b) => b.share - a.share),
  );
</script>

{#snippet meters()}
  {#each together as f (f.what)}
    <Fact label={LABELS[f.what]}>
      <span class="flex h-5 items-center"><Meter of={f.of} label={LABELS[f.what]} /></span>
      <span class="text-muted-foreground">{f.says}</span>
    </Fact>
  {/each}
{/snippet}

{#if of.length === 1}
  <Halves>{@render meters()}</Halves>
{:else}
  <Halves>
    <Part title="All together">{@render meters()}</Part>
    {#snippet more()}
      <Part title="Each machine">
        {#each each as { n, says } (n.name)}
          <Line text={n.name} stands={stands(n)} more={says} href={opened(n.name)}>{#snippet mark()}<MachineIcon class="size-5" />{/snippet}</Line>
        {/each}
      </Part>
    {/snippet}
  </Halves>
{/if}
