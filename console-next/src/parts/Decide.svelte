<script lang="ts">
  // A change that waits for a yes: why it asks, and the two answers. One that takes
  // data with it, or may do harm, is asked once more with what it means.
  import { read } from "$lib/api/read.svelte";
  import { approve, carry, make, send } from "$lib/api/write";
  import type { Change } from "$lib/say";
  import { upper } from "$lib/words";
  import { ask } from "../shell/asked.svelte";
  import Go from "./Go.svelte";
  import Notice from "./Notice.svelte";
  let { c, title }: { c: Change; title: string } = $props();
  const me = read("/v0/whoami");
  const yes = (at: HTMLElement) =>
    c.risk === "high"
      ? ask(at, { title: `${title}?`, text: c.deleteData ? "Its data goes for good. That cannot be undone." : "This one can do harm, so look at what it does first. It is backed up before, where there is data.", yes: "Yes, do it", bad: true, does: () => carry(() => approve(c)) })
      : make(() => approve(c));
  const no = () => make(() => send("post", "/v0/changes/{name}/reject", { at: { name: c.name }, body: {} }));
</script>

{#if c.phase === "WaitingForApproval"}
  <Notice title={c.mayDecide ? "It waits for your yes" : "It waits for somebody else"} text={c.whyYou ? `${upper(c.whyYou)}.` : c.mayDecide || !me.value ? undefined : "Someone who runs the platform decides it."}>
    {#if c.mayDecide}
      <Go does={yes}>Yes, do it</Go>
      <Go variant="outline" does={no}>No</Go>
    {/if}
  </Notice>
{/if}
