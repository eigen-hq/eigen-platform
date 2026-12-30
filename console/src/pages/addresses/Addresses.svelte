<script lang="ts">
  // Addresses (E-552, E-577): where the company can be reached. One address
  // as its way from the browser to the app, with every other one a tap
  // away; how open each is, as nested zones; then the domain with its
  // records, the certificates and whether the internet reaches the cell. A
  // record only a person may change, a name without its record and a
  // certificate that did not renew wait at the top. Values, ports and
  // servers sit one click deeper.
  import { api, applied, must, signedIn } from "../../lib/api/client";
  import { part, type Part } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { addresses, certFor, certOf, lifeOver, records, shared, recordWord, shortDay, waiting, wayOf } from "../../lib/addressview";
  import { headline, obj } from "../../lib/change";
  import { Doing } from "../../lib/doing.svelte";
  import { logoKeys, mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import { ago, day, dayIn } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { provider } from "../../shell/provider.svelte";
  import type { StepName } from "../../lib/elsewhere";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import { say } from "@cell/ui/keyboard";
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
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import AddressZones from "../../ds/viz/AddressZones.svelte";
  import Term from "../../ds/viz/Term.svelte";
  import { cap, Word } from "../ai/words";
  import type { PageProps } from "../page";
  import Key from "./names/Key.svelte";
  import One from "./names/One.svelte";
  import Outside from "./names/Outside.svelte";
  import OwnName from "./names/OwnName.svelte";
  import Way from "./names/Way.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import { phone } from "../../ds/phone.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];

  let { cell }: PageProps = $props();
  const admin = signedIn()?.role === "admin";

  let apps = $state<S["App"][] | null>(null);
  let failed = $state<unknown>(null);
  let mail = $state<Part<S["Mail"]>>({});
  let dns = $state<Part<S["DNS"]>>({});
  let changes = $state<Part<S["ChangeRequest"][]>>({});
  let checked = $state<Part<S["OutsidePorts"]>>({});
  let certs = $state<Part<S["Certificates"]>>({});

  async function load(from = api) {
    const [a, m, d, c, t] = await Promise.all([part(from.GET("/v0/apps").then(must)), part(from.GET("/v0/mail").then(must)), part(from.GET("/v0/dns").then(must)), part(from.GET("/v0/changes").then(must)), part(from.GET("/v0/certificates").then(must))]);
    if (a.err) failed = a.err;
    else {
      apps = a.v ?? [];
      failed = null;
    }
    [mail, dns, changes, certs] = [m, d, c, t];
  }

  upToDate(load, { every: 60000 });

  // One that sleeps answers nobody yet (E-797).
  const server = $derived(mail.v?.ownServer?.asleep ? undefined : mail.v?.ownServer);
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
  // What somebody sets where the domain is kept, or the server.
  const hands = $derived([...byHand, ...unset.map(({ a, d }) => ({ type: d.record!.type, name: d.record!.name, value: d.record!.value, for: `the address of ${a.what}` })).filter((r) => !byHand.some((h) => h.type === r.type && h.name === r.name))]);
  const steps = $derived.by(() => {
    const out: { step: StepName; name?: string; title: string; note: string }[] = [];
    for (const r of hands) {
      const own = unset.find((u) => u.d.name === r.name);
      const t = own ? { step: "address" as const, name: r.name, title: `${r.name} does not lead here yet`, note: `The address of ${own.a.what}` } : r.type === "PTR" ? { step: "reverse-dns" as const, title: "Your server's address has the wrong name", note: "Other mail servers may refuse your mail" } : /mail|DKIM|SPF|DMARC/i.test(r.for) || r.type === "MX" || r.type === "TXT" ? { step: "mail-records" as const, title: "Entries for your mail are missing or wrong", note: "Your mail may land in spam" } : { step: "address" as const, name: r.name.startsWith("*.") ? undefined : r.name, title: `${r.name} does not lead here yet`, note: "People may not find your apps" };
      if (!out.some((x) => x.step === t.step && x.name === ("name" in t ? t.name : undefined))) out.push(t);
    }
    return out;
  });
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
    if (decide.length) return { title: decide.length === 1 ? "A record waits for you." : `${Word(decide.length)} records wait for you.`, sub: decide.map(recordWord).join(", "), dot: "wait" as const };
    if (late.length) {
      const c = late[0]!;
      const ends = c.notAfter ? (gone ? `It ended ${shortDay(c.notAfter)}. Browsers warn people now.` : `It ends ${shortDay(c.notAfter)}.`) : "";
      return { title: late.length === 1 ? `The certificate of ${certFor(c)} did not renew.` : `${Word(late.length)} certificates did not renew.`, sub: ends, dot: gone ? ("bad" as const) : ("warn" as const) };
    }
    if (names.length) return { title: names.length === 1 ? `${names[0]!.d.name} is not reachable yet.` : `${Word(names.length)} names are not reachable yet.`, sub: names.length === 1 ? "Its record is missing." : "Their records are missing.", dot: "warn" as const };
    if (!n) return { title: "No app has an address yet.", sub: "", dot: "" as const };
    if (byHand.some((r) => !/^mail/.test(r.for))) return { title: "Your domain does not lead here yet.", sub: "Until it does, people may not find your apps.", dot: "warn" as const };
    if (byHand.length || closed.length) return { title: "Your apps can be reached.", sub: byHand.length ? `For mail, your domain still misses ${plural(byHand.length, "entry", "entries")}.` : `The internet does not reach ${closed.length === 1 ? "one access point" : `${closed.length} access points`}.`, dot: "warn" as const };
    return { title: "Everything is reachable.", sub: n === 1 ? `${count}, encrypted.` : `${count}, all encrypted.`, dot: "" as const };
  });

  $effect(() => {
    dots.set("/addresses", !apps ? undefined : gone ? "bad" : decide.length ? "wait" : late.length || names.length || byHand.length || closed.length ? "warn" : undefined);
  });

  // The address in the picture: the one picked, else the first that needs a look.
  let picked = $state("");
  const broken = (a: (typeof list)[number]) => wayOf(a, certOf(a.host, certList)).steps.some((s) => s.state !== "ok");
  const shown = $derived(list.find((a) => a.key === picked) ?? list.find(broken) ?? list[0]);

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

  const doing = new Doing();
  const setRecords = (rs: S["DNSStep"][]) =>
    doing.act("records", async () => {
      dns = { v: applied(await api.POST("/v0/dns/records", { body: { records: rs.map((r) => ({ type: r.type, name: r.name })) } })) };
      say("Done. I noted what stood there before.");
      return "I noted what stood there before.";
    });
  const checkPorts = () =>
    doing.act("ports", async () => {
      checked = { v: must(await api.GET("/v0/ports/outside")) };
      return "";
    });
  // Taking the key of a zone back (E-538): the records stay, only the cell stops setting them.
  let forgetting = $state("");
  const forget = (zone: string) =>
    doing.act("zone", async () => {
      must(await api.DELETE("/v0/dns/zones/{zone}", { params: { path: { zone } } }));
      forgetting = "";
      await load();
      return `I forgot the key for ${zone}.`;
    });

  let sheet = $state<"" | "all" | "records" | "key" | "name">("");
  let open = $state("");
  const opened = $derived(list.find((a) => a.key === open));

  // The changes of this place: an app's reach or names. The latest, or a record the cell set.
  const did = $derived((changes.v ?? []).filter((c) => c.action === "update" && ["reach", "domain", "aliases"].some((k) => k in obj(obj(c.patch).access))));
  const latest = $derived.by(() => {
    const set = (dns.v?.setByCell ?? []).map((r) => ({ at: r.at, text: `${r.type} record for ${r.name} set` }));
    const title = (n: string) => apps?.find((a) => a.name === n)?.title || n;
    return [...set, ...did.map((c) => ({ at: c.createdAt, text: headline(c, title(c.app)) }))].sort((x, y) => y.at.localeCompare(x.at))[0];
  });

  const STATE: Record<S["DNSStep"]["state"], string> = { set: "set", add: "I add it", change: "waits for you", hand: "missing", spare: "not needed", unknown: "not answered" };
  const domains = $derived(dns.v?.zones.map((z) => z.zone) ?? []);

  const lateCerts = $derived(ofAddresses.filter((c) => c.late).length);
