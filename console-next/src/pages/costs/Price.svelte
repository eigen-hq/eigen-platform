<script lang="ts">
  // What a model costs, which the budgets are counted by: from the list that came with
  // the platform, till somebody sets it.
  import type { components } from "$lib/api/schema";
  import { make, send } from "$lib/api/write";
  import { amount } from "$lib/models";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Word from "../../parts/Word.svelte";
  import { tell } from "../../shell/told.svelte";
  type Two = { input: number; output: number };
  let { model, b, sets, says, listed, rate = 1 }: { model: string; b: components["schemas"]["ModelsBudgetView"]; sets: boolean; says: string; listed?: Two; /** What a dollar counts in the budget's currency. */ rate?: number } = $props();
  const mine = $derived(b.prices[model]);
  const now = $derived<Two>(mine ?? (listed ? { input: Number((listed.input * rate).toPrecision(4)), output: Number((listed.output * rate).toPrecision(4)) } : b.spent.guess));
  const shown = (n: number) => n.toLocaleString("en", { style: "currency", currency: b.currency, maximumFractionDigits: 4 });
  /** Set, or none: then the list or the guess counts again. The list is saved whole. */
  const set = (to?: Two) =>
    make(async () => {
      const { [model]: _, ...rest } = (await send("get", "/v0/models/budget")).prices;
      return send("put", "/v0/models/budget", { body: { prices: to ? { ...rest, [model]: to } : rest } });
    });
  const keep = (which: keyof Two) => async (typed: string) => {
    const n = amount(typed, true);
    if (typed && n !== undefined) return set({ input: now.input, output: now.output, [which]: n });
    tell({ title: "That is no amount", text: "Enter one such as 2.50.", bad: true });
    return false;
  };
</script>

<Fact label="Price" text={says} />
{#each [["What it reads", "input"], ["What it writes", "output"]] as const as [label, which] (which)}
  <Fact {label}>{#snippet control()}{#if sets}<Word {label} value={shown(now[which])} most={16} onkeep={keep(which)} />{:else}<span class="py-1.5">{shown(now[which])}</span>{/if}{/snippet}</Fact>
{/each}
<p class="px-1 py-1.5 text-muted-foreground">For a million tokens. {mine ? "" : listed ? "The list came with this version of the platform." : "Nobody knows its price, so it counts rather high. Your provider's page has it."}</p>
{#if mine && sets}<div class="px-1"><Go variant="secondary" does={() => set()}>{listed ? "Take the list's price again" : "Forget this price"}</Go></div>{/if}
