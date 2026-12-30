<script lang="ts">
  // Mail (E-552, E-577): does mail arrive and go out. Two weeks of it as one
  // picture, with what was caught; who sends and how much they may; the
  // mailboxes as the people they belong to; how other mail servers see the
  // cell; its address; and the nights one can go back to. The counts per
  // day (E-566) are the cell's own mail server's, never a mail's content.
  import { staffOf } from "../../lib/team";
  import { api, applied, must, signedIn } from "../../lib/api/client";
  import { part, type Part } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import { bytes, headline } from "../../lib/change";
  import { Doing } from "../../lib/doing.svelte";
  import { hostLogo } from "../../lib/boundary";
  import { names } from "../../lib/layers";
  import { mark } from "../../lib/logos";
  import { delivery, initials, ownLimits, senderDays, sharedUse, withoutMailbox } from "../../lib/mailview";
  import { settingsOf } from "../../lib/protections";
  import { moveOffer } from "../../lib/switchover";
  import { plainOf, plural } from "../../lib/text";
  import { ago, day, dayIn } from "../../lib/time";
  import { upToDate } from "../../lib/visit.svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import First from "../../ds/page/First.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Fan from "../../ds/viz/Fan.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import Jar from "../../ds/viz/Jar.svelte";
  import MailBars from "../../ds/viz/MailBars.svelte";
  import Letters from "../../ds/viz/Letters.svelte";
  import MailTide from "../../ds/viz/MailTide.svelte";
  import DayMark from "../../ds/viz/DayMark.svelte";
  import { Word } from "../ai/words";
  import type { PageProps } from "../page";
  import Protection from "../security/Protection.svelte";
  import AddBoxes from "./mail/AddBoxes.svelte";
  import Delivery from "./mail/Delivery.svelte";
  import Domain from "./mail/Domain.svelte";
  import Held from "./mail/Held.svelte";
  import Mailbox from "./mail/Mailbox.svelte";
  import NewShared from "./mail/NewShared.svelte";
  import Records from "./mail/Records.svelte";
  import Relay from "./mail/Relay.svelte";
  import RelayForm from "./mail/RelayForm.svelte";
  import Sender from "./mail/Sender.svelte";
  import Shared from "./mail/Shared.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Fence from "../../ds/page/Fence.svelte";
  import { phone } from "../../ds/phone.svelte";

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
  let protection = $state<Part<S["Protection"]>>({});
  let move = $state<Part<S["Switchover"]>>({});

  const admin = signedIn()?.role === "admin";
  let at = $state<S["Setup"]["steps"][number]["found"]>();
  const mine = $derived(users.v?.find((u) => u.username === signedIn()?.username)?.email ?? "");

  async function load(from = api) {
    // What does not wait for the mail server's answer starts with it.
    const early = [part(from.GET("/v0/users").then(must)), part(from.GET("/v0/quarantine").then(must)), part(from.GET("/v0/changes", { params: { query: { app: "cell-mail" } } }).then(must)), part(admin ? from.GET("/v0/switchover").then(must) : undefined)] as const;
    let m: S["Mail"];
    try {
      m = must(await from.GET("/v0/mail"));
      failed = null;
    } catch (e) {
      failed = e;
      return;
    }
    const own = !!m.ownServer, runs = own && !m.ownServer?.asleep;
    const limits = part(own ? from.GET("/v0/protection").then(must) : undefined);
    [boxes, senders, backup, users, quarantine, changes, move] = await Promise.all([
      part(own ? from.GET("/v0/mailboxes").then(must) : undefined),
      part(runs ? from.GET("/v0/mail/senders").then(must) : undefined),
      part(own ? from.GET("/v0/mail/backup").then(must) : undefined),
      ...early,
    ]);
    // The head says what matters most of all of it, so it comes with the rest; only the limits, the slowest, join later.
    mail = m;
    // Nothing goes out yet: where the company's mail is today, so an address and its password are all there is to ask (E-680).
    if (!m.configured && !runs) at = (await part(from.GET("/v0/setup").then(must))).v?.steps.find((s) => s.id === "mail")?.found;
    protection = await limits;
  }

  upToDate(load, { every: 60000 });

  const server = $derived(mail?.ownServer);
  // Nothing uses it yet, so it does not run; the first mailbox starts it (E-797).
  const asleep = $derived(!!server?.asleep);
  const del = $derived(server && !asleep ? delivery(server) : null);
  const held = $derived((senders.v?.held ?? []).flatMap((h) => (h.address ? [{ ...h, address: h.address, why: h.why ?? "" }] : [])));
  const today = $derived(senderDays(senders.v?.today));
  const own = $derived(ownLimits(senders.v));
  // The cell's mail per day, today last; the counts' days are UTC days, named by their UTC date anywhere.
  const days = $derived(senders.v?.days ?? []);
  const out = $derived(days.at(-1) ?? { sent: 0, bounced: 0, received: undefined, spam: undefined });
  const spam14 = $derived(days.reduce((n, d) => n + (d.spam ?? 0), 0));
  const in14 = $derived(days.reduce((n, d) => n + (d.received ?? 0) + (d.spam ?? 0), 0));
  const utcDay = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { timeZone: "UTC", weekday: "short", day: "numeric", month: "short" });
  const mx = $derived(!!server?.records.some((r) => r.type === "MX" && r.set));
  const boxList = $derived(boxes.v?.mailboxes ?? []);
  const sharedList = $derived(boxes.v?.shared ?? []);
  const without = $derived(withoutMailbox(staffOf(users.v ?? []), boxList, sharedList));
  /** The company has its mail at a provider and uses nothing of the mail server here: nothing is missing. */
  const elsewhere = $derived(asleep && !!mail?.configured && !mail.own && !boxList.length && !sharedList.length);
  const heldMail = $derived((quarantine.v?.finds ?? []).filter((f) => f.kind === "mail" && f.state === "held"));
  const ports = $derived((server?.health?.ports?.ports ?? []).filter((p) => p.state !== "open"));
  const latest = $derived((changes.v ?? []).filter((c) => c.app === "cell-mail").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);
  const first = (n: string) => n.split(" ")[0] ?? n;
  const local = (a: string) => a.split("@")[0] ?? a;
  /** Who sends, as people know them: a person's first name, an app's title, the cell itself. */
  const called = (a: string) => {
    const l = local(a), u = users.v?.find((x) => x.username === l);
    return u?.name.split(/\s+/)[0] || (l === "cell" ? "The cell" : (boxList.flatMap((b) => b.apps).find((x) => x.name === l)?.title ?? l.charAt(0).toUpperCase() + l.slice(1)));
  };

  const head = $derived.by(() => {
    if (!mail) return null;
    const n = boxList.length;
    if (held.length) return { title: held.length === 1 ? "A sender waits for you." : `${Word(held.length)} senders wait for you.`, sub: `${held.map((h) => called(h.address)).join(", ")} sent far more than usual, so I stopped it.`, dot: "wait" as const };
    if (server?.pausedSince) return { title: "Mail from outside waits.", sub: "Its senders keep it and try again.", dot: "warn" as const };
    if (!mail.configured && (!server || asleep)) return { title: "I cannot send mail yet.", sub: "Until then you hand over each invite yourself, and warnings stay in here.", dot: "warn" as const };
    if (!server || asleep) return { title: "Mail goes out.", sub: `Through ${mail.host}.`, dot: "" as const };
    if (!mail.own) return { title: "Your mail server is almost ready.", sub: "Its records come first.", dot: "warn" as const };
    if (del?.tone === "warn") return { title: "Mail needs a look.", sub: `${del.statement}.`, dot: "warn" as const };
    return { title: mx ? "Mail arrives and goes out." : "Mail goes out.", sub: `${Word(n)} ${n === 1 ? "mailbox" : "mailboxes"} on @${server.domain}.`, dot: "" as const };
  });
  $effect(() => {
    dots.set("/mail", !mail ? undefined : held.length ? "wait" : head?.dot === "warn" || ports.length || heldMail.length ? "warn" : undefined);
  });

  const doing = new Doing(() => load());
  // The cell stays after all (E-630).
  const takeAgain = () =>
    doing.act("pause", async () => {
      must(await api.DELETE("/v0/mail/pause"));
      return "Mail comes in again. What waited arrives by itself within hours.";
    });
  // One sheet at a time: what it is about, and for which address or name.
  let sheet = $state<{ of: "" | "sender" | "limits" | "box" | "add" | "shared" | "new" | "records" | "domain" | "relay"; id?: string }>({ of: "" });
  const close = () => (sheet = { of: "" });
  const box = $derived(sheet.of === "box" ? boxList.find((m) => m.name === sheet.id) : undefined);
  const shared = $derived(sheet.of === "shared" ? sharedList.find((m) => m.name === sheet.id) : undefined);
  let boxNote = $state("");
  let sendNote = $state("");
  const useOwn = () =>
    doing.act("relay", async () => {
      applied(await api.PUT("/v0/mail", { body: { own: true } }));
      sendNote = "The cell sends through its own mail server now.";
      return sendNote;
    });

  // The nightly backup (E-276): pick a night, propose bringing it back.
  const copies = $derived(backup.v?.copies ?? []);
  // An error beside a copy that went up is about the clean-up only.
  const mailLate = $derived(!!backup.v?.error && backup.v.at !== backup.v.tried);
  let night = $state<string>();
  const copy = $derived(copies.find((c) => c.name === night));
  const restore = (name: string) => doing.act("restore", async () => must(await api.POST("/v0/mail/restore", { body: { copy: name, reason: "restore the mailboxes from the console" } })).name);

  const offers = $derived.by((): (Offer | false)[] => {
    const s = senders.v, over = moveOffer(move.v) ?? false;
    if (!s || !server) return [over];
    const full = today.find((t) => s.day && !own.some((o) => o.address === t.address) && t.sent >= 0.8 * s.day);
    return [
      over,
      !!protection.v && !settingsOf(protection.v).mailHold && {
        key: "hold",
        say: "Nobody stops a mailbox that sends spam.",
        why: "Others then soon refuse all your mail.",
        yes: "Watch for it",
        run: async () => {
          applied(await api.PUT("/v0/protection", { body: { mailHold: true } }));
          await load();
          return {
            said: "I hold a sender who spams, and you decide.",
            undo: async () => {
              applied(await api.PUT("/v0/protection", { body: { mailHold: false } }));
              await load();
            },
          };
        },
      },
      !!full && { key: `limit:${full.address}`, say: `${called(full.address)} has almost used up today's mails.`, why: `The rest waits past ${s.day?.toLocaleString("en")} a day.`, yes: "Give it more", open: () => (sheet = { of: "sender", id: full.address }) },
      mx && without.length > 0 && {
        key: `boxes:${without.map((u) => u.username).join(",")}`,
        say: `${names(without.map((u) => first(u.name || u.username)))} ${without.length === 1 ? "has" : "have"} no mailbox yet.`,
        why: "Mail to them bounces.",
        yes: without.length === 1 ? "Give them one" : `Give them ${without.length} mailboxes`,
        run: async () => {
          const who = without.map((u) => u.username);
          for (const name of who) must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } }));
          await load();
          return {
            said: "Mail to them arrives now.",
            undo: async () => {
              for (const name of who) must(await api.DELETE("/v0/users/{name}/mailbox", { params: { path: { name } } }));
              await load();
            },
          };
        },
      },
    ];
  });
