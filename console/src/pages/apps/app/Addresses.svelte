<script lang="ts">
  // Where people open an app (E-330, E-441, E-214, E-358): its names, one of
  // them the address and the others forwarding to it, the cell's own name
  // as the fallback, its other addresses, the vendor's apps for people's
  // devices, and the ports it opens besides the web. A name that waits for
  // the admin's DNS record opens by itself and says exactly what to set.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { obj, open, type Change } from "../../../lib/change";
  import { andList } from "../../../lib/deploy";
  import { askedPorts, portRows, portsChange, portsIn, proto, same, type Port, type PortRow, type Proto } from "../../../lib/ports";
  import { itemPath } from "../../../lib/route";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";
  import Address from "../../../ds/viz/Address.svelte";

  type App = components["schemas"]["App"];
  type State = components["schemas"]["DomainState"];
  type Act = (what: () => Promise<{ text: string; task?: string }>) => Promise<void>;
  let {
    app,
    admin,
    changes,
    ask,
    act,
    outcome,
    asking = $bindable(),
    copy,
    copied,
    wantsCalls,
    block,
  }: {
    app: App;
    admin: boolean;
    changes: Change[];
    /** A change of the app that keeps its own failure. */
    ask: (patch: Record<string, unknown>, reason: string) => Promise<void>;
    act: Act;
    outcome: (c: Change) => { text: string };
    asking: boolean;
    copy: (text: string) => void;
    copied: string;
    wantsCalls: boolean;
    /** A database on its own: no web address. */
    block: boolean;
  } = $props();

  const title = $derived(app.title || app.name);
  const cellDomain = location.hostname.replace(/^console\./, "");
  const access = $derived(obj(obj(app.spec).access));
  const cellHost = $derived(`${String(access.subdomain ?? app.name)}.${cellDomain}`);
  const main = $derived(String(access.domain ?? ""));
  const aliases = $derived((access.aliases as string[] | undefined) ?? []);
  type Host = { name: string; subdomain: string; kind?: string; domain?: string };
  const hosts = $derived((access.hosts as Host[] | undefined) ?? []);
  const hostAddr = (h: Host) => `${h.subdomain}.${cellDomain}`;
  const free = $derived(hosts.filter((h) => !h.domain));
  const addr = $derived(app.url?.replace(/^https:\/\//, "").replace(/\/$/, "") ?? cellHost);
  const editable = $derived(admin && !app.owner && !app.copyOf);
  const pending = $derived(changes.some((c) => open(c) && c.action === "update" && ["domain", "aliases", "hosts"].some((k) => k in obj(obj(c.patch).access))));

  // Each name as the spec has it, with its state once the operator saw it.
  type Name = { name: string; main: boolean; host?: Host; st?: State };
  const names = $derived<Name[]>([
    ...(main ? [{ name: main, main: true, st: app.domain?.name === main ? app.domain : undefined }] : []),
    ...aliases.map((n) => ({ name: n, main: false, st: app.aliases.find((a) => a.name === n) })),
    ...hosts.filter((h) => h.domain).map((h) => ({ name: h.domain!, main: false, host: h, st: app.hosts.find((s) => s.name === h.name && s.domain?.name === h.domain)?.domain })),
  ]);
  // A certificate whose issuing failed says so: the admin has to look.
  const kind = (st?: State) => (!st ? "asked" : st.state === "Live" ? "live" : st.state === "Issuing" ? (st.message ? "failing" : "issuing") : st.record ? "dns" : "blocked");
  const word = { asked: "Asked for", live: "Live", issuing: "Getting a certificate", failing: "Certificate not issued", dns: "Waiting for DNS", blocked: "Not possible here" } as const;
  const tone = { asked: "none", live: "ok", issuing: "wait", failing: "bad", dns: "wait", blocked: "bad" } as const;
  const count = (k: string) => names.filter((n) => kind(n.st) === k).length;
  const waits = $derived(count("dns") + count("failing") + count("blocked"));

  // Overview first: a name opens on a click, or by itself while it needs
  // the admin: its DNS record, or a certificate that failed.
  let toggled = $state<Record<string, boolean>>({});
  const isOpen = (n: Name) => toggled[n.name] ?? ["dns", "failing"].includes(kind(n.st));
  // DNS, certificate, live: how far a name is, as three steps.
  const steps = ["DNS record", "Certificate", "Live"] as const;
  const at = (st?: State) => (!st ? -1 : st.state === "Live" ? 3 : st.state === "Issuing" ? 1 : st.record ? 0 : -1);

  let adding = $state<string | null>(null);
  let target = $state("");
  let sure = $state("");
  let busy = $state(false);
  let failed = $state<unknown>(null);
  // Several names at once, by spaces, commas or lines; a pasted link gives its name.
  const clean = (s: string) => s.trim().toLowerCase().replace(/^https?:\/\//, "").replace(/[/?#].*$/, "").replace(/\.$/, "");
  const typed = $derived([...new Set((adding ?? "").split(/[\s,;]+/).map(clean).filter(Boolean))]);
  const problem = (n: string) =>
    !/^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$/.test(n)
      ? `${n} is not a domain name. Type one like shop.example.org.`
      : n.endsWith(`.${cellDomain}`)
        ? `${n} is a name of the cell's own domain. ${title} already has ${cellHost}.`
        : names.some((x) => x.name === n)
          ? `${title} already has ${n}.`
          : "";
  const wrong = $derived(typed.map(problem).find(Boolean) ?? (target && typed.length > 1 ? "A host takes one name of your own." : ""));

  async function send(patch: Record<string, unknown>, reason: string) {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      await ask({ access: patch }, reason);
      adding = null;
      sure = "";
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
  function add(e: SubmitEvent) {
    e.preventDefault();
    if (!typed.length || wrong) return;
    const list = typed.join(", ");
    const h = hosts.find((x) => x.name === target);
    if (h) send({ hosts: hosts.map((x) => (x === h ? { ...x, domain: typed[0] } : x)) }, `lead ${typed[0]} to ${hostAddr(h)} of ${title}, from the console`);
    // The first name an app gets is its address.
    else if (!main && !aliases.length) send({ domain: typed[0], aliases: typed.slice(1) }, `put ${title} on ${list}, from the console`);
    else send({ aliases: [...aliases, ...typed] }, `add ${list} to ${title}, from the console`);
  }
  const makeMain = (n: string) => send({ domain: n, aliases: [...(main ? [main] : []), ...aliases.filter((a) => a !== n)] }, `make ${n} the address of ${title}, from the console`);
  const backToCell = () => send({ domain: null, aliases: [main, ...aliases] }, `make ${cellHost} the address of ${title} again, from the console`);
  const remove = (n: Name) =>
    send(
      n.main ? { domain: null } : n.host ? { hosts: hosts.map((x) => (x === n.host ? Object.fromEntries(Object.entries(x).filter(([k]) => k !== "domain")) : x)) } : { aliases: aliases.filter((a) => a !== n.name) },
      `remove ${n.name} from ${title}, from the console`,
    );

  // A name that is stuck goes to the agent with the platform's own words.
  let asked = $state<Record<string, { text: string; task?: string; bad?: boolean }>>({});
  async function askAgent(n: Name) {
    asked[n.name] = { text: "Asking" };
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: app.name, input: `${n.name}, a domain of ${title}, is stuck at "${word[kind(n.st)]}". The platform says: ${n.st?.message ?? "nothing"}. What should I do?` } }));
      asked[n.name] = { text: "Ops is looking into it.", task: t.name };
    } catch (e) {
      asked[n.name] = { text: e instanceof Error ? e.message : String(e), bad: true };
    }
  }
  const stuck = (st?: State) => kind(st) === "failing" || (kind(st) === "dns" && !!st?.answers?.length);

  // The vendor's apps for people's devices (E-358).
  const platforms = { desktop: ["desktop", "Windows, macOS and Linux"], ios: ["phone", "iPhone and iPad"], android: ["phone", "Android"] } as const;
  const site = (url: string) => new URL(url).host.replace(/^www\./, "");

  // Ports besides the web address (E-214): a draft of the whole list,
  // proposed as one change, since the patch replaces the list.
  const askedP = $derived(askedPorts(changes));
  const rows = $derived(portRows(app, askedP));
  const declared = $derived(portsIn(app.spec) ?? []);
  const portAddress = $derived(rows.find((r) => r.address)?.address);
  const blank = () => ({ port: null as number | null, protocol: "UDP" as Proto, name: "", description: "", targetPort: null as number | null, service: "" });
  let draft = $state<Port[] | null>(null);
  let next = $state(blank());
  let deeper = $state(false);
  let portFailed = $state("");
  const suggested = $derived(next.port ? `${next.protocol.toLowerCase()}-${next.port}` : "");
  const candidate = $derived.by((): Port | null => {
    if (!next.port) return null;
    const p: Port = { name: next.name.trim() || suggested, port: next.port, protocol: next.protocol };
    if (next.description.trim()) p.description = next.description.trim();
    if (next.targetPort && next.targetPort !== next.port) p.targetPort = next.targetPort;
    if (next.service.trim()) p.service = next.service.trim();
    return p;
  });
  const clash = $derived(candidate && draft?.find((d) => d.name === candidate.name || (d.port === candidate.port && proto(d) === proto(candidate))));
  const drafted = $derived(draft ? portsChange(declared, draft) : "");
  function editPorts() {
    portFailed = "";
    next = blank();
    draft = declared.map((p) => ({ ...p }));
  }
  function addPort(e: SubmitEvent) {
    e.preventDefault();
    if (!candidate || clash || !draft) return;
    draft = [...draft, candidate];
    next = blank();
  }
  async function savePorts() {
    if (asking || !draft || !drafted) return;
    asking = true;
    portFailed = "";
    const ports = draft;
    let refused = "";
    await act(async () => {
      try {
        const c = must(await api.PATCH("/v0/apps/{name}", { params: { path: { name: app.name } }, body: { patch: { access: { ports } }, reason: `${drafted.charAt(0).toUpperCase()}${drafted.slice(1)}, from the console` } }));
        draft = null;
        return outcome(c);
      } catch (e) {
        refused = e instanceof Error ? e.message : String(e);
        throw e;
      }
    });
    portFailed = refused;
    asking = false;
  }
  const portTone = (r: PortRow) => (r.closing ? "none" : r.state === "Open" ? "ok" : r.state === "Blocked" ? "bad" : "wait");
  const portWord = (r: PortRow) => (r.closing ? "Closing" : ({ Open: "Open", Internal: "Inside the cell", Waiting: "Opening", Blocked: "Blocked", Asked: "Asked for" } as const)[r.state]);
  const leadsTo = (p: Port) => (p.service ? `Leads to ${p.service}` : `Leads into ${title}`);
