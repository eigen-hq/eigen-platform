<script lang="ts">
  // Mail (E-552, E-577): does mail arrive and go out. Two weeks of it as one
  // picture, with what was caught; who sends and how much they may; the
  // mailboxes as the people they belong to; how other mail servers see the
  // cell; its address; and the nights one can go back to. The counts per
  // day (E-566) are the cell's own mail server's, never a mail's content.
  import { api, ApiError, applied, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { bytes, headline } from "../../lib/change";
  import { Doing } from "../../lib/doing.svelte";
  import { names } from "../../lib/layers";
  import { delivery, initials, ownLimits, senderDays, sharedUse, withoutMailbox } from "../../lib/mailview";
  import { settingsOf } from "../../lib/protections";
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
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import Fan from "../../ds/viz/Fan.svelte";
  import Folk from "../../ds/viz/Folk.svelte";
  import MailBars from "../../ds/viz/MailBars.svelte";
  import MailTide from "../../ds/viz/MailTide.svelte";
  import { Word } from "../ai/words";
  import type { PageProps } from "../page";
  import Protection from "../security/Protection.svelte";
  import AddBoxes from "./mail/AddBoxes.svelte";
  import Domain from "./mail/Domain.svelte";
  import Mailbox from "./mail/Mailbox.svelte";
  import NewShared from "./mail/NewShared.svelte";
  import Records from "./mail/Records.svelte";
  import Relay from "./mail/Relay.svelte";
  import Sender from "./mail/Sender.svelte";
  import Shared from "./mail/Shared.svelte";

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
    [boxes, senders, backup, users, quarantine, changes, protection] = await Promise.all([
      part(own, () => api.GET("/v0/mailboxes")),
      part(own, () => api.GET("/v0/mail/senders")),
      part(own, () => api.GET("/v0/mail/backup")),
      part(true, () => api.GET("/v0/users")),
      part(true, () => api.GET("/v0/quarantine")),
      part(true, () => api.GET("/v0/changes", { params: { query: { app: "cell-mail" } } })),
      part(own, () => api.GET("/v0/protection")),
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
  const without = $derived(withoutMailbox(users.v ?? [], boxList, sharedList));
  const heldMail = $derived((quarantine.v?.finds ?? []).filter((f) => f.kind === "mail" && f.state === "held"));
  const ports = $derived((server?.health?.ports?.ports ?? []).filter((p) => p.state !== "open"));
  const latest = $derived((changes.v ?? []).filter((c) => c.app === "cell-mail").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0]);
  const first = (n: string) => n.split(" ")[0] ?? n;
  const local = (a: string) => a.split("@")[0] ?? a;

  const head = $derived.by(() => {
    if (!mail) return null;
    const n = boxList.length;
    if (held.length) return { title: held.length === 1 ? "A sender waits for you." : `${Word(held.length)} senders wait for you.`, sub: "Their mail looked like spam, so I hold it. Nothing is lost until you decide.", dot: "bad" as const };
    if (!mail.configured && !server) return { title: "No mail goes out yet.", sub: "Invites come back as links to hand over, and warnings stay in the console.", dot: "warn" as const };
    if (!server) return { title: "Mail goes out.", sub: `Through ${mail.host}. Invites and warnings reach people by mail.`, dot: "" as const };
    if (!mail.own) return { title: "Your mail server is almost ready.", sub: "It sends once its records are set and you switch to it below.", dot: "warn" as const };
    if (del?.tone === "warn") return { title: "Mail needs a look.", sub: `${del.statement}. Delivery below says what to do.`, dot: "warn" as const };
    const checked = server.health ? ` Checked ${ago(server.health.checked)}.` : "";
    return { title: mx ? "Mail arrives and goes out." : "Mail goes out.", sub: `${Word(n)} ${n === 1 ? "mailbox" : "mailboxes"} on @${server.domain}.${checked}`, dot: "" as const };
  });
  $effect(() => {
    dots.set("/mail", !mail ? undefined : held.length ? "bad" : head?.dot === "warn" || ports.length || heldMail.length ? "warn" : undefined);
  });

  // Held senders (E-541): let them send, or lock the person whose mailbox
  // spammed. A decided sender stays on the card with what was done, until closed.
  const doing = new Doing(load);
  let locking = $state("");
  let settled = $state<{ address: string; says: string; released: boolean }[]>([]);
  const settle = (address: string, released: boolean) =>
    doing.act(`s/${address}`, async () => {
      locking = "";
      const path = { params: { path: { address } } };
      const says = released ? (must(await api.POST("/v0/mail/senders/{address}/release", path)).says ?? `${address} sends again. What waited goes out now.`) : (must(await api.POST("/v0/mail/senders/{address}/lock", path)).says ?? `${address} is locked, and the waiting mail is gone.`);
      settled = [...settled, { address, says, released }];
      return says;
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
  let night = $state<string>();
  const copy = $derived(copies.find((c) => c.name === night));
  const restore = (name: string) => doing.act("restore", async () => must(await api.POST("/v0/mail/restore", { body: { copy: name, reason: "bring the mailboxes back from the console" } })).name);

  // What other mail servers think of this one, as a few checks.
  const checks = $derived.by(() => {
    if (!del) return [];
    const main = del.rows.filter((r) => r.tone === "warn" || ["trust", "mx", "lists", "cert"].includes(r.key));
    return [
      ...main.map((r) => ({ key: r.key, title: r.title, note: r.note, tone: r.tone, links: r.links ?? [] })),
      ...ports.map((p) => ({ key: `port-${p.port}`, title: `Port ${p.port} is closed from outside`, note: p.for, tone: "warn" as const, links: [{ href: "/addresses", label: "Addresses" }] })),
    ].sort((a, b) => Number(b.tone === "warn") - Number(a.tone === "warn"));
  });

  const offers = $derived.by((): (Offer | false)[] => {
    const s = senders.v;
    if (!s || !server) return [];
    const full = today.find((t) => s.day && !own.some((o) => o.address === t.address) && t.sent >= 0.8 * s.day);
    return [
      !!protection.v && !settingsOf(protection.v).mailHold && {
        key: "hold",
        say: "Nobody stops a mailbox that starts to send spam.",
        why: "If someone takes a mailbox over, other mail servers soon refuse all your mail. I can hold such a sender and ask you.",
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
      !!full && { key: `limit:${full.address}`, say: `${full.address} has almost used up its mails for today.`, why: `Everyone may send ${s.day?.toLocaleString("en")} a day; the rest waits until tomorrow. If it is a newsletter or a shop, give it a limit of its own.`, yes: "Give it more", open: () => (sheet = { of: "sender", id: full.address }) },
      mx && without.length > 0 && {
        key: `boxes:${without.map((u) => u.username).join(",")}`,
        say: `${names(without.map((u) => first(u.name || u.username)))} ${without.length === 1 ? "has" : "have"} no mailbox yet.`,
        why: `Mail to their address comes back to whoever sent it. I can give ${without.length === 1 ? "them one" : "each of them one"} now; nobody has to do anything for it.`,
        yes: without.length === 1 ? "Give them one" : `Give them ${without.length} mailboxes`,
        run: async () => {
          const who = without.map((u) => u.username);
          for (const name of who) must(await api.POST("/v0/users/{name}/mailbox", { params: { path: { name } } }));
          await load();
          return {
            said: `Done. Mail to ${who.length === 1 ? "their address" : "their addresses"} arrives now.`,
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

{#snippet failure(key: string)}{#if doing.tried[key]}<div class="tfail"><Failure error={doing.tried[key].error} onretry={doing.tried[key].again} /></div>{/if}{/snippet}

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
          {#snippet trail()}{#if d.released}<button class="b" onclick={() => (sheet = { of: "sender", id: d.address })}>Give it a limit of its own</button>{/if}<button class="b" onclick={() => (settled = settled.filter((x) => x !== d))}>Close</button>{/snippet}
        </Row>
      {/each}
      {#each held as h (h.address)}
        {@const k = `s/${h.address}`}
        <Row title={h.address} note="{h.why ? h.why.replace(/\.?$/, '. ') : ''}Held {ago(h.at)}.">
          {#snippet lead()}<span class="fa">{initials(local(h.address))}</span>{/snippet}
          {#snippet trail()}
            <button class="b p" disabled={doing.busy === k} onclick={() => settle(h.address, true)}>Let it send</button>
            <button class="b" disabled={doing.busy === k} onclick={() => (locking = locking === h.address ? "" : h.address)}>Lock the mailbox</button>
          {/snippet}
        </Row>
        {#if locking === h.address}
          <div class="cfm">
            <span>Locking stops the person signing in, ends their mail passwords and deletes the waiting mail without a bounce. Mail to them still arrives.</span>
            <button class="b p" disabled={doing.busy === k} onclick={() => settle(h.address, false)}>Lock</button>
            <button class="b" onclick={() => (locking = "")}>Cancel</button>
          </div>
        {/if}
        {#if ask.can}<div class="nact"><button class="lk" onclick={() => ask.open(`About the held sender ${h.address}: `, "Mail")}>Ask first</button></div>{/if}
        {#if h.evidence?.length}<Tech cells={[...h.evidence.map((e, i): [string, string] => [i ? `Seen (${i + 1})` : "Seen", e]), ...(h.by ? [["Held by", h.by] as [string, string]] : [])]} />{/if}
        {@render failure(k)}
      {/each}
    </Need>
  {/if}

  <div class="dwrap top">
    {#if server}
      <section class="dsec">
        <div class="ch"><span class="ct"><Icon name="mail" /><span>Two weeks of mail</span></span>{#if in14}<span class="cap2">{plural(spam14, "mail")} of {in14.toLocaleString("en")} caught as spam</span>{/if}</div>
        {#if senders.err}<Failure error={senders.err} onretry={load} />
        {:else if days.length}<MailTide days={days.map((d) => ({ label: utcDay(d.day), received: d.received, spam: d.spam, sent: d.sent, bounced: d.bounced }))} />{/if}
      </section>
    {:else}
      {@render sending(true)}
    {/if}
  </div>

  <div class="dgrid">
    <Offers {offers} about="Mail" />

    {#if server && senders.v}
      {@const s = senders.v}
      {@const most = Math.max(1, ...today.map((t) => Math.max(t.sent, t.usual)))}
      <Section icon="out" title="Who sends" statement={today.length ? `${local(today[0]!.address)} sent the most today` : "Nobody sent mail today"} caption="The line is each sender's usual day. Press one to stop it, or to let it send more.">
        {#if today.length}
          <MailBars label="Who sent the most today" rows={today.slice(0, 6).map((t) => ({ key: t.address, face: initials(local(t.address)), label: local(t.address), pct: (t.sent / most) * 100, usual: (t.usual / most) * 100, num: String(t.sent) }))} onopen={(a) => (sheet = { of: "sender", id: a })} />
        {/if}
        {#if own.length}<div class="chips"><span>A limit of its own:</span>{#each own as o (o.address)}<button type="button" onclick={() => (sheet = { of: "sender", id: o.address })}>{local(o.address)} <b>{o.day ? `${o.day.toLocaleString("en")} a day` : `${o.hour.toLocaleString("en")} an hour`}</b></button>{/each}</div>{/if}
        <div class="pline0 end">
          <button class="lk" onclick={() => (sheet = { of: "sender" })}>Another sender ›</button>
          {#if protection.v}<button class="lk" onclick={() => (sheet = { of: "limits" })}>{s.hour || s.day ? `Everyone: ${[s.hour && `${s.hour} an hour`, s.day && `${s.day} a day`].filter(Boolean).join(", ")} ›` : "Nobody has a limit ›"}</button>{/if}
        </div>
      </Section>
    {/if}

    {#if quarantine.err}
      <Section icon="sec" title="Spam" statement="I could not read the held mail"><Failure error={quarantine.err} onretry={load} /></Section>
    {:else if server || heldMail.length}
      <Section icon="sec" title="Spam" statement={heldMail.length ? (heldMail.length === 1 ? "A mail waits for your look" : `${Word(heldMail.length)} mails wait for your look`) : out.spam ? `${plural(out.spam, "mail")} went to Junk today` : out.spam === undefined ? "Nothing waits for a look" : "No spam came today"} caption="What is surely advertising or fraud goes to Junk, where people still find it. Mail with malware waits here for you." need={heldMail.length > 0}>
        {#each heldMail as f (f.id)}
          <Row icon="mail" title={f.subject || "(no subject)"} note="from {f.from ?? 'someone unknown'} · {ago(f.at)} held, it carries malware" href="/malware">
            {#snippet trail()}<span class="lk">Look ›</span>{/snippet}
          </Row>
        {/each}
        {#if in14}
          <div class="sift" role="img" aria-label="{in14 - spam14} of {in14} mails went to the inboxes, {spam14} to Junk"><i style:flex={in14 - spam14}></i><i class="j" style:flex={spam14}></i></div>
          <div class="sk"><span><i></i>{(in14 - spam14).toLocaleString("en")} to the inboxes</span><span><i class="j"></i>{spam14} into Junk</span></div>
        {:else if senders.v}<p class="small">From today on, I count what comes in and what goes to Junk.</p>{/if}
        {#if ask.can}<div class="pline0 end"><button class="lk" onclick={() => ask.open("A mail went to Junk or did not arrive: ", "Mail")}>A mail is missing?</button></div>{/if}
      </Section>
    {/if}

    {#if server}
      <Section icon="team" title="Mailboxes" statement={!boxes.v ? "Mailboxes" : without.length ? `${plural(without.length, "person has", "people have")} none yet` : "Everyone has one"} caption="Open one for its mail passwords. When someone leaves, their mailbox stays until you remove it.">
        {#snippet link()}{#if without.length}<button class="lk" onclick={() => (sheet = { of: "add" })}>Add ›</button>{/if}{/snippet}
        {#if boxes.err}<Failure error={boxes.err} onretry={load} />{/if}
        {#if boxNote}<p class="said">{boxNote}</p>{/if}
        <Folk
          who={[
            ...[...boxList].sort((x, y) => y.used - x.used).map((m) => ({ key: m.name, name: m.description || m.name, note: m.person === "active" ? bytes(m.used) : m.person === "locked" ? "locked" : "person gone", dim: m.person !== "active" })),
            ...without.map((u) => ({ key: `+${u.username}`, name: u.name || u.username, note: "none yet", tone: "warn" as const })),
          ]}
          onpick={(k) => (sheet = k.startsWith("+") ? { of: "add" } : { of: "box", id: k })}
        />
        {#if boxes.v}
          {@const a = boxes.v.adminMail}
          {@const fine = a.postmaster.length > 0 && a.abuse.length > 0}
          {#if !boxList.length}<p class="small">No mailbox yet. Add one for a person, and mail to their address lands there.</p>{/if}
          {#if !fine}<Row icon="warn" title="postmaster@ and abuse@ reach nobody" note="Other mail servers send their reports there. Give an admin a mailbox here." />{/if}
          <Tech cells={[["Mail apps sign in at", boxes.v.host], ["Reading (IMAP)", `port ${boxes.v.imapPort}, TLS`], ["Sending (SMTP)", `port ${boxes.v.smtpPort}, TLS`], ["postmaster@ and abuse@", fine ? plural(new Set([...a.postmaster, ...a.abuse]).size, "admin") : "nobody"]]} />
        {/if}
      </Section>
    {/if}

    {#if server && boxes.v}
      <Section icon="mail" title="Shared mailboxes" statement={sharedList.length ? `${plural(sharedList.length, "address", "addresses")} for several people` : "One address, several people"} caption="Several people read and answer an address such as contact@, each in their own mail app with their own login. No shared password.">
        {#snippet link()}<button class="lk" onclick={() => (sheet = { of: "new" })}>New ›</button>{/snippet}
        {#each sharedList as m (m.name)}
          {@const use = sharedUse(m.people)}
          <Fan address={m.address} note={use.reads ? `${plural(use.reads, "person reads", "people read")} it, ${use.sends ? `${use.sends} ${use.sends === 1 ? "answers" : "answer"} as it` : "nobody answers as it"}` : "nobody reads it yet"} people={m.people.map((p) => ({ name: p.name || p.username, on: p.state === "reads", sends: p.sends }))} onopen={() => (sheet = { of: "shared", id: m.name })} />
        {:else}
          <div class="pline0 end"><button class="b p" onclick={() => (sheet = { of: "new" })}>Make one</button></div>
        {/each}
      </Section>
    {/if}

    {#if server && del}
      <Section icon="net" title="Delivery" wide statement={del.tone === "ok" ? "Receivers trust your mail" : del.statement} caption={server.health ? `Checked ${ago(server.health.checked)}, and again each day. When this changes, the admins get a mail.` : "The daily check has not looked yet; it does within the hour."} need={del.tone === "warn"}>
        {#snippet link()}<button class="lk" onclick={() => (sheet = { of: "records" })}>Records ›</button>{/snippet}
        <ul class="chk">
          {#each checks as r, i (r.key)}
            <li class={r.tone} style:--j={i}>
              <i aria-hidden="true">{#if r.tone === "ok"}<Icon name="check" size={13} />{:else}!{/if}</i>
              <span><b>{r.title}</b>{#if r.tone !== "ok"}<small>{r.note}</small>{/if}</span>
              {#if r.tone === "warn"}<span class="do">{#each r.links as l (l.href)}<a class="lk" href={l.href} target={l.href.startsWith("/") ? undefined : "_blank"} rel="noreferrer">{l.label} ›</a>{/each}{#if ask.can}<button class="lk" onclick={() => ask.open(`${r.title}. Fix this with me: `, "Mail, Delivery")}>Fix with me</button>{/if}</span>{/if}
            </li>
          {/each}
        </ul>
        <Tech cells={[...del.rows.map((r): [string, string] => [r.title, r.tone === "ok" ? "fine" : r.tone === "warn" ? "needs a look" : "not checked"]), ...(server.health?.blocklists ?? []).map((l): [string, string] => [l.list, l.state === "clear" ? "not listed" : l.state])]} />
      </Section>
    {/if}

    {#if server}
      {@render sending(false)}

      <Section icon="backup" title="Mail backup" statement={backup.v?.error ? "The last backup failed" : backup.v?.at ? `Backed up ${ago(backup.v.at)}` : backup.v ? "Not backed up yet" : "Mail backup"} caption={backup.v?.error ?? (copies.length ? "Each dot is a night the mailboxes were kept. Pick one to bring it back." : "Each night the mailboxes go to the backup target.")} need={!!backup.v?.error}>
        {#if backup.err}<Failure error={backup.err} onretry={load} />{/if}
        {#if copies.length}
          <div class="nights" role="group" aria-label="Nights kept">{#each [...copies].reverse() as c, i (c.name)}<button type="button" class:on={night === c.name} aria-pressed={night === c.name} title={day(c.taken)} aria-label="The night of {day(c.taken)}" style:--j={i} onclick={() => ((night = night === c.name ? undefined : c.name), delete doing.said.restore)}><i></i></button>{/each}</div>
          <div class="nk"><span>{day(copies.at(-1)!.taken)}</span><span>{day(copies[0]!.taken)}</span></div>
          {#if doing.said.restore}<p class="said">Asked. It waits for an approval, since mail that came after that night is lost. <a class="lk" href="/changes/{encodeURIComponent(doing.said.restore)}">See the change ›</a></p>
          {:else if copy}<div class="cfm"><span>Every mailbox goes back to <b>{day(copy.taken)}</b>; what came since is lost. It waits for an approval first.</span><button class="b" disabled={doing.busy === "restore"} onclick={() => restore(copy.name)}>Bring back</button></div>{/if}
          {@render failure("restore")}
        {/if}
      </Section>
    {/if}

    <AskBand title="Missing a mail?" sub="Say which mail you miss or who did not get one. I look where it went." placeholder="Which mail is missing?" about="Mail" suggest={["A customer did not get my mail", "I am waiting for a mail that does not come", "We need a shared address"]} />

    {#if latest}<Last text="Latest here: {headline(latest, 'the mailboxes')}, {ago(latest.createdAt)}" label="addresses and mail" did={changes.v} />{/if}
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
      caption={server ? (own ? "Your company's own domain. Invites and warnings go out from it." : "The cell's domain. Your company's own domain can take its place.") : m.configured ? `From ${m.from}. Invites and warnings go out this way.` : "Invites come back as links to hand over, and warnings stay in the console."}
      {wide}
    >
      {#if server}
        <Row icon="globe" title={own ? server.domain : "Your own domain"} note={own ? (server.proven ? "proven yours, receivers trust it" : "not proven yet: its DKIM record does not answer") : "check it first; nothing changes until you switch"}>
          {#snippet trail()}<button class="b" onclick={() => (sheet = { of: "domain" })}>{own ? "Change" : "Set up"}</button>{/snippet}
        </Row>
      {/if}
      <Row icon="out" title={m.own ? "Sent by the cell's own server" : m.configured ? `Sent through ${m.host}` : "Nothing is sent yet"} note={m.own ? "straight to each receiver" : m.configured ? `from ${m.from}` : "add a mail server to send invites"}>
        {#snippet trail()}
          {#if server && !m.own}<button class="b p" disabled={doing.busy === "relay"} onclick={useOwn}>Use the cell's own</button>{/if}
          <button class="b" onclick={() => (sheet = { of: "relay" })}>{m.configured && !m.own ? "Change" : "Another server"}</button>
        {/snippet}
      </Row>
      {#if sendNote}<p class="said">{sendNote}</p>{/if}
      {#if server && !m.own}<p class="small">The cell first checks that it reaches outside mail servers on port 25, which many hosting providers block until asked. If that fails, nothing changes.</p>{/if}
      {#if !server && m.configured}<p class="small">How much mail goes out or comes back, {m.host} knows: the cell counts that only on a mail server of its own.</p>{/if}
      {@render failure("relay")}
      {#if m.configured}
        <Tech cells={[["Sender", m.from ?? "-"], ...(server ? [["Server name", server.host] as [string, string]] : []), ...(!m.own && m.host ? [["Server", `${m.host}, port ${m.port}`] as [string, string], ["Encryption", m.tls ? "TLS" : "STARTTLS"] as [string, string], ["Login", m.username ?? "none"] as [string, string]] : [])]} />
      {/if}
    </Section>
  {/if}
{/snippet}

{#if sheet.of === "sender" && senders.v}
  <Sender address={sheet.id} today={today.find((t) => t.address === sheet.id)} senders={senders.v} onchanged={load} onclose={close} />
{:else if sheet.of === "limits" && protection.v}
  <Sheet title="Limits for every sender" icon="mail" mid onclose={close}>
    <Protection protection={protection.v} admin only={["mail", "mailHold"]} onchanged={load} />
  </Sheet>
{:else if box}
  {#key box.name}<Mailbox {box} onchanged={load} ongone={(said) => ((boxNote = said), close())} onshared={(id) => (sheet = { of: "shared", id })} onclose={close} />{/key}
{:else if shared && boxes.v}
  {#key shared.name}<Shared box={shared} boxes={boxes.v} onchanged={load} ongone={(said) => ((boxNote = said), close())} onclose={close} />{/key}
{:else if sheet.of === "new" && server}
  <NewShared domain={server.domain} onchanged={load} onmade={(id) => (sheet = { of: "shared", id })} onclose={close} />
{:else if sheet.of === "add"}
  <AddBoxes people={without} domain={boxes.v?.domain ?? server?.domain ?? ""} onchanged={load} onclose={close} />
{:else if sheet.of === "records" && server}
  <Sheet title="Mail records" icon="net" onclose={close} wide>
    <p class="sh-p">What receivers check before they take mail from {server.domain}, and MX, which brings mail for the domain here. Each shows set once DNS answers with it.</p>
    <Records records={server.records} />
  </Sheet>
{:else if sheet.of === "domain" && server}
  <Domain {server} onchanged={load} ondone={(said) => ((sendNote = said), close())} onclose={close} />
{:else if sheet.of === "relay" && mail}
  <Relay {mail} onchanged={load} ondone={(said) => ((sendNote = said), close())} onclose={close} />
{/if}

<style>
  .top {
    margin-top: var(--s8);
  }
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
  .small {
    margin: 8px 0 0;
  }
  .fa {
    border-radius: 50%;
    background: var(--bg-page);
    display: grid;
    place-items: center;
    font-weight: 600;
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
  .sift {
    display: flex;
    gap: 3px;
    height: 14px;
    margin-top: var(--s4);
    transform-origin: left;
    animation: growx 0.8s 0.15s var(--ease) both;
  }
  .sift i,
  .sk i {
    border-radius: 4px;
    background: var(--viz);
  }
  .sift .j,
  .sk .j {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--mute);
  }
  .sift .j {
    min-width: 8px;
  }
  .sk {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    margin-top: 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sk span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sk i {
    width: 8px;
    height: 8px;
    border-radius: 2px;
  }
  .chk {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 380px), 1fr));
    gap: var(--s4) var(--s8);
    margin: var(--s4) 0 0;
    padding: 0;
    list-style: none;
  }
  .chk li {
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    align-content: start;
    gap: 4px 12px;
    align-items: start;
    font-size: var(--t-sm);
  }
  .chk i {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--viz);
    color: var(--surface);
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 700;
    animation: pop 0.4s calc(0.2s + var(--j) * 90ms) var(--ease) both;
  }
  .chk .warn i {
    background: var(--warn);
    color: #000;
  }
  .chk .neutral i {
    background: var(--tint2);
    color: var(--ink);
  }
  .chk b {
    font-weight: 500;
    line-height: 22px;
  }
  .chk .warn b {
    font-weight: 600;
  }
  .chk small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .do {
    grid-column: 2;
    display: flex;
    flex-wrap: wrap;
    gap: 0 12px;
    line-height: 22px;
  }
  .nights {
    display: flex;
    justify-content: space-between;
    gap: 2px;
    margin: var(--s4) -4px 0;
  }
  .nights button {
    flex: 0 1 28px;
    height: 32px;
    padding: 0;
    display: grid;
    place-items: center;
    background: none;
    border-radius: var(--r-sm);
  }
  .nights i {
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--viz) 34%, transparent);
    animation: pop 0.35s calc(0.15s + var(--j) * 40ms) var(--ease) both;
    transition: background var(--d1) var(--ease), scale var(--d2) var(--ease);
  }
  .nights button:last-child i,
  .nights button:hover i,
  .nights .on i {
    background: var(--viz);
  }
  .nights .on i {
    scale: 1.5;
  }
  .nk {
    display: flex;
    justify-content: space-between;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .cfm {
    margin-top: var(--s3);
  }
  @media (prefers-reduced-motion: reduce) {
    .sift,
    .chk i,
    .nights i {
      animation: none;
    }
  }
  @container sheet (max-width: 750px) {
    .nact {
      padding-left: 0;
    }
  }
</style>
