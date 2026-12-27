// Who gets in and what leaves the made-up cell (E-511), from its apps,
// people, models and settings, with outside places its apps looked up.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Spec = {
  owner?: string;
  copyOf?: { app: string };
  access?: { subdomain?: string; auth?: { mode?: string }; groups?: string[]; ports?: { name: string; port: number; protocol?: string }[]; hosts?: { subdomain: string }[]; domain?: string };
  needs?: { internet?: boolean; models?: { name: string; model?: string }[]; outbound?: { port: number; protocol?: string; address?: string; purpose?: string }[] };
};

const DAY = 864e5;

// The names each app looked up, as [host, lookups per day of the 7 (oldest
// first), days since first seen, refused].
const looked: Record<string, [string, number[], number, boolean?][]> = {
  nextcloud: [
    ["apps.nextcloud.com", [24, 24, 25, 24, 24, 23, 11], 30],
    ["updates.nextcloud.com", [1, 1, 1, 1, 1, 1, 1], 30],
    ["push-notifications.nextcloud.com", [310, 288, 302, 295, 340, 120, 96], 30],
    ["api.github.com", [0, 0, 2, 0, 0, 1, 0], 30],
    ["telemetry.example-analytics.io", [0, 0, 0, 0, 12, 40, 18], 3],
  ],
  forgejo: [
    ["github.com", [6, 9, 4, 0, 0, 7, 3], 30],
    ["proxy.golang.org", [0, 2, 0, 0, 0, 0, 1], 30],
  ],
  paperless: [["ocr-models.example.net", [0, 0, 0, 0, 0, 0, 4], 0]],
  meet: [["stun.l.google.com", [40, 38, 45, 2, 1, 50, 22], 30]],
  habits: [["api.weather.example", [0, 0, 3, 5, 2, 0, 1], 5, true]],
};

const parts: S["BoundaryPart"][] = [];

