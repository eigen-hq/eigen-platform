<script lang="ts">
  // Who answers first, and who takes over while the ones before do not answer.
  import { make } from "$lib/api/write";
  import { route, type Models } from "$lib/models";
  import Fact from "../../parts/Fact.svelte";
  import Pick from "../../parts/Pick.svelte";
  let { name, models, sets }: { name: string; models: Models; sets: boolean } = $props();
  const order = $derived(models.providers.map((p) => p.name));
  const turns = ["First", "Second", "Third", "Fourth", "Fifth"];
  const to = (i: number) => {
    const next = order.filter((n) => n !== name);
    next.splice(i, 0, name);
    return make(() => route(models, { order: next }));
  };
</script>

{#if order.length > 1}
  <Fact label="Answers">{#snippet control()}<Pick label="Answers" off={!sets} value={String(order.indexOf(name))} options={order.map((_, i) => ({ value: String(i), label: turns[i] ?? `Number ${i + 1}`, hint: i ? "Takes over while the ones before do not answer." : "For all that name no other." }))} onpick={(v) => to(Number(v))} />{/snippet}</Fact>
{/if}
