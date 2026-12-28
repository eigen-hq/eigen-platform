<script lang="ts">
  // The backups of all mailboxes: each night they can go back to, right there.
  import BackIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { carry, said, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { stamp } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Raw from "../../parts/Raw.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { ask } from "../../shell/asked.svelte";

  type Copies = components["schemas"]["MailBackup"];
  let { m, late }: { m: Copies; /** The last night's did not come through. */ late: boolean } = $props();
  const me = read("/v0/whoami");
  const back = (at: HTMLElement, c: Copies["copies"][number]) =>
    ask(at, {
      title: `Take all mail back to ${stamp(c.taken)}?`,
      text: "Every mailbox becomes what it was then. Mail that came or was sent since is gone for good. Nobody gets at their mail for a few minutes meanwhile.",
      yes: "Take all mail back",
      bad: true,
      does: () => carry(() => said(send("post", "/v0/mail/restore", { body: { copy: c.name, reason: "all mail taken back from the console" } }))),
    });
</script>

{#if late}<Notice title="Last night's backup did not work" text="The ones before are safe. The platform tries again tonight." bad />{/if}
<Fact label="Newest" text={stamp(m.at) || "None yet"} />
<Fact label="Holds" text="Every mailbox, with all its mail" />
{#if m.copies.length}
  <Part title="Goes back to" count={m.copies.length}>
    {#each m.copies as c (c.name)}
      <Line text={stamp(c.taken)}>{#snippet tools()}{#if admin(me.value)}<Tool label="Take all mail back to this" icon={BackIcon} does={(at) => back(at, c)} />{/if}{/snippet}</Line>
    {/each}
  </Part>
{/if}
<Raw text={m.error} />
