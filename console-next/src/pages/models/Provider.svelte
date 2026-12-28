<script lang="ts">
  // A provider whose models answer: which of them thinks, which does the quick work,
  // and whose turn it is.
  import { read } from "$lib/api/read.svelte";
  import { make, send } from "$lib/api/write";
  import { costs, providerName, route, serviceOf, type Models, type Provider } from "$lib/models";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Word from "../../parts/Word.svelte";
  import Turn from "./Turn.svelte";

  let { p, models, sets, newKey }: { p: Provider; models: Models; sets: boolean; newKey: (at: HTMLElement) => void } = $props();
  const offers = read("/v0/models/offered");
  const has = $derived((offers.value?.find((o) => o.name === p.name)?.models ?? []).filter((m) => m.kind === "chat" || !m.kind).sort((a, b) => a.name.localeCompare(b.name)));
  const suggested = $derived.by(() => {
    const o = offers.value?.find((x) => x.name === p.name);
    return !p.fast && o?.usual === p.model && o.fast !== p.model ? o.fast : undefined;
  });
  const options = (now: string): { value: string; label: string; hint?: string }[] => [...(now && !has.some((m) => m.name === now) ? [{ value: now, label: now }] : []), ...has.map((m) => ({ value: m.name, label: m.name, hint: costs(m) }))];
  const set = (to: { model?: string; fast?: string }) => {
    const { model, fast } = { model: p.model, fast: p.fast, ...to };
    return make(() => send("put", "/v0/models", { body: { name: p.name, provider: p.provider, baseUrl: p.baseUrl, model, fast: fast && fast !== model ? fast : undefined } }));
  };
  const at = $derived(serviceOf(p));
</script>

{#if p.refused}
  <Notice title={p.refused.detail} text={p.refused.next} bad>
    {#if sets && p.refused.reason === "refused"}<Go does={newKey}>Enter a new key</Go>{/if}
  </Notice>
{/if}
<Fact label="Thinks with">{#snippet control()}{#if has.length || !sets}<Pick label="Thinks with" off={!sets} value={p.model} options={options(p.model)} onpick={(model) => set({ model })} />{:else}<Word label="Thinks with" value={p.model} most={128} onkeep={(model) => (model ? set({ model }) : Promise.resolve(false))} />{/if}{/snippet}</Fact>
<Fact label="Quick work">{#snippet control()}{#if has.length || !sets}<Pick label="Quick work" off={!sets} value={p.fast ?? ""} options={[{ value: "", label: "The same one" }, ...options(p.fast ?? "").filter((o) => o.value !== p.model).map((o) => (o.value === suggested ? { ...o, hint: `Suggested. ${o.hint ?? ""}` } : o))]} onpick={(fast) => set({ fast })} />{:else}<Word label="Quick work" value={p.fast ?? ""} placeholder="The same one" most={128} onkeep={(fast) => set({ fast })} />{/if}{/snippet}</Fact>
<Turn name={p.name} {models} {sets} />
<Fact label="From" text={at?.title ?? providerName(p)} />
<Fact label="Address" text={p.baseUrl} />
{#if suggested && sets}
  <Notice title="{suggested} would do the quick work for less" text={costs(has.find((m) => m.name === suggested))}><Go does={() => set({ fast: suggested })}>Use it</Go></Notice>
{/if}
