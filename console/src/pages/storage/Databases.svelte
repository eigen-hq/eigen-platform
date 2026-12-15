<script lang="ts">
  // Databases (E-552, admins): every app's database by size, bringing one
  // back to a minute (E-534), how they grow, and the tools outside the
  // cell that have a login of their own (E-370, E-418).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Change } from "../../lib/change";
  import { sizeOf as big } from "../../lib/room";
  import { ENGINES, engineOf } from "../../lib/dbconnect";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { quantity, plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import DbAreas from "../../ds/viz/DbAreas.svelte";
  import RoomBars from "../../ds/viz/RoomBars.svelte";
  import type { PageProps } from "../page";
  import ClientMade from "./ClientMade.svelte";
  import { decided, parts, waits } from "../backups/shared";

  type S = components["schemas"];
  type App = S["App"];
  type Db = S["Database"];
  type Client = S["DatabaseClient"];
  type Data = { dbs: Db[]; apps: App[]; clients?: Client[]; changes?: Change[] };

  let {}: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  async function load() {
    try {
      const [dbs, apps] = await Promise.all([api.GET("/v0/databases").then(must), api.GET("/v0/apps").then(must)]);
      const p = await parts({ clients: api.GET("/v0/databases/clients").then(must), changes: api.GET("/v0/changes").then(must) });
      d = { dbs: dbs.sort((x, y) => (y.size ?? 0) - (x.size ?? 0)), apps, ...p.got };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    const t = setInterval(reload.run, 30000);
    return () => (clearInterval(t), reload.stop());
  });

  const app = (name: string) => d?.apps.find((a) => a.name === name);
  const logo = (name: string) => {
    const a = app(name);
    return a ? mark(logoKeys(a)) : undefined;
  };
  // The area's tint: the brand's color where it has one; a white or black tile tints nothing.
  const color = (name: string) => {
    const m = logo(name);
    if (!m || !("hex" in m)) return undefined;
    const [r, g, b] = [0, 2, 4].map((i) => parseInt(m.hex.slice(i, i + 2), 16));
    return Math.max(r!, g!, b!) - Math.min(r!, g!, b!) > 40 ? `#${m.hex}` : undefined;
  };
  const total = $derived((d?.dbs ?? []).reduce((s, x) => s + (x.size ?? 0), 0));
  const timed = $derived((d?.dbs ?? []).filter((x) => x.restore.length));
  const whole = $derived((d?.dbs ?? []).filter((x) => !x.restore.length));
  const earliest = $derived(timed.map((x) => x.restore[0]!.from).sort()[0]);
  const back = $derived((d?.changes ?? []).find((c) => c.action === "restore" && !!c.at && c.phase === "Running"));
  const head = $derived.by(() => {
    if (!d) return null;
    if (back) return { title: `${app(back.app)?.title || back.app}'s database comes back.`, sub: `I am bringing it back to ${new Date(back.at!).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })} and check that the app starts. You need not do anything.`, acting: true };
    if (!d.dbs.length) return { title: "No app keeps a database yet.", sub: "When one does, it shows here.", acting: false };
    return {
      title: `${plural(d.dbs.length, "database")}, ${big(total)} together.`,
      sub: `Every app keeps its own. ${timed.length === d.dbs.length ? "Each goes" : `${timed.length} go`} back to any minute${whole.length ? `, ${whole.length} only to a whole backup` : ""}.`,
      acting: false,
    };
  });
  $effect(() => dots.set("/databases", back ? "warn" : undefined));

  let view = $state<"map" | "cards">("map");
  const sized = $derived((d?.dbs ?? []).filter((x) => x.size));
  const unsized = $derived((d?.dbs ?? []).filter((x) => !x.size));
  const growing = $derived((d?.dbs ?? []).filter((x) => x.growth && x.growth > 0).sort((x, y) => y.growth! - x.growth!));
  const grown = $derived(growing.reduce((s, x) => s + x.growth!, 0));
  const since = $derived((d?.dbs ?? []).map((x) => x.growthSince).filter((x): x is string => !!x).sort()[0]);

  // One database in the sheet: back to a minute, and the tools with a login.
  let opened = $state("");
  const db = $derived(d?.dbs.find((x) => x.app === opened));
  const two = (n: number) => String(n).padStart(2, "0");
  // A moment as the browser's datetime field writes it, in the person's own time.
  const local = (t: number) => {
    const x = new Date(t);
    return `${x.getFullYear()}-${two(x.getMonth() + 1)}-${two(x.getDate())}T${two(x.getHours())}:${two(x.getMinutes())}`;
  };
  const end = (s: Db["restore"][number]) => (s.now ? Date.now() : Date.parse(s.to));
  let minute = $state("");
  let asking = $state(false);
  let did = $state<Record<string, { text: string; href: string }>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  function open(name: string) {
    opened = name;
    asking = false;
    made = null;
    adding = false;
    const x = d?.dbs.find((y) => y.app === name);
    const last = x?.restore.at(-1);
    minute = last ? local(Math.max(Date.parse(last.from), end(last) - 3600_000)) : "";
  }
  const at = $derived(minute ? Date.parse(minute) : NaN);
  const inside = $derived(!!db && Number.isFinite(at) && db.restore.some((s) => at >= Date.parse(s.from) && at <= end(s)));
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const restore = (x: Db) =>
    act(`back:${x.app}`, async () => {
      const when = new Date(at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });
      const c = await decided(must(await api.POST("/v0/apps/{name}/database/restore", { params: { path: { name: x.app } }, body: { at: new Date(at).toISOString(), reason: `the database back to ${when}, asked on the Databases page` } })));
      did[`back:${x.app}`] = { text: waits(c) ? "Asked for. It waits for a yes under Changes." : `On its way: the database goes back to ${when}. What it holds now stays in a safety backup, so this can be undone.`, href: `/changes/${encodeURIComponent(c.name)}` };
      asking = false;
    });

  const clientsOf = (name: string) => (d?.clients ?? []).filter((c) => c.app === name);
  let adding = $state(false);
  let form = $state({ name: "", write: false, public: false });
  let made = $state<S["DatabaseClientMade"] | null>(null);
  const add = (x: Db) =>
    act("add", async () => {
      made = must(await api.POST("/v0/apps/{name}/database/clients", { params: { path: { name: x.app } }, body: { name: form.name.trim(), write: form.write, public: form.public } }));
      adding = false;
      form = { name: "", write: false, public: false };
      void address();
    });
  // The database opens for its first client within a minute: the card waits for its address.
  async function address() {
    for (let i = 0; i < 40 && made && !made.outside?.port; i++) {
      await new Promise((r) => setTimeout(r, 3000));
      const now = must(await api.GET("/v0/databases/clients")).find((c) => c.app === made?.app && c.name === made?.name)?.outside;
      if (now?.port && made) made = { ...made, outside: now };
    }
  }
  let dropping = $state("");
  const drop = (c: Client) =>
    act(`drop:${c.app}/${c.name}`, async () => {
      must(await api.DELETE("/v0/apps/{name}/database/clients/{client}", { params: { path: { name: c.app, client: c.name } } }));
      dropping = "";
    });
  const reach = (c: Client) => `${c.write ? "reads and changes" : "reads"}, ${c.public ? "from the internet" : "from the cell's network"}`;
  const biggest = $derived(d?.dbs.find((x) => x.restore.length));
  const lastBack = $derived((d?.changes ?? []).filter((c) => c.action === "restore" && c.at).sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);
