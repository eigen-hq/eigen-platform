<script lang="ts">
  // In and out (E-511, E-552, E-577): one sentence on what gets into the
  // cell and what leaves it, the house as the picture, then a card per way
  // across its walls. Each thing opens its detail; an admin answers a new
  // outside place right at the top. Auditors read everything and change
  // nothing.
  import { api, must } from "../../lib/api/client";
  import { upToDate } from "../../lib/visit.svelte";
  import type { components } from "../../lib/api/schema";
  import { appOfUse, audience, counted, countryName, exitKinds, hostLogo, money, nameOf, picture, places, providerLogo, providerTitle, summary, tokens, wayIn, type BApp, type BExit } from "../../lib/boundary";
  import { headline, obj } from "../../lib/change";
  import { doors, headOf, iconOf, idleOut, open as openToAll, outside, shortHost, skipped } from "../../lib/inout";
  import { Word } from "../../lib/layers";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Sheet from "../../ds/Sheet.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Crossing, { type Inside } from "../../ds/viz/Crossing.svelte";
  import Tiles, { type Tile } from "../../ds/viz/Tiles.svelte";
  import { waits } from "../../lib/decide";
  import AppEdge from "./AppEdge.svelte";
  import Doors from "./Doors.svelte";
  import Hosts from "./Hosts.svelte";
  import NewPlaces from "./NewPlaces.svelte";
  import Outside from "./Outside.svelte";
  import PlaceSheet from "./Place.svelte";
  import Provider from "./Provider.svelte";
  import type { PageProps } from "../page";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";

  let { admin }: PageProps = $props();

  type S = components["schemas"];
  let b = $state<S["Boundary"] | null>(null);
  let apps = $state<S["App"][]>([]);
  let changes = $state<S["ChangeRequest"][]>([]);
  let failed = $state<unknown>(null);

  async function load(from = api) {
    // The apps only give the logos, the changes only the last line; the page stands without them and they join when they come.
    const rest = [
      from.GET("/v0/apps").then(must).then((v) => void (apps = v), () => {}),
      from.GET("/v0/changes").then(must).then((v) => void (changes = v), () => {}),
    ];
    try {
      b = await from.GET("/v0/boundary").then(must);
      failed = null;
    } catch (e) {
      failed = e;
    }
    await Promise.all(rest);
  }
  upToDate(load);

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
  const unused = $derived((b?.apps ?? []).filter((a) => !a.kind && a.wayIn !== "none" && a.signedIn && !a.signedIn.length).length);
  const sortedApps = $derived(b ? doors(b) : []);
  const times = (n: number) => `${(n >= 1000 ? Math.round(n / 100) * 100 : n).toLocaleString("en")} ${n === 1 ? "time" : "times"}`;
  // The exits the platform names itself, after their kind: the label says it already.
  const NAMED: BExit["kind"][] = ["backup", "mail", "web"];
  const waySub = (k: { kind: BExit["kind"]; es: BExit[] }) => (k.es.every((e) => e.encrypted) ? "encrypted" : k.es.length > 1 ? plural(k.es.length, "way") : NAMED.includes(k.kind) ? "" : k.es[0]!.name);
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
  const exitNote = (e: BExit) =>
    [e.data, e.region && `region ${e.region}`, e.who?.length && (e.kind === "assistant" ? `of ${e.who.map((w) => (b ? nameOf(b, w) : w)).join(", ")}` : e.kind === "support" ? `let in by ${e.who.join(", ")}` : `used by ${e.who.join(", ")}`), e.until && `until ${new Date(e.until).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}`].filter(Boolean).join(" · ");
  const opened = (a: BApp) => (openToAll(a) ? "no sign-in" : a.kind ? "no web page" : !a.mayOpen.length ? "nobody yet" : a.signedIn ? `${a.signedIn.length} of ${a.mayOpen.length}` : a.owner && b ? `${nameOf(b, a.owner).split(" ")[0]}'s own` : plural(a.mayOpen.length, "person", "people"));
  const toks = $derived(Math.max(1, ...providers.map((p) => p.input + p.output)));

  // The changes of this place: who may open an app, from where, and what it reaches.
  const did = $derived(changes.filter((c) => ["isolate", "reconnect"].includes(c.action) || (c.action === "update" && (["reach", "groups", "ports"].some((k) => k in obj(obj(c.patch).access)) || ["internet", "outbound", "models"].some((k) => k in obj(obj(c.patch).needs))))));
  const latest = $derived([...did].sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);

  const setReach = async (a: BApp, reach: "anyone" | "signedIn" | "network") => {
    const c = must(await api.PUT("/v0/apps/{name}/reach", { params: { path: { name: a.name } }, body: { reach, reason: `${a.title}: ${reach === "signedIn" ? "the cell's sign-in first" : "as it was before"}, on Network` } }));
    await load();
    return waits(c);
  };
  const setNet = async (list: BApp[], on: boolean) => {
    let waiting = 0;
    for (const a of list) if (waits(must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: a.name } }, body: { patch: { needs: { internet: on } }, reason: on ? `${a.title} may reach the internet again` : `${a.title} looked up nothing on the internet for a week` } })))) waiting++;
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
        why: "Anyone with the link gets in.",
        yes: "Ask for the sign-in",
        run: async () => ((await setReach(wide, "signedIn")) ? { said: "Asked for. Someone approves it under Changes.", href: "/changes", label: "Changes" } : { said: `${wide.title} asks for the sign-in now.`, undo: async () => void (await setReach(wide, "anyone")) }),
      },
      idle.length > 0 && {
        key: `idle:${idle.map((a) => a.name).join(",")}`,
        say: one ? `${idle[0]!.title} never uses its way to the internet.` : `${idle.length} apps never use their way to the internet.`,
        why: "Closed, nobody can misuse it.",
        yes: one ? "Close it" : "Close them",
        run: async () => ((await setNet(idle, false)) ? { said: "Asked for. Someone approves it under Changes.", href: "/changes", label: "Changes" } : { said: one ? "Its way out is closed." : "Their ways out are closed.", undo: async () => void (await setNet(idle, true)) }),
      },
    ];
  });
