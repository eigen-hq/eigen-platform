<script lang="ts">
  // The app's own names (E-330, E-441): an overview of every name with its
  // state, one of them the app's address, the others forwarding to it. A
  // name opens to the DNS record to set, what DNS answers now and what to
  // do; a name that waits for the admin's record opens by itself. The cell
  // address stays as a fallback. A host of the app (access.hosts) can have
  // one of its own too (E-442): it leads to that host, not to the app.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { obj, open, type Change } from "../lib/change";
  import { itemPath } from "../lib/route";
  import Button from "../lib/ui/Button.svelte";
  import CopyValue from "../lib/ui/CopyValue.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Tag from "../lib/ui/Tag.svelte";

  type App = components["schemas"]["App"];
  type State = components["schemas"]["DomainState"];
  let {
    app,
    admin,
    changes,
    ask,
  }: { app: App; admin: boolean; changes: Change[]; ask: (patch: Record<string, unknown>, reason: string) => Promise<void> } = $props();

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
  const addr = $derived(app.url?.replace(/^https:\/\//, "") ?? cellHost);
  const editable = $derived(admin && !app.owner && !app.copyOf);
  const pending = $derived(changes.some((c) => open(c) && c.action === "update" && ["domain", "aliases", "hosts"].some((k) => k in obj(obj(c.patch).access))));

  // Each name as the spec has it, with its state once the operator saw it.
  type Name = { name: string; main: boolean; host?: Host; st?: State };
  const names = $derived<Name[]>([
    ...(main ? [{ name: main, main: true, st: app.domain?.name === main ? app.domain : undefined }] : []),
    ...aliases.map((n) => ({ name: n, main: false, st: app.aliases.find((a) => a.name === n) })),
    ...hosts
      .filter((h) => h.domain)
      .map((h) => ({ name: h.domain!, main: false, host: h, st: app.hosts.find((s) => s.name === h.name && s.domain?.name === h.domain)?.domain })),
  ]);
  // A certificate whose issuing failed says so: the admin has to look.
  const kind = (st?: State) =>
    !st ? "asked" : st.state === "Live" ? "live" : st.state === "Issuing" ? (st.message ? "failing" : "issuing") : st.record ? "dns" : "blocked";
  const word = { asked: "Asked for", live: "Live", issuing: "Getting a certificate", failing: "Certificate not issued", dns: "Waiting for DNS", blocked: "Not possible here" } as const;
  const tone = { asked: "neutral", live: "ok", issuing: "neutral", failing: "warn", dns: "warn", blocked: "warn" } as const;
  const count = (k: string) => names.filter((n) => kind(n.st) === k).length;
  const summary = $derived(
    [`${names.length} ${names.length === 1 ? "name" : "names"}`, count("live") && `${count("live")} live`, count("dns") && `${count("dns")} waiting for DNS`, count("issuing") && `${count("issuing")} getting a certificate`, count("failing") && `${count("failing")} without a certificate`, count("blocked") && `${count("blocked")} not possible here`]
      .filter(Boolean)
      .join(" · "),
  );

  // Overview first: a name opens on a click, or by itself while it needs
  // the admin: its DNS record, or a certificate that failed.
  let toggled = $state<Record<string, boolean>>({});
  const isOpen = (n: Name) => toggled[n.name] ?? ["dns", "failing"].includes(kind(n.st));

  // DNS, certificate, live: how far a name is, as three steps.
  const steps = ["DNS record", "Certificate", "Live"] as const;
  const at = (st?: State) => (!st ? -1 : st.state === "Live" ? 3 : st.state === "Issuing" ? 1 : st.record ? 0 : -1);

  let adding = $state<string | null>(null);
  // Where the names being added lead: the app, or one of its hosts.
  let target = $state("");
  let sure = $state("");
  let busy = $state(false);
  let error = $state("");
  // Several names at once, by spaces, commas or lines; a pasted link
  // gives its name.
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
    error = "";
    try {
      await ask({ access: patch }, reason);
      adding = null;
      sure = "";
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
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
  const makeMain = (n: string) =>
    send({ domain: n, aliases: [...(main ? [main] : []), ...aliases.filter((a) => a !== n)] }, `make ${n} the address of ${title}, from the console`);
  const backToCell = () => send({ domain: null, aliases: [main, ...aliases] }, `make ${cellHost} the address of ${title} again, from the console`);
  const remove = (n: Name) =>
    send(
      n.main
        ? { domain: null }
        : n.host
          ? { hosts: hosts.map((x) => (x === n.host ? Object.fromEntries(Object.entries(x).filter(([k]) => k !== "domain")) : x)) }
          : { aliases: aliases.filter((a) => a !== n.name) },
      `remove ${n.name} from ${title}, from the console`,
    );

  // A name that is stuck goes to the agent with the platform's own words;
  // the agent reads Let's Encrypt's from the app, as data, not in its task.
  let asked = $state<Record<string, { text: string; task?: string; bad?: boolean }>>({});
  async function askAgent(n: Name) {
    asked[n.name] = { text: "Asking" };
    try {
      const t = must(
        await api.POST("/v0/tasks", {
          body: { kind: "ask", app: app.name, input: `${n.name}, a domain of ${title}, is stuck at "${word[kind(n.st)]}". The platform says: ${n.st?.message ?? "nothing"}. What should I do?` },
        }),
      );
      asked[n.name] = { text: "Ops is looking into it.", task: t.name };
    } catch (e) {
      asked[n.name] = { text: e instanceof Error ? e.message : String(e), bad: true };
    }
  }
  // Stuck: a certificate failed, or DNS answers with something else. A
  // record not set yet is the admin's next step, not a problem.
  const stuck = (st?: State) => kind(st) === "failing" || (kind(st) === "dns" && !!st?.answers?.length);
</script>

{#if names.length || editable}
  <section class="sec" aria-labelledby="h-domain">
    <div class="sec-head">
      <h2 id="h-domain">Domains</h2>
      <span>{names.length ? summary : `where people open ${title}`}</span>
      {#if editable}
        <span class="end">
          {#if pending}
            <span class="muted">A domain change is on its way.</span>
          {:else if adding === null}
            <button class="go" onclick={() => ((adding = ""), (target = ""), (error = ""))}>{names.length ? "Add a domain" : "Use your own domain"}<Icon name="plus" size={13} stroke={2.2} /></button>
          {/if}
        </span>
      {/if}
    </div>

    <ul class="names">
      {#each names as n (n.name)}
        {@const k = kind(n.st)}
        {@const st = n.st}
        {@const records = [st?.record, st?.record6].filter((r) => !!r)}
        {@const said = asked[n.name]}
        <li class="name-row" class:open={isOpen(n)}>
          <button class="head" aria-expanded={isOpen(n)} aria-controls="d-{n.name}" onclick={() => (toggled[n.name] = !isOpen(n))}>
            <span class="name" class:live={k === "live"}><Icon name={n.main ? "globe" : "arrow"} size={n.main ? 16 : 14} />{n.name}</span>
            {#if n.main}<span class="role main">Main address</span>
            {:else if n.host}<span class="role">Leads to {hostAddr(n.host)}{n.host.kind === "tcp" ? ", TLS on port 443" : ""}</span>
            {:else}<span class="role">Forwards to {addr}</span>{/if}
            <Tag tone={tone[k]}>{word[k]}</Tag>
            <Icon name={isOpen(n) ? "up" : "down"} size={14} stroke={2} />
          </button>
          {#if isOpen(n)}
            <div class="detail" id="d-{n.name}">
              {#if st}
                <ol class="steps" aria-label="How far {n.name} is">
                  {#each steps as s, i (s)}
                    <li class:done={i < at(st) || at(st) === 3} class:now={i === at(st) && at(st) < 3}>{s}</li>
                  {/each}
                </ol>
              {/if}
              {#if k === "dns"}
                <div class="record">
                  <p>Add {records.length > 1 ? "these records" : "this record"} in your domain provider's DNS settings. The cell checks every half minute and goes on by itself.</p>
                  {#each records as r (r.type)}
                    <div class="rec">
                      <span class="type"><Tag mono>{r.type}</Tag></span>
                      <CopyValue value={r.name} label="the name {r.name}" />
                      <span class="to">
                        <Icon name="arrow" size={13} stroke={2} />
                        <CopyValue value={r.value} label="the value {r.value}" />
                        {#if r === st?.record6}<small>for devices on IPv6</small>{/if}
                      </span>
                    </div>
                  {/each}
                  <p class="now">
                    <span class="label">DNS answers now</span>
                    {#if st?.answers?.length}<span class="mono bad">{st.answers.join(", ")}</span>{:else}<span>nothing yet</span>{/if}
                  </p>
                  {#if st?.message}<p class="why">{st.message}.</p>{/if}
                </div>
              {:else if k === "issuing" || k === "failing"}
                <p class="why" class:bad={!!st?.message}>{st?.message ? `${st.message}.` : `DNS points ${n.name} at the cell. Let's Encrypt is issuing its certificate; this takes a minute.`}</p>
                {#if st?.detail}
                  <details class="raw"><summary>The raw message</summary><code class="mono">{st.detail}</code></details>
                {/if}
              {:else if k === "live"}
                <p class="why">
                  {n.main
                    ? `Links, sign-ins and ${title}'s own settings use ${n.name}.`
                    : n.host
                      ? `Leads to ${hostAddr(n.host)} as its own name, and ${title}'s settings use it there.`
                      : `Forwards people to ${addr}, path and query kept.`}
                  Keep the DNS {records.length > 1 ? "records" : "record"} set.
                </p>
              {:else if k === "blocked"}
                <p class="why bad">{st?.message}.</p>
              {:else}
                <p class="why">
                  {n.host && app.firstSignIn.pending
                    ? `${n.name} leads to ${hostAddr(n.host)} once an admin marks ${title}'s setup done, as the address itself.`
                    : `The change is approved; the cell takes ${n.name} up within a minute.`}
                </p>
              {/if}

              {#if stuck(st)}
                <div class="acts">
                  {#if said?.task}
                    <a class="go" href={itemPath("/agents", said.task)}>Follow Ops<Icon name="right" size={13} stroke={2} /></a>
                  {:else}
                    <Button kind="outline" size="sm" onclick={() => askAgent(n)} disabled={said?.text === "Asking"}><Icon name="spark" size={14} stroke={2} />Ask the agent</Button>
                    {#if said}<span class="muted" class:bad={said.bad}>{said.text}</span>{/if}
                  {/if}
                </div>
              {/if}

              {#if editable && !pending}
                <div class="acts">
                  {#if sure === n.name}
                    <span class="muted">
                      {n.name} stops leading to {title}: links to it break.
                      {#if n.main}{title} goes back to {cellHost}{aliases.length ? ", and its other names forward there" : ""}.{/if}
                    </span>
                    <Button kind="warn" size="sm" onclick={() => remove(n)}>Yes, remove {n.name}</Button>
                    <Button kind="plain" size="sm" onclick={() => (sure = "")}>Cancel</Button>
                  {:else}
                    {#if !n.main && !n.host}
                      {#if k === "live"}
                        <Button kind="outline" size="sm" onclick={() => makeMain(n.name)}>Make main address</Button>
                      {:else}
                        <span class="muted">Can become the main address once it is live.</span>
                      {/if}
                    {/if}
                    <button class="go" onclick={() => (sure = n.name)}>Remove<Icon name="trash" size={13} stroke={2} /></button>
                  {/if}
                </div>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
      <li class="name-row cell-row">
        <div class="head static">
          <span class="name"><Icon name="cell" size={16} />{cellHost}</span>
          {#if !main}
            <span class="role main">Main address</span>
          {:else if addr === cellHost}
            <span class="role">Main address until {main} is live</span>
          {:else}
            <span class="role">Always works, also when your domain's DNS breaks</span>
          {/if}
          {#if editable && !pending && main}
            <Button kind="plain" size="sm" onclick={backToCell}>Make main address</Button>
          {/if}
        </div>
      </li>
    </ul>

    {#if adding !== null}
      <form class="ask" onsubmit={add}>
        <label class="field">
          {names.length ? "More domains of your own" : "A domain of your own"}
          <input bind:value={adding} {@attach (el) => el.focus()} placeholder="shop.example.org, www.shop.example.org" autocomplete="off" spellcheck="false" aria-invalid={!!wrong} aria-describedby="domain-hint" />
        </label>
        {#if free.length}
          <label class="field">
            Leads to
            <select class="input" bind:value={target}>
              <option value="">{title}, at {addr}</option>
              {#each free as h (h.name)}<option value={h.name}>{hostAddr(h)}{h.kind === "tcp" ? ", TLS on port 443" : ""}</option>{/each}
            </select>
          </label>
        {/if}
        {#if typed.length > 1 || (typed[0] && typed[0] !== (adding ?? "").trim())}
          <ul class="parsed" aria-label="Names to add">
            {#each typed as t, i (t)}
              <li class:bad={!!problem(t)}><Icon name={problem(t) ? "alert" : !names.length && i === 0 ? "globe" : "arrow"} size={12} stroke={2} />{t}</li>
            {/each}
          </ul>
        {/if}
        <p class="hint" id="domain-hint">
          {#if wrong}<span class="bad">{wrong}</span>
          {:else if target}It leads to {hostAddr(hosts.find((h) => h.name === target)!)} once DNS points it at the cell; the subdomain keeps working.
          {:else if !names.length}Separate several with spaces or commas. The first becomes {title}'s address; the others forward to it. Next you set one DNS record per name.
          {:else}Separate several with spaces or commas. They forward people to {addr}; once live, you can make one the main address.{/if}
        </p>
        <span class="act">
          <Button size="sm" type="submit" disabled={!typed.length || !!wrong || busy}>{typed.length > 1 ? `Add ${typed.length} domains` : "Add this domain"}</Button>
          <Button kind="plain" size="sm" onclick={() => ((adding = null), (error = ""))}>Cancel</Button>
        </span>
      </form>
    {/if}
    {#if error}<p class="hint"><span class="bad" role="alert">{error}</span></p>{/if}
  </section>
{/if}

<style>
  .names {
    display: grid;
    margin: 0;
    padding: 0;
    list-style: none;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
    overflow: hidden;
  }
  .name-row + .name-row {
    border-top: 1px solid var(--color-hairline);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    width: 100%;
    padding: 12px 18px;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  button.head:hover {
    background: var(--color-tile);
  }
  .head.static {
    cursor: default;
  }
  .head > :global(svg:last-child) {
    margin-left: auto;
    color: var(--color-muted);
  }
  .name {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-family: var(--font-mono);
    font-size: 14.5px;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .name.live :global(svg) {
    color: var(--color-ok);
  }
  .role {
    flex: 1;
    min-width: 0;
    font-size: 13px;
    color: var(--color-muted);
  }
  .role.main {
    color: var(--color-ink);
    font-weight: 600;
  }
  .detail {
    display: grid;
    gap: 12px;
    padding: 0 18px 16px 42px;
  }
  /* Three steps on one line: done ones filled, the current one outlined. */
  .steps {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 12px;
    color: var(--color-muted);
  }
  .steps li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 10px 4px 8px;
    border-radius: var(--radius-chip);
    border: 1px dashed var(--color-line-strong);
  }
  .steps li::before {
    content: "";
    width: 8px;
    height: 8px;
    border-radius: 50%;
    border: 1.5px solid currentColor;
  }
  .steps li.done {
    border: 1px solid transparent;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  .steps li.done::before {
    background: var(--color-ok);
    border-color: var(--color-ok);
  }
  .steps li.now {
    border: 1px solid var(--color-ink);
    color: var(--color-ink);
  }
  .record {
    display: grid;
    gap: 10px;
    padding: 14px 16px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 55%, transparent);
  }
  .record p {
    margin: 0;
    color: var(--color-text);
  }
  .rec {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
    font-size: 15px;
  }
  .rec small {
    font-size: 12.5px;
  }
  /* A and AAAA rows line up. */
  .type {
    display: inline-flex;
    min-width: 48px;
  }
  .to {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .now {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 10px;
    font-size: 13px;
  }
  .label {
    color: var(--color-muted);
  }
  .mono {
    font-family: var(--font-mono);
  }
  .why {
    margin: 0;
    font-size: 13px;
    color: var(--color-muted);
  }
  .bad {
    color: var(--color-warn-text);
  }
  .raw summary {
    font-size: 12.5px;
    color: var(--color-muted);
    cursor: pointer;
  }
  .raw code {
    display: block;
    margin-top: 6px;
    padding: 8px 10px;
    border-radius: var(--radius-control);
    background: var(--color-tile);
    font-size: 12px;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  .acts,
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
  }
  .acts .go {
    font-size: 13px;
  }
  .muted {
    color: var(--color-muted);
    font-size: 13px;
  }
  .ask {
    display: grid;
    gap: 8px;
    max-width: 520px;
    margin-top: 14px;
  }
  .ask input {
    font-family: var(--font-mono);
  }
  .parsed {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .parsed li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 9px;
    border-radius: var(--radius-chip);
    background: var(--color-tile);
    font-family: var(--font-mono);
    font-size: 12.5px;
    color: var(--color-ink);
  }
  .parsed li.bad {
    color: var(--color-warn-text);
    background: color-mix(in srgb, var(--color-warn-bg) 55%, transparent);
  }
  .hint {
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  @media (max-width: 640px) {
    .detail {
      padding-left: 18px;
    }
    .role {
      flex-basis: 100%;
      order: 3;
    }
  }
</style>
