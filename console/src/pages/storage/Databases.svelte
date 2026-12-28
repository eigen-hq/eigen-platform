<script lang="ts">
  // Databases (E-552, E-577, admins): every app's database as a stack of
  // discs by its size, one back to a minute on a line of time (E-534), how they
  // grow, and the tools outside the cell with a login of their own (E-370,
  // E-418). One opens as a sheet (DbSheet.svelte).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Change } from "../../lib/change";
  import { ENGINES } from "../../lib/dbconnect";
  import { logoKeys, mark } from "../../lib/logos";
    import { sizeOf as big } from "../../lib/room";
  import { plural } from "../../lib/text";
  import { ago, dayIn } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import DbAreas from "../../ds/viz/DbAreas.svelte";
  import DbShelf from "../../ds/viz/DbShelf.svelte";
  import Thread from "../../ds/viz/Thread.svelte";
  import RoomBars from "../../ds/viz/RoomBars.svelte";
  import { itemPath } from "../../lib/route";
  import type { PageProps } from "../page";
  import { parts } from "../../lib/api/parts";
  import BackTo from "./BackTo.svelte";
  import { reach, when, type Client, type Db } from "./databases";
  import DbSheet from "./DbSheet.svelte";
  import Folded from "../../ds/page/Folded.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type App = components["schemas"]["App"];
  type Data = { dbs: Db[]; apps: App[]; clients?: Client[]; changes?: Change[] };

  let { open: shown, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // What did not load, as the line at the end says it.
  const PART: Record<string, string> = { clients: "the outside tools", changes: "what changed" };
  async function load(from = api) {
    try {
      const asked = parts({ clients: from.GET("/v0/databases/clients").then(must), changes: from.GET("/v0/changes").then(must) });
      const [dbs, apps] = await Promise.all([from.GET("/v0/databases").then(must), from.GET("/v0/apps").then(must)]);
      const p = await asked;
      d = { dbs: dbs.sort((x, y) => (y.size ?? 0) - (x.size ?? 0)), apps, ...p.got };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  upToDate(load, { every: 30000 });

  const app = (name: string) => d?.apps.find((a) => a.name === name);
  const named = (x: { app: string }) => d?.dbs.find((y) => y.app === x.app)?.title || app(x.app)?.title || x.app;
  const logo = (name: string) => {
    const a = app(name);
    return a ? mark(logoKeys(a)) : undefined;
  };
  const dbs = $derived(d?.dbs ?? []);
  const total = $derived(dbs.reduce((s, x) => s + (x.size ?? 0), 0));
  const timed = $derived(dbs.filter((x) => x.restore.length));
  const whole = $derived(dbs.filter((x) => !x.restore.length));
  const earliest = $derived(timed.map((x) => x.restore[0]!.from).sort()[0]);
  const back = $derived((d?.changes ?? []).find((c) => c.action === "restore" && !!c.at && c.phase === "Running"));
  const head = $derived.by(() => {
    if (!d) return null;
    if (back) return { title: `${named(back)}'s database comes back.`, sub: `I am restoring it to ${when(back.at!)} and check that the app starts.`, acting: true, dot: undefined };
    if (!dbs.length) return { title: "No database to look after yet.", sub: "An app that needs one brings it along.", acting: false, dot: undefined };
    return timed.length
      ? { title: "Your data goes back to any minute.", sub: `${timed.length === dbs.length ? (dbs.length === 1 ? "The one database" : `All ${dbs.length} databases`) : `${timed.length} of ${dbs.length} databases`}${earliest ? `, every minute since ${dayIn(earliest)}` : ""}.`, acting: false, dot: "" as const }
      : { title: "Your data comes back with its backup.", sub: `${plural(dbs.length, "database")}, each in its app's backup every night.`, acting: false, dot: "" as const };
  });
  $effect(() => dots.set("/databases", back ? "warn" : undefined));

  let view = $state<"shelf" | "map">("shelf");
  const sized = $derived(dbs.filter((x) => x.size));
  // The largest by name; a long row of small ones stands as one until it is pressed.
  let all = $state(false);
  const shelf = $derived.by(() => {
    const few = all || dbs.length <= 8 ? dbs : dbs.slice(0, 7);
    const rest = dbs.slice(few.length);
    const sum = rest.reduce((s, x) => s + (x.size ?? 0), 0);
    return [...few.map((x) => ({ key: x.app, title: named(x), size: x.size, grew: Math.max(0, x.growth ?? 0), text: x.size === null ? "size not read" : `${big(x.size)}${x.growth && x.growth > 0 ? ` +${big(x.growth)}` : ""}` })), ...(rest.length ? [{ key: "rest", title: `${rest.length} smaller`, size: sum, grew: 0, text: big(sum) }] : [])];
  });
  const growing = $derived(dbs.filter((x) => x.growth && x.growth > 0).sort((x, y) => y.growth! - x.growth!));
  const grown = $derived(growing.reduce((s, x) => s + x.growth!, 0));
  const since = $derived(dbs.map((x) => x.growthSince).filter((x): x is string => !!x).sort()[0]);

  // One database in the sheet, the one the address names; the card below goes back to a minute for the one picked there.
  let give = $state(false);
  let giving = $state(false);
  // On a phone these two are lines that open (E-1613).
  let backing = $state(false), tooling = $state(false);
  function letIn() {
    if (dbs.length === 1) return open(dbs[0]!.app, true);
    giving = tooling = true;
    document.getElementById("tools")?.scrollIntoView({ block: "center", behavior: "smooth" });
  }
  const db = $derived(dbs.find((x) => x.app === shown));
  function open(name: string, tool = false) {
    give = tool;
    onnavigate(itemPath("/databases", name));
  }
  let picked = $state("");
  const chosen = $derived(timed.find((x) => x.app === picked) ?? timed[0]);

  let dropping = $state("");
  let doing = $state("");
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  async function drop(c: Client) {
    const key = `${c.app}/${c.name}`;
    doing = key;
    delete tried[key];
    try {
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: c.app, client: c.name } } }));
      dropping = "";
      say(`${c.name} no longer gets in.`);
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => drop(c) };
    } finally {
      doing = "";
    }
  }
  const clients = $derived(d?.clients ?? []);
  const lastBack = $derived((d?.changes ?? []).filter((c) => c.action === "restore" && c.at).sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);

  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    const wide = clients.find((c) => c.write && c.public);
    return [
      !!wide && {
        key: `wide/${wide.app}/${wide.name}`,
        say: `A tool may change ${named(wide)}'s data from the whole internet.`,
        why: "Whoever has its password can do the same.",
        yes: "Close it",
        open: () => {
          dropping = `${wide.app}/${wide.name}`;
          document.getElementById("tools")?.scrollIntoView({ block: "center", behavior: "smooth" });
        },
      },
    ];
  });
