<script lang="ts">
  // Mail (E-552): does mail arrive, and where did a missing one go. Today's
  // way in and out beside the last 14 days; who sends, what was held as
  // spam or malware, the mailboxes and shared mailboxes (E-573), how
  // receivers see the cell's mail, its
  // address and how it sends, and the nightly backup. A sender held as a
  // spammer waits for the admin at the top. The counts per day (E-566) are
  // the cell's own mail server's: in, out, back and into Junk, never a
  // mail's content. Ports, records and values sit one click deeper.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes, headline } from "../../lib/change";
  import { delivery, initials, senderDays } from "../../lib/mailview";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import MailBars from "../../ds/viz/MailBars.svelte";
  import MailDays from "../../ds/viz/MailDays.svelte";
  import MailFlow from "../../ds/viz/MailFlow.svelte";
  import { Word } from "../ai/words";
  import type { PageProps } from "../page";

  type S = components["schemas"];
  type Part<T> = { v?: T; err?: unknown };

  let {}: PageProps = $props();

  let mail = $state<S["Mail"] | null>(null);
  let failed = $state<unknown>(null);
  let boxes = $state<Part<S["Mailboxes"]>>({});
  let senders = $state<Part<S["MailSenders"]>>({});
  let backup = $state<Part<S["MailBackup"]>>({});
  let users = $state<Part<S["User"][]>>({});
  let quarantine = $state<Part<S["Quarantine"]>>({});
  let changes = $state<Part<S["ChangeRequest"][]>>({});

  // A part the person may not read stays away; any other failure is said in its place.
  async function part<T>(on: boolean, read: () => Promise<{ data?: T; error?: unknown; response: Response }>): Promise<Part<T>> {
    if (!on) return {};
    try {
      return { v: must(await read()) };
    } catch (e) {
      return e instanceof ApiError && e.problem.code === "forbidden" ? {} : { err: e };
    }
  }

  async function load() {
    try {
      mail = must(await api.GET("/v0/mail"));
      failed = null;
    } catch (e) {
      failed = e;
      return;
    }
    const own = !!mail.ownServer;
    [boxes, senders, backup, users, quarantine, changes] = await Promise.all([
      part(own, () => api.GET("/v0/mailboxes")),
      part(own, () => api.GET("/v0/mail/senders")),
      part(own, () => api.GET("/v0/mail/backup")),
      part(true, () => api.GET("/v0/users")),
      part(true, () => api.GET("/v0/quarantine")),
      part(true, () => api.GET("/v0/changes", { params: { query: { app: "cell-mail" } } })),
    ]);
  }

  $effect(() => {
    load();
    const t = setInterval(load, 60000);
    return () => clearInterval(t);
  });

  const server = $derived(mail?.ownServer);
  const del = $derived(server ? delivery(server) : null);
  const held = $derived((senders.v?.held ?? []).flatMap((h) => (h.address ? [{ ...h, address: h.address, why: h.why ?? "" }] : [])));
  const today = $derived(senderDays(senders.v?.today));
  // The cell's mail per day, today last.
  const days = $derived(senders.v?.days ?? []);
  const out = $derived(days.at(-1) ?? { sent: 0, bounced: 0, received: undefined, spam: undefined });
  const counted = $derived(days.filter((d) => d.received !== undefined));
  const spam14 = $derived(counted.reduce((n, d) => n + (d.spam ?? 0), 0));
  const in14 = $derived(counted.reduce((n, d) => n + (d.received ?? 0) + (d.spam ?? 0), 0));
  // The counts' days are UTC days, named by their UTC date anywhere.
  const utcDay = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { timeZone: "UTC", weekday: "short", day: "numeric", month: "short" });
  const mx = $derived(!!server?.records.some((r) => r.type === "MX" && r.set));
  const boxList = $derived(boxes.v?.mailboxes ?? []);
  // People who could have a mailbox and have none: active, not a script's or an agent's account.
  const without = $derived((users.v ?? []).filter((u) => u.active && !u.machine && !u.groups.includes("cell-agents") && !boxList.some((m) => m.name === u.username)));
  const heldMail = $derived((quarantine.v?.finds ?? []).filter((f) => f.kind === "mail" && f.state === "held"));
  const ports = $derived((server?.health?.ports?.ports ?? []).filter((p) => p.state !== "open"));
  const latest = $derived((changes.v ?? []).filter((c) => c.app === "cell-mail").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);
  const first = (n: string) => n.split(" ")[0] ?? n;

  const head = $derived.by(() => {
    if (!mail) return null;
    const n = boxList.length;
    if (held.length) return { title: held.length === 1 ? "A sender waits for you." : `${Word(held.length)} senders wait for you.`, sub: "Their mail looked like spam, so I hold it. Nothing is lost until you decide.", dot: "bad" as const };
    if (!mail.configured && !server) return { title: "No mail goes out yet.", sub: "Invites come back as links to hand over, and warnings stay in the console.", dot: "warn" as const };
    if (!server) return { title: "Mail goes out.", sub: `Through ${mail.host}. Invites and warnings reach people by mail.`, dot: "" as const };
    if (!mail.own) return { title: "Your mail server is almost ready.", sub: "It sends once its records are set and you switch to it below.", dot: "warn" as const };
    if (del?.tone === "warn") return { title: "Mail needs a look.", sub: `${del.statement}. Delivery below says what to do.`, dot: "warn" as const };
    const checked = server.health ? ` Checked ${ago(server.health.checked)}.` : "";
    return { title: mx ? "Mail arrives." : "Mail goes out.", sub: `${Word(n)} ${n === 1 ? "mailbox" : "mailboxes"} on @${server.domain}.${checked}`, dot: "" as const };
  });

  $effect(() => {
    dots.set("/mail", !mail ? undefined : held.length ? "bad" : head?.dot === "warn" || ports.length || heldMail.length ? "warn" : undefined);
  });

  // Inline actions: one at a time, a failure stays at its place with Try again.
  let busy = $state("");
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let said = $state<Record<string, string>>({});
  async function act(key: string, run: () => Promise<string>) {
    busy = key;
    delete tried[key];
    try {
      said[key] = await run();
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      busy = "";
    }
  }

  // Held senders (E-541): let them send, or lock the person whose mailbox spammed.
  // A decided sender stays on the card with what was done, until closed.
  let locking = $state("");
  let settled = $state<{ address: string; says: string }[]>([]);
  const release = (a: string) =>
    act(`s/${a}`, async () => {
      const says = must(await api.POST("/v0/mail/senders/{address}/release", { params: { path: { address: a } } })).says ?? `${a} sends again. What waited goes out now.`;
      settled = [...settled, { address: a, says }];
      return says;
    });
  const lock = (a: string) =>
    act(`s/${a}`, async () => {
      locking = "";
      const says = must(await api.POST("/v0/mail/senders/{address}/lock", { params: { path: { address: a } } })).says ?? `${a} is locked, and the waiting mail is gone.`;
      settled = [...settled, { address: a, says }];
      return says;
    });

  // A mailbox, one click deeper: its mail passwords and removing it.
  let boxOpen = $state("");
  const box = $derived(boxList.find((m) => m.name === boxOpen));
  let passwordFor = $state("");
  let secret = $state<{ id: string; value: string } | null>(null);
  let removing = $state(false);
  let copied = $state(false);
  function openBox(name: string) {
    boxOpen = name;
    sharing = false;
    passwordFor = "";
    secret = null;
    removing = false;
  }
  let boxNote = $state("");
  let addOpen = $state(false);
  let added = $state<string[]>([]);
  const addBox = (name: string) =>
    act(`b/${name}`, async () => {
      const m = must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      added = [...added, m.address];
      boxNote = `${m.address} is ready: mail to it lands there now. Open it to make a mail password for a phone or a mail program.`;
      return "";
    });
  const addPassword = (name: string) =>
    act(`p/${name}`, async () => {
      const p = must(await api.POST("/v0/users/{name}/mailbox/passwords", { params: { path: { name } }, body: { description: passwordFor.trim() } }));
      if (boxOpen === name) secret = { id: p.id, value: p.secret };
      passwordFor = "";
      return "";
    });
  const removePassword = (name: string, id: string) =>
    act(`p/${name}`, async () => {
      must(await api.DELETE("/v0/users/{name}/mailbox/passwords/{id}", { params: { path: { name, id } } }));
      if (secret?.id === id) secret = null;
      return "";
    });
  const removeBox = (name: string, address: string) =>
    act(`b/${name}`, async () => {
      must(await api.DELETE("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      boxOpen = "";
      boxNote = `${address} is gone with its mail. Mail to it bounces now.`;
      return "";
    });
  async function copy(v: string) {
    try {
      await navigator.clipboard.writeText(v);
      copied = true;
      setTimeout(() => (copied = false), 1600);
    } catch (e) {
      tried.copy = { error: e, again: () => copy(v) };
    }
  }

  // Shared mailboxes (E-573): an address such as contact@ that several
  // people read and send from, each with their own login.
  const sharedList = $derived(boxes.v?.shared ?? []);
  let sharedOpen = $state("");
  const shared = $derived(sharedList.find((m) => m.name === sharedOpen));
  let sharedNote = $state("");
  let reader = $state("");
  let readerSends = $state(false);
  let sender = $state("");
  let removingShared = $state(false);
  let sharing = $state(false);
  function openShared(name: string) {
    sharedOpen = name;
    reader = "";
    readerSends = false;
    sender = "";
    removingShared = false;
  }
  // Who may be added: active people with a mailbox of their own here.
  const canRead = $derived(boxList.filter((m) => m.person === "active" && !shared?.people.some((p) => p.username === m.name)));
  const readers = $derived(shared?.people ?? []);
  const sendsAs = $derived(readers.filter((p) => p.sends));
  const notSending = $derived(readers.filter((p) => !p.sends));
  const PERSON_STATE: Record<string, string> = { reads: "reads it", locked: "locked: reads nothing until unlocked", noMailbox: "reads nothing: needs a mailbox of their own here" };
  const setPerson = (name: string, username: string, sends: boolean) =>
    act(`sh/${name}`, async () => {
      must(await api.PUT("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name, username } }, body: { sends } }));
      reader = sender = "";
      readerSends = false;
      return "";
    });
  const takeAway = (name: string, username: string) =>
    act(`sh/${name}`, async () => {
      must(await api.DELETE("/v0/shared-mailboxes/{name}/people/{username}", { params: { path: { name, username } } }));
      return "";
    });
  const removeShared = (name: string, address: string) =>
    act(`sh/${name}`, async () => {
      must(await api.DELETE("/v0/shared-mailboxes/{name}", { params: { path: { name } } }));
      sharedOpen = "";
      sharedNote = `${address} is gone with its mail. Mail to it bounces now.`;
      return "";
    });
  let newShared = $state({ open: false, name: "", description: "" });
  const createShared = () =>
    act("newShared", async () => {
      const m = must(await api.POST("/v0/shared-mailboxes", { body: { name: newShared.name.trim(), description: newShared.description.trim() } }));
      newShared = { open: false, name: "", description: "" };
      openShared(m.name);
      return "";
    });
  const shareBox = (name: string) =>
    act(`b/${name}`, async () => {
      const m = must(await api.POST("/v0/users/{name}/mailbox/share", { params: { path: { name } }, body: {} }));
      boxOpen = "";
      sharing = false;
      openShared(m.name);
      return "";
    });

  // The mail domain (E-340): check a domain first, switch once it is proven.
  let domainOpen = $state(false);
  let domainName = $state("");
  let preview = $state<S["MailServer"] | null>(null);
  const check = () =>
    act("domain", async () => {
      preview = must(await api.GET("/v0/mail/domain", { params: { query: { name: domainName.trim() } } }));
      return "";
    });
  const switchTo = (domain: string) =>
    act("domain", async () => {
      const m = applied(await api.PUT("/v0/mail/domain", { body: { domain } }));
      domainOpen = false;
      preview = null;
      return `Mail is on @${m.ownServer?.domain} now. Mail apps sign in with the new addresses.`;
    });
  const missingRecords = $derived(preview ? preview.records.filter((r) => !r.set && !r.unknown).length : 0);

  // The nightly backup (E-276): pick a copy, propose bringing it back.
  let night = $state(0);
  const copies = $derived(backup.v?.copies ?? []);
  const restore = (copy: string) =>
    act("restore", async () => {
      const c = must(await api.POST("/v0/mail/restore", { body: { copy, reason: "bring the mailboxes back from the console" } }));
      return c.name;
    });

  // How the cell sends: its own server, or another server's login.
  let relayOpen = $state(false);
  let relay = $state({ host: "", port: "", username: "", password: "", from: "", tls: false });
  function openRelay() {
    const m = mail?.own ? null : mail;
    relay = { host: m?.host ?? "", port: m?.port ? String(m.port) : "", username: m?.username ?? "", password: "", from: m?.from ?? "", tls: m?.tls ?? false };
    relayOpen = true;
  }
  const saveRelay = () =>
    act("relay", async () => {
      const f = relay;
      applied(await api.PUT("/v0/mail", { body: { host: f.host.trim(), port: f.port ? Number(f.port) : undefined, username: f.username.trim() || undefined, password: f.password || undefined, from: f.from.trim(), tls: f.tls } }));
      relayOpen = false;
      return "The server took the login. Invites and warnings go out through it now.";
    });
  const useOwn = () =>
    act("relay", async () => {
      applied(await api.PUT("/v0/mail", { body: { own: true } }));
      return "The cell sends through its own mail server now.";
    });

  let recordsOpen = $state(false);
  const tryAgain = (key: string) => tried[key];
  const recordState = (r: { set: boolean; unknown?: boolean }) => (r.unknown ? "not checked" : r.set ? "set" : "missing");
  // Delivery on the first level: what needs a look, else the two facts people ask about.
  const delRows = $derived.by(() => {
    if (!del || !server) return [];
    const warn = del.rows.filter((r) => r.tone === "warn");
    if (warn.length) return warn;
    const NOTE: Record<string, string> = { trust: "they take your mail without marking it as spam", mx: `mail to @${server.domain} lands in your mailboxes` };
    return del.rows.filter((r) => NOTE[r.key] && r.tone === "ok").map((r) => ({ ...r, note: NOTE[r.key]! }));
  });
</script>

{#snippet failure(key: string)}
  {@const t = tryAgain(key)}
  {#if t}<div class="tfail"><Failure error={t.error} onretry={t.again} /></div>{/if}
{/snippet}

{#if failed && !mail}
  <Head title="I could not read your mail settings." sub="" />
  <div class="dwrap dtop"><Failure error={failed} onretry={load} /></div>
{:else if !head}
  <Head title="Looking at your mail …" sub="" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} about="Mail" />

  {#if held.length || settled.length}
    <Need>
      {#each settled as d (d.address)}
        <Row icon="check" title={d.address} note={d.says}>
          {#snippet trail()}<button class="b" onclick={() => (settled = settled.filter((x) => x !== d))}>Close</button>{/snippet}
        </Row>
      {/each}
      {#each held as h (h.address)}
        {@const k = `s/${h.address}`}
        <Row icon="mail" title={h.address} note="{h.why ? h.why.replace(/\.?$/, '. ') : ''}Held {ago(h.at)}.">
          {#snippet trail()}
            {#if !said[k]}
              <button class="b p" disabled={busy === k} onclick={() => release(h.address)}>Let it send</button>
              <button class="b" disabled={busy === k} onclick={() => (locking = locking === h.address ? "" : h.address)}>Lock the mailbox</button>
            {/if}
          {/snippet}
        </Row>
        {#if locking === h.address}
          <div class="cfm">
            <span>Locking stops the person signing in, ends their mail passwords and deletes the waiting mail without a bounce. Mail to them still arrives.</span>
            <button class="b p" disabled={busy === k} onclick={() => lock(h.address)}>Lock</button>
            <button class="b" onclick={() => (locking = "")}>Cancel</button>
          </div>
        {/if}
        {#if !said[k]}
          <div class="nact">{#if ask.can}<button class="lk" onclick={() => ask.open(`About the held sender ${h.address}: `, "Mail")}>Ask first</button>{/if}</div>
          {#if h.evidence?.length}<Tech cells={[...h.evidence.map((e, i): [string, string] => [i ? `Seen (${i + 1})` : "Seen", e]), ...(h.by ? [["Held by", h.by] as [string, string]] : [])]} />{/if}
        {/if}
        {@render failure(k)}
      {/each}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="mail" /><span>{server ? "Today" : "How mail goes out"}</span></span></div>
  <div class="dwrap">
    {#if server}
      <section class="dsec st-top ai-top mtop">
        <div>
          {#if senders.err}
            <Failure error={senders.err} onretry={load} />
          {:else if senders.v}
            <div class="ds-b first">
              <b>{!out.sent ? "No mail went out today" : !out.bounced ? "None came back today" : `${out.bounced} of ${out.sent} came back today`}</b>
              <span>What goes out is delivered. What comes in, I check for spam and fraud.</span>
            </div>
            <MailFlow sent={out.sent} bounced={out.bounced} received={out.received} spam={out.spam} />
          {/if}
        </div>
        <div class="st-ch">
          {#if days.length}
            <MailDays
              days={days.map((d) => ({ label: utcDay(d.day), in: d.received === undefined ? undefined : d.received + (d.spam ?? 0), out: d.sent }))}
              label="Mail of the last {days.length} days, in and out: {out.received !== undefined ? `${out.received + (out.spam ?? 0)} in and ` : ''}{out.sent} out today"
            />
          {/if}
        </div>
      </section>
    {:else}
      {@render sending(true)}
    {/if}
  </div>

  <div class="dgrid">
    <AskBand
      title="Missing a mail?"
      sub="Say which mail you miss or who did not get one. I look where it went."
      placeholder="Which mail is missing?"
      about="Mail"
      suggest={["A customer did not get my mail", "I am waiting for a mail that does not come", "We need a shared address", "Something is wrong with mail"]}
    />

    {#if server && senders.v}
      {@const s = senders.v}
      {@const top = Math.max(1, ...today.map((t) => Math.max(t.sent, t.usual)))}
      <Section icon="out" title="Who sends" statement={today.length ? `${today[0]!.address.split("@")[0]} sent the most today` : "Nobody sent mail today"} caption={s.hour || s.day ? "The line is each sender's usual day. Past their limit, mail waits and goes later." : "The line is each sender's usual day."}>
        {#if today.length}
          <MailBars
            label="Who sent the most today"
            rows={today.slice(0, 6).map((t) => ({ key: t.address, face: initials(t.address.split("@")[0] ?? t.address), label: t.address.split("@")[0] ?? t.address, pct: (t.sent / top) * 100, usual: (t.usual / top) * 100, num: String(t.sent) }))}
            onopen={ask.can ? (a) => ask.open(`About ${a}, which sent ${today.find((t) => t.address === a)?.sent ?? 0} mails today: `, "Mail") : undefined}
          />
        {/if}
        <Tech
          cells={[
            ["Each sender, an hour", s.hour ? String(s.hour) : "no limit"],
            ["Each sender, a day", s.day ? String(s.day) : "no limit"],
            ["Sends like a spammer", s.hold ? "held for you" : "not held"],
            ...(s.own ?? []).flatMap((o): [string, string][] => (o.address ? [[`${o.address}`, `${o.hour ?? "-"} an hour, ${o.day ?? "-"} a day`]] : [])),
          ]}
        />
      </Section>
    {/if}

    {#if quarantine.err}
      <Section icon="sec" title="Spam" statement="I could not read the held mail"><Failure error={quarantine.err} onretry={load} /></Section>
    {:else if server || heldMail.length}
      <Section
        icon="sec"
        title="Spam"
        statement={heldMail.length ? (heldMail.length === 1 ? "A mail waits for your look" : `${Word(heldMail.length)} mails wait for your look`) : out.spam ? `${plural(out.spam, "mail")} went to Junk today` : out.spam === undefined ? "Nothing waits for a look" : "No spam came today"}
        caption="I sort what is surely advertising or fraud into Junk, where people still find it. Mail with malware waits here for you."
        need={heldMail.length > 0}
      >
        {#each heldMail as f (f.id)}
          <Row icon="mail" title={f.subject || "(no subject)"} note="from {f.from ?? 'someone unknown'} · {ago(f.at)} held, it carries malware" href="/malware">
            {#snippet trail()}<span class="lk">Look ›</span>{/snippet}
          </Row>
        {/each}
        {#if server && senders.v && counted.length}
          <Row icon="mail" title={counted.length < days.length ? `Since ${utcDay(counted[0]!.day)}` : `The last ${days.length} days`} note={in14 ? `${plural(spam14, "mail")} of ${in14} went to Junk` : "No mail came in"}>
            {#snippet trail()}{#if ask.can}<button class="lk" onclick={() => ask.open("A mail went to Junk or did not arrive: ", "Mail")}>A mail is missing?</button>{/if}{/snippet}
          </Row>
        {:else if server && senders.v}
          <p class="small">From today on, I count what comes in and what goes to Junk.</p>
        {/if}
      </Section>
    {/if}

    {#if server}
      <Section icon="team" title="Mailboxes" statement={!boxes.v ? "Mailboxes" : without.length ? `${plural(without.length, "person has", "people have")} none yet` : "Everyone has one"} caption="Open one for its mail passwords. When someone leaves, their mailbox stays until you remove it.">
        {#snippet link()}<a class="lk" href="/team">Team ›</a>{/snippet}
        {#if boxes.err}<Failure error={boxes.err} onretry={load} />{/if}
        {#if boxNote}<p class="said">{boxNote}</p>{/if}
        {#if boxList.length}
          {@const most = Math.max(1, ...boxList.map((m) => m.used))}
          <MailBars
            label="Mailboxes by size"
            rows={[...boxList].sort((x, y) => y.used - x.used).map((m) => ({ key: m.name, face: initials(m.description || m.name), label: first(m.description || m.name), pct: (m.used / most) * 100, num: bytes(m.used), off: m.person !== "active" }))}
            onopen={openBox}
          />
        {:else if boxes.v}<p class="small">No mailbox yet. Add one for a person, and mail to their address lands there.</p>{/if}
        {#if without.length}
          <Row icon="plus" title={without.length === 1 ? `${first(without[0]!.name || without[0]!.username)} has no mailbox yet` : `${without.slice(0, 2).map((u) => first(u.name || u.username)).join(", ")}${without.length > 2 ? ` and ${without.length - 2} more` : ""} have none yet`} note="Mail to their address bounces until then.">
            {#snippet trail()}<button class="b" onclick={() => ((addOpen = true), (added = []))}>Add</button>{/snippet}
          </Row>
        {/if}
        {#if boxes.v}
          {@const a = boxes.v.adminMail}
          {@const fine = a.postmaster.length > 0 && a.abuse.length > 0}
          {#if !fine}<Row icon="warn" title="postmaster@ and abuse@ reach nobody" note="Other mail servers send their reports there. Give an admin a mailbox here." />{/if}
          <Tech cells={[["Mail apps sign in at", boxes.v.host], ["Reading (IMAP)", `port ${boxes.v.imapPort}, TLS`], ["Sending (SMTP)", `port ${boxes.v.smtpPort}, TLS`], ["postmaster@ and abuse@", fine ? plural(new Set([...a.postmaster, ...a.abuse]).size, "admin") : "nobody"]]} />
        {/if}
      </Section>
    {/if}

    {#if server && boxes.v}
      <Section icon="mail" title="Shared mailboxes" statement={sharedList.length ? `${plural(sharedList.length, "address", "addresses")} for several people` : "None yet"} caption="An address such as contact@ that several people read and answer, each in their own mail app with their own login. No shared password.">
        {#snippet link()}<button class="lk" onclick={() => (newShared = { open: true, name: "", description: "" })}>New ›</button>{/snippet}
        {#if sharedNote}<p class="said">{sharedNote}</p>{/if}
        {#each sharedList as m (m.name)}
          {@const sends = m.people.filter((p) => p.sends).length}
          <Row icon="mail" title={m.address} note={m.people.length ? `${m.description}: ${plural(m.people.length, "person reads", "people read")} it, ${sends ? `${sends} ${sends === 1 ? "sends" : "send"} as it` : "nobody sends as it"}` : `${m.description}: nobody reads it yet`}>
            {#snippet trail()}<button class="b" onclick={() => openShared(m.name)}>Open</button>{/snippet}
          </Row>
        {:else}
          <Row icon="plus" title="One address for several people" note="Make one, or turn the mailbox of an account such as contact into one.">
            {#snippet trail()}<button class="b" onclick={() => (newShared = { open: true, name: "", description: "" })}>Make one</button>{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if server && del}
      <Section icon="net" title="Delivery" statement={del.tone === "ok" ? "Receivers trust your mail" : del.statement} caption={server.health ? `Checked ${ago(server.health.checked)}, and again each day. When this changes, the admins get a mail.` : "The daily check has not looked yet; it does within the hour."} need={del.tone === "warn"}>
        {#snippet link()}<button class="lk" onclick={() => (recordsOpen = true)}>Records ›</button>{/snippet}
        {#each delRows as r (r.key)}
          <Row icon={r.icon} title={r.title} note={r.note}>
            {#snippet trail()}
              {#if r.links?.length}{#each r.links as l (l.href)}<a class="lk" href={l.href} target="_blank" rel="noreferrer">{l.label} ›</a>{/each}
              {:else if r.tone === "ok"}<Ok text="fine" />
              {:else if r.tone === "warn" && ask.can}<button class="lk" onclick={() => ask.open(`${r.note} Fix this with me: `, "Mail")}>Fix with me</button>{/if}
            {/snippet}
          </Row>
        {/each}
        {#each ports as p (p.port)}
          <Row icon="lan" title="Port {p.port} is closed from outside" note={p.for}>
            {#snippet trail()}<a class="lk" href="/addresses">Addresses ›</a>{/snippet}
          </Row>
        {/each}
        <Tech cells={[...del.rows.filter((r) => !delRows.includes(r)).map((r): [string, string] => [r.title, r.tone === "ok" ? "fine" : r.tone === "warn" ? "needs a look" : "not checked"]), ...server.records.map((r): [string, string] => [`${r.type} ${r.name}`, recordState(r)]), ...(server.health?.blocklists ?? []).map((l): [string, string] => [l.list, l.state === "clear" ? "not listed" : l.state])]} />
      </Section>
    {/if}

    {#if server}
      {@render sending(false)}

      <Section icon="backup" title="Mail backup" statement={backup.v?.error ? "The last backup failed" : backup.v?.at ? `Backed up ${ago(backup.v.at)}` : backup.v ? "Not backed up yet" : "Mail backup"} caption={backup.v?.error ?? (copies.length ? `Every mailbox goes to the backup target each night. ${plural(copies.length, "night is", "nights are")} kept.` : "Each night the mailboxes go to the backup target.")} need={!!backup.v?.error}>
        {#if backup.err}<Failure error={backup.err} onretry={load} />{/if}
        {#if copies.length}
          {@const c = copies[Math.min(night, copies.length - 1)]!}
          <div class="pline0 bk">
            <span class="cap2">Bring back the state of</span>
            <Stepper label="Which night" value={day(c.taken)} down={() => (night = Math.min(copies.length - 1, night + 1))} up={() => (night = Math.max(0, night - 1))} min={night >= copies.length - 1} max={night <= 0} />
            <button class="b" disabled={busy === "restore"} onclick={() => restore(c.name)}>Bring back</button>
          </div>
          {#if said.restore}<p class="said">Asked. It waits for an approval, since mail that came after that night is lost. <a class="lk" href="/changes/{encodeURIComponent(said.restore)}">See the change ›</a></p>{:else}<p class="small">Every mailbox goes back to that night; what came since is lost. It waits for an approval first.</p>{/if}
          {@render failure("restore")}
        {/if}
      </Section>
    {/if}

    {#if latest}<Last text="Latest here: {headline(latest, 'the mailboxes')}, {ago(latest.createdAt)}" label="addresses and mail" />{/if}
  </div>
{/if}

{#snippet sending(wide: boolean)}
  {#if mail}
    {@const m = mail}
    {@const own = !!server && server.domain !== server.cellDomain}
    <Section
      icon="globe"
      title={server ? "Address and sending" : "Sending"}
      statement={server ? `Addresses end in @${server.domain}` : mail.configured ? `Through ${mail.host}` : "No mail server yet"}
      caption={server ? (own ? "Your company's own domain. Invites and warnings go out from it." : "The cell's domain. Your company's own domain can take its place.") : mail.configured ? `From ${mail.from}. Invites and warnings go out this way.` : "Invites come back as links to hand over, and warnings stay in the console."}
      {wide}
    >
      {#if server}
        <Row icon="globe" title={own ? server.domain : "Your own domain"} note={own ? (server.proven ? "proven yours, receivers trust it" : "not proven yet: its DKIM record does not answer") : "check it first; nothing changes until you switch"}>
          {#snippet trail()}<button class="b" onclick={() => ((domainOpen = true), (preview = null), (domainName = own ? server.domain : ""))}>{own ? "Change" : "Set up"}</button>{/snippet}
        </Row>
        {#if said.domain}<p class="said">{said.domain}</p>{/if}
      {/if}
      <Row icon="out" title={mail.own ? "Sent by the cell's own server" : mail.configured ? `Sent through ${mail.host}` : "Nothing is sent yet"} note={mail.own ? "straight to each receiver" : mail.configured ? `from ${mail.from}` : "add a mail server to send invites"}>
        {#snippet trail()}
          {#if server && !m.own}<button class="b p" disabled={busy === "relay"} onclick={useOwn}>Use the cell's own</button>{/if}
          <button class="b" onclick={openRelay}>{m.configured && !m.own ? "Change" : "Another server"}</button>
        {/snippet}
      </Row>
      {#if said.relay}<p class="said">{said.relay}</p>{/if}
      {#if server && !mail.own}<p class="small">The cell first checks that it reaches outside mail servers on port 25, which many hosting providers block until asked. If that fails, nothing changes.</p>{/if}
      {#if !server && mail.configured}<p class="small">How much mail goes out or comes back, {mail.host} knows: the cell counts that only on a mail server of its own.</p>{/if}
      {#if !relayOpen}{@render failure("relay")}{/if}
      {#if mail.configured}
        <Tech cells={[["Sender", mail.from ?? "-"], ...(server ? [["Server name", server.host] as [string, string]] : []), ...(!mail.own && mail.host ? [["Server", `${mail.host}, port ${mail.port}`] as [string, string], ["Encryption", mail.tls ? "TLS" : "STARTTLS"] as [string, string], ["Login", mail.username ?? "none"] as [string, string]] : [])]} />
      {/if}
    </Section>
  {/if}
{/snippet}

{#if box}
  {@const k = `p/${box.name}`}
  <Sheet title={box.address} icon="mail" onclose={() => (boxOpen = "")}>
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">{box.description || box.name}</span>
        <span class="ap-z"><span class="zs {box.person === 'active' ? '' : 'off'}"><i></i>{box.person === "active" ? "In use" : box.person === "locked" ? "Locked" : "Person gone"}</span><span>{bytes(box.used)} of mail, since {day(box.created)}</span></span>
      </div>
    </div>
    {#if box.person !== "active"}<p class="sh-p">{box.person === "locked" ? "The person is locked: no mail password until an admin unlocks them." : "The person is gone; their mail stays until you remove the mailbox."}</p>{/if}
    {#if box.apps.length}<div class="pcard"><Row icon="apps" title="Apps that open it" note="{box.apps.map((a) => a.title).join(', ')}, as the person, with no mail password" /></div>{/if}
    <h3 class="sh-h">Mail passwords</h3>
    <div class="pcard">
      {#each box.passwords as p (p.id)}
        <Row icon="key" title={p.description} note="made {day(p.created)}">
          {#snippet trail()}<button class="b" disabled={busy === k} onclick={() => removePassword(box.name, p.id)}>End it</button>{/snippet}
        </Row>
      {:else}
        <Row icon="key" title="None yet" note="A phone or a mail program needs one to sign in." />
      {/each}
    </div>
    {#if secret}
      <div class="secret"><code>{secret.value}</code><button class="b" onclick={() => secret && copy(secret.value)}><Icon name="copy" size={14} />{copied ? "Copied" : "Copy"}</button></div>
      <p class="sh-p">Shown only now. Enter it in the mail app with {box.address} as the user.</p>
    {/if}
    {#if box.person === "active"}
      <form class="frm addpw" onsubmit={(e) => (e.preventDefault(), passwordFor.trim() && addPassword(box.name))}>
        <input bind:value={passwordFor} placeholder="Where it is used, such as Phone" aria-label="Where the mail password is used" maxlength="100" />
        <button class="b p" disabled={!passwordFor.trim() || busy === k}>Make one</button>
      </form>
    {/if}
    {@render failure(k)}
    {@render failure("copy")}
    <h3 class="sh-h">Share</h3>
    {#if sharing}
      <div class="cfm"><span>Its {bytes(box.used)} of mail and every folder stay, and mail to {box.address} keeps arriving. Nobody signs in as {box.name} any more: its mail passwords end. Then you choose who reads it.</span><button class="b p" disabled={busy === `b/${box.name}`} onclick={() => shareBox(box.name)}>Turn it into a shared mailbox</button><button class="b" onclick={() => (sharing = false)}>Keep it</button></div>
    {:else}
      <p class="sh-p">For an address several people answer, such as contact@, or the mail of someone who left.</p>
      <div class="ap-a"><button class="b" onclick={() => ((sharing = true), (removing = false))}>Turn into a shared mailbox</button></div>
    {/if}
    <h3 class="sh-h">Remove</h3>
    {#if removing}
      <div class="cfm"><span>{bytes(box.used)} of mail goes with it, for good. Mail to {box.address} bounces after.</span><button class="b p" disabled={busy === `b/${box.name}`} onclick={() => removeBox(box.name, box.address)}>Remove</button><button class="b" onclick={() => (removing = false)}>Keep it</button></div>
    {:else}
      <div class="ap-a"><button class="b" onclick={() => ((removing = true), (sharing = false))}>Remove the mailbox</button></div>
    {/if}
    {@render failure(`b/${box.name}`)}
  </Sheet>
{/if}

{#if shared}
  {@const k = `sh/${shared.name}`}
  {@const sm = shared}
  <Sheet title={sm.address} icon="mail" onclose={() => (sharedOpen = "")}>
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">{sm.description}</span>
        <span class="ap-z"><span class="zs {readers.length ? '' : 'off'}"><i></i>{readers.length ? "Shared" : "Nobody reads it"}</span><span>{bytes(sm.used)} of mail, since {day(sm.created)}</span></span>
      </div>
    </div>
    <h3 class="sh-h">Who reads it</h3>
    <div class="pcard">
      {#each readers as p (p.username)}
        <Row title={p.name || p.username} note={PERSON_STATE[p.state] ?? p.state}>
          {#snippet lead()}<span class="fa">{initials(p.name || p.username)}</span>{/snippet}
          {#snippet trail()}<button class="b" disabled={busy === k} onclick={() => takeAway(sm.name, p.username)}>Take away</button>{/snippet}
        </Row>
      {:else}
        <Row icon="team" title="Nobody yet" note="Mail to it arrives and waits. Add the people who answer it." />
      {/each}
    </div>
    {#if canRead.length}
      <form class="frm addpw" onsubmit={(e) => (e.preventDefault(), reader && setPerson(sm.name, reader, readerSends))}>
        <select bind:value={reader} aria-label="Who reads it">
          <option value="" disabled>Pick a person</option>
          {#each canRead as m (m.name)}<option value={m.name}>{m.description || m.name}</option>{/each}
        </select>
        <label class="tick"><input type="checkbox" bind:checked={readerSends} />Also sends as it</label>
        <button class="b p" disabled={!reader || busy === k}>Add</button>
      </form>
    {:else if !readers.length}
      <p class="sh-p">People read it with the login of their own mailbox here. Give someone a mailbox first.</p>
    {/if}
    <h3 class="sh-h">Who sends as it</h3>
    <div class="pcard">
      {#each sendsAs as p (p.username)}
        <Row title={p.name || p.username} note="sends as {sm.address}">
          {#snippet lead()}<span class="fa">{initials(p.name || p.username)}</span>{/snippet}
          {#snippet trail()}<button class="b" disabled={busy === k} onclick={() => setPerson(sm.name, p.username, false)}>Only reads</button>{/snippet}
        </Row>
      {:else}
        <Row icon="out" title="Nobody" note="The mail server refuses mail from {sm.address} until someone may." />
      {/each}
    </div>
    {#if notSending.length}
      <form class="frm addpw" onsubmit={(e) => (e.preventDefault(), sender && setPerson(sm.name, sender, true))}>
        <select bind:value={sender} aria-label="Who sends as it">
          <option value="" disabled>Pick a reader</option>
          {#each notSending as p (p.username)}<option value={p.username}>{p.name || p.username}</option>{/each}
        </select>
        <button class="b p" disabled={!sender || busy === k}>Let them send</button>
      </form>
    {/if}
    {@render failure(k)}
    <h3 class="sh-h">How they open it</h3>
    <p class="sh-p">In their own mail app, signed in as themselves: it shows under Shared Folders, {sm.address}. To answer as {sm.address}, they add it as a sender address in the app. Apps of the cell that read their mail see it too.</p>
    {#if boxes.v}<Tech cells={[["Folder (IMAP)", `Shared Folders/${sm.address}/INBOX`], ["Sending (SMTP)", `${boxes.v.host}, port ${boxes.v.smtpPort}, their own login`], ["Sender", sm.address]]} />{/if}
    <h3 class="sh-h">Remove</h3>
    {#if removingShared}
      <div class="cfm"><span>{bytes(sm.used)} of mail goes with it, for good, and nobody reads it any more. Mail to {sm.address} bounces after.</span><button class="b p" disabled={busy === k} onclick={() => removeShared(sm.name, sm.address)}>Remove</button><button class="b" onclick={() => (removingShared = false)}>Keep it</button></div>
    {:else}
      <div class="ap-a"><button class="b" onclick={() => (removingShared = true)}>Remove the shared mailbox</button></div>
    {/if}
  </Sheet>
{/if}

{#if newShared.open && server}
  <Sheet title="New shared mailbox" icon="mail" onclose={() => (newShared.open = false)}>
    <p class="sh-p">An address several people read and answer, each with their own login. To share the mailbox of an account that exists, such as contact, open its mailbox above instead: its mail moves along.</p>
    <form class="frm" onsubmit={(e) => (e.preventDefault(), createShared())}>
      <div class="two">
        <label>Address<input bind:value={newShared.name} required placeholder="contact" autocomplete="off" maxlength="64" /><small>@{server.domain}</small></label>
        <label>Called<input bind:value={newShared.description} required placeholder="Contact" autocomplete="off" maxlength="100" /></label>
      </div>
      <div class="acts"><button class="b p" disabled={!newShared.name.trim() || !newShared.description.trim() || busy === "newShared"}>Make it</button></div>
    </form>
    {@render failure("newShared")}
  </Sheet>
{/if}

{#if addOpen}
  <Sheet title="New mailboxes" icon="team" onclose={() => (addOpen = false)}>
    <p class="sh-p">Mail to the person's address lands in their mailbox from then on. They read it in the mail app of their choice, with a mail password you make for them.</p>
    <div class="pcard">
      {#each without as u (u.username)}
        {@const k = `b/${u.username}`}
        <Row title={u.name || u.username} note="{u.username}@{boxes.v?.domain ?? server?.domain}">
          {#snippet lead()}<span class="fa">{initials(u.name || u.username)}</span>{/snippet}
          {#snippet trail()}<button class="b p" disabled={busy === k} onclick={() => addBox(u.username)}>Add one</button>{/snippet}
        </Row>
        {@render failure(k)}
      {:else}
        <Row icon="check" title="Everyone has one" note="Close this, or open a mailbox for its passwords." />
      {/each}
      {#each added as a (a)}<Row icon="check" title={a} note="ready">{#snippet trail()}<Ok text="added" />{/snippet}</Row>{/each}
    </div>
  </Sheet>
{/if}

{#if recordsOpen && server}
  <Sheet title="Mail records" icon="net" onclose={() => (recordsOpen = false)} wide>
    <p class="sh-p">What receivers check before they take mail from {server.domain}, and MX, which brings mail for the domain here. Each shows set once DNS answers with it.</p>
    <div class="pcard">
      {#each server.records as r (r.type + r.name)}
        <Row icon={r.set ? "check" : r.unknown ? "info" : "warn"} title="{r.type} {r.name}" note={r.value}>
          {#snippet trail()}{#if r.set}<Ok text="set" />{:else}<span class="zs {r.unknown ? 'off' : 'warn'}"><i></i>{recordState(r)}</span>{/if}{/snippet}
        </Row>
      {/each}
    </div>
  </Sheet>
{/if}

{#if domainOpen && server}
  <Sheet title="Mail domain" icon="globe" onclose={() => (domainOpen = false)} wide>
    <p class="sh-p">Mailboxes and the cell's sender are on @{server.domain}. The server keeps its name {server.host}.</p>
    <form class="frm addpw" onsubmit={(e) => (e.preventDefault(), domainName.trim() && check())}>
      <input bind:value={domainName} placeholder="Your domain, such as example.com" aria-label="Domain" autocomplete="off" />
      <button class="b p" disabled={!domainName.trim() || busy === "domain"}>Check</button>
      {#if server.domain !== server.cellDomain}<button type="button" class="b" disabled={busy === "domain"} onclick={() => switchTo("")}>Back to {server.cellDomain}</button>{/if}
    </form>
    {@render failure("domain")}
    {#if preview}
      {@const p = preview}
      <h3 class="sh-h">{p.domain}</h3>
      <div class="pcard">
        <Row icon={p.proven ? "check" : "key"} title={p.proven ? "Proven yours" : "Not proven yet"} note={p.proven ? "DNS answers with its DKIM key, so receivers trust mail from it" : "add its DKIM record below first: it proves the domain is yours"} />
        <Row icon={missingRecords ? "warn" : "check"} title={missingRecords ? `${missingRecords} of ${p.records.length} records missing` : "Every record answers"} note={missingRecords ? "If it has an SPF record already, add the address to it instead of a second one. Set MX last: until then mail still goes to its current provider." : "mail from and to the domain runs through the cell"} />
        {#if p.taken?.length}<Row icon="warn" title="Mail would land in the wrong mailbox" note="for {p.taken.join(', ')}: give them another address or their own mailbox first" />{/if}
        {#if p.missing?.length}<Row icon="team" title="No mailbox here yet" note="for {p.missing.join(', ')}: once the cell takes the domain, the mail it sends them bounces" />{/if}
      </div>
      <h3 class="sh-h">Its records</h3>
      <div class="pcard">
        {#each p.records as r (r.type + r.name)}
          <Row icon={r.set ? "check" : r.unknown ? "info" : "warn"} title="{r.type} {r.name}" note={r.value}>
            {#snippet trail()}{#if r.set}<Ok text="set" />{:else}<span class="zs {r.unknown ? 'off' : 'warn'}"><i></i>{recordState(r)}</span>{/if}{/snippet}
          </Row>
        {/each}
      </div>
      {#if p.domain !== server.domain}
        <p class="sh-p">Switching moves every mailbox and the cell's sender to @{p.domain}. Mail apps then sign in with the new address, and mail to @{server.domain} is no longer taken.</p>
        <div class="ap-a"><button class="b p" disabled={busy === "domain" || !p.proven || !!p.taken?.length} onclick={() => switchTo(p.domain)}>Switch to {p.domain}</button></div>
      {/if}
    {/if}
  </Sheet>
{/if}

{#if relayOpen && mail}
  <Sheet title="Send through another server" icon="out" onclose={() => (relayOpen = false)}>
    <p class="sh-p">The login of a mail server, such as your mail provider's. The cell checks it first: it connects, signs in and has the sender accepted, without sending a mail. Only then does anything change.</p>
    <form class="frm" onsubmit={(e) => (e.preventDefault(), saveRelay())}>
      <div class="two">
        <label>Server<input bind:value={relay.host} required placeholder="smtp.example.com" autocomplete="off" /></label>
        <label>Port<input bind:value={relay.port} inputmode="numeric" placeholder={relay.tls ? "465" : "587"} autocomplete="off" /></label>
      </div>
      <div class="two">
        <label>Login<input bind:value={relay.username} autocomplete="off" /></label>
        <label>Password<input type="password" bind:value={relay.password} autocomplete="new-password" placeholder={relay.username ? "empty: keep the one set before" : ""} /></label>
      </div>
      <label>Sender<input type="email" bind:value={relay.from} required placeholder="it@example.com" autocomplete="off" /></label>
      <label class="tick"><input type="checkbox" bind:checked={relay.tls} />TLS from the start (port 465)</label>
      <div class="acts"><button class="b p" disabled={busy === "relay" || !relay.host.trim() || !relay.from.trim()}>{busy === "relay" ? "Checking …" : "Check and save"}</button></div>
    </form>
    {@render failure("relay")}
    {#if mail.ownServer}<p class="sh-p fine">A server of yours replaces the cell's own one for invites and warnings. The mailboxes stay.</p>{/if}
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
  .nact {
    padding: 0 0 4px 44px;
    font-size: var(--t-sm);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .small {
    margin: 8px 0 0;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--surface);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .mtop {
    align-items: center;
  }
  .st-top > div {
    min-width: 0;
  }
  .bk {
    margin-top: var(--s2);
  }
  .addpw {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .addpw :is(input:not([type="checkbox"]), select) {
    flex: 1 1 200px;
    width: auto;
  }
  .fine {
    margin-top: var(--s3);
  }
  @container sheet (max-width: 750px) {
    .nact {
      padding-left: 0;
    }
  }
</style>
