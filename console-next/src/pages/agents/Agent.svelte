<script lang="ts">
  // One agent that works here: whether it works, what it takes, what it may do by
  // itself, and what it is told in every task.
  import TakeIcon from "phosphor-svelte/lib/XIcon";
  import { Input } from "$lib/components/ui/input";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { change, KINDS, mode, modeChange, modelName, modes, POWERS, rightDoes, toolName, without, type Agent, type Kind, type Mode } from "$lib/agents";
  import { appTitle, personName } from "$lib/say";
  import { many, when } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";

  let { a, sets }: { a: Agent; sets: boolean } = $props();
  const models = read("/v0/models"), apps = read("/v0/apps"), people = read("/v0/users");
  const set = (what: Parameters<typeof change>[1]) => make(() => change(a.name, what));

  const usual = $derived(modelName(models.value?.model));
  const first = $derived(models.value?.providers[0]);
  const fast = $derived(first?.fast ?? usual);
  const own = $derived(a.model && a.model !== "fast" ? a.model : "");
  let other = $state("");
  const another = (at: HTMLElement) => {
    other = own;
    ask(at, { title: "Which model?", text: "By its name, as Models has it: the provider, a slash and the model.", yes: "Use it", fields: naming, ready: () => /^[\w.:/@-]{1,128}$/.test(other.trim()), does: () => carry(() => change(a.name, () => ({ model: other.trim() }))) });
  };
  const kinds = $derived(a.kinds.map((k) => ({ value: k, label: KINDS[k] ?? toolName(k) })));
  const takes = $derived(a.kinds.filter((k) => !a.withoutKinds?.includes(k)));
  const tools = $derived((a.allTools ?? []).map((t) => ({ value: t, label: toolName(t) })).sort((x, y) => x.label.localeCompare(y.label)));
  const uses = $derived((a.allTools ?? []).filter((t) => !a.withoutTools?.includes(t)));
  const counts = $derived([...new Set([1, 2, 3, 4, 5, 8, 10, 15, 20, a.maxTasks ?? 3])].sort((x, y) => x - y));
  const SAYS: Record<Mode, string> = { alone: "By itself", asks: "Asks first", no: "Not at all" };
  const may = $derived(POWERS.filter((p) => mode(a, p)));
</script>

{#snippet naming()}<Fact label="Its name">{#snippet control()}<Input aria-label="Its name" placeholder="provider/model" bind:value={other} maxlength={128} autocomplete="off" autocapitalize="none" spellcheck={false} class="pointer-coarse:h-9" />{/snippet}</Fact>{/snippet}

<Fact label="State">{#snippet control()}<Pick label="State" off={!sets} value={a.paused ? "off" : "on"} options={[{ value: "on", label: "Works" }, { value: "off", label: "Paused", hint: "Its tasks wait for another agent." }]} onpick={(v) => set(() => ({ paused: v === "off" }))} />{/snippet}</Fact>
<Fact label="Looks after" text={a.apps.includes("*") ? "All apps and the cell" : a.apps.map((n) => appTitle(apps.value, n)).join(", ")} />
<Fact label="Takes">
  {#snippet control()}
    {#if sets}<Ticks label="What it takes" says={takes.length === a.kinds.length ? "All it is made for" : takes.map((k) => KINDS[k] ?? k).join(", ") || "Nothing new"} parts={[kinds]} picked={takes} onset={(keep) => set((now) => ({ withoutKinds: without(now.withoutKinds as Kind[], a.kinds as Kind[], keep) }))} />
    {:else}<span class="py-1.5">{takes.map((k) => KINDS[k] ?? k).join(", ")}</span>{/if}
  {/snippet}
</Fact>
<Fact label="Model">
  {#snippet control()}
    <Pick
      label="Model"
      off={!sets}
      value={own ? "own" : (a.model ?? "")}
      says={own ? modelName(own) : a.model === "fast" ? fast || "The fast one" : usual || "The usual one"}
      options={[{ value: "", label: "The usual one", hint: `Thinks things through${usual ? `: ${usual}` : ""}.` }, { value: "fast", label: "The fast one", hint: `For short, simple work, and cheaper${fast ? `: ${fast}` : ""}.` }, ...(own ? [{ value: "own", label: modelName(own) }] : []), { value: "other", label: "Another one" }]}
      onpick={(v, at) => (v === "other" ? another(at) : set(() => ({ model: v })))}
    />
  {/snippet}
</Fact>
<Fact label="At once">{#snippet control()}<Pick label="At once" off={!sets} value={String(a.maxTasks ?? 3)} options={counts.map((n) => ({ value: String(n), label: many(n, "task") }))} onpick={(v) => set(() => ({ maxTasks: Number(v) }))} />{/snippet}</Fact>

{#each [{ title: "What it may do", list: may.filter((p) => !p.always) }, { title: "When you ask for it, or say yes", list: may.filter((p) => p.always) }] as g (g.title)}
  {#if g.list.length}
    <Part title={g.title}>
      {#each g.list as p (p.title)}
        <Fact label={p.title}>{#snippet control()}<Pick label={p.title} off={!sets} value={mode(a, p)!} options={modes(p).map((m) => ({ value: m, label: SAYS[m], hint: m === "no" ? undefined : m === "asks" && !p.always ? "It waits for your yes each time." : p.note }))} onpick={(m) => set(modeChange(p, m))} />{/snippet}</Fact>
      {/each}
    </Part>
  {/if}
{/each}

<Part title="What it is told in every task">
  {#if sets}<Word label="What it is told in every task" value={a.instructions} placeholder="Such as: restart apps only after 18:00" most={8192} long onkeep={(to) => set(() => ({ instructions: to }))} />
  {:else}<p class="px-1 py-1.5 whitespace-pre-wrap">{a.instructions || "Nothing"}</p>{/if}
</Part>

{#if a.rights?.length}
  <Part title="What you gave it when it asked" count={a.rights.length}>
    {#each a.rights as r (`${r.tool}/${r.app}`)}
      {@const does = rightDoes(r, r.app ? appTitle(apps.value, r.app) : undefined)}
      <Line text={does} more="{personName(people.value, r.by)}, {when(r.at)}">
        {#snippet tools()}{#if sets}<Tool label="Take it back" icon={TakeIcon} does={() => make(() => send("delete", "/v0/agents/{name}/rights/{tool}", { at: { name: a.name, tool: r.tool }, query: r.app ? { app: r.app } : {} }))} />{/if}{/snippet}
      </Line>
    {/each}
  </Part>
{/if}

{#if tools.length}
  <Part title="Every single tool">
    <Fact label="May use">
      {#snippet control()}
        {#if sets}<Ticks label="Tools" says="{uses.length} of {tools.length}" parts={[tools]} picked={uses} onset={(keep) => set((now) => ({ withoutTools: without(now.withoutTools, a.allTools ?? [], keep) }))} />
        {:else}<span class="py-1.5">{uses.length} of {tools.length}</span>{/if}
      {/snippet}
    </Fact>
  </Part>
{/if}
