// What staff ask for (E-496), as the API answers it: a few requests in each
// state, and the decisions played in memory: a yes sets up, a little later it
// is ready.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Plan = NonNullable<S["Request"]["plan"]>;
type Choice = Plan["access"][number];

const gain = (id: string, says: string, wide = false) => ({ id, says, wide });
const room = { fits: true, says: "It fits: 512 MB of memory of 9.2 GB free, 2 GB of disk of 61 GB." };
const everyone: Choice = { id: "everyone", says: "Everyone in the company", recommended: false };

// What people call an app, with the product beside it.
const called = (a: { title?: string; name?: string; usedFor?: string }) => (a.usedFor && a.usedFor !== a.title ? `${a.usedFor} (${a.title || a.name})` : a.title || a.name || "");

// What a yes with an app of the catalog does.
function install(c: Cell, name: string, access: Choice[]): Plan {
  const e = c.catalog.find((x) => x.name === name)!;
  return {
    way: "catalog", app: name, title: called(e), description: e.description, room, concerns: [], access,
    gets: [
      gain("mail", `Sends mail as ${name}`, true),
      gain("login", "Signs people in with their cell account"),
      gain("database", "A database of its own"),
      gain("volumes", "2 GB of storage, backed up"),
    ],
  };
}

const only = (who: string, recommended = true): Choice => ({ id: "people", says: `Only ${who}`, recommended });

export function requests(c: Cell, now: number): S["Request"][] {
  const at = (ago: number) => new Date(now - ago).toISOString();
  const HOUR = 3600_000;
  const DAY = 24 * HOUR;
  const person = (request: string, username: string, ago: number, more: Partial<S["Request"]["people"][number]> = {}) => ({ request, username, for: "me" as const, state: "sent", at: at(ago), messages: [], ...more });
  const base = (id: string, title: string, ago: number, more: Partial<S["Request"]>): S["Request"] => ({
    id, kind: "app", title, state: "sent", waits: false, preparing: false, people: [], same: [], choices: [], createdAt: at(ago), changedAt: at(ago), revision: `${id}-1`, ...more,
  });
  const choice = (name: string) => {
    const e = c.catalog.find((x) => x.name === name)!;
    return { name, title: called(e), description: e.description };
  };
  const of = (name: string) => called([...c.apps, ...c.catalog].find((x) => x.name === name) ?? { name });
  return [
    base("request-tasks", of("kaneo"), 2 * HOUR, {
      waits: true, catalog: "kaneo",
      people: [
        person("request-tasks", "lea", 2 * HOUR, { what: "Plan the trade fair in February: who does what until when, with a board we can all see.", for: "groups", groups: ["finance"], until: "2027-01-15" }),
        person("request-tasks-2", "mira", HOUR, { what: "Something like Trello for our sprint.", via: "assistant" }),
      ],
      plan: install(c, "kaneo", [only("Lea Hoffmann and Mira Schulz"), { id: "group:finance", says: "Everyone in Finance (2 people)", recommended: true }, { id: "group:engineering", says: "Everyone in Engineering (3 people)", recommended: false }, everyone]),
      same: [{ app: "nextcloud", title: of("nextcloud"), open: true }],
      choices: [choice("kaneo"), choice("nextcloud"), choice("erpnext")],
    }),
    base("request-paperless", `Access to ${of("paperless")}`, 5 * HOUR, {
      kind: "access", waits: true,
      people: [person("request-paperless", "mira", 5 * HOUR, { what: "I look up supplier invoices twice a week.", via: "app/Office" })],
      plan: {
        way: "access", app: "paperless", title: of("paperless"), gets: [], concerns: [],
        access: [only("Mira Schulz"), { id: "join:finance", says: "Mira Schulz joins Finance", opens: ["n8n", "Reports"], recommended: false }, { id: "group:engineering", says: "Everyone in Engineering (3 people)", recommended: false }, everyone],
      },
    }),
    base("request-esign", "Sign contracts online", 26 * HOUR, {
      waits: true, product: "DocuSign",
      people: [person("request-esign", "lea", 26 * HOUR, { what: "Customers should sign our offers without printing them." })],
      found: {
        by: "ops", at: at(25 * HOUR), task: "ask-m3-disk-p9wn",
        summary: "Documenso does this and can run here: you upload a PDF, place the fields and send a link to sign.",
        concerns: ["For a qualified signature as some contracts need it, a signing certificate has to be bought."],
      },
      plan: {
        way: "source", app: "documenso", title: "Documenso", source: { kind: "image", url: "docker.io/documenso/documenso:2.4.1" },
        gets: [gain("image/docker.io/documenso/documenso", "Runs docker.io/documenso/documenso", true), gain("mail", "Sends mail as documenso", true), gain("login", "Signs people in with their cell account"), gain("database", "A database of its own")],
        room: { fits: true, says: "It fits: 1 GB of memory of 9.2 GB free." },
        concerns: ["It is not from the catalog: nobody tested it here. Check who makes it before you approve."],
        access: [only("Lea Hoffmann"), { id: "group:finance", says: "Everyone in Finance (2 people)", recommended: false }, everyone],
      },
    }),
    base("request-habits", "standup for the company", 28 * HOUR, {
      kind: "share", state: "question",
      people: [person("request-habits", "lea", 28 * HOUR, { what: "My team uses it every morning. Others asked for it.", for: "everyone", state: "question", messages: [{ at: at(20 * HOUR), from: "admin", name: "anna", text: "Does it keep anything about people who are ill?" }] })],
      plan: {
        way: "share", app: "standup", title: "standup", room, gets: [gain("image/registry.cell-system/apps/standup", "Runs registry.cell-system/apps/standup", true), gain("login", "Stands behind the cell's sign-in")],
        concerns: ["It was built by lea or their coding tool, and nobody else has reviewed it.", "It starts without the data of the personal app."],
        access: [only("Lea Hoffmann", false), { ...everyone, recommended: true }],
      },
      changedAt: at(20 * HOUR),
    }),
    base("request-wiki", of("bookstack"), 9 * DAY, {
      state: "ready", people: [person("request-wiki", "mira", 9 * DAY, { what: "We keep explaining the same things. One place to write them down.", for: "groups", groups: ["engineering"], state: "ready" })],
      decision: { outcome: "yes", by: "jonas", at: at(9 * DAY - 3 * HOUR) }, app: { name: "bookstack", title: of("bookstack"), url: "https://wiki.example.org" }, change: "paperless-access-2d19", changedAt: at(9 * DAY - 4 * HOUR), revision: undefined,
    }),
    base("request-crm", "HubSpot", 16 * DAY, {
      state: "declined", product: "HubSpot", people: [person("request-crm", "mira", 16 * DAY, { what: "Keep track of who we talked to at which customer.", state: "declined" })],
      decision: { outcome: "no", by: "anna", at: at(15 * DAY), why: "We choose a customer system in January, with sales. I will ask you then." }, changedAt: at(15 * DAY), revision: undefined,
    }),
  ];
}

