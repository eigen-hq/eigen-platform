<script lang="ts">
  // Storage (E-552, E-564, E-577): the answer to "is there room?", the
  // whole storage as one vessel of who takes what and how long the rest
  // lasts, how it grows, what can go, and the two ways to more room side
  // by side. Every role reads; removing a copy or what a removed app left
  // is the admins'.
  import { api, must } from "../../lib/api/client";
  import { money } from "../../lib/deploy";
  import { areas } from "../../lib/weeklog";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { lasts, sizeOf as big, together } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import More from "../../ds/page/More.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Forecast from "../../ds/viz/Forecast.svelte";
  import Trend from "../../ds/viz/Trend.svelte";
  import { itemPath } from "../../lib/route";
  import type { PageProps } from "../page";
  import { parts } from "../../lib/api/parts";
  import { waits } from "../../lib/decide";
  import DiskMap from "./DiskMap.svelte";
  import FileRoom from "./FileRoom.svelte";
  import { roomOn, takesAgain } from "./disks";
  import { cleaning, copies, fileFill, head, lastsWith, partsOf, rooms, span } from "./storage";
  import Folded from "../../ds/page/Folded.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Data = { apps: App[]; nodes: S["Node"][]; cap?: S["Capacity"]; use?: S["Storage"]; changes: S["ChangeRequest"][]; history: { at: number; used: number; size: number }[] };

  let { admin, plan, open: shown, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // What did not load, as the line at the end says it.
  const PART: Record<string, string> = { cap: "how much room there is", use: "what each app takes", changes: "what changed", usage: "the last week" };

  async function load(from = api) {
    try {
      const asking = from.GET("/v0/nodes").then(must);
      const asked = parts({
        cap: from.GET("/v0/capacity").then(must),
        use: from.GET("/v0/storage").then(must),
        changes: from.GET("/v0/changes").then(must),
        // The week of each machine's disk, for the line of how full it was.
        usage: asking.then((nodes) => Promise.all(nodes.filter((n) => n.ready).map((n) => from.GET("/v0/nodes/{name}/usage", { params: { path: { name: n.name }, query: { range: "7d" } } }).then(must)))),
      });
      const [apps, nodes] = await Promise.all([from.GET("/v0/apps").then(must), asking]);
      const p = await asked;
      d = { apps, nodes, cap: p.got.cap, use: p.got.use, changes: p.got.changes ?? [], history: together((p.got.usage ?? []).map((u) => u.points)) };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  upToDate(load, { every: 60000 });

  const logo = (a: App) => mark(logoKeys(a));
  // The same reading as on Start and Machines (E-1333).
  const disks = $derived(d ? roomOn(d.cap, d.history, d.nodes) : null);
  const fill = $derived(disks?.fill ?? null);
  const h = $derived(d ? head(disks, d.apps) : null);
  const short = $derived(!!disks?.short);
  $effect(() => dots.set("/storage", h?.dot === "wait" ? "wait" : h?.acting ? "warn" : undefined));

  const room = $derived(d ? rooms(d.apps) : []);
  const spare = $derived(d ? copies(d.apps) : []);
  // What fills the disks and what each app takes, where the cell measures it (E-564); else the room it set aside.
  const takes = (a: App) => {
    const u = d?.use?.apps.find((x) => x.app === a.name);
    return u ? u.files + u.database : (rooms([a])[0]?.room ?? 0);
  };
  const spareRoom = $derived(spare.reduce((s, a) => s + takes(a), 0));
  const fills = $derived(partsOf(d?.use, fill));
  // Where nobody measures, the room each app has set aside stands for it.
  const taking = $derived(d?.use?.measured ? d.use.apps.filter((u) => u.files + u.database > 0) : room.map((r) => ({ app: r.app.name, files: r.room, database: 0 })));
  const left = $derived(d?.use?.leftovers ?? []);
  const leftRoom = $derived(left.reduce((s, l) => s + l.size, 0));
  const canGo = $derived(spareRoom + leftRoom);
  // Whether what can go right away is enough for a new app, and what takes the most on a machine that runs short alone (E-1333).
  const cleanFits = $derived(!!fill && canGo > 0 && takesAgain(fill, canGo));
  const biggest = $derived.by(() => {
    const on = disks?.machine?.apps ?? [];
    return d?.apps.filter((a) => on.includes(a.name) && takes(a) > 0).sort((x, y) => takes(y) - takes(x))[0];
  });
  const appOf = (name: string) => d?.apps.find((a) => a.name === name);
  const machines = $derived((d?.nodes ?? []).filter((n) => n.diskUsed !== undefined && n.disk > 0));

  // One area of the block up close: an app by the address, a part of the page here.
  let opened = $state("");
  const one = $derived(taking.find((u) => u.app === shown));
  /** The small ones that stand together there, by their keys: apps, what removed ones left, the assistants. */
  let few = $state<string[]>([]);
  function open(key: string, of: string[] = []) {
    few = of;
    if (key.startsWith("left:")) return clean(key);
    if (key.startsWith("app:")) onnavigate(itemPath("/storage", key.slice(4)));
    else opened = key;
  }
  let tidying = $state(false);
  function clean(key = "") {
    asking = admin ? key : "";
    if (phone.current) return void (tidying = true);
    document.getElementById("clean")?.scrollIntoView({ block: "center", behavior: "smooth" });
  }

  // Short of room, and what removed apps left is enough to end it: the one thing I recommend, done from here (E-1330).
  const free = $derived(admin ? cleaning(fill, d?.use) : null);
  let freed = $state<{ apps: string[]; bytes: number } | null>(null);
  const gone = $derived(!!freed && !short && !left.some((l) => freed!.apps.includes(l.app)));
  // Only the names are left of them; every one is said, for they go.
  const said = (apps: string[]) => {
    const all = apps.map((a) => a[0]!.toUpperCase() + a.slice(1));
    return all.length > 1 ? `${all.slice(0, -1).join(", ")} and ${all.at(-1)}` : all[0]!;
  };
  async function freeRoom(c: { apps: string[]; bytes: number }) {
    for (const app of c.apps) await dropLeft(app);
    if (c.apps.every((a) => !tried[`left:${a}`])) freed = c;
  }
  // The disks notice within a minute or two that it is gone.
  $effect(() => {
    if (!freed || gone) return;
    const t = setInterval(() => void load(), 5000), end = setTimeout(() => clearInterval(t), 180_000);
    return () => (clearInterval(t), clearTimeout(end));
  });

  // Removing a copy from a backup: the admin's confirm is the decision.
  let asking = $state("");
  let did = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function remove(a: App) {
    doing = a.name;
    delete tried[a.name];
    try {
      const c = must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: a.name }, query: { deleteData: true, reason: "a copy from a backup, removed to free storage on the Storage page" } } }));
      did[a.name] = waits(c) ? "Asked for; it waits for approval under Changes." : "Going. Its room comes back in a minute.";
      asking = "";
      await load();
    } catch (e) {
      tried[a.name] = { error: e, again: () => remove(a) };
    } finally {
      doing = "";
    }
  }

  // The data a removed app left (E-564): the admin's confirm is the decision.
  async function dropLeft(name: string) {
    const key = `left:${name}`;
    doing = key;
    delete tried[key];
    try {
      const c = must(await api.DELETE("/v0/leftovers/{name}", { params: { path: { name }, query: { reason: `delete the data ${name} left when it was removed, to free storage on the Storage page` } } }));
      did[key] = waits(c) ? "Asked for; it waits for approval under Changes." : "Going. Its room comes back in a minute.";
      asking = "";
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => dropLeft(name) };
    } finally {
      doing = "";
    }
  }

  // The two ways side by side (E-564): what each costs, from the host's
  // offer where it names one, and how long the room lasts after it.
  const ways = $derived.by(() => {
    const offer = plan?.machine;
    const add = offer?.disk ?? d?.cap?.add?.disk;
    const grows = !!fill && fill.growth > 0;
    const machineDays = grows ? lastsWith(fill!, add) : NaN;
    const cleanDays = grows ? lastsWith(fill!, canGo) : NaN;
    const longest = Math.max(...[machineDays, cleanDays].filter(Number.isFinite));
    const lefts = left.length === 1 ? `what ${left[0]!.app} left` : `what ${left.length} removed apps left`;
    const what = [spare.length ? plural(spare.length, "copy from a backup", "copies from backups") : "", left.length ? lefts : ""].filter(Boolean).join(" and ");
    const out: { icon: IconName; title: string; cost: string; days: number; longest: number; note: string; go?: { label: string; href?: string; run?: () => void; p?: boolean } }[] = [
      {
        icon: "server",
        title: "Another machine",
        cost: offer ? `${money(offer.price, offer.currency)} a month` : plan ? `${plan.name} names its price` : "no price known",
        days: machineDays,
        longest,
        note: `${offer ? `Brings ${big(offer.disk)} of disk` : add ? `Needs at least ${big(add)} of disk` : "Its disk adds to the cell's"}; ${plan?.books ? "it joins by itself." : plan ? `${plan.name} provides it.` : "it joins in a few minutes."}`,
        go: plan && !plan.books ? { label: "Open your plan", href: plan.url } : admin ? { label: "Add a machine", href: "/machines", p: true } : undefined,
      },
      {
        icon: "files",
        title: "Clean up",
        cost: "Costs nothing",
        days: cleanDays,
        longest,
        note: canGo ? `Frees ${big(canGo)}: ${what}.` : "I look for what nobody needs, and ask before anything goes.",
        go: canGo ? { label: "Show them", run: () => ((opened = ""), clean()) } : ask.can ? { label: "Look for me", run: () => ask.open("Storage is getting tight. What could we clean up?", "Storage", true) } : undefined,
      },
    ];
    return out;
  });
  const growth = (n: S["Node"]) => (n.diskGrowth === undefined || Math.abs(n.diskGrowth) < 2 ** 20 ? "steady" : n.diskGrowth > 0 ? `+${big(n.diskGrowth)} a day` : `${big(n.diskGrowth)} a day`);
  const newest = $derived([...(d?.nodes ?? [])].sort((x, y) => y.joined.localeCompare(x.joined))[0]);
