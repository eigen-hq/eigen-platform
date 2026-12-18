<script lang="ts">
  // In and out (E-511, E-552, E-577): one sentence on what gets into the
  // cell and what leaves it, the house as the picture, then a card per way
  // across its walls. Each thing opens its detail; an admin answers a new
  // outside place right at the top. Auditors read everything and change
  // nothing.
  import { api, ApiError, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { appOfUse, audience, counted, exitKinds, hostLogo, money, nameOf, picture, places, providerLogo, providerPlace, providerTitle, summary, tokens, useKind, wayIn, type BApp, type BExit, type BProvider } from "../../lib/boundary";
  import { headline, obj } from "../../lib/change";
  import { doors, headOf, iconOf, idleOut, open as openToAll, outside, shortHost, skipped } from "../../lib/inout";
  import { names } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { failureAsk } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Crossing, { type Inside } from "../../ds/viz/Crossing.svelte";
  import Tiles, { type Tile } from "../../ds/viz/Tiles.svelte";
  import { decided, waits } from "../backups/shared";
  import AppEdge from "./AppEdge.svelte";
  import Hosts from "./Hosts.svelte";
  import Outside from "./Outside.svelte";
  import PlaceSheet from "./Place.svelte";
  import type { PageProps } from "../page";

  let { admin }: PageProps = $props();

  type S = components["schemas"];
  let b = $state<S["Boundary"] | null>(null);
  let apps = $state<S["App"][]>([]);
  let changes = $state<S["ChangeRequest"][]>([]);
  let failed = $state<unknown>(null);
  // Web access for agents: admins only; an auditor's read is refused and the row stays away.
  let web = $state<boolean | null>(null);
  let webFailed = $state<unknown>(null);

  async function load() {
    const [rb, ra, rw, rc] = await Promise.allSettled([api.GET("/v0/boundary").then(must), api.GET("/v0/apps").then(must), admin ? api.GET("/v0/web-access").then(must) : Promise.resolve(null), api.GET("/v0/changes").then(must)]);
    if (rb.status === "fulfilled") (b = rb.value), (failed = null);
    else failed = rb.reason;
    // The apps only give the logos, the changes only the last line; the page stands without them.
    if (ra.status === "fulfilled") apps = ra.value;
    if (rc.status === "fulfilled") changes = rc.value;
    if (rw.status === "fulfilled") (web = rw.value?.enabled ?? null), (webFailed = null);
    else if (!(rw.reason instanceof ApiError && rw.reason.problem.code === "forbidden")) webFailed = rw.reason;
  }
  $effect(() => {
    load();
  });

  const head = $derived(b ? headOf(b) : null);
  $effect(() => dots.set("/in-and-out", head?.dot || undefined));

  const appMark = (name: string) => {
    const a = apps.find((x) => x.name === name);
    return mark(a ? logoKeys(a) : [name]);
  };
  const said = $derived(b ? summary(b) : []);
  const net = $derived(b ? places(b) : null);
  const all = $derived(b ? outside(b) : []);
  const pic = $derived(b ? picture(b) : { items: [], lines: [] });
  const providers = $derived((b?.models.providers ?? []).filter((p) => p.inside || counted(p).length));
  const ways = $derived(exitKinds.map((k) => ({ ...k, es: (b?.exits ?? []).filter((e) => e.kind === k.kind) })).filter((k) => k.es.length));
  const assistants = $derived((b?.exits ?? []).filter((e) => e.kind === "assistant"));
  const support = $derived((b?.exits ?? []).filter((e) => e.kind === "support"));
  const ported = $derived((b?.apps ?? []).filter(skipped));
  const sortedApps = $derived(b ? doors(b) : []);
  const times = (n: number) => `${(n >= 1000 ? Math.round(n / 100) * 100 : n).toLocaleString("en")}x this week`;
  const waySub = (k: { label: string; es: BExit[] }) => (k.es.every((e) => e.encrypted) ? "encrypted" : k.es.length > 1 ? plural(k.es.length, "way") : k.es[0]!.name === k.label ? "" : k.es[0]!.name);
  const exitMark = (e: BExit) => mark([e.service ?? "", ...(e.host ? hostLogo(e.host) : []), e.name].filter(Boolean));

  // The house: who gets in, the apps, and what lies outside, up to fifteen things.
  const inn = $derived<Tile[]>(pic.items.filter((i) => i.side === "in").map((i) => ({ id: i.id, label: i.label, sub: i.sub, icon: iconOf(i.icon), mark: i.logo?.length ? mark(i.logo) : undefined, warn: i.tone === "warn" })));
  const seen = $derived.by(() => {
    const room = Math.max(4, 14 - providers.filter((p) => !p.inside).length - ways.length);
    return all.length > room + 1 ? all.slice(0, room) : all;
  });
  const out = $derived<Tile[]>([
    ...seen.map((p) => ({ id: `out:host:${p.host}`, label: shortHost(p.host), full: p.host, sub: times(p.lookups + p.refused), icon: "globe" as const, mark: mark(hostLogo(p.host)), warn: p.fresh, badge: p.fresh ? "New" : undefined })),
    ...(all.length > seen.length ? [{ id: "out:internet", label: `${all.length - seen.length} more`, sub: "places", icon: "net" as const }] : []),
    ...providers.filter((p) => !p.inside).map((p) => ({ id: `out:provider:${p.name}`, label: providerTitle(p), sub: "AI models", icon: "spark" as const, mark: mark(providerLogo(p)) })),
    ...ways.map((k) => ({ id: `out:${k.kind}`, label: k.label, sub: waySub(k), icon: iconOf(k.icon), mark: exitMark(k.es[0]!) })),
  ]);
  const inside = $derived<Inside[]>(
    (b?.apps ?? []).map((a) => ({
      id: `app:${a.name}`,
      title: a.title,
      mark: appMark(a.name),
      warn: openToAll(a) || a.hosts.some((h) => h.new),
      from: pic.lines.filter((l) => l.to === `app:${a.name}`).map((l) => l.from),
      to: [
        ...new Set([
          ...a.hosts.map((h) => (seen.some((p) => p.host === h.host) ? `out:host:${h.host}` : "out:internet")),
          ...(b?.models.providers ?? []).filter((p) => p.users.some((u) => appOfUse(u) === a.name)).map((p) => `out:provider:${p.name}`),
          ...ways.filter((k) => k.es.some((e) => e.who?.some((w) => w === a.title || w === a.name))).map((k) => `out:${k.kind}`),
        ]),
      ],
    })),
  );
  const reachWords = { internet: "Reached from the internet", network: "Reached from your network only", none: "Reached from nowhere outside" } as const;

  // The app pressed in the house: it stays lit, and a line says what it does.
  let picked = $state("");
  const lit = $derived(b?.apps.find((a) => `app:${a.name}` === picked));

  // The detail one click deeper: a thing of the picture or a card's id.
  let shown = $state("");
  const app = $derived(b && shown.startsWith("app:") ? b.apps.find((a) => `app:${a.name}` === shown) : undefined);
  const place = $derived(shown.startsWith("out:host:") ? all.find((p) => `out:host:${p.host}` === shown) : undefined);
  const provider = $derived(b && shown.startsWith("out:provider:") ? b.models.providers.find((p) => `out:provider:${p.name}` === shown) : undefined);
  const kind = $derived(exitKinds.find((k) => shown === `out:${k.kind}`)?.kind ?? (shown === "in:assistants" ? "assistant" : shown === "in:support" ? "support" : undefined));
  const reached = $derived(b && shown.startsWith("in:") ? pic.lines.filter((l) => l.from === shown && l.to.startsWith("app:")).flatMap((l) => b!.apps.find((a) => `app:${a.name}` === l.to) ?? []) : []);
  const item = $derived(pic.items.find((i) => i.id === shown));
  const close = () => (shown = "");

  // What a new outside place waits for, by app: an admin says it is expected.
  let marked = $state<Record<string, number>>({});
  let tried = $state<Record<string, unknown>>({});
  let busy = $state("");
  const fresh = $derived((net?.apps ?? []).map((a) => ({ a, hosts: a.hosts.filter((h) => h.new).map((h) => h.host) })).filter((x) => x.hosts.length && !marked[x.a.name]));
  const answered = $derived((net?.apps ?? []).filter((a) => marked[a.name]));
  async function expect(a: BApp, hosts: string[]) {
    busy = a.name;
    delete tried[a.name];
    try {
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { params: { path: { name: a.name } }, body: { hosts: [...a.expected, ...hosts] } }));
      marked[a.name] = hosts.length;
      load();
    } catch (e) {
      tried[a.name] = e;
    } finally {
      busy = "";
    }
  }

  async function setWeb(on: boolean) {
    webFailed = null;
    try {
      web = must(await api.PUT("/v0/web-access", { body: { enabled: on } })).enabled;
    } catch (e) {
      webFailed = e;
    }
  }

  // What the platform's own parts are, by the label of their pods.
  const PART: Record<string, string> = {
    "cell-models": "The model gateway",
    "cell-api": "The platform's API",
    "cell-agent": "The agents",
    "cell-mail": "The mail server",
    "cell-backup-gateway": "Backups",
    "cell-names": "The cell's address",
    "cell-search": "Web search",
    cell: "Other parts of the cell",
  };
  const useTitle = (u: BProvider["users"][number]) => (u.kind === "app" || u.kind === "own" ? (b?.apps.find((a) => a.name === appOfUse(u))?.title ?? u.name) : u.kind === "person" && b ? nameOf(b, u.name) : u.name);
  const exitNote = (e: BExit) =>
    [e.data, e.region && `region ${e.region}`, e.who?.length && (e.kind === "assistant" ? `of ${e.who.map((w) => (b ? nameOf(b, w) : w)).join(", ")}` : e.kind === "support" ? `let in by ${e.who.join(", ")}` : `used by ${e.who.join(", ")}`), e.until && `until ${new Date(e.until).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}`].filter(Boolean).join(" · ");
  const opened = (a: BApp) => (openToAll(a) ? "no sign-in" : a.kind ? "no web page" : !a.mayOpen.length ? "nobody yet" : a.signedIn ? `${a.signedIn.length} of ${a.mayOpen.length} people` : a.owner && b ? `${nameOf(b, a.owner).split(" ")[0]}'s own` : plural(a.mayOpen.length, "person", "people"));
  const toks = $derived(Math.max(1, ...providers.map((p) => p.input + p.output)));

  // The changes of this place: who may open an app, from where, and what it reaches.
  const did = $derived(changes.filter((c) => ["isolate", "reconnect"].includes(c.action) || (c.action === "update" && (["reach", "groups", "ports"].some((k) => k in obj(obj(c.patch).access)) || ["internet", "outbound", "models"].some((k) => k in obj(obj(c.patch).needs))))));
  const latest = $derived([...did].sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);

  const setReach = async (a: BApp, reach: "anyone" | "signedIn" | "network") => {
    const c = await decided(must(await api.PUT("/v0/apps/{name}/reach", { params: { path: { name: a.name } }, body: { reach, reason: `${a.title}: ${reach === "signedIn" ? "the cell's sign-in first" : "as it was before"}, on In and out` } })));
    await load();
    return waits(c);
  };
  const setNet = async (list: BApp[], on: boolean) => {
    let waiting = 0;
    for (const a of list) if (waits(await decided(must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { needs: { internet: on } }, reason: on ? `${a.title} may reach the internet again` : `${a.title} looked up nothing on the internet for a week` } }))))) waiting++;
    await load();
    return waiting > 0;
  };
  const offers = $derived.by((): (Offer | false)[] => {
    if (!b || !admin) return [];
    const wide = b.apps.find((a) => openToAll(a) && a.reach === "anyone" && !a.owner && !a.copyOf);
    const idle = idleOut(b);
    const one = idle.length === 1;
    return [
      !!wide && {
        key: `open:${wide.name}`,
        say: `${wide.title} opens without a sign-in.`,
        why: `Anyone who has the link gets in${b.reach === "internet" ? ", from anywhere in the world" : ""}. I can put the cell's sign-in in front: your people sign in once, everyone else stays out. If it is meant for the public, leave it.`,
        yes: "Ask for the sign-in",
        run: async () => ((await setReach(wide, "signedIn")) ? { said: "Asked for. It holds once someone says yes under Changes.", href: "/changes", label: "Changes" } : { said: `Done. ${wide.title} asks for the sign-in now.`, undo: async () => void (await setReach(wide, "anyone")) }),
      },
      idle.length > 0 && {
        key: `idle:${idle.map((a) => a.name).join(",")}`,
        say: `${names(idle.map((a) => a.title))} may reach the internet, but did not go there all week.`,
        why: `What an app cannot reach, nobody can misuse it for. I can close the internet for ${one ? "it" : "them"}; if ${one ? "it needs" : "one needs"} it later, you open it again with one press.`,
        yes: one ? "Close it" : "Close it for them",
        run: async () => ((await setNet(idle, false)) ? { said: "Asked for. It holds once someone says yes under Changes.", href: "/changes", label: "Changes" } : { said: `Closed. ${names(idle.map((a) => a.title))} ${one ? "reaches" : "reach"} nothing on the internet now.`, undo: async () => void (await setNet(idle, true)) }),
      },
    ];
  });
