<script lang="ts">
  // An app and what belongs to it (E-578), as one picture: who goes in, the
  // app, what it uses in the house, and dashed what leaves the house. Each
  // part leads to its sheet; a line that carries something right now flows.
  import { obj } from "../../../lib/change";
  import { hostLogo } from "../../../lib/boundary";
  import { appState } from "../../../lib/home";
  import { logoKeys, mark } from "../../../lib/logos";
  import { itemPath } from "../../../lib/route";
  import { word } from "../../../lib/soul";
  import { initials } from "../../../lib/team";
  import { plural, quantity } from "../../../lib/text";
  import { ago } from "../../../lib/time";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Mascot from "../../../ds/Mascot.svelte";
  import { doneAt, type AppPage } from "./page.svelte";

  let { s }: { s: AppPage } = $props();
  const app = $derived(s.app!);
  const recent = (iso?: string) => !!iso && Date.now() - Date.parse(iso) < 36e5 * 1.5;

  // Who goes in: people as the cell knows them, and the agents at work on it.
  const may = $derived(app.cutOff || app.firstSignIn.pending || s.block ? [] : app.owner ? [app.owner] : (s.bound?.mayOpen ?? []));
  const agents = $derived((s.wiring?.nodes ?? []).filter((n) => n.kind === "agent").map((n) => n.title));
  const signed = $derived(new Set(s.bound?.signedIn ?? []));
  const faces = $derived([...may].sort((x, y) => Number(signed.has(y)) - Number(signed.has(x))).slice(0, 6).map((u) => s.names[u] ?? u));
  const people = $derived(app.cutOff ? "Nobody, while it is cut off" : app.owner || app.open || s.block || app.firstSignIn.pending ? s.who : s.bound ? `${!app.groups.length && may.length > 2 ? "All " : ""}${plural(may.length, "person", "people")}${agents.length ? ` and ${agents.length === 1 ? "an agent" : `${agents.length} agents`}` : ""}` : s.who);
  const which = $derived(app.cutOff || app.owner || app.open || s.block || app.firstSignIn.pending || !s.bound ? "" : app.groups.length ? s.who : "everyone with an account");

  // In the house. Order by what people know first.
  type Part = { key: string; icon: IconName; title: string; note: string; open?: () => void; href?: string; tone?: "bad" | "wait"; live?: boolean };
  const list = (x: unknown) => (Array.isArray(x) ? x : []);
  const without = (need: string) => app.without.some((w) => w.need === need);
  const house = $derived<Part[]>([
    ...(app.open || s.block ? [] : [{ key: "in", icon: "login" as const, title: "Sign-in", note: app.firstSignIn.pending ? "not set up yet" : s.authMode === "oidc" || app.reach !== "anyone" || app.owner ? "with your account" : "its own accounts", tone: app.firstSignIn.pending ? ("wait" as const) : undefined, open: s.adminWay ? () => s.show("signin") : s.actsFor ? () => s.show("acts") : s.admin && !app.owner ? () => s.show("access") : undefined }]),
    ...(app.data ? [{ key: "files", icon: "files" as const, title: "Storage", note: app.data.secondCopy === "Copying" ? "being copied now" : `${quantity(app.data.size)}${s.copyOn ? ", twice" : ""}`, live: app.data.secondCopy === "Copying", open: () => s.show("store") }] : []),
    ...(s.needs.database ? [{ key: "db", icon: "db" as const, title: "Database", note: s.engine, ...(s.mine ? { open: () => s.show("database") } : s.admin ? { href: itemPath("/databases", app.name) } : {}) }] : []),
    ...(app.mail || s.needs.mail === true || s.needs.mailboxes === true ? [{ key: "mail", icon: "mail" as const, title: "Mail", note: without("mail") ? "sends none" : app.mail?.sends ? "sends for you" : app.mailboxes ? "people's own" : app.mail ? "sends none" : "waits for a login", tone: !app.mail && !without("mail") && !app.mailboxes ? ("wait" as const) : undefined, open: () => s.show("mail") }] : []),
    ...(s.talks ? [{ key: "ai", icon: "ai" as const, title: "AI", note: plural(Math.max(1, list(s.needs.models).length), "model"), live: s.wiring?.links.some((l) => l.via === "model" && recent(l.used?.last)), open: () => s.show("models") }] : []),
    ...(s.wantsCalls || s.needs.turn === true ? [{ key: "calls", icon: "phone" as const, title: "Calls", note: s.wantsCalls ? (app.sfu?.ready ? "its own call server" : "call server starts") : "relayed here", tone: s.wantsCalls && !app.sfu?.ready ? ("wait" as const) : undefined, open: () => s.show("calls") }] : []),
    ...(app.credentials.length ? [{ key: "keys", icon: "key" as const, title: "Keys", note: s.missing.length ? `${plural(s.missing.length, "is", "are")} missing` : `${app.credentials.filter((c) => c.set).length} of ${app.credentials.length} set`, tone: s.missing.length ? ("bad" as const) : undefined, open: () => s.show("keys") }] : []),
    ...(app.owner || app.copyOf ? [] : [{ key: "backup", icon: "backup" as const, title: "Backup", note: s.backups?.some((b) => b.phase === "Running") ? "running now" : s.lastOk ? ago(doneAt(s.lastOk)) : "not yet", live: s.backups?.some((b) => b.phase === "Running"), open: () => s.show("backups") }]),
    ...(app.knowledge && !app.knowledge.off ? [{ key: "know", icon: "know" as const, title: "Knowledge", note: "people find it there", ...(s.admin ? { open: () => s.show("knowledge") } : {}) }] : []),
  ]);

  // The apps it works with: through its tools, a database they share, or calls the cell counted.
  const friends = $derived.by(() => {
    const found = new Map<string, string>();
    for (const u of [...app.appTools, ...app.usedBy]) found.set(u.app, u.title);
    const shared = s.needs.sharedDatabase;
    if (typeof shared === "string") found.set(shared, shared);
    for (const l of s.wiring?.links ?? []) for (const id of [l.from, l.to]) if (id.startsWith("app/") && id !== `app/${app.name}`) found.set(id.slice(4), s.wiring!.nodes.find((n) => n.id === id)?.title ?? id.slice(4));
    for (const o of s.others) if (obj(obj(o.spec).needs).sharedDatabase === app.name) found.set(o.name, o.title || o.name);
    return [...found].map(([name, title]) => {
      const o = s.others.find((x) => x.name === name);
      return { name, title: o?.title || title, mark: mark(o ? logoKeys(o) : [name]) };
    });
  });

  // Out of the house: the places it asked for, the mail server of someone else, devices in the company's network.
  type Out = Part & { logo?: ReturnType<typeof mark>; off?: boolean };
  const away = $derived<Out[]>(app.copyOf ? [] : [
    ...(s.bound?.hosts ?? [])
      .toSorted((a, b) => Number(b.new) - Number(a.new) || b.lookups + b.refused - a.lookups - a.refused)
      .map((h): Out => ({ key: h.host, icon: "globe", logo: mark(hostLogo(h.host)), title: h.host, note: h.refused ? "it tried, and may not" : `${h.new ? "new, " : ""}${h.lookups.toLocaleString("en")} times this week`, off: h.refused > 0, live: !h.refused && recent(h.last), open: () => ((s.way = h.host), s.show("way")) })),
    ...(app.mail?.relay ? [{ key: "relay", icon: "mail" as const, title: app.mail.relay, note: "carries its mail", open: () => s.show("mail") }] : []),
    ...list(s.needs.outbound).map(obj).map((o, i): Out => ({ key: `o${i}`, icon: o.address ? "lan" : "net", title: String(o.purpose || o.address || `Port ${o.port || "any"}`), note: o.address ? "in your network" : o.port ? `port ${o.port}` : "every port", open: () => s.show("outside") })),
  ]);
  const shown = $derived(away.slice(0, away.length === 5 ? 5 : 4));
  const free = $derived(!app.copyOf && s.online && !away.some((a) => a.icon === "globe"));

  const ways = $derived(away.filter((a) => !a.off).length + (free ? 1 : 0));
  const things = $derived(house.filter((h) => h.key !== "backup" && h.key !== "know").length);
  const says = $derived(
    app.cutOff
      ? "It is kept apart: nobody goes in, nothing goes out."
      : s.paused
        ? "It sleeps. What belongs to it stays where it is."
        : `${app.owner ? `${s.who} ${s.mine ? "go" : "goes"} in` : s.block ? "Only other apps go in" : app.open ? "Anyone may go in" : app.firstSignIn.pending ? "Only admins go in for now" : app.groups.length ? `People in ${s.who} may go in` : "Everyone may go in"}. ${things ? `In your house it needs ${word(things)} ${things === 1 ? "thing" : "things"}` : "It needs nothing else in your house"}, ${ways ? `${word(ways)} ${ways === 1 ? "way leads" : "ways lead"} outside` : "and nothing leads outside"}.`,
  );
  const busy = $derived(s.up && !!s.week?.busy);
  const st = $derived(appState(app));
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
      <span class="fs">{#each faces as f, i (i)}<span class="fa" style:z-index={9 - i} style:--j={i} title={f}>{initials(f)}</span>{/each}{#if may.length > faces.length}<span class="fa plus">+{may.length - faces.length}</span>{/if}</span>
      {#each agents.slice(0, 2) as a (a)}<span title="Agent {a}"><Mascot mood={s.working ? "think" : "neutral"} size={26} ring /></span>{/each}
    </span>
  {/if}
  <b>{people}</b>
  {#if which}<small>{which}</small>{/if}
{/snippet}

<section class="dsec">
  <div class="ch"><span class="ct"><Icon name="map" /><span>{s.title} and what belongs to it</span></span>{#if s.sees}<button class="lk" onclick={() => s.show("wiring")}>Everything it works with ›</button>{/if}</div>
  <div class="ds-b"><b>{says}</b><span>Solid is what stays in your house. Dashed is what leaves it. Tap any part.</span></div>

  <div class="pic" class:asleep={s.paused || app.cutOff}>
    {#if s.admin && !app.owner && !s.block}<button type="button" class="who kb" onclick={() => s.show("access")}>{@render goes()}</button>{:else}<div class="who">{@render goes()}</div>{/if}

    <div class="me" class:busy>
      <div class="app" class:upd={s.badge === "upd" || s.badge === "work"}>
        <span data-hero class="tl"><AppIcon title={s.title} mark={s.mark} state={s.badge} size={64} /></span>
        <b>{s.purpose || s.title}</b>
        <small>{[s.purpose && s.purpose !== s.title ? s.title : "", s.runs].filter(Boolean).join(" ")}</small>
        {#if s.badge === "work"}<span class="cflag warn"><i></i><span>I am repairing it</span></span>
        {:else if s.badge === "new"}<span class="cflag warn"><i></i><span>Being set up</span></span>
        {:else}<span class="zs {st.tone}"><i></i>{s.badge === "upd" && st.tone === "ok" ? "Updating" : st.label}</span>{/if}
        {#if s.paused && s.admin}{#if s.pauseAsked}<small>It starts in a moment</small>{:else}<button class="b p" onclick={() => s.setPaused(false)}>Start</button>{/if}
        {:else if app.url && !app.cutOff && !s.paused}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={11} /></a>{/if}
      </div>
    </div>

    <div class="inn" class:busy={house.some((h) => h.live)}>
      <span class="cap">In your house</span>
      {#if house.length}<div class="ns">{#each house as p, i (p.key)}{@render node(p, i)}{/each}</div>
      {:else}<p class="none">It needs nothing but itself.</p>{/if}
      {#if friends.length || app.copyOf}
        <div class="with">
          <small>{app.copyOf ? "A copy of" : "Works with"}</small>
          {#if app.copyOf}{@const o = s.others.find((x) => x.name === app.copyOf!.app)}<a class="t" href={itemPath("/apps", app.copyOf.app)}><AppIcon title={o?.title || app.copyOf.app} mark={mark(o ? logoKeys(o) : [app.copyOf.app])} size={20} />{o?.title || app.copyOf.app}</a>{/if}
          {#each friends.slice(0, 5) as f (f.name)}<a class="t" href={itemPath("/apps", f.name)}><AppIcon title={f.title} mark={f.mark} size={20} />{f.title}</a>{/each}
          {#if friends.length > 5}<button class="lk" onclick={() => s.show("wiring")}>{friends.length - 5} more ›</button>{/if}
        </div>
      {/if}
    </div>

    <div class="out" class:busy={!app.cutOff && away.some((a) => a.live)}>
      <span class="cap">Outside</span>
      {#if app.cutOff}<p class="none">Closed, while it is cut off.</p>
      {:else if shown.length || free}
        <div class="os">
          {#each shown as a, i (a.key)}
            <button type="button" class="n kb" class:off={a.off} onclick={a.open} style:--j={i}>
              {#if a.logo}<AppIcon title={a.title} mark={a.logo} size={22} />{:else}<Icon name={a.icon} />{/if}<span><b>{#each a.title.split(/(?<=\.)/) as part}{part}<wbr />{/each}</b><small>{a.note}</small></span>
            </button>
          {/each}
          {#if free}{@render node({ key: "net", icon: "globe", title: "The internet", note: s.bound ? "open, and it asked for nothing this week" : "websites and services", open: () => s.show("outside") }, 0)}{/if}
          {#if away.length > shown.length}<button class="lk" onclick={() => s.show("outside")}>{away.length - shown.length} more ›</button>{/if}
        </div>
      {:else}
        <p class="none">Nothing. It works without the internet.{#if !app.copyOf}{" "}<button class="lk" onclick={() => s.show("outside")}>What it may reach ›</button>{/if}</p>
      {/if}
    </div>
  </div>
</section>

<style>
  .pic {
    --g: 28px;
    display: grid;
    grid-template-columns: fit-content(172px) auto minmax(0, 1fr);
    grid-template-areas: "who me inn" ". . out";
    column-gap: var(--g);
    row-gap: 20px;
    align-items: center;
    margin-top: var(--s5);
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
  button.who {
    margin: -10px -12px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: none;
  }
  button.who:hover {
    background: var(--tint);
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

  /* The app, and the lines that belong to it. */
  .me {
    grid-area: me;
    position: relative;
  }
  .me::before,
  .me::after {
    content: "";
    position: absolute;
    top: calc(50% - 0.75px);
    width: var(--g);
    height: 1.5px;
    background: var(--ink);
    animation: growx 0.4s 0.35s var(--ease) both;
  }
  .me::before {
    right: 100%;
    transform-origin: 100% 50%;
  }
  .me::after {
    left: 100%;
    transform-origin: 0 50%;
  }
  .app {
    display: grid;
    justify-items: center;
    gap: 4px;
    min-width: 156px;
    padding: 22px 20px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    text-align: center;
  }
  .app.upd {
    box-shadow: none;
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
    position: relative;
    display: flex;
    flex-direction: column;
    justify-content: center;
    gap: 8px;
    padding: 16px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1px var(--ink);
    min-width: 0;
  }
  .out {
    grid-area: out;
    position: relative;
    display: grid;
    gap: 8px;
    padding: 16px;
    border-radius: var(--r-lg);
    border: 1px dashed var(--hl3);
    min-width: 0;
  }
  .out::before {
    content: "";
    position: absolute;
    left: 32px;
    bottom: 100%;
    width: 1.5px;
    height: 21px;
    background: repeating-linear-gradient(180deg, var(--hl3) 0 4px, transparent 4px 8px);
    background-size: 100% 8px;
  }
  .ns {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(146px, 1fr));
    gap: 6px;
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
  .t:hover {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .none {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
    line-height: 1.35;
  }
  .asleep .me::before,
  .asleep .me::after {
    background: var(--hl3);
  }
  .asleep .app,
  .asleep .inn {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }

  /* Something goes along this line right now. */
  .busy.me::before,
  .inn.busy::before,
  .n.live::after {
    content: "";
  }
  .busy.me::before {
    background: repeating-linear-gradient(90deg, var(--ink) 0 10px, color-mix(in oklch, var(--ink) 24%, transparent) 10px 16px);
    background-size: 16px 100%;
  }
  .n.live::after {
    width: 6px;
    height: 6px;
    margin-left: auto;
    border-radius: 50%;
    background: var(--ink);
    flex: none;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .busy.me::before {
      animation: growx 0.4s 0.35s var(--ease) both, along 0.9s linear infinite;
    }
    :global(:root[data-lv]) .out.busy::before {
      animation: down 0.9s linear infinite;
    }
    :global(:root[data-lv]) .n.live::after {
      animation: pulse var(--pulse, 2s) ease-in-out infinite;
    }
  }
  @keyframes along {
    to {
      background-position: 16px 0;
    }
  }
  @keyframes down {
    to {
      background-position: 0 8px;
    }
  }

  @container sec (min-width: 860px) {
    .pic {
      --g: 36px;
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
      --g: 20px;
      grid-template-columns: minmax(0, 1fr);
      grid-template-areas: "who" "me" "inn" "out";
      row-gap: 18px;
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
    .me::before {
      right: auto;
      left: 32px;
      top: auto;
      bottom: 100%;
      width: 1.5px;
      height: 18px;
      animation-name: growy;
    }
    .busy.me::before {
      background: repeating-linear-gradient(180deg, var(--ink) 0 8px, color-mix(in oklch, var(--ink) 24%, transparent) 8px 16px);
      background-size: 100% 16px;
    }
    .me::after {
      left: 32px;
      top: 100%;
      width: 1.5px;
      height: 18px;
      animation-name: growy;
    }
    .out::before {
      height: 19px;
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
  @container sec (max-width: 340px) {
    .ns {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
