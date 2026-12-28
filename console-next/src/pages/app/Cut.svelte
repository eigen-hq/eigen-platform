<script lang="ts">
  // An app the platform took off the network, for a package known to do harm or for
  // what it was seen doing: why, and the way back.
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, said, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { plain, type App } from "$lib/say";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import { ask } from "../../shell/asked.svelte";

  let { a, title }: { a: App; title: string } = $props();
  const me = read("/v0/whoami"), malware = read("/v0/malware"), alerts = read("/v0/alerts");
  /** What nobody has called a false alarm yet. */
  const finds = $derived((malware.value?.apps.find((x) => x.app === a.name)?.malware?.found ?? []).filter((f) => !f.accepted));
  const seen = $derived(alerts.value?.alerts.find((x) => x.app === a.name && x.state === "cut"));
  const why = $derived(finds.length ? finds.map((f) => f.does).join(" ") : seen ? plain(`${seen.text.did} ${seen.text.why}`) : undefined);

  let reason = $state("");
  const back = (at: HTMLElement) => {
    reason = "";
    ask(at, {
      title: `Connect ${title} again?`,
      text: "People can open it again, and it reaches what it may read. Do it only if you are sure that this was a false alarm, or that what did harm is out of it.",
      yes: "Connect it again",
      bad: true,
      ...(finds.length && { fields: because, ready: () => !!reason.trim() }),
      does: () => carry(() => said(send("post", "/v0/apps/{name}/reconnect", { at: { name: a.name }, body: finds.length ? { reason: reason.trim(), accepts: finds.map((f) => f.key) } : {} }))),
    });
  };
</script>

{#snippet because()}
  <Fact label="Why it is safe">{#snippet control()}<Input aria-label="Why it is safe" bind:value={reason} maxlength={900} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>
{/snippet}

<Notice title="It is disconnected" text="Nobody can open it, and it reaches nothing. Its data stays." bad>
  {#if admin(me.value)}<Go variant="outline" does={back}>Connect it again</Go>{/if}
</Notice>
<Fact label="Why" text={why} />
