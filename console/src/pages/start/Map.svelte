<script lang="ts">
  import { untrack } from "svelte";
  // Map (E-530, E-552): how the apps hang together. The world on top, the
  // sign-in everyone comes through, the apps, and the services they share;
  // which app uses which, and in "Data flow" how much the cell measured on
  // each line. A tap lights what belongs together and says it in words.
  import { api, must } from "../../lib/api/client";
  import { parts } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { amount, cellMap } from "../../lib/cellmap";
  import { appBadge, stuck } from "../../lib/home";
  import { logoKeys, mark } from "../../lib/logos";
  import { Word } from "../../lib/soul";
  import { sizeOf } from "../../lib/room";
  import { machineName, plural } from "../../lib/text";
  import { upToDate } from "../../lib/visit.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon, { STATE_LABEL } from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import { holds } from "@cell/ui/holds";
  import Waiting from "../../ds/page/Waiting.svelte";
    import LivingCell, { type CellPerson } from "../../ds/viz/LivingCell.svelte";
  import { fates, ifFails, runs } from "../storage/machines";
  import type { PageProps } from "../page";
  import Land from "./Land.svelte";

  type S = components["schemas"];
  let { onnavigate }: PageProps = $props();

  let apps = $state<S["App"][] | null>(null);
  let wiring = $state<S["Wiring"]>();
  let boundary = $state<S["Boundary"]>();
  let graph = $state<S["ContextGraph"]>();
  let nodes = $state<S["Node"][]>([]);
  let cap = $state<S["Capacity"]>();
  /** What is picked, by its key. */
  let sel = $state("");
  let failed = $state<unknown>(null);
  /** What the map is drawn from besides the apps, as a person names it. */
  const PARTS = { wiring: "what ran between your apps", boundary: "who gets in and what leaves", graph: "what your apps know", nodes: "your servers", cap: "how full they are" };
  type Part = keyof typeof PARTS;
  let missed = $state<Part[]>([]);
  let whole = $state(false);
  // A part that answered may still lack something. What it says about that is for technicians and stands one click deeper.
  const told: Partial<Record<Part, string[]>> = $derived({ wiring: wiring?.problems, boundary: boundary?.problems });
  const gone = $derived((Object.keys(PARTS) as Part[]).filter((k) => missed.includes(k) || told[k]?.length).map((k) => PARTS[k]));
  /** Who is in the cell already, while no app is. */
  let people = $state<CellPerson[]>([]);

  // All asked at once; the map stands as soon as the apps are known, and the rest joins it (E-584).
  async function load(from = api) {
    const rest = parts({
      wiring: from.GET("/v0/wiring", { params: { query: { range: "24h" } } }).then((r) => void (wiring = must(r))),
      boundary: from.GET("/v0/boundary").then((r) => void (boundary = must(r))),
      graph: from.GET("/v0/context/graph").then((r) => void (graph = must(r))),
      nodes: from.GET("/v0/nodes").then((r) => void (nodes = must(r))),
      // Read once somebody opens a server: it says what would find room elsewhere.
      cap: untrack(() => sel).startsWith("server/") ? from.GET("/v0/capacity").then((r) => void (cap = must(r))) : undefined,
    });
    try {
      apps = must(await from.GET("/v0/apps"));
      failed = null;
    } catch (e) {
      failed = e;
    }
    // Someone who may not read the people sees the cell without them.
    if (apps && !apps.length) people = (await from.GET("/v0/users").then(must).catch(() => [])).filter((u) => u.active && !!u.name).map((u) => ({ id: u.username, name: u.name, in: true }));
    missed = (await rest).missed;
    whole = true;
  }
  upToDate(load, { every: 60000, on: true, wait: 1000 });

  const knows = $derived.by(() => {
    const n = new Map<string, number>();
    for (const e of graph?.entries ?? []) if (e.app) n.set(e.app, (n.get(e.app) ?? 0) + 1);
    return n;
  });
  const m = $derived(apps ? cellMap(apps, wiring, boundary, knows) : null);
  const byName = $derived(new Map((apps ?? []).map((a) => [a.name, a])));
  const markOf = (app: string) => mark(logoKeys(byName.get(app) ?? { name: app }));
  const stateOf = (app: string) => {
    const a = byName.get(app);
    return a ? appBadge(a) : "";
  };
  const OWN: Record<string, { icon: IconName; title: string; one: string }> = { assistants: { icon: "robot", title: "Assistants", one: "Assistant" }, own: { icon: "user", title: "People's own apps", one: "Own app" } };
  /** People's assistants or own apps on one server, by their key. */
  const ownAt = (k: string) => {
    const [kind, at] = [k.slice(0, k.indexOf("/")), k.slice(k.indexOf("/") + 1)], n = nodes.find((x) => x.name === at), x = kind === "assistants" ? n?.assistants : kind === "own" ? n?.ownApps : undefined;
    return x && { ...OWN[kind]!, title: x.count === 1 ? OWN[kind]!.one : OWN[kind]!.title, ...x, kind };
  };
  const twice = $derived(new Set((m?.apps ?? []).map((a) => a.title).filter((t, i, all) => t && all.indexOf(t) !== i)));
  /** Two apps with one title say their name too (E-1496). */
  const title = (app: string) => (twice.has(byName.get(app)?.title ?? "") ? `${byName.get(app)!.title} (${app})` : byName.get(app)?.title || ownAt(app)?.title || app);

  // Where each app runs; one that does not run just now stands where its data lies.
  const servers = $derived.by(() => {
    const list: { key: string; name: string; short?: string; size: number; apps: string[]; dead?: boolean; note?: string }[] = nodes.length ? nodes.filter((n) => !n.gone).map((n) => ({ key: `server/${n.name}`, name: `Server ${machineName(n.name)}`, short: machineName(n.name), size: n.memory, apps: [], dead: !n.ready && !n.planned, note: !n.ready && !n.planned ? "does not answer" : sizeOf(n.memory) })) : [{ key: "server/", name: "Your cell", size: 1, apps: [] }];
    for (const a of m?.apps ?? []) {
      const at = (nodes.find((n) => runs(n).includes(a.name)) ?? nodes.find((n) => n.apps.includes(a.name)))?.name ?? a.app.data?.machines?.[0];
      (list.find((x) => x.key === `server/${at}`) ?? list[Math.max(0, nodes.findIndex((n) => n.role === "server"))] ?? list[0]!).apps.push(a.name);
    }
    // What people run for themselves stands there in one: the memory is taken, whose it is stays out.
    for (const n of nodes) for (const [kind, x] of [["assistants", n.assistants], ["own", n.ownApps]] as const) if (x) list.find((v) => v.key === `server/${n.name}`)?.apps.push(`${kind}/${n.name}`);
    return list;
  });
  const full = $derived.by((): Record<string, number> => {
    const known = nodes.filter((n) => n.diskUsed !== undefined && n.disk), all = known.reduce((n, x) => n + x.disk, 0);
    return all ? { files: known.reduce((n, x) => n + x.diskUsed!, 0) / all } : {};
  });

  $effect(() => {
    if (!cap && sel.startsWith("server/")) void api.GET("/v0/capacity").then((r) => (cap = must(r))).catch(() => (missed = [...new Set([...missed, "cap" as const])]));
  });

  let mode = $state<"wire" | "flow">("wire");
  const VIA: Record<S["WiringLink"]["via"], string> = { ownDatabase: "keeps its data in", sharedDatabase: "shares its database with", model: "asks the model", platformApi: "asks the platform for its people", agent: "is worked on by", calls: "calls", tools: "uses the tools of" };

  // What is picked and what it is wired to: each end as its logo or sign, with what ran between them.
  type End = { app?: string; icon?: IconName; /** The names its logo may be filed under. */ logo?: string[]; text: string; amount?: string; bad?: boolean };
  const ICON: Record<string, IconName> = { db: "db", files: "files", mail: "mail", ai: "ai", know: "know", tools: "tools", net: "globe", lan: "lan", prov: "prov", mx: "mx", bk: "bk", login: "login" };
  const span = $derived(wiring ? { "1h": "in the last hour", "24h": "in 24 hours", "7d": "in 7 days", "30d": "in 30 days" }[wiring.range] : "");
  const first = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
  const ran = (app: string, key: string) => {
    const u = m?.measured.get(`${app}|${key}`);
    return u ? amount(u) : undefined;
  };
  type Fell = { key: string; label: string; apps: string[] };
  const info = $derived.by((): { title: string; app?: string; icon?: IconName; logo?: string[]; sub: string; ends: End[]; /** What becomes of its apps when it fails. */ fell?: Fell[]; end?: string } | null => {
    if (!m) return null;
    const v = nodes.find((n) => sel === `server/${n.name}`);
    if (v) {
      const here = servers.find((x) => x.key === sel)!.apps.filter((a) => byName.has(a)), dead = !v.ready && !v.planned;
      const fell = fates({ ...v, apps: [...new Set([...here, ...v.parts.filter((a) => byName.has(a))])] }, nodes, m.apps.map((a) => a.app), cap).filter((g) => g.key !== "stay");
      return { title: `Server ${machineName(v.name)}`, icon: "server", sub: [plural(here.length, "app"), v.memoryUsed ? `${sizeOf(v.memoryUsed)} of ${sizeOf(v.memory)} of memory` : `${sizeOf(v.memory)} of memory`].join(", "), ends: [], fell: dead ? [] : fell, end: dead || (fell.length && v.role !== "server") ? "" : ifFails(v, nodes, m.apps.map((a) => a.app), cap) };
    }
    const a = m.apps.find((x) => x.name === sel);
    if (a)
      return {
        title: a.title,
        app: a.name,
        sub: span ? `what ran ${span}` : "",
        ends: [
          a.signIn && a.web ? { icon: "login", text: "Sign-in" } : a.web ? { icon: "warn", text: "Open without the sign-in", bad: true } : { icon: "server", text: "No web page" },
          ...a.uses.map((k): End => ({ icon: ICON[k], text: m.services.find((x) => x.key === k)!.title, amount: ran(a.name, k) })),
          ...m.links
            .filter((l) => l.from === a.name || l.to === a.name)
            .map((l): End => ({ app: l.from === a.name ? l.to : l.from, text: l.from === a.name ? `${first(VIA[l.via])} ${title(l.to)}` : `${title(l.from)} ${VIA[l.via]} it`, amount: l.used && amount(l.used) })),
          ...nodes.filter((n) => n.parts.includes(a.name)).map((n): End => ({ icon: "server", text: `A part of it runs on Server ${machineName(n.name)}` })),
          ...a.out.map((k): End => ({ icon: ICON[k], text: m.world.find((w) => w.key === k)?.title ?? k })),
        ],
      };
    const o = ownAt(sel);
    if (o) return { title: o.title, icon: o.icon, sub: `${o.count} on this server, ${sizeOf(o.memory)} of memory`, ends: [] };
    const s = m.services.find((x) => x.key === sel);
    if (s) return { title: s.title, icon: ICON[s.key], sub: s.users.length ? s.metric : "No app uses it yet", ends: s.users.map((u) => ({ app: u, text: title(u), amount: ran(u, s.key) })) };
    const w = m.world.find((x) => x.key === sel);
    if (w) {
      const one = w.who?.length === 1 ? w.who[0]!.logo : undefined;
      return { title: w.title, icon: ICON[w.key], logo: one, sub: one || !w.who ? w.sub : "", ends: [...(one ? [] : (w.who ?? []).map((p): End => ({ logo: p.logo, icon: ICON[w.key], text: p.title }))), ...w.apps.map((u): End => ({ app: u, text: title(u) }))] };
    }
    if (sel === "login")
      return {
        title: "Sign-in",
        icon: "login",
        sub: [`one account for ${m.gate.web - m.gate.open} of ${plural(m.gate.web, "app")}`, m.gate.people && plural(m.gate.people, "person", "people")].filter(Boolean).join(", "),
        ends: m.apps.filter((x) => x.web && !x.signIn).map((x) => ({ app: x.name, text: `${x.title} is open without it`, bad: true })),
      };
    return null;
  });
  const busiest = $derived.by((): { from: string; to: End }[] => {
    if (!m) return [];
    const all = [
      ...[...m.measured].map(([k, u]) => ({ from: k.split("|")[0]!, u, to: { icon: ICON[k.split("|")[1]!], text: m.services.find((s) => s.key === k.split("|")[1])?.title ?? "" } as End })),
      ...m.links.flatMap((l) => (l.used ? [{ from: l.from, u: l.used, to: { app: l.to, text: title(l.to) } as End }] : [])),
    ];
    return all.sort((x, y) => y.u.count - x.u.count).slice(0, 3).map(({ from, u, to }) => ({ from, to: { ...to, amount: amount(u) } }));
  });
  /** What the list says under a name: only where something is with the app. */
  const noteOf = (app: string): { is: string; warn: boolean } | undefined => {
    const s = stateOf(app), a = m?.apps.find((x) => x.name === app);
    if (s) return { is: STATE_LABEL[s], warn: s === "need" || s === "work" };
    if (hung.some((x) => x.name === app)) return { is: "needs a look", warn: true };
    if (a?.web && !a.signIn) return { is: "without sign-in", warn: true };
    return a && twice.has(a.title) ? { is: a.name, warn: false } : undefined;
  };
  // Where each part of the map is run.
  const PLACE: Record<string, [string, string]> = {
    login: ["/access", "Access"], db: ["/databases", "Databases"], files: ["/storage", "Storage"], mail: ["/mail", "Mail"], ai: ["/ai", "AI"], know: ["/knowledge", "Knowledge"], tools: ["/agents", "Agents"],
    net: ["/in-and-out", "Network"], lan: ["/in-and-out", "Network"], prov: ["/ai", "AI"], mx: ["/mail", "Mail"], bk: ["/backups", "Backups"],
  };
  const place = (k: string): [string, string] | undefined => PLACE[k] ?? (k.startsWith("assistants/") ? PLACE.ai : k.startsWith("own/") ? ["/apps", "Apps"] : undefined) ?? (k.startsWith("server/") && k !== "server/" ? [`/machines/${k.slice(7)}`, machineName(k.slice(7))] : undefined) ?? (byName.has(k) ? [`/apps/${encodeURIComponent(k)}`, title(k)] : undefined);
  const down = $derived(m ? m.apps.filter((a) => stateOf(a.name) === "need") : []);
  /** They run, and still need somebody. */
  const hung = $derived(m ? m.apps.filter((a) => stuck(a.app)) : []);
  const looks = $derived([...down, ...hung]);
  const bare = $derived(m ? m.apps.filter((a) => a.web && !a.signIn) : []);
  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    const o = bare[0];
    return [
      !!o && {
        key: `bare/${bare.map((a) => a.name).join()}`,
        say: bare.length === 1 ? `${o.title} opens without the sign-in.` : `${bare.length} apps open without the sign-in.`,
        why: `Whoever reaches the address gets in${bare.length > 1 ? `: ${new Intl.ListFormat("en").format(bare.map((a) => a.title))}` : ""}. Fine for a public page only.`,
        yes: "Choose who may open it",
        href: place(o.name)![0],
      },
    ];
  });

  const head = $derived.by(() => {
    if (!m) return { title: "", sub: "", dot: "" as const };
    const n = m.apps.length, open = m.gate.open;
    return {
      title: !n ? "No app runs yet." : looks.length === 1 ? `${looks[0]!.title} needs a look.` : looks.length ? `${Word(looks.length)} apps need a look.` : "Everything is connected.",
      sub: n ? [`${plural(n, "app")}, one sign-in.`, open && `${plural(open, "app")} ${open === 1 ? "opens" : "open"} without the sign-in.`].filter(Boolean).join(" ") : "This is your cell. It is ready for you.",
      dot: down.length ? ("bad" as const) : open || hung.length ? ("warn" as const) : ("" as const),
    };
  });