</script>

{#snippet sendersPart()}
  {#if server && senders.v}
    {@const s = senders.v}
    {@const most = Math.max(1, ...today.map((t) => Math.max(t.sent, t.usual)))}
    <Section icon="out" title="Who sends" statement={today.length ? `${called(today[0]!.address)} sent the most today` : "Nobody sent mail today"}>
      {#snippet link()}{#if today.length}<span class="cap2 us"><i></i>usual day</span>{/if}{/snippet}
      {#if today.length}
        <MailBars label="Who sent the most today" rows={today.slice(0, 6).map((t) => ({ key: t.address, face: initials(called(t.address)), label: called(t.address), pct: (t.sent / most) * 100, usual: (t.usual / most) * 100, num: String(t.sent) }))} onopen={(a) => (sheet = { of: "sender", id: a })} />
      {/if}
      {#if own.length}<div class="chips"><span>A limit of its own:</span>{#each own as o (o.address)}<button type="button" onclick={() => (sheet = { of: "sender", id: o.address })}>{called(o.address)} <b>{o.day ? `${o.day.toLocaleString("en")} a day` : `${o.hour.toLocaleString("en")} an hour`}</b></button>{/each}</div>{/if}
      <div class="pline0 end">
        <button class="lk" onclick={() => (sheet = { of: "sender" })}>Another sender ›</button>
        {#if protection.v}<button class="lk" onclick={() => (sheet = { of: "limits" })}>{s.hour || s.day ? `Everyone: ${[s.hour && `${s.hour} an hour`, s.day && `${s.day} a day`].filter(Boolean).join(", ")} ›` : "Nobody has a limit ›"}</button>{/if}
      </div>
    </Section>
  {/if}
{/snippet}
{#snippet spam()}
  {#if quarantine.err}
    <Section icon="sec" title="Spam" statement="I could not read the held mail"><Failure error={quarantine.err} onretry={() => load()} /></Section>
  {:else if (server && !asleep) || heldMail.length}
    <Section icon="sec" title="Spam" statement={heldMail.length ? (heldMail.length === 1 ? "A mail waits for your look" : `${Word(heldMail.length)} mails wait for your look`) : out.spam ? `${plural(out.spam, "mail")} went to Junk today` : out.spam === undefined ? "Nothing waits for a look" : "No spam came today"} need={heldMail.length > 0}>
      {#each heldMail as f (f.id)}
        <Row title={f.subject || "(no subject)"} note="{f.from ?? 'unknown sender'}, {ago(f.at)}" href="/malware/{encodeURIComponent(f.id)}">
          {#snippet lead()}<span class="jar"><Jar seed={f.id} size={40} /></span>{/snippet}
          {#snippet trail()}<span class="lk">Look ›</span>{/snippet}
        </Row>
      {/each}
      {#if in14}
        <div class="lp"><Letters n={in14 - spam14} per={Math.max(1, Math.ceil(in14 / 14))} width={64} /><Letters n={0} gray={spam14} per={Math.max(1, Math.ceil(in14 / 14))} width={64} /></div>
        <p class="sk" aria-hidden="true"><span><b>{(in14 - spam14).toLocaleString("en")}</b> to the inboxes</span><span><b>{spam14.toLocaleString("en")}</b> into Junk</span></p>
      {:else if senders.v}<p class="small">Counted from today on.</p>{/if}
      {#if ask.can}<div class="pline0 end"><button class="lk" onclick={() => ask.open("A mail went to Junk or did not arrive: ", "Mail")}>A mail is missing?</button></div>{/if}
    </Section>
  {/if}
{/snippet}
{#snippet deliveryPart()}
  {#if server}<Delivery {server} onrecords={() => (sheet = { of: "records" })} />{/if}
{/snippet}
{#snippet sendingPart()}
  {@render sending(false)}
{/snippet}
{#snippet backupPart()}
  {#if server && (!asleep || copies.length)}
    <Section icon="backup" title="Mail backup" statement={mailLate ? "The last backup failed" : backup.v?.at ? `Backed up ${ago(backup.v.at)}` : backup.v ? "Not backed up yet" : "Mail backup"} caption={plainOf(backup.v?.error)} need={mailLate}>
      {#if backup.err}<Failure error={backup.err} onretry={() => load()} />{/if}
      {#if copies.length}
        <div class="nights" role="group" aria-label="Nights kept">{#each [...copies].reverse() as c, i (c.name)}<button type="button" class:on={night === c.name} aria-pressed={night === c.name} title={day(c.taken)} aria-label="The night of {dayIn(c.taken)}" onclick={() => ((night = night === c.name ? undefined : c.name), delete doing.said.restore)}><DayMark state="ok" size={20} p={i / Math.max(1, copies.length - 1)} /></button>{/each}</div>
        <div class="nk"><span>{day(copies.at(-1)!.taken)}</span><span>{day(copies[0]!.taken)}</span></div>
        {#if doing.said.restore}<p class="said">An admin has to approve this first. <a class="lk" href="/changes/{encodeURIComponent(doing.said.restore)}">See the change ›</a></p>
        {:else if copy}<div class="cfm"><span>Every mailbox goes back to <b>{dayIn(copy.taken)}</b>; what came since is lost.</span><button class="b" disabled={doing.busy === "restore"} onclick={() => restore(copy.name)}>Restore</button></div>{/if}
        {@render failure("restore")}
      {/if}
    </Section>
  {/if}
{/snippet}

{#snippet failure(key: string)}{#if doing.tried[key]}<div class="tfail"><Failure error={doing.tried[key].error} onretry={doing.tried[key].again} /></div>{/if}{/snippet}

{#if failed && !mail}
  <Unread what="your mail settings" error={failed} onretry={() => load()} />
{:else if !head}
  <Waiting title="Looking at your mail" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} about="Mail" />

  <Front>
    {#snippet side()}
      <Held {held} {called} onchanged={() => load()} onlimit={(id) => (sheet = { of: "sender", id })} />
      {#if server?.pausedSince}
        <Need>
          <Row icon="mail" title="Mail from outside waits at its senders" note={`Since the final export, ${ago(server.pausedSince)}. It arrives at the new server; if you stay, it comes here.`}>
            {#snippet trail()}<button class="b p" disabled={doing.busy === "pause"} onclick={takeAgain}>Take mail again</button>{/snippet}
          </Row>
          {@render failure("pause")}
        </Need>
      {/if}
        <Offers {offers} about="Mail" />
    {/snippet}
    {#snippet asks()}
      {#if mail?.configured || server}<AskBand
          title="Missing a mail?"
          placeholder="A customer did not get my mail"
          about="Mail"
          deeds={[
            !!server && without.length > 0 && { icon: "plus", label: "New mailbox", go: () => (sheet = { of: "add" }) },
            !!server && !!boxes.v && { icon: "team", label: "New shared mailbox", go: () => (sheet = { of: "new" }) },
            !!server && { icon: "globe", label: "Your own domain", go: () => (sheet = { of: "domain" }) },
          ]}
          suggest={["A mail does not arrive"]}
        />
      {:else}<AskBand title="Not sure which mailbox?" placeholder="Where is your mail today?" about="Mail" suggest={["We use Microsoft 365", "We use Google Workspace", "We have no company mail yet"]} />{/if}
    {/snippet}
    {#if server && !asleep}
      <section class="dsec"><Fence>
        <div class="ch"><span class="ct"><Icon name="mail" /><h2>Two weeks of mail</h2></span></div>
        {#if senders.err}<Failure error={senders.err} onretry={() => load()} />
        {:else if days.length}<MailTide days={days.map((d) => ({ label: utcDay(d.day), received: d.received, spam: d.spam, sent: d.sent, bounced: d.bounced }))} />{/if}
      </Fence></section>
    {:else if mail?.configured}
      {#if !server}{@render sending(true)}{/if}
    {:else if mail}
      <First
        stops={[
          { key: "cell", title: "Your cell", note: "has something to say", agent: true },
          { key: "server", title: at?.at ?? "Your mail provider", note: "carries it", icon: "mail", marks: at && mark(hostLogo(at.server ?? at.at)) ? [{ title: at.at, mark: mark(hostLogo(at.server ?? at.at)) }] : undefined, empty: true },
          { key: "team", title: "Your people", note: "invites, new passwords, warnings", icon: "team" },
        ]}
        label="Your cell sends through your mail provider to your people: invites, new passwords and warnings."
        title="Lend me a mailbox to send from"
        why={admin ? "Your own is fine to begin with. I try the login first and only send what the cell has to say." : "An admin connects one here. Then invites and warnings arrive by mail."}
      >
        {#if admin}{#key at}<RelayForm {mail} address={mine} found={at} ondone={() => load()} />{/key}
          <p class="small how">{at?.server ? "" : "Your provider lists server and port under SMTP. "}<a class="lk" href="/guide/mail">Show me how ›</a></p>{/if}
      </First>
    {/if}
  </Front>

  <div class="dgrid">
    {#if heldMail.length}{@render spam()}{/if}

    {#if server}
      <Section icon="team" title="Mailboxes" statement={!boxes.v ? "Mailboxes" : elsewhere ? "Yours can stay where they are" : without.length ? `${plural(without.length, "person has", "people have")} none yet` : "Everyone has one"}>
        {#snippet link()}{#if without.length}<button class="lk" onclick={() => (sheet = { of: "add" })}>Add ›</button>{/if}{/snippet}
        {#if boxes.err}<Failure error={boxes.err} onretry={() => load()} />{/if}
        {#if elsewhere}<p class="small">Everyone keeps the mail program they use today. Prefer mailboxes in your own house? Add the first one, and my mail server starts.</p>
        {:else if asleep}<p class="small">The mail server starts with the first one.</p>{/if}
        {#if boxNote}<Notice>{boxNote}</Notice>{/if}
        {#if !elsewhere}<Folk
          who={[
            ...[...boxList].sort((x, y) => y.used - x.used).map((m) => ({ key: m.name, name: m.description || m.name, note: m.person === "active" ? (m.used ? bytes(m.used) : "empty") : m.person === "locked" ? "locked" : "person gone", dim: m.person !== "active" })),
            ...without.map((u) => ({ key: `+${u.username}`, name: u.name || u.username, note: "none yet", tone: "warn" as const })),
          ]}
          onpick={(k) => (sheet = k.startsWith("+") ? { of: "add" } : { of: "box", id: k })}
        />{/if}
        {#if boxes.v && !asleep}
          {@const a = boxes.v.adminMail}
          {@const fine = a.postmaster.length > 0 && a.abuse.length > 0}
          {#if !boxList.length}<p class="small">No mailbox yet.</p>{/if}
          {#if !fine}<Row icon="warn" title="postmaster@ and abuse@ reach nobody" note="give an admin a mailbox here" />{/if}
          <Tech cells={[["Mail apps sign in at", boxes.v.host], ["Reading (IMAP)", `port ${boxes.v.imapPort}, TLS`], ["Sending (SMTP)", `port ${boxes.v.smtpPort}, TLS`], ["postmaster@ and abuse@", fine ? plural(new Set([...a.postmaster, ...a.abuse]).size, "admin") : "nobody"]]} />
        {/if}
      </Section>
    {/if}

    {#snippet sharedPart()}
    {#if server && boxes.v}
      <Section icon="mail" title="Shared mailboxes" statement={sharedList.length ? `${plural(sharedList.length, "address", "addresses")} for several people` : "One address, several people"}>
        {#snippet link()}<button class="lk" onclick={() => (sheet = { of: "new" })}>New ›</button>{/snippet}
        {#each sharedList as m (m.name)}
          {@const use = sharedUse(m)}
          <Fan address={m.address} note={use.reads ? `${use.reads} read, ${use.sends || "nobody"} ${use.sends > 1 ? "answer" : "answers"}` : "nobody yet"} people={m.people.map((p) => ({ name: p.name || p.username, on: p.state === "reads", sends: p.sends }))} onopen={() => (sheet = { of: "shared", id: m.name })} />
        {:else}
          <div class="pline0 end"><button class="b" class:p={!elsewhere} onclick={() => (sheet = { of: "new" })}>Create one</button></div>
        {/each}
      </Section>
    {/if}
    {/snippet}
    {#if !phone.current}{@render sharedPart()}{/if}

    <More
      title="More"
      wide
      lines={[
        phone.current && !!server && !!boxes.v && { key: "shared", icon: "team", name: "Shared mailboxes", is: sharedList.length ? plural(sharedList.length, "address", "addresses") : "none yet", body: sharedPart, wide: true },
        !!server && !!senders.v && { key: "senders", icon: "out", name: "Who sends", is: today.length ? `${called(today[0]!.address)} the most today` : "nobody today", body: sendersPart },
        !heldMail.length && (!!quarantine.err || (!!server && !asleep)) && { key: "spam", icon: "sec", name: "Spam", is: quarantine.err ? "could not be read" : `${out.spam || "none"} today`, body: spam },
        !!del && { key: "delivery", icon: "net", name: "Delivery", is: del.tone === "ok" ? "receivers trust your mail" : del.statement, tone: del.tone === "warn" ? "warn" : undefined, body: deliveryPart, wide: true },
        !!server && { key: "address", icon: "globe", name: "Address and sending", is: `@${server.domain}`, body: sendingPart },
        !!server && (!asleep || copies.length > 0) && { key: "copies", icon: "backup", name: "Mail backup", is: mailLate ? "the last one failed" : backup.v?.at ? ago(backup.v.at) : "none yet", tone: mailLate ? "bad" : undefined, body: backupPart },
      ]}
    />

    {#if latest}<Last text="Latest here: {headline(latest, 'the mailboxes')}, {ago(latest.createdAt)}" label="addresses and mail" changes={changes.v} title={() => "the mailboxes"} {admin} onundone={() => load()} />{/if}
  </div>
{/if}

{#snippet sending(wide: boolean)}
  {#if mail}
    {@const m = mail}
    {@const own = !!server && server.domain !== server.cellDomain}
    <Section
      icon="globe"
      title={server ? "Address and sending" : "Sending"}
      statement={server ? `Addresses end in @${server.domain}` : m.configured ? `Through ${m.host}` : "No mail server yet"}
      {wide}
    >
      {#if server}
        <Row icon="globe" title={own ? server.domain : "Your own domain"} note={own ? (server.proven ? "proven yours" : "not proven yet: its DKIM record does not answer") : ""}>
          {#snippet trail()}<button class="b" onclick={() => (sheet = { of: "domain" })}>{own ? "Change" : "Set up"}</button>{/snippet}
        </Row>
      {/if}
      <Row icon="out" title={m.own ? "Sent by the cell's own server" : m.configured ? `Sent through ${m.host}` : "Nothing is sent yet"} note={m.configured && !m.own ? `from ${m.from}` : ""}>
        {#snippet trail()}
          {#if server && !m.own}<button class="b" class:p={!m.configured} disabled={doing.busy === "relay"} onclick={useOwn}>Use the cell's own</button>{/if}
          <button class="b" onclick={() => (sheet = { of: "relay" })}>{m.configured && !m.own ? "Change" : "Another server"}</button>
        {/snippet}
      </Row>
      {#if asleep}
        <Row icon="net" title="Records of your domain" note={elsewhere ? "only when your mail moves in here" : "for mailboxes, and for mail from your own server"}>
          {#snippet trail()}<button class="b" onclick={() => (sheet = { of: "records" })}>Show</button>{/snippet}
        </Row>
      {/if}
      {#if sendNote}<Notice>{sendNote}</Notice>{/if}
      {#if server && !m.own}<p class="small">Before I switch to my own server, I check that its mail gets out.</p>{/if}
      {@render failure("relay")}
      {#if m.configured}
        <Tech cells={[["Sender", m.from ?? "-"], ...(server ? [["Server name", server.host] as [string, string]] : []), ...(!m.own && m.host ? [["Server", `${m.host}, port ${m.port}`] as [string, string], ["Encryption", m.tls ? "TLS" : "STARTTLS"] as [string, string], ["Login", m.username ?? "none"] as [string, string]] : [])]} />
      {/if}
    </Section>
  {/if}
{/snippet}

{#if sheet.of === "sender" && senders.v}
  <Sender address={sheet.id} today={today.find((t) => t.address === sheet.id)} senders={senders.v} onchanged={() => load()} onclose={close} />
{:else if sheet.of === "limits" && protection.v}
  <Sheet title="Limits for every sender" icon="mail" mid onclose={close}>
    <Protection protection={protection.v} admin only={["mail", "mailHold"]} onchanged={() => load()} />
  </Sheet>
{:else if box}
  {#key box.name}<Mailbox {box} onchanged={() => load()} ongone={(said) => ((boxNote = said), close())} onshared={(id) => (sheet = { of: "shared", id })} onclose={close} />{/key}
{:else if shared && boxes.v}
  {#key shared.name}<Shared box={shared} boxes={boxes.v} onchanged={() => load()} ongone={(said) => ((boxNote = said), close())} onclose={close} />{/key}
{:else if sheet.of === "new" && server}
  <NewShared domain={server.domain} onchanged={() => load()} onmade={(id) => (sheet = { of: "shared", id })} onclose={close} />
{:else if sheet.of === "add"}
  <AddBoxes people={without} domain={boxes.v?.domain ?? server?.domain ?? ""} onchanged={() => load()} onclose={close} />
{:else if sheet.of === "records" && server}
  <Sheet title="Mail records" icon="net" onclose={close} wide>
    <Records records={server.records} domain={server.domain} />
  </Sheet>
{:else if sheet.of === "domain" && server}
  <Domain {server} onchanged={() => load()} ondone={(said) => ((sendNote = said), close())} onclose={close} />
{:else if sheet.of === "relay" && mail}
  <Relay {mail} onchanged={() => load()} ondone={(said) => ((sendNote = said), close())} onclose={close} />
{/if}

<style>
  /* What came in beside what was sorted out, in one scale. */
  .lp {
    display: grid;
    grid-template-columns: 1fr 1fr;
    align-items: end;
    justify-items: center;
    margin-top: var(--s4);
    border-bottom: 1px solid var(--hl);
  }
  .tfail {
    margin: 8px 0;
  }
  .said {
    margin: 8px 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .small {
    margin: 8px 0 0;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin-top: var(--s4);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .chips button {
    height: 28px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--ink);
  }
  .end {
    justify-content: space-between;
  }
  .end .lk {
    font-size: var(--t-sm);
  }
  .sk {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    margin: 8px 0 var(--s3);
    font-size: var(--t-cap);
    text-align: center;
    color: var(--mute);
  }
  .sk b {
    font-size: var(--t-lead);
    font-weight: 600;
    font-variant-numeric: tabular-nums;
    color: var(--ink);
  }
  .us {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .us i {
    width: 2px;
    height: 12px;
    background: var(--ink);
  }
  .jar {
    display: grid;
    place-items: end center;
    width: 32px;
  }
  .nights {
    display: flex;
    justify-content: space-between;
    gap: 2px;
    margin: var(--s4) -4px 0;
  }
  .nights button {
    flex: 0 1 34px;
    height: 34px;
    padding: 0;
    display: grid;
    place-items: center;
    background: none;
    border-radius: 50%;
  }
  .nights .on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .nk {
    margin-top: 4px;
    display: flex;
    justify-content: space-between;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .cfm {
    margin-top: var(--s3);
  }
</style>