</script>

{#snippet sheetApps()}
  {#if b}
    {#if sortedApps.length}<Section icon="team" title="Who opens your apps" statement={unused ? `${unused === 1 ? "One app" : `${Word(unused)} apps`} nobody opened` : "Every app is in use"}>
      {#snippet link()}<span class="cap2">in 30 days</span>{/snippet}
      {@render appTiles(sortedApps.slice(0, 8))}
      {#if sortedApps.length > 8}<div class="pline0 end"><button class="lk" onclick={() => (shown = "all-apps")}>All {sortedApps.length} apps ›</button></div>{/if}
    </Section>{/if}
  {/if}
{/snippet}
{#snippet sheetModels()}
  {#if b}
    <Section icon="ai" title="AI providers" statement={providers.some((p) => !p.inside) ? `${money(providers.reduce((n, p) => n + (p.inside ? 0 : p.cost), 0), b.models.currency)} this month` : "Nothing went outside"}>
      {#each providers as p (p.name)}
        {@const m = p.inside ? undefined : mark(providerLogo(p))}
        <button type="button" class="prow sr" onclick={() => (shown = `out:provider:${p.name}`)}>
          {#if m}<AppIcon title={providerTitle(p)} mark={m} size={32} />{:else}{@render icon(p.inside ? "server" : "spark")}{/if}
          <span class="nm">{providerTitle(p)}<small>{[p.inside ? "in your cell" : p.country ? countryName(p.country) : "", `${tokens(p.input + p.output)} tokens`].filter(Boolean).join(", ")}</small><Bar pct={((p.input + p.output) / toks) * 100} label="" /></span>
          <span class="tr">{#if !p.inside && !p.country && p.name}<span class="nw">Country?</span>{/if}<time>{p.inside ? "free" : money(p.cost, b.models.currency)}</time></span>
        </button>
      {:else}
        <p class="small">No app, agent or person used a model this month.</p>
      {/each}
    </Section>
  {/if}
{/snippet}
{#snippet sheetPlaces()}
  {#if b}
    <Section icon="net" title="The internet" statement={net?.count ? `${plural(net.count, "place")}${net.fresh.length ? `, ${net.fresh.length} new` : ""}` : all.length ? "Only the platform itself went out" : b.lookups.since ? "Nothing went out" : "Recorded from now on"} wide>
      {#snippet link()}<span class="cap2">in 7 days</span>{/snippet}
      {#if all.length}
        {@const most = Math.max(...all.map((p) => p.lookups + p.refused), 1)}
        <div class="bub">
          {#each all.slice(0, 28) as p, i}
            {@const m = mark(hostLogo(p.host))}
            {@const size = 34 + Math.sqrt((p.lookups + p.refused) / most) * 50}
            <button type="button" class:new={p.fresh} title="{p.host}, {times(p.lookups + p.refused)}" aria-label="{p.host}, {times(p.lookups + p.refused)}{p.fresh ? ', new' : ''}" style:--s="{size}px" style:--j={i} onclick={() => (shown = `out:host:${p.host}`)}>{#if m}<AppIcon title={p.host} mark={m} size={Math.round(size * 0.56)} />{:else}<b>{p.host.replace(/^www\./, "").slice(0, 1).toUpperCase()}</b>{/if}</button>
          {/each}
        </div>
      {/if}
      {#if all.length}<div class="pline0 end"><button class="lk" onclick={() => (shown = "out:internet")}>Every place, by app ›</button></div>{/if}
    </Section>
  {/if}
{/snippet}
{#snippet sheetDoors()}
  {#if b}
    {#if admin || ported.length}
      <Section icon="login" title="Doors for devices and tools" statement={ported.length ? `${ported.length === 1 ? "One app lets" : `${Word(ported.length)} apps let`} devices in without a sign-in` : "Nobody gets in without a sign-in"} wide>
        {#snippet link()}{#if admin}<button class="lk" onclick={() => (shown = "outside")}>Databases and logins ›</button>{/if}{/snippet}
        <Doors {admin} ported={ported.map((a) => ({ name: a.name, title: a.title, mark: appMark(a.name), doors: a.ports.length + a.names.length }))} onapp={(n) => (shown = `app:${n}`)} />
      </Section>
    {/if}
  {/if}
{/snippet}

{#snippet logo(name: string, title: string)}<AppIcon {title} mark={appMark(name)} size={32} />{/snippet}
{#snippet icon(n: IconName)}<span class="mt neu"><Icon name={n} size={17} /></span>{/snippet}
{#snippet appTiles(list: BApp[])}<Tiles items={list.map((a) => ({ id: `app:${a.name}`, label: a.title, sub: opened(a), mark: appMark(a.name), warn: openToAll(a), people: a.signedIn && a.mayOpen.length ? ([a.signedIn.length, a.mayOpen.length] as [number, number]) : undefined }))} onpick={(id) => (shown = id)} />{/snippet}

{#snippet exitRow(e: BExit)}
  {@const m = exitMark(e)}
  <div class="prow">
    {#if m}<AppIcon title={e.name} mark={m} size={32} />{:else}{@render icon(e.kind === "assistant" ? "spark" : e.kind === "support" ? "chat" : iconOf(exitKinds.find((k) => k.kind === e.kind)?.icon ?? ""))}{/if}
    <span class="nm">{e.name}<small>{exitNote(e)}</small></span>
    <span class="tr">{#if e.encrypted}<Ok text="encrypted" />{:else if e.lastUsed}<time>{ago(e.lastUsed)}</time>{/if}</span>
  </div>
{/snippet}

{#if failed && !b}
  <Unread what="who gets in and what leaves" error={failed} onretry={() => load()} />
{:else if !b || !head}
  <Waiting title="Looking at who comes and goes" />
{:else}
  <Head title={head.title} sub={said[0]} dot={head.dot} about="Network" />
  {#if b.problems.length}<p class="miss">Part of this is missing, because a part of the cell did not answer: {b.problems.join("; ")}. <button class="lk" onclick={() => load()}>Try again</button></p>{/if}

  <Front>
    {#snippet side()}{#if b}
      {#if admin}<NewPlaces {b} {appMark} onchanged={() => load()} onlook={(id) => (shown = id)} />{/if}
        <Offers {offers} about="Network" />
    {/if}{/snippet}
    {#snippet asks()}{#if b}
      <AskBand
        title="Worried about what leaves?"
        placeholder="Who can open our apps from outside?"
        about="Network"
        deeds={admin ? [
          { icon: "team", label: "Let someone in from outside", href: "/team" },
          { icon: "db", label: "Connect a tool to a database", go: () => (shown = "outside") },
        ] : []}
        suggest={["What do we send to AI providers?", "Which apps reach the internet?"]}
      />
    {/if}{/snippet}
    {#if !phone.current}<div class="dwrap top">{@render trafficPart()}</div>{/if}
  </Front>
  {#snippet trafficPart()}{#if b}
    <section class="dsec"><Fence>
      <div class="ch"><span class="ct"><Icon name="home" /><h2>Traffic of your cell</h2></span><span class="cap2">{reachWords[b.reach]}</span></div>
      <Crossing {inn} apps={inside} {out} {picked} label="Your cell" sub={plural(b.apps.length, "app")} onapp={(id) => (picked = id)} onopen={(id) => (shown = id)} />
      {#if lit}
        <div class="strip">
          {@render logo(lit.name, lit.title)}
          <p><b>{lit.title}</b><small>{openToAll(lit) ? "anyone with the link" : opened(lit)} · {lit.internet ? plural(lit.hosts.length, "place") : "disconnected from the internet"}</small></p>
          <button class="b" onclick={() => (shown = picked)}>Details</button>
        </div>
      {/if}
    </Fence></section>{/if}{/snippet}

  <div class="dgrid">
    <More
      title="More"
      wide
      lines={[
        phone.current && { key: "traffic", icon: "home", name: "Traffic of your cell", is: plural(b.apps.length, "app"), body: trafficPart, wide: true },
        sortedApps.length > 0 && { key: "apps", icon: "team", name: "Who opens your apps", is: unused ? `${unused} nobody opened` : "all in use", body: sheetApps },
        { key: "models", icon: "ai", name: "AI providers", is: providers.some((p) => !p.inside) ? `${money(providers.reduce((n, p) => n + (p.inside ? 0 : p.cost), 0), b.models.currency)} this month` : "nothing went outside", body: sheetModels },
        { key: "internet", icon: "net", name: "The internet", is: net?.count ? plural(net.count, "place") : "none", body: sheetPlaces },
        (admin || ported.length > 0) && { key: "doors", icon: "login", name: "Doors for devices and tools", is: ported.length ? plural(ported.length, "app") : "none open", body: sheetDoors },
      ]}
    />

    {#if latest}<Last text="Latest here: {headline(latest, apps.find((a) => a.name === latest.app)?.title ?? latest.app)}, {ago(latest.createdAt)}" label="who gets in and what leaves" changes={did} title={(n) => apps.find((a) => a.name === n)?.title ?? n} {admin} onundone={() => load()} />{/if}
  </div>

  {#if app}
    <Sheet title={app.title} icon="apps" wide onclose={close}>
      {#snippet lead()}<AppIcon title={app.title} mark={appMark(app.name)} size={32} />{/snippet}
      {#key app.name}<AppEdge {b} a={app} {admin} mark={appMark(app.name)} onchanged={() => load()} />{/key}
    </Sheet>
  {:else if place}
    {#key place.host}<PlaceSheet p={place} {b} {admin} {appMark} part={(n) => PART[n] ?? n} onchanged={() => load()} onapp={(n) => (shown = `app:${n}`)} onclose={close} />{/key}
  {:else if provider}
    <Provider {b} {provider} {appMark} onapp={(n) => (shown = `app:${n}`)} onclose={close} />
  {:else if shown === "out:internet" && net}
    <Sheet title="The internet" icon="net" wide onclose={close}>
      {#each net.apps as a (a.name)}
        <h3 class="lg-d"><button class="lk" onclick={() => (shown = `app:${a.name}`)}>{a.title}</button>{a.internet ? "" : " · disconnected"}</h3>
        <Hosts hosts={a.hosts} from={b.lookups.from} />
      {/each}
      {#each b.platform.filter((p) => p.hosts.length) as part (part.part)}
        <h3 class="lg-d">{PART[part.part] ?? part.part} · the platform itself</h3>
        <Hosts hosts={part.hosts} from={b.lookups.from} />
      {/each}
      <p class="small">An app that connects by address alone is not seen.</p>
    </Sheet>
  {:else if kind}
    {@const label = kind === "assistant" ? "People's assistants" : kind === "support" ? "Support" : (exitKinds.find((k) => k.kind === kind)?.label ?? "")}
    <Sheet title={label} icon={kind === "assistant" || kind === "support" ? "login" : "out"} onclose={close}>
      {#each b.exits.filter((e) => e.kind === kind) as e, i (i)}{@render exitRow(e)}{/each}
      {@const at = b.exits.filter((e) => e.kind === kind && e.host).map((e) => [e.name, e.host!] as [string, string])}
      {#if at.length}<Tech cells={at} />{/if}
    </Sheet>
  {:else if shown === "all-apps" || (item && item.side === "in")}
    {@const list = shown === "all-apps" ? sortedApps : reached}
    <Sheet title={shown === "all-apps" ? "Your apps" : (item?.label ?? "")} icon="team" wide onclose={close}>
      {#if shown === "in:anyone"}<p class="says wn">No sign-in: anyone with the link gets in.</p>{/if}
      {#each list as a (a.name)}
        <button type="button" class="prow sr" onclick={() => (shown = `app:${a.name}`)}>
          {@render logo(a.name, a.title)}
          <span class="nm">{a.title}<small>{audience(b, a)}</small></span>
          <span class="tr">{#if openToAll(a)}<span class="nw">No sign-in</span>{:else if skipped(a)}<span class="qt">Ports</span>{/if}<Icon name={openToAll(a) ? "globe" : a.wayIn === "oidc" ? "key" : "lock"} size={14} /></span>
        </button>
      {/each}
    </Sheet>
  {:else if shown === "outside" && admin}
    <Sheet title="Databases and logins" icon="db" wide onclose={close}>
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
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--warn) 60%, transparent), 0 0 20px color-mix(in oklch, var(--warn) 32%, transparent);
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
    color: var(--warn-ink);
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
    .bub button {
      animation: pop 0.45s calc(0.1s + var(--j) * 25ms) var(--ease) both;
    }
  }
</style>
