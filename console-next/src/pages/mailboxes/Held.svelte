<script lang="ts">
  // The platform stopped what an address sends: why, and what one does about it.
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { heldOf, type Box } from "$lib/mail";
  import { admin } from "$lib/rights";
  import { when } from "$lib/words";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import { ask } from "../../shell/asked.svelte";

  let { b }: { b: Box } = $props();
  const me = read("/v0/whoami"), senders = read("/v0/mail/senders");
  const held = $derived(heldOf(senders.value, b.address));
  const sets = $derived(admin(me.value));
  const release = () => make(() => send("post", "/v0/mail/senders/{address}/release", { at: { address: b.address } }));
  const lock = (el: HTMLElement) =>
    ask(el, { title: `Lock ${b.name} out?`, text: "They can sign in nowhere until you unlock them, and the mail that waits is deleted. Mail to them still arrives. The right step when someone else got hold of their password.", yes: "Lock", bad: true, does: () => carry(() => send("post", "/v0/mail/senders/{address}/lock", { at: { address: b.address } })) });
</script>

{#if held}
  <Notice title="Its mail waits" text="{held.why ?? 'It sent far more than usual'}{held.at ? `, ${when(held.at)}` : ''}. Nothing is lost: what waits goes out once {sets ? 'you let' : 'an admin lets'} it.">
    {#if sets}<Go does={release}>Let it send</Go>{#if b.own?.person === "active"}<Go variant="secondary" does={lock}>Lock {b.name} out</Go>{/if}{/if}
  </Notice>
{/if}
