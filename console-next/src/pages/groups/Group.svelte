<script lang="ts">
  // One group: its name, what kind it is, who is in it and what it opens for them.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import GroupIcon from "phosphor-svelte/lib/UsersThreeIcon";
  import OutIcon from "phosphor-svelte/lib/XIcon";
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { kindOf, kinds, setKind, type Group } from "$lib/people";
  import { admin } from "$lib/rights";
  import { appAt, logoNames, personName } from "$lib/say";
  import { listed, many } from "$lib/words";
  import Face from "../../parts/Face.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Line from "../../parts/Line.svelte";
  import Logo from "../../parts/Logo.svelte";
  import Panel from "../../parts/Panel.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Ticks from "../../parts/Ticks.svelte";
  import Tool from "../../parts/Tool.svelte";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { closed, go, opened, router } from "../../shell/router.svelte";

  let { g }: { g: Group } = $props();
  const me = read("/v0/whoami"), groups = read("/v0/groups"), users = read("/v0/users"), apps = read("/v0/apps");
  const at = $derived({ name: g.name });
  const sets = $derived(admin(me.value));
  const people = $derived(g.members.map((m) => ({ id: m, name: personName(users.value, m) })).sort((a, b) => a.name.localeCompare(b.name)));
  const teams = $derived((groups.value ?? []).filter((x) => x.parent === g.name).sort((a, b) => a.title.localeCompare(b.title)));
  const opens = $derived((apps.value ?? []).filter((a) => a.groups.includes(g.name)));
  // Someone from outside opens only what they were let in to: a role is not for them.
  const others = $derived((users.value ?? []).filter((u) => u.active && !g.members.includes(u.username) && !(g.platform && u.guest)).sort((a, b) => a.name.localeCompare(b.name)));

  const members = (body: { add?: string[]; remove?: string[] }) => make(() => send("patch", "/v0/groups/{name}/members", { at, body }));
  const says = $derived(kinds(groups.value, g).find((k) => k.value === kindOf(g))?.label ?? "Group");

  /** Asked with what it means, as the platform counts it. */
  const removes = (el: HTMLElement) =>
    make(async () => {
      const it = await send("get", "/v0/groups/{name}/removal", { at });
      const named = (l: string[]) => listed(l.map((n) => personName(users.value, n)));
      const text = [
        it.members.length ? `${many(it.members.length, "person stays", "people stay")} here, with everything of theirs.` : "Nobody is in it.",
        ...it.apps.map((a) => (a.effect === "admins" ? `${a.title} then opens to admins only${a.lose.length ? `, no longer to ${named(a.lose)}` : ""}.` : a.lose.length ? `${a.title} closes for ${named(a.lose)}.` : "")),
        it.tools.length ? `${listed([...new Set(it.tools.map((t) => t.title))])} can no longer use other apps for them.` : "",
        "That cannot be undone.",
      ];
      ask(el, { title: `Remove ${g.title}?`, text: text.filter(Boolean).join(" "), yes: "Remove", bad: true, does: async () => (await carry(() => send("delete", "/v0/groups/{name}", { at: { name: it.name } })), router.open === it.name && go(closed())) });
    });
  const teamsFirst = (el: HTMLElement) => ask(el, { title: `${g.title} still has teams`, text: `${listed(teams.map((t) => t.title))} ${teams.length === 1 ? "goes" : "go"} first, or ${teams.length === 1 ? "moves" : "move"} to another department.`, yes: `Open ${teams[0]!.title}`, does: async () => go(opened(teams[0]!.name)) });
</script>

<Panel title={g.title}>
  {#snippet mark()}<GroupIcon class="size-5" />{/snippet}
  {#key g.name}
    {#if sets && !g.platform}
      <Fact label="Name">{#snippet control()}<Word label="Name" value={g.title} onkeep={(title) => (title ? make(() => send("patch", "/v0/groups/{name}", { at, body: { title } })) : Promise.resolve(false))} />{/snippet}</Fact>
      <Fact label="Kind">{#snippet control()}<Pick label="Kind" value={kindOf(g)} {says} options={kinds(groups.value, g)} onpick={(to) => make(() => send("patch", "/v0/groups/{name}", { at, body: setKind(to) }))} />{/snippet}</Fact>
    {:else}
      <Fact label="Kind" text={g.platform ? "Runs the platform" : says} />
    {/if}
    <Part title="People" count={people.length}>
      {#snippet tools()}
        {#if sets}<Ticks label="Add people" icon={AddIcon} yes="Add" parts={[others.map((u) => ({ value: u.username, label: u.name, hint: u.machine ? "Program" : u.guest ? "From outside" : undefined }))]} onset={(add) => members({ add })} />{/if}
      {/snippet}
      {#each people as p (p.id)}
        <Line text={p.name}>
          {#snippet mark()}<Face name={p.name} own={p.id === me.value?.username} />{/snippet}
          {#snippet tools()}{#if sets && !(g.platform && p.id === me.value?.username)}<Tool label="Take {p.name} out" icon={OutIcon} does={() => members({ remove: [p.id] })} />{/if}{/snippet}
        </Line>
      {:else}
        <p class="px-1 py-1.5 text-muted-foreground">Nobody yet</p>
      {/each}
    </Part>
    {#if teams.length}
      <Part title="Teams" count={teams.length}>
        {#each teams as t (t.name)}<Line text={t.title} more={many(t.members.length, "person", "people")} href={opened(t.name)}>{#snippet mark()}<GroupIcon class="size-5" />{/snippet}</Line>{/each}
      </Part>
    {/if}
    {#if opens.length}
      <Part title="Opens for them" count={opens.length}>
        {#each opens as a (a.name)}<Line text={a.title ?? a.name} href={appAt(apps.value, a.name)}>{#snippet mark()}<Logo names={logoNames(a)} title={a.title ?? a.name} />{/snippet}</Line>{/each}
      </Part>
    {/if}
  {/key}
  {#snippet foot()}
    {#if sets && !g.platform}<Tool label="Remove this group" icon={DeleteIcon} bad does={teams.length ? teamsFirst : removes} />{/if}
  {/snippet}
</Panel>
