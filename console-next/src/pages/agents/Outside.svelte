<script lang="ts">
  // One agent of another company, or one system whose tools the agents use.
  import type { Agent } from "$lib/agents";
  import { everyOr, named } from "$lib/agents";
  import { make } from "$lib/api/write";
  import { when } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Raw from "../../parts/Raw.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Word from "../../parts/Word.svelte";
  import { save, type Outside, type What } from "./outside";
  import Tools from "./Tools.svelte";

  let { of, what, agents, sets }: { of: Outside; what: What; agents: Agent[]; sets: boolean } = $props();
  const set = (to: Partial<Outside>) => make(() => save(what, { ...of, ...to }));
  const all = $derived([...new Set([...agents.map((a) => a.name), ...of.agents.filter((n) => n !== "*")])]);
  const failed = $derived(of.lastCall && !of.lastCall.ok);
</script>

{#if failed}<Notice title="It did not answer the last time" text="Look whether its address and its token are still right." bad><Raw text={of.lastCall?.error} /></Notice>{/if}
<Fact label="State" text={failed ? "Did not answer" : "Connected"} />
<Fact label="What it does">{#snippet control()}{#if sets}<Word label="What it does" value={of.description} placeholder="In a few words, so the agents know" most={500} onkeep={(description) => set({ description })} />{:else}<span class="py-1.5">{of.description || "Not said"}</span>{/if}{/snippet}</Fact>
<Fact label="Used by">{#snippet control()}{#if sets}<Ticks label="Used by" says={everyOr(of.agents)} parts={[[{ value: "*", label: "Every agent" }], all.map((n) => ({ value: n, label: named(n) }))]} picked={of.agents} onset={(to) => set({ agents: to.includes("*") ? ["*"] : to })} />{:else}<span class="py-1.5">{everyOr(of.agents)}</span>{/if}{/snippet}</Fact>
<Fact label="Last used" text={when(of.lastCall?.at)} />
<Fact label="Address" text={of.url} />
<Fact label="Token" text={of.credential ? "Goes along with each call" : "None"} />
{#if what === "tools"}<Tools {of} {sets} pick={(readOnly) => set({ readOnly })} />{/if}