</script>

{#snippet lead(name: string)}{#if name !== "rest"}<AppIcon title={named({ app: name })} mark={logo(name)} size={20} />{/if}{/snippet}

{#if failed && !d}
  <Unread what="your databases" error={failed} onretry={() => load()} />
{:else if !d || !head}
  <Waiting title="Looking at your databases" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot} about="Databases">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.map((k) => PART[k] ?? k).join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  </Head>
  {#if failed}<Unread what="your databases" error={failed} stale onretry={() => load()} />{/if}

  <div class="dgrid lead">
    <Offers {offers} about="Databases" />
    {#if dbs.length}<AskBand title="Something broken?" placeholder="What happened?" about="Databases" deeds={phone.current ? [timed.length > 0 && { icon: "backup", label: "Restore", go: () => (backing = true) }, { icon: "key", label: "Give a tool access", go: letIn }] : []} suggest={[...(chosen ? [`Restore ${named(chosen)} to yesterday 17:00`] : []), "What grows fastest?", "Which tools read our data?"]} />
    {:else}<AskBand title="Moving from another system?" placeholder="Where are your records today?" about="Databases" suggest={["Our records are in Excel lists", "Can you take over our old database?"]} />{/if}
  </div>
  <div class="dgrid top">

    {#if dbs.length}
      <section class="dsec wide"><Fence>
        <div class="ch"><span class="ct"><Icon name="db" /><h2>{plural(dbs.length, "database")}, by size</h2></span><Seg bind:value={view} options={[["shelf", "Side by side"], ["map", "Areas"]]} label="Show as" /></div>
        <div class="ds-b"><b>{total ? `${big(total)} together` : "No size is read yet"}</b></div>
        {#if view === "shelf"}
          <DbShelf items={shelf} onopen={(k) => (k === "rest" ? (all = true) : open(k))} {lead} label="Databases by size" />
        {:else if sized.length}
          <DbAreas items={sized.map((x) => ({ key: x.app, title: named(x), size: x.size!, text: big(x.size!) }))} onopen={open} {lead} label="Databases by size" />
          {#if sized.length < dbs.length}<p class="small">Not measured: {#each dbs.filter((x) => !x.size) as x, i (x.app)}{i ? ", " : ""}<button class="lk" onclick={() => open(x.app)}>{named(x)}</button>{/each}.</p>{/if}
        {/if}
      </Fence></section>
    {:else}
      <First
        stops={[
          { key: "app", title: "You pick an app", note: "one that keeps records", marks: [{ title: "Odoo", mark: mark(["odoo"]) }, { title: "Paperless-ngx", mark: mark(["paperless-ngx"]) }, { title: "Nextcloud", mark: mark(["nextcloud"]) }] },
          { key: "db", title: "I set up its database", note: "one of its own, nobody else reads it", icon: "db", empty: true },
          { key: "back", title: "I keep its past", note: "a mistake goes back to before it", icon: "undo", empty: true },
        ]}
        label="You pick an app, I set up a database of its own, and from then on its past is kept."
        title="Nothing to do here"
        why="A database is where an app keeps its records. If something goes wrong, you say how far back it goes."
      ><a class="b p" href="/catalog">Find an app</a></First>
    {/if}


    {#if timed.length && chosen}
      <Folded icon="backup" title="Restore" is="to the minute before it broke" hash="back" wide bind:open={backing}>
    <section class="dsec wide" id="back"><Fence>
        <div class="ch"><span class="ct"><Icon name="backup" /><h2>Restore</h2></span></div>
        <div class="ds-b"><b>To the minute before it broke</b></div>
        <div class="pick" role="group" aria-label="The database">
          {#each timed as x (x.app)}<button type="button" class="b" class:on={x === chosen} aria-pressed={x === chosen} onclick={() => (picked = x.app)}>{@render lead(x.app)}{named(x)}</button>{/each}
          {#each whole as x (x.app)}<a class="b whole" href="/backups#back" title="{named(x)} comes back with its app's backup" aria-label="{named(x)} comes back with its app's backup: open Backups">{@render lead(x.app)}{named(x)}<Icon name="backup" size={13} /></a>{/each}
        </div>
        {#key chosen.app}<BackTo db={chosen} title={named(chosen)} changes={d.changes ?? []} ondone={() => load()} />{/key}
        <Tech cells={[...ENGINES.filter((e) => dbs.some((x) => x.engine === e.key)).map((e): [string, string] => [e.name, plural(dbs.filter((x) => x.engine === e.key).length, "database")]), ["Together", big(total)], ["Earliest minute", earliest ? when(earliest) : "none"]]} />
      </Fence></section></Folded>
    {:else if whole.length}
      <Section icon="backup" title="Restore" statement="With its app's backup, night by night">{#snippet link()}<a class="lk" href="/backups">Backups ›</a>{/snippet}</Section>
    {/if}

    {#if dbs.length}
      <Section icon="up" title="Growth" statement={grown ? `${big(grown)} more ${since ? `since ${dayIn(since)}` : "lately"}` : "Hardly growing"}>
        {#snippet link()}<a class="lk" href="/storage">Storage ›</a>{/snippet}
        {#if growing.length}
          <RoomBars items={growing.slice(0, 4).map((x) => ({ key: x.app, name: named(x), value: x.growth!, text: `+${big(x.growth!)}` }))}>
            {#snippet lead(i)}<AppIcon title={i.name} mark={logo(i.key)} size={24} />{/snippet}
          </RoomBars>
        {/if}
      </Section>

      <Folded icon="key" title="Tools outside the cell" is={clients.length ? `${plural(clients.length, "tool")} with a login` : "none has a login"} hash="tools" bind:open={tooling}>
    <section class="dsec" id="tools"><Fence>
        <div class="ch"><span class="ct"><Icon name="key" /><h2>Tools outside the cell</h2></span></div>
        <div class="ds-b"><b>{clients.length ? `${plural(clients.length, "tool")} with a login of ${clients.length === 1 ? "its" : "their"} own` : "No outside tool has a login"}</b></div>
        {#each clients as c (`${c.app}/${c.name}`)}
          {@const k = `${c.app}/${c.name}`}
          <div class="wire" class:risk={c.write && c.public} role="group" aria-label="{c.name} in {named(c)}">
            <span class="end" title={c.public ? "From the internet" : "From the cell's network"}><Icon name={c.public ? "globe" : "lan"} size={16} /><b>{c.name}</b></span>
            <span class="ln" role="img" aria-label={reach(c)}><small>{c.write ? "reads and changes" : "reads"}</small><span><Thread back both={c.write} dashed={c.public} color={c.write && c.public ? "var(--bad)" : undefined} /></span></span>
            <span class="end"><AppIcon title={named(c)} mark={logo(c.app)} size={24} /><b>{named(c)}</b></span>
            {#if dropping !== k}<button class="b" onclick={() => (dropping = k)}>Remove</button>{/if}
          </div>
          {#if dropping === k}
            <div class="pline0 ask"><span class="cap2">Its login stops working at once.</span><button class="b p" disabled={doing === k} onclick={() => drop(c)}>Close it</button><button class="b" onclick={() => (dropping = "")}>Cancel</button></div>
          {/if}
          {#if tried[k]}<div class="tf"><Failure error={tried[k]!.error} onretry={tried[k]!.again} /></div>{/if}
        {/each}
        {#if giving}
          <span class="cap2">Which database may it read?</span>
          <div class="pick">{#each dbs as x (x.app)}<button type="button" class="b" onclick={() => ((giving = false), open(x.app, true))}>{@render lead(x.app)}{named(x)}</button>{/each}<button type="button" class="b" onclick={() => (giving = false)}>Cancel</button></div>
        {:else}<div class="pact"><button class="b" onclick={letIn}><Icon name="plus" size={14} />Give a tool access</button></div>{/if}
      </Fence></section></Folded>
    {/if}

    {#if dbs.length}<Last text={lastBack ? `${named(lastBack)} went back to a minute ${ago(lastBack.createdAt)}.` : "No database was restored yet."} label="databases" did={(d.changes ?? []).filter((c) => c.action === "restore" && !!c.at)} />{/if}
  </div>
{/if}

{#if db && d}
  {#key db.app}<DbSheet {db} app={app(db.app)} clients={clients.filter((c) => c.app === db.app)} changes={d.changes ?? []} {give} onload={() => load()} onclose={() => onnavigate("/databases")} />{/key}
{/if}

<style>
  .top {
    margin-top: var(--s8);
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
  .pick .whole {
    background: none;
    color: var(--mute);
    text-decoration: none;
  }
  /* A tool, what it may do, and the database it reaches. */
  .wire {
    display: grid;
    grid-template-columns: minmax(0, auto) minmax(56px, 1fr) minmax(0, auto) auto;
    align-items: center;
    gap: 10px;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  .end {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .end b {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .ln {
    position: relative;
    display: grid;
  }
  .ln > span {
    display: flex;
    align-items: center;
    height: 24px;
  }
  .ln small {
    position: absolute;
    inset: -9px 0 auto;
    font-size: var(--t-micro);
    color: var(--mute);
    text-align: center;
  }
  @container sec (max-width: 420px) {
    .wire {
      grid-template-columns: minmax(0, auto) minmax(48px, 1fr) minmax(0, auto);
    }
    .wire > .b {
      grid-column: 1 / -1;
      justify-self: start;
    }
  }
  .risk .ln small,
  .risk .end:first-child {
    color: var(--bad);
  }
  .pick {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: var(--s2) 0 var(--s3);
  }
  .pick .b {
    display: inline-flex;
    align-items: center;
    gap: 7px;
  }
  .pick .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .pline0.ask .cap2 {
    flex: 1 1 220px;
  }
  .tf {
    padding: 4px 0 8px;
  }
</style>