</script>

{#snippet lead(name: string)}{@const a = app(name)}<AppIcon title={a?.title || name} mark={logo(name)} size={24} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the databases" onretry={load} /></div>
{:else if !d || !head}
  <Head title="Looking at the databases …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} about="Databases">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  {#if d.dbs.length}
    <div class="dh">
      <span class="ct"><Icon name="db" /><span>{plural(d.dbs.length, "database")}, by size</span></span>
      <Seg bind:value={view} options={[["map", "Areas"], ["cards", "Cards"]]} label="Show as" />
    </div>
    {#if view === "map"}
      <div class="dwrap">
        <section class="dsec tmw">
          {#if sized.length}
            <DbAreas items={sized.map((x) => ({ key: x.app, title: x.title || x.app, size: x.size!, text: big(x.size!), color: color(x.app) }))} onopen={open} {lead} label="Databases by size" />
            <p class="small">Each area is a database, its size its share of {big(total)}. Tap one.{#if unsized.length} Not measured: {#each unsized as x, i (x.app)}{i ? ", " : ""}<button class="lk" onclick={() => open(x.app)}>{x.title || x.app}</button>{/each} ({engineOf(unsized[0]!.engine).name} sizes are not read).{/if}</p>
          {:else}<p class="small">No size is measured yet.</p>{/if}
        </section>
      </div>
    {:else}
      <div class="dwrap cards">
        {#each d.dbs as x, i (x.app)}
          <button type="button" class="card" style:--i={i} onclick={() => open(x.app)} aria-label="Database of {x.title || x.app}: open">
            <span class="ct2"><AppIcon title={x.title || x.app} mark={logo(x.app)} size={44} /><span class="nm"><b>{x.title || x.app}</b><small>{engineOf(x.engine).name}</small></span></span>
            <span class="cb"><span class="pz">{x.size === null ? "size not read" : big(x.size)}</span>{#if x.size}<span class="pbar"><i style:width="{Math.max(6, (100 * x.size) / (d.dbs[0]!.size || 1)).toFixed(0)}%"></i></span>{/if}</span>
          </button>
        {/each}
      </div>
    {/if}
  {/if}

  <div class="dgrid">
    <AskBand title="Something broken?" sub="Say what happened and when. I bring the database back to the minute before." placeholder="What happened?" about="Databases" suggest={[...(biggest ? [`Bring ${biggest.title || biggest.app} back to yesterday 17:00`] : []), "What grows fastest?"]} />

    <Section icon="backup" title="Bring back" statement={timed.length ? "To the minute" : "Only whole backups"} caption={timed.length ? "Every change is written down, so a database goes back to any minute. I keep today's state as a copy." : "A database comes back with its app's backup, as it was that night."}>
      {#if timed.length}
        <Row icon="backup" title="Every change written down" note={`${timed.length === d.dbs.length ? "every database" : `${timed.length} of ${plural(d.dbs.length, "database")}`}${earliest ? `, back to ${day(earliest)}` : ""}`}>
          {#snippet trail()}<Ok text="no gaps" />{/snippet}
        </Row>
      {/if}
      {#if whole.length}
        <Row icon="db" title={whole.length === 1 ? `${whole[0]!.title || whole[0]!.app} only as a whole` : `${plural(whole.length, "database")} only as a whole`} note={`${[...new Set(whole.map((x) => engineOf(x.engine).name))].join(" and ")} comes back with the app's backup`}>
          {#snippet trail()}<a class="lk" href="/backups">Backups ›</a>{/snippet}
        </Row>
      {/if}
      {#if lastBack}
        <Row icon="undo" title="Last brought back" note={`${app(lastBack.app)?.title || lastBack.app}, to ${new Date(lastBack.at!).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}`}>
          {#snippet trail()}<time>{ago(lastBack.createdAt)}</time>{/snippet}
        </Row>
      {/if}
      <p class="small">Tap a database above to bring it back.</p>
      <Tech cells={[...ENGINES.filter((e) => d!.dbs.some((x) => x.engine === e.key)).map((e): [string, string] => [e.name, plural(d!.dbs.filter((x) => x.engine === e.key).length, "database")]), ["Together", big(total)], ["Earliest minute", earliest ? new Date(earliest).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" }) : "none"]]} />
    </Section>

    <Section icon="db" title="Growth" statement={grown ? `${big(grown)} more ${since ? `since ${day(since)}` : "lately"}` : "Hardly growing"} caption={growing.length ? "The ones growing most." : "No database grew noticeably in the last weeks."}>
      {#snippet link()}<a class="lk" href="/storage">Storage ›</a>{/snippet}
      {#if growing.length}
        <RoomBars items={growing.slice(0, 4).map((x) => ({ key: x.app, name: x.title || x.app, value: x.growth!, text: `+${big(x.growth!)}` }))}>
          {#snippet lead(i)}<AppIcon title={i.name} mark={logo(i.key)} size={24} />{/snippet}
        </RoomBars>
      {/if}
    </Section>

    <Section icon="key" title="Tools outside the cell" statement={d.clients?.length ? `${plural(d.clients.length, "tool")} with a login of their own` : "No outside tool has a login"} caption="A BI tool or a spreadsheet reads with a login of its own, always encrypted. Open a database to give a tool one.">
      {#each d.clients ?? [] as c (`${c.app}/${c.name}`)}
        {@const k = `drop:${c.app}/${c.name}`}
        <Row title={`${c.name} in ${app(c.app)?.title || c.app}`} note={reach(c)}>
          {#snippet lead()}<AppIcon title={app(c.app)?.title || c.app} mark={logo(c.app)} size={32} />{/snippet}
          {#snippet trail()}{#if dropping !== k}<button class="b" onclick={() => (dropping = k)}>Remove</button>{/if}{/snippet}
        </Row>
        {#if dropping === k}
          <div class="pline0 ask"><span class="cap2">Its login stops working at once; the tool can no longer reach the database.</span><button class="b p" disabled={doing === k} onclick={() => drop(c)}>Close it</button><button class="b" onclick={() => (dropping = "")}>Cancel</button></div>
        {/if}
        {@render failure(k)}
      {/each}
    </Section>

    <Last text={lastBack ? `Last here: ${app(lastBack.app)?.title || lastBack.app} back to a minute, ${ago(lastBack.createdAt)}` : "No database was brought back yet"} label="databases" />
  </div>
{/if}

{#if db && d}
  {@const a = app(db.app)}
  <Sheet title={db.title || db.app} icon="db" wide onclose={() => (opened = "")}>
    <div class="ap-h">
      <span class="cap2">{engineOf(db.engine).name} database of {a?.title || db.app}</span>
      <span class="z"><span class="dot" class:off={a?.phase !== "Ready"}></span>{a?.phase === "Ready" ? "Runs" : a?.phase === "Paused" ? "Paused" : "Needs a look"}<span>{db.size === null ? "size not read" : `${big(db.size)}${db.growth ? `, ${db.growth > 0 ? "+" : ""}${big(db.growth)} since ${day(db.growthSince ?? "")}` : ", hardly growing"}`}</span></span>
    </div>

    <h3 class="sh">Bring it back</h3>
    {#if !db.restore.length}
      <Row icon="backup" title="Only whole backups" note={db.engine === "postgres" ? "It reaches no minute yet: the first base backup comes with the app's next backup." : `${engineOf(db.engine).name} comes back only as a whole backup of the app.`}>
        {#snippet trail()}<a class="b" href="/backups">Backups</a>{/snippet}
      </Row>
    {:else if did[`back:${db.app}`]}
      <p class="did"><Ok text="Done" /><span>{did[`back:${db.app}`]!.text}</span><a class="lk" href={did[`back:${db.app}`]!.href}>Follow it ›</a></p>
    {:else}
      <div class="pline0">
        <span class="cap2">Back to</span>
        <input class="in" type="datetime-local" bind:value={minute} min={local(Date.parse(db.restore[0]!.from))} max={local(end(db.restore.at(-1)!))} aria-label="The minute to go back to" />
        {#if !asking}<button class="b p" disabled={!inside} onclick={() => (asking = true)}>Bring it back</button>{/if}
      </div>
      {#if minute && !inside}<p class="small">It reaches {db.restore.map((s) => `${new Date(s.from).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })} to ${s.now ? "now" : new Date(s.to).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}`).join(", and ")}. Pick a minute in there.</p>{/if}
      {#if asking}
        <div class="pline0 ask">
          <span class="cap2">{a?.title || db.app} stops for a few minutes, and its database goes back to {new Date(at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}. What was written after that is set aside in a safety backup; the app's files stay as they are.</span>
          <button class="b p" disabled={doing === `back:${db.app}`} onclick={() => restore(db)}>Bring it back</button><button class="b" onclick={() => (asking = false)}>Cancel</button>
        </div>
      {/if}
      {@render failure(`back:${db.app}`)}
    {/if}

    {#if a}<Row icon="apps" title="Belongs to" note={a.title || a.name}>{#snippet trail()}<a class="lk" href={`/apps/${encodeURIComponent(a.name)}`}>App ›</a>{/snippet}</Row>{/if}

    <h3 class="sh">Tools outside the cell</h3>
    {#each clientsOf(db.app) as c (c.name)}
      <Row icon="key" title={c.name} note={`${reach(c)} · added by ${c.by} ${ago(c.created)}`} />
    {/each}
    {#if made && made.app === db.app}
      <ClientMade {made} title={a?.title || db.app} ondone={() => (made = null)} />
    {:else if adding}
      <form class="pline0" onsubmit={(e) => (e.preventDefault(), add(db))}>
        <input class="in" bind:value={form.name} required maxlength="30" placeholder="What the tool is, such as powerbi" aria-label="The tool's name" />
        <label class="chk"><input type="checkbox" bind:checked={form.write} />May change data</label>
        <label class="chk"><input type="checkbox" bind:checked={form.public} />From the internet</label>
        <button class="b p" disabled={doing === "add"}>Give it a login</button><button type="button" class="b" onclick={() => (adding = false)}>Cancel</button>
      </form>
      {@render failure("add")}
    {:else}
      <div class="pact"><button class="b" onclick={() => (adding = true)}><Icon name="plus" size={14} />Give a tool access</button></div>
    {/if}

    <Tech cells={[["Engine", engineOf(db.engine).name], ["Room", quantity(db.room)], ["Size read", db.sizeAt ? ago(db.sizeAt) : "never"], ["App", db.app]]} />
  </Sheet>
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
  .small button.lk {
    font-size: inherit;
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: var(--s3);
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    outline: 0;
    animation: rise 0.4s calc(var(--i) * 35ms) var(--ease) both;
  }
  .card:hover,
  .card:focus-visible {
    background: color-mix(in oklch, var(--ink) 4%, var(--surface));
  }
  .ct2 {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .nm {
    min-width: 0;
    display: grid;
  }
  .nm b {
    font-size: var(--t-lead);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cb {
    display: flex;
    align-items: flex-end;
    justify-content: space-between;
    gap: 12px;
  }
  .pz {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .pbar {
    width: 48px;
    height: 6px;
    border-radius: var(--r-xs);
    background: var(--tint2);
    overflow: hidden;
    margin-bottom: 4px;
  }
  .pbar i {
    display: block;
    height: 100%;
    background: var(--viz);
  }
  .ap-h {
    display: grid;
    gap: 6px;
    margin: 0 0 var(--s3);
  }
  .z {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .z > span:last-child {
    color: var(--mute);
  }
  .z .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--ok);
  }
  .z .dot.off {
    background: var(--warn);
  }
  .sh {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  time {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .in {
    flex: 1 1 200px;
    height: 32px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1px var(--hl);
    color: var(--ink);
  }
  .chk {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-sm);
  }
  .pline0.ask .cap2 {
    flex: 1 1 260px;
  }
  .did {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
    margin: 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .tf {
    padding: 4px 0 8px;
  }
  @media (max-width: 999px) {
    .cards {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 720px) {
    .head {
      padding: var(--s6) var(--s4) 0;
    }
    .cards {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
