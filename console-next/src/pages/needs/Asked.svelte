<script lang="ts">
  // What people of the company ask for: who, what a yes does, for whom, and the two
  // answers. A no says why: they read it.
  import type { components } from "$lib/api/schema";
  import { make, send } from "$lib/api/write";
  import { personName } from "$lib/say";
  import { read } from "$lib/api/read.svelte";
  import { day, stamp, upper } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import Go from "../../parts/Go.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Reply from "../../parts/Reply.svelte";
  import Rule from "../../parts/Rule.svelte";

  type Request = components["schemas"]["Request"];
  let { id, ondone }: { id: string; ondone: () => void } = $props();
  const requests = read("/v0/requests"), users = read("/v0/users");
  let other = $state.raw<{ catalog: string; as: Request }>();
  let refuses = $state(false);
  const own = $derived(requests.value?.find((r) => r.id === id || r.people.some((p) => p.request === id)));
  const r = $derived(other?.as ?? own);
  const plan = $derived(r?.plan);
  /** Who gets in, where they chose otherwise than what is recommended. */
  let picked = $state.raw<Record<string, boolean>>({});
  const access = $derived((plan?.access ?? []).map((a) => ({ ...a, on: picked[a.id] ?? a.recommended })));
  const at = $derived({ id });
  const instead = (catalog: string) =>
    make(async () => {
      other = catalog === own?.catalog ? undefined : { catalog, as: await send("get", "/v0/requests/{id}", { at, query: { catalog } }) };
      picked = {};
    });
  const answer = async (body: { outcome: "yes" | "no"; text?: string; revision?: string; access?: string[]; instead?: { catalog: string } }) => {
    const did = await make(() => send("post", "/v0/requests/{id}/decision", { at, body }));
    if (did) ondone();
    return did;
  };
  const yes = () => answer({ outcome: "yes", revision: r!.revision, access: access.filter((a) => a.on).map((a) => a.id), ...(other && { instead: { catalog: other.catalog } }) });
</script>

{#if r}
  {#each r.people as p (p.request)}
    <Fact label={personName(users.value, p.username)} text={p.what ?? (p.for === "everyone" ? "Wants it for everyone" : "Wants it")} />
    <Fact label="Needed until" text={p.until ? day(p.until) : undefined} />
  {/each}
  {#if r.failed}<Notice title="The last yes did not work out" text={r.failed} bad />{/if}
  <Part title="What a yes does">
    {#if r.choices.length > 1}
      <Fact label="They get">{#snippet control()}<Pick label="They get" value={other?.catalog ?? own?.catalog ?? ""} options={r.choices.map((c) => ({ value: c.name, label: c.title, hint: c.description }))} onpick={instead} />{/snippet}</Fact>
    {:else}
      <Fact label="They get" text={plan?.title ?? r.title} />
    {/if}
    {#if plan?.description && r.choices.length < 2}<p class="px-1 py-1.5 text-muted-foreground">{plan.description}</p>{/if}
    <Fact label="Room" text={plan?.room?.says} />
    {#each plan?.gets.filter((g) => g.wide) ?? [] as g (g.id)}<Fact label="It also" text={g.says} />{/each}
    {#each plan?.concerns ?? [] as c (c)}<Notice text={c} />{/each}
    {#if r.found}<Fact label="{upper(r.found.by)} found" text={r.found.summary} />{/if}
  </Part>
  {#if access.length}
    <Part title="Who may open it">
      {#each access as a (a.id)}
        <Rule title={a.says}><Flip label={a.says} on={a.on} onflip={(on) => void (picked = { ...picked, [a.id]: on })} /></Rule>
      {/each}
    </Part>
  {/if}
  {#if !plan}<Notice title="Nobody knows yet what it would be" text={r.preparing ? "An agent looks for it. You can decide as soon as it has found something." : "Look for it in the catalog and install it there, or say no."} />{/if}
  {#if refuses}
    <div class="px-1 py-2"><Reply label="Why not? They read this" onsend={(text) => answer({ outcome: "no", text })} /></div>
  {:else}
    <div class="flex flex-wrap gap-2 px-1 py-2">
      <Go does={yes} disabled={!plan || (access.length > 0 && !access.some((a) => a.on))}>{r.kind === "access" ? "Let them in" : "Set it up"}</Go>
      <Go variant="outline" does={() => (refuses = true)}>No</Go>
    </div>
  {/if}
{/if}
