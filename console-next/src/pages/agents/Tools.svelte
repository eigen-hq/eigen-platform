<script lang="ts">
  // What a connected system can do, and which of it the agents may use by themselves.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import OffIcon from "phosphor-svelte/lib/XIcon";
  import { Refused, send } from "$lib/api/write";
  import Notice from "../../parts/Notice.svelte";
  import Line from "../../parts/Line.svelte";
  import Part from "../../parts/Part.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import type { Outside } from "./outside";
  type Offered = { name: string; description?: string; annotations?: { readOnlyHint?: boolean } };
  let { of, sets, pick }: { of: Outside; sets: boolean; pick: (tools: string[]) => Promise<unknown> } = $props();
  let offers = $state.raw<Offered[]>(), failed = $state<string>();
  $effect(() => {
    // Asked as it is opened, and again at another address.
    void of.url;
    const name = of.name;
    [offers, failed] = [undefined, undefined];
    send("get", "/v0/mcp-servers/{name}/tools", { at: { name } }).then(
      (r) => name === of.name && (offers = r.tools as Offered[]),
      (e: unknown) => name === of.name && (failed = e instanceof Refused ? (e.failure.detail ?? e.failure.error) : "Try again in a moment."),
    );
  });
  const may = $derived(of.readOnly ?? []);
  const all = $derived(offers ?? []);
  const ticks = $derived([...all.map((t) => ({ value: t.name, label: t.name, hint: [t.annotations?.readOnlyHint && "Says it only reads.", t.description].filter(Boolean).join(" ") })), ...may.filter((n) => !all.some((t) => t.name === n)).map((n) => ({ value: n, label: n, hint: "No longer offered." }))]);
</script>

<Part title="What the agents use there" count={may.length}>
  {#snippet tools()}{#if sets && ticks.length}<Ticks label="Its tools" icon={AddIcon} parts={[ticks]} picked={may} onset={pick} />{/if}{/snippet}
  {#if failed}<Notice title="It does not say what it can do" text={failed} />{/if}
  {#each may as n (n)}
    <Line text={n} more={offers && !all.some((t) => t.name === n) ? "No longer offered" : undefined}>{#snippet tools()}{#if sets}<Tool label="Do not use {n}" icon={OffIcon} does={() => pick(may.filter((x) => x !== n))} />{/if}{/snippet}</Line>
  {:else}
    {#if !failed}<p class="px-1 py-1.5 text-muted-foreground">{!offers ? "Asking it what it can do" : !ticks.length ? "It offers nothing to use." : sets ? "Nothing yet. Pick what they may use." : "Nothing yet."}</p>{/if}
  {/each}
</Part>