/** What a yes with something else does, as GET /v0/requests/{id}?catalog=, ?app=, ?git= and ?image=. */
export function withInstead(c: Cell, r: S["Request"], { catalog, app, source }: { catalog?: string | null; app?: string | null; source?: S["RequestSource"] }): S["Request"] {
  const who = r.people.map((p) => c.users.find((u) => u.username === p.username)?.name ?? p.username).join(" and ");
  if (catalog) return { ...r, revision: `${r.id}-${catalog}`, plan: install(c, catalog, [only(who), everyone]) };
  if (source) {
    const gets = [source.kind === "image" ? gain(`image/${source.url}`, `Runs ${source.url}`, true) : gain(`source/${source.url}@`, `Is built from ${source.url.replace("https://", "")}`, true)];
    const concerns = ["It is not from the catalog: nobody tested it here. Check who makes it before you approve.", "What it needs shows as it is prepared. If that reaches past the app itself, you are asked about it then."];
    return { ...r, revision: `${r.id}-${source.url}`, plan: { way: "source", title: source.url, source, gets, concerns, access: [only(who), everyone] } };
  }
  const a = c.apps.find((x) => x.name === app);
  if (a) return { ...r, revision: `${r.id}-${app}`, plan: { way: "access", app: a.name, title: called(a), gets: [], concerns: [], access: a.groups.length ? [only(who), everyone] : [] } };
  return r;
}
