<script lang="ts">
  // In and out (E-511, E-552): one sentence on what gets into the cell and
  // what leaves it, the edge as a picture, then a section per way across
  // it. Each item opens its detail; an admin answers a new outside place
  // right at the top. Auditors read everything and change nothing.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { audience, counted, exitKinds, hostLogo, lookupWords, money, nameOf, picture, places, providerLogo, providerPlace, providerTitle, summary, tokens, useKind, wayIn, appOfUse, type BApp, type BExit, type BHost, type BProvider } from "../../lib/boundary";
  import { doors, headOf, iconOf, open as openToAll, skipped } from "../../lib/inout";
  import { logoKeys, mark } from "../../lib/logos";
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
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Gate, { type GateNode } from "../../ds/viz/Gate.svelte";
  import AppEdge from "./AppEdge.svelte";
  import Hosts from "./Hosts.svelte";
  import Outside from "./Outside.svelte";
  import type { PageProps } from "../page";

  let { admin, onnavigate }: PageProps = $props();

  type Boundary = components["schemas"]["Boundary"];
  let b = $state<Boundary | null>(null);
  let apps = $state<components["schemas"]["App"][]>([]);
  let failed = $state<unknown>(null);
  // Web access for agents: admins only; an auditor's read is refused and the row stays away.
  let web = $state<boolean | null>(null);
  let webFailed = $state<unknown>(null);

  async function load() {
    const [rb, ra, rw] = await Promise.allSettled([api.GET("/v0/boundary").then(must), api.GET("/v0/apps").then(must), admin ? api.GET("/v0/web-access").then(must) : Promise.resolve(null)]);
    if (rb.status === "fulfilled") (b = rb.value), (failed = null);
    else failed = rb.reason;
    // The apps only give the logos; without them the tiles show initials.
    if (ra.status === "fulfilled") apps = ra.value;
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
  const pic = $derived(b ? picture(b) : { items: [], lines: [] });
  const node = (i: (typeof pic.items)[number]): GateNode => ({ id: i.id, label: i.label, sub: i.sub, icon: iconOf(i.icon), mark: i.logo?.length ? mark(i.logo) : undefined, warn: i.tone === "warn" });
  const inn = $derived(pic.items.filter((i) => i.side === "in").map(node));
  const out = $derived(pic.items.filter((i) => i.side === "out").map(node));
  const said = $derived(b ? summary(b) : []);
  const net = $derived(b ? places(b) : null);
  const reachWords = { internet: "Reached from the internet", network: "Reached from your network only", none: "Reached from nowhere outside" } as const;

  // The rows of each section.
  const SHOWN = 6;
  const sortedApps = $derived(b ? doors(b) : []);
  const providers = $derived((b?.models.providers ?? []).filter((p) => p.inside || counted(p).length));
  const hosts = $derived(
    (net?.apps ?? [])
      .flatMap((a) => a.hosts.map((h) => ({ a, h })))
      .sort((x, y) => Number(y.h.new) - Number(x.h.new) || y.h.lookups + y.h.refused - (x.h.lookups + x.h.refused)),
  );
  const ways = $derived(exitKinds.map((k) => ({ ...k, es: (b?.exits ?? []).filter((e) => e.kind === k.kind) })).filter((k) => k.es.length));
  const assistants = $derived((b?.exits ?? []).filter((e) => e.kind === "assistant"));
  const support = $derived((b?.exits ?? []).filter((e) => e.kind === "support"));
  const ported = $derived((b?.apps ?? []).filter(skipped));

  // What a new outside place waits for: an admin says it is expected.
  let marked = $state<Record<string, boolean>>({});
  let tried = $state<Record<string, unknown>>({});
  let busy = $state("");
  async function expect(a: BApp, h: BHost) {
    const key = `${a.name}/${h.host}`;
    busy = key;
    delete tried[key];
    try {
      must(await api.PUT("/v0/apps/{name}/expected-hosts", { params: { path: { name: a.name } }, body: { hosts: [...a.expected, h.host] } }));
      marked[key] = true;
      load();
    } catch (e) {
      tried[key] = e;
    } finally {
      busy = "";
    }
  }
  const fresh = $derived((net?.fresh ?? []).filter((f) => !marked[`${f.app.name}/${f.host.host}`]));
  const answered = $derived((net?.apps ?? []).flatMap((a) => a.hosts.filter((h) => marked[`${a.name}/${h.host}`]).map((h) => ({ app: a, host: h }))));

  async function setWeb(on: boolean) {
    webFailed = null;
    try {
      web = must(await api.PUT("/v0/web-access", { body: { enabled: on } })).enabled;
    } catch (e) {
      webFailed = e;
    }
  }

  // The detail one click deeper: an item of the picture or a row's id.
  let shown = $state("");
  const app = $derived(b && shown.startsWith("app:") ? b.apps.find((a) => `app:${a.name}` === shown) : undefined);
  const provider = $derived(b && shown.startsWith("out:provider:") ? b.models.providers.find((p) => `out:provider:${p.name}` === shown) : undefined);
  const kind = $derived(exitKinds.find((k) => shown === `out:${k.kind}`)?.kind ?? (shown === "in:assistants" ? "assistant" : shown === "in:support" ? "support" : undefined));
  const reached = $derived(b && shown.startsWith("in:") ? pic.lines.filter((l) => l.from === shown && l.to.startsWith("app:")).map((l) => b!.apps.find((a) => `app:${a.name}` === l.to)).filter((a) => !!a) : []);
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
  const exitMark = (e: BExit) => mark([e.service ?? "", ...(e.host ? hostLogo(e.host) : []), e.name].filter(Boolean));
  const useTitle = (u: BProvider["users"][number]) => (u.kind === "app" || u.kind === "own" ? (b?.apps.find((a) => a.name === appOfUse(u))?.title ?? u.name) : u.kind === "person" && b ? nameOf(b, u.name) : u.name);
  // What skips the sign-in, counted: the ports and names themselves are one click deeper.
  const skipWords = (a: BApp) => {
    const n = a.ports.length + a.names.length;
    return `${[a.ports.length && plural(a.ports.length, "port"), a.names.length && plural(a.names.length, "extra name")].filter(Boolean).join(" and ")} ${n === 1 ? "skips" : "skip"} the sign-in`;
  };
  const exitNote = (e: BExit) =>
    [e.data, e.region && `region ${e.region}`, e.who?.length && (e.kind === "assistant" ? `of ${e.who.map((w) => (b ? nameOf(b, w) : w)).join(", ")}` : e.kind === "support" ? `let in by ${e.who.join(", ")}` : `used by ${e.who.join(", ")}`), e.until && `until ${new Date(e.until).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}`].filter(Boolean).join(" · ");
</script>

{#snippet lead(name: string, title: string)}<AppIcon {title} mark={appMark(name)} size={32} />{/snippet}
{#snippet icon(n: IconName)}<span class="mt neu"><Icon name={n} size={17} /></span>{/snippet}

{#snippet appRow(a: BApp)}
  <button type="button" class="prow sr" onclick={() => (shown = `app:${a.name}`)}>
    {@render lead(a.name, a.title)}
    <span class="nm">{a.title}<small>{b ? audience(b, a) : ""} · {b ? wayIn(a, b.reach) : ""}</small></span>
    <span class="tr">{#if openToAll(a)}<span class="nw">No sign-in</span>{:else if skipped(a)}<span class="qt">Ports</span>{/if}<Icon name={openToAll(a) ? "globe" : a.wayIn === "oidc" ? "key" : "lock"} size={14} /></span>
  </button>
{/snippet}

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
  <Head title={head.title} sub={said.join(" ")} dot={head.dot} />
  {#if b.problems.length}<p class="miss">Part of this is missing, because a part of the cell did not answer: {b.problems.join("; ")}. <button class="lk" onclick={load}>Try again</button></p>{/if}

  {#if admin && (fresh.length || answered.length)}
    <Need>
      <p class="np">{fresh.length ? `Your apps looked up ${fresh.length === 1 ? "a place" : "places"} on the internet they never reached before. Say whether each is expected; I keep watching the rest.` : "Thanks. I will not ask about these again."}</p>
      {#each [...fresh, ...answered] as f (`${f.app.name}/${f.host.host}`)}
        {@const key = `${f.app.name}/${f.host.host}`}
        <div class="prow">
          {@render lead(f.app.name, f.app.title)}
          <span class="nm">{f.host.host}<small>{f.app.title} · first {ago(f.host.first)} · {lookupWords(f.host)}</small></span>
          <span class="tr">
            {#if marked[key]}<Ok text="expected" />
            {:else}
              <button class="b p" disabled={busy === key} onclick={() => expect(f.app, f.host)}>It's expected</button>
              {#if ask.can}<button class="b" onclick={() => ask.open(`Why does ${f.app.title} reach ${f.host.host}? Is that expected for it?`, `${f.app.title}, In and out`, true)}>Ask</button>{/if}
            {/if}
          </span>
        </div>
        {#if tried[key]}<Failure error={tried[key]} doing="marking {f.host.host} expected for {f.app.title}" onretry={() => expect(f.app, f.host)} />{/if}
      {/each}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="globe" /><span>Your cell's edge</span></span></div>
  <div class="dwrap">
    <section class="dsec">
      <div class="ds-b first"><b>{reachWords[b.reach]}.</b><span>On the left who gets in, on the right what leaves. Press one to see who and what exactly.</span></div>
      <Gate {inn} {out} cell={{ label: "Your cell", sub: plural(b.apps.length, "app") }} apps={b.apps.map((a) => ({ title: a.title, mark: appMark(a.name) }))} onpick={(id) => (shown = id)} />
    </section>
  </div>

  <div class="dgrid">
    <Section icon="team" title="Who opens your apps" statement={said[0] ?? ""} caption="Each app says who may open it and who did in the last 30 days.">
      {#each sortedApps.slice(0, SHOWN) as a (a.name)}{@render appRow(a)}{/each}
      {#if sortedApps.length > SHOWN}<div class="pline0 end"><button class="lk" onclick={() => (shown = "all-apps")}>All {sortedApps.length} apps ›</button></div>{/if}
    </Section>

    <Section icon="ai" title="AI providers" statement={said[1] ?? ""} caption="Counted by the cell's model gateway this month. What was sent is never kept for this page.">
      {#each providers as p (p.name)}
        {@const m = p.inside ? undefined : mark(providerLogo(p))}
        <button type="button" class="prow sr" onclick={() => (shown = `out:provider:${p.name}`)}>
          {#if m}<AppIcon title={providerTitle(p)} mark={m} size={32} />{:else}{@render icon(p.inside ? "server" : "spark")}{/if}
          <span class="nm">{providerTitle(p)}<small>{providerPlace(p)} · {plural(counted(p).length, "user")}</small></span>
          <span class="tr">{#if !p.inside && !p.country && p.name}<span class="nw">Country?</span>{/if}<time>{p.inside ? "free" : money(p.cost, b.models.currency)}</time></span>
        </button>
      {:else}
        <p class="small">No app, agent or person used a model this month.</p>
      {/each}
    </Section>

    <Section icon="net" title="The internet" statement={said[2] ?? ""} caption="The names apps look up before they connect. A lookup is not a connection, and an app that connects by address alone is not seen.">
      {#each hosts.slice(0, 5) as { a, h } (`${a.name}/${h.host}`)}
        <button type="button" class="prow sr" onclick={() => (shown = `app:${a.name}`)}>
          {@render lead(a.name, a.title)}
          <span class="nm">{h.host}<small>{a.title} · {lookupWords(h)}</small></span>
          <span class="tr">{#if h.new}<span class="nw">New</span>{:else if h.refused}<span class="qt">Refused</span>{:else if h.expected}<Ok text="expected" />{/if}</span>
        </button>
      {/each}
      {#if hosts.length || b.platform.some((p) => p.hosts.length)}<div class="pline0 end"><button class="lk" onclick={() => (shown = "out:internet")}>Every place, by app ›</button></div>{/if}
    </Section>

    <Section icon="out" title="Other ways out" statement={ways.length ? `${plural(ways.reduce((n, k) => n + k.es.length, 0), "other way", "other ways")} out, each named here.` : "Nothing else leaves the cell."} caption="Backups, mail, warning channels, outside agents and tools, and the services that sign in with your accounts.">
      {#each ways as k (k.kind)}
        {@const m = exitMark(k.es[0]!)}
        <button type="button" class="prow sr" onclick={() => (shown = `out:${k.kind}`)}>
          {#if m}<AppIcon title={k.label} mark={m} size={32} />{:else}{@render icon(iconOf(k.icon))}{/if}
          <span class="nm">{k.label}<small>{k.es.map((e) => e.name).join(", ")}</small></span>
          <span class="tr">{#if k.es.every((e) => e.encrypted)}<Ok text="encrypted" />{/if}</span>
        </button>
      {/each}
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
      {#each assistants as e, i (i)}{@render exitRow(e)}{/each}
      {#each support as e, i (i)}{@render exitRow(e)}{/each}
      {#each ported as a (a.name)}
        <button type="button" class="prow sr" onclick={() => (shown = `app:${a.name}`)}>
          {@render lead(a.name, a.title)}
          <span class="nm">{a.title}<small>{skipWords(a)}</small></span>
          <span class="tr"><Icon name="go" size={14} /></span>
        </button>
      {/each}
      {#if admin}
        <button type="button" class="prow sr" onclick={() => (shown = "outside")}>
          {@render icon("desktop")}
          <span class="nm">Laptops, servers and tools<small>What may connect from outside, each closed until you open it for one</small></span>
        </button>
      {/if}
    </Section>

    <AskBand title="Worried about what leaves?" sub="Ask who can open an app, what goes to an AI provider, or why an app reached a place. I answer from what the cell records." placeholder="What do you want to know?" about="In and out" suggest={["Who can open our apps from outside?", "What do we send to AI providers?", "Which apps reach the internet?"]} />
  </div>

  {#if app}
    <Sheet title={app.title} icon="apps" wide onclose={close}>
      {#snippet lead()}<AppIcon title={app.title} mark={appMark(app.name)} size={32} />{/snippet}
      {#key app.name}<AppEdge {b} a={app} {admin} onchanged={load} {onnavigate} />{/key}
    </Sheet>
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
              {@render lead(an, useTitle(u))}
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
      {#each list as a (a.name)}{@render appRow(a)}{/each}
    </Sheet>
  {:else if shown === "outside" && admin}
    <Sheet title="Laptops, servers and tools" icon="desktop" wide onclose={close}>
      <Outside {admin} />
    </Sheet>
  {/if}
{/if}

<style>
  .top {
    margin-top: var(--s5);
  }
  .miss {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .np {
    margin: 0 0 var(--s2);
    font-size: var(--t-sm);
    color: var(--t2);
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
</style>
