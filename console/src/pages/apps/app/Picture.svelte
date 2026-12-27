<script lang="ts">
  // An app and what belongs to it (E-578, E-587), as one picture: who goes
  // in, the app, what it uses in the house, and dashed what leaves the
  // house. Each part leads to its sheet. Light runs along the lines while
  // the app works; where people cannot get in, the line is red and still.
  import { obj } from "../../../lib/change";
  import { hostLogo } from "../../../lib/boundary";
  import { appState } from "../../../lib/home";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { Word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { plural, quantity } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Wires, { type Wire } from "../../../ds/viz/Wires.svelte";
  import { doneAt, type AppPage } from "./page.svelte";
  import Fence from "../../../ds/page/Fence.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const recent = (iso?: string) => !!iso && Date.now() - Date.parse(iso) < 36e5 * 1.5;

  // Who goes in: people as the cell knows them, and the agents at work on it.
  const may = $derived(app.cutOff || app.firstSignIn.pending || s.block ? [] : app.owner ? [app.owner] : (s.bound?.mayOpen ?? []));
  const agents = $derived((s.wiring?.nodes ?? []).filter((n) => n.kind === "agent").map((n) => n.title));
  const signed = $derived(new Set(s.bound?.signedIn ?? []));
  // Let in from outside, by name (E-939): they stand with the others, and the line under them says how many.
  const guests = $derived(app.cutOff || app.firstSignIn.pending || s.block || app.owner ? [] : (s.bound?.guests ?? []).map((g) => g.name || g.username));
  const all = $derived([...[...may].sort((x, y) => Number(signed.has(y)) - Number(signed.has(x))).map((u) => s.names[u] ?? u), ...guests]);
  const faces = $derived([...all.slice(0, 6 - Math.min(guests.length, 2)), ...guests].filter((x, i, l) => l.indexOf(x) === i).slice(0, 6));
  const people = $derived(app.cutOff ? "Nobody, while it is disconnected" : app.owner || app.open || s.block || app.firstSignIn.pending ? s.who : s.bound ? `${!app.groups.length && may.length > 2 ? "All " : ""}${plural(may.length, "person", "people")}${guests.length ? `${agents.length ? "," : " and"} ${guests.length} from outside` : ""}${agents.length ? ` and ${agents.length === 1 ? "an agent" : `${agents.length} agents`}` : ""}` : s.who);
  const which = $derived(app.cutOff || app.owner || app.open || s.block || app.firstSignIn.pending || !s.bound || !app.groups.length ? "" : s.who);

  // In the house. Order by what people know first.
  type Part = { key: string; icon: IconName; title: string; note: string; open?: () => void; href?: string; tone?: "bad" | "wait"; live?: boolean };
  const list = (x: unknown) => (Array.isArray(x) ? x : []);
  const without = (need: string) => app.without.some((w) => w.need === need);
  const house = $derived<Part[]>([
    ...((app.open && !s.adminWay) || s.block ? [] : [{ key: "in", icon: "login" as const, title: "Sign-in", note: app.firstSignIn.pending ? "not set up yet" : s.adminPassword ? "admin password inside" : s.authMode === "oidc" || app.reach !== "anyone" || app.owner ? "with your account" : "its own accounts", tone: app.firstSignIn.pending ? ("wait" as const) : undefined, open: s.adminWay ? () => s.show("signin") : s.actsFor ? () => s.show("acts") : s.admin && !app.owner ? () => s.show("access") : undefined }]),
    ...(app.data ? [{ key: "files", icon: "files" as const, title: "Storage", note: app.data.secondCopy === "Copying" ? "being copied now" : `${quantity(app.data.size)}${s.copyOn ? ", twice" : ""}`, live: app.data.secondCopy === "Copying", open: () => s.show("store") }] : []),
    ...(s.needs.database ? [{ key: "db", icon: "db" as const, title: "Database", note: s.engine, ...(s.mine ? { open: () => s.show("database") } : s.admin ? { href: itemPath("/databases", app.name) } : {}) }] : []),
    ...(app.mail || s.needs.mail === true || s.needs.mailboxes === true ? [{ key: "mail", icon: "mail" as const, title: "Mail", note: without("mail") ? "sends none" : app.mail?.sends ? "sends for you" : app.mailboxes ? "people's own" : app.mail ? "sends none" : "waits for a login", tone: !app.mail && !without("mail") && !app.mailboxes ? ("wait" as const) : undefined, open: () => s.show("mail") }] : []),
    ...(s.talks ? [{ key: "ai", icon: "ai" as const, title: "AI", note: plural(Math.max(1, list(s.needs.models).length), "model"), live: s.wiring?.links.some((l) => l.via === "model" && recent(l.used?.last)), open: () => s.show("models") }] : []),
    ...(s.wantsCalls || s.needs.turn === true ? [{ key: "calls", icon: "phone" as const, title: "Calls", note: s.wantsCalls ? (app.sfu?.ready ? "its own call server" : "call server starts") : "relayed here", tone: s.wantsCalls && !app.sfu?.ready ? ("wait" as const) : undefined, open: () => s.show("calls") }] : []),
    ...(app.credentials.length ? [{ key: "keys", icon: "key" as const, title: "Keys", note: s.missing.length ? `${plural(s.missing.length, "is", "are")} missing` : `${app.credentials.filter((c) => c.set).length} of ${app.credentials.length} set`, tone: s.missing.length ? ("bad" as const) : undefined, open: () => s.show("keys") }] : []),
    ...(app.owner || app.copyOf ? [] : [{ key: "backup", icon: "backup" as const, title: "Backup", note: s.backups?.some((b) => b.phase === "Running") ? "running now" : s.lastOk ? ago(doneAt(s.lastOk)) : "not yet", live: s.backups?.some((b) => b.phase === "Running"), open: () => s.show("backups") }]),
    ...(app.knowledge && !app.knowledge.off ? [{ key: "know", icon: "know" as const, title: "Knowledge", note: "finds its content", ...(s.admin ? { open: () => s.show("knowledge") } : {}) }] : []),
  ]);

  // The apps it works with: through its tools, a database they share, or calls the cell counted.
  const friends = $derived.by(() => {
    const found = new Map<string, string>();
    for (const u of [...app.appTools, ...app.usedBy]) if (u.here) found.set(u.app, u.title);
    const shared = s.needs.sharedDatabase;
    if (typeof shared === "string") found.set(shared, shared);
    for (const l of s.wiring?.links ?? []) for (const id of [l.from, l.to]) if (id.startsWith("app/") && id !== `app/${app.name}`) found.set(id.slice(4), s.wiring!.nodes.find((n) => n.id === id)?.title ?? id.slice(4));
    for (const o of s.others) if (obj(obj(o.spec).needs).sharedDatabase === app.name) found.set(o.name, o.title || o.name);
    // Only apps the cell has: one it names and nobody installed, or one removed since, has no page to open.
    return [...found].flatMap(([name, title]) => {
      const o = s.others.find((x) => x.name === name);
      return o ? [{ name, title: o.title || title, mark: mark(logoKeys(o)) }] : [];
    });
  });

  // Out of the house: the places it asked for, the mail server of someone else, devices in the company's network.
  type Out = Part & { logo?: ReturnType<typeof mark>; off?: boolean };
  const away = $derived<Out[]>(app.copyOf ? [] : [
    ...(s.bound?.hosts ?? [])
      .toSorted((a, b) => Number(b.new) - Number(a.new) || b.lookups + b.refused - a.lookups - a.refused)
      .map((h): Out => ({ key: h.host, icon: "globe", logo: mark(hostLogo(h.host)), title: h.host, note: h.refused ? "it tried, and may not" : `${h.new ? "new, " : ""}${h.lookups.toLocaleString("en")} ${h.lookups === 1 ? "time" : "times"}`, off: h.refused > 0, live: !h.refused && recent(h.last), open: () => ((s.way = h.host), s.show("way")) })),
    ...(app.mail?.relay ? [{ key: "relay", icon: "mail" as const, title: app.mail.relay, note: "carries its mail", open: () => s.show("mail") }] : []),
    ...list(s.needs.outbound).map(obj).map((o, i): Out => ({ key: `o${i}`, icon: o.address ? "lan" : "net", title: String(o.purpose || o.address || `Port ${o.port || "any"}`), note: o.address ? "in your network" : o.port ? `port ${o.port}` : "every port", open: () => s.show("outside") })),
  ]);
  const shown = $derived(away.slice(0, away.length === 5 ? 5 : 4));
  const free = $derived(!app.copyOf && s.online && !away.some((a) => a.icon === "globe"));

  const ways = $derived(away.filter((a) => !a.off).length);
  const says = $derived(
    app.cutOff ? "Nobody goes in, nothing goes out" : s.paused ? "It sleeps, and all of it stays" : ways ? `${Word(ways)} ${ways === 1 ? "way leads" : "ways lead"} outside` : app.copyOf || !s.online ? "Nothing leaves your house" : "Everything it needs is in your house",
  );
  const st = $derived(appState(app));
  const wires = $derived<Wire[]>([
    { from: "who", to: "me", state: s.paused ? "rest" : s.up ? "works" : app.cutOff || st.tone === "bad" ? "cut" : "rest" },
    { from: "me", to: "inn", state: s.up ? "works" : "rest", both: true },
    { from: "me", to: "out", state: app.cutOff ? "cut" : s.up && ways ? "works" : "rest", both: true, dashed: true },
  ]);
</script>

{#snippet body(p: Part)}<Icon name={p.icon} /><span><b>{p.title}</b><small>{p.note}</small></span>{/snippet}
{#snippet node(p: Part, i: number)}
  {#if p.href}<a class="n kb {p.tone ?? ''}" class:live={p.live} href={p.href} style:--j={i}>{@render body(p)}</a>
  {:else if p.open}<button type="button" class="n kb {p.tone ?? ''}" class:live={p.live} onclick={p.open} style:--j={i}>{@render body(p)}</button>
  {:else}<span class="n {p.tone ?? ''}" class:live={p.live} style:--j={i}>{@render body(p)}</span>{/if}
{/snippet}
{#snippet goes()}
  <span class="cap">Who goes in</span>
  {#if faces.length || agents.length}
    <span class="fr" aria-hidden="true">
      <span class="fs">{#each faces as f, i (i)}<span class="fa" style:z-index={9 - i} style:--j={i} title={f} data-i={initials(f)}></span>{/each}{#if all.length > faces.length}<span class="fa plus">+{all.length - faces.length}</span>{/if}</span>
      {#each agents.slice(0, 2) as a (a)}<span title="Agent {a}"><Mascot mood={s.working ? "think" : "neutral"} size={26} ring /></span>{/each}
    </span>
  {/if}
  <b>{people}</b>
  {#if which}<small>{which}</small>{/if}
{/snippet}

<section class="dsec"><Fence>
  <div class="ch"><span class="ct"><Icon name="map" /><h2>What belongs to it</h2></span>{#if s.sees}<button class="lk" onclick={() => s.show("wiring")}>Everything it works with ›</button>{/if}</div>
  <div class="ds-b"><b>{says}</b></div>

  <div class="pic">
    <Wires {wires} />
    {#if s.admin && !app.owner && !s.block}<button type="button" class="who kb" data-at="who" onclick={() => s.show("access")}>{@render goes()}</button>{:else}<div class="who" data-at="who">{@render goes()}</div>{/if}

    <div class="me" data-at="me">
      <div class="app" class:bad={st.tone === "bad"} class:upd={s.badge === "upd" || s.badge === "work"}>
        <span data-hero class="tl"><AppIcon title={s.title} mark={s.mark} state={s.badge} size={64} /></span>
        <b>{s.purpose || s.title}</b>
        <small>{[s.purpose && s.purpose !== s.title ? s.title : "", s.runs].filter(Boolean).join(" ")}</small>
        {#if s.badge === "work"}<span class="cflag warn"><i></i><span>I am repairing it</span></span>
        {:else if s.badge === "new"}<span class="cflag warn"><i></i><span>Being set up</span></span>
        {:else}<span class="zs {st.tone}"><i></i>{s.badge === "upd" && st.tone === "ok" ? "Updating" : st.label}</span>{/if}
        {#if s.paused && s.admin}{#if s.startAsked}<small>It starts in a moment</small>{:else if !s.pauseAsked}<button class="b p" onclick={() => s.setPaused(false)}>Start</button>{/if}
        {:else if app.url && !app.cutOff && !s.paused}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={11} /></a>{#if s.adminPassword}<button class="lk" onclick={() => s.show("signin")}>Admin password ›</button>{/if}{/if}
      </div>
    </div>

    <div class="inn" data-at="inn">
      <span class="cap">In your house</span>
      {#if house.length}<div class="ns">{#each house as p, i (p.key)}{@render node(p, i)}{/each}</div>
      {:else}<p class="none">Nothing but itself.</p>{/if}
      {#if friends.length || app.copyOf}
        <div class="with">
          <small>{app.copyOf ? "A copy of" : "Works with"}</small>
          {#if app.copyOf}{@const o = s.others.find((x) => x.name === app.copyOf!.app)}<a class="t" href={o && itemPath("/apps", o.name)}><AppIcon title={o?.title || app.copyOf.app} mark={mark(o ? logoKeys(o) : [app.copyOf.app])} size={20} />{o?.title || app.copyOf.app}</a>{/if}
          {#each friends.slice(0, 5) as f (f.name)}<a class="t" href={itemPath("/apps", f.name)}><AppIcon title={f.title} mark={f.mark} size={20} />{f.title}</a>{/each}
          {#if friends.length > 5}<button class="lk" onclick={() => s.show("wiring")}>{friends.length - 5} more ›</button>{/if}
        </div>
      {/if}
    </div>

    <div class="out" data-at="out">
      <span class="cap">{s.bound?.hosts.length && !app.cutOff ? "Outside, this week" : "Outside"}</span>
      {#if app.cutOff}<p class="none">Closed, while it is disconnected.</p>
      {:else if shown.length || free}
        <div class="os">
          {#each shown as a, i (a.key)}
            <button type="button" class="n kb" class:off={a.off} onclick={a.open} style:--j={i}>
              {#if a.logo}<AppIcon title={a.title} mark={a.logo} size={22} />{:else}<Icon name={a.icon} />{/if}<span><b>{#each a.title.split(/(?<=\.)/) as part}{part}<wbr />{/each}</b><small>{a.note}</small></span>
            </button>
          {/each}
          {#if free}{@render node({ key: "net", icon: "globe", title: "The internet", note: s.bound ? "open, not used" : "open", open: () => s.show("outside") }, 0)}{/if}
          {#if away.length > shown.length}<button class="lk" onclick={() => s.show("outside")}>{away.length - shown.length} more ›</button>{/if}
        </div>
      {:else}
        <p class="none">Nothing.{#if !app.copyOf}{" "}<button class="lk" onclick={() => s.show("outside")}>What it may reach ›</button>{/if}</p>
      {/if}
    </div>
  </div>
</Fence></section>

<style>
  .pic {
    --g: 44px;
    position: relative;
    display: grid;
    grid-template-columns: fit-content(172px) auto minmax(0, 1fr);
    grid-template-areas: "who me inn" "who me out";
    column-gap: var(--g);
    row-gap: 12px;
    align-items: center;
    margin-top: var(--s4);
  }
  .cap {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    line-height: 1.35;
  }
  .who {
    grid-area: who;
    display: grid;
    gap: 4px;
    justify-items: start;
    text-align: left;
    min-width: 0;
  }
  div.who {
    padding-right: 12px;
  }
  button.who {
    margin: -10px -12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: none;
  }
  button.who:hover {
    background: var(--tint-ink);
  }
  .who b {
    font-size: var(--t-body);
    line-height: 1.35;
  }
  .who small,
  .app small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .fr {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    margin: 6px 0 4px;
  }
  .fs {
    display: flex;
  }
  .fa {
    width: 26px;
    height: 26px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
    box-shadow: 0 0 0 1.5px var(--surface);
    animation: pop 0.4s calc(0.1s + var(--j, 6) * 45ms) var(--ease) both;
  }
  .fa + .fa {
    margin-left: -5px;
  }
  .fa.plus {
    color: var(--mute);
  }

  .me {
    grid-area: me;
    align-self: stretch;
  }
  .app {
    display: grid;
    align-content: center;
    justify-items: center;
    height: 100%;
    gap: 4px;
    min-width: 156px;
    padding: 22px 20px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: center;
  }
  :global(:root[data-lv]) .app {
    box-shadow: 0 0 48px -12px color-mix(in oklch, var(--g2) 40%, transparent);
  }
  :global(:root[data-lv]) .app.bad {
    box-shadow: 0 0 48px -12px color-mix(in oklch, var(--bad) 55%, transparent);
  }
  .app.upd {
    border: 1.5px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  .tl {
    margin-bottom: 8px;
  }
  .app > b {
    font-size: var(--t-lead);
    line-height: 1.2;
    letter-spacing: var(--tr-s);
    max-width: 180px;
  }
  .app .zs,
  .app .cflag {
    margin-top: 4px;
    white-space: normal;
  }
  .app .b {
    margin-top: 12px;
    text-decoration: none;
  }

  .inn {
    grid-area: inn;
    align-self: stretch;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 8px;
    padding: 16px;
    border-radius: var(--r-lg);
    position: relative;
    background: color-mix(in oklch, var(--bg-page) 45%, var(--surface));
    min-width: 0;
  }
  .out {
    grid-area: out;
    display: grid;
    gap: 8px;
    padding: 16px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1px var(--hl);
    min-width: 0;
  }
  .ns {
    flex: 1;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(6.5rem, 1fr));
    grid-auto-rows: minmax(96px, 1fr);
    gap: 6px;
  }
  .ns .n {
    flex-direction: column;
    align-items: flex-start;
    justify-content: space-between;
    padding: 12px;
  }
  .ns .n > :global(svg) {
    width: 20px;
    height: 20px;
    color: var(--ink);
  }
  .ns .n.live::after {
    position: absolute;
    top: 14px;
    right: 14px;
  }
  .os {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
  }
  .n {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
    animation: popin 0.4s calc(0.2s + var(--j, 0) * 45ms) var(--ease) both;
  }
  .ns .n {
    position: relative;
  }
  .n.kb:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .n > :global(svg) {
    color: var(--mute);
  }
  .n > span:last-child {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .n small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .n.bad small {
    color: var(--bad);
    font-weight: 500;
  }
  .n.bad > :global(svg) {
    color: var(--bad);
  }
  .os .n {
    flex: 1 1 210px;
    background: none;
    box-shadow: inset 0 0 0 1px var(--hl);
  }
  .os .n.kb:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .os .n b {
    overflow-wrap: anywhere;
  }
  .os .n.off b {
    color: var(--mute);
    text-decoration: line-through;
    text-decoration-color: var(--hl3);
  }
  .with {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    margin-top: auto;
    padding-top: 12px;
    border-top: 1px solid var(--hl);
  }
  .with > small {
    font-size: var(--t-cap);
    color: var(--mute);
    margin-right: 4px;
  }
  .t {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: var(--h-s);
    padding: 0 10px 0 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
    color: inherit;
    text-decoration: none;
    transition: box-shadow var(--d1) var(--ease);
  }
  .t[href]:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .none {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.35;
  }

  /* Something happens here right now. */
  .n.live::after {
    content: "";
    width: 6px;
    height: 6px;
    margin-left: auto;
    border-radius: 50%;
    background: var(--ink);
    flex: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .n.live::after {
      animation: pulse var(--pulse, 2s) ease-in-out infinite;
    }
  }
  @container sec (min-width: 860px) {
    .pic {
      --g: 64px;
      grid-template-columns: fit-content(190px) auto minmax(0, 1fr);
    }
    .app {
      min-width: 180px;
      padding: 26px 24px;
    }
  }
  /* Narrow: the people as a line on top, the app and the house below. */
  @container sec (max-width: 640px) {
    .pic {
      grid-template-columns: minmax(0, 1fr);
      grid-template-areas: "who" "me" "inn" "out";
      row-gap: 28px;
      align-items: start;
    }
    .who {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 4px 12px;
    }
    .who .cap {
      flex-basis: 100%;
    }
    .fr {
      margin: 0;
    }
    .ns {
      grid-auto-rows: auto;
    }
    .app {
      grid-template-columns: auto minmax(0, 1fr) auto;
      justify-items: start;
      align-items: center;
      column-gap: 16px;
      padding: 16px;
      text-align: left;
    }
    .tl {
      grid-row: 1 / span 4;
      margin: 0;
    }
    .app > :not(.tl):not(.b) {
      grid-column: 2;
    }
    .app .b {
      grid-column: 3;
      grid-row: 1 / span 4;
      margin: 0;
    }
  }
  @container sec (max-width: 400px) {
    .inn,
    .out {
      padding: 12px;
    }
    .ns {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  /* The narrowest phones: the button goes under the app's words. */
  @container sec (max-width: 290px) {
    .app .b {
      grid-column: 2;
      grid-row: auto;
      margin-top: 8px;
    }
    .tl {
      grid-row: 1 / span 5;
    }
  }
</style>
