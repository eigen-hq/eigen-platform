<script lang="ts">
  // One machine: how it is, where it stands and what it may hold, whether somebody
  // works on it, how full it is, and what happens without it.
  import { read } from "$lib/api/read.svelte";
  import { carry, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { appTitle } from "$lib/say";
  import { many, ram, size, stamp, upper, when } from "$lib/words";
  import Fact from "../../parts/Fact.svelte";
  import Flip from "../../parts/Flip.svelte";
  import Go from "../../parts/Go.svelte";
  import Halves from "../../parts/Halves.svelte";
  import Meter from "../../parts/Meter.svelte";
  import Notice from "../../parts/Notice.svelte";
  import Part from "../../parts/Part.svelte";
  import Pick from "../../parts/Pick.svelte";
  import Stand from "../../parts/Stand.svelte";
  import Word from "../../parts/Word.svelte";
  import { ask } from "../../shell/asked.svelte";
  import { stands, type Machine } from "./machines";

  let { n }: { n: Machine } = $props();
  const me = read("/v0/whoami"), nodes = read("/v0/nodes"), apps = read("/v0/apps");
  const may = $derived(admin(me.value));
  const at = $derived({ name: n.name });
  const share = (used: number | undefined, of: number) => (used === undefined ? undefined : used / of);
  const used = (n: number | undefined, of: number, say = size) => `${n === undefined ? "" : `${say(n)} of `}${say(of)}`;

  const describe = (body: { site?: string; trusted?: boolean }) => make(() => send("patch", "/v0/nodes/{name}", { at, body }));

  type Hours = "" | "1" | "2" | "4" | "8" | "on";
  const planned = $derived(n.planned?.kind === "window" ? n.planned.until : undefined);
  const hours: { value: Hours; label: string }[] = (["1", "2", "4", "8"] as const).map((h) => ({ value: h, label: `For ${many(Number(h), "hour")} from now` }));
  const plan = (h: Hours) => make(() => (h ? send("put", "/v0/nodes/{name}/planned", { at, body: { until: new Date(Date.now() + Number(h) * 3600_000).toISOString() } }) : send("delete", "/v0/nodes/{name}/planned", { at })));

  /** Away for half an hour: from then on one may say that it does not come back. */
  const lost = $derived(n.role !== "server" && !n.ready && Date.now() - Date.parse(n.since) >= 30 * 60_000);
  const gone = (at0: HTMLElement) =>
    ask(at0, {
      title: `Is ${n.name} gone for good?`,
      text: "Its apps start on the other machines. Data that lay only on it comes back from each app's newest backup; what no backup holds starts empty.",
      yes: "It is gone",
      bad: true,
      does: () => carry(() => send("post", "/v0/nodes/{name}/gone", { at })),
    });

  /** What happens when it fails, in a sentence. */
  const without = $derived.by(() => {
    if (n.role === "server") return nodes.value?.length === 1 ? "It is all there is: a new one brings back every app from the backups." : "It runs the platform itself. While it is away the apps go on, but nothing new starts.";
    if (!n.ready) return "While it is away its apps start on the other machines, unless their data is only here.";
    const alone = (apps.value ?? []).filter((a) => a.data?.machines?.length === 1 && a.data.machines[0] === n.name).map((a) => appTitle(apps.value, a.name));
    return [n.apps.length ? "Its apps start on the other machines." : "Nothing is missing, no app runs on it.", alone.length && `${alone.join(", ")} ${alone.length === 1 ? "comes" : "come"} back from the newest backup.`].filter(Boolean).join(" ");
  });
</script>

{#snippet full(label: string, part: number | undefined, says: string)}
  <Fact {label}>
    <span class="flex h-5 items-center"><Meter of={part} {label} /></span>
    <span class="text-muted-foreground">{says}</span>
  </Fact>
{/snippet}

<Halves>
  {#if n.gone}
    <Notice title="It counts as gone" text="Its apps run on the other machines. If it comes back, it takes work again." />
  {:else if n.leaving}
    <Notice title="It is being emptied" text={`${n.leaving.data ? `${size(n.leaving.data)} still to move. ` : ""}Its apps go to the other machines, then it leaves by itself.`}>
      {#if may && n.leaving.stage === "moving"}<Go variant="outline" does={() => make(() => send("delete", "/v0/nodes/{name}/removal", { at }))}>Keep it after all</Go>{/if}
    </Notice>
  {:else if !n.ready}
    <Notice title="It stopped answering {when(n.since)}" text="Is it on, and online? If you rent it, restart it on your provider's page. That often brings it back within minutes, and nothing has to move." bad>
      {#if may && lost}<Go variant="outline" does={gone}>It will not come back</Go>{/if}
    </Notice>
  {/if}
  <Fact label="State"><Stand {...stands(n)} /></Fact>
  <Fact label="Since" text={when(n.since)} />
  {#if may}
    <Fact label="Place">{#snippet control()}<Word label="Place" value={n.site ? upper(n.site) : ""} placeholder="Such as Office Berlin" most={63} onkeep={(site) => describe({ site })} />{/snippet}</Fact>
    <Fact label="Trusted with sensitive data">{#snippet control()}<Flip label="Trusted with sensitive data" on={!!n.trusted} onflip={(trusted) => describe({ trusted })} />{/snippet}</Fact>
    {#if !n.gone && !n.leaving}
      <Fact label="Planned work">{#snippet control()}<Pick label="Planned work" value={(planned ? "on" : "") as Hours} says={planned ? `No alarm until ${stamp(planned)}` : "None"} options={planned ? [{ value: "on", label: `Until ${stamp(planned)}` }, ...hours, { value: "", label: "It is done" }] : [{ value: "", label: "None" }, ...hours.map((h) => ({ ...h, hint: h.value === "1" ? "Nobody is alarmed when it is away meanwhile." : undefined }))]} onpick={plan} />{/snippet}</Fact>
    {/if}
  {:else}
    <Fact label="Place" text={n.site ? upper(n.site) : undefined} />
    <Fact label="Sensitive data" text={n.trusted ? "Trusted with it" : undefined} />
    <Fact label="Planned work" text={planned ? `No alarm until ${stamp(planned)}` : undefined} />
  {/if}
  <Fact label="System" text={n.os} />
  <Fact label="Address" text={[n.address, n.address6].filter(Boolean).join(" | ")} />
  <Fact label="Here since" text={stamp(n.joined)} />
  {#snippet more()}
    <Part title="How full it is">
      {@render full("Processor", share(n.cpuUsed, n.cpu), many(n.cpu, "core"))}
      {@render full("Memory", share(n.memoryUsed, n.memory), used(n.memoryUsed, n.memory, ram))}
      {@render full("Disk", share(n.diskUsed, n.disk), used(n.diskUsed, n.disk))}
    </Part>
    {#if !n.gone && !n.leaving}<Part title="If it fails"><p class="px-1 py-1.5">{without}</p></Part>{/if}
  {/snippet}
</Halves>
