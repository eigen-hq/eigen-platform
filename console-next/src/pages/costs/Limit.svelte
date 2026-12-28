<script lang="ts" module>
  export type Cap = { of: "monthly" | "ownApps" | "knowledge" | "agents" | "departments" | "apps" | "keys"; /** Whose, where there are several. */ name?: string; spent?: number; /** 0 is none. */ most: number };
</script>

<script lang="ts">
  // Where one stops who spends money on AI, and what happens then.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { make, send } from "$lib/api/write";
  import { amount, money } from "$lib/models";
  import { personName } from "$lib/say";
  import { day } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Go from "../../parts/Go.svelte";
  import Line from "../../parts/Line.svelte";
  import Meter from "../../parts/Meter.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Word from "../../parts/Word.svelte";
  import { tell } from "../../shell/told.svelte";

  type S = components["schemas"];
  let { cap, b, sets, rates }: { cap: Cap; b: S["ModelsBudgetView"]; sets: boolean; rates?: Record<string, number> } = $props();
  const people = read("/v0/users");
  const then: Record<Cap["of"], string> = {
    monthly: "Agents, apps, assistants and keys count toward it. Once it is used up they get no answers till the next month. The apps themselves go on running.",
    ownApps: "For each person who builds or runs apps of their own that ask a model. Without a limit these get no answers.",
    knowledge: "Once it is used up it finds by words alone, and no longer by what they mean.",
    agents: "Once it is used up the agent pauses till the next month.",
    departments: "Once it is used up the agents' tasks for it wait till the next month.",
    apps: "Once it is used up the app gets no answers till the next month. It goes on running.",
    keys: "Once it is used up the program gets no answers till the next month.",
  };
  const put = (body: S["ModelsBudget"]) => send("put", "/v0/models/budget", { body });
  /** A list is saved whole, so over how it stands now. */
  const set = (n: number) =>
    make(async () => {
      if (cap.of === "monthly" || cap.of === "ownApps" || cap.of === "knowledge") return put({ [cap.of]: n });
      const { [cap.name!]: _, ...rest } = (await send("get", "/v0/models/budget"))[cap.of];
      return put({ [cap.of]: n ? { ...rest, [cap.name!]: n } : rest });
    });
  const keep = async (typed: string) => {
    const n = amount(typed);
    if (n !== undefined) return set(n);
    tell({ title: "That is no amount", text: "Enter one such as 50, or leave it empty.", bad: true });
    return false;
  };
  const none = $derived(cap.of === "ownApps" ? "Closed" : "No limit");
  const enough = $derived(cap.of === "monthly" && cap.most && b.spent.enough > cap.most ? Math.ceil(b.spent.enough / 5) * 5 : 0);
  const currency = (c: string) => new Intl.DisplayNames("en", { type: "currency" }).of(c) ?? c;
  const who = $derived(Object.entries(b.spent.people).sort((x, y) => y[1] - x[1]));
</script>

{#if enough}<Notice title="It does not last to the end of the month" text="{money(enough, b.currency)} would, if everyone goes on as so far.">{#if sets}<Go does={() => set(enough)}>Raise it to {money(enough, b.currency)}</Go>{/if}</Notice>{/if}
<Fact label="This month" text={cap.spent === undefined ? undefined : money(cap.spent, b.currency)} />
<Fact label="At most">{#snippet control()}{#if sets}<Word label="At most a month" value={cap.most ? money(cap.most, b.currency) : ""} placeholder={none} most={16} onkeep={keep} />{:else}<span class="py-1.5">{cap.most ? money(cap.most, b.currency) : none}</span>{/if}{/snippet}</Fact>
{#if cap.most && cap.spent !== undefined}<Fact label="Used"><Meter of={cap.spent / cap.most} label="Used" /></Fact>{/if}
{#if cap.of === "monthly"}
  <Fact label="Currency">{#snippet control()}<Pick label="Currency" off={!sets} value={b.currency} options={[...new Set([b.currency, ...Object.keys(rates ?? {})])].sort().map((c) => ({ value: c, label: currency(c) }))} onpick={(c) => make(() => put({ currency: c }))} />{/snippet}</Fact>
  <Fact label="Counted since" text={day(b.spent.since)} />
{/if}
<p class="px-1 py-1.5 text-muted-foreground">{then[cap.of]}</p>
{#if cap.of === "ownApps" && who.length}
  <Part title="Who" count={who.length}>
    {#each who as [n, v] (n)}<Line text={personName(people.value, n)} more={money(v, b.currency)} stands={b.spent.peopleReached.includes(n) ? { say: "Used up", tone: "bad" } : b.spent.peopleNearly.includes(n) ? { say: "Nearly used", tone: "look" } : undefined} />{/each}
  </Part>
{/if}
