<script lang="ts">
  // Mail (E-552): is mail arriving, and where did a missing one go. What
  // went out today, how receivers see the cell's mail, the mailboxes, mail
  // held for a look, the mail domain, the nightly backup and how the cell
  // sends. A sender held as a spammer waits for the admin at the top. The
  // counts per day (E-566) are the cell's own mail server's: in, out, back
  // and into Junk, never a mail's content.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes, headline } from "../../lib/change";
  import { delivery, initials, senderDays } from "../../lib/mailview";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import MailRecords from "../../lib/ui/MailRecords.svelte";
  import MailStates from "../../lib/ui/MailStates.svelte";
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
  import MailBars from "../../ds/viz/MailBars.svelte";
  import MailDays from "../../ds/viz/MailDays.svelte";
  import MailFlow from "../../ds/viz/MailFlow.svelte";
  import type { PageProps } from "../page";

  type S = components["schemas"];
  type Part<T> = { v?: T; err?: unknown };

  let { onnavigate }: PageProps = $props();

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

  const head = $derived.by(() => {
    if (!mail) return null;
    const n = boxList.length;
    if (held.length)
      return { title: held.length === 1 ? "A sender waits for you." : `${held.length} senders wait for you.`, sub: "Their mail looked like spam, so I hold it. Nothing is lost until you decide.", dot: "bad" as const };
    if (!mail.configured && !server) return { title: "No mail goes out yet.", sub: "Invites come back as links to hand over, and warnings stay in the console.", dot: "warn" as const };
    if (!server) return { title: "Mail goes out.", sub: `Through ${mail.host}. Invites and warnings reach people by mail.`, dot: "" as const };
    if (!mail.own) return { title: "Your mail server is almost ready.", sub: "It sends once its records are set and you switch to it below.", dot: "warn" as const };
    if (del?.tone === "warn") return { title: "Mail needs a look.", sub: `${del.statement}. The rows below say what and how to fix it.`, dot: "warn" as const };
    const checked = server.health ? ` Checked ${ago(server.health.checked)}.` : "";
    return { title: mx ? "Mail arrives." : "Mail goes out.", sub: `${plural(n, "mailbox", "mailboxes")} on @${server.domain}.${checked}`, dot: "" as const };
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
    passwordFor = "";
    secret = null;
    removing = false;
  }
  let boxNote = $state("");
  const addBox = (name: string) =>
    act(`b/${name}`, async () => {
      const m = must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } }));
      boxNote = `${m.address} is ready: mail to it lands there now. Make a mail password for each phone or mail program.`;
      openBox(name);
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
        <Row icon="mail" title={h.address} note="{h.why ? h.why.replace(/\.?$/, '. ') : ''}Held {ago(h.at)}{h.by ? ` by ${h.by}` : ''}.">
          {#snippet trail()}
            {#if !said[k]}
              <button class="b p" disabled={busy === k} onclick={() => release(h.address)}>Let it send</button>
              <button class="b" disabled={busy === k} onclick={() => (locking = locking === h.address ? "" : h.address)}>Lock the mailbox</button>
            {/if}
          {/snippet}
        </Row>
        {#if h.evidence?.length && !said[k]}<ul class="ev">{#each h.evidence as e, i (i)}<li>{e}</li>{/each}</ul>{/if}
        {#if locking === h.address}
          <div class="confirm">
            <span>Locking stops the person signing in, ends their mail passwords and deletes the waiting mail without a bounce. Mail to them still arrives.</span>
            <button class="b p" disabled={busy === k} onclick={() => lock(h.address)}>Lock</button>
            <button class="b" onclick={() => (locking = "")}>Cancel</button>
          </div>
        {/if}
        {#if ask.can && !said[k]}<button class="lk ask" onclick={() => ask.open(`About the held sender ${h.address}: `, "Mail")}>Ask first</button>{/if}
        {@render failure(k)}
      {/each}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="mail" /><span>{server ? "Today" : "How mail goes out"}</span></span></div>
  <div class="dwrap">
    {#if server}
      <section class="dsec st-top">
        <div>
          {#if senders.err}
            <Failure error={senders.err} onretry={load} />
          {:else if senders.v}
            {@const s = senders.v}
            <div class="ds-b first">
              <b>{!out.sent ? "No mail went out today" : !out.bounced ? "None came back today" : `${out.bounced} of ${out.sent} came back today`}</b>
              <span>{s.hour || s.day ? `Each sender may send ${s.hour ? `${s.hour} an hour` : ""}${s.hour && s.day ? " and " : ""}${s.day ? `${s.day} a day` : ""}; past that, mail waits and goes later.` : "Senders have no limit."}{s.hold ? " One who sends like a spammer is held for you." : ""}</span>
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
          {#if today.length}
            {@const top = Math.max(1, ...today.map((t) => Math.max(t.sent, t.usual)))}
            <MailBars
              label="Who sent the most today"
              cap="Who sent the most today; the line is their usual day"
              rows={today.slice(0, 6).map((t) => ({ key: t.address, icon: "mail" as const, label: t.address, pct: (t.sent / top) * 100, usual: (t.usual / top) * 100, num: String(t.sent) }))}
              onopen={ask.can ? (a) => ask.open(`About ${a}, which sent ${today.find((t) => t.address === a)?.sent ?? 0} mails today: `, "Mail") : undefined}
            />
          {:else if senders.v}
            <p class="small">Nobody sent mail today.</p>
          {/if}
        </div>
      </section>
    {:else}
      {@render sending()}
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

    {#if server && del}
      <Section icon="net" title="Delivery" statement={del.statement} caption={server.health ? `Checked ${ago(server.health.checked)}, again each day. Admins get a mail when this changes.` : "The daily check has not looked yet; it does within the hour."} need={del.tone === "warn"}>
        {#snippet link()}<button class="lk" onclick={() => (recordsOpen = true)}>Records ›</button>{/snippet}
        {#each del.rows as r (r.key)}
          <Row icon={r.icon} title={r.title} note={r.note}>
            {#snippet trail()}
              {#if r.links?.length}{#each r.links as l (l.href)}<a class="lk" href={l.href} target="_blank" rel="noreferrer">{l.label} ›</a>{/each}
              {:else if r.tone === "ok"}<Ok text="fine" />
              {:else if r.tone === "warn" && ask.can}<button class="lk" onclick={() => ask.open(`${r.note} Fix this with me: `, "Mail")}>Fix with me</button>{/if}
            {/snippet}
          </Row>
        {/each}
        {#each ports as p (p.port)}
          <Row icon="lan" title="Port {p.port}, {p.for}" note="{p.says}{p.next ? ` ${p.next}` : ''}">
            {#snippet trail()}<a class="lk" href="/addresses">Addresses ›</a>{/snippet}
          </Row>
        {/each}
        <Tech cells={[...server.records.map((r): [string, string] => [`${r.type} ${r.name}`, r.unknown ? "not checked" : r.set ? "set" : "missing"]), ...(server.health?.blocklists ?? []).map((l): [string, string] => [`${l.list} (${l.of})`, l.state])]} />
      </Section>
    {/if}

    {#if server}
      <Section icon="team" title="Mailboxes" statement={!boxes.v ? "Mailboxes" : without.length ? `${plural(without.length, "person has", "people have")} no mailbox yet` : "Everyone has one"} caption={boxes.v ? `Mail apps sign in at ${boxes.v.host} with the address and a mail password: IMAP on port ${boxes.v.imapPort}, SMTP on ${boxes.v.smtpPort}. Open one for its passwords.` : ""}>
        {#snippet link()}<a class="lk" href="/team">Team ›</a>{/snippet}
        {#if boxes.err}<Failure error={boxes.err} onretry={load} />{/if}
        {#if boxNote}<p class="said">{boxNote}</p>{/if}
        {#if boxList.length}
          {@const top = Math.max(1, ...boxList.map((m) => m.used))}
          <MailBars
            label="Mailboxes by size"
            rows={[...boxList].sort((x, y) => y.used - x.used).map((m) => ({ key: m.name, face: initials(m.description || m.name), label: (m.description || m.name).split(" ")[0] ?? m.name, pct: (m.used / top) * 100, num: bytes(m.used), off: m.person !== "active" }))}
            onopen={openBox}
          />
        {:else if boxes.v}<p class="small">No mailbox yet. Add one for a person, and mail to their address lands there.</p>{/if}
        {#each without as u (u.username)}
          {@const k = `b/${u.username}`}
          <Row title={u.name || u.username} note="No mailbox yet">
            {#snippet lead()}<span class="fa">{initials(u.name || u.username)}</span>{/snippet}
            {#snippet trail()}<button class="b" disabled={busy === k} onclick={() => addBox(u.username)}>Add one</button>{/snippet}
          </Row>
          {@render failure(k)}
        {/each}
        {#if boxes.v}
          {@const a = boxes.v.adminMail}
          <Row icon="team" title="postmaster@ and abuse@" note={a.postmaster.length && a.abuse.length ? `Reports from other mail servers reach ${plural(new Set([...a.postmaster, ...a.abuse]).size, "admin")}.` : "Reports from other mail servers reach nobody and are refused. Give an admin a mailbox here."}>
            {#snippet trail()}{#if a.postmaster.length && a.abuse.length}<Ok text="fine" />{/if}{/snippet}
          </Row>
        {/if}
      </Section>
    {/if}

    {#if quarantine.err}
      <Section icon="shield" title="Held mail" statement="I could not read the held mail"><Failure error={quarantine.err} onretry={load} /></Section>
    {:else if heldMail.length || quarantine.v?.scanner.mail}
      <Section icon="shield" title="Held mail" statement={heldMail.length ? `${plural(heldMail.length, "mail waits", "mails wait")} for a look` : "Nothing waits for a look"} caption="Mail that carries malware stays here and never reaches the mailbox. You decide what happens to it." need={heldMail.length > 0}>
        {#each heldMail as f (f.id)}
          <Row icon="mail" title={f.subject || "(no subject)"} note="From {f.from ?? 'unknown'} to {(f.to ?? []).join(', ')} · {f.files.map((x) => x.threat).join(', ')}" href="/malware">
            {#snippet trail()}<time>{ago(f.at)}</time>{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if server && senders.v}
      <Section
        icon="sec"
        title="Spam"
        statement={out.spam === undefined ? "Spam is not counted yet" : out.spam ? `${plural(out.spam, "mail")} went to Junk today` : "No spam came today"}
        caption="The spam filter puts what looks like advertising or fraud into the person's Junk folder, where they still find it. I count it and never read it."
      >
        {#if counted.length}
          <Row icon="mail" title={counted.length < days.length ? `Since ${utcDay(counted[0]!.day)}` : `In the last ${days.length} days`} note={in14 ? `${plural(spam14, "mail")} of ${in14} that came in went to Junk.` : "No mail came in."}>
            {#snippet trail()}{#if ask.can}<button class="lk" onclick={() => ask.open("A mail went to Junk or did not arrive: ", "Mail")}>A mail is missing?</button>{/if}{/snippet}
          </Row>
        {:else}
          <p class="small">From today on, the cell counts what comes in and what the spam filter holds back.</p>
        {/if}
      </Section>
    {/if}

    {#if server}
      {@const own = server.domain !== server.cellDomain}
      <Section icon="globe" title="Mail domain" statement="Addresses end in @{server.domain}" caption={own ? "Your company's own domain." : "The cell's domain. Your company's own domain can take its place."}>
        <Row icon="globe" title={own ? server.domain : "Your own domain"} note={own ? (server.proven ? "Proven yours: receivers trust mail from it." : "Not proven yet: its DKIM record does not answer.") : "Check it first; nothing changes until you switch."}>
          {#snippet trail()}<button class="b" onclick={() => ((domainOpen = true), (preview = null), (domainName = own ? server.domain : ""))}>{own ? "Change" : "Set up"}</button>{/snippet}
        </Row>
        {#if said.domain}<p class="said">{said.domain}</p>{/if}
      </Section>

      <Section icon="backup" title="Mail backup" statement={backup.v?.error ? "The last backup failed" : backup.v?.at ? `Backed up ${ago(backup.v.at)}` : backup.v ? "Not backed up yet" : "Mail backup"} caption={backup.v?.error ?? (copies.length ? `The backup target holds ${plural(copies.length, "copy", "copies")} of every mailbox, taken each night.` : "Each night the mailboxes go to the backup target.")} need={!!backup.v?.error}>
        {#if backup.err}<Failure error={backup.err} onretry={load} />{/if}
        {#if copies.length}
          {@const c = copies[Math.min(night, copies.length - 1)]!}
          <div class="pline0">
            <span class="cap2">Bring back the state of</span>
            <Stepper label="Which copy" value={day(c.taken)} down={() => (night = Math.min(copies.length - 1, night + 1))} up={() => (night = Math.max(0, night - 1))} min={night >= copies.length - 1} max={night <= 0} />
            <button class="b" disabled={busy === "restore"} onclick={() => restore(c.name)}>Bring back</button>
          </div>
          {#if said.restore}<p class="said">Asked. It waits for an approval, since mail that came after that copy is lost. <a class="lk" href="/changes/{encodeURIComponent(said.restore)}">See the change ›</a></p>{:else}<p class="small">Every mailbox goes back to that night; what came since is lost. It waits for an approval first.</p>{/if}
          {@render failure("restore")}
        {/if}
      </Section>

      {@render sending()}
    {/if}

    {#if latest}<Last text="Latest here: {headline(latest, 'the mailboxes')}, {ago(latest.createdAt)}" label="addresses and mail" />{/if}
  </div>
{/if}

{#snippet sending()}
  {#if mail}
    <Section icon="out" title="Sending" statement={mail.own ? "Through the cell's own server" : mail.configured ? `Through ${mail.host}` : "No mail server yet"} caption={mail.own ? `From ${mail.from}, straight to each receiver. Invites and warnings go out this way.` : mail.configured ? `From ${mail.from}, ${mail.tls ? "TLS" : "STARTTLS"} on port ${mail.port}${mail.username ? `, signed in as ${mail.username}` : ""}.` : "Invites come back as links to hand over, and warnings stay in the console."} wide={!server}>
      <div class="pact">
        {#if server && !mail.own}<button class="b p" disabled={busy === "relay"} onclick={useOwn}>Use the cell's own server</button>{/if}
        <button class="b" onclick={openRelay}>{mail.configured && !mail.own ? "Change the server" : "Use another server"}</button>
      </div>
      {#if said.relay}<p class="said">{said.relay}</p>{/if}
      {#if server && !mail.own}<p class="small">The cell first checks that it reaches an outside mail server on port 25, which many hosting providers block until asked. If that fails, nothing changes.</p>{/if}
      {#if !server && mail.configured}<p class="small">How much mail goes out, comes back or is held as spam, {mail.host} knows: the cell counts that only on a mail server of its own.</p>{/if}
      {#if !relayOpen}{@render failure("relay")}{/if}
    </Section>
  {/if}
{/snippet}

{#if box}
  {@const k = `p/${box.name}`}
  <Sheet title={box.address} icon="mail" onclose={() => (boxOpen = "")}>
    <p class="says">{box.description || box.name} · {bytes(box.used)} of mail · since {day(box.created)}.{box.person === "locked" ? " The person is locked: no mail password until an admin unlocks them." : box.person === "removed" ? " The person is gone; their mail stays until you remove the mailbox." : ""}</p>
    {#if box.apps.length}<Row icon="apps" title="Apps that open it" note="{box.apps.map((a) => a.title).join(', ')}, as the person, with no mail password." />{/if}
    <h3 class="sec">Mail passwords</h3>
    {#each box.passwords as p (p.id)}
      <Row icon="key" title={p.description} note="Made {day(p.created)}">
        {#snippet trail()}<button class="b" disabled={busy === k} onclick={() => removePassword(box.name, p.id)}>End it</button>{/snippet}
      </Row>
    {:else}
      <p class="small">None yet. A phone or a mail program needs one to sign in.</p>
    {/each}
    {#if secret}
      <div class="secret"><code>{secret.value}</code><button class="b" onclick={() => secret && copy(secret.value)}><Icon name="copy" size={14} />{copied ? "Copied" : "Copy"}</button></div>
      <p class="small">Shown only now. Enter it in the mail app with {box.address} as the user.</p>
    {/if}
    {#if box.person === "active"}
      <form class="add" onsubmit={(e) => (e.preventDefault(), passwordFor.trim() && addPassword(box.name))}>
        <input bind:value={passwordFor} placeholder="Where it is used, such as Phone" aria-label="Where the mail password is used" maxlength="100" />
        <button class="b p" disabled={!passwordFor.trim() || busy === k}>Make one</button>
      </form>
    {/if}
    {@render failure(k)}
    {@render failure("copy")}
    <h3 class="sec">Remove</h3>
    {#if removing}
      <div class="confirm"><span>{bytes(box.used)} of mail goes with it, for good. Mail to {box.address} bounces after.</span><button class="b p" disabled={busy === `b/${box.name}`} onclick={() => removeBox(box.name, box.address)}>Remove</button><button class="b" onclick={() => (removing = false)}>Keep it</button></div>
    {:else}
      <button class="b" onclick={() => (removing = true)}>Remove the mailbox</button>
    {/if}
    {@render failure(`b/${box.name}`)}
  </Sheet>
{/if}


{#if recordsOpen && server}
  <Sheet title="Mail records" icon="net" onclose={() => (recordsOpen = false)} wide>
    <p class="says">The records receivers check before they take mail from {server.domain}, and MX, which brings mail for the domain here. Each shows Set once DNS answers with it.</p>
    <MailRecords records={server.records} />
  </Sheet>
{/if}

{#if domainOpen && server}
  <Sheet title="Mail domain" icon="globe" onclose={() => (domainOpen = false)} wide>
    <p class="says">Mailboxes and the cell's sender are on @{server.domain}. The server keeps its name {server.host}.</p>
    <form class="add" onsubmit={(e) => (e.preventDefault(), domainName.trim() && check())}>
      <input bind:value={domainName} placeholder="Your domain, such as example.com" aria-label="Domain" autocomplete="off" />
      <button class="b p" disabled={!domainName.trim() || busy === "domain"}>Check</button>
      {#if server.domain !== server.cellDomain}<button type="button" class="b" disabled={busy === "domain"} onclick={() => switchTo("")}>Back to {server.cellDomain}</button>{/if}
    </form>
    {@render failure("domain")}
    {#if preview}
      <h3 class="sec">{preview.domain}</h3>
      <div class="legacy-in"><MailStates server={preview} preview /><MailRecords records={preview.records} narrow /></div>
      {#if preview.domain !== server.domain}
        <p class="small">Switching moves every mailbox and the cell's sender to @{preview.domain}. Mail apps then sign in with the new address, and mail to @{server.domain} is no longer taken.</p>
        <div class="pact"><button class="b p" disabled={busy === "domain" || !preview.proven || !!preview.taken?.length} onclick={() => preview && switchTo(preview.domain)}>Switch to {preview.domain}</button></div>
      {/if}
    {/if}
  </Sheet>
{/if}

{#if relayOpen && mail}
  <Sheet title="Send through another server" icon="out" onclose={() => (relayOpen = false)}>
    <p class="says">The login of a mail server, such as your mail provider's. The cell checks it first: it connects, signs in and has the sender accepted, without sending a mail. Only then does anything change.</p>
    <form class="relay" onsubmit={(e) => (e.preventDefault(), saveRelay())}>
      <label>Server<input bind:value={relay.host} required placeholder="smtp.example.com" autocomplete="off" /></label>
      <label>Port<input bind:value={relay.port} inputmode="numeric" placeholder={relay.tls ? "465" : "587"} autocomplete="off" /></label>
      <label>Login<input bind:value={relay.username} autocomplete="off" /></label>
      <label>Password<input type="password" bind:value={relay.password} autocomplete="new-password" placeholder={relay.username ? "empty: keep the one set before" : ""} /></label>
      <label>Sender<input type="email" bind:value={relay.from} required placeholder="it@example.com" autocomplete="off" /></label>
      <label class="tick"><input type="checkbox" bind:checked={relay.tls} />TLS from the start (port 465)</label>
      <div class="pact"><button class="b p" disabled={busy === "relay" || !relay.host.trim() || !relay.from.trim()}>{busy === "relay" ? "Checking …" : "Check and save"}</button></div>
    </form>
    {@render failure("relay")}
    {#if mail.ownServer}<p class="small">A server of yours replaces the cell's own one for invites and warnings. The mailboxes stay.</p>{/if}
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
  .ev {
    margin: 0 0 8px 44px;
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ev li {
    font-family: var(--font-mono);
    overflow-wrap: anywhere;
  }
  .ask {
    margin-left: 44px;
    font-size: var(--t-sm);
    border: 0;
    background: none;
    padding: 0;
    cursor: pointer;
  }
  .confirm {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin: 4px 0 8px 44px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .confirm span {
    flex: 1 1 260px;
  }
  .small {
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .sec {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
  }
  .secret {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: var(--s3);
    padding: 8px 8px 8px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .secret code {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
    font-family: var(--font-mono);
  }
  .add {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin-top: var(--s3);
  }
  .add input,
  .relay input:not([type="checkbox"]) {
    flex: 1 1 200px;
    min-width: 0;
    height: 36px;
    padding: 0 12px;
    border: 1px solid var(--line);
    border-radius: var(--r-md);
    background: var(--surface);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-sm);
  }
  .relay {
    display: grid;
    gap: 12px;
  }
  .relay label {
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .relay .tick {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--ink);
  }
  .legacy-in {
    display: grid;
    gap: 8px;
  }
  .st-top > div {
    min-width: 0;
  }
  @container sheet (max-width: 750px) {
    .ev,
    .ask,
    .confirm {
      margin-left: 0;
    }
  }
</style>
