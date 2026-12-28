<script lang="ts">
  // The backups of one app: how safe it is, and each day it can go back to, to
  // keep for good or to go back to right there.
  import KeepIcon from "phosphor-svelte/lib/PushPinIcon";
  import BackIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import type { components } from "$lib/api/schema";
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
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { backsUp, backUp } from "./deeds";

  type Backup = components["schemas"]["Backup"];
  let { a, name }: { a: App; name: string } = $props();
  const me = read("/v0/whoami"), backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), kept = read("/v0/backup-settings");
  const all = $derived((backups.value ?? []).filter((b) => b.app === a.name).sort((x, y) => y.createdAt.localeCompare(x.createdAt)));
  const done = $derived(all.filter((b) => b.phase === "Completed"));
  const under = $derived(all.some((b) => b.phase === "Running" || b.phase === "Pending" || b.phase === ""));
  const gap = $derived(gaps.value?.find((g) => g.app === a.name));
  const may = $derived(admin(me.value) && !a.owner);

  const keep = (b: Backup) => make(() => send("put", "/v0/backups/{name}/keep", { at: { name: b.name } }));
  const release = (at: HTMLElement, b: Backup) =>
    ask(at, { title: "Not keep it for good any more?", text: `It goes with the others once it is older than ${many(kept.value?.retentionDays ?? 30, "day")}.`, yes: "Let it go", does: () => carry(() => send("delete", "/v0/backups/{name}/keep", { at: { name: b.name } })) });
  const back = (at: HTMLElement, b: Backup) =>
    ask(at, {
      title: `Take ${name} back to ${stamp(b.completedAt)}?`,
      text: "What people did in it since then is gone from the app. It is backed up first, so you can come back to today.",
      yes: "Take it back",
      bad: true,
      does: () => carry(() => send("post", "/v0/apps/{name}/restore", { at: { name: a.name }, body: { backup: b.name, reason: `back to ${stamp(b.completedAt)}, from the console` } })),
    });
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
                  <Tool label={b.keep ? "Kept for good. Let it go" : "Keep for good"} icon={KeepIcon} on={!!b.keep} does={(at) => (b.keep ? release(at, b) : keep(b))} />
                  <Tool label="Take the app back to this" icon={BackIcon} does={(at) => back(at, b)} />
                {/if}
              {/snippet}
            </Line>
          {/each}
        </Part>
      {/if}
    {/snippet}
  </Halves>
</There>