</script>

{#snippet state(t: string, w: string)}<span class="zs {t}"><i></i>{w}</span>{/snippet}

{#if !block}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">Where people open {title}</span>
      <span class="ap-z">{@render state(waits ? "wait" : "ok", waits ? `${plural(waits, "name waits", "names wait")} for you` : "Every name works")}<span>{names.length ? `${plural(names.length + 1, "name")}, ${count("live") + 1} live` : "Your own domain is one step away"}</span></span>
    </div>
    <span class="ap-a">
      {#if app.url}<button class="b" onclick={() => copy(app.url!)}><Icon name={copied === app.url ? "check" : "copy"} size={13} />{copied === app.url ? "Copied" : "Copy"}</button>
        <a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={11} /></a>{/if}
    </span>
  </div>
  <Address first={addr} more={names.length} />

  <h3 class="ax-h">Its names</h3>
  <div class="ax-card">
    {#each names as n (n.name)}
      {@const k = kind(n.st)}
      {@const st = n.st}
      {@const records = [st?.record, st?.record6].filter((r) => !!r)}
      {@const said = asked[n.name]}
      <Row icon={n.main ? "globe" : "arrow"} title={n.name} note={n.main ? "Main address" : n.host ? `Leads to ${hostAddr(n.host)}` : `Forwards to ${addr}`}>
        {#snippet trail()}{@render state(tone[k], word[k])}<button class="lk" aria-expanded={isOpen(n)} onclick={() => (toggled[n.name] = !isOpen(n))}>{isOpen(n) ? "Less" : "More"} ›</button>{/snippet}
      </Row>
      {#if isOpen(n)}
        <div class="ax-open">
          {#if st}
            <ol class="stp3" aria-label="How far {n.name} is">
              {#each steps as s, i (s)}<li class:done={i < at(st) || at(st) === 3} class:now={i === at(st) && at(st) < 3}><i></i>{s}</li>{/each}
            </ol>
          {/if}
          {#if k === "dns"}
            <p class="ax-note">Set {records.length > 1 ? "these records" : "this record"} at your domain provider. The cell checks every half minute and goes on by itself.</p>
            <div class="recs">
              {#each records as r (r.type)}
                <span class="rt">{r.type}</span>
                <button class="cv" onclick={() => copy(r.name)} title="Copy">{r.name}<Icon name={copied === r.name ? "check" : "copy"} size={11} /></button>
                <Icon name="arrow" size={12} />
                <button class="cv" onclick={() => copy(r.value)} title="Copy">{r.value}<Icon name={copied === r.value ? "check" : "copy"} size={11} /></button>
              {/each}
            </div>
            <p class="ax-note">DNS answers {st?.answers?.length ? st.answers.join(", ") : "nothing yet"}.{st?.message ? ` ${st.message}.` : ""}</p>
          {:else if k === "issuing" || k === "failing"}
            <p class="ax-note" class:bad={!!st?.message}>{st?.message ? `${st.message}.` : `DNS points ${n.name} at the cell. Its certificate comes in about a minute.`}</p>
            {#if st?.detail}<Tech cells={distinct([["The certificate authority says", st.detail]])} />{/if}
          {:else if k === "live"}
            <p class="ax-note">{n.main ? `Links, sign-ins and ${title}'s own settings use ${n.name}.` : n.host ? `Leads to ${hostAddr(n.host)} under its own name.` : `Forwards people to ${addr}, path and query kept.`} Keep the DNS {records.length > 1 ? "records" : "record"} set.</p>
          {:else if k === "blocked"}
            <p class="ax-note bad">{st?.message}.</p>
          {:else}
            <p class="ax-note">{n.host && app.firstSignIn.pending ? `It leads to ${hostAddr(n.host)} once ${title}'s setup is done.` : `The cell takes ${n.name} up within a minute.`}</p>
          {/if}
          <div class="ax-acts gap">
            {#if stuck(st)}
              {#if said?.task}<a class="lk" href={itemPath("/agents", said.task)}>Follow Ops ›</a>
              {:else}<button class="b" disabled={said?.text === "Asking"} onclick={() => askAgent(n)}><Icon name="chat" size={13} />Ask the agent</button>{#if said}<span class="ax-note" class:bad={said.bad}>{said.text}</span>{/if}{/if}
            {/if}
            {#if editable && !pending}
              {#if sure === n.name}
                <button class="b p" onclick={() => remove(n)}>Yes, remove it</button><button class="b" onclick={() => (sure = "")}>Cancel</button>
                <span class="ax-note">Links to it break.{n.main ? ` ${title} goes back to ${cellHost}.` : ""}</span>
              {:else}
                {#if !n.main && !n.host && k === "live"}<button class="b" onclick={() => makeMain(n.name)}>Make it the main address</button>{/if}
                <button class="b" onclick={() => (sure = n.name)}>Remove</button>
              {/if}
            {/if}
          </div>
        </div>
      {/if}
    {/each}
    <Row icon="cloud" title={cellHost} note={!main ? "Main address" : addr === cellHost ? `Main address until ${main} is live` : "Always works, also when your domain's DNS breaks"}>
      {#snippet trail()}{#if editable && !pending && main}<button class="lk" onclick={backToCell}>Make it the main address ›</button>{:else}{@render state("ok", "Live")}{/if}{/snippet}
    </Row>
    {#each app.hosts as h (h.name)}
      <Row icon="net" title={h.address.replace(/^https?:\/\//, "")} note="Its {h.name}">
        {#snippet trail()}<button class="lk" onclick={() => copy(h.address)}>{copied === h.address ? "Copied" : "Copy"}</button>{/snippet}
      </Row>
    {/each}
  </div>
  {#if editable}
    {#if pending}<p class="ax-note">A change of its names is on its way.</p>
    {:else if adding === null}<div class="ax-acts gap"><button class="b" onclick={() => ((adding = ""), (target = ""), (failed = null))}><Icon name="plus" size={13} />{names.length ? "Add a domain" : "Use your own domain"}</button></div>
    {:else}
      <form class="ax-form gap" onsubmit={add}>
        <label class="ax-fl">{names.length ? "More domains of your own" : "A domain of your own"}
          <input bind:value={adding} {@attach (el) => el.focus()} placeholder="shop.example.org" autocomplete="off" spellcheck="false" aria-invalid={!!wrong} />
          <small class:bad={!!wrong}>{wrong || (target ? "It leads to that address once DNS points it at the cell." : !names.length ? `Several with spaces or commas. The first becomes ${title}'s address; the others forward to it.` : `Several with spaces or commas. They forward people to ${addr}.`)}</small>
        </label>
        {#if free.length}
          <label class="ax-fl">Leads to
            <select bind:value={target}>
              <option value="">{title}, at {addr}</option>
              {#each free as h (h.name)}<option value={h.name}>{hostAddr(h)}</option>{/each}
            </select>
          </label>
        {/if}
        {#if failed}<Failure error={failed} doing="changing the names of {title}" />{/if}
        <div class="ax-acts">
          <button class="b p" type="submit" disabled={!typed.length || !!wrong || busy}>{typed.length > 1 ? `Add ${typed.length} domains` : "Add it"}</button>
          <button class="b" type="button" onclick={() => ((adding = null), (failed = null))}>Cancel</button>
        </div>
      </form>
    {/if}
    {#if failed && adding === null}<Failure error={failed} doing="changing the names of {title}" />{/if}
  {/if}
{/if}

{#if app.downloads.length || app.clients.length}
  <h3 class="ax-h">On people's devices</h3>
  <div class="ax-card">
    {#each app.downloads as d (d.url)}
      <Row icon={platforms[d.platform][0]} title={d.name} note="{platforms[d.platform][1]} · from {site(d.url)}">
        {#snippet trail()}<a class="b" href={d.url} target="_blank" rel="noopener noreferrer">Get it<Icon name="go" size={11} /></a>{/snippet}
      </Row>
    {/each}
    {#each app.clients as c (c.name)}
      <Row icon="phone" title={c.name} note="Signs in with the cell's accounts">
        {#snippet trail()}<button class="lk" onclick={() => copy(c.clientId)}>{copied === c.clientId ? "Copied" : "Copy its ID"}</button>{/snippet}
      </Row>
    {/each}
  </div>
  <p class="ax-note">Asked for the server's address, people type {addr}. They sign in with their cell account, as on the web.</p>
  {#if app.clients[0]?.issuer}<Tech cells={distinct([["Sign-in address", app.clients[0].issuer], ...app.clients.map((c) => [`${c.name}, client ID`, c.clientId] as [string, string])])} />{/if}
{/if}

{#if rows.length || (admin && !app.owner)}
  <h3 class="ax-h">Ports besides the web</h3>
  {#if rows.length}
    <div class="ax-card">
      {#each rows as r (`${r.state}:${r.name}`)}
        <Row icon="net" title={r.description || r.name} note="{r.protocol} {r.port}{r.targetPort && r.targetPort !== r.port ? `, ${r.targetPort} inside` : ''}{!r.closing && (r.state === 'Blocked' || r.state === 'Internal' || (r.state === 'Waiting' && r.message)) ? ` · ${r.message || 'An admin sees why'}` : ''}" off={r.closing}>
          {#snippet trail()}
            {#if r.address && !r.closing}{@const at = `${addr || r.address}:${r.port}`}<button class="lk" onclick={() => copy(at)}>{copied === at ? "Copied" : "Copy"}</button>{/if}
            {@render state(portTone(r), portWord(r))}
          {/snippet}
        </Row>
      {/each}
    </div>
    {#if app.certificate}<p class="ax-note">{app.certificate.ready ? `${title} encrypts its own connections with a certificate for ${andList(app.certificate.names)}, renewed by itself.` : `${title} waits for its certificate${app.certificate.message ? `: ${app.certificate.message}` : ""}.`}</p>{/if}
    {#if rows.some((r) => r.state === "Open")}<p class="ax-note">A firewall your provider runs in front of the machine must let open ports through too.</p>{/if}
    {#if rows.some((r) => r.address)}<Tech cells={distinct(rows.filter((r) => r.address).map((r) => [r.description || r.name, `${r.address}:${r.port}/${r.protocol.toLowerCase()} (${r.name})`] as [string, string]))} />{/if}
  {:else}
    <p class="ax-note">{wantsCalls ? `Besides its call server, people reach ${title} on its web address only.` : `People reach ${title} on its web address only. Calls, games, mail or devices that speak past the web need a port of their own.`}</p>
  {/if}
  {#if admin && !app.owner}
    {#if askedP}<p class="ax-note">A change of its ports is on its way.</p>
    {:else if !draft}<div class="ax-acts gap"><button class="b" onclick={editPorts}><Icon name="sliders" size={13} />Change ports</button></div>
    {:else}
      <div class="ax-card gap">
        {#each draft as p (p.name)}
          <Row icon="net" title={p.description || p.name} note="{proto(p)} {p.port}{declared.some((d) => same(d, p)) ? '' : ' · new'}">
            {#snippet trail()}<button class="lk" aria-label="Close port {p.name}" onclick={() => (draft = draft!.filter((d) => d !== p))}>Remove</button>{/snippet}
          </Row>
        {:else}<p class="ax-note">No port besides the web address.</p>{/each}
      </div>
      <form class="ax-form gap" onsubmit={addPort}>
        <div class="ax-two">
          <label class="ax-fl">Port<input type="number" min="1" max="65535" required bind:value={next.port} placeholder="7882" /></label>
          <span class="ax-fl">Protocol<span class="ax-chips">{#each ["UDP", "TCP"] as const as p (p)}<button type="button" class:on={next.protocol === p} aria-pressed={next.protocol === p} onclick={() => (next.protocol = p)}>{p}</button>{/each}</span></span>
        </div>
        <label class="ax-fl">What it is for<input bind:value={next.description} maxlength="200" placeholder="Calls from browsers and phones" autocomplete="off" /></label>
        <button type="button" class="lk" aria-expanded={deeper} onclick={() => (deeper = !deeper)}>{deeper ? "Fewer settings" : "Name, and the port or service inside"} ›</button>
        {#if deeper}
          <label class="ax-fl">Name<input bind:value={next.name} placeholder={suggested || "media"} pattern={"[a-z]([a-z0-9\\-]{0,13}[a-z0-9])?"} maxlength="15" autocomplete="off" spellcheck="false" /></label>
          <div class="ax-two">
            <label class="ax-fl">Port inside<input type="number" min="1" max="65535" bind:value={next.targetPort} placeholder={next.port ? String(next.port) : "same"} /></label>
            <label class="ax-fl">Service<input bind:value={next.service} placeholder="the web service" autocomplete="off" spellcheck="false" /></label>
          </div>
        {/if}
        {#if clash}<p class="ax-note bad" role="alert">The list has {clash.name === candidate?.name ? `a port named ${clash.name}` : `${proto(clash)} ${clash.port}`} already.</p>{/if}
        <div class="ax-acts"><button class="b" type="submit" disabled={!candidate || !!clash}><Icon name="plus" size={13} />Add to the list</button></div>
      </form>
      {#if drafted}<p class="ax-note">This {drafted}{portAddress ? ` on ${addr}` : ""}. It applies once someone approves it.</p>{/if}
      {#if portFailed}<p class="ax-note bad" role="alert">{portFailed}</p>{/if}
      <div class="ax-acts gap">
        <button class="b p" disabled={!drafted || asking} onclick={savePorts}>Propose</button>
        <button class="b" onclick={() => (draft = null)}>Cancel</button>
      </div>
    {/if}
  {/if}
{/if}

<style>
  .gap {
    margin-top: var(--s3);
  }
  .stp3 {
    display: flex;
    gap: 6px;
    list-style: none;
    margin: 2px 0 4px;
    padding: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .stp3 li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .stp3 li + li::before {
    content: "";
    width: 16px;
    height: 1.5px;
    background: var(--line);
  }
  .stp3 i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .stp3 .done {
    color: var(--ink);
  }
  .stp3 .done i {
    background: var(--ok);
    box-shadow: none;
  }
  .stp3 .now {
    color: var(--ink);
    font-weight: 600;
  }
  .stp3 .now i {
    background: var(--warn);
    box-shadow: none;
  }
  .recs {
    display: grid;
    grid-template-columns: auto minmax(0, auto) auto minmax(0, auto);
    justify-content: start;
    align-items: center;
    gap: 6px 8px;
    margin: 8px 0 0;
  }
  .rt {
    font-size: var(--t-micro);
    font-weight: 600;
    color: var(--mute);
  }
  .cv {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    padding: 4px 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--ink);
    font: 500 var(--t-cap) / 1.3 ui-monospace, SFMono-Regular, Menlo, monospace;
    overflow-wrap: anywhere;
    text-align: left;
    cursor: pointer;
  }
  .cv:hover {
    background: var(--tint2);
  }
  a.b {
    text-decoration: none;
    gap: 6px;
  }
  small.bad {
    color: var(--bad);
  }
  :global(.ax-card .prow .tr .zs) {
    font-size: var(--t-cap);
    color: var(--t2);
  }
</style>