</script>

{#snippet options()}
  <div class="opc">
    {#each ways as w}
      <div class="opc-o">
        <div class="opc-h"><span class="mt neu"><Icon name={w.icon} /></span><span class="nm">{w.title}<small>{w.cost}</small></span></div>
        {#if Number.isFinite(w.days)}
          <span class="cap2">The room then lasts</span>
          <div><Bar pct={span(w.days, w.longest)} label="With it the room lasts {lasts(w.days) || 'years'}" /></div>
          <span class="lasts">{w.days >= 730 ? "Years" : lasts(w.days)[0]!.toUpperCase() + lasts(w.days).slice(1)}</span>
        {/if}
        <small>{w.note}</small>
        {#if w.go?.href}<a class="b" class:p={w.go.p} href={w.go.href} target={w.go.href.startsWith("http") ? "_blank" : undefined} rel="noreferrer">{w.go.label}</a>
        {:else if w.go?.run}<button class="b" onclick={w.go.run}>{w.go.label}</button>{/if}
      </div>
    {/each}
  </div>
{/snippet}

{#if failed && !d}
  <Unread what="your storage" error={failed} onretry={() => load()} />
{:else if !d || !h}
  <Waiting title="Looking at your storage" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Storage">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.map((k) => PART[k] ?? k).join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  </Head>
  {#if failed}<Unread what="your storage" error={failed} stale onretry={() => load()} />{/if}

  <Front>
    <!-- The disk itself says it runs short: what helps stands under the picture, which keeps its width. -->
    {#snippet asks()}
      {#if freed}
        <div class="dwrap news">{#if gone}<Notice>{big(freed.bytes)} are free again. The backup of {said(freed.apps)} stays.</Notice>{:else}<Notice kind="wait">I am clearing away what {said(freed.apps)} left. The {big(freed.bytes)} are free within a minute or two.</Notice>{/if}</div>
      {:else if short && fill && free}
        <Need>
          <div class="ds-b first"><b>I recommend: delete what {said(free.apps)} left</b><span>{free.apps.length === 1 ? "The app was removed, but its data stayed" : "The apps were removed, but their data stayed"} and takes {big(free.bytes)}. Nobody uses it any more, and the backup from {ago(free.backup)} stays. The room then lasts {lasts(free.days) || "for years"}{Number.isFinite(fill.days) ? ` instead of ${lasts(fill.days)}` : ""}.</span></div>
          <span class="ac"><button class="b p" disabled={!!doing} onclick={() => freeRoom(free)}>{doing ? "Deleting …" : `Delete ${big(free.bytes)}`}</button><button class="b" onclick={() => (opened = "more")}>Other ways</button></span>
          {#each free.apps as app (app)}{#if tried[`left:${app}`]}<Failure error={tried[`left:${app}`]!.error} onretry={() => freeRoom(free)} />{/if}{/each}
        </Need>
      {:else if disks?.short && disks.machine && !disks.shut}
        <Need title={admin ? undefined : "Waits for an admin"}>
          <div class="ds-b first"><b>{biggest ? `I recommend: move ${biggest.title || biggest.name} to another machine` : "I recommend: move an app to another machine"}</b><span>The other machines have room. {biggest ? `Of all apps on ${machineName(disks.machine.name)} it takes the most.` : ""} When a disk is full, the apps on it can save nothing new.</span></div>
          {#if admin}<span class="ac">{#if ask.can && biggest}<button class="b p" onclick={() => ask.open(`The disk of ${machineName(disks!.machine!.name)} is running short. Move ${biggest!.title || biggest!.name} to another machine that has room.`, "Storage", true)}>Move it for me</button>{:else if biggest}<a class="b p" href={itemPath("/apps", biggest.name)}>Open {biggest.title || biggest.name}</a>{/if}<button class="b" onclick={() => (opened = "more")}>Other ways</button></span>{/if}
        </Need>
      {:else if short && fill}
        <Need title={admin ? undefined : "Waits for an admin"}>
          <div class="ds-b first"><b>I recommend another machine</b><span>{Number.isFinite(fill.days) ? `In ${lasts(fill.days)} the storage is full.` : `${fill.pct} % are used.`} Then nothing more can be saved, and backups fail. {canGo ? "Cleaning up alone is not enough." : ""}</span></div>
          {@render options()}
        </Need>
      {/if}
      <AskBand
        title="Getting tight?"
        placeholder="What takes the most room?"
        about="Storage"
        deeds={admin ? [
          canGo > 0 && { icon: "files", label: "Clean up", go: () => clean() },
          { icon: "plus", label: "More room", go: () => (opened = "more") },
        ] : []}
        suggest={["Can something be cleaned up?", "When do we need more room?"]}
      />
    {/snippet}
    <section class="dsec wide"><Fence>
      <div class="ch"><span class="ct"><Icon name="cloud" /><h2>Where the room goes</h2></span></div>
      {#if fill}
        <DiskMap {fill} nodes={d.nodes} apps={d.apps} use={d.use} {taking} onroom={admin ? () => (opened = "more") : undefined} onopen={open} />
      {:else}<p class="small">The machines report no disk use yet.</p>{/if}
      <Tech
        cells={[
          ["Growth, all disks", fill && fill.growth ? `${big(fill.growth)} a day` : "not measured"],
          ["Measured by", d.cap?.disk ? "the cell's shared storage" : "each machine"],
          ["Second copies", plural(d.apps.filter((a) => a.data?.secondCopy === "On").length, "app")],
          ...machines.map((n): [string, string] => [machineName(n.name), `${big(n.diskUsed!)} of ${big(n.disk)}, ${growth(n)}`]),
        ]}
      />
    </Fence></section>
  </Front>
  <div class="dgrid">
    {#if disks?.shut && !short && !freed && admin}
      <Section wide icon="apps" title="Room for a new app" statement={cleanFits ? `Clean up ${big(canGo)}, and one fits again` : "Another machine makes room for one"} caption={cleanFits ? "You see what it is before anything goes." : `${canGo ? "Cleaning up alone is not enough." : "There is nothing to clean up."} What runs keeps its room.`}>
        <div class="ac">{#if cleanFits}<button class="b p" onclick={() => clean()}>Show what can go</button><button class="b" onclick={() => (opened = "more")}>Other ways</button>{:else}<button class="b p" onclick={() => (opened = "more")}>More room</button>{/if}</div>
      </Section>
    {/if}

    <Folded icon="files" title="Clean up" is={canGo ? `${big(canGo)} can go right away` : "nothing to clean up"} hash="clean" bind:open={tidying}>
    <section class="dsec" id="clean"><Fence>
      <div class="ch"><span class="ct"><Icon name="files" /><h2>Clean up</h2></span></div>
      <div class="ds-b"><b>{canGo ? `${big(canGo)} can go right away` : "Nothing to clean up"}</b></div>
      <div class="gone">
      {#each spare as a (a.name)}
        <div class="gt" class:ask={asking === a.name} role="group" aria-label="{a.title || a.name}, a copy from a backup">
          <span class="gi"><AppIcon title={a.title || a.name} mark={logo(a)} size={32} /><Icon name="copy" size={14} /></span>
          <b>{takes(a) ? big(takes(a)) : "A copy"}</b><small>{a.title || a.name}, a copy from a backup</small>
          {#if asking === a.name}
            <p>The copy and what was changed in it go. The backup stays.</p>
            <span class="ac"><button class="b p" disabled={doing === a.name} onclick={() => remove(a)}>Remove the copy</button><button class="b" onclick={() => (asking = "")}>Cancel</button></span>
          {:else if did[a.name]}<p role="status">{did[a.name]}</p>
          {:else if admin}<button class="b" onclick={() => (asking = a.name)}>Remove</button>{/if}
          {#if tried[a.name]}<Failure error={tried[a.name]!.error} onretry={tried[a.name]!.again} />{/if}
        </div>
      {/each}
      {#each left as l, i (i)}
        {@const key = `left:${l.app}`}
        <div class="gt" class:ask={asking === key} role="group" aria-label="What {l.app} left" title="Left by an app that was removed">
          <span class="gi"><AppIcon title={l.app} mark={mark([l.app])} size={32} state="sleep" />{#if l.backup}<Icon name="backup" size={14} />{/if}</span>
          <b>{big(l.size)}</b><small>{l.app}, removed</small><small class:warn={!l.backup}>{l.backup ? "in a backup" : "in no backup"}</small>
          {#if asking === key}
            <p>{l.backup ? `Its files and database go. The backup from ${ago(l.backup)} stays.` : "No backup holds it: once it goes, it is gone for good."}</p>
            <span class="ac"><button class="b p" disabled={doing === key} onclick={() => dropLeft(l.app)}>Delete the data</button><button class="b" onclick={() => (asking = "")}>Cancel</button></span>
          {:else if did[key]}<p role="status">{did[key]}</p>
          {:else if admin}<button class="b" onclick={() => (asking = key)}>Delete</button>{/if}
          {#if tried[key]}<Failure error={tried[key]!.error} onretry={tried[key]!.again} />{/if}
        </div>
      {/each}
      </div>
    </Fence></section></Folded>

    <Section icon="up" title="How it grows" statement={!fill || Number.isNaN(fill.growth) ? "Not measured yet" : fill.growth > 0 ? `${big(fill.growth)} more each day` : "It does not grow"}>
      {#if fill}<Forecast pct={fill.pct} until={Number.isFinite(fill.days) && fill.growth > 0 ? (fill.days >= 730 ? "in years" : `in ${lasts(fill.days)}`) : ""} tight={short} label="{fill.pct} % used today{Number.isFinite(fill.days) && fill.growth > 0 ? `, full ${fill.days >= 730 ? 'in years' : `in ${lasts(fill.days)}`} at this pace` : fill.growth === 0 ? ', and not growing' : ''}" />{/if}
      <div class="ac">
        {#if d.history.length > 1 && fill}<button class="b" onclick={() => (opened = "week")}>The last week</button>{/if}
      </div>
    </Section>

    {#if d.use?.files}
      {@const files = d.use.files}
      <More title="More" wide lines={[{ key: "files", icon: "files", name: "Room for files", is: files.used ? `${big(files.used)} of ${big(files.limit)}` : `${big(files.limit)}, still empty`, tone: fileFill(files).warn ? "warn" : undefined, go: () => (opened = "files") }]} />
    {/if}

    <Last text={newest ? `${machineName(newest.name)} joined ${ago(newest.joined)}.` : "No machine yet."} label="storage" changes={d.changes.filter((c) => areas(c).includes("store"))} title={(app) => d?.apps.find((a) => a.name === app)?.title || app} {admin} onundone={() => load()} />
  </div>
{/if}

{#snippet line(u: { app: string; files: number; database: number })}
  {@const a = appOf(u.app)}
  <Row title={a?.title || u.app} note={[u.files && `files ${big(u.files)}`, u.database && `database ${big(u.database)}`].filter(Boolean).join(", ")} href={`/apps/${encodeURIComponent(u.app)}`}>
    {#snippet lead()}{#if a}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{:else}<span class="mt neu"><Icon name="files" /></span>{/if}{/snippet}
    {#snippet trail()}<b class="num">{big(u.files + u.database)}</b>{/snippet}
  </Row>
{/snippet}

{#if one}
  {@const a = appOf(one.app)}
  <Sheet title={a?.title || one.app} icon="files" page={`/apps/${encodeURIComponent(one.app)}`} onclose={() => onnavigate("/storage")}>
    {#snippet lead()}{#if a}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{:else}<Icon name="files" />{/if}{/snippet}
    <div class="ds-b first"><b>{big(one.files + one.database)}</b><span>{fill ? `${Math.max(1, Math.round((100 * (one.files + one.database)) / fill.used))} % of what is used. ` : ""}{a?.data?.secondCopy === "On" ? "It lies on two machines, so it counts twice." : ""}</span></div>
    {#if one.files}<Row icon="files" title={d?.use?.measured ? "Files" : "Set aside for files"} note={a?.data?.size && d?.use?.measured ? `${a.data.size.replace("Gi", " GB").replace("Mi", " MB")} set aside for them` : ""}>{#snippet trail()}<b class="num">{big(one.files)}</b>{/snippet}</Row>{/if}
    {#if one.database}<Row icon="db" title="Database" note={admin ? "its size and growth" : ""} href={admin ? "/databases" : undefined}>{#snippet trail()}<b class="num">{big(one.database)}</b>{/snippet}</Row>{/if}
  </Sheet>
{:else if opened === "small"}
  <Sheet title="The small ones" icon="apps" onclose={() => (opened = "")}>
    {#each few as key (key)}
      {@const u = taking.find((x) => key === `app:${x.app}`)}
      {@const l = left.find((x) => key === `left:${x.app}`)}
      {#if u}{@render line(u)}
      {:else if l}
        <div class="beside"><Row title={l.app} note={l.backup ? "in a backup" : "in no backup"} off>
          {#snippet lead()}<AppIcon title={l.app} mark={mark([l.app])} size={32} state="sleep" />{/snippet}
          {#snippet trail()}<b class="num">{big(l.size)}</b>{#if admin}<button class="b" onclick={() => ((opened = ""), clean(key))}>Delete</button>{/if}{/snippet}
        </Row></div>
      {:else if key === "assistants"}
        <Row icon="ai" title="Personal assistants" href={admin ? "/agents" : undefined}>{#snippet trail()}<b class="num">{big(fills.find((p) => p.key === key)?.bytes ?? 0)}</b>{/snippet}</Row>
      {/if}
    {/each}
  </Sheet>
{:else if opened === "week" && d && fill}
  <Sheet title="The last week" icon="up" onclose={() => (opened = "")}>
    <Trend label="Used over the last week" points={d.history.map((p) => ({ at: new Date(p.at).toISOString(), v: p.used }))} step={Math.max(60, (d.history.at(-1)!.at - d.history[0]!.at) / 1000 / (d.history.length - 1))} end={d.history.at(-1)!.at} span={7 * 864e5} max={fill.size} limit={fill.size} format={big} />
  </Sheet>
{:else if opened === "files" && d?.use?.files}
  <Sheet title="Room for files" icon="files" onclose={() => (opened = "")}><FileRoom room={d.use.files} apps={d.apps} {admin} onchanged={() => load()} /></Sheet>
{:else if opened === "more"}
  <Sheet title="More room" icon="plus" onclose={() => (opened = "")}>
    {#if !short}<div class="ds-b first"><b>No hurry</b><span>When it gets tight, I ask you in time.</span></div>{/if}
    {@render options()}
  </Sheet>
{:else if opened === "assistants" && d?.use}
  <Sheet title="Personal assistants" icon="ai" onclose={() => (opened = "")}>
    <div class="ds-b first"><b>{big(fills.find((p) => p.key === "assistants")?.bytes ?? 0)}</b><span>What they keep for their people: files, notes and tools.</span></div>
    {#if admin}<Row icon="ai" title="Assistants" note="Who has one, and what it may do" href="/agents" />{/if}
  </Sheet>
{:else if opened === "rest"}
  <Sheet title="System and programs" icon="server" onclose={() => (opened = "")}>
    <div class="ds-b first"><b>{big(fills.find((p) => p.rest)?.bytes ?? 0)}</b><span>{fill?.images ? `${big(fill.images)} of it are old program versions. The machines clear them by themselves.` : "The system, the programs and their logs."}</span></div>
    {#each machines as n (n.name)}<Row icon="server" title={machineName(n.name)} note={`${big(n.diskUsed!)} of ${big(n.disk)} used, ${growth(n)}`} href="/machines" />{/each}
  </Sheet>
{/if}

<style>
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .news {
    margin-top: var(--s5);
  }
  /* In line with the rows that are links. */
  .beside {
    padding-inline: 12px;
  }
  .num {
    font-size: var(--t-sm);
    font-variant-numeric: tabular-nums;
  }
  .ac {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  /* What nobody uses any more: a ghost of it, as large as it says. */
  .gone {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 8px;
  }
  .gt {
    display: grid;
    align-content: start;
    justify-items: start;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--tint-ink);
    min-width: 0;
    animation: popin 0.4s var(--ease) both;
  }
  .gt.ask,
  .gt:has(:global(.msg)) {
    grid-column: 1 / -1;
  }
  .gt > :global(.msg) {
    justify-self: stretch;
  }
  .gi {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 10px;
    color: var(--mute);
  }
  .gt > b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
    line-height: 1.2;
  }
  .gt small {
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .gt small.warn {
    color: var(--ink);
    font-weight: 500;
  }
  .gt p {
    margin: 10px 0 0;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .gt > .b,
  .gt > .ac {
    margin-top: 12px;
  }
  .gt .b:not(.p) {
    background: var(--bg-page);
  }
  .opc {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--s2);
    margin-top: var(--s3);
  }
  .opc-o {
    display: grid;
    gap: 8px;
    align-content: start;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  :global(.need) .opc-o {
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .opc-h {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .opc-h .mt.neu {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  .opc-o small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .opc-o .b {
    justify-self: start;
    margin-top: 4px;
  }
  .opc-h .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .lasts {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .opc-o .b:not(.p) {
    background: var(--surface);
  }
  :global(.need) .opc-o .b:not(.p) {
    background: var(--bg-page);
  }
  @container sec (max-width: 520px) {
    .opc {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
