<script lang="ts">
  // What one does with a backup: keep it for good, or take its app back to it.
  import BackIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import KeepIcon from "phosphor-svelte/lib/PushPinIcon";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { carry, make, said, send } from "$lib/api/write";
  import { many, stamp } from "$lib/words";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";

  let { b, name }: { b: components["schemas"]["Backup"]; /** Its app's. */ name: string } = $props();
  const kept = read("/v0/backup-settings");
  const keep = () => make(() => send("put", "/v0/backups/{name}/keep", { at: { name: b.name } }));
  const release = (at: HTMLElement) =>
    ask(at, { title: "Not keep it for good any more?", text: `It goes with the others once it is older than ${many(kept.value?.retentionDays ?? 30, "day")}.`, yes: "Let it go", does: () => carry(() => send("delete", "/v0/backups/{name}/keep", { at: { name: b.name } })) });
  const back = (at: HTMLElement) =>
    ask(at, {
      title: `Take ${name} back to ${stamp(b.completedAt)}?`,
      text: "What people did in it since then is gone from the app. It is backed up first, so you can come back to today.",
      yes: "Take it back",
      bad: true,
      does: () => carry(() => said(send("post", "/v0/apps/{name}/restore", { at: { name: b.app }, body: { backup: b.name, reason: `back to ${stamp(b.completedAt)}, from the console` } }))),
    });
</script>

<Tool label={b.keep ? "Kept for good. Let it go" : "Keep for good"} icon={KeepIcon} on={!!b.keep} does={(at) => (b.keep ? release(at) : keep())} />
<Tool label="Take the app back to this" icon={BackIcon} does={back} />
