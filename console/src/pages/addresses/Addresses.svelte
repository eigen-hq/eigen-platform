<script lang="ts">
  // Addresses (E-552): where the company can be reached and how open each
  // address is, as nested zones, each with until when its certificate is
  // valid (E-566); then the domain: its certificates' term, its records and
  // whether the internet reaches the cell. A record only a person may
  // change, a name without its record and a certificate that did not renew
  // wait at the top. Values, ports and servers sit one click deeper.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { addresses, certOf, lifeOver, records, shortDay, waiting, type Address } from "../../lib/addressview";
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
  import "../../ds/page/sheet.css";
  import AddressZones from "../../ds/viz/AddressZones.svelte";
  import Term from "../../ds/viz/Term.svelte";
  import { cap, Word } from "../ai/words";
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
  const unset = $derived(names.filter((n) => n.d.state === "Waiting" && n.d.record));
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
    const count = `${Word(n)} ${n === 1 ? "address leads" : "addresses lead"} to your cell`;
    if (decide.length) return { title: decide.length === 1 ? "A record waits for you." : `${Word(decide.length)} records wait for you.`, sub: "I would change your domain's DNS, but what stands there now is someone else's. You decide.", dot: "bad" as const };
    if (late.length) {
      const c = late[0]!;
      const ends = c.notAfter ? (gone ? `It ended ${shortDay(c.notAfter)}, so browsers warn people now.` : `It ends ${shortDay(c.notAfter)}; until then everything stays encrypted.`) : "";
      return { title: late.length === 1 ? `The certificate of ${c.names[0] ?? c.name} did not renew.` : `${Word(late.length)} certificates did not renew.`, sub: `${ends} I look at why, or ask me below.`, dot: gone ? ("bad" as const) : ("warn" as const) };
    }
    if (names.length) return { title: names.length === 1 ? `${names[0]!.d.name} is not reachable yet.` : `${Word(names.length)} names are not reachable yet.`, sub: `${count}. ${names.length === 1 ? "The new name waits" : "The new names wait"} for ${names.length === 1 ? "its" : "their"} DNS record.`, dot: "warn" as const };
    if (!n) return { title: "No app has an address yet.", sub: "An app people open in a browser gets one when it is set up. Ask below for one of your own.", dot: "" as const };
    if (byHand.length || closed.length) return { title: "Everything is reachable, almost.", sub: `${count}, all encrypted. ${byHand.length ? `${cap(plural(byHand.length, "record"))} must be set by hand.` : `The internet does not reach ${closed.length === 1 ? "one port" : `${closed.length} ports`} of the cell.`}`, dot: "warn" as const };
    return { title: "Everything is reachable.", sub: `${count}, all encrypted.`, dot: "" as const };
  });

  $effect(() => {
    dots.set("/addresses", !apps ? undefined : decide.length || gone ? "bad" : late.length || names.length || byHand.length || closed.length ? "warn" : undefined);
  });

  // A certificate's end on a card: day and month, as it is never a year away.
  const cardDay = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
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
          if (w) return { key: a.key, host: a.host, what: a.what, note: w.state === "Issuing" ? "almost" : "waits", warn: true };
          if (c?.late) return { key: a.key, host: a.host, what: a.what, note: "not renewed", warn: true };
          return { key: a.key, host: a.host, what: a.what, note: c?.notAfter ? cardDay(c.notAfter) : "" };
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
  const zone = (a: Address) => ZONES[a.zone]!;
  const domains = $derived(dns.v?.zones.map((z) => z.zone) ?? []);
</script>

