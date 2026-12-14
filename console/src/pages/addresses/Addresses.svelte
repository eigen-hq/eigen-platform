<script lang="ts">
  // Addresses (E-552): where the company can be reached and how open each
  // address is, as nested zones; what the domain's DNS still needs; which
  // ports the internet reaches. A record only a person may change waits at
  // the top. Each address shows until when its certificate is valid
  // (E-566); one that did not renew waits at the top too.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { addresses, certOf, lifeOver, records, shortDay, waiting } from "../../lib/addressview";
  import { headline, obj } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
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
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import AddressZones from "../../ds/viz/AddressZones.svelte";
  import Term from "../../ds/viz/Term.svelte";
  import type { PageProps } from "../page";

  type S = components["schemas"];
  type Part<T> = { v?: T; err?: unknown };

  let { cell }: PageProps = $props();

  let apps = $state<S["App"][] | null>(null);
  let failed = $state<unknown>(null);
  let mail = $state<Part<S["Mail"]>>({});
  let dns = $state<Part<S["DNS"]>>({});
  let changes = $state<Part<S["ChangeRequest"][]>>({});
  let checked = $state<Part<S["OutsidePorts"]>>({});
  let certs = $state<Part<S["Certificates"]>>({});

  // A part the person may not read stays away; any other failure is said in its place.
  async function part<T>(read: () => Promise<{ data?: T; error?: unknown; response: Response }>): Promise<Part<T>> {
    try {
      return { v: must(await read()) };
    } catch (e) {
      return e instanceof ApiError && e.problem.code === "forbidden" ? {} : { err: e };
    }
  }

  async function load() {
    const [a, m, d, c, t] = await Promise.all([part(() => api.GET("/v0/apps")), part(() => api.GET("/v0/mail")), part(() => api.GET("/v0/dns")), part(() => api.GET("/v0/changes")), part(() => api.GET("/v0/certificates"))]);
    if (a.err) failed = a.err;
    else {
      apps = a.v ?? [];
      failed = null;
    }
    [mail, dns, changes, certs] = [m, d, c, t];
  }

  $effect(() => {
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  });

  const server = $derived(mail.v?.ownServer);
  const list = $derived(apps ? addresses(apps, server) : []);
  const recs = $derived(dns.v ? records(dns.v) : null);
  // Records only a person may write: one that replaces someone else's, and a new name that waits (setDNSRecords).
  const decide = $derived.by(() => {
    if (!recs || !dns.v) return [];
    const adds = (dns.v.lastRun?.waiting ?? 0) > recs.change.length ? recs.add : [];
    return [...recs.change, ...adds];
  });
  const byHand = $derived(recs?.hand ?? []);
  const names = $derived(list.flatMap((a) => waiting(a).map((d) => ({ a, d }))));
  // The ports the internet reaches: the check just run, else the mail server's daily one.
  const ports = $derived(checked.v ?? server?.health?.ports);
  const closed = $derived((ports?.ports ?? []).filter((p) => p.state !== "open"));
  // The certificates, the one that ends first first; those that did not renew in time.
  const certList = $derived(certs.v?.certificates ?? []);
  const late = $derived(certList.filter((c) => c.late));
  const gone = $derived(late.some((c) => c.notAfter && Date.parse(c.notAfter) < Date.now()));
  // The certificates of the addresses listed, once each, the one that ends first first.
  const ofAddresses = $derived(certList.filter((c) => list.some((a) => certOf(a.host, certList) === c)));

  const head = $derived.by(() => {
    if (!apps) return null;
    const n = list.length;
    if (decide.length) return { title: decide.length === 1 ? "A record waits for you." : `${decide.length} records wait for you.`, sub: "I would change your domain's DNS, but what stands there now is someone else's. You decide.", dot: "bad" as const };
    if (late.length) {
      const c = late[0]!;
      const ends = c.notAfter ? (gone ? `It ended ${shortDay(c.notAfter)}: browsers warn people now.` : `It ends ${shortDay(c.notAfter)}; until then everything stays encrypted.`) : "";
      return { title: late.length === 1 ? `The certificate of ${c.names[0] ?? c.name} did not renew.` : `${late.length} certificates did not renew.`, sub: `${ends} ${c.why ? `What holds it up: ${c.why}` : "I look at why, or ask me below."}`, dot: gone ? ("bad" as const) : ("warn" as const) };
    }
    if (names.length) return { title: names.length === 1 ? `${names[0]!.d.name} is not reachable yet.` : `${names.length} names are not reachable yet.`, sub: `${plural(n, "address", "addresses")} lead to your cell. ${names[0]!.d.message ?? "Its DNS record is not set yet."}`, dot: "warn" as const };
    if (!n) return { title: "No app has an address yet.", sub: "An app people open in a browser gets one when it is set up. Ask below for one of your own.", dot: "" as const };
    if (byHand.length || closed.length) return { title: "Everything is reachable, almost.", sub: `${plural(n, "address", "addresses")} lead to your cell, all encrypted. ${byHand.length ? `${plural(byHand.length, "record")} must be set by hand.` : `Port ${closed.map((p) => p.port).join(", ")} is not reachable from outside.`}`, dot: "warn" as const };
    return { title: "Everything is reachable.", sub: `${plural(n, "address", "addresses")} lead to your cell, all encrypted.`, dot: "" as const };
  });

  $effect(() => {
    dots.set("/addresses", !apps ? undefined : decide.length || gone ? "bad" : late.length || names.length || byHand.length || closed.length ? "warn" : undefined);
  });

  const ZONES: { icon: IconName; title: string; note: string; word: string }[] = [
    { icon: "globe", title: "Open to everyone", note: "anyone on the internet, no sign-in", word: "open to anyone, without a sign-in" },
    { icon: "login", title: "With sign-in", note: "from anywhere, only with your accounts", word: "from anywhere, with a sign-in" },
    { icon: "lan", title: "Office only", note: "not visible from outside", word: "only from the company's network" },
  ];
  const zones = $derived(
    ZONES.map((z, i) => ({
      ...z,
      cards: list
        .filter((a) => a.zone === i)
        .map((a) => {
          const w = waiting(a)[0];
          const c = certOf(a.host, certList);
          if (w) return { key: a.key, host: a.host, what: a.what, note: `${w.name} ${w.state === "Issuing" ? "gets its certificate" : "waits"}`, warn: w.state === "Waiting" };
          if (c?.late) return { key: a.key, host: a.host, what: a.what, note: "certificate not renewed", warn: true };
          return { key: a.key, host: a.host, what: a.what, note: c?.notAfter ? `until ${shortDay(c.notAfter)}` : "encrypted" };
        }),
    })),
  );

  // Inline actions: one at a time, a failure stays at its place with Try again.
  let busy = $state("");
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let said = $state<Record<string, string>>({});
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    delete tried[key];
    try {
      said[key] = await run();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }
  const setRecords = (rs: S["DNSStep"][]) =>
    act("records", async () => {
      dns = { v: applied(await api.POST("/v0/dns/records", { body: { records: rs.map((r) => ({ type: r.type, name: r.name })) } })) };
      return `Done. The way back is kept: I note what ${rs.length === 1 ? "it" : "they"} held before.`;
    });
  const checkPorts = () =>
    act("ports", async () => {
      checked = { v: must(await api.GET("/v0/ports/outside")) };
      return "";
    });
  let copied = $state("");
  async function copy(v: string) {
    try {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => (copied = ""), 1600);
    } catch (e) {
      tried.copy = { error: e, again: () => copy(v) };
    }
  }

  // Letting the cell set its records in a zone of the company's DNS (E-538).
  let zoneOpen = $state(false);
  let zf = $state({ zone: "", server: "", keyName: "", algorithm: "hmac-sha256" as NonNullable<S["DNSZoneRequest"]["algorithm"]>, secret: "" });
  const connect = () =>
    act("zone", async () => {
      dns = { v: applied(await api.PUT("/v0/dns/zones/{zone}", { params: { path: { zone: zf.zone.trim() } }, body: { server: zf.server.trim(), keyName: zf.keyName.trim(), algorithm: zf.algorithm, secret: zf.secret } })) };
      zoneOpen = false;
      zf.secret = "";
      return `Connected. I set the records of ${zf.zone.trim()} myself from now on.`;
    });

  let open = $state("");
  const opened = $derived(list.find((a) => a.key === open));
  const openedCert = $derived(opened ? certOf(opened.host, certList) : undefined);
  // What the sheet says of an address's encryption: its certificate's term, else what the mail check saw.
  const sealed = $derived.by(() => {
    const c = openedCert;
    if (c?.late) return `It should have renewed by now${c.notAfter ? ` and ends ${day(c.notAfter)}` : ""}.${c.why ? ` What holds it up: ${c.why}` : ""}`;
    if (c?.notAfter) return `Its certificate is valid until ${day(c.notAfter)} and renews itself${c.renews ? ` on ${day(c.renews)}` : ""}.`;
    if (opened?.app) return "Its certificate renews itself.";
    return server?.health?.certificate ? `Mail apps see a certificate valid until ${day(server.health.certificate)}.` : "Mail apps connect with TLS.";
  });
  let all = $state(false);

  // The latest change here: a record the cell set, or an app's reach or names.
  const latest = $derived.by(() => {
    const set = (dns.v?.setByCell ?? []).map((r) => ({ at: r.at, text: `${r.type} record for ${r.name} set` }));
    const title = (n: string) => apps?.find((a) => a.name === n)?.title || n;
    const ch = (changes.v ?? [])
      .filter((c) => c.action === "update" && ["reach", "domain", "aliases"].some((k) => k in obj(obj(c.patch).access)))
      .map((c) => ({ at: c.createdAt, text: headline(c, title(c.app)) }));
    return [...set, ...ch].sort((x, y) => y.at.localeCompare(x.at))[0];
  });

  const STATE: Record<S["DNSStep"]["state"], string> = { set: "set", add: "I add it", change: "waits for you", hand: "set by hand", unknown: "not answered" };
  const recordLine = (r: { type: string; name: string; value: string }) => `${r.type} ${r.name} ${r.value}`;
