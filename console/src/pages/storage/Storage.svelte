<script lang="ts">
  // Storage (E-552, E-564): the answer to "is there room?", how full the
  // disks are and where they head, what takes room, what can go, and when
  // it gets tight the two ways out side by side. Every role reads; removing
  // a copy or what a removed app left is the admins'.
  import { api, must } from "../../lib/api/client";
  import { money } from "../../lib/deploy";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { lasts, sizeOf as big, together } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import DiskFill from "../../ds/viz/DiskFill.svelte";
  import DiskParts from "../../ds/viz/DiskParts.svelte";
  import RoomBars from "../../ds/viz/RoomBars.svelte";
  import type { PageProps } from "../page";
  import { decided, parts, waits } from "../backups/shared";
  import { copies, fillOf, goes, head, lastsWith, partsOf, rooms, span, tight } from "./storage";

  type S = components["schemas"];
  type App = S["App"];
  type Data = { apps: App[]; nodes: S["Node"][]; cap?: S["Capacity"]; use?: S["Storage"]; databases?: S["Database"][]; history: { at: number; used: number; size: number }[] };

  let { admin, plan }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  async function load() {
    try {
      const [apps, nodes] = await Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/nodes").then(must)]);
      const p = await parts({
        cap: api.GET("/v0/capacity").then(must),
        use: api.GET("/v0/storage").then(must),
        databases: admin ? api.GET("/v0/databases").then(must) : undefined,
        // The week of each machine's disk, for the line of how full it was.
        usage: Promise.all(nodes.filter((n) => n.ready).map((n) => api.GET("/v0/nodes/{name}/usage", { params: { path: { name: n.name }, query: { range: "7d" } } }).then(must))),
      });
      d = { apps, nodes, cap: p.got.cap, use: p.got.use, databases: p.got.databases, history: together((p.got.usage ?? []).map((u) => u.points)) };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, 60000);
    return () => (clearInterval(t), reload.stop());
  });

  const logo = (a: App) => mark(logoKeys(a));
  const fill = $derived(d ? fillOf(d.cap, d.history) : null);
  const h = $derived(d ? head(fill, d.apps) : null);
  const short = $derived(tight(fill));
  $effect(() => dots.set("/storage", h?.dot === "bad" ? "bad" : h?.acting ? "warn" : undefined));

  const room = $derived(d ? rooms(d.apps) : []);
  const spare = $derived(d ? copies(d.apps) : []);
  // What fills the disks and what each app takes, where the cell measures it (E-564); else the room it set aside.
  const takes = (a: App) => {
    const u = d?.use?.apps.find((x) => x.app === a.name);
    return u ? u.files + u.database : (rooms([a])[0]?.room ?? 0);
  };
  const spareRoom = $derived(spare.reduce((s, a) => s + takes(a), 0));
  const fills = $derived(partsOf(d?.use, fill));
  const taking = $derived((d?.use?.apps ?? []).filter((u) => u.files + u.database > 0));
  const left = $derived(d?.use?.leftovers ?? []);
  const leftRoom = $derived(left.reduce((s, l) => s + l.size, 0));
  const canGo = $derived(spareRoom + leftRoom);
  const appOf = (name: string) => d?.apps.find((a) => a.name === name);
  const dbs = $derived([...(d?.databases ?? [])].sort((x, y) => (y.size ?? 0) - (x.size ?? 0)));
  const dbTotal = $derived(dbs.reduce((s, x) => s + (x.size ?? 0), 0));
  const machines = $derived((d?.nodes ?? []).filter((n) => n.diskUsed !== undefined && n.disk > 0));

  // Removing a copy from a backup: the admin's confirm is the decision.
  let asking = $state("");
  let did = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function remove(a: App) {
    doing = a.name;
    delete tried[a.name];
    try {
      const c = await decided(must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: a.name }, query: { deleteData: true, reason: "a copy from a backup, removed to free storage on the Storage page" } } })));
      did[a.name] = waits(c) ? "Asked for; it waits for a yes under Changes." : "Going. Its room comes back in a minute.";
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
      const c = await decided(must(await api.DELETE("/v0/leftovers/{name}", { params: { path: { name }, query: { reason: `delete the data ${name} left when it was removed, to free storage on the Storage page` } } })));
      did[key] = waits(c) ? "Asked for; it waits for a yes under Changes." : "Going. Its room comes back in a minute.";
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
        cost: offer ? `${money(offer.price, offer.currency)} a month` : plan ? `${plan.name} names its price` : "The cell knows no price for it",
        days: machineDays,
        longest,
        note: `${offer ? `Brings ${big(offer.disk)} of disk` : add ? `Needs at least ${big(add)} of disk` : "Its disk adds to the cell's"}; ${plan ? `${plan.name} provides it.` : "it joins in a few minutes."}`,
        go: plan ? { label: "Open your plan", href: plan.url } : admin ? { label: "Add a machine", href: "/machines", p: true } : undefined,
      },
      {
        icon: "files",
        title: "Clean up",
        cost: "Costs nothing",
        days: cleanDays,
        longest,
        note: canGo ? `Frees ${big(canGo)}: ${what}.` : "Nothing waits to be cleaned up. I can look for what nobody needs any more and ask before anything goes.",
        go: canGo ? { label: "Show them", href: "#clean" } : ask.can ? { label: "Look for me", run: () => ask.open("Storage is getting tight. What could we clean up?", "Storage", true) } : undefined,
      },
    ];
    return out;
  });
  const growth = (n: S["Node"]) => (n.diskGrowth === undefined || Math.abs(n.diskGrowth) < 2 ** 20 ? "steady" : n.diskGrowth > 0 ? `+${big(n.diskGrowth)} a day` : `${big(n.diskGrowth)} a day`);
  const newest = $derived([...(d?.nodes ?? [])].sort((x, y) => y.joined.localeCompare(x.joined))[0]);