{#snippet failure(key: string)}
  {#if tried[key]}<div class="tfail"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}
{/snippet}

{#snippet copyBtn(v: string, what = "Copy")}
  <button class="b" onclick={() => copy(v)}><Icon name="copy" size={14} />{copied === v ? "Copied" : what}</button>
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

  {#if decide.length || said.records || late.length || byHand.length || unset.length}
    <Need>
      {#each decide as r (r.type + r.name)}
        <Row icon="net" title={r.name} note="{cap(r.for)}. Someone else's entry stands there now; I would replace it." />
      {/each}
      {#if said.records}<Row icon="check" title="Done" note={said.records}>{#snippet trail()}<button class="b" onclick={() => delete said.records}>Close</button>{/snippet}</Row>{/if}
      {#if decide.length}
        <div class="pact">
          <button class="b p" disabled={busy === "records"} onclick={() => setRecords(decide)}>{decide.length === 1 ? "Change it" : "Change them"}</button>
          {#if ask.can}<button class="b" onclick={() => ask.open(`About the DNS change of ${decide.map((r) => r.name).join(", ")}: `, "Addresses")}>Ask first</button>{/if}
        </div>
        {@render failure("records")}
      {/if}
      {#each late as c, i (i)}
        <Row icon="lock" title="Certificate of {c.names[0] ?? c.name}" note={c.notAfter ? `Ends ${shortDay(c.notAfter)}; it should have renewed by now.` : "Not issued yet."}>
          {#snippet trail()}{#if ask.can}<button class="lk" onclick={() => ask.open(`The certificate ${c.name} (${c.names.join(", ")}) did not renew: `, "Addresses")}>Fix with me</button>{/if}{/snippet}
        </Row>
      {/each}
      {#each byHand as r (r.type + r.name)}
        <Row icon="wrench" title={r.type === "PTR" ? "At your hosting provider" : "Where your DNS is"} note="{cap(r.for)}. Only you can set it there.">
          {#snippet trail()}{@render copyBtn(r.value)}{/snippet}
        </Row>
      {/each}
      {#each unset as { a, d } (d.name)}
        <Row icon="globe" title={d.name} note="for {a.what}: waits for its DNS record">
          {#snippet trail()}{@render copyBtn(recordLine(d.record!), "Copy the record")}{/snippet}
        </Row>
      {/each}
      {@render failure("copy")}
      <Tech
        cells={[
          ...decide.map((r): [string, string] => [`${r.type} ${r.name}`, `holds ${r.now?.join(", ") || "something else"}; I would write ${r.value}`]),
          ...late.map((c): [string, string] => [`Certificate ${c.name}`, c.why ?? "no reason given"]),
          ...byHand.map((r): [string, string] => [`${r.type} ${r.name}`, r.value]),
          ...unset.flatMap(({ d }): [string, string][] => [[`${d.record!.type} ${d.record!.name}`, d.record!.value], ...(d.record6 ? [[`AAAA ${d.record6.name}`, d.record6.value] as [string, string]] : [])]),
        ]}
      />
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="mail" /><span>{Word(list.length)} {list.length === 1 ? "address" : "addresses"}, from open to protected</span></span></div>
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

    <Section
      icon="net"
      title="Domain"
      statement={dns.err ? "I could not read the DNS" : domains.length ? `I keep ${domains.join(" and ")} in order` : dns.v ? "Your domain's records are set by hand" : "Domain"}
      caption={domains.length ? "I look at its records every 10 minutes. Certificates renew themselves." : `With a key for your DNS server, I add and correct the records ${cell} needs myself.`}
      wide
      need={decide.length > 0 || closed.length > 0}
    >
      {#snippet link()}{#if dns.v?.records.length}<button class="lk" onclick={() => (all = true)}>All records ›</button>{/if}{/snippet}
      {#if ofAddresses.length}
        {@const first = ofAddresses[0]!}
        {@const behind = ofAddresses.filter((c) => c.late).length}
        <Term icon="lock" title={plural(ofAddresses.length, "certificate")} note={behind ? `${behind} did not renew in time` : "renew themselves"} pct={lifeOver(first)} end={first.notAfter ? shortDay(first.notAfter) : "not issued yet"} bad={behind > 0} />
      {/if}
      <Row icon={!ports ? "lan" : closed.length ? "warn" : "lan"} title="From outside" note={!ports ? "not checked yet" : closed.length ? `the internet does not reach ${closed.map((p) => p.for).join(", ")}` : `the internet reaches the cell, checked ${ago(ports.checked)}`}>
        {#snippet trail()}
          {#if closed.length && ask.can}<button class="lk" onclick={() => ask.open(`From outside, the internet does not reach ${closed.map((p) => `port ${p.port} (${p.for})`).join(", ")}: `, "Addresses")}>Fix with me</button>{/if}
          <button class="b" disabled={busy === "ports"} onclick={checkPorts}>{busy === "ports" ? "Checking …" : "Check now"}</button>
        {/snippet}
      </Row>
      {#if dns.v && !dns.v.zones.length}
        <Row icon="key" title="Let me set the records" note="with a key your DNS provider gives">
          {#snippet trail()}<button class="b" onclick={() => (zoneOpen = true)}>Connect</button>{/snippet}
        </Row>
      {/if}
      {#if ofAddresses.length}<p class="small trm-n">The bar shows how much of the term is over.</p>{/if}
      {@render failure("ports")}
      {#if said.zone}<p class="said">{said.zone}</p>{/if}
      {#if certs.err}<Failure error={certs.err} onretry={load} />{/if}
      {#if dns.err}<Failure error={dns.err} onretry={load} />{/if}
      {#if recs}
        <Tech
          cells={[
            ["Records", recs.set.length === dns.v!.records.length ? `${recs.set.length}, all in place` : `${recs.set.length} of ${dns.v!.records.length} in place`],
            ...(recs.add.length ? [["I add", plural(recs.add.length, "record")] as [string, string]] : []),
            ...(recs.unknown.length ? [["Not answered", `${plural(recs.unknown.length, "record")}, asked again in 10 minutes`] as [string, string]] : []),
            ["Looked", dns.v?.lastRun ? ago(dns.v.lastRun.at) : "not yet"],
            ...(dns.v?.zones ?? []).flatMap((z): [string, string][] => [[`${z.zone}: server`, z.server], [`${z.zone}: key`, `${z.keyName} (${z.algorithm})`]]),
            ...(ports ? [["Checked from", `${ports.from}, at ${ports.address}`] as [string, string], ...(ports.ports ?? []).map((p): [string, string] => [`Port ${p.port}, ${p.for}`, p.state === "open" ? "reached" : p.says])] : []),
          ]}
        />
      {/if}
    </Section>

    {#if mail.err}<Section icon="mail" title="Mail" statement="I could not read the mail server"><Failure error={mail.err} onretry={load} /></Section>{/if}

    {#if latest}<Last text="Latest here: {latest.text}, {ago(latest.at)}" label="addresses and mail" />{/if}
  </div>
{/if}

{#if opened}
  {@const a = opened}
  {@const z = zone(a)}
  {@const w = waiting(a)[0]}
  {@const tech = [...[...(a.own ? [a.own] : []), ...a.aliases].flatMap((d): [string, string][] => [...(d.message && d.state !== "Live" ? [[d.name, d.message] as [string, string]] : []), ...(d.detail ? [[`${d.name}: certificate`, d.detail] as [string, string]] : []), ...(d.record && d.state === "Waiting" ? [[`${d.record.type} ${d.record.name}`, d.record.value] as [string, string]] : [])]), ...(openedCert?.why ? [["Why not renewed", openedCert.why] as [string, string]] : []), ...(a.app?.runningVersion ? [["Version", a.app.runningVersion] as [string, string]] : [])]}
  <Sheet title={a.host} icon={a.app ? "globe" : "mail"} page={a.app ? `/apps/${encodeURIComponent(a.app.name)}` : "/mail"} onclose={() => (open = "")}>
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">{a.what}</span>
        <span class="ap-z"><span class="zs {w || openedCert?.late ? 'warn' : ''}"><i></i>{w ? "Not reachable yet" : "Reachable"}</span><span>{z.word}</span></span>
      </div>
      {#if a.url}<span class="ap-a"><a class="b p" href={a.url} target="_blank" rel="noreferrer">Open<Icon name="go" size={12} /></a></span>{/if}
    </div>
    <div class="pcard">
      <Row icon={z.icon} title="Reached" note="{z.word}, encrypted">
        {#snippet trail()}{#if a.app}<a class="lk" href="/apps/{encodeURIComponent(a.app.name)}">Change ›</a>{/if}{/snippet}
      </Row>
      <Row icon={openedCert?.late ? "warn" : "lock"} title="Certificate" note={openedCert?.late ? `should have renewed${openedCert.notAfter ? `, ends ${day(openedCert.notAfter)}` : ""}` : openedCert?.notAfter ? `valid until ${day(openedCert.notAfter)}, renews itself` : a.app ? "renews itself" : server?.health?.certificate ? `valid until ${day(server.health.certificate)}, renews itself` : "mail apps connect encrypted"}>
        {#snippet trail()}{#if openedCert?.late && ask.can}<button class="lk" onclick={() => ask.open(`The certificate of ${a.host} did not renew: `, "Addresses")}>Fix with me</button>{:else if openedCert?.notAfter && !openedCert.late}<Ok text="valid" />{/if}{/snippet}
      </Row>
      {#each [...(a.own ? [a.own] : []), ...a.aliases] as d (d.name)}
        <Row icon="globe" title={d.name} note={d.state === "Live" ? (d === a.own ? "your own name, leads here" : "forwards to the address above") : d.state === "Issuing" ? "its certificate is on its way" : "waits for its DNS record"}>
          {#snippet trail()}{#if d.state === "Live"}<Ok text="live" />{:else if d.record}{@render copyBtn(recordLine(d.record), "Copy the record")}{/if}{/snippet}
        </Row>
      {/each}
      {#if a.app}
        <Row title="Points to" note={a.what}>
          {#snippet lead()}<AppIcon title={a.what} mark={mark(logoKeys(a.app!))} size={32} />{/snippet}
          {#snippet trail()}<a class="lk" href="/apps/{encodeURIComponent(a.app!.name)}">App ›</a>{/snippet}
        </Row>
      {:else}
        <Row icon="mail" title="Mailboxes" note="mail apps send and read here">
          {#snippet trail()}<a class="lk" href="/mail">Mail ›</a>{/snippet}
        </Row>
      {/if}
    </div>
    {@render failure("copy")}
    {#if tech.length}<Tech cells={tech} />{/if}
  </Sheet>
{/if}

{#if all && dns.v}
  <Sheet title="DNS records" icon="net" wide onclose={() => (all = false)}>
    <p class="sh-p">Every record the cell needs, asked of its zone just now, with what I do about it.</p>
    <div class="pcard">
      {#each dns.v.records as r (r.type + r.name)}
        <Row icon={r.state === "set" ? "check" : r.state === "unknown" ? "info" : r.state === "add" ? "plus" : "warn"} title={cap(r.for)} note="{r.type} {r.name} {r.value}{r.error ? ` · ${r.error}` : ''}">
          {#snippet trail()}{#if r.state === "set"}<Ok text="set" />{:else}<span class="zs {r.state === 'change' || r.state === 'hand' ? 'warn' : 'off'}"><i></i>{STATE[r.state]}</span>{/if}{/snippet}
        </Row>
      {/each}
    </div>
  </Sheet>
{/if}

{#if zoneOpen}
  <Sheet title="Let me set the records" icon="key" onclose={() => (zoneOpen = false)}>
    <p class="sh-p">Your DNS provider gives a key for updates. I first add a record of my own and remove it again; only if both work do I keep the key. It stays in the cell.</p>
    <form class="frm" onsubmit={(e) => (e.preventDefault(), connect())}>
      <label>Domain<input bind:value={zf.zone} required placeholder={cell} autocomplete="off" /></label>
      <label>Its DNS server<input bind:value={zf.server} required placeholder="ns1.example.net" autocomplete="off" /></label>
      <div class="two">
        <label>Key name<input bind:value={zf.keyName} required autocomplete="off" /></label>
        <label>Algorithm<select bind:value={zf.algorithm}>{#each ["hmac-sha256", "hmac-sha512", "hmac-sha384", "hmac-sha224", "hmac-sha1"] as const as o (o)}<option value={o}>{o}</option>{/each}</select></label>
      </div>
      <label>Secret<input type="password" bind:value={zf.secret} required autocomplete="off" /><small>RFC 2136 with TSIG, which most providers offer.</small></label>
      <div class="acts"><button class="b p" disabled={busy === "zone"}>{busy === "zone" ? "Trying it …" : "Connect"}</button></div>
    </form>
    {@render failure("zone")}
  </Sheet>
{/if}

<style>
  .tfail {
    margin: 8px 0;
  }
  .said {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .trm-n {
    margin-top: 12px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
</style>