</script>

{#snippet domainPart()}
  <Section
    icon="net"
    title="Domain"
    statement={dns.err ? "I could not read the DNS" : decide.length ? `${decide.length === 1 ? "One record waits" : `${Word(decide.length)} records wait`} for your approval` : domains.length ? `I keep ${domains.join(" and ")} in order` : dns.v ? (hands.length ? "Your domain needs a hand" : "Your domain leads to your cell") : "Domain"}
    wide
    need={decide.length > 0}
  >
    {#snippet link()}{#if dns.v?.records.length}<button class="lk" onclick={() => (sheet = "records")}>All records ›</button>{/if}{/snippet}
    {#if dns.err}<Failure error={dns.err} onretry={() => load()} />{/if}
    {#if dns.v?.records.length}
      <ul class="recs">
        {#each dns.v.records.filter((r) => r.state !== "spare") as r, i}<li class={r.state} style:--j={i}><button type="button" onclick={() => (sheet = "records")} title="{r.type} {r.name}"><i aria-hidden="true">{#if r.state === "set"}<Icon name="check" size={12} />{:else if r.state === "add"}<Icon name="plus" size={12} />{:else}!{/if}</i><span>{recordWord(r)}</span>{#if r.state !== "set"}<em>{STATE[r.state]}</em>{/if}</button></li>{/each}
      </ul>
    {/if}
    {#if admin}
      {#each dns.v?.zones ?? [] as z (z.zone)}
        <Row icon="key" title={z.zone} note="I hold its key since {dayIn(z.connected)}">
          {#snippet trail()}<button class="b" onclick={() => (forgetting = forgetting === z.zone ? "" : z.zone)}>Forget the key</button>{/snippet}
        </Row>
        {#if forgetting === z.zone}
          <div class="cfm"><span>What is set stays. New records you then set by hand.</span><button class="b p" disabled={doing.busy === "zone"} onclick={() => forget(z.zone)}>Forget it</button><button class="b" onclick={() => (forgetting = "")}>Keep it</button></div>
        {/if}
      {/each}
      {#if dns.v}
        <Row icon="key" title={domains.length ? "Another domain" : "Let me set the records"}>
          {#snippet trail()}<button class="b" onclick={() => (sheet = "key")}>Connect</button>{/snippet}
        </Row>
      {/if}
    {/if}
    {@render failure("zone")}
    {#if doing.said.zone}<Notice>{doing.said.zone}</Notice>{/if}
    {#if recs}
      <Tech
        cells={[
          ["Records", recs.set.length === dns.v!.records.length ? `${recs.set.length}, all in place` : `${recs.set.length} of ${dns.v!.records.length} in place`],
          ...(recs.add.length ? [["I add", plural(recs.add.length, "record")] as [string, string]] : []),
          ...(recs.unknown.length ? [["Not answered", `${plural(recs.unknown.length, "record")}, asked again in 10 minutes`] as [string, string]] : []),
          ["Looked", dns.v?.lastRun ? ago(dns.v.lastRun.at) : "not yet"],
          ...(dns.v?.zones ?? []).flatMap((z): [string, string][] => [[`${z.zone}: server`, z.server], [`${z.zone}: key`, `${z.keyName} (${z.algorithm})`]]),
        ]}
      />
    {/if}
  </Section>
{/snippet}
{#snippet certPart()}
  {#if certs.err}<Section icon="lock" title="Certificates" statement="I could not read the certificates"><Failure error={certs.err} onretry={() => load()} /></Section>
  {:else if ofAddresses.length}
    {@const first = ofAddresses[0]!}
    {@const behind = ofAddresses.filter((c) => c.late).length}
    <Section icon="lock" title="Certificates" statement={behind ? `${cap(plural(behind, "certificate"))} did not renew in time` : "Everything is encrypted"} need={behind > 0}>
      <Term icon="lock" title={ofAddresses.length === 1 ? "One certificate" : plural(ofAddresses.length, "certificate")} note={behind ? `${behind} did not renew in time` : ofAddresses.length > 1 ? "renew themselves" : shared(first) ? "for every address, renews itself" : "renews itself"} pct={lifeOver(first)} end={first.notAfter ? shortDay(first.notAfter) : "not issued yet"} bad={behind > 0} />
      <Tech cells={ofAddresses.map((x): [string, string] => [x.names.join(", "), x.notAfter ? `until ${day(x.notAfter)}` : "not issued yet"])} />
    </Section>
  {/if}
{/snippet}
{#snippet outsidePart()}
  <Outside {ports} {doing} oncheck={checkPorts} />
{/snippet}

{#snippet failure(key: string)}
  {#if doing.tried[key]}<div class="tfail"><Failure error={doing.tried[key].error} onretry={doing.tried[key].again} /></div>{/if}
{/snippet}

{#snippet lead(key: string)}
  {@const a = list.find((x) => x.key === key)}
  {#if a?.app}<AppIcon title={a.what} mark={mark(logoKeys(a.app))} size={36} />{:else}<span class="mt neu"><Icon name="mail" /></span>{/if}
{/snippet}

{#if failed && !apps}
  <Unread what="your addresses" error={failed} onretry={() => load()} />
{:else if !head}
  <Waiting title="Looking at your addresses" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} about="Addresses" />

  <Front>
    {#snippet side()}
      {#if decide.length || doing.said.records || late.length || byHand.length || unset.length}
        <Need>
          {#each decide as r}
            <Row icon="net" title="{recordWord(r)}, {r.name}" note={r.state === "change" ? "replaces someone else's entry" : "new"} />
          {/each}
          {#if doing.said.records}<Row icon="check" title="Done" note={doing.said.records}>{#snippet trail()}<button class="b" onclick={() => delete doing.said.records}>Close</button>{/snippet}</Row>{/if}
          {#if decide.length}
            <div class="pact in">
              <button class="b p" disabled={doing.busy === "records"} onclick={() => setRecords(decide)}>{decide.length === 1 ? "Change it" : "Change them"}</button>
              {#if ask.can}<button class="b" onclick={() => ask.open(`About the DNS change of ${decide.map((r) => r.name).join(", ")}: `, "Addresses")}>Ask</button>{/if}
            </div>
            {@render failure("records")}
          {/if}
          {#each late as c, i (i)}
            <Row icon="lock" title="Certificate of {certFor(c)}" note={c.notAfter ? `ends ${shortDay(c.notAfter)}` : "not issued yet"}>
              {#snippet trail()}{#if ask.can}<button class="lk" onclick={() => ask.open(`The certificate ${c.name} (${c.names.join(", ")}) did not renew: `, "Addresses")}>Fix with me</button>{/if}{/snippet}
            </Row>
          {/each}
          {#if hands.length}
            <!-- One row for each place it is done at: the entries of the domain, the mail's, the server's name. -->
            {#each steps as t (t.step + t.name)}
              <Row icon="globe" title={t.title} note={t.note}>
                {#snippet trail()}<button class="b p" onclick={() => provider.open(t.step, t.name)}>Show me how</button>{/snippet}
              </Row>
            {/each}
            {#if admin && !domains.length}<Row icon="key" title="I can enter them myself" note="if your DNS provider gives you a key for updates">{#snippet trail()}<button class="b" onclick={() => (sheet = "key")}>Let me set them</button>{/snippet}</Row>{/if}
          {/if}
          <Tech
            cells={[
              ...decide.map((r): [string, string] => [`${r.type} ${r.name}`, `holds ${r.now?.join(", ") || "something else"}; I would write ${r.value}`]),
              ...late.map((c): [string, string] => [`Certificate ${c.name}`, c.why ?? "no reason given"]),
              ...hands.map((r): [string, string] => [`${r.type} ${r.name}`, r.value]),
            ]}
          />
        </Need>
      {/if}
    {/snippet}
    {#snippet asks()}
      <AskBand
        title="Something does not open?"
        placeholder="An app opens only in the office"
        about="Addresses"
        deeds={admin ? [
          !!apps && { icon: "plus", label: "Your own name for an app", go: () => (sheet = "name") },
          !!dns.v && { icon: "globe", label: "Connect a domain", go: () => (sheet = "key") },
          { icon: "eye", label: "Check from outside", href: "#outside" },
        ] : []}
        suggest={["What can be reached from outside?"]}
      />
    {/snippet}
    {#if shown}
      {@const a = shown}
      {@const c = certOf(a.host, certList)}
      {@const way = wayOf(a, c)}
      <div class="dwrap top">
        <section class="dsec"><Fence>
          <div class="ch"><span class="ct"><Icon name="globe" /><h2>{phone.current ? "Who reaches what" : "From the browser to the app"}</h2></span><button type="button" class="lk" onclick={() => (sheet = "all")}>All addresses ›</button></div>
          {#if !phone.current}
          <div class="top2"><p class="host">{way.host}</p><button type="button" class="b" onclick={() => (open = a.key)}>Details</button></div>
          {#key a.key}<Way {a} cert={c} />{/key}
          {/if}
          <div class="dock">
            {#each ZONES as z, i}
              {@const inside = list.filter((x) => x.zone === i)}
              <div class="z{i}" role="group" aria-label="{z.title}, {z.note}">
                <span class="zl" title={z.note}><Icon name={z.icon} size={14} /><b>{z.title}</b>{inside.length || "none"}</span>
                {#if inside.length || (i === 1 && admin)}
                  <div class="tl">
                    {#each inside as x (x.key)}
                      <button type="button" class:on={x === a && !phone.current} aria-pressed={phone.current ? undefined : x === a} title={x.host} aria-label="{x.what}, {x.host}" onclick={() => (phone.current ? (open = x.key) : (picked = x.key))}>{@render lead(x.key)}{#if broken(x)}<i></i>{/if}</button>
                    {/each}
                    {#if i === 1 && admin}<button type="button" class="own" onclick={() => (sheet = "name")}><Icon name="plus" size={14} />Own name</button>{/if}
                  </div>
                {/if}
              </div>
            {/each}
          </div>
        </Fence></section>
      </div>
    {/if}
  </Front>

  <div class="dgrid">

    {#if mail.err}<Section icon="mail" title="Mail" statement="I could not read the mail server"><Failure error={mail.err} onretry={() => load()} /></Section>{/if}

    <More
      title="More"
      wide
      lines={[
        { key: "domain", icon: "net", name: "Domain", is: dns.err ? "could not be read" : decide.length ? `${plural(decide.length, "record")} to approve` : domains.length ? domains.join(", ") : "set by hand", tone: dns.err || decide.length ? "warn" : undefined, body: domainPart, wide: true },
        (!!certs.err || ofAddresses.length > 0) && { key: "certificates", icon: "lock", name: "Certificates", is: certs.err ? "could not be read" : lateCerts ? `${lateCerts} did not renew` : "all valid", tone: certs.err || lateCerts ? "bad" : undefined, body: certPart },
        { key: "outside", icon: "globe", name: "From outside", is: !ports ? "not checked yet" : closed.length ? `${closed.length} not reached` : "reached", tone: closed.length ? "bad" : undefined, body: outsidePart },
      ]}
    />

    {#if latest}<Last text="Latest here: {latest.text}, {ago(latest.at)}" label="addresses and mail" {did} />{/if}
  </div>
{/if}

{#if opened}
  {#key opened.key}<One a={opened} cert={certOf(opened.host, certList)} zone={ZONES[opened.zone]!} mailEnds={server?.health?.certificate} onname={admin ? () => ((open = ""), (sheet = "name")) : undefined} onclose={() => (open = "")} />{/key}
{:else if sheet === "all"}
  <Sheet title="All addresses" icon="globe" wide onclose={() => (sheet = "")}>
    <AddressZones {zones} {lead} onopen={(k) => (open = k)} add={admin ? { title: "Own name", note: "a name of yours for an app", onclick: () => (sheet = "name") } : undefined} />
  </Sheet>
{:else if sheet === "records" && dns.v}
  <Sheet title="DNS records" icon="net" wide onclose={() => (sheet = "")}>
    <div class="pcard">
      {#each dns.v.records as r}
        <Row icon={r.state === "set" ? "check" : r.state === "unknown" ? "info" : r.state === "add" ? "plus" : "warn"} title={recordWord(r)} note="{r.type} {r.name} {r.value}{r.error ? ` · ${r.error}` : ''}">
          {#snippet trail()}{#if r.state === "set"}<Ok text="set" />{:else}<span class="zs {r.state === 'change' || r.state === 'hand' ? 'warn' : 'off'}"><i></i>{STATE[r.state]}</span>{/if}{/snippet}
        </Row>
      {/each}
    </div>
  </Sheet>
{:else if sheet === "key"}
  <Key {cell} ondone={(v, said) => ((dns = { v }), (doing.said.zone = said), (sheet = ""))} onclose={() => (sheet = "")} />
{:else if sheet === "name" && apps}
  <OwnName {apps} dns={dns.v} {cell} onchanged={() => load()} onclose={() => (sheet = "")} />
{/if}

<style>
  /* The answers stand under the words of their row. */
  .pact.in {
    margin-left: 44px;
  }
  .top {
    margin-top: var(--s8);
  }
  .pact {
    margin-bottom: var(--s4);
  }
  .tfail {
    margin: 8px 0;
  }
  .said {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .top2 {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 16px;
    margin: var(--s4) 0 var(--s8);
  }
  .host {
    margin: 0;
    font-size: var(--t-num);
    line-height: 1.15;
    font-weight: 600;
    letter-spacing: -0.02em;
    overflow-wrap: anywhere;
  }
  /* The picker: the same zones as in the sheet, from open to protected. */
  .dock {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-top: var(--s8);
  }
  .dock > div {
    display: grid;
    align-content: start;
    gap: 6px;
    padding: 10px 12px;
    border-radius: var(--r-md);
    background: var(--tint-ink);
  }
  .dock .z1 {
    flex: 1 1 320px;
  }
  .zl {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .zl b {
    font-weight: 600;
    color: var(--ink);
  }
  .tl {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px;
    margin: 0 -6px;
  }
  .dock .own {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 36px;
    margin-left: 6px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .dock button {
    position: relative;
    padding: 6px;
    border-radius: var(--r-md);
    background: none;
    transition: background var(--d1) var(--ease);
  }
  .dock button:hover {
    background: var(--bg-page);
  }
  .dock .on {
    background: var(--bg-page);
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .dock i {
    position: absolute;
    top: 2px;
    right: 2px;
    width: 10px;
    height: 10px;
    border-radius: 50%;
    background: var(--warn);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .recs {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: var(--s4) 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  .recs button {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 34px;
    padding: 6px 14px 6px 8px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
    font-size: var(--t-cap);
    text-align: left;
  }
  .recs i {
    flex: none;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--viz);
    color: var(--surface);
    font-size: var(--t-cap);
    font-style: normal;
    font-weight: 700;
    animation: pop 0.4s calc(0.15s + var(--j) * 60ms) var(--ease) both;
  }
  .recs :is(.add, .unknown) i {
    background: var(--tint2);
    color: var(--ink);
  }
  .recs .hand i {
    background: var(--warn);
    color: #000;
  }
  .recs .change i {
    background: var(--ink);
    color: #000;
  }
  .recs em {
    font-style: normal;
    color: var(--mute);
  }
  .cfm {
    margin-bottom: var(--s3);
  }
  @media (prefers-reduced-motion: reduce) {
    .recs i {
      animation: none;
    }
  }
</style>
