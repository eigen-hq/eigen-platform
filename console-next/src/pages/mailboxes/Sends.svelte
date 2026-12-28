<script lang="ts">
  // What an address sends: today, and at most.
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { limitOf, todayOf, type Box } from "$lib/mail";
  import { admin } from "$lib/rights";
  import { many } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import { ask } from "../../shell/asked.svelte";

  let { b }: { b: Box } = $props();
  const me = read("/v0/whoami"), senders = read("/v0/mail/senders");
  const s = $derived(senders.value);
  const own = $derived(limitOf(s, b.address)), today = $derived(todayOf(s, b.address));
  const sets = $derived(admin(me.value));
  const number = (n?: number) => (n ?? 0).toLocaleString("en");
  let most = $state("");
  const n = $derived(Number(most.replace(/\D/g, "")));
  const limit = (day: number) => send("put", "/v0/mail/sender-limits", { body: { address: b.address, day, hour: day && Math.max(s?.hour ?? 100, Math.ceil(day / 4)) } });
  function pick(to: string, el: HTMLElement) {
    if (to === "usual") return make(() => limit(0));
    most = own ? String(own.day) : "";
    ask(el, { title: "How many people get its mail on one day?", text: "For a newsletter, say how many read it. What is above that waits and goes out the next day.", yes: "Set it", fields, ready: () => n > 0, does: () => carry(() => limit(n)) });
  }
</script>

{#snippet fields()}<Input aria-label="People a day" inputmode="numeric" placeholder="3000" bind:value={most} maxlength={9} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}

{#if s}
  <Fact label="Sent today" text="{many(today?.sent ?? 0, 'mail')}{today?.usual ? `, usually ${number(today.usual)}` : ''}{today?.bounced ? `, ${number(today.bounced)} came back` : ''}" />
  {#if s.day}
    {#if sets}
      <Fact label="At most">{#snippet control()}<Pick label="At most" value={own ? "own" : "usual"} says="{number(own?.day ?? s.day)} a day" options={[{ value: "usual", label: `${number(s.day)} a day`, hint: "As everyone here." }, { value: "own", label: own ? `${number(own.day)} a day` : "More, for this address", hint: "For a newsletter, for example." }]} onpick={pick} />{/snippet}</Fact>
    {:else}
      <Fact label="At most" text="{number(own?.day ?? s.day)} a day" />
    {/if}
  {/if}
{/if}
