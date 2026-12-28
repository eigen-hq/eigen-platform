<script lang="ts">
  // How calls go to the models, for everyone: how much in an hour, and who takes the
  // long conversations.
  import { Input } from "$lib/components/ui/input";
  import { carry, make } from "$lib/api/write";
  import { amount, providerName, route, type Models } from "$lib/models";
  import { modelName } from "$lib/agents";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { tell } from "../../shell/told.svelte";

  let { models, sets }: { models: Models; sets: boolean } = $props();
  const tokens = (n?: number) => n?.toLocaleString("en") ?? "";
  const all = $derived(models.providers.map((p) => ({ value: p.provider === "cell" ? p.model : `${p.name}/${p.model}`, label: p.model, hint: providerName(p) })));
  const long = $derived(models.longContext?.model ?? "");
  let takes = $state("");
  const pick = (model: string, at: HTMLElement) => {
    if (!model) return make(() => route(models, { longContext: undefined }));
    takes = "1,000,000";
    ask(at, { title: `How much does ${modelName(model)} take?`, text: "Its maker calls it the context window. Longer conversations than that stop.", yes: "Use it", fields, ready: () => !!amount(takes), does: () => carry(() => route(models, { longContext: { model, tokens: amount(takes)! } })) });
  };
  const limit = async (to: string) => {
    const n = amount(to);
    if (n !== undefined) return make(() => route(models, { tokensPerHour: n || undefined }));
    tell({ title: "That is no number", text: "Enter how many tokens, such as 200,000, or leave it empty.", bad: true });
    return false;
  };
</script>

{#snippet fields()}<Fact label="Tokens">{#snippet control()}<Input aria-label="Tokens" inputmode="numeric" bind:value={takes} maxlength={16} autocomplete="off" class="pointer-coarse:h-9" />{/snippet}</Fact>{/snippet}

<Fact label="At most an hour">{#snippet control()}{#if sets}<Word label="At most an hour" value={tokens(models.tokensPerHour)} placeholder="No limit" most={16} onkeep={limit} />{:else}<span class="py-1.5">{tokens(models.tokensPerHour) || "No limit"}</span>{/if}{/snippet}</Fact>
<p class="px-1 py-1.5 text-muted-foreground">Tokens, for each agent and each app.</p>
<Fact label="Long conversations">{#snippet control()}<Pick label="Long conversations" off={!sets} value={long} options={[{ value: "", label: "The usual one" }, ...all, ...(long && !all.some((m) => m.value === long) ? [{ value: long, label: modelName(long) }] : [])]} onpick={pick} />{/snippet}</Fact>
{#if long}<Fact label="It takes" text="{tokens(models.longContext?.tokens)} tokens" />{/if}
<p class="px-1 py-1.5 text-muted-foreground">From 100,000 tokens on.</p>
