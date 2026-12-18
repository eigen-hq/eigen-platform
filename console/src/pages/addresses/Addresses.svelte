<script lang="ts">
  // Addresses (E-552, E-577): where the company can be reached. One address
  // as its way from the browser to the app, with every other one a tap
  // away; how open each is, as nested zones; then the domain with its
  // records, the certificates and whether the internet reaches the cell. A
  // record only a person may change, a name without its record and a
  // certificate that did not renew wait at the top. Values, ports and
  // servers sit one click deeper.
  import { api, ApiError, applied, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { addresses, certOf, lifeOver, records, shortDay, waiting, wayOf } from "../../lib/addressview";
  import { headline, obj } from "../../lib/change";
  import { Doing } from "../../lib/doing.svelte";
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
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import AddressZones from "../../ds/viz/AddressZones.svelte";
  import Term from "../../ds/viz/Term.svelte";
  import { cap, Word } from "../ai/words";
  import type { PageProps } from "../page";
  import Key from "./names/Key.svelte";
  import One from "./names/One.svelte";
  import OwnName from "./names/OwnName.svelte";
  import Way from "./names/Way.svelte";

  type S = components["schemas"];
  type Part<T> = { v?: T; err?: unknown };

  let { cell }: PageProps = $props();
  const admin = signedIn()?.role === "admin";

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
      return `Done. The way back is kept: I note what ${rs.length === 1 ? "it" : "they"} held before.`;
    });
  const look = async () => {
    checked = { v: must(await api.GET("/v0/ports/outside")) };
    return "";
  };
  const checkPorts = () => doing.act("ports", look);
  let copied = $state("");
  const copy = (v: string) =>
    doing.act("copy", async () => {
      await navigator.clipboard.writeText(v);
      copied = v;
      setTimeout(() => (copied = ""), 1600);
      return "";
    });
  // Taking the key of a zone back (E-538): the records stay, only the cell stops setting them.
  let forgetting = $state("");
  const forget = (zone: string) =>
    doing.act("zone", async () => {
      must(await api.DELETE("/v0/dns/zones/{zone}", { params: { path: { zone } } }));
      forgetting = "";
      await load();
      return `I forgot the key for ${zone}. Its records stay as they are; from now on you set them.`;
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

  const STATE: Record<S["DNSStep"]["state"], string> = { set: "set", add: "I add it", change: "waits for you", hand: "set by hand", unknown: "not answered" };
  const recordLine = (r: { type: string; name: string; value: string }) => `${r.type} ${r.name} ${r.value}`;
  const domains = $derived(dns.v?.zones.map((z) => z.zone) ?? []);

  const offers = $derived<(Offer | false)[]>([
    admin && !!dns.v && !domains.length && byHand.length + unset.length > 1 && {
      key: "key",
      say: "I could set your domain's records for you.",
      why: `${cap(plural(byHand.length + unset.length, "record"))} must be set by hand now. With a key from your DNS provider I set them myself, and correct them when they go wrong.`,
      yes: "Connect it",
      open: () => (sheet = "key"),
    },
    admin && !!apps && !mail.err && !ports && {
      key: "outside",
      say: "I have not looked at your cell from outside yet.",
      why: "From in here everything answers. Whether people on the internet get through, I only see from outside. It takes a few seconds.",
      yes: "Look now",
      run: async () => {
        await look();
        return { said: closed.length ? `The internet does not reach ${closed.map((p) => p.for).join(", ")}. See below.` : "The internet reaches your cell." };
      },
    },
  ]);
</script>

{#snippet failure(key: string)}
  {#if doing.tried[key]}<div class="tfail"><Failure error={doing.tried[key].error} onretry={doing.tried[key].again} /></div>{/if}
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

  {#if decide.length || doing.said.records || late.length || byHand.length || unset.length}
    <Need>
      {#each decide as r (r.type + r.name)}
        <Row icon="net" title={r.name} note="{cap(r.for)}. Someone else's entry stands there now; I would replace it." />
      {/each}
      {#if doing.said.records}<Row icon="check" title="Done" note={doing.said.records}>{#snippet trail()}<button class="b" onclick={() => delete doing.said.records}>Close</button>{/snippet}</Row>{/if}
      {#if decide.length}
        <div class="pact">
          <button class="b p" disabled={doing.busy === "records"} onclick={() => setRecords(decide)}>{decide.length === 1 ? "Change it" : "Change them"}</button>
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

  {#if shown}
    {@const a = shown}
    {@const c = certOf(a.host, certList)}
    {@const way = wayOf(a, c)}
    {@const gap = way.steps.find((s) => s.state === "wait" || s.state === "bad")}
    <div class="dwrap top">
      <section class="dsec">
        <div class="ch"><span class="ct"><Icon name="globe" /><span>From the browser to the app</span></span><button type="button" class="lk" onclick={() => (sheet = "all")}>All addresses ›</button></div>
        <div class="top2"><div><p class="host">{way.host}</p>
        <p class="line">{gap ? (gap.key === "name" ? `The way stops at the name. Set its record, and ${a.what} opens here.` : gap.state === "bad" ? "Browsers warn people before they get in." : waiting(a).length ? "The record is there; the certificate is on its way." : "It works, but its certificate should have renewed.") : `${a.what} opens, ${ZONES[a.zone]!.word}.`}</p></div><button type="button" class="b" onclick={() => (open = a.key)}>Details</button></div>
        {#key a.key}<Way {a} cert={c} />{/key}
        <div class="dock">
          {#each ZONES as z, i (z.title)}
            {@const inside = list.filter((x) => x.zone === i)}
            <div class="z{i}" role="group" aria-label="{z.title}, {z.note}">
              <span class="zl" title={z.note}><Icon name={z.icon} size={14} /><b>{z.title}</b>{inside.length || "none"}</span>
              {#if inside.length || (i === 1 && admin)}
                <div class="tl">
                  {#each inside as x (x.key)}
                    <button type="button" class:on={x === a} aria-pressed={x === a} title={x.host} aria-label="{x.what}, {x.host}" onclick={() => (picked = x.key)}>{@render lead(x.key)}{#if broken(x)}<i></i>{/if}</button>
                  {/each}
                  {#if i === 1 && admin}<button type="button" class="own" onclick={() => (sheet = "name")}><Icon name="plus" size={14} />Own name</button>{/if}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    </div>
  {/if}

  <div class="dgrid">
    <Offers {offers} about="Addresses" />

    <Section
      icon="net"
      title="Domain"
      statement={dns.err ? "I could not read the DNS" : domains.length ? `I keep ${domains.join(" and ")} in order` : dns.v ? "Your domain's records are set by hand" : "Domain"}
      caption={domains.length ? "I look at its records every 10 minutes and correct what went wrong." : `With a key for your DNS server, I add and correct the records ${cell} needs myself.`}
      wide
      need={decide.length > 0}
    >
      {#snippet link()}{#if dns.v?.records.length}<button class="lk" onclick={() => (sheet = "records")}>All records ›</button>{/if}{/snippet}
      {#if dns.err}<Failure error={dns.err} onretry={load} />{/if}
      {#if dns.v?.records.length}
        <ul class="recs">
          {#each dns.v.records as r, i (r.type + r.name)}<li class={r.state} style:--j={i}><button type="button" onclick={() => (sheet = "records")} title="{r.type} {r.name}"><i aria-hidden="true">{#if r.state === "set"}<Icon name="check" size={12} />{:else if r.state === "add"}<Icon name="plus" size={12} />{:else}!{/if}</i><span>{cap(r.for)}</span>{#if r.state !== "set"}<em>{STATE[r.state]}</em>{/if}</button></li>{/each}
        </ul>
      {/if}
      {#if admin}
        {#each dns.v?.zones ?? [] as z (z.zone)}
          <Row icon="key" title="I hold the key for {z.zone}" note="with it I set its records, since {day(z.connected).replace(/^(Today|Yesterday)/, (c) => c.toLowerCase())}">
            {#snippet trail()}<button class="b" onclick={() => (forgetting = forgetting === z.zone ? "" : z.zone)}>Forget the key</button>{/snippet}
          </Row>
          {#if forgetting === z.zone}
            <div class="cfm"><span>I stop setting the records of {z.zone}. What stands there stays, so nothing breaks today; a new name or address you then set by hand. To let me do it again, enter the key once more.</span><button class="b p" disabled={doing.busy === "zone"} onclick={() => forget(z.zone)}>Forget it</button><button class="b" onclick={() => (forgetting = "")}>Keep it</button></div>
          {/if}
        {/each}
        {#if dns.v}
          <Row icon="key" title={domains.length ? "Another domain" : "Let me set the records"} note="with a key your DNS provider gives">
            {#snippet trail()}<button class="b" onclick={() => (sheet = "key")}>Connect</button>{/snippet}
          </Row>
        {/if}
      {/if}
      {@render failure("zone")}
      {#if doing.said.zone}<p class="said" role="status">{doing.said.zone}</p>{/if}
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

    {#if certs.err}<Section icon="lock" title="Certificates" statement="I could not read the certificates"><Failure error={certs.err} onretry={load} /></Section>
    {:else if ofAddresses.length}
      {@const first = ofAddresses[0]!}
      {@const behind = ofAddresses.filter((c) => c.late).length}
      <Section icon="lock" title="Certificates" statement={behind ? `${cap(plural(behind, "certificate"))} did not renew in time` : "Everything is encrypted"} caption="They renew by themselves, about a month before they end. The bar shows how much of the next one's term is over." need={behind > 0}>
        <Term icon="lock" title={plural(ofAddresses.length, "certificate")} note={behind ? `${behind} did not renew in time` : "renew themselves"} pct={lifeOver(first)} end={first.notAfter ? shortDay(first.notAfter) : "not issued yet"} bad={behind > 0} />
        <Tech cells={ofAddresses.map((x): [string, string] => [x.names.join(", "), x.notAfter ? `until ${day(x.notAfter)}` : "not issued yet"])} />
      </Section>
    {/if}

    <Section icon="net" title="From outside" statement={!ports ? "Not checked yet" : closed.length ? `The internet does not reach ${closed.length === 1 ? "one door" : `${closed.length} doors`}` : "The internet reaches your cell"} caption={ports ? `Checked ${ago(ports.checked)}, as someone on the internet would.` : "Whether people on the internet get through to your cell."} need={closed.length > 0}>
      {#if ports?.ports?.length}
        <ul class="prt">
          {#each ports.ports as p, i (p.port)}<li class:bad={p.state !== "open"} style:--j={i}><i aria-hidden="true">{#if p.state === "open"}<Icon name="check" size={14} />{:else}!{/if}</i><b>{cap(p.for)}</b><small>{p.state === "open" ? "gets through" : "closed"}</small></li>{/each}
        </ul>
      {/if}
      {@render failure("ports")}
      <div class="pline0 end">
        <button class="b" disabled={doing.busy === "ports"} onclick={checkPorts}>{doing.busy === "ports" ? "Checking …" : "Check now"}</button>
        {#if closed.length && ask.can}<button class="lk" onclick={() => ask.open(`From outside, the internet does not reach ${closed.map((p) => `port ${p.port} (${p.for})`).join(", ")}: `, "Addresses")}>Fix with me</button>{/if}
      </div>
      {#if ports}<Tech cells={[["Checked from", `${ports.from}, at ${ports.address}`], ...(ports.ports ?? []).map((p): [string, string] => [`Port ${p.port}, ${p.for}`, p.state === "open" ? "reached" : p.says])]} />{/if}
    </Section>

    {#if mail.err}<Section icon="mail" title="Mail" statement="I could not read the mail server"><Failure error={mail.err} onretry={load} /></Section>{/if}

    <AskBand
      title="Something does not open?"
      sub="Say which address, and from where. I look at its name, its certificate and the app behind it."
      placeholder="Which address?"
      about="Addresses"
      suggest={["Set up a new address", "What can be reached from outside?", "Why is an app reachable only in the office?"]}
    />

    {#if latest}<Last text="Latest here: {latest.text}, {ago(latest.at)}" label="addresses and mail" {did} />{/if}
  </div>
{/if}

{#if opened}
  {#key opened.key}<One a={opened} cert={certOf(opened.host, certList)} zone={ZONES[opened.zone]!} mailEnds={server?.health?.certificate} onname={admin ? () => ((open = ""), (sheet = "name")) : undefined} onclose={() => (open = "")} />{/key}
{:else if sheet === "all"}
  <Sheet title="All addresses" icon="globe" wide onclose={() => (sheet = "")}>
    <p class="sh-p">{Word(list.length)} {list.length === 1 ? "address" : "addresses"}, from open to protected, each with the day its certificate renews by.</p>
    <AddressZones {zones} {lead} onopen={(k) => (open = k)} add={admin ? { title: "Own name", note: "a name of yours for an app", onclick: () => (sheet = "name") } : undefined} />
  </Sheet>
{:else if sheet === "records" && dns.v}
  <Sheet title="DNS records" icon="net" wide onclose={() => (sheet = "")}>
    <p class="sh-p">Every record the cell needs, asked of its zone just now, with what I do about it.</p>
    <div class="pcard">
      {#each dns.v.records as r (r.type + r.name)}
        <Row icon={r.state === "set" ? "check" : r.state === "unknown" ? "info" : r.state === "add" ? "plus" : "warn"} title={cap(r.for)} note="{r.type} {r.name} {r.value}{r.error ? ` · ${r.error}` : ''}">
          {#snippet trail()}{#if r.state === "set"}<Ok text="set" />{:else}<span class="zs {r.state === 'change' || r.state === 'hand' ? 'warn' : 'off'}"><i></i>{STATE[r.state]}</span>{/if}{/snippet}
        </Row>
      {/each}
    </div>
  </Sheet>
{:else if sheet === "key"}
  <Key {cell} ondone={(v, said) => ((dns = { v }), (doing.said.zone = said), (sheet = ""))} onclose={() => (sheet = "")} />
{:else if sheet === "name" && apps}
  <OwnName {apps} dns={dns.v} {cell} onchanged={load} onclose={() => (sheet = "")} />
{/if}

<style>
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
  .line {
    margin: 4px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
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
    border: 1.5px solid var(--hl);
  }
  .dock .z0 {
    border: 1.5px dashed var(--hl3);
  }
  .dock .z1 {
    flex: 1 1 320px;
  }
  .dock .z2 {
    border-color: var(--viz);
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
  .recs i,
  .prt i {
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
    background: var(--bad);
    color: #000;
  }
  .recs em {
    font-style: normal;
    color: var(--mute);
  }
  .prt {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(96px, 1fr));
    gap: var(--s4) 8px;
    margin: var(--s5) 0 var(--s4);
    padding: 0;
    list-style: none;
  }
  .prt li {
    display: grid;
    justify-items: center;
    gap: 2px;
    text-align: center;
    font-size: var(--t-cap);
  }
  .prt i {
    width: 32px;
    height: 32px;
    margin-bottom: 6px;
  }
  .prt .bad i {
    background: var(--warn);
    color: #000;
  }
  .prt b {
    font-weight: 600;
  }
  .prt small {
    color: var(--mute);
  }
  .end {
    justify-content: space-between;
  }
  .cfm {
    margin-bottom: var(--s3);
  }
  @media (prefers-reduced-motion: reduce) {
    .recs i,
    .prt i {
      animation: none;
    }
  }
</style>