</script>

{#snippet failure(key: string)}
  {#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}
{/snippet}

{#snippet copyBtn(v: string)}
  <button class="b" onclick={() => copy(v)}><Icon name="copy" size={14} />{copied === v ? "Copied" : "Copy"}</button>
{/snippet}

{#snippet lead(key: string)}
  {@const a = list.find((x) => x.key === key)}
  {#if a?.app}<AppIcon title={a.what} mark={mark(logoKeys(a.app))} size={36} />{:else}<span class="mt neu"><Icon name="mail" /></span>{/if}
{/snippet}

{#if failed && !apps}
  <Head title="I could not read your addresses." sub="" />
  <div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>
{:else if !head}
  <Head title="Looking at your addresses …" sub="" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} about="Addresses" />

  {#if decide.length || said.records || late.length || byHand.length || names.some((n) => n.d.state === "Waiting" && n.d.record)}
    <Need>
      {#each decide as r (r.type + r.name)}
        <Row icon="net" title="{r.type} record for {r.name}" note="{r.for}. It holds {r.now?.join(', ') || 'something else'} now; I would write {r.value}." />
      {/each}
      {#if said.records}<Row icon="check" title="Done" note={said.records}>{#snippet trail()}<button class="b" onclick={() => delete said.records}>Close</button>{/snippet}</Row>{/if}
      {#if decide.length}
        <div class="pact">
          <button class="b p" disabled={busy === "records"} onclick={() => setRecords(decide)}>{decide.length === 1 ? "Change it" : "Change them"}</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(`About the DNS change of ${decide.map((r) => r.name).join(", ")}: `, "Addresses")}>Ask first</button>{/if}
        </div>
        {@render failure("records")}
      {/if}
      {#each late as c (c.name)}
        <Row icon="lock" title="Certificate of {c.names.join(', ')}" note="{c.notAfter ? `Ends ${day(c.notAfter)}; it should have renewed by now.` : 'Not issued yet.'}{c.why ? ` ${c.why}` : ''}">
          {#snippet trail()}{#if ask.can}<button class="lk" onclick={() => ask.open(`The certificate ${c.name} (${c.names.join(", ")}) did not renew: `, "Addresses")}>Fix with me</button>{/if}{/snippet}
        </Row>
      {/each}
      {#each byHand as r (r.type + r.name)}
        <Row icon="wrench" title="Set by hand: {r.type} {r.name}" note="{r.for}. {r.type === 'PTR' ? 'Your hosting provider sets it, in the server\'s network settings' : 'No connected zone holds the name: set it where your DNS is'}. Value: {r.value}">
          {#snippet trail()}{@render copyBtn(r.value)}{/snippet}
        </Row>
      {/each}
      {#each names.filter((n) => n.d.state === "Waiting" && n.d.record) as { a, d } (d.name)}
        {@const rec = d.record!}
        <Row icon="globe" title="{d.name} for {a.what}" note="{d.message ?? 'Waits for its DNS record.'} Set {rec.type} {rec.name} to {rec.value}{d.record6 ? `, and AAAA to ${d.record6.value}` : ''}.">
          {#snippet trail()}{@render copyBtn(recordLine(rec))}{/snippet}
        </Row>
      {/each}
      {@render failure("copy")}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="globe" /><span>{plural(list.length, "address", "addresses")}, from open to protected</span></span></div>
  <div class="dwrap">
    <AddressZones {zones} {lead} onopen={(k) => (open = k)} add={ask.can ? { title: "New address", note: "for one of your apps", onclick: () => ask.open("Give one of our apps an address of its own: ", "Addresses") } : undefined} />
  </div>

  <div class="dgrid">
    <AskBand
      title="New address?"
      sub="Say which app should get an address of its own. I set up the certificate and the forwarding."
      placeholder="Which app?"
      about="Addresses"
      suggest={["Set up a new address", "What can be reached from outside?", "Why is an app reachable only in the office?"]}
    />

    <Section icon="net" title="Domain" statement={dns.err ? "I could not read the DNS" : dns.v?.zones.length ? `I keep the records of ${dns.v.zones.map((z) => z.zone).join(", ")} myself` : dns.v ? "Your domain's records are set by hand" : "Domain"} caption={dns.v?.lastRun ? `I looked ${ago(dns.v.lastRun.at)}, and look every 10 minutes.` : dns.v?.zones.length ? "" : `With a key for your DNS server I add and correct the records ${cell} needs myself.`} wide need={decide.length > 0}>
      {#snippet link()}{#if dns.v?.records.length}<button class="lk" onclick={() => (all = true)}>All records ›</button>{/if}{/snippet}
      {#if ofAddresses.length}
        {@const first = ofAddresses[0]!}
        {@const behind = ofAddresses.filter((c) => c.late).length}
        <Term icon="lock" title={plural(ofAddresses.length, "certificate")} note={behind ? `${behind} did not renew in time` : "renew themselves"} pct={lifeOver(first)} end={first.notAfter ? shortDay(first.notAfter) : "not issued yet"} bad={behind > 0} />
        <p class="small">The bar shows how much is over of the term of the one that ends first. Each renews itself a third of its term before its end.</p>
      {/if}
      {#if certs.err}<Failure error={certs.err} onretry={load} />{/if}
      {#if dns.err}<Failure error={dns.err} onretry={load} />{/if}
      {#if recs}
        {#if recs.set.length}<Row icon="check" title="{plural(recs.set.length, 'record')} in place" note={recs.set.map((r) => r.name).slice(0, 3).join(", ") + (recs.set.length > 3 ? ` and ${recs.set.length - 3} more` : "")}>{#snippet trail()}<Ok text="set" />{/snippet}</Row>{/if}
        {#if recs.add.length}<Row icon="plus" title="{plural(recs.add.length, 'record')} I add" note="Nothing stands in the way; I add {recs.add.length === 1 ? 'it' : 'them'} within 10 minutes, a new name for an app once you say so." />{/if}
        {#if decide.length}<Row icon="todo" title="{plural(decide.length, 'record')} wait for you" note="They would replace what someone else set. Decide above." />{/if}
        {#if byHand.length}<Row icon="wrench" title="{plural(byHand.length, 'record')} set by hand" note="Where your DNS is, or at your hosting provider. Each is above with its value." />{/if}
        {#if recs.unknown.length}<Row icon="warn" title="{plural(recs.unknown.length, 'record')} not answered" note="The zone's server did not answer this time; I ask again in 10 minutes." />{/if}
        {#if dns.v && !dns.v.zones.length}
          <Row icon="key" title="Let me set the records" note="A key for your DNS server (RFC 2136 with TSIG), which most providers give.">
            {#snippet trail()}<button class="b" onclick={() => (zoneOpen = true)}>Connect</button>{/snippet}
          </Row>
        {/if}
        {#if said.zone}<p class="said">{said.zone}</p>{/if}
        {#if dns.v?.zones.length}
          <Tech cells={dns.v.zones.flatMap((z): [string, string][] => [[`${z.zone}: server`, z.server], [`${z.zone}: key`, `${z.keyName} (${z.algorithm})`], [`${z.zone}: connected`, day(z.connected)]])} />
        {/if}
      {/if}
    </Section>

    {#if ports || server}
      <Section icon="lan" title="From outside" statement={!ports ? "Not checked yet" : closed.length ? `Port ${closed.map((p) => p.port).join(", ")} ${closed.length === 1 ? "is" : "are"} not reachable` : "The internet reaches every port"} caption={ports ? `Checked ${ago(ports.checked)} from ${ports.from}, at ${ports.address}.` : "The ports people and other servers use, checked from outside the cell."} need={closed.length > 0}>
        {#snippet link()}<button class="lk" disabled={busy === "ports"} onclick={checkPorts}>{busy === "ports" ? "Checking …" : "Check now ›"}</button>{/snippet}
        {#each ports?.ports ?? [] as p (p.port)}
          <Row icon={p.state === "open" ? "lan" : "warn"} title="Port {p.port}, {p.for}" note="{p.says}{p.next ? ` ${p.next}` : ''}">
            {#snippet trail()}{#if p.state === "open"}<Ok text="open" />{:else if ask.can}<button class="lk" onclick={() => ask.open(`Port ${p.port} (${p.for}) is ${p.state} from outside: `, "Addresses")}>Fix with me</button>{/if}{/snippet}
          </Row>
        {/each}
        {@render failure("ports")}
      </Section>
    {/if}

    {#if mail.err}<Section icon="mail" title="Mail" statement="I could not read the mail server"><Failure error={mail.err} onretry={load} /></Section>{/if}

    {#if latest}<Last text="Latest here: {latest.text}, {ago(latest.at)}" label="addresses and mail" />{/if}
  </div>
{/if}

{#if opened}
  {@const a = opened}
  {@const z = ZONES[a.zone]!}
  <Sheet title={a.host} icon="globe" page={a.app ? `/apps/${encodeURIComponent(a.app.name)}` : "/mail"} onclose={() => (open = "")}>
    <p class="says">{a.what}, reached {z.word}.</p>
    {#if a.url}<div class="pact"><a class="b p" href={a.url} target="_blank" rel="noreferrer">Open<Icon name="go" size={14} /></a></div>{/if}
    <Row icon={z.icon} title="Reached" note={z.word}>
      {#snippet trail()}{#if a.app}<a class="lk" href="/apps/{encodeURIComponent(a.app.name)}">Change ›</a>{/if}{/snippet}
    </Row>
    <Row icon={openedCert?.late ? "warn" : "lock"} title="Encrypted" note={sealed}>
      {#snippet trail()}{#if openedCert?.late && ask.can}<button class="lk" onclick={() => ask.open(`The certificate of ${a.host} did not renew: `, "Addresses")}>Fix with me</button>{:else if openedCert?.notAfter}<Ok text="until {shortDay(openedCert.notAfter)}" />{/if}{/snippet}
    </Row>
    {#each [...(a.own ? [a.own] : []), ...a.aliases] as d (d.name)}
      <Row icon="globe" title={d.name} note={d.state === "Live" ? (d === a.own ? "Your own name, leads here." : "Forwards to the address above.") : d.state === "Issuing" ? `Its certificate is on its way.${d.detail ? ` ${d.detail}` : ""}` : (d.message ?? "Waits for its DNS record.")}>
        {#snippet trail()}{#if d.state === "Live"}<Ok text="live" />{:else if d.record}{@render copyBtn(recordLine(d.record))}{/if}{/snippet}
      </Row>
    {/each}
    {#if a.app}
      <Row title="Points to" note="{a.what}{a.app.runningVersion ? ` ${a.app.runningVersion}` : ''}" href="/apps/{encodeURIComponent(a.app.name)}">
        {#snippet lead()}<AppIcon title={a.what} mark={mark(logoKeys(a.app!))} size={32} />{/snippet}
      </Row>
    {:else}
      <Row icon="mail" title="Mail" note="Mail apps send and read here with the address and a mail password." href="/mail" />
    {/if}
    {@render failure("copy")}
  </Sheet>
{/if}

{#if all && dns.v}
  <Sheet title="DNS records" icon="net" wide onclose={() => (all = false)}>
    <p class="says">Every record the cell needs, asked of its zone just now, with what I do about it.</p>
    {#each dns.v.records as r (r.type + r.name)}
      <div class="rec">
        <span class="st {r.state}">{STATE[r.state]}</span>
        <span class="nm"><b>{r.for}</b><code>{r.type} {r.name}</code><code>{r.value}</code>{#if r.error}<small class="bad">{r.error}</small>{/if}</span>
      </div>
    {/each}
  </Sheet>
{/if}

{#if zoneOpen}
  <Sheet title="Let me set the records" icon="key" onclose={() => (zoneOpen = false)}>
    <p class="says">Your DNS provider gives a key for updates (RFC 2136, TSIG). I first add a record of my own and remove it again; only if both work do I keep the key. It stays in the cell.</p>
    <form class="form" onsubmit={(e) => (e.preventDefault(), connect())}>
      <label>Domain<input bind:value={zf.zone} required placeholder={cell} autocomplete="off" /></label>
      <label>Its DNS server<input bind:value={zf.server} required placeholder="ns1.example.net" autocomplete="off" /></label>
      <label>Key name<input bind:value={zf.keyName} required autocomplete="off" /></label>
      <label>Algorithm<select bind:value={zf.algorithm}>{#each ["hmac-sha256", "hmac-sha512", "hmac-sha384", "hmac-sha224", "hmac-sha1"] as const as o (o)}<option value={o}>{o}</option>{/each}</select></label>
      <label>Secret<input type="password" bind:value={zf.secret} required autocomplete="off" /></label>
      <div class="pact"><button class="b p" disabled={busy === "zone"}>{busy === "zone" ? "Trying it …" : "Connect"}</button></div>
    </form>
    {@render failure("zone")}
  </Sheet>
{/if}

<style>
  .tfail {
    margin: 8px 0;
  }
  .small {
    margin: 4px 0 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .said {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .pact a.b {
    gap: 6px;
    text-decoration: none;
  }
  .rec {
    display: grid;
    grid-template-columns: 110px minmax(0, 1fr);
    gap: 12px;
    padding: 8px 0;
    font-size: var(--t-cap);
  }
  .rec + .rec {
    border-top: 1px solid var(--hl);
  }
  .rec .nm {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .rec code {
    font-family: var(--font-mono);
    overflow-wrap: anywhere;
    color: var(--t2);
  }
  .rec .bad {
    color: var(--bad);
  }
  .st {
    color: var(--mute);
  }
  .st.set {
    color: var(--ok);
  }
  .st.change,
  .st.hand {
    color: var(--warn);
    font-weight: 600;
  }
  .form {
    display: grid;
    gap: 12px;
  }
  .form label {
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .form input,
  .form select {
    height: 36px;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  @container sheet (max-width: 750px) {
    .rec {
      grid-template-columns: minmax(0, 1fr);
      gap: 2px;
    }
  }
</style>
