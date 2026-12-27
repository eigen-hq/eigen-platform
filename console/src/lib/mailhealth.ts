// The own mail server in plain states (E-342): whether receivers trust its
// mail, whether mail for the domain comes to it, its name, the blocklists,
// the domain's MTA-STS policy and its certificate. The records and the
// lists' answers stay one look deeper.
import { plural } from "./text.ts";
import type { components } from "./api/schema";
import type { IconName } from "./ui/icons";
import { ago } from "./time.ts";

type MailServer = components["schemas"]["MailServer"];
type Link = { href: string; label: string };
type MailState = { key: string; tone: "ok" | "warn" | "neutral"; icon: IconName; text: string; links?: Link[] };

const and = (xs: string[]) => (xs.length < 2 ? xs.join("") : `${xs.slice(0, -1).join(", ")} and ${xs[xs.length - 1]}`);

export function mailStates(s: MailServer, now = Date.now()): MailState[] {
  const out: MailState[] = [];
  const kind = (name: string) => (name.startsWith("_dmarc.") ? "DMARC" : name.includes("._domainkey.") ? "DKIM" : "SPF");
  const lost = s.records.filter((r) => r.unknown);
  if (lost.length) out.push({ key: "unknown", tone: "neutral", icon: "alert", text: `Could not check ${and(lost.map((r) => `${r.type} ${r.name}`))}: DNS did not answer. It is not known to be missing; the next check looks again.` });
  const untrusted = s.records.filter((r) => r.type === "TXT" && !r.set && !r.unknown).map((r) => kind(r.name));
  // Not all of them answered: nobody knows whether receivers trust it.
  if (untrusted.length || !lost.some((r) => r.type === "TXT"))
    out.push(
      untrusted.length
        ? { key: "trust", tone: "warn", icon: "shield", text: `Receivers may file mail from ${s.domain} as spam: ${and(untrusted)} ${untrusted.length > 1 ? "do" : "does"} not answer yet.` }
        : { key: "trust", tone: "ok", icon: "shield", text: `Receivers trust mail from ${s.domain}: SPF, DKIM and DMARC answer.` },
    );
  const mx = s.records.find((r) => r.type === "MX");
  if (!mx?.unknown)
    out.push(
      mx?.set
        ? { key: "mx", tone: "ok", icon: "mail", text: `Mail to ${s.domain} comes to the cell.` }
        : { key: "mx", tone: "neutral", icon: "mail", text: `Mail to ${s.domain} goes elsewhere until its MX record names ${s.host}.` },
    );
  const name = s.records.filter((r) => (r.type === "A" || r.type === "AAAA" || r.type === "PTR") && !r.unknown);
  if (name.length || !lost.length)
    out.push(
      name.every((r) => r.set)
        ? { key: "name", tone: "ok", icon: "server", text: `The server's name ${s.host} and its address lead to each other, as receivers check.` }
        : { key: "name", tone: "warn", icon: "server", text: `Receivers check that the server's name and address lead to each other: set ${and(name.filter((r) => !r.set).map((r) => (r.type === "PTR" ? "PTR at the hosting provider" : r.type)))}.` },
    );
  const h = s.health;
  if (!h) {
    out.push({ key: "check", tone: "neutral", icon: "clock", text: `The daily check of blocklists and MTA-STS has not looked at ${s.domain} yet; it does within the hour.` });
    return out;
  }
  const listed = h.blocklists.filter((l) => l.state === "listed");
  for (const l of listed)
    out.push({ key: `list-${l.zone}`, tone: "warn", icon: "alert", text: `${l.list} lists ${l.of}, so many receivers refuse or bin the cell's mail. Find what sent spam from it, then ask ${l.list} to remove it${l.lookup ? "" : " at its site"}.`, links: l.lookup ? [{ href: l.lookup, label: `${l.list} lookup` }] : undefined });
  // No list switched on (E-553): the check asks none, and says where to look by hand.
  if (h.unchecked) out.push({ key: "lists", tone: "neutral", icon: "check", text: h.unchecked.says, links: h.unchecked.lookups.map((l) => ({ href: l.url, label: l.name })) });
  else if (!listed.length) {
    const clear = h.blocklists.filter((l) => l.state === "clear").map((l) => l.list);
    const unknown = h.blocklists.filter((l) => l.state === "unknown");
    const first = unknown[0];
    const silent = first ? ` ${and(unknown.map((l) => l.list))} did not answer the cell's DNS resolver; look the address up there.` : "";
    out.push({
      key: "lists",
      tone: clear.length ? "ok" : "neutral",
      icon: "check",
      text: clear.length ? `Not on ${and([...new Set(clear)])}.${silent}` : `The blocklists did not answer.${silent}`,
      links: first?.lookup ? [{ href: first.lookup, label: `${first.list} lookup` }] : undefined,
    });
  }
  const p = h.policy;
  const sts: Record<typeof p.state, MailState> = {
    none: { key: "sts", tone: "neutral", icon: "lock", text: `${s.domain} has no MTA-STS policy. It is optional: it makes senders deliver to the cell only over checked TLS.` },
    ok: { key: "sts", tone: "ok", icon: "lock", text: `The MTA-STS policy of ${s.domain} names ${s.host}: senders deliver only over checked TLS.` },
    elsewhere: {
      key: "sts",
      tone: mx?.set ? "warn" : "neutral",
      icon: "lock",
      text: `The MTA-STS policy of ${s.domain} names ${and(p.mx ?? [])}, not ${s.host}. ${mx?.set ? "Senders that follow it refuse mail to the domain now" : "Once MX names the cell, senders that follow it refuse mail"}: change its mx lines or remove it.`,
    },
    unreadable: { key: "sts", tone: "neutral", icon: "lock", text: `${s.domain} has an MTA-STS record, but its policy could not be read${p.detail ? `: ${p.detail}` : "."}` },
  };
  out.push(sts[p.state]);
  if (h.certificate) {
    const days = Math.floor((Date.parse(h.certificate) - now) / 86_400_000);
    const gone = Math.floor((now - Date.parse(h.certificate)) / 86_400_000);
    const date = new Date(h.certificate).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
    out.push(
      now > Date.parse(h.certificate)
        ? { key: "cert", tone: "warn", icon: "key", text: `The certificate mail apps see expired ${gone < 1 ? "today" : gone === 1 ? "1 day ago" : `${gone} days ago`}, on ${date}. Mail apps refuse to connect until it is renewed.` }
        : { key: "cert", tone: days < 15 ? "warn" : "ok", icon: "key", text: `Mail apps see a certificate valid until ${date}${days < 15 ? `, ${days < 1 ? "today" : `in ${plural(days, "day")}`}, and it is not renewed yet` : ""}.` },
    );
  }
  out.push({ key: "check", tone: "neutral", icon: "clock", text: `Checked ${ago(h.checked, now)}, again each day. The admins get a mail when something here changes.` });
  return out;
}
