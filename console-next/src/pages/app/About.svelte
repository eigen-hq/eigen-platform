<script lang="ts">
  // What an app is, who opens it and from where, its version and its place: each
  // is set right where it stands. What is wrong with it stands over all that, with the
  // way out; what is being changed in it, or waits for a yes, beside it.
  import { read } from "$lib/api/read.svelte";
  import { make, send } from "$lib/api/write";
  import { admin, mayChange } from "$lib/rights";
  import { appStands, appTitle, changeStands, changeTitle, plain, reaches, reachPicks, type App } from "$lib/say";
  import { stamp, upper } from "$lib/words";
  import { Button } from "$lib/components/ui/button";
  import Decide from "../../parts/Decide.svelte";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import Go from "../../parts/Go.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Line from "../../parts/Line.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Opens from "../../parts/Opens.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Raw from "../../parts/Raw.svelte";
  import Stand from "../../parts/Stand.svelte";
  import Word from "../../parts/Word.svelte";
  import { follow } from "../../shell/router.svelte";
  import { patch, start } from "./deeds";
  import Answers from "../needs/Answers.svelte";
  import { warned } from "./warned";
  import Cut from "./Cut.svelte";
  import Source from "./Source.svelte";
  import Names from "./Names.svelte";

  let { a, who }: { a: App; /** Who opens it, in words. */ who: string } = $props();
  const me = read("/v0/whoami"), apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users"), nodes = read("/v0/nodes"), updates = read("/v0/updates"), changes = read("/v0/changes"), tasks = read("/v0/tasks"), inbox = read("/v0/inbox");
  const at = $derived({ name: a.name });
  const mine = $derived(mayChange(me.value, a));
  // Nothing of a paused app changes until it runs again.
  const sets = $derived(mine && !a.paused);
  const company = $derived(admin(me.value) && !a.owner && !a.copyOf && !a.paused);

  const spec = $derived(a.spec as { autoUpdate?: boolean; placement?: { site?: string; sensitive?: boolean } });
  const place = $derived(spec.placement ?? {});
  const machines = $derived((nodes.value ?? []).filter((n) => n.apps.includes(a.name)).map((n) => n.name).join(", "));
  const sites = $derived([...new Set((nodes.value ?? []).flatMap((n) => (n.site ? [n.site] : [])))].sort());
  const trusted = $derived((nodes.value ?? []).some((n) => n.trusted));
  /** Why it is not as it should be, as the platform's checks wrote it down. */
  const raw = $derived(a.trouble?.raw ?? (a.phase === "NeedsAttention" ? a.conditions.find((c) => c.type === "Ready" && c.status === "False")?.message : undefined));

  const waits = $derived((changes.value ?? []).filter((c) => c.app === a.name && ["Pending", "WaitingForApproval", "Running"].includes(c.phase)));
  const looks = $derived((tasks.value ?? []).find((t) => t.app === a.name && t.kind === "diagnose" && (["Pending", "Running", "WaitingForInput"].includes(t.phase) || (t.proposal && !t.proposal.sent && !t.proposal.ended))));

  const update = $derived(updates.value?.find((u) => u.app === a.name));
  /** The version one can go to. */
  const newer = $derived(update?.to ?? (a.catalog?.newer ? a.catalog.version : undefined));
  const comes = $derived.by(() => {
    if (!update) return newer ? `${newer} is out` : "";
    if (update.state === "window" || update.state === "postponed") return `${update.to}, ${stamp(update.runsAt ?? update.postponed?.until)}`;
    if (update.state === "wentBack") return `${update.to} did not work here and was taken back`;
    if (update.state === "noBackup") return `${update.to}, once backups have a place`;
    return `${update.to} is out`;
  });
  type When = "now" | "window" | "1" | "7" | "waits";
  const whens = $derived<{ value: When; label: string; hint?: string }[]>([
    { value: "now", label: "Now", hint: "It is backed up first, and goes back by itself if it does not work." },
    ...(update?.state === "window" || update?.state === "postponed" ? ([{ value: "window", label: "In the next night for updates" }, { value: "1", label: "One night later" }, { value: "7", label: "A week later" }] as const) : []),
  ]);
  const move = (to: When) => {
    if (to === "now") return patch(a, { version: newer }, `version ${newer} from the catalog, from the console`);
    if (to === "window") return make(() => send("delete", "/v0/updates/{name}/postponement", { at }));
    return make(() => send("put", "/v0/updates/{name}/postponement", { at, body: { windows: Number(to), reason: "moved in the console" } }));
  };
  const platforms = { desktop: "Computer", ios: "iPhone and iPad", android: "Android" };
</script>

