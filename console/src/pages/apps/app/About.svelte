<script lang="ts">
  // Everything about an app that one looks up or sets now and then (E-1340):
  // four groups, each with how it stands, one click from changing it: the way
  // in as a path, its protection as layers like the cell's own, where it lives
  // as its machine, and the rest as tiles (E-1690). On a phone they are rows.
  // What people come for every day stands above, in the bar and the cards.
  import { api, must } from "../../../lib/api/client";
  import { obj } from "../../../lib/change";
  import { clean, held, MALWARE, openFinds, scannerSaid } from "../../../lib/malware";
  import { given } from "../../../lib/deploy";
  import { itemPath } from "../../../lib/route";
  import { needsYou } from "../../../lib/sensor";
  import { word } from "../../../lib/soul";
  import { plural, quantity } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import { serious, holesSaid } from "../../../lib/vulns";
  import Fence from "../../../ds/page/Fence.svelte";
  import { phone } from "../../../ds/phone.svelte";
  import Lines from "../../../ds/page/Lines.svelte";
  import Facts, { type Fact } from "../../../ds/page/Facts.svelte";
  import Dome from "../../../ds/viz/Dome.svelte";
  import Built from "./Built.svelte";
  import Limits from "./Limits.svelte";
  import WayIn from "./WayIn.svelte";
  import type { AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);

  type Line = Fact;
  const on = (when: unknown, line: () => Line): Line[] => (when ? [line()] : []);

  const without = (need: string) => app.without.some((w) => w.need === need);
  const comes = $derived((s.rules?.rules ?? []).filter((r) => r.direction !== "out"));
  const rules = $derived(s.rules?.rules?.length ?? s.bound?.rules ?? 0);
  const from = $derived(app.cutOff ? "nowhere now" : s.attack ? "under attack" : comes.length || rules ? plural(comes.length || rules, "rule") : app.reach === "network" ? "only your network" : "anywhere");
  const inside = $derived<Line[]>([
    ...on(s.sees && s.ruled && (app.url || app.ports.length), () => ({ key: "from", icon: "lock", name: "From where", is: from, tone: s.attack ? "bad" : undefined, go: () => s.show("door") })),
    ...on(app.url || app.ports.length || (s.admin && !s.block && !app.owner), () => ({ key: "address", icon: "globe", name: "Address", is: app.url ? s.host : app.ports.length ? plural(app.ports.length, "port") : "none", tone: s.cert?.late || (s.certWait && !s.certCalm) ? "warn" : undefined, go: () => s.show("address") })),
    ...on(app.url, () => ({ key: "devices", icon: "phone", name: "On phone and computer", is: app.downloads.length ? "has an app" : "with a code", go: () => s.show("devices") })),
    ...on(s.adminWay, () => ({ key: "signin", icon: "login", name: "Sign in as its admin", is: s.adminPassword ? "own password" : "with your account", go: () => s.show("signin") })),
    ...on(s.actsFor, () => ({ key: "acts", icon: "robot", name: "Acts in people's names", is: s.links ? plural(s.links, "link") : "no", go: () => s.show("acts") })),
  ]);
  const models = $derived(Array.isArray(s.needs.models) ? s.needs.models.length : 0);
  const own = $derived<Line[]>([
    ...on(app.credentials.length, () => ({ key: "keys", icon: "key", name: "Keys", is: s.missing.length ? `${s.missing.length} missing` : `${app.credentials.filter((c) => c.set).length} of ${app.credentials.length} set`, tone: s.missing.length ? "bad" : undefined, go: () => s.show("keys") })),
    ...on(app.mail || s.needs.mail === true || s.needs.mailboxes === true, () => ({ key: "mail", icon: "mail", name: "Mail", is: without("mail") ? "sends none" : app.mail?.sends ? "sends" : app.mailboxes ? "people's own" : app.mail ? "sends none" : "waits for a login", tone: !app.mail && !without("mail") && !app.mailboxes ? "warn" : undefined, go: () => s.show("mail") })),
    ...on(s.talks, () => ({ key: "ai", icon: "ai", name: "AI", is: plural(Math.max(1, models), "model"), go: () => s.show("models") })),
    ...on(s.wantsCalls || s.needs.turn === true, () => ({ key: "calls", icon: "phone", name: "Calls", is: s.wantsCalls && !app.sfu?.ready ? "starting" : "ready", go: () => s.show("calls") })),
    ...on(s.admin && app.knowledge, () => ({ key: "know", icon: "know", name: "Knowledge", is: app.knowledge!.off ? "stays out" : "finds its content", go: () => s.show("knowledge") })),
    ...on(s.admin, () => ({ key: "name", icon: "write", name: "What people call it", is: app.usedFor || s.purpose || "no name yet", go: () => s.show("usedFor") })),
    ...on(!s.admin && app.purpose, () => ({ key: "for", icon: "know", name: "What it is for", is: s.purpose || "nobody said yet", go: () => s.show("notes") })),
    ...on(s.admin, () => ({ key: "notes", icon: "book", name: "My notes", is: s.notes.length ? plural(s.notes.length, "note") : "none yet", go: () => s.show("notes") })),
  ]);

  // Whether the files people give it are checked (E-470), for an app that asks for it.
  let q = $state<{ waiting: number; ok: boolean; unread?: boolean }>();
  $effect(() => {
    if (s.admin && s.needs.malwareScan === true)
      api.GET("/v0/quarantine").then(must).then(
        (x) => (q = { waiting: held(x.finds).filter((f) => f.app === s.name).length, ok: scannerSaid({ ...x.scanner, mail: false }, ago).tone === "ok" }),
        () => (q = { waiting: 0, ok: false, unread: true }),
      );
  });
  const finds = $derived(openFinds(app.malware).length);
  const fresh = $derived(s.bound?.hosts.filter((h) => h.new).length ?? 0);
  const alerts = $derived(s.sensor?.alerts.filter(needsYou).length ?? 0);
  const holes = $derived(app.vulnerabilities ? holesSaid(app.vulnerabilities, obj(app.spec).autoUpdate === true, s.title) : undefined);
  const bad = $derived(serious(app.vulnerabilities?.counts));
  const safe = $derived<Line[]>([
    ...on(!app.copyOf, () => ({ key: "net", icon: "globe", name: "Internet", is: app.cutOff ? "disconnected" : fresh ? `${word(fresh)} new ${fresh === 1 ? "place" : "places"}` : s.online ? "open" : "closed", tone: fresh ? "warn" : undefined, go: () => s.show("outside") })),
    { key: "malware", icon: "shield", name: "Malicious packages", is: finds ? `${finds} found` : app.malware ? (clean(app.malware).tone === "ok" ? "none" : "not all checked") : "not checked yet", tone: finds ? "bad" : undefined, ...(s.admin ? { href: MALWARE } : {}) },
    ...on(q, () => ({ key: "files", icon: "files", name: "Files people put in", is: q!.waiting ? `${q!.waiting} held back` : q!.ok ? "each one checked" : q!.unread ? "could not be read" : "not checked", tone: q!.waiting ? "bad" : q!.ok ? undefined : "warn", href: MALWARE })),
    ...on(app.vulnerabilities || (s.admin && !app.copyOf), () => ({ key: "holes", icon: "bug", name: "Security vulnerabilities", is: !holes ? "not scanned yet" : holes.act === "update" ? "update waits" : bad ? `${bad} serious` : "none serious", tone: holes?.tone === "warn" ? "warn" : undefined, go: () => s.show("holes") })),
    ...on(s.sensor && !app.owner, () => ({ key: "watched", icon: "eye", name: "Watched", is: alerts ? `${alerts} to look at` : s.sensor!.watched < s.sensor!.machines ? `on ${s.sensor!.watched} of ${s.sensor!.machines} machines` : "day and night", tone: alerts ? "bad" : undefined, href: "/malware" })),
  ]);

  // The same as layers around it: one that holds is closed.
  const shells = $derived(safe.map((l) => ({ key: l.key, icon: l.icon, label: l.name, value: l.is, done: !l.tone, tone: l.tone ?? ("ok" as const) })));
  const pick = (key: string) => {
    const l = safe.find((x) => x.key === key);
    if (l?.go) l.go();
    else if (l?.href) s.onnavigate(l.href);
  };

  const look = $derived<Line[]>([
    ...on(app.data || s.nodes.length > 1 || s.mine, () => ({ key: "store", icon: "files", name: "Storage", is: app.data ? `${quantity(app.data.size)}${s.copyOn ? ", twice" : ""}` : "keeps no data", go: () => s.show("store") })),
    ...on(s.needs.database && (s.admin || s.mine), () => ({ key: "db", icon: "db", name: "Database", is: s.engine, ...(s.mine ? { go: () => s.show("database") } : { href: itemPath("/databases", app.name) }) })),
    ...on(s.nodes.length > 1, () => ({ key: "place", icon: "server", name: "Where it runs", is: s.machines.join(", ") || "nowhere yet", go: () => s.show("placement") })),
    ...on(s.admin, () => ({ key: "history", icon: "clock", name: "Use over time", is: "processor, memory", go: () => s.show("history") })),
    ...on(s.admin && s.events.length, () => ({ key: "events", icon: "bell", name: "Events", is: `the newest ${ago(s.events[0]!.last)}`, go: () => s.show("events") })),
    ...on(s.admin && !app.adapted && s.source?.input.kind === "git" && s.source.input.url, () => ({ key: "source", icon: "files", name: "Its source", is: given(s.source!), go: () => s.show("source") })),
    ...on(s.source, () => ({ key: "deploy", icon: "reset", name: "The deploy it came from", is: ago(s.source!.createdAt), href: itemPath("/deploys", s.source!.name) })),
    ...on(s.sees, () => ({ key: "wiring", icon: "tools", name: "Wiring", is: s.wiring ? plural(s.wiring.links.length, "link") : "what uses it", go: () => s.show("wiring") })),
    ...on(true, () => ({ key: "picture", icon: "map", name: "What belongs to it", is: "as a picture", go: () => s.show("picture") })),
  ]);
  // What the picture of how it is built does not show already.
  const DRAWN = ["mail", "ai", "calls", "store", "db", "place", "history", "wiring", "picture"];
  const rest = $derived([...own, ...look].filter((l) => !DRAWN.includes(l.key)));
  const logs = $derived<Line[]>(on(phone.current && s.admin && s.pods?.length, () => ({ key: "log", icon: "log", name: "Log", is: "what it writes", go: s.openLog })));
  const groups = $derived(
    ([
      ["in", "How one gets in", inside],
      ["set", "How it is set up", own],
      ["safe", "Protection", safe],
      ["look", "How it is built", [...logs, ...look]],
    ] as [string, string, Line[]][]).filter(([, , lines]) => lines.length),
  );