export function boundary(c: Cell, now: number, expected: Record<string, string[]>): S["Boundary"] {
  const at = (ago: number) => new Date(now - ago).toISOString();
  const from = new Date(Math.floor(now / DAY) * DAY - 6 * DAY).toISOString();
  const people = c.users.filter((u) => u.active && !u.machine && !u.guest);
  const hostsOf = (app: string): S["BoundaryHost"][] =>
    (looked[app] ?? []).map(([host, days, firstAgo, refused]) => {
      const n = days.reduce((a, b) => a + b, 0);
      const last = days.findLastIndex((d) => d > 0);
      const isExpected = (expected[app] ?? []).includes(host);
      return {
        host,
        lookups: refused ? 0 : n,
        refused: refused ? n : 0,
        days,
        first: at(firstAgo * DAY),
        last: at((6 - last) * DAY + 17 * 60e3),
        new: firstAgo < 7 && !isExpected,
        expected: isExpected,
      };
    });
  const apps = c.apps.map((a): S["BoundaryApp"] => {
    const spec = a.spec as Spec;
    const groups = a.groups ?? spec.access?.groups ?? [];
    const block = !!(spec as { needs?: { database?: unknown }; source?: { image?: unknown; helm?: unknown } }).needs?.database && !(spec as { source?: { image?: unknown; helm?: unknown } }).source?.image && !(spec as { source?: { helm?: unknown } }).source?.helm;
    const mayOpen = people.filter((p) => !groups.length || p.groups.some((g) => groups.includes(g))).map((p) => p.username);
    const mode = (spec.access?.auth?.mode ?? "proxy") as S["BoundaryApp"]["wayIn"];
    const web = !!spec.access?.subdomain || !!a.url;
    const owner = spec.owner;
    const signed = mayOpen.filter((_, i) => (i + a.name.length) % 3 !== 0);
    return {
      name: a.name,
      title: a.title ?? a.name,
      owner,
      url: a.url,
      wayIn: web && !block ? (mode === "none" && a.reach === "signedIn" ? "proxy" : mode) : "none",
      reach: web && !block ? (a.reach as S["BoundaryApp"]["reach"]) || undefined : undefined,
      kind: block ? "block" : web ? undefined : "noWeb",
      groups,
      mayOpen: owner ? [owner] : mode === "none" ? [] : mayOpen,
      signedIn: mode === "none" ? undefined : owner ? [owner] : signed,
      guests: c.users.filter((u) => u.active && u.apps?.includes(a.name)).map((u) => ({ username: u.username, name: u.name })),
      ports: (spec.access?.ports ?? []).map((p) => ({ name: p.name, port: p.port, protocol: p.protocol ?? "TCP" })),
      names: (spec.access?.hosts ?? []).map((h) => `${h.subdomain}.example.com`),
      domain: spec.access?.domain,
      internet: spec.needs?.internet ?? !owner,
      outbound: (spec.needs?.outbound ?? []).filter((o) => !o.address),
      devices: (spec.needs?.outbound ?? []).filter((o) => o.address).map((o) => ({ purpose: o.purpose ?? o.address!, address: o.address!, port: o.port })),
      hosts: hostsOf(a.name),
      // The apps the providers below name ask the cell's usual model.
      models: spec.needs?.models ?? (["nextcloud", "outline", "hedgedoc", "standup"].includes(a.name) ? [{ name: "default", model: a.name === "hedgedoc" ? "cell-qwen" : undefined }] : []),
      jobs: c.purposes[a.name]?.capabilities.map((j) => j.title) ?? [],
      expected: expected[a.name] ?? [],
      waiting: c.changes.filter((x) => x.app === a.name && x.phase === "WaitingForApproval").length,
      copyOf: spec.copyOf?.app,
      appTools: a.appTools,
      usedBy: a.usedBy,
    };
  });
  const use = (kind: S["BoundaryUse"]["kind"], name: string, data: string, models: string[], input: number, output: number, cost = 0): S["BoundaryUse"] => ({ kind, name, data, models, input, output, cost });
  const providers: S["BoundaryProvider"][] = [
    {
      name: "anthropic",
      kind: "anthropic",
      host: "api.anthropic.com",
      country: "US",
      inside: false,
      models: ["claude-opus-5-5"],
      users: [
        use("agent", "ops", "what it reads for its tasks: the settings, logs and records of the apps it works on", ["claude-opus-5-5"], 4_210_000, 312_000, 28.4),
        use("agent", "packer", "what it reads for its tasks: the settings, logs and records of the apps it works on", ["claude-opus-5-5"], 1_880_000, 140_000, 12.7),
        use("person", "anna", "what they asked agents, and what the agents read for it", ["claude-opus-5-5"], 3_100_000, 230_000, 20.9),
        use("person", "jonas", "what they asked agents, and what the agents read for it", ["claude-opus-5-5"], 990_000, 80_000, 6.8),
        use("app", "outline", "what people put into it: Wiki and handbook", ["claude-opus-5-5"], 620_000, 51_000, 4.4),
        use("key", "reporting-script", "what the program holding this key sends", ["claude-opus-5-5"], 120_000, 9_000, 0.8),
      ],
      input: 6_830_000,
      output: 512_000,
      cost: 46.3,
      unpriced: [],
    },
    {
      name: "openrouter",
      kind: "openai",
      host: "openrouter.ai",
      country: "US",
      inside: false,
      models: ["openai/gpt-6-sol", "google/gemini-3-pro"],
      users: [
        use("app", "nextcloud", "what people put into it: Files and sharing, Office editing", ["openai/gpt-6-sol"], 410_000, 98_000, 3.1),
        use("own", "lea/standup", "what lea's own app sends", ["openai/gpt-6-sol"], 22_000, 6_000, 0.2),
        use("assistant", "anna", "what anna's assistant reads and writes", ["openai/gpt-6-sol"], 300_000, 24_000, 1.2),
        use("agent", "ops", "what it reads for its tasks: the settings, logs and records of the apps it works on", ["google/gemini-3-pro"], 2_400_000, 20_000),
      ],
      input: 3_132_000,
      output: 148_000,
      cost: 4.5,
      unpriced: ["google/gemini-3-pro"],
    },
    {
      name: "cell",
      kind: "cell",
      inside: true,
      models: ["cell-qwen", "cell-bekko-embedding-v1-a25m"],
      users: [
        use("app", "hedgedoc", "what people put into it: Notes", ["cell-qwen"], 230_000, 41_000, 0),
        use("knowledge", "knowledge search", "the knowledge entries it makes searchable, and what the setup was told about the company", ["cell-bekko-embedding-v1-a25m"], 1_400_000, 0, 0),
      ],
      input: 1_630_000,
      output: 41_000,
      cost: 0,
      unpriced: [],
    },
  ];
  const exits: S["BoundaryExit"][] = [
    { kind: "backup", name: "Backups", host: "fsn1.your-objectstorage.com", service: "hetzner", region: "fsn1", data: "a copy of every app's files and databases, and of the mail", encrypted: true },
    { kind: "mail", name: "Mail", host: "smtp.mailbox.org", data: "every mail the cell and its apps send outside, handed to this relay" },
    ...c.channels.map((ch): S["BoundaryExit"] => ({ kind: "channel", name: ch.name, service: ch.service, data: "warnings about the cell: what failed and where" })),
    ...(c.ping.host ? [{ kind: "channel", name: "ping", host: c.ping.host, data: "a call every minute that says the cell is alive, and nothing else" } as S["BoundaryExit"]] : []),
    ...c.remoteAgents.map((r): S["BoundaryExit"] => ({ kind: "agent", name: r.name, host: new URL(r.url).hostname, who: r.agents, data: "what the cell's agents ask it" })),
    ...c.mcpServers.map((m): S["BoundaryExit"] => ({ kind: "tool", name: m.name, host: m.url ? new URL(m.url).hostname : undefined, who: m.agents, data: "what agents send its tools" })),
    ...(c.webAccess.enabled ? [{ kind: "web", name: "Web search", data: "the words agents search for and the addresses of the pages they read" } as S["BoundaryExit"]] : []),
    ...c.ssoClients.map((s): S["BoundaryExit"] => ({ kind: "service", name: s.title, host: new URL(s.redirectUris[0] ?? "https://example.com").hostname, who: s.everyone ? ["everyone"] : s.groups, data: "the name and email address of each person who signs in there with their cell account" })),
    { kind: "assistant", name: "Claude", who: ["anna"], since: at(40 * DAY), lastUsed: at(2 * 3600e3), data: "what anna's assistant reads and does in the cell, with their rights" },
    { kind: "assistant", name: "ChatGPT", who: ["jonas"], since: at(9 * DAY), lastUsed: at(3 * DAY), data: "what jonas's assistant reads and does in the cell, with their rights" },
    ...c.support.filter((s) => s.open).map((s): S["BoundaryExit"] => ({ kind: "support", name: s.name ?? s.username, who: [s.by ?? ""], since: s.since, until: s.until, data: `support staff reach the console with ${s.level ?? "their"} rights` })),
  ];
  parts.length = 0;
  parts.push(
    { part: "cell-models", hosts: [{ host: "api.anthropic.com", lookups: 1840, refused: 0, days: [260, 240, 300, 210, 280, 290, 260], first: at(30 * DAY), last: at(4 * 60e3), new: false, expected: false }, { host: "openrouter.ai", lookups: 412, refused: 0, days: [50, 60, 70, 40, 62, 70, 60], first: at(30 * DAY), last: at(12 * 60e3), new: false, expected: false }] },
    { part: "cell-api", hosts: [{ host: "docs.nextcloud.com", lookups: 6, refused: 0, days: [0, 0, 2, 0, 4, 0, 0], first: at(5 * DAY), last: at(2 * DAY), new: false, expected: false }] },
    { part: "cell", hosts: [{ host: "acme-v02.api.letsencrypt.org", lookups: 3, refused: 0, days: [0, 1, 0, 0, 1, 0, 1], first: at(30 * DAY), last: at(9 * 3600e3), new: false, expected: false }] },
  );
  return {
    at: new Date(now).toISOString(),
    reach: "internet",
    people: people.map((p) => ({ username: p.username, name: p.name })),
    apps: apps.sort((a, b) => a.title.localeCompare(b.title)),
    models: {
      since: new Date(new Date(now).getFullYear(), new Date(now).getMonth(), 1).toISOString(),
      timeZone: "Europe/Berlin",
      currency: "EUR",
      providers,
      targets: [
        { model: "cell-qwen", title: "qwen", provider: "cell", inside: true },
        { model: "cell-coder", title: "coder", provider: "cell", inside: true },
        { model: "anthropic/claude-opus-5-5", title: "claude-opus-5-5", provider: "anthropic", inside: false },
        { model: "openrouter/openai/gpt-6-sol", title: "openai/gpt-6-sol", provider: "openrouter", inside: false },
      ],
    },
    platform: parts,
    exits,
    lookups: { since: at(30 * DAY), from },
    problems: [],
  };
}
