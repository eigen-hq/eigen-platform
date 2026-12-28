<script lang="ts">
  // The backups of one app: how safe it is, and each day it can go back to, to
  // keep for good or to go back to right there.
  import { read } from "$lib/api/read.svelte";
  import { admin } from "$lib/rights";
  import { holdsWord, ofBackup, type App } from "$lib/say";
  import { beside, many, stamp, upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Line from "../../parts/Line.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import There from "../../parts/There.svelte";
  import BackupTools from "./BackupTools.svelte";
  import { backsUp, backUp } from "./deeds";

  let { a, name }: { a: App; name: string } = $props();
  const me = read("/v0/whoami"), backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), kept = read("/v0/backup-settings");
  const all = $derived((backups.value ?? []).filter((b) => b.app === a.name).sort((x, y) => y.createdAt.localeCompare(x.createdAt)));
  const done = $derived(all.filter((b) => b.phase === "Completed"));
  const under = $derived(all.some((b) => b.phase === "Running" || b.phase === "Pending" || b.phase === ""));
  const gap = $derived(gaps.value?.find((g) => g.app === a.name));
  const may = $derived(admin(me.value) && !a.owner);
</script>

<There of={[backups, gaps, kept]}>
  <Halves>
    {#if gap?.message}<Notice text={gap.message} bad={gap.state === "none" || gap.state === "failed"} />{/if}
    <Fact label="Newest" text={under ? "Being made now" : stamp(done[0]?.completedAt) || "None yet"} />
    <Fact label="Holds" text={upper(done[0]?.holds?.map((h) => holdsWord[h]).join(", ") ?? "")} />
    <Fact label="Restore tested" text={a.restoreTest ? beside(stamp(a.restoreTest.at), !a.restoreTest.passed && "Did not work") : undefined} />
    <Fact label="Kept for" text={kept.value && many(kept.value.retentionDays, "day")} />
    {#if may && backsUp(a)}<div class="px-1 pt-2"><Go variant="outline" disabled={under} does={() => backUp(a)}>Back up now</Go></div>{/if}
    {#snippet more()}
      {#if done.length}
        <Part title="Goes back to" count={done.length}>
          {#each done as b (b.name)}
            <Line text={stamp(b.completedAt)} more={ofBackup(b)}>
              {#snippet tools()}
                {#if may}
                  <BackupTools {b} {name} />
                {/if}
              {/snippet}
            </Line>
          {/each}
        </Part>
      {/if}
    {/snippet}
  </Halves>
</There>
