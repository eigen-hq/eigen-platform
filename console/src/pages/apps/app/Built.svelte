<script lang="ts">
  // The app as it is built (E-1760): the machine it runs on, in it the app and
  // under it the stores it keeps its data in, drawn to one scale and filled as
  // far as they are full, all standing on that machine's disk. Left of it who
  // uses it, right of it what it talks to, below where the same data lies once
  // more. Every part opens its details.
  import { obj } from "../../../lib/change";
  import { hostLogo } from "../../../lib/boundary";
  import { mb } from "../../../lib/container";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { sizeOf } from "../../../lib/room";
  import { side, square, toScale } from "../../../lib/scale";
  import { initials } from "../../../lib/team";
  import { machineName, plural } from "../../../lib/text";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Barrel from "../../../ds/viz/Barrel.svelte";
  import Tank from "../../../ds/viz/Tank.svelte";
  import Wires, { type Wire } from "../../../ds/viz/Wires.svelte";
  import { nightsOf } from "../../backups/backups";
  import { gib, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const GB = 2 ** 30;
  const list = (x: unknown) => (Array.isArray(x) ? x : []);

  /* Where it stands. */
  const home = $derived(s.machines[0] ?? app.data?.machines?.[0] ?? "");
  const node = $derived(s.nodes.find((n) => n.name === home) ?? (s.nodes.length === 1 ? s.nodes[0] : undefined));
  const second = $derived(s.copyOn ? app.data?.machines?.find((m) => m !== home) : undefined);
  const many = $derived(s.nodes.length > 1);

  /* What it keeps: how much room each store has, and how much of it is in use. */
  type Kept = { key: string; name: string; icon: IconName; room: number; used?: number; round?: boolean; go?: () => void; href?: string };
  const copies = $derived(app.data?.volumes ? 1 + app.data.copied / app.data.volumes : 1);
  const bucketHere = $derived(!!node && (s.nodes.length === 1 || s.bucket?.machine === node.name));
  const dbRoom = $derived(s.needs.database ? gib(s.db.size) * GB : 0);
  const allRoom = $derived(app.data ? gib(app.data.size) * GB : s.vols.reduce((n, v) => n + gib(v.size) * GB, 0) + dbRoom);
  const own = $derived(s.disk ? Math.max(0, s.disk.files - (s.bucket?.bytes ?? 0)) / copies : undefined);
  const kept = $derived<Kept[]>([
    ...(allRoom - dbRoom > 0 ? [{ key: "files", name: "Files", icon: "files" as const, room: allRoom - dbRoom, used: own, go: () => s.show("store") }] : []),
    ...(dbRoom ? [{ key: "db", name: s.engine, icon: "db" as const, room: dbRoom, used: s.disk ? s.disk.database / copies : undefined, round: true, ...(s.mine ? { go: () => s.show("database") } : s.admin ? { href: itemPath("/databases", app.name) } : {}) }] : []),
    ...(s.bucket && bucketHere ? [{ key: "bucket", name: "Object storage", icon: "files" as const, room: s.bucket.bytes, used: s.bucket.bytes, href: "/storage" }] : []),
  ]);
  // As large as two of the largest fit beside each other.
  let wide = $state(1080);
  const W = $derived(wide <= 520 ? 128 : wide > 860 && wide < 1080 ? 140 : 190), H = $derived(Math.round(W * 0.79));
  const top = $derived(Math.max(0, ...kept.map((k) => k.room)));
  const unit = $derived(square(top));
  const cell = $derived(side(unit, top, W, H));
  const drawn = $derived(toScale(kept.map((k) => k.room), W, H));
  const pct = (k: Kept) => (k.used === undefined ? undefined : Math.min(100, (k.used / k.room) * 100));
  const says = (k: Kept) => (k.key === "bucket" ? sizeOf(k.room) : k.used === undefined ? sizeOf(k.room) : `${sizeOf(Math.min(k.used, k.room))} of ${sizeOf(k.room)}`);

  /* The machine's disk, all of it: the others' part, this app's, what is free. */
  const ours = $derived(s.disk ? kept.reduce((n, k) => n + (k.used ?? 0), 0) : 0);
  const disk = $derived.by(() => {
    if (!node?.disk || !ours) return undefined;
    const used = Math.max(node.diskUsed ?? 0, ours), part = (ours / node.disk) * 100;
    return { all: node.disk, others: node.diskUsed === undefined ? 0 : ((used - ours) / node.disk) * 100, part, free: node.diskUsed === undefined ? undefined : node.disk - used };
  });
  const memory = $derived(s.week?.limit ? { now: s.use?.memory ?? s.week.peak, limit: s.week.limit } : undefined);

  /* Who uses it. */
  const shut = $derived(app.cutOff || app.firstSignIn.pending || s.block);
  const signed = $derived(new Set(s.bound?.signedIn ?? []));
  const may = $derived(shut ? [] : app.owner ? [app.owner] : [...(s.bound?.mayOpen ?? [])].sort((x, y) => Number(signed.has(y)) - Number(signed.has(x))));
  const guests = $derived(shut || app.owner ? [] : (s.bound?.guests ?? []).map((g) => g.name || g.username));
  const all = $derived([...may.map((u) => s.names[u] ?? u), ...guests]);
  const people = $derived(app.cutOff ? "Nobody, while it is disconnected" : app.owner || app.open || shut || !all.length ? s.who : plural(all.length, "person", "people"));
  type Used = NonNullable<NonNullable<AppPage["wiring"]>["links"][number]["used"]>;
  const short = (n: number) => n.toLocaleString("en", { notation: n >= 1e5 ? "compact" : "standard", maximumFractionDigits: 1 });
  const count = (u?: Used) => {
    if (!u) return "";
    const n = short(u.count), one = u.count === 1;
    if (u.unit === "calls") return one ? "one request" : `${n} requests`;
    if (u.unit === "toolCalls") return one ? "one tool call" : `${n} tool calls`;
    if (u.unit === "actions") return one ? "one action" : `${n} actions`;
    if (u.unit === "tokens") return `${n} tokens`;
    return one ? "one busy minute" : `${n} busy minutes`;
  };

  type Part = { key: string; icon: IconName; title: string; note: string; logo?: ReturnType<typeof mark>; face?: boolean; go?: () => void; href?: string; tone?: "bad" | "warn"; off?: boolean };
  const me = $derived(`app/${app.name}`);
  /** An app the cell has: one it only names has no page to open. */
  const other = (name: string, key: string, note: string): Part[] => {
    const o = s.others.find((x) => x.name === name);
    return o ? [{ key, icon: "apps", title: o.title || name, note, logo: mark(logoKeys(o)), href: itemPath("/apps", o.name) }] : [];
  };
  const once = (l: Part[]) => l.filter((x, i) => l.findIndex((y) => y.key === x.key) === i);
  const users = $derived(once([
    ...(s.wiring?.links ?? []).filter((l) => l.to === me).toSorted((a, b) => (b.used?.count ?? 0) - (a.used?.count ?? 0)).flatMap((l): Part[] => {
      const title = s.wiring!.nodes.find((n) => n.id === l.from)?.title ?? "";
      if (l.from.startsWith("app/")) return other(l.from.slice(4), l.from, count(l.used) || "uses it");
      if (l.from.startsWith("agent/")) return [{ key: l.from, icon: "robot", face: true, title: title.replace(/^./, (c) => c.toUpperCase()), note: count(l.used) || "works on it", go: () => s.show("wiring") }];
      return [];
    }),
    ...app.usedBy.filter((u) => u.here).flatMap((u) => other(u.app, `app/${u.app}`, "uses it")),
    ...s.others.filter((o) => obj(obj(o.spec).needs).sharedDatabase === app.name).flatMap((o) => other(o.name, `app/${o.name}`, "keeps its data here")),
  ]));

  /* What it talks to: in the cell first, then outside. */
  const without = (need: string) => app.without.some((w) => w.need === need);
  const asked = $derived(s.wiring?.links.find((l) => l.from === me && l.via === "model")?.used);
  const inside = $derived(once([
    ...(s.bucket && !bucketHere ? [{ key: "bucket", icon: "server", title: "Object storage", note: `${sizeOf(s.bucket.bytes)} on ${machineName(s.bucket.machine)}`, href: "/storage" } satisfies Part] : []),
    ...(app.mail || s.needs.mail === true || s.needs.mailboxes === true ? [{ key: "mail", icon: "mail", title: "Mail", note: without("mail") ? "sends none" : app.mail?.sends ? `as ${app.mail.address}` : app.mailboxes ? "people's own" : app.mail ? "sends none" : "waits for a login", tone: !app.mail && !without("mail") && !app.mailboxes ? "warn" : undefined, go: () => s.show("mail") } satisfies Part] : []),
    ...(s.talks ? [{ key: "ai", icon: "ai", title: "AI", note: count(asked) || plural(Math.max(1, list(s.needs.models).length), "model"), go: () => s.show("models") } satisfies Part] : []),
    ...(s.wantsCalls || s.needs.turn === true ? [{ key: "calls", icon: "phone", title: "Calls", note: s.wantsCalls ? (app.sfu?.ready ? "its own call server" : "call server starts") : "relayed here", tone: s.wantsCalls && !app.sfu?.ready ? "warn" : undefined, go: () => s.show("calls") } satisfies Part] : []),
    ...(s.wiring?.links ?? []).filter((l) => l.from === me && l.to.startsWith("app/")).flatMap((l) => other(l.to.slice(4), l.to, count(l.used) || (l.via === "sharedDatabase" ? "keeps its data there" : "uses it"))),
    ...app.appTools.filter((u) => u.here).flatMap((u) => other(u.app, `app/${u.app}`, "uses it")),
    ...(app.copyOf ? other(app.copyOf.app, `app/${app.copyOf.app}`, "it is a copy of it") : []),
  ]));
  const outside = $derived<Part[]>(app.copyOf || app.cutOff ? [] : [
    ...(app.mail?.relay ? [{ key: "relay", icon: "mail", title: app.mail.relay, note: "carries its mail", go: () => s.show("mail") } satisfies Part] : []),
    ...(s.bound?.hosts ?? [])
      .toSorted((a, b) => Number(b.new) - Number(a.new) || b.lookups + b.refused - a.lookups - a.refused)
      .map((h): Part => ({ key: h.host, icon: "globe", logo: mark(hostLogo(h.host)), title: h.host, note: h.refused ? "it tried, and may not" : `${h.new ? "new, " : ""}${h.lookups.toLocaleString("en")} ${h.lookups === 1 ? "time" : "times"}`, off: h.refused > 0, go: () => ((s.way = h.host), s.show("way")) })),
    ...list(s.needs.outbound).map(obj).map((o, i): Part => ({ key: `o${i}`, icon: o.address ? "lan" : "net", title: String(o.purpose || o.address || `Port ${o.port || "any"}`), note: o.address ? "in your network" : o.port ? `port ${o.port}` : "every port", go: () => s.show("outside") })),
  ]);
  const cut = (l: Part[], n: number) => l.slice(0, l.length === n + 1 ? n + 1 : n);

  /* The same data once more. */
  const nights = $derived(!app.owner && !app.copyOf && s.backups ? nightsOf(s.backups).filter((n) => n.state !== "miss").length : 0);
  const goes = $derived(nights === 1 ? "One day back" : `${nights} days back`);
  const copying = $derived(app.data?.secondCopy === "Copying");

  const st = $derived<Wire["state"]>(app.cutOff ? "cut" : s.up ? "works" : "rest");
  const calm = $derived<Wire["state"]>(s.up ? "works" : "rest");
  // In a column the parts stand under each other, so one line joins each to the next.
  const column = $derived(wide <= 860);
  const wires = $derived<Wire[]>([
    { from: column ? "users" : "who", to: column ? "home" : "me", state: st, both: true },
    ...kept.map((k): Wire => ({ from: "me", to: `k-${k.key}`, state: calm, both: true })),
    ...(column ? [{ from: "home", to: "talks", state: calm, both: true } satisfies Wire] : []),
    ...(!column && inside.length ? [{ from: "me", to: "inside", state: calm, both: true } satisfies Wire] : []),
    ...(!column && outside.length ? [{ from: "me", to: "outside", state: st, both: true, dashed: true } satisfies Wire] : []),
    ...(!column && s.copyOn ? [{ from: "home", to: "two", state: second && s.up ? "works" : "rest", dashed: !second } satisfies Wire] : []),
    ...(!column && nights ? [{ from: "home", to: "nights", state: "rest" } satisfies Wire] : []),
  ]);
</script>

{#snippet part(p: Part)}
  <svelte:element this={p.href ? "a" : "button"} href={p.href} type={p.href ? undefined : "button"} role={p.href ? "link" : "button"} tabindex="0" class="n {p.tone ?? ''}" class:off={p.off} onclick={p.go}>
    {#if p.face}<Mascot mood={s.working ? "think" : "neutral"} size={24} ring />{:else if p.logo}<AppIcon title={p.title} mark={p.logo} size={24} />{:else}<Icon name={p.icon} size={18} />{/if}
    <span><b>{p.title}</b>{" "}<small>{p.note}</small></span>
  </svelte:element>
{/snippet}
{#snippet store(k: Kept, i: number)}
  <svelte:element this={k.href ? "a" : k.go ? "button" : "div"} href={k.href} type={k.go && !k.href ? "button" : undefined} role={k.href ? "link" : k.go ? "button" : "group"} class="k" onclick={k.go}>
    <span class="v" data-at="k-{k.key}"><Barrel w={drawn[i]!.w} h={drawn[i]!.h} pct={pct(k)} {cell} round={k.round} label={says(k)} /></span>
    <b>{k.name}</b>{" "}<small>{says(k)}</small>
  </svelte:element>
{/snippet}

<div class="hold" bind:clientWidth={wide}><div class="bt">
  <Wires {wires} />
  <div class="side who" data-at="users">
    <small class="cap">Who uses it</small>
    <svelte:element this={s.admin && !app.owner && !s.block ? "button" : "div"} type={s.admin && !app.owner && !s.block ? "button" : undefined} role={s.admin && !app.owner && !s.block ? "button" : "group"} class="p" data-at="who" onclick={s.admin && !app.owner && !s.block ? () => s.show("access") : undefined}>
      {#if all.length && !app.open}<span class="fs" aria-hidden="true">{#each all.slice(0, 4) as f, i (i)}<span class="fa" title={f} data-i={initials(f)}></span>{/each}{#if all.length > 4}<span class="fa plus">+{all.length - 4}</span>{/if}</span>{/if}
      <b>{people}</b>{#if signed.size && !app.owner && !shut}{" "}<small>{signed.size} signed in this month</small>{/if}
    </svelte:element>
    {#each cut(users, 3) as p (p.key)}{@render part(p)}{/each}
    {#if users.length > 4}<button class="lk" onclick={() => s.show("wiring")}>{users.length - 3} more ›</button>{/if}
  </div>

  <div class="box" data-at="home">
    <svelte:element this={many ? "button" : "div"} type={many ? "button" : undefined} role={many ? "button" : "group"} class="hd" onclick={many ? () => s.show("placement") : undefined}>
      <Icon name="server" size={18} /><b>{home ? machineName(home) : s.paused ? "Nowhere, it is paused" : "Your cell"}</b>
    </svelte:element>
    <div class="me" data-at="me">
      <AppIcon title={s.title} mark={s.mark} state={s.badge} size={48} />
      <span class="nm"><b>{s.title}</b><small>{s.paused ? "paused" : s.runs}</small></span>
      {#if memory}
        <button type="button" class="ram" onclick={() => s.show("history")}><Tank pct={Math.min(100, (memory.now / memory.limit) * 100)} bad={memory.now >= memory.limit * 0.9} height={40} label="Memory in use" /><span><small>Memory</small>{" "}<b>{mb(memory.now)} of {mb(memory.limit)}</b></span></button>
      {/if}
    </div>
    {#if kept.length}
      <div class="ks">{#each kept as k, i (k.key)}{@render store(k, i)}{/each}</div>
      <div class="floor">
        {#if disk}
          <svg class="cone" viewBox="0 0 100 10" preserveAspectRatio="none" aria-hidden="true"><path d="M0 0H100L{Math.min(100, disk.others + Math.max(disk.part, 0.6))} 10H{Math.min(99.4, disk.others)}Z" /></svg>
          <a class="disk" href="/storage">
            <span class="bar" aria-hidden="true"><i class="o" style:width="{disk.others}%"></i><i class="a" style:width="max(3px, {disk.part}%)"></i></span>
            <span class="lg"><b>Disk, {sizeOf(disk.all)}</b>{" "}<small><i class="a"></i>{s.title} {sizeOf(ours)}</small>{" "}{#if disk.free !== undefined}<small><i class="o"></i>the rest {sizeOf(disk.all - disk.free - ours)}</small>{" "}<small><i></i>free {sizeOf(disk.free)}</small>{/if}</span>
          </a>
        {/if}
      </div>
    {:else}{#if s.mine}<button class="none" onclick={() => s.show("store")}>It keeps no data ›</button>{:else}<p class="none">It keeps no data.</p>{/if}{/if}
    {#if cell >= 7}<small class="sc"><i style:width="{cell}px" style:height="{cell}px"></i>{sizeOf(unit)}</small>{/if}
  </div>

  <div class="side" data-at="talks">
    {#if inside.length}<div class="g" data-at="inside"><small class="cap">In your cell</small>{#each cut(inside, 4) as p (p.key)}{@render part(p)}{/each}{#if inside.length > 5}<button class="lk" onclick={() => s.show("wiring")}>{inside.length - 4} more ›</button>{/if}</div>{/if}
    <div class="g out" data-at="outside"><small class="cap">Outside</small>
      {#each cut(outside, 4) as p (p.key)}{@render part(p)}{/each}
      {#if outside.length > 5}<button class="lk" onclick={() => s.show("outside")}>{outside.length - 4} more ›</button>
      {:else if !outside.length}<button class="lk" onclick={() => s.show("outside")}>{app.cutOff ? "Disconnected" : app.copyOf || !s.online ? "Nothing" : "Nothing yet"} ›</button>{/if}
    </div>
  </div>

  {#if s.copyOn || nights}
    <div class="again">
      {#if s.copyOn}
        <button type="button" class="box two" data-at="two" onclick={() => s.show("store")}>
          <span class="tx"><small>Second copy</small>{" "}<span class="hd"><Icon name="server" size={18} /><b>{second ? machineName(second) : copying ? "being made" : "waits for a machine"}</b></span></span>
          <span class="ks" class:ghost={!second} aria-hidden="true">{#each kept as k, i (k.key)}{#if k.key !== "bucket"}<Barrel w={drawn[i]!.w} h={drawn[i]!.h} pct={second ? pct(k) : undefined} {cell} round={k.round} label="" />{/if}{/each}</span>
        </button>
      {/if}
      {#if nights}
        <button type="button" class="box two" data-at="nights" onclick={() => s.show("backups")}>
          <span class="tx"><small>Backups</small>{" "}<span class="hd"><Icon name="backup" size={18} /><b>{goes}</b></span>{#if s.target}{" "}<small class="at">{s.target}</small>{/if}</span>
          <span class="pile" aria-hidden="true">{#each { length: nights } as _, i (i)}<i style:--i={i}></i>{/each}</span>
        </button>
      {/if}
    </div>
  {/if}
</div></div>

<style>
  .hold {
    container: sec / inline-size;
  }
  .bt > :global(.wi) {
    z-index: 1;
  }
  .bt {
    position: relative;
    display: grid;
    grid-template-columns: minmax(150px, 0.62fr) minmax(0, 2fr) minmax(190px, 0.84fr);
    gap: 40px 48px;
    align-items: center;
    margin: var(--s4) 0 var(--s5);
  }
  small {
    font-size: var(--t-cap);
    font-weight: 400;
    line-height: 1.35;
    color: var(--mute);
  }
  .side,
  .g {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .side {
    gap: 20px;
  }
  .who {
    gap: 6px;
  }
  .cap {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
  }
  .lk {
    justify-self: start;
    font-size: var(--t-cap);
  }

  .n,
  .p {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    text-align: left;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .p {
    display: grid;
    gap: 2px;
    padding: 12px;
  }
  .out .n {
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .n > :global(svg) {
    flex: none;
    width: 24px;
    color: var(--t2);
  }
  .n > span:last-child {
    display: grid;
    min-width: 0;
  }
  .n b,
  .p b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
    overflow-wrap: anywhere;
  }
  .n small {
    overflow-wrap: anywhere;
  }
  .n.warn small {
    color: var(--warn-ink);
  }
  .n.off b {
    color: var(--mute);
    text-decoration: line-through;
  }
  .fs {
    display: flex;
    margin-bottom: 4px;
  }
  .fa {
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: 0 0 0 2px var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .fa + .fa {
    margin-left: -5px;
  }
  .plus {
    color: var(--mute);
  }

  /* The machine: a case with the app in it. */
  .box {
    position: relative;
    display: grid;
    gap: 28px;
    min-width: 0;
    padding: var(--s4) var(--s5) var(--s5);
    border-radius: var(--r-lg);
    background: color-mix(in oklch, var(--bg-page) 55%, var(--surface));
    box-shadow: inset 0 0 0 1.5px var(--hl3);
    color: inherit;
  }
  .hd {
    display: flex;
    align-items: center;
    gap: 8px;
    justify-self: start;
    padding: 0;
    background: none;
    font-size: var(--t-sm);
    text-align: left;
  }
  .hd b {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .hd > :global(svg) {
    flex: none;
    color: var(--mute);
  }
  .me {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px 14px;
    justify-self: center;
    max-width: 100%;
    padding: 12px 16px 12px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    box-shadow: 0 6px 24px -12px color-mix(in oklch, var(--ink) 30%, transparent);
  }
  .nm {
    display: grid;
  }
  .nm b {
    font-size: var(--t-lead);
    font-weight: 600;
    line-height: 1.25;
  }
  .ram {
    display: grid;
    grid-template-columns: 84px auto;
    align-items: center;
    gap: 10px;
    margin-left: 12px;
    padding: 0;
    background: none;
    text-align: left;
  }
  .ram > :global(.tk) {
    border-radius: 4px;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .ram > span {
    display: grid;
  }
  .ram b {
    font-size: var(--t-sm);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .ks {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: center;
    gap: 20px 36px;
  }
  .k {
    display: grid;
    justify-items: center;
    min-width: 96px;
    padding: 0;
    background: none;
    color: inherit;
    text-align: center;
    text-decoration: none;
  }
  .v {
    margin-bottom: 8px;
    transition: translate var(--d2) var(--ease);
  }
  :is(a, button).k:hover .v {
    translate: 0 -3px;
  }
  .k b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  .k small {
    font-variant-numeric: tabular-nums;
  }
  :is(a, button):is(.n, .p):hover {
    box-shadow: inset 0 0 0 1px var(--mute);
  }
  button.two:hover {
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }

  /* All of the machine's disk, and which part of it the stores above are. */
  .floor {
    display: grid;
    margin-top: -20px;
  }
  .cone {
    width: 100%;
    height: 26px;
  }
  .cone path {
    fill: color-mix(in oklch, var(--g1) 12%, transparent);
  }
  .disk {
    display: grid;
    gap: 8px;
    color: inherit;
    text-decoration: none;
  }
  .bar {
    display: flex;
    height: 22px;
    overflow: hidden;
    border-radius: 5px;
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .bar i {
    height: 100%;
    flex: none;
  }
  .o {
    background: color-mix(in oklch, var(--ink) 20%, transparent);
  }
  .a {
    background: var(--g1);
  }
  .lg {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 16px;
    font-size: var(--t-cap);
  }
  .lg b {
    font-weight: 600;
  }
  .lg small {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .lg i {
    width: 10px;
    height: 10px;
    border-radius: 3px;
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--ink) 34%, transparent);
  }
  .sc {
    position: absolute;
    top: var(--s4);
    right: var(--s5);
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .sc i {
    border: 1px solid var(--mute);
  }
  .none {
    margin: 0;
    padding: 0;
    background: none;
    text-align: center;
    font-size: var(--t-sm);
    color: var(--mute);
  }

  .again {
    grid-column: 1 / -1;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr));
    gap: 24px;
  }
  .two {
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4);
    padding: var(--s4) var(--s5);
    text-align: left;
  }
  .two .ks {
    flex-wrap: nowrap;
    gap: 12px;
  }
  .ghost {
    opacity: 0.6;
  }
  .tx {
    display: grid;
    gap: 2px;
  }
  .at {
    overflow-wrap: anywhere;
  }
  /* A layer for every day one can go back to, the newest on top. */
  .pile {
    display: grid;
    gap: 3px;
    width: 160px;
  }
  .pile i {
    height: 7px;
    border-radius: 2px;
    background: color-mix(in oklch, var(--g2) calc(var(--i) * 7%), var(--g1));
  }

  @container sec (max-width: 860px) {
    .bt {
      grid-template-columns: minmax(0, 1fr);
      gap: 32px;
    }
    .who,
    .g {
      grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
    }
    .side:not(.out) .n,
    .p {
      box-shadow: inset 0 0 0 1px var(--hl);
    }
    .cap {
      grid-column: 1 / -1;
    }
    .again {
      grid-template-columns: minmax(0, 1fr);
      gap: 12px;
    }
  }
  @container sec (max-width: 520px) {
    .box {
      padding: var(--s4);
    }
    .ks {
      gap: 20px;
    }
    .me {
      justify-content: center;
    }
    .ram {
      margin: 0;
    }
    button.two {
      grid-template-columns: minmax(0, 1fr);
    }
    .two .ks {
      justify-content: start;
    }
    .pile {
      width: 100%;
    }
    .pile i {
      height: 5px;
    }
  }
</style>