</script>

{#if phone.current}
  {#each groups as [key, name, lines] (key)}<Lines {name} {lines} />{/each}
{:else}
  <section class="dsec wide"><Fence>
    <div class="top"><h2>How it is built</h2>{#if s.sees}<button class="lk" onclick={() => s.show("wiring")}>Everything it works with ›</button>{/if}</div>
    <Built {s} />
  </Fence></section>
  {#if inside.length}
    <section class="dsec wide"><Fence>
      <h2>How one gets in</h2>
      <WayIn {s} from={inside.find((l) => l.key === "from")} address={inside.find((l) => l.key === "address")} />
      <Facts facts={inside.filter((l) => l.key !== "from" && l.key !== "address")} />
    </Fence></section>
  {/if}
  <section class="dsec"><Fence>
    <h2>Protection</h2>
    <div class="dm"><Dome layers={shells} onpick={pick} /></div>
    {#if !app.cutOff}<div class="lim"><Limits check={app.malware} bare /></div>{/if}
  </Fence></section>
  {#if rest.length}
    <section class="dsec"><Fence>
      <h2>How it is set up</h2>
      <Facts facts={rest} narrow />
    </Fence></section>
  {/if}
{/if}

<style>
  .dm {
    margin-top: var(--s5);
  }
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.3;
  }
  .top {
    display: flex;
    justify-content: space-between;
    gap: var(--s3);
  }
  .top .lk {
    align-self: start;
    font-size: var(--t-sm);
  }
  .lim {
    margin-top: var(--s4);
    text-align: center;
    display: grid;
    justify-items: center;
  }
</style>
