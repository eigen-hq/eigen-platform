// What to do at another company's site (E-1880): the words come from the
// platform's own source, the values are the made-up company's.
import { readFileSync } from "node:fs";
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];
type Step = S["StepElsewhere"];
const words = JSON.parse(readFileSync(new URL("../../internal/elsewhere/testdata/steps.json", import.meta.url), "utf8")) as Record<string, Step>;

/** Since when somebody looks: what is missing appears after half a minute, as if they had set it. */
const since = new Map<string, number>();
const AFTER = Number(process.env.MOCK_ELSEWHERE || 30) * 1000;

const entry = (type: string, name: string, value: string, zone: string, more: Partial<NonNullable<Step["entries"]>[number]> = {}): NonNullable<Step["entries"]>[number] => {
  const mx = /^(\d+) (.*)$/.exec(type === "MX" ? value : "");
  const own = name === zone ? { value: "@", whole: name } : name.endsWith(`.${zone}`) ? { value: name.slice(0, -zone.length - 1), whole: name } : { value: name };
  return { fields: [{ label: "Type", value: type }, { label: "Name", ...own }, { label: "Value", value: mx?.[2] ?? value }, ...(mx ? [{ label: "Priority", value: mx[1]! }] : [])], state: "missing", ...more };
};

export function elsewhere(c: Cell, step: string, name: string | null, server: string | null = null): Step {
  const base = words[step];
  if (!base) throw new Refused(404, "There is no such step");
  const s: Step = structuredClone(base);
  const key = `${step} ${name ?? ""} ${server ?? ""}`;
  since.set(key, since.get(key) ?? Date.now());
  const done = c.quiet || Date.now() - since.get(key)! > AFTER;
  const m = c.mail.ownServer, domain = m?.domain ?? "example.com", host = m?.host ?? "mail.example.com", at = server ?? "203.0.113.11";
  const all = (entries: NonNullable<Step["entries"]>) => {
    s.entries = entries.map((e) => (done ? { ...e, state: "done" as const, now: undefined, note: undefined } : e));
    s.state = done ? "done" : (entries.find((e) => e.state === "wrong") ?? entries.find((e) => e.state !== "done"))?.state;
  };
  switch (step) {
    case "address": {
      const full = name ?? `*.${domain}`;
      if (name) Object.assign(s, { title: `Connect ${name} to your server`, without: "The app cannot be opened under this name." });
      s.keeper = "nameserver-hosting.com";
      all([entry("A", full, server ?? "203.0.113.7", domain)]);
      s.says = done ? "It is there." : "Waiting for the entry.";
      s.asks = { who: "A browser", question: `Where is ${full.replace("*.", "console.")}?`, should: server ?? "203.0.113.7" };
      break;
    }
    case "mail-records": {
      const d = name ?? domain;
      s.keeper = "nameserver-hosting.com";
      all([
        entry("TXT", d, `v=spf1 ip4:${at} include:_spf.google.com -all`, d, { for: "Who may send for you (SPF)", state: "wrong", now: ["v=spf1 include:_spf.google.com -all"], note: "There is one already. Change it instead of adding a second one." }),
        entry("TXT", `cell._domainkey.${d}`, `v=DKIM1; k=rsa; p=${"MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8A".repeat(6)}`, d, { for: "The seal on your mail (DKIM)" }),
        entry("TXT", `_dmarc.${d}`, `v=DMARC1; p=quarantine; rua=mailto:postmaster@${d}`, d, { for: "What happens to forged mail (DMARC)" }),
        entry("A", host, at, d, { for: "The address of the mail server", state: "done" }),
        entry("MX", d, `10 ${host}`, d, { for: "Where mail to you goes (MX)", note: "Enter this one last. From then on, mail to you arrives here and no longer at your mail provider." }),
      ]);
      if (!done) s.file = `cell._domainkey.${d}.\t300\tIN\tTXT\t"v=DKIM1; k=rsa; p=MIIB"\n_dmarc.${d}.\t300\tIN\tTXT\t"v=DMARC1; p=quarantine"\n`;
      s.says = done ? "They are all there." : "Waiting for the entries.";
      break;
    }
    case "reverse-dns": {
      const was = "static.11.113.0.203.clients.serverhost.net";
      s.keeper = "serverhost.net";
      all([{ fields: [{ label: "IPv4 address", value: at }, { label: "Reverse DNS", value: host }], state: "wrong", now: [was] }]);
      if (!done) s.why = "Your server still carries its provider's name. That is why Gmail and Outlook often refuse your mail.";
      for (const r of m?.records ?? []) if (done && r.type === "PTR") r.set = true;
      s.says = done ? "The name is right now." : "Waiting for the entry.";
      s.asks = { who: "Gmail, Outlook and others", question: `Who is ${at}?`, should: host, now: done ? undefined : [was] };
      break;
    }
    case "mail-port":
      s.keeper = "serverhost.net";
      all([{ for: "Outgoing mail", fields: [{ label: "Protocol", value: "TCP" }, { label: "Port", value: "25" }, { label: "Server", value: at }], state: "missing" }]);
      s.says = done ? "Port 25 is open." : "Waiting for port 25.";
      if (server) Object.assign(s, { state: "unknown", says: "Only the new server can try it, once the platform runs there." });
      break;
    case "ports":
      s.keeper = "serverhost.net";
      s.entries = [["Every page and the certificates", "TCP", "80, 443"], ["Calls", "TCP, UDP", "3478"], ["Calls", "UDP", "49152-49407"], ["Your devices in the company network", "UDP", "41478"], ["Mail", "TCP", "25, 465, 993"]].map(([what, protocol, port]) => ({ for: what!, fields: [{ label: "Protocol", value: protocol! }, { label: "Port", value: port! }] }));
  }
  return s;
}