<Halves>
  {#if a.cutOff}
    <Cut {a} title={appTitle(apps.value, a.name)} />
  {:else if a.trouble}
    <Notice title={a.trouble.error} text={a.trouble.detail} bad>
      {#if looks}
        <Button variant="outline" class="pointer-coarse:h-9" href="/agents?open={encodeURIComponent(looks.name)}" onclick={follow as never}>See what was found</Button>
      {:else if mine}
        <Go does={() => make(() => send("post", "/v0/tasks", { body: { kind: "diagnose", app: a.name } }))}>Have it repaired</Go>
      {/if}
    </Notice>
  {:else if a.paused}
    <Notice title="It is paused" text={a.paused.reason ? `${a.paused.reason}. Nobody can open it; its data and settings stay.` : "Nobody can open it; its data and settings stay."}>
      {#if mine}<Go does={() => start(a)}>Start it</Go>{/if}
    </Notice>
  {/if}
  {#if !a.cutOff}
    {#each warned(inbox.value, a) as i (i.id)}
      <Notice title={plain(i.title)} text={i.why && plain(i.why)} />
      <Answers item={i} ondone={() => {}} />
    {/each}
  {/if}
  <Fact label="State"><Stand {...appStands(a)} /></Fact>
  {#if sets}
    <Fact label="Used for">{#snippet control()}<Word label="Used for" value={a.usedFor ?? ""} placeholder="Say it in a word" most={40} onkeep={(v) => patch(a, { usedFor: v || null }, "what the app is for, named in the console")} />{/snippet}</Fact>
  {:else}
    <Fact label="Used for" text={a.usedFor} />
  {/if}
  {#if company && !a.open}
    <Fact label="Access">{#snippet control()}<Opens app={a} says={who} groups={groups.value ?? []} users={users.value ?? []} onset={(to) => make(() => send("put", "/v0/apps/{name}/access", { at, body: { ...to, reason: "who opens it, set in the console" } }))} />{/snippet}</Fact>
  {:else}
    <Fact label="Access" text={who} />
  {/if}
  {#if sets && a.reach}
    <Fact label="From where">{#snippet control()}<Pick label="From where" value={a.reach as Exclude<App["reach"], "">} options={reachPicks} onpick={(reach) => make(() => send("put", "/v0/apps/{name}/reach", { at, body: { reach, reason: "from where it opens, set in the console" } }))} />{/snippet}</Fact>
  {:else}
    <Fact label="From where" text={reaches[a.reach]} />
  {/if}
  <Fact label="Address" text={a.url?.replace(/^https:\/\//, "")} />
  <Fact label="Removed on" text={a.expiresAt ? `${stamp(a.expiresAt)}, unless its owner opens it` : undefined} />
  <Raw text={raw} />
  {#snippet more()}
    {#if waits.length}
      <Part title="Being changed" count={waits.length}>
        {#each waits as c (c.name)}<Line text={changeTitle(c, appTitle(apps.value, a.name))} stands={changeStands(c)} more={changeStands(c).tone ? "" : changeStands(c).say} href="/records/changes?open={encodeURIComponent(c.name)}" /><Decide {c} title={changeTitle(c, appTitle(apps.value, a.name))} />{/each}
      </Part>
    {/if}
    {#if a.url}<Names {a} title={appTitle(apps.value, a.name)} sets={company} />{/if}
    <Part title="Version">
      <Fact label="Has" text={a.version} />
      <Source {a} title={appTitle(apps.value, a.name)} sets={sets && !a.copyOf} />
      {#if newer && company}
        <Fact label="Newer">{#snippet control()}<Pick label="When it is updated" value={"waits" as When} says={comes} options={whens} onpick={move} />{/snippet}</Fact>
      {:else}
        <Fact label="Newer" text={comes || "None, it is up to date"} />
      {/if}
      {#if a.catalog && company}
        <Fact label="By itself">{#snippet control()}<Flip label="Take new versions by itself" on={spec.autoUpdate === true} onflip={(on) => patch(a, { autoUpdate: on }, on ? "updates from the catalog turned on in the console" : "held at its version in the console")} />{/snippet}</Fact>
      {/if}
    </Part>
    <Part title="Where it runs">
      <Fact label="Now on" text={machines || "No machine"} />
      {#if company && sites.length > 1}
        <Fact label="Stays in">{#snippet control()}<Pick label="Stays in" value={place.site ?? ""} options={[{ value: "", label: "Anywhere", hint: "The platform picks the machine with the most room." }, ...sites.map((s) => ({ value: s, label: upper(s), hint: "It moves there with its data, if it is not there yet." }))]} onpick={(site) => patch(a, { placement: { ...place, site: site || null } }, site ? `stays in ${site}, set in the console` : "runs anywhere, set in the console")} />{/snippet}</Fact>
      {/if}
      {#if company && (trusted || place.sensitive)}
        <Fact label="Only on trusted machines">{#snippet control()}<Flip label="Only on trusted machines" on={!!place.sensitive} onflip={(on) => patch(a, { placement: { ...place, sensitive: on || null } }, on ? "trusted machines only, set in the console" : "any machine, set in the console")} />{/snippet}</Fact>
      {/if}
    </Part>
    {#if a.without.length}
      <Part title="What it goes without" count={a.without.length}>
        {#each a.without as w}<p class="px-1 py-1.5">{w.message}</p>{/each}
      </Part>
    {/if}
    {#if a.downloads.length}
      <Part title="For computers and phones" count={a.downloads.length}>
        {#each a.downloads as d}<Line text={d.name} more={platforms[d.platform]} href={d.url} />{/each}
      </Part>
    {/if}
  {/snippet}
</Halves>
