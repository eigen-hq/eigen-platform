<script lang="ts">
  // A model that runs in the cell itself: nothing leaves it, and no question costs.
  import { read } from "$lib/api/read.svelte";
  import { make, Refused, send } from "$lib/api/write";
  import { named } from "$lib/agents";
  import type { Here, Models } from "$lib/models";
  import { appTitle } from "$lib/say";
  import { beside, many, room } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Raw from "../../parts/Raw.svelte";
  import Word from "../../parts/Word.svelte";
  import Turn from "./Turn.svelte";

  let { m, models, sets }: { m: Here; models?: Models; sets: boolean } = $props();
  const apps = read("/v0/apps");
  const mine = $derived(sets && !m.search);
  const set = (to: { memory?: string; replicas?: number }) => make(() => send("put", "/v0/models/cell/{name}", { at: { name: m.name }, body: { file: m.file, memory: m.memory, replicas: m.replicas, ...to } }));
  const provider = $derived(models?.providers.find((p) => p.provider === "cell" && p.model === m.model));
  const users = $derived([...m.apps.map((a) => appTitle(apps.value, a)), ...m.agents.map(named)]);

  /** How many copies of its size the machines have room for, its own counted in. */
  let fits = $state<number>();
  $effect(() => {
    const { model, memory } = m;
    send("get", "/v0/models/room", { query: { memory, model } }).then(
      (r) => memory === m.memory && (fits = r.copies),
      (e) => (e instanceof Refused ? (fits = undefined) : console.error(e)),
    );
  });
  const counts = $derived([...new Set([0, 1, 2, 3, 4, m.replicas])].sort((a, b) => a - b));
</script>

{#if m.problem}<Notice title="It stopped by itself" text={m.problem} bad><Raw text={m.raw} /></Notice>
{:else if m.room || m.waiting}<Notice title="No machine has room for it" text="It starts by itself once there is some. Less memory or another machine helps."><Raw text={beside(m.room, m.waiting)} /></Notice>{/if}
<Fact label="Used for" text={beside(m.main && "Everything that names no other", m.search && "Search", m.embeddings && "Knowledge") || undefined} />
{#if provider && models}<Turn name={provider.name} {models} {sets} />{/if}
<Fact label="Copies">{#snippet control()}<Pick label="Copies" off={!mine} value={String(m.replicas)} options={counts.map((n) => ({ value: String(n), label: n ? many(n, "copy", "copies") : "None, it is stopped", hint: n && fits !== undefined ? (n <= fits ? undefined : fits ? `There is room for ${fits} now, the rest wait.` : "No machine has room now, it waits.") : undefined }))} onpick={(n) => set({ replicas: Number(n) })} />{/snippet}</Fact>
<Fact label={m.replicas > 1 ? "Memory for each" : "Memory"}>{#snippet control()}{#if mine}<Word label="Memory" value={room(m.memory)!} placeholder="8 GB" most={20} onkeep={(memory) => (memory ? set({ memory }) : Promise.resolve(false))} />{:else}<span class="py-1.5">{room(m.memory)}</span>{/if}{/snippet}</Fact>
<Fact label="Disk" text={room(m.storage)} />
<Fact label="Used by" text={users.join(", ") || (m.main || m.search ? undefined : "Nobody yet")} />
<Raw text={m.file} label="Its file" />