</script>

{#snippet options()}
  <div class="opc">
    {#each ways as w (w.title)}
      <div class="opc-o">
        <div class="opc-h"><span class="mt neu"><Icon name={w.icon} /></span><span class="nm">{w.title}<small>{w.cost}</small></span></div>
        {#if Number.isFinite(w.days)}
          <span class="cap2">How long the room lasts after it</span>
          <div class="opc-b"><Bar pct={span(w.days, w.longest)} label="With it the room lasts {lasts(w.days) || 'years'}" /></div>
          <span class="lasts">{w.days >= 730 ? "Years" : lasts(w.days)[0]!.toUpperCase() + lasts(w.days).slice(1)}</span>
        {/if}
        <small>{w.note}</small>
        {#if w.go?.href}<a class="b" class:p={w.go.p} href={w.go.href} target={w.go.href.startsWith("http") ? "_blank" : undefined} rel="noreferrer">{w.go.label}</a>
        {:else if w.go?.run}<button class="b" onclick={w.go.run}>{w.go.label}</button>{/if}
      </div>
    {/each}
  </div>
{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the storage" onretry={load} /></div>
{:else if !d || !h}
  <Head title="Looking at the storage …" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Storage">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  {#if short && fill}
    <Need>
      <div class="ds-b first"><b>Two ways to more room</b><span>{Number.isFinite(fill.days) ? `In ${lasts(fill.days)} the storage is full.` : `${fill.pct} % are used.`} After that nothing more can be saved, and backups fail.</span></div>
      {@render options()}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="cloud" /><span>{fill ? `${big(fill.size)} of storage` : "Storage"}</span></span></div>
  <div class="dwrap">
    <section class="dsec st-top">
      <div>
        <div class="ds-b first">
          <b>Where the room goes</b>
          <span>{fills.length ? goes(fills) : room.length ? "Each app has room set aside for its files; one with a second copy on another machine takes it twice." : "No app has room of its own for files yet."}</span>
        </div>
        {#if fill}
          <div class="pline0"><span class="cap2">{fill.pct} % of {big(fill.size)} used</span>{#if Number.isFinite(fill.days)}<span class="cap2" class:badc={short}>full in {lasts(fill.days)}</span>{/if}</div>
          {#if fills.length}
            <DiskParts parts={fills} size={fill.size} label="{fill.pct} percent used: {fills.map((p) => `${p.name} ${p.text}`).join(', ')}" />
          {:else}
            <div class="fillbar"><Bar pct={fill.pct} bad={short} label="{fill.pct} percent used" /></div>
          {/if}
        {/if}
        {#if taking.length}
          <div class="rooms">
            <RoomBars caption="What takes the most room" items={taking.slice(0, 5).map((u) => ({ key: u.app, name: appOf(u.app)?.title || u.app, value: u.files + u.database, text: big(u.files + u.database), href: `/apps/${encodeURIComponent(u.app)}` }))}>
              {#snippet lead(i)}{@const a = appOf(i.key)}{#if a}<AppIcon title={a.title || a.name} mark={logo(a)} size={24} />{:else}<span class="mt neu sm"><Icon name="files" size={14} /></span>{/if}{/snippet}
            </RoomBars>
          </div>
        {:else if room.length}
          <div class="rooms">
            <RoomBars caption="Room set aside per app" items={room.slice(0, 5).map((r) => ({ key: r.app.name, name: r.app.title || r.app.name, value: r.room, text: `${big(r.room)}${r.twice ? ", twice" : ""}`, href: `/apps/${encodeURIComponent(r.app.name)}` }))}>
              {#snippet lead(i)}{@const a = d!.apps.find((x) => x.name === i.key)!}<AppIcon title={a.title || a.name} mark={logo(a)} size={24} />{/snippet}
            </RoomBars>
          </div>
        {/if}
      </div>
      <div class="st-ch">
        {#if d.history.length > 1 && fill}
          <DiskFill points={d.history} days={fill.days} size={big(fill.size)} label="How full the disks were over the last week{Number.isFinite(fill.days) ? `, and full in ${lasts(fill.days)} at this pace` : ''}" />
        {:else}<p class="small">The line of the last week shows once the machines have reported a day.</p>{/if}
      </div>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Getting tight?" sub="Ask what takes room, or what more room would mean." placeholder="What would you like to know?" about="Storage" suggest={["What takes the most room?", "Can something be cleaned up?", "When do we need more room?"]} />

    {#if machines.length}
      <Section icon="server" title="On each machine" statement={machines.length === 1 ? `${Math.round((100 * machines[0]!.diskUsed!) / machines[0]!.disk)} % of its disk used` : `${plural(machines.length, "machine")} share the room`} caption="Each app's data lies on the machines that run it. The fullest disk decides when it gets tight.">
        {#snippet link()}<a class="lk" href="/machines">Machines ›</a>{/snippet}
        <RoomBars max={1} items={machines.map((n) => ({ key: n.name, name: machineName(n.name), value: n.diskUsed! / n.disk, text: `${big(n.diskUsed!)} of ${big(n.disk)}, ${growth(n)}`, href: "/machines" }))}>
          {#snippet lead()}<span class="mt neu sm"><Icon name="server" size={14} /></span>{/snippet}
        </RoomBars>
        <Tech cells={[["Growth, all disks", fill && fill.growth ? `${big(fill.growth)} a day` : "not measured"], ["Second copies", `${plural(d.apps.filter((a) => a.data?.secondCopy === "On").length, "app")}`], ["Measured by", d.cap?.disk ? "the cell's shared storage" : "each machine"], ["Machines", String(d.nodes.length)]]} />
      </Section>
    {/if}

    {#if !short}
      <Section icon="plus" title="More room" statement={fill && fill.pct >= 65 ? "Worth planning" : "No hurry"} caption="When it gets tight, this moves to the top of the page in time. You can also choose now.">
        {@render options()}
      </Section>
    {/if}

    {#if spare.length || left.length}
      <section class="dsec" id="clean">
        <div class="ch"><span class="ct"><Icon name="files" /><span>Clean up</span></span></div>
        <div class="ds-b"><b>{big(canGo)} can go</b><span>What nobody uses any more. Program images and finished jobs the machines clear by themselves.</span></div>
        {#each spare as a (a.name)}
          <Row title={a.title || a.name} note={`from ${a.copyOf!.backup}${takes(a) ? `, ${big(takes(a))}` : ""}`}>
            {#snippet lead()}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
            {#snippet trail()}{#if did[a.name]}<Ok text="asked for" />{:else if admin && asking !== a.name}<button class="b" onclick={() => (asking = a.name)}>Remove</button>{/if}{/snippet}
          </Row>
          {#if asking === a.name}
            <div class="pline0 ask"><span class="cap2">The copy and what was changed in it go. The backup it came from stays.</span><button class="b p" disabled={doing === a.name} onclick={() => remove(a)}>Remove the copy</button><button class="b" onclick={() => (asking = "")}>Cancel</button></div>
          {/if}
          {#if tried[a.name]}<div class="tf"><Failure error={tried[a.name]!.error} onretry={tried[a.name]!.again} /></div>{/if}
          {#if did[a.name]}<p class="did">{did[a.name]}</p>{/if}
        {/each}
        {#each left as l, i (i)}
          {@const key = `left:${l.app}`}
          <Row title={l.app} note={`${big(l.size)}, kept for a reinstall since it was removed; ${l.backup ? `its backup from ${ago(l.backup)} stays` : "no backup holds it"}`}>
            {#snippet lead()}<span class="mt neu"><Icon name="files" /></span>{/snippet}
            {#snippet trail()}{#if did[key]}<Ok text="asked for" />{:else if admin && asking !== key}<button class="b" onclick={() => (asking = key)}>Delete</button>{/if}{/snippet}
          </Row>
          {#if asking === key}
            <div class="pline0 ask"><span class="cap2">{l.backup ? `Its files and database go. The backup from ${ago(l.backup)} stays, so it can come back from there.` : "No backup holds it: once it goes, it is gone for good."}</span><button class="b p" disabled={doing === key} onclick={() => dropLeft(l.app)}>Delete the data</button><button class="b" onclick={() => (asking = "")}>Cancel</button></div>
          {/if}
          {#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}
          {#if did[key]}<p class="did">{did[key]}</p>{/if}
        {/each}
      </section>
    {/if}

    {#if dbs.length}
      <Section icon="db" title="Databases" statement={`${big(dbTotal)} in ${plural(dbs.length, "database")}`} caption="Every app keeps its own database, on the same disks.">
        {#snippet link()}<a class="lk" href="/databases">Databases ›</a>{/snippet}
        <RoomBars items={dbs.slice(0, 4).filter((x) => x.size !== null).map((x) => ({ key: x.app, name: x.title || x.app, value: x.size ?? 0, text: big(x.size ?? 0), href: "/databases" }))}>
          {#snippet lead(i)}{@const a = d!.apps.find((x) => x.name === i.key)}{#if a}<AppIcon title={a.title || a.name} mark={logo(a)} size={24} />{:else}<span class="mt neu sm"><Icon name="db" size={14} /></span>{/if}{/snippet}
        </RoomBars>
      </Section>
    {/if}

    <Last text={newest ? `Last here: ${machineName(newest.name)} joined, ${ago(newest.joined)}` : "No machine yet"} label="storage" />
  </div>
{/if}

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
  }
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
  /* Bar paints with the tiles' gradient in the lively look; outside a tile it is the plain color. */
  .fillbar {
    --vizg: var(--viz);
  }
  .rooms {
    margin-top: var(--s4);
  }
  .mt.sm {
    width: 24px;
    height: 24px;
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
  .opc-b {
    --vizg: var(--viz);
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
  .pline0.ask {
    padding: 4px 0 12px 44px;
  }
  .pline0.ask .cap2 {
    flex: 1 1 240px;
  }
  .tf,
  .did {
    padding: 0 0 8px 44px;
  }
  .did {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  @container sec (max-width: 520px) {
    .opc {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .head {
      padding: var(--s6) var(--s4) 0;
    }
    .pline0.ask,
    .tf,
    .did {
      padding-left: 0;
    }
  }
</style>