</script>

{#snippet logo(name: string, title: string)}<AppIcon {title} mark={appMark(name)} size={32} />{/snippet}
{#snippet icon(n: IconName)}<span class="mt neu"><Icon name={n} size={17} /></span>{/snippet}
{#snippet appTiles(list: BApp[])}<Tiles items={list.map((a) => ({ id: `app:${a.name}`, label: a.title, sub: opened(a), mark: appMark(a.name), warn: openToAll(a) }))} onpick={(id) => (shown = id)} />{/snippet}

{#snippet exitRow(e: BExit)}
  {@const m = exitMark(e)}
  <div class="prow">
    {#if m}<AppIcon title={e.name} mark={m} size={32} />{:else}{@render icon(e.kind === "assistant" ? "spark" : e.kind === "support" ? "chat" : iconOf(exitKinds.find((k) => k.kind === e.kind)?.icon ?? ""))}{/if}
    <span class="nm">{e.name}<small>{exitNote(e)}</small></span>
    <span class="tr">{#if e.encrypted}<Ok text="encrypted" />{:else if e.lastUsed}<time>{ago(e.lastUsed)}</time>{/if}</span>
  </div>
{/snippet}

{#if failed && !b}
  <Head title="In and out" sub="I could not read who gets in and what leaves." dot="bad" />
  <div class="dwrap top"><Failure error={failed} doing="reading who gets in and what leaves" onretry={load} /></div>
{:else if !b || !head}
  <Head title="In and out" sub="Reading who gets in and what leaves …" />
{:else}
  <Head title={head.title} sub={said.slice(0, 2).join(" ")} dot={head.dot} about="In and out" />
  {#if b.problems.length}<p class="miss">Part of this is missing, because a part of the cell did not answer: {b.problems.join("; ")}. <button class="lk" onclick={load}>Try again</button></p>{/if}

  {#if admin && (fresh.length || answered.length)}
    <Need>
      {#each answered as a (a.name)}
        <Row title={a.title} note="Thanks. I will not ask about {marked[a.name] === 1 ? 'this place' : 'these places'} again.">{#snippet lead()}{@render logo(a.name, a.title)}{/snippet}{#snippet trail()}<Ok text="expected" />{/snippet}</Row>
      {/each}
      {#each fresh as { a, hosts } (a.name)}
        <Row title="{a.title} reached {hosts.length === 1 ? 'a new place' : `${hosts.length} new places`}" note="{hosts.slice(0, 3).join(', ')}{hosts.length > 3 ? ` and ${hosts.length - 3} more` : ''}. It never went there before.">
          {#snippet lead()}{@render logo(a.name, a.title)}{/snippet}
          {#snippet trail()}
            <button class="b p" disabled={busy === a.name} onclick={() => expect(a, hosts)}>It's expected</button>
            <button class="b" onclick={() => (shown = hosts.length === 1 ? `out:host:${hosts[0]}` : `app:${a.name}`)}>Look</button>
            {#if ask.can}<button class="b" onclick={() => ask.open(failureAsk([`${a.title} (app ${a.name}) looked up ${hosts.length === 1 ? "a place" : "places"} on the internet it never reached before:`], hosts.join("\n"), "Why does it reach them, and is that expected for this app?"), `${a.title}, In and out`, true)}>Ask</button>{/if}
          {/snippet}
        </Row>
        {#if tried[a.name]}<Failure error={tried[a.name]} doing="marking new places expected for {a.title}" onretry={() => expect(a, hosts)} />{/if}
      {/each}
    </Need>
  {/if}

  <div class="dwrap top">
    <section class="dsec">
      <div class="ch"><span class="ct"><Icon name="home" /><span>Your cell's edge</span></span><span class="cap2">{reachWords[b.reach]}</span></div>
      <Crossing {inn} apps={inside} {out} {picked} label="Your cell" sub={plural(b.apps.length, "app")} onapp={(id) => (picked = id)} onopen={(id) => (shown = id)} />
      {#if lit}
        <div class="strip">
          {@render logo(lit.name, lit.title)}
          <p><b>{lit.title}</b><small>{audience(b, lit)}. {lit.internet ? (lit.hosts.length ? `It looked up ${plural(lit.hosts.length, "place")} this week.` : "It may reach the internet, but did not this week.") : "It reaches nothing outside."}</small></p>
          <button class="b" onclick={() => (shown = picked)}>Details</button>
        </div>
      {:else}<p class="hint">Press an app to see who gets to it and where it goes.</p>{/if}
    </section>
  </div>

  <div class="dgrid">
    <Offers {offers} about="In and out" />

    <Section icon="team" title="Who opens your apps" statement={said[0] ?? ""} caption="How many of the people who may open an app did so in the last 30 days.">
      {@render appTiles(sortedApps.slice(0, 8))}
      {#if sortedApps.length > 8}<div class="pline0 end"><button class="lk" onclick={() => (shown = "all-apps")}>All {sortedApps.length} apps ›</button></div>{/if}
    </Section>

    <Section icon="ai" title="AI providers" statement={said[1] ?? ""} caption="Counted by the cell's model gateway this month. What was sent is never kept for this page.">
      {#each providers as p, i (p.name)}
        {@const m = p.inside ? undefined : mark(providerLogo(p))}
        <button type="button" class="prow sr" onclick={() => (shown = `out:provider:${p.name}`)}>
          {#if m}<AppIcon title={providerTitle(p)} mark={m} size={32} />{:else}{@render icon(p.inside ? "server" : "spark")}{/if}
          <span class="nm">{providerTitle(p)}<small>{providerPlace(p)}</small><span class="bar"><i class:in={p.inside} style:--w="{Math.max(1, ((p.input + p.output) / toks) * 100)}%" style:--j={i}></i></span></span>
          <span class="tr">{#if !p.inside && !p.country && p.name}<span class="nw">Country?</span>{/if}<time>{p.inside ? "free" : money(p.cost, b.models.currency)}</time></span>
        </button>
      {:else}
        <p class="small">No app, agent or person used a model this month.</p>
      {/each}
    </Section>

    <Section icon="net" title="The internet" statement={said[2] ?? ""} caption="The names apps look up before they connect; the bigger, the more often. An app that connects by address alone is not seen." wide>
      {#if all.length}
        {@const most = Math.max(...all.map((p) => p.lookups + p.refused), 1)}
        <div class="bub">
          {#each all.slice(0, 28) as p, i (p.host)}
            {@const m = mark(hostLogo(p.host))}
            {@const size = 34 + Math.sqrt((p.lookups + p.refused) / most) * 50}
            <button type="button" class:new={p.fresh} title="{p.host}, {times(p.lookups + p.refused)}" aria-label="{p.host}, {times(p.lookups + p.refused)}{p.fresh ? ', new' : ''}" style:--s="{size}px" style:--j={i} onclick={() => (shown = `out:host:${p.host}`)}>{#if m}<AppIcon title={p.host} mark={m} size={Math.round(size * 0.56)} />{:else}<b>{p.host.replace(/^www\./, "").slice(0, 1).toUpperCase()}</b>{/if}</button>
          {/each}
        </div>
      {/if}
      {#if all.length}<div class="pline0 end"><button class="lk" onclick={() => (shown = "out:internet")}>Every place, by app ›</button></div>{/if}
    </Section>

    <Section icon="out" title="Other ways out" statement={ways.length ? `${plural(ways.reduce((n, k) => n + k.es.length, 0), "other way", "other ways")} out, each named here.` : "Nothing else leaves the cell."} caption="Backups, mail, warning channels, outside agents and tools, and the services that sign in with your accounts.">
      <Tiles items={ways.map((k) => ({ id: `out:${k.kind}`, label: k.label, sub: waySub(k), icon: iconOf(k.icon), mark: exitMark(k.es[0]!) }))} onpick={(id) => (shown = id)} />
      {#if web !== null}
        <div class="prow">
          {@render icon("search")}
          <span class="nm">Agents read the web<small>{web ? "They search and read pages through the cell's own search engine, without an account anywhere." : "Off: agents work with what the cell knows."}</small></span>
          <span class="tr"><Seg label="Web access for agents" options={[["off", "Off"], ["on", "On"]]} bind:value={() => (web ? "on" : "off"), (v) => setWeb(v === "on")} /></span>
        </div>
      {/if}
      {#if webFailed}<Failure error={webFailed} doing="reading or changing web access for agents" onretry={load} />{/if}
    </Section>

    <Section icon="login" title="Also let in" statement={[assistants.length && plural(assistants.length, "person's assistant", "people's assistants"), support.length && plural(support.length, "person from support", "people from support"), ported.length && plural(ported.length, "app with open ports", "apps with open ports")].filter(Boolean).join(", ") || "Nobody else gets in."} caption="Assistants work with their person's rights. Ports and extra names skip the sign-in for devices and programs.">
      <Tiles
        items={[
          ...(assistants.length ? [{ id: "in:assistants", label: "Assistants", sub: `of ${names(assistants.flatMap((e) => (e.who ?? []).map((w) => nameOf(b!, w).split(" ")[0]!)))}`, icon: "spark" as const }] : []),
          ...(support.length ? [{ id: "in:support", label: "Support", sub: "right now", icon: "chat" as const, warn: true }] : []),
          ...ported.map((a) => ({ id: `app:${a.name}`, label: a.title, sub: plural(a.ports.length + a.names.length, "door"), mark: appMark(a.name) })),
        ]}
        onpick={(id) => (shown = id)}
      />
      {#if admin}
        <button type="button" class="prow sr" onclick={() => (shown = "outside")}>
          {@render icon("desktop")}
          <span class="nm">Laptops, servers and tools<small>What may connect from outside, each closed until you open it for one</small></span>
        </button>
      {/if}
    </Section>

    <AskBand title="Worried about what leaves?" sub="Ask who gets in, what goes out, or why an app reached a place." placeholder="What do you want to know?" about="In and out" suggest={["Who can open our apps from outside?", "What do we send to AI providers?", "Which apps reach the internet?"]} />

    {#if latest}<Last text="Latest here: {headline(latest, apps.find((a) => a.name === latest.app)?.title ?? latest.app)}, {ago(latest.createdAt)}" label="who gets in and what leaves" {did} />{/if}
  </div>

  {#if app}
    <Sheet title={app.title} icon="apps" wide onclose={close}>
      {#snippet lead()}<AppIcon title={app.title} mark={appMark(app.name)} size={32} />{/snippet}
      {#key app.name}<AppEdge {b} a={app} {admin} onchanged={load} />{/key}
    </Sheet>
  {:else if place}
    {#key place.host}<PlaceSheet p={place} {b} {admin} {appMark} part={(n) => PART[n] ?? n} onchanged={load} onapp={(n) => (shown = `app:${n}`)} onclose={close} />{/key}
  {:else if provider}
    {@const groups = Object.entries(useKind).map(([k, label]) => ({ label, users: provider.users.filter((u) => u.kind === k) })).filter((g) => g.users.length)}
    <Sheet title={providerTitle(provider)} icon="ai" wide onclose={close}>
      <p class="says">{providerPlace(provider)}. {tokens(provider.input)} tokens in, {tokens(provider.output)} out this month, {provider.inside ? "free: the cell runs these models itself" : `${money(provider.cost, b.models.currency)} at your cell's prices${provider.unpriced.length ? `, without ${provider.unpriced.join(", ")}, which has no price` : ""}`}.</p>
      {#if !provider.inside && !provider.country && provider.name}<p class="says wn">The cell does not know where {provider.name} processes data. Ask the provider, and read its data processing terms.</p>{/if}
      {#each groups as g (g.label)}
        <div class="lg-d">{g.label}</div>
        {#each g.users as u (u.kind + u.name)}
          {@const an = appOfUse(u)}
          {#if an}
            <button type="button" class="prow sr" onclick={() => (shown = `app:${an}`)}>
              {@render logo(an, useTitle(u))}
              <span class="nm">{useTitle(u)}<small>{u.data} · {u.models.join(", ")}</small></span>
              <span class="tr"><time>{tokens(u.input + u.output)} tokens · {provider.inside ? "free" : money(u.cost, b.models.currency)}</time></span>
            </button>
          {:else}
            <div class="prow">
              {@render icon(u.kind === "agent" ? "robot" : u.kind === "person" ? "user" : u.kind === "key" ? "key" : "know")}
              <span class="nm">{useTitle(u)}<small>{u.data} · {u.models.join(", ")}</small></span>
              <span class="tr"><time>{tokens(u.input + u.output)} tokens · {provider.inside ? "free" : money(u.cost, b.models.currency)}</time></span>
            </div>
          {/if}
        {/each}
      {:else}
        <p class="says">Nobody used it this month.</p>
      {/each}
      <p class="small">To move an app to another model, open the app.</p>
      <Tech cells={[["Provider", provider.name || "none named"], ["Kind", provider.kind], ["Address", provider.host ?? "–"], ["Models", provider.models.join(", ") || "–"]]} />
    </Sheet>
  {:else if shown === "out:internet" && net}
    <Sheet title="The internet" icon="net" wide onclose={close}>
      <p class="says">The places apps and the platform looked up in the last 7 days. Open an app to mark a place expected, cut its internet or ask about it.</p>
      {#each net.apps as a (a.name)}
        <div class="lg-d"><button class="lk" onclick={() => (shown = `app:${a.name}`)}>{a.title}</button> · {a.internet ? "may reach the internet" : "reaches nothing outside"}</div>
        <Hosts hosts={a.hosts} from={b.lookups.from} />
      {/each}
      {#each b.platform.filter((p) => p.hosts.length) as part (part.part)}
        <div class="lg-d">{PART[part.part] ?? part.part} · the platform itself</div>
        <Hosts hosts={part.hosts} from={b.lookups.from} />
      {/each}
    </Sheet>
  {:else if kind}
    {@const label = kind === "assistant" ? "People's assistants" : kind === "support" ? "Support" : (exitKinds.find((k) => k.kind === kind)?.label ?? "")}
    <Sheet title={label} icon={kind === "assistant" || kind === "support" ? "login" : "out"} onclose={close}>
      {#each b.exits.filter((e) => e.kind === kind) as e, i (i)}{@render exitRow(e)}{/each}
      {#if kind === "support"}<p class="small">Support staff reach the console until their access ends.</p>{:else if kind === "assistant"}<p class="small">An assistant works in the cell with its person's rights. Each person signs theirs out on their own page.</p>{/if}
      {@const at = b.exits.filter((e) => e.kind === kind && e.host).map((e) => [e.name, e.host!] as [string, string])}
      {#if at.length}<Tech cells={at} />{/if}
    </Sheet>
  {:else if shown === "all-apps" || (item && item.side === "in")}
    {@const list = shown === "all-apps" ? sortedApps : reached}
    <Sheet title={shown === "all-apps" ? "Your apps" : (item?.label ?? "")} icon="team" wide onclose={close}>
      {#if shown === "in:anyone"}<p class="says wn">These apps have no sign-in: anyone who has the link opens them {b.reach === "internet" ? "from anywhere on the internet" : "from your network"}. Anything private needs the cell's sign-in or the app's own.</p>{/if}
      {#each list as a (a.name)}
        <button type="button" class="prow sr" onclick={() => (shown = `app:${a.name}`)}>
          {@render logo(a.name, a.title)}
          <span class="nm">{a.title}<small>{audience(b, a)} · {wayIn(a, b.reach)}</small></span>
          <span class="tr">{#if openToAll(a)}<span class="nw">No sign-in</span>{:else if skipped(a)}<span class="qt">Ports</span>{/if}<Icon name={openToAll(a) ? "globe" : a.wayIn === "oidc" ? "key" : "lock"} size={14} /></span>
        </button>
      {/each}
    </Sheet>
  {:else if shown === "outside" && admin}
    <Sheet title="Laptops, servers and tools" icon="desktop" wide onclose={close}>
      <Outside {admin} />
    </Sheet>
  {/if}
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
  .miss {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .hint {
    margin: var(--s5) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: center;
  }
  .strip {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    margin-top: var(--s5);
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .strip p {
    flex: 1 1 220px;
    margin: 0;
    font-size: var(--t-sm);
  }
  .strip small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .bar {
    display: block;
    height: 4px;
    margin-top: 8px;
    border-radius: 2px;
    background: var(--tint2);
    overflow: hidden;
  }
  .bar i {
    display: block;
    width: var(--w);
    height: 100%;
    border-radius: 2px;
    background: var(--viz);
    transform-origin: left;
  }
  .bar .in {
    opacity: 0.45;
  }
  .bub {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
  }
  .bub button {
    width: var(--s);
    height: var(--s);
    padding: 0;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    color: var(--ink);
    font-size: calc(var(--s) * 0.36);
    transition: scale var(--d1) var(--ease);
  }
  .bub button:hover {
    scale: 1.08;
  }
  .bub .new {
    box-shadow: 0 0 0 2px var(--warn);
  }
  .bub b {
    font-weight: 600;
  }
  button.prow {
    width: 100%;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-cap);
    color: inherit;
    text-align: left;
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  .nw {
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--warn);
    white-space: nowrap;
  }
  .qt {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
    font-size: var(--t-sm);
  }
  .says.wn {
    color: var(--ink);
    padding-left: 12px;
    border-left: 2px solid var(--warn);
  }
  .lg-d .lk {
    font: inherit;
    text-transform: none;
  }
  .small {
    margin: var(--s3) 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .bar i {
      animation: growx 0.7s calc(0.2s + var(--j) * 90ms) var(--ease) both;
    }
    .bub button {
      animation: pop 0.45s calc(0.1s + var(--j) * 25ms) var(--ease) both;
    }
  }
</style>
