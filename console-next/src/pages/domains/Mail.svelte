<script lang="ts">
  // A domain mail could come from: what is still missing for it, whom the move would
  // touch, and the move itself.
  import DoneIcon from "phosphor-svelte/lib/CheckCircleIcon";
  import MailIcon from "phosphor-svelte/lib/EnvelopeSimpleIcon";
  import WaitIcon from "phosphor-svelte/lib/CircleDashedIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { carry, Refused, send, why } from "$lib/api/write";
  import { domainKey } from "$lib/domains";
  import { admin } from "$lib/rights";
  import { listed } from "$lib/words";
  import Copied from "../../parts/Copied.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { go, opened } from "../../shell/router.svelte";

  type Server = components["schemas"]["MailServer"];
  let { name }: { name: string } = $props();
  const me = read("/v0/whoami"), mail = read("/v0/mail");
  let it = $state.raw<Server>(), failed = $state.raw<Refused>();
  async function look() {
    const of = name;
    try {
      const got = await send("get", "/v0/mail/domain", { query: { name: of } });
      if (of === name) [it, failed] = [got, undefined];
    } catch (e) {
      if (!(e instanceof Refused)) throw e;
      if (of === name) failed = e;
    }
  }
  $effect(() => {
    void mail.value;
    void look();
  });
  const now = $derived(mail.value?.ownServer?.domain ?? "");
  const taken = $derived(it?.taken ?? []), missing = $derived(it?.missing ?? []);
  const back = $derived(name === it?.cellDomain);
  // What decides whether it may move comes first, where mail arrives last.
  const records = $derived([...(it?.records ?? [])].sort((a, b) => Number(a.type === "MX") - Number(b.type === "MX")));
  const open = $derived(records.filter((r) => !r.set));
  const says: Record<string, string> = { "v=DKIM1": "Proves that mail from it is yours", "v=spf1": "Names who may send for it", "v=DMARC1": "Says what happens to forged mail" };
  const forWhat = (r: Server["records"][number]) => says[Object.keys(says).find((k) => r.value.startsWith(k)) ?? ""] ?? (r.type === "MX" ? "Brings mail for it here, set it last" : r.type === "PTR" ? "Names the mail server by its number, set where the machine is hosted" : "Where the mail server is");
  const move = (el: HTMLElement) =>
    ask(el, {
      title: `Move all mail to @${name}?`,
      text: `Every mailbox gets its address there, and phones and mail programs sign in with the new one. Mail to @${now} is no longer taken.${missing.length ? ` Mail to ${listed(missing)} comes back to the sender until they have a mailbox.` : ""}`,
      yes: "Move it",
      does: async () => (await carry(() => send("put", "/v0/mail/domain", { body: { domain: back ? "" : name } })), go(opened(domainKey(name)))),
    });
</script>

<Panel title="Mail from {name}">
  {#snippet mark()}<MailIcon class="size-5" />{/snippet}
  {#if failed}
    <Notice title={failed.failure.error} text={why(failed)}><Go variant="secondary" does={look}>Look again</Go></Notice>
  {:else if it}
    {#if !it.proven}
      <Notice title="It is not shown to be yours yet" text="Set the records below where the domain is kept. The first that counts is the one that proves mail from it is yours. It can take an hour until they are seen."><Go does={look}>Look again</Go></Notice>
    {:else if taken.length}
      <Notice title="Mail would land with the wrong person" text="{listed(taken)} would belong to someone else's mailbox here. Give them another address first, under People."><Go does={look}>Look again</Go></Notice>
    {:else if name !== now}
      <Notice title={open.length && !back ? "It is yours, but not all records are set" : "It is ready"} text={open.length && !back ? "Mail can move now. Until the rest is set, some of it may not arrive." : "Mail can move there now."}>{#if admin(me.value)}<Go does={move}>Move mail here</Go>{/if}{#if open.length && !back}<Go variant="secondary" does={look}>Look again</Go>{/if}</Notice>
    {/if}
    <Fact label="Mail now" text="@{now}" />
    <Fact label="Then" text="@{name}" />
    {#if missing.length}<Fact label="Have no mailbox" text={missing.join(", ")} />{/if}
    {#if records.length}
      <Part title="Its records" count={records.length}>
        {#each records as r (r.type + r.name + r.value)}
          <div class="flex gap-3 px-1">
            <span class="flex h-8 w-6 shrink-0 items-center justify-center">{#if r.set}<DoneIcon class="size-5 text-muted-foreground" />{:else}<WaitIcon class="size-5 text-amber-500" />{/if}</span>
            <div class="flex min-w-0 flex-1 flex-col gap-1 py-1.5">
              <p>{forWhat(r)}</p>
              {#if !r.set}<p class="text-xs text-muted-foreground">{r.type} | {r.name}</p><Copied label="Copy what it holds" text={r.value} />{/if}
            </div>
            <span class="shrink-0 py-1.5 text-xs leading-5 text-muted-foreground">{r.set ? "Set" : "Missing"}</span>
          </div>
        {/each}
      </Part>
    {/if}
  {/if}
</Panel>