</script>

{#snippet end(e: { app?: string; icon?: IconName; logo?: string[]; text?: string })}{@const known = e.logo && mark(e.logo)}{#if e.app}<AppIcon title={title(e.app)} mark={markOf(e.app)} size={22} />{:else if known}<AppIcon title={e.text ?? ""} mark={known} size={22} />{:else if e.icon}<span class="mt neu"><Icon name={e.icon} size={13} /></span>{/if}{/snippet}

{#if m}<Head title={head.title} sub={head.sub} dot={head.dot} about="Map" />{:else if !failed}<Waiting title="Drawing your cell" />{/if}

{#if failed}<Unread what="your cell" error={failed} stale={!!m} onretry={() => load()} />{/if}

{#if m && m.apps.length}
  <Front>
    {#snippet asks()}
      <Offers {offers} about="Map" max={1} />
      <AskBand title="Questions about how it fits?" placeholder="What do you want to know?" about="/map" suggest={["What breaks if I remove the shared database?", "Which app talks to the internet?"]} />
    {/snippet}
  <div class="dwrap bd">
    <div class="mbar">
      <div class="fchips" role="group" aria-label="What the lines show">
        {#each [["wire", "Connections"], ["flow", "Data flow"]] as [k, t] (k)}<button type="button" class:on={mode === k} aria-pressed={mode === k} onclick={() => (mode = k as "wire" | "flow")}>{t}</button>{/each}
      </div>
      <a class="lk jobs" href="/jobs">What your apps do ›</a>
    </div>
    <div class="mapwrap" {@attach holds("map", whole)}>
{#if whole}<Land {m} {servers} {full} {sel} {ownAt} hung={hung.map((a) => a.name)} flow={mode === "flow"} icons={ICON} {markOf} {stateOf} onpick={(k) => (sel = k)} onopen={(k) => place(k) && onnavigate(place(k)![0])} />{:else}<div class="room"></div>{/if}
      <div class="say" aria-live="polite">
        {#if info}
          <div class="info">
            <span class="it">{@render end(info)}<b>{info.title}</b>{#if info.sub}<small>{info.sub}</small>{/if}</span>
            {#if info.ends.length}<ul>{#each info.ends as e, i (i)}<li class:bad={e.bad} style:--i={i}>{@render end(e)}{e.text}{#if e.amount}<small>{e.amount}</small>{/if}</li>{/each}</ul>{/if}
            {#if info.fell?.length || info.end}
              <div class="fell">
                <b>If it fails</b>
                {#each info.fell ?? [] as g (g.key)}<p><span>{g.label}</span><span class="ic">{#each g.apps as a (a)}<button type="button" title={title(a)} aria-label={title(a)} onclick={() => (sel = a)}><AppIcon title={title(a)} mark={markOf(a)} size={26} /></button>{/each}</span></p>{/each}
                {#if info.end}<p>{info.end}</p>{/if}
              </div>
            {/if}
            <div class="ia">
              {#if place(sel)}<a class="b p" href={place(sel)![0]}>{#if place(sel)![0] === "/ai"}Open AI{:else}Open {place(sel)![1]}{/if}</a>{/if}
              {#if ask.can}<button type="button" class="b" onclick={() => ask.open(`What breaks if ${info.title} is gone, and what does it depend on?`, "Map")}>Ask about it</button>{/if}
              <button type="button" class="b" onclick={() => (sel = "")}>Show all</button>
            </div>
          </div>
        {:else if mode === "flow"}
          <div class="info">
            <span class="it"><b>{busiest.length ? "Busiest" : "Nothing was measured"}</b><small>{span}</small></span>
            {#if busiest.length}<ul>{#each busiest as x, i (i)}<li style:--i={i}>{@render end({ app: x.from })}{title(x.from)}<i class="to" aria-label="to"></i>{@render end(x.to)}{x.to.text}<small>{x.to.amount}</small></li>{/each}</ul>{/if}
          </div>
        {:else}
          <!-- The same as in the picture, to read and for the keyboard. -->
          <div class="all">
            {#each servers as v (v.key)}
              <section>
                <button type="button" class="nm" onclick={() => (sel = v.key)}><b>{v.name}</b><small>{v.dead ? "does not answer" : v.apps.some((a) => byName.has(a)) ? plural(v.apps.filter((a) => byName.has(a)).length, "app") : "no app yet"}</small></button>
                {#if v.apps.length}<div class="nl">{#each v.apps as a (a)}{@const o = ownAt(a)}<button type="button" onclick={() => (sel = a)}>{#if o}<i class="mt neu"><Icon name={o.icon} size={15} /></i><span>{o.count} {o.title}</span>{:else}<AppIcon title={title(a)} mark={markOf(a)} size={26} /><span>{byName.get(a)?.title || title(a)}{#if noteOf(a)}<small class:warn={noteOf(a)!.warn}>{noteOf(a)!.is}</small>{/if}</span>{/if}</button>{/each}</div>{/if}
              </section>
            {/each}
            <section>
              <span class="nm"><b>Shared by all</b></span>
              <div class="nl">{#each m.services as x (x.key)}<button type="button" onclick={() => (sel = x.key)}><i class="mt neu"><Icon name={ICON[x.key]!} size={15} /></i><span>{x.title}</span></button>{/each}</div>
            </section>
            {#if m.world.length}
              <section>
                <span class="nm"><b>Outside</b></span>
                <div class="nl">{#each m.world as x (x.key)}<button type="button" onclick={() => (sel = x.key)}><i class="mt neu"><Icon name={ICON[x.key]!} size={15} /></i><span>{x.title}</span></button>{/each}</div>
              </section>
            {/if}
          </div>
        {/if}
      </div>
    </div>
    {#if gone.length}
      <p class="small lg-m">I could not read everything just now ({gone.join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>
      {#if m.problems.length}<details class="small lg-m"><summary class="lk">Details</summary>{m.problems.join("; ")}</details>{/if}
    {/if}
  </div>
  </Front>
{:else if apps}
  <div class="dgrid of">
    <First title="Your first app lands in here" why="Then you see at a glance who gets in, which apps work together and what leaves your cell." label={`Your cell, still without an app${people.length ? `, with ${plural(people.length, "person", "people")} in it` : ""}.`}>
      {#snippet picture()}<LivingCell apps={[]} {people} mood="happy" awake label="" />{/snippet}
      <a class="b p" href="/catalog">Find the first app</a>
    </First>
    <AskBand title="Not sure what you need?" placeholder="What does your company do?" about="Map" suggest={["We need shared files and calendars", "What do companies like ours start with?"]} />
  </div>
{/if}

<style>
  .of {
    margin-top: var(--s8);
    padding-bottom: 0;
  }
  .of:empty {
    margin-top: 0;
  }
  .mbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s4);
    align-items: center;
    margin: 0 0 var(--s2);
  }
  .fchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: var(--s2) 0;
  }
  .jobs {
    margin-left: auto;
    font-size: var(--t-sm);
  }
  .fchips button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--ink);
    background: var(--raised);
    white-space: nowrap;
    cursor: pointer;
  }
  .fchips button:hover {
    color: var(--ink);
  }
  .fchips button.on {
    background: var(--primary);
    color: var(--on-primary);
  }
  .mapwrap {
    background: var(--surface);
    border-radius: var(--r-lg);
    box-shadow: var(--shadow-sm);
    position: relative;
    overflow: clip;
  }
  .room {
    height: 616px;
  }
  @media (max-width: 720px) {
    .room {
      height: 340px;
    }
  }
  .all {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 260px), 1fr));
    gap: var(--s5) var(--s6);
    padding: var(--s4) var(--s5) var(--s5);
  }
  .nm {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-height: 32px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
  }
  button.nm {
    cursor: pointer;
  }
  .nm b {
    font-weight: 600;
  }
  .nm small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ic {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .ic button {
    display: grid;
    place-items: center;
    padding: 0;
    border: 0;
    background: none;
    cursor: pointer;
  }
  .nl {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(118px, 1fr));
    gap: 2px 10px;
  }
  .nl button {
    display: flex;
    align-items: center;
    gap: 9px;
    min-width: 0;
    min-height: 36px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
  }
  .nl button:hover {
    color: var(--link);
  }
  .nl button > span:last-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .nl small {
    display: block;
    overflow: hidden;
    text-overflow: ellipsis;
    font-size: var(--t-cap);
    line-height: 1.25;
    color: var(--mute);
  }
  .nl small.warn {
    color: var(--warn-ink);
  }
  .nl .mt {
    flex: none;
    width: 26px;
    height: 26px;
    border-radius: 7px;
    background: var(--tint-ink);
  }
  .fell {
    display: grid;
    gap: var(--s2);
  }
  .fell b {
    font-weight: 600;
  }
  .fell p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 14px;
    margin: 0;
  }
  .info {
    display: grid;
    gap: var(--s3);
    padding: 0 var(--s5) var(--s5);
    font-size: var(--t-sm);
  }
  .it {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 10px;
  }
  .it b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .info small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .info .mt {
    width: 22px;
    height: 22px;
    border-radius: 6px;
  }
  .info ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .info li {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    padding: 4px 12px 4px 5px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .info li.bad {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent);
  }
  .to {
    width: 22px;
    height: 2px;
    border-radius: 1px;
    background: linear-gradient(90deg, transparent, var(--ink));
  }
  :global(:root[data-lv]) .to {
    background: linear-gradient(90deg, transparent, var(--g1), var(--g2));
  }
  @media (prefers-reduced-motion: no-preference) {
    .info li {
      animation: pop 0.25s calc(var(--i) * 30ms) var(--ease) backwards;
    }
  }
  .ia {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: var(--s3);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  @media (max-width: 720px) {
    /* What was tapped says what it is wired to without leaving the picture. */
    .say:has(.info) {
      position: sticky;
      bottom: 0;
    }
    .info {
      max-height: 46svh;
      overflow-y: auto;
      padding: var(--s4);
      border-radius: var(--r-lg) var(--r-lg) 0 0;
      background: color-mix(in oklch, var(--raised) 88%, transparent);
      backdrop-filter: blur(18px);
    }
  }
</style>
