<script lang="ts">
  // One record a domain needs: what it is for, what is there, and setting it.
  import RecordIcon from "phosphor-svelte/lib/ListBulletsIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { domainKey, stands, type Rec } from "$lib/domains";
  import { admin } from "$lib/rights";
  import { upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import Stand from "../../parts/Stand.svelte";
  import Tool from "../../parts/Tool.svelte";
  import DomainIcon from "phosphor-svelte/lib/GlobeIcon";
  import { ask } from "../../shell/asked.svelte";
  import { opened } from "../../shell/router.svelte";

  let { r }: { r: Rec } = $props();
  const me = read("/v0/whoami");
  const sets = $derived(admin(me.value));
  const set = () => send("post", "/v0/dns/records", { body: { records: [{ type: r.type, name: r.name }] } });
  // Setting it over someone else's can move mail or a website: asked with what goes.
  const replace = (el: HTMLElement) =>
    ask(el, {
      title: `Replace what ${r.name} holds?`,
      text: r.type === "MX" ? "Mail for this domain then arrives here and no longer where it does now." : r.value.startsWith("v=spf1") ? "Who may send for this domain now still may. This platform's mail server is added." : "Whatever is reached under this name now is then no longer reached.",
      yes: "Replace it",
      does: () => carry(set),
    });
</script>

{#snippet code(text: string)}<p class="px-1 py-1.5 font-mono text-xs leading-5 break-all">{text}</p>{/snippet}

<Panel title={upper(r.for)}>
  {#snippet mark()}<RecordIcon class="size-5" />{/snippet}
  {#if r.state === "add"}
    <Notice title="It is missing" text={r.zone ? (sets ? "The platform can set it for you." : "An admin can have the platform set it.") : "Set it where the domain is kept."}>{#if sets && r.zone}<Go does={() => make(set)}>Set it</Go>{/if}</Notice>
  {:else if r.state === "change"}
    <Notice title="Something else is there" text="Someone set it for another purpose, so it is replaced only when {sets ? 'you say' : 'an admin says'} so.">{#if sets && r.zone}<Go does={replace}>Replace it</Go>{/if}</Notice>
  {:else if r.state === "hand"}
    <Notice title={sets ? "Only you can set it" : "It is set by hand"} text={r.type === "PTR" ? "The company that hosts the machine sets it: send them the name and what it should hold." : "Set it where the domain is kept, or connect the domain and the platform does it."} />
  {:else if r.state === "unknown"}
    <Notice title="Nobody answered" text="The server that keeps this domain did not answer just now. The platform looks again by itself." />
  {/if}
  <Fact label="State"><Stand {...stands[r.state]} /></Fact>
  <Fact label="Name" text={r.name} />
  <Fact label="Type" text={r.type} />
  <Fact label="Kept by" text={r.managed ? "The platform keeps it right" : r.state === "set" ? "Set by hand" : undefined} />
  <Part title={r.state === "set" ? "What it holds" : "What it should hold"}>{@render code(r.value)}</Part>
  {#if r.now?.length}<Part title="What it holds now">{#each r.now as n (n)}{@render code(n)}{/each}</Part>{/if}
  {#if r.zone}<Part title="Domain"><Line text={r.zone} href={opened(domainKey(r.zone))}>{#snippet mark()}<DomainIcon class="size-5" />{/snippet}</Line></Part>{/if}
  {#snippet foot()}<Tool label="Copy what it should hold" copies={r.value} />{/snippet}
</Panel>
